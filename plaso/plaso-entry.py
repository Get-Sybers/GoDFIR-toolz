#!/usr/bin/python3
"""plaso-entry — the multi-tool dispatcher ENTRYPOINT of get-sybers/plaso
(docs/framework 04 §4.3).

    plaso-entry.py log2timeline | psort | image_export
        Self-orchestrate that sub-tool from its own env block
        (PLASO_LOG2TIMELINE_*, PLASO_PSORT_*, PLASO_IMAGE_EXPORT_*): discover
        the inputs under its INPUT_DIR, batch over them into one output folder
        per item under its OUT_DIR, skip items that already have valid output
        unless FORCE is set, print exactly one JSON summary line on stdout and
        exit 0 (success) / 1 (nothing produced) / 2 (config error) / 3 (partial).

    plaso-entry.py <tool> <args...>
        The debug pass-through: exec one of plaso's own entry tools
        (log2timeline, psort, image_export, pinfo, psteal — with or without
        .py) or python3 (the baked psort wrapper) with that argv verbatim.

    plaso-entry.py --version | --print-contract

log2timeline's items are every disk image under its INPUT_DIR, every
immediate subdirectory (a staged evidence tree), and every UAC collection —
the tar.gz/tar/zip the Unix-like Artifacts Collector writes — that the baked
gomount confirms by content. A collection is staged into the work dir as the
host's root tree (gomount materialise: the [root]/ files and the collector's
bodyfile), log2timeline runs over that with PLASO_LOG2TIMELINE_UAC_PARSERS,
and the stage goes.

Records go to files; stderr carries plaso's own output and this script's
progress; stdout carries the summary line only.
"""
from __future__ import annotations

import collections
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import time

TOOL = "plaso"
CONTRACT = "/opt/dxdfir/contract.yml"
VERSION_FILE = "/etc/dxdfir-plaso-version"
SUBTOOLS = ("log2timeline", "psort", "image_export")
PASSTHROUGH = {"log2timeline", "psort", "image_export", "pinfo", "psteal",
               "log2timeline.py", "psort.py", "image_export.py", "pinfo.py", "psteal.py", "python3"}
# the most bytes that the name of an output folder has, as in the Go tools
MAX_NAME = 200
IMAGE_EXTS = {".e01", ".ex01", ".raw", ".dd", ".img", ".vmdk", ".vhd", ".vhdx", ".qcow2", ".aff4", ".001", ".bin"}
# the containers a UAC collection comes in (UAC's --output-format tar|zip: a
# gzip'd or plain tar, or a zip). A name makes a CANDIDATE; gomount identify
# decides by content, since a zip of anything else wears the same extension.
# UAC's acquisition-log sidecar (uac-<host>-<os>-<ts>.log) never matches.
ARCHIVE_RE = re.compile(r"\.(tar\.gz|tgz|tar|zip)$", re.IGNORECASE)
GOMOUNT = "gomount"
# gomount's volume stack for a UAC collection: the host's files under [root]/
# are volume 1 (fstype `uac`), the collector's own output (uac.log, bodyfile/,
# live_response/, …) volume 2
UAC_FSTYPE = "uac"
UAC_ROOT_VOLUME, UAC_META_VOLUME = 1, 2
# what each volume contributes to the stage: every host file; UAC's bodyfile
# (the live host's full MAC-time listing), under the stage's [uac]/
UAC_ROOT_SELECTS, UAC_META_SELECTS = ("*",), ("bodyfile/*",)
UAC_META_DIR = "[uac]"
# the parser expression for a staged collection. Explicit, so plaso's
# OS-detected preset is off: linux + macos cover every Unix UAC collects;
# bodyfile reads UAC's bodyfile.txt, the host's own file-system times; and
# !filestat drops the stat of the staged COPIES, whose change and birth times
# are the staging run's, not the host's.
DEFAULT_UAC_PARSERS = "linux,macos,bodyfile,!filestat"
LEVELS = {"error": 0, "warn": 1, "info": 2, "debug": 3}
BOOL_TRUE, BOOL_FALSE = {"1", "true", "yes", "on"}, {"", "0", "false", "no", "off"}


class ConfigError(Exception):
    pass


def version() -> str:
    try:
        with open(VERSION_FILE) as fh:
            return fh.read().split()[1]
    except (OSError, IndexError):
        return "0.0.0-dev"


class Config:
    """The resolved env block of one sub-tool."""

    def __init__(self, subtool: str, env):
        self.subtool = subtool
        self.prefix = f"{TOOL.upper()}_{subtool.upper()}"
        self._env = env
        self.input_dir = self.get("INPUT_DIR", "/input")
        self.out_dir = self.get("OUT_DIR", "/output")
        self.work_dir = self.get("WORK_DIR", "/work")
        self.force = self.bool("FORCE", "0")
        level = self.get("LOG_LEVEL", "info").lower()
        if level not in LEVELS:
            raise ConfigError(f"{self.prefix}_LOG_LEVEL: {level!r} is not one of error|warn|info|debug")
        self.level = LEVELS[level]
        if not os.path.isdir(self.input_dir):
            raise ConfigError(f"{self.prefix}_INPUT_DIR {self.input_dir}: not a readable directory")
        ensure_writable(self.out_dir, f"{self.prefix}_OUT_DIR")
        try:
            ensure_writable(self.work_dir, f"{self.prefix}_WORK_DIR")
        except ConfigError as e:
            self.log(1, f"work dir not usable ({e}); using /tmp")
            self.work_dir = "/tmp"

    def get(self, suffix: str, default: str) -> str:
        return self._env.get(f"{self.prefix}_{suffix}") or default

    def bool(self, suffix: str, default: str) -> bool:
        raw = self.get(suffix, default).strip().lower()
        if raw in BOOL_TRUE:
            return True
        if raw in BOOL_FALSE:
            return False
        raise ConfigError(f"{self.prefix}_{suffix}: {raw!r} is not a boolean (1/true/yes/on or 0/false/no/off)")

    def log(self, level: int, msg: str) -> None:
        if level <= self.level:
            sys.stderr.write(f"{TOOL} {self.subtool}: {msg}\n")
            sys.stderr.flush()


def ensure_writable(path: str, what: str) -> None:
    try:
        os.makedirs(path, exist_ok=True)
        probe = os.path.join(path, f".probe-{os.getpid()}")
        with open(probe, "w"):
            pass
        os.remove(probe)
    except OSError as e:
        raise ConfigError(f"{what} {path}: not writable: {e}") from e


def suffixed(name: str, suffix: str) -> str:
    """name with "-" and suffix behind it, cut before a character so that both
    fit in MAX_NAME bytes."""
    return f"{os.fsencode(name)[: MAX_NAME - 1 - len(suffix)].decode('utf-8', 'ignore')}-{suffix}"


def item_name(root: str, item: str) -> str:
    """The per-item output folder: the path relative to the input root with
    separators and whitespace folded to '_', and a hash behind it when it is
    too long for a folder (gopinfo's toolkit.FoldName). Two items can fold to
    one name: item_names names all items of a run."""
    rel = os.path.relpath(item, root)
    if rel in (".", "") or rel.startswith(".."):
        rel = os.path.basename(item)
    name = "".join("_" if c in "/\\:" or c.isspace() else c for c in rel) or "item"
    if len(os.fsencode(name)) > MAX_NAME:
        fnv = 0x811C9DC5  # FNV-1a, 32 bits
        for byte in os.fsencode(name):
            fnv = (fnv ^ byte) * 0x01000193 & 0xFFFFFFFF
        name = suffixed(name, f"{fnv:08x}")
    return name


def psort_item_name(root: str, item: str) -> str:
    """psort's per-item output folder: the storage file's item name WITHOUT its
    `.plaso` extension — and when the file sits in a folder of the same name
    (log2timeline's own `<item>/<item>.plaso`), that folder's name — so with
    OUT_DIR pointing at the log2timeline output root the rendered timeline lands
    beside its storage file in the one `<item>/` folder, never in a second
    `<item>_<item>.plaso/` tree beside it."""
    rel = os.path.relpath(item, root)
    if rel in (".", "") or rel.startswith(".."):
        rel = os.path.basename(item)
    parts = rel.replace("\\", "/").split("/")
    base = parts[-1]
    if base.lower().endswith(".plaso"):
        base = base[: -len(".plaso")]
    if len(parts) > 1 and parts[-2] == base:
        parts = parts[:-1]
    else:
        parts[-1] = base
    return item_name(root, os.path.join(root, *parts))


def item_names(root: str, items: list[str], name_of) -> dict[str, str]:
    """Every item's output folder: name_of, and a hash of the item's path behind
    it where another item has the same one. In a shared folder the second item
    would count as done, and nobody would look at it. The rule and the hash are
    those of the Go tools (gopinfo's toolkit.SeparateNames)."""
    names = {item: name_of(root, item) for item in items}
    while True:  # until none meet: an item can be called what another becomes
        owners = collections.Counter(names.values())
        shared = [item for item in items if owners[names[item]] > 1]
        if not shared:
            return names
        for item in shared:
            names[item] = suffixed(names[item], hashlib.sha256(os.fsencode(item.removeprefix(root))).hexdigest()[:32])


def is_image(path: str) -> bool:
    return os.path.splitext(path)[1].lower() in IMAGE_EXTS


def is_archive(path: str) -> bool:
    return ARCHIVE_RE.search(path) is not None


def gomount_env(cfg: Config) -> dict:
    """A gomount child's TMPDIR is the work dir: gomount decompresses a gzip'd
    collection once into a spool under it while it reads the archive."""
    return {"TMPDIR": cfg.work_dir}


def identify_collection(cfg: Config, archive: str) -> bool:
    """gomount identify resolves a UAC collection as two volumes, the host's
    files a volume of fstype `uac`. A candidate it cannot read, or that is
    not a collection, is reported and left out."""
    cfg.log(3, f"exec {GOMOUNT} identify {archive}")
    proc = subprocess.run([GOMOUNT, "identify", archive], stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                          check=False, env={**os.environ, **gomount_env(cfg)})
    if proc.returncode != 0:
        why = (proc.stderr.decode(errors="replace").strip().splitlines() or [f"exit {proc.returncode}"])[0]
        cfg.log(1, f"{archive}: not readable as a UAC collection ({why}) — skipped")
        return False
    try:
        volumes = json.loads(proc.stdout).get("volumes") or []
    except (ValueError, AttributeError) as e:
        cfg.log(1, f"{archive}: unreadable gomount identify output ({e}) — skipped")
        return False
    if any(v.get("fstype") == UAC_FSTYPE for v in volumes if isinstance(v, dict)):
        return True
    cfg.log(2, f"{archive}: not a UAC collection — skipped")
    return False


def collection_item(cfg: Config, archive: str) -> bool:
    """An archive candidate is a collection item when gomount confirms it.
    One whose index marker exists was confirmed when it was processed, so it is
    taken without a second identify (which would decompress a gzip'd
    collection again only for the batch loop to skip it); FORCE identifies
    every candidate afresh."""
    marker = os.path.join(cfg.out_dir, item_name(cfg.input_dir, archive), f"{cfg.subtool}.jsonl")
    if not cfg.force and os.path.isfile(marker):
        return True
    return identify_collection(cfg, archive)


def materialise(cfg: Config, archive: str, volume: int, out: str, selects, log_path: str) -> dict:
    """gomount materialise of one volume of a collection into out; its stderr
    goes to the item's log, its one summary line is returned. Exit 0 (pulled),
    1 (nothing matched) and 3 (partial) are the batch table; anything else is
    an error."""
    argv = [GOMOUNT, "materialise", "--volume", str(volume), "--out", out]
    for glob in selects:
        argv += ["--select", glob]
    argv.append(archive)
    cfg.log(3, "exec " + " ".join(argv))
    with open(log_path, "ab") as log:
        proc = subprocess.run(argv, stdout=subprocess.PIPE, stderr=log, check=False,
                              env={**os.environ, **gomount_env(cfg)})
    lines = proc.stdout.decode(errors="replace").strip().splitlines()
    try:
        summary = json.loads(lines[-1]) if lines else {}
    except ValueError:
        summary = {}
    if proc.returncode not in (0, 1, 3):
        raise RuntimeError(f"gomount materialise --volume {volume} exited {proc.returncode} (see {os.path.basename(log_path)})")
    summary["exit"] = proc.returncode
    return summary


def remove_stage(stage: str) -> None:
    """Remove a collection's stage, and the stage root when nothing else is
    staged there."""
    shutil.rmtree(stage, ignore_errors=True)
    try:
        os.rmdir(os.path.dirname(stage))
    except OSError:
        pass


def stage_collection(cfg: Config, archive: str, name: str, log_path: str) -> str:
    """Stage a UAC collection as the host's root tree under the work dir and
    return it: volume 1 (every file under [root]/, at its own path, with its
    modification time) into the stage, volume 2's bodyfile into the stage's
    [uac]/. The stage root IS the host root, so plaso's preprocessing finds
    /etc/os-release, the hostname and the timezone where it looks."""
    stage = os.path.join(cfg.work_dir, "uac-stage", name)
    shutil.rmtree(stage, ignore_errors=True)  # a killed run's leftovers
    os.makedirs(stage)
    try:
        root = materialise(cfg, archive, UAC_ROOT_VOLUME, stage, UAC_ROOT_SELECTS, log_path)
        if root["exit"] == 3 and not root.get("processed"):
            failures = root.get("failures") or [{}]
            raise RuntimeError(f"gomount could not read the collection: {failures[0].get('error', 'see the log')}")
        meta = materialise(cfg, archive, UAC_META_VOLUME, os.path.join(stage, UAC_META_DIR),
                           UAC_META_SELECTS, log_path)
        if meta["exit"] == 3:
            cfg.log(1, f"{archive}: the collector's bodyfile staged in part (see {os.path.basename(log_path)})")
        if not (root.get("records") or meta.get("records")):
            raise RuntimeError("the collection holds no file to timeline (nothing under [root]/, no bodyfile)")
    except BaseException:
        remove_stage(stage)
        raise
    cfg.log(2, f"{archive}: staged {root.get('records', 0)} host file(s) + {meta.get('records', 0)} bodyfile(s)")
    return stage


def walk_files(root: str):
    for dirpath, _dirs, files in os.walk(root):
        for f in sorted(files):
            yield os.path.join(dirpath, f)


def run(cfg: Config, argv: list[str], log_path: str, env: dict | None = None) -> int:
    """Run one plaso tool; its stdout+stderr go to log_path and, at debug
    level, to stderr as well. Returns the exit code. env adds to (never
    replaces) the inherited environment."""
    cfg.log(3, "exec " + " ".join(argv))
    child_env = None if env is None else {**os.environ, **env}
    with open(log_path, "ab") as log:
        proc = subprocess.run(argv, stdout=log, stderr=subprocess.STDOUT, check=False, env=child_env)
    if cfg.level >= 3:
        with open(log_path, "rb") as fh:
            sys.stderr.buffer.write(fh.read())
    return proc.returncode


# ---- sub-tools ---------------------------------------------------------------

def discover_log2timeline(cfg: Config) -> list[str]:
    """Every disk image under the tree and every UAC collection gomount
    confirms there, plus every immediate subdirectory of the input root (a
    staged evidence tree)."""
    items = [p for p in walk_files(cfg.input_dir)
             if is_image(p) or (is_archive(p) and collection_item(cfg, p))]
    for entry in sorted(os.listdir(cfg.input_dir)):
        p = os.path.join(cfg.input_dir, entry)
        if os.path.isdir(p):
            items.append(p)
    return sorted(items)


def process_log2timeline(cfg: Config, item: str, item_dir: str) -> tuple[int, dict]:
    # the storage file is named after the item's folder, <item>/<item>.plaso,
    # so psort over this output root renders the timeline into that same
    # folder (psort_item_name); an earlier run's storage file goes first,
    # whatever it was called
    name = os.path.basename(item_dir)
    storage = os.path.join(item_dir, f"{name}.plaso")
    for entry in os.listdir(item_dir):
        if entry.lower().endswith(".plaso"):
            os.remove(os.path.join(item_dir, entry))
    log_path = os.path.join(item_dir, "log2timeline.log")
    # --logfile: plaso's own log defaults to ./log2timeline-<ts>.log.gz, and
    # the container's cwd is the read-only rootfs; beside the item it is kept
    argv = ["log2timeline", "--status_view", "none", "--temporary_directory", cfg.work_dir,
            "--logfile", os.path.join(item_dir, "log2timeline-plaso.log")]
    stage = None
    if os.path.isfile(item) and is_archive(item):
        # a UAC collection (discovery confirmed it): timeline its staged host root
        stage = stage_collection(cfg, item, name, log_path)
        source, parsers = stage, cfg.get("UAC_PARSERS", DEFAULT_UAC_PARSERS)
    else:
        source, parsers = item, cfg.get("PARSERS", "")
        if os.path.isfile(item):
            argv += ["--partitions", "all"]
            if cfg.bool("VSS", "1"):
                argv += ["--vss-stores", "all"]
    if cfg.bool("WINREG_BINARY", "1"):
        argv.append("--extract_winreg_binary")
    if parsers:
        argv += ["--parsers", parsers]
    argv += cfg.get("ARGS", "").split()
    argv += ["--storage-file", storage, source]
    try:
        rc = run(cfg, argv, log_path)
    finally:
        if stage:
            remove_stage(stage)
    if rc != 0:
        raise RuntimeError(f"log2timeline exited {rc} (see log2timeline.log)")
    if not (os.path.isfile(storage) and os.path.getsize(storage) > 0):
        raise RuntimeError("log2timeline produced no storage file")
    index = {"storage_file": os.path.basename(storage), "log": "log2timeline.log"}
    if stage:
        index.update({"source": "uac", "parsers": parsers})
    return 1, index


def discover_psort(cfg: Config) -> list[str]:
    return sorted(p for p in walk_files(cfg.input_dir) if p.lower().endswith(".plaso"))


def process_psort(cfg: Config, item: str, item_dir: str) -> tuple[int, dict]:
    fmt = cfg.get("OUTPUT_FORMAT", "json_line")
    out = os.path.join(item_dir, "timeline.jsonl")
    module = cfg.get("OUTPUT_MODULE", "")
    if module:
        argv = ["python3", "/opt/dxdfir/psort_wrapper.py", module]
    else:
        argv = ["psort"]
    # --logfile: as log2timeline's, never ./psort-<ts>.log.gz on the read-only rootfs
    argv += ["--status_view", "none", "--temporary_directory", cfg.work_dir, "-o", fmt,
             "--output_fallback_hostname", "--logfile", os.path.join(item_dir, "psort-plaso.log")]
    argv += cfg.get("ARGS", "").split()
    argv += ["-w", out, item]
    if os.path.exists(out):
        os.remove(out)
    rc = run(cfg, argv, os.path.join(item_dir, "psort.log"))
    if rc != 0:
        raise RuntimeError(f"psort exited {rc} (see psort.log)")
    if not os.path.isfile(out):
        raise RuntimeError("psort produced no output file")
    with open(out, "rb") as fh:
        records = sum(1 for line in fh if line.strip())
    return records, {"output": os.path.basename(out), "format": fmt, "records": records, "log": "psort.log"}


def discover_image_export(cfg: Config) -> list[str]:
    return sorted(p for p in walk_files(cfg.input_dir) if is_image(p))


def process_image_export(cfg: Config, item: str, item_dir: str) -> tuple[int, dict]:
    export = os.path.join(item_dir, "export")
    shutil.rmtree(export, ignore_errors=True)
    # image_export has no --temporary_directory (log2timeline and psort do;
    # passing it here was an argparse error, exit 2, on every image) — its
    # scratch follows TMPDIR, pointed at the writable work dir below.
    # --logfile: plaso defaults its own log to ./image_export-<ts>.log.gz,
    # opened lazily on the first warning, and the container's cwd is the
    # read-only rootfs — that first warning was an OSError and a failed item.
    argv = ["image_export", "-q", "--partitions", "all",
            "--logfile", os.path.join(item_dir, "image_export-plaso.log")]
    # never plaso's interactive volume prompt: an APFS/LVM image would stop
    # there and, with stdin closed, export nothing
    argv += ["--volumes", cfg.get("VOLUMES", "all")]
    if cfg.bool("VSS", "1"):
        argv += ["--vss-stores", "all"]
    filter_file = cfg.get("FILTER_FILE", "")
    if filter_file:
        argv += ["--filter_file", filter_file]
    else:
        argv += ["--artifact_filters", cfg.get("ARTIFACT_FILTERS", "WindowsEventLogs")]
    argv += cfg.get("ARGS", "").split()
    argv += ["-w", export, item]
    rc = run(cfg, argv, os.path.join(item_dir, "image_export.log"), env={"TMPDIR": cfg.work_dir})
    if rc != 0:
        raise RuntimeError(f"image_export exited {rc} (see image_export.log)")
    files = sum(len(fs) for _d, _ds, fs in os.walk(export)) if os.path.isdir(export) else 0
    return files, {"export_dir": "export", "files": files, "log": "image_export.log"}


SUB = {
    "log2timeline": (discover_log2timeline, process_log2timeline),
    "psort": (discover_psort, process_psort),
    "image_export": (discover_image_export, process_image_export),
}


# ---- the batch loop (mirrors batch.go) --------------------------------------

def batch(subtool: str, env, stdout) -> int:
    started = time.time()
    summary = {"tool": TOOL, "subtool": subtool, "version": version(), "status": "", "inputs": 0,
               "processed": 0, "skipped": 0, "failed": 0, "records": 0, "outputs": [], "exit": 0,
               "started": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(started)), "duration_s": 0.0}

    def finish(status: str, code: int) -> int:
        summary["status"], summary["exit"] = status, code
        summary["duration_s"] = round(time.time() - started, 3)
        stdout.write(json.dumps(summary, separators=(",", ":")) + "\n")
        stdout.flush()
        return code

    try:
        cfg = Config(subtool, env)
        discover, process = SUB[subtool]
        items = discover(cfg)
    except ConfigError as e:
        summary["error"] = str(e)
        sys.stderr.write(f"{TOOL} {subtool}: config error: {e}\n")
        return finish("config_error", 2)
    except OSError as e:
        summary["error"] = f"discover: {e}"
        sys.stderr.write(f"{TOOL} {subtool}: config error: {e}\n")
        return finish("config_error", 2)

    summary["inputs"] = len(items)
    if not items:
        cfg.log(1, f"no inputs found under {cfg.input_dir}")
        return finish("nothing", 1)

    failures = []
    names = item_names(cfg.input_dir, items, psort_item_name if subtool == "psort" else item_name)
    for item in items:
        item_dir = os.path.join(cfg.out_dir, names[item])
        marker = os.path.join(item_dir, f"{subtool}.jsonl")
        if not cfg.force and os.path.isfile(marker):
            summary["skipped"] += 1
            summary["outputs"].append(item_dir)
            cfg.log(2, f"skip {item} (output exists: {marker})")
            continue
        try:
            os.makedirs(item_dir, exist_ok=True)
            if cfg.force and os.path.exists(marker):
                os.remove(marker)
            records, index = process(cfg, item, item_dir)
            with open(marker + ".part", "w") as fh:
                fh.write(json.dumps(index, separators=(",", ":")) + "\n")
            os.replace(marker + ".part", marker)
        except Exception as e:  # noqa: BLE001 — one item's failure is counted, the batch continues
            summary["failed"] += 1
            failures.append({"item": item, "error": str(e)})
            cfg.log(0, f"FAILED {item}: {e}")
            continue
        summary["processed"] += 1
        summary["records"] += records
        summary["outputs"].append(item_dir)
        cfg.log(2, f"processed {item} -> {marker} ({records} records)")
    if failures:
        summary["failures"] = failures
    cfg.log(2, "{inputs} inputs: {processed} processed, {skipped} skipped, {failed} failed, {records} records".format(**summary))
    if summary["failed"] and not (summary["processed"] + summary["skipped"]):
        return finish("nothing", 1)
    if summary["failed"]:
        return finish("partial", 3)
    return finish("ok", 0)


def usage() -> None:
    sys.stderr.write("usage: plaso-entry.py log2timeline|psort|image_export   (env-driven batch)\n"
                     "       plaso-entry.py <log2timeline|psort|image_export|pinfo|psteal|python3> <args...>   (pass-through)\n"
                     "       plaso-entry.py --version | --print-contract\n")


def main() -> int:
    argv = sys.argv[1:]
    if len(argv) == 1 and argv[0].lstrip("-") == "version":
        print(f"{TOOL} {version()}")
        return 0
    if len(argv) == 1 and argv[0].lstrip("-") == "print-contract":
        with open(CONTRACT) as fh:
            sys.stdout.write(fh.read())
        return 0
    if len(argv) == 1 and argv[0] in SUBTOOLS:
        return batch(argv[0], os.environ, sys.stdout)
    if argv and argv[0] in PASSTHROUGH:
        os.execvp(argv[0], argv)
    usage()
    if argv:
        error = f"{argv[0]!r} is neither a sub-tool nor an allowed pass-through tool"
    else:
        error = "no sub-tool named (log2timeline|psort|image_export)"
    summary = {"tool": TOOL, "subtool": "", "version": version(), "status": "config_error", "inputs": 0,
               "processed": 0, "skipped": 0, "failed": 0, "records": 0, "outputs": [], "error": error, "exit": 2,
               "started": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "duration_s": 0.0}
    print(json.dumps(summary, separators=(",", ":")))
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
