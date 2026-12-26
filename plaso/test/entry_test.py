#!/usr/bin/env python3
"""test/entry_test.py — host-side tests of the plaso-entry dispatcher's batch
loop (no plaso needed): stub log2timeline/psort/image_export scripts on PATH
stand in for the tools, so discovery, per-item folders, the index marker,
idempotency, FORCE, the config-error and partial exits are all exercised.

    python3 plaso/test/entry_test.py
"""
import hashlib
import io
import json
import os
import shutil
import stat
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.dirname(HERE))
import importlib.util  # noqa: E402

spec = importlib.util.spec_from_file_location("plaso_entry", os.path.join(os.path.dirname(HERE), "plaso-entry.py"))
entry = importlib.util.module_from_spec(spec)
spec.loader.exec_module(entry)

STUB_L2T = """#!/bin/sh
# stub log2timeline: the storage file is the last-but-one argument's value
out=""
while [ $# -gt 0 ]; do
  case "$1" in --storage-file) out="$2"; shift ;; esac
  src="$1"; shift
done
case "$src" in *fail*) echo "boom" >&2; exit 1 ;; esac
printf 'plaso-storage' > "$out"
"""
# stub gomount: identify answers by name (uac-* is a collection, broken* is
# unreadable, anything else is not one); materialise stages a host root for
# volume 1 and a bodyfile for volume 2. Every call is logged with its TMPDIR.
STUB_GOMOUNT = """#!/bin/sh
printf '%s TMPDIR=%s\\n' "$*" "$TMPDIR" >> "$GOMOUNT_CALLS"
case "$1" in
identify)
  case "$2" in
    *uac-*) printf '{"volumes":[{"volume":1,"source":"[root]","fstype":"uac"},{"volume":2,"source":"uac","fstype":"uac-meta"}]}' ;;
    *broken*) echo "gomount: open image: unexpected EOF" >&2; exit 1 ;;
    *) printf '{"volumes":[]}' ;;
  esac ;;
materialise)
  out=""; vol=""
  while [ $# -gt 0 ]; do case "$1" in --out) out="$2"; shift ;; --volume) vol="$2"; shift ;; esac; shift; done
  mkdir -p "$out"
  if [ "$vol" = 1 ]; then
    mkdir -p "$out/etc" "$out/var/log"
    printf 'ID=debian\\n' > "$out/etc/os-release"
    printf 'Jan  1 00:00:01 web01 sshd[1]: Accepted password\\n' > "$out/var/log/auth.log"
    echo '{"tool":"gomount","subtool":"materialise","status":"ok","inputs":1,"processed":1,"records":2,"exit":0}'
  else
    mkdir -p "$out/bodyfile"
    printf '0|/etc/passwd|1|-rw-r--r--|0|0|10|1|2|3|4\\n' > "$out/bodyfile/bodyfile.txt"
    echo '{"tool":"gomount","subtool":"materialise","status":"ok","inputs":1,"processed":1,"records":1,"exit":0}'
  fi ;;
esac
"""
# stub log2timeline for a staged collection: the source must hold the host
# root and the bodyfile while it runs; its argv is recorded
STUB_L2T_UAC = """#!/bin/sh
printf '%s\\n' "$@" > "$L2T_ARGV"
out=""
while [ $# -gt 0 ]; do
  case "$1" in --storage-file) out="$2"; shift ;; esac
  src="$1"; shift
done
[ -f "$src/etc/os-release" ] && [ -f "$src/[uac]/bodyfile/bodyfile.txt" ] || { echo "stage incomplete: $src" >&2; exit 9; }
printf 'plaso-storage' > "$out"
"""
STUB_PSORT = """#!/bin/sh
out=""
while [ $# -gt 0 ]; do
  case "$1" in -w) out="$2"; shift ;; esac
  shift
done
printf '{"a":1}\\n{"a":2}\\n{"a":3}\\n' > "$out"
"""
# stub image_export: argparse-strict like the real one — it has no
# --temporary_directory (log2timeline/psort do), so that flag is exit 2; the
# export lands under -w, and the scratch dir the entry hands it via TMPDIR is
# recorded so the test can see it points at the work dir
STUB_IMAGE_EXPORT = """#!/bin/sh
out=""
argv="$*"
while [ $# -gt 0 ]; do
  case "$1" in
    --temporary_directory|--temporary-directory) echo "image_export: error: unrecognized arguments: $1" >&2; exit 2 ;;
    -w) out="$2"; shift ;;
  esac
  shift
done
mkdir -p "$out/Windows/System32/winevt/Logs"
printf 'evtx' > "$out/Windows/System32/winevt/Logs/System.evtx"
printf '%s' "$TMPDIR" > "$out/.tmpdir"
printf '%s' "$argv" > "$out/.argv"
"""


class EntryTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp()
        self.bin = os.path.join(self.tmp, "bin")
        os.makedirs(self.bin)
        for name, body in (("log2timeline", STUB_L2T), ("psort", STUB_PSORT), ("image_export", STUB_IMAGE_EXPORT)):
            p = os.path.join(self.bin, name)
            with open(p, "w") as fh:
                fh.write(body)
            os.chmod(p, os.stat(p).st_mode | stat.S_IEXEC)
        self.old_path = os.environ["PATH"]
        os.environ["PATH"] = self.bin + os.pathsep + self.old_path
        self.inp = os.path.join(self.tmp, "in")
        self.out = os.path.join(self.tmp, "out")
        os.makedirs(self.inp)

    def tearDown(self):
        os.environ["PATH"] = self.old_path
        shutil.rmtree(self.tmp, ignore_errors=True)

    def run_batch(self, sub, **env):
        base = {f"PLASO_{sub.upper()}_INPUT_DIR": self.inp, f"PLASO_{sub.upper()}_OUT_DIR": self.out,
                f"PLASO_{sub.upper()}_WORK_DIR": os.path.join(self.tmp, "work")}
        base.update(env)
        buf = io.StringIO()
        code = entry.batch(sub, base, buf)
        raw = buf.getvalue()
        self.assertEqual(raw.count("\n"), 1, f"stdout must be one line: {raw!r}")
        summary = json.loads(raw)
        self.assertEqual(summary["exit"], code)
        self.assertEqual(summary["tool"], "plaso")
        self.assertEqual(summary["subtool"], sub)
        for key in ("version", "status", "inputs", "processed", "skipped", "failed", "records", "outputs", "started", "duration_s"):
            self.assertIn(key, summary)
        return code, summary

    def test_log2timeline_lifecycle(self):
        os.makedirs(os.path.join(self.inp, "hostA"))
        with open(os.path.join(self.inp, "hostA", "f.txt"), "w") as fh:
            fh.write("x")
        with open(os.path.join(self.inp, "disk.E01"), "wb") as fh:
            fh.write(b"EVF")
        code, s = self.run_batch("log2timeline")
        self.assertEqual((code, s["status"], s["inputs"], s["processed"]), (0, "ok", 2, 2))
        self.assertTrue(os.path.isfile(os.path.join(self.out, "hostA", "hostA.plaso")))
        # the storage file is named after the item's folder: <item>/<item>.plaso
        self.assertTrue(os.path.isfile(os.path.join(self.out, "disk.E01", "disk.E01.plaso")))
        self.assertTrue(os.path.isfile(os.path.join(self.out, "hostA", "log2timeline.jsonl")))
        # idempotent
        code, s = self.run_batch("log2timeline")
        self.assertEqual((code, s["processed"], s["skipped"]), (0, 0, 2))
        # forced
        code, s = self.run_batch("log2timeline", PLASO_LOG2TIMELINE_FORCE="yes")
        self.assertEqual((code, s["processed"], s["skipped"]), (0, 2, 0))

    def test_psort_renders_beside_log2timelines_storage_file(self):
        # the whole lane: log2timeline into OUT, then psort over OUT into OUT —
        # each timeline lands in its item's own folder, beside <item>.plaso,
        # for a dotted image name too (never in a second <item>_<stem>/ folder)
        os.makedirs(os.path.join(self.inp, "hostA"))
        with open(os.path.join(self.inp, "disk.E01"), "wb") as fh:
            fh.write(b"EVF")
        self.run_batch("log2timeline")
        code, s = self.run_batch("psort", PLASO_PSORT_INPUT_DIR=self.out, PLASO_PSORT_OUT_DIR=self.out)
        self.assertEqual((code, s["processed"]), (0, 2), s)
        self.assertEqual(sorted(os.listdir(self.out)), ["disk.E01", "hostA"])
        for item in ("disk.E01", "hostA"):
            self.assertTrue(os.path.isfile(os.path.join(self.out, item, "timeline.jsonl")), item)

    def test_log2timeline_rerun_drops_a_stale_storage_file(self):
        # an item forced again keeps one storage file: an earlier run's,
        # whatever it was named, goes
        with open(os.path.join(self.inp, "disk.E01"), "wb") as fh:
            fh.write(b"EVF")
        os.makedirs(os.path.join(self.out, "disk.E01"))
        with open(os.path.join(self.out, "disk.E01", "disk.plaso"), "wb") as fh:
            fh.write(b"old")
        code, _ = self.run_batch("log2timeline", PLASO_LOG2TIMELINE_FORCE="1")
        self.assertEqual(code, 0)
        self.assertEqual(sorted(f for f in os.listdir(os.path.join(self.out, "disk.E01")) if f.endswith(".plaso")),
                         ["disk.E01.plaso"])

    def _uac_fixture(self):
        self.calls = os.path.join(self.tmp, "gomount.calls")
        self.l2t_argv = os.path.join(self.tmp, "l2t.argv")
        os.environ["GOMOUNT_CALLS"], os.environ["L2T_ARGV"] = self.calls, self.l2t_argv
        self.addCleanup(os.environ.pop, "GOMOUNT_CALLS", None)
        self.addCleanup(os.environ.pop, "L2T_ARGV", None)
        for name, body in (("gomount", STUB_GOMOUNT), ("log2timeline", STUB_L2T_UAC)):
            p = os.path.join(self.bin, name)
            with open(p, "w") as fh:
                fh.write(body)
            os.chmod(p, os.stat(p).st_mode | stat.S_IEXEC)
        for f in ("uac-web01-linux-20260101000000.tar.gz", "uac-web01-linux-20260101000000.log",
                  "notes.zip", "broken.tgz"):
            with open(os.path.join(self.inp, f), "wb") as fh:
                fh.write(b"x")

    def test_log2timeline_over_a_uac_collection(self):
        self._uac_fixture()
        work = os.path.join(self.tmp, "work")
        code, s = self.run_batch("log2timeline")
        # the collection is the one item: notes.zip is not a collection,
        # broken.tgz is unreadable, the acquisition log is never a candidate
        self.assertEqual((code, s["status"], s["inputs"], s["processed"]), (0, "ok", 1, 1), s)
        item = "uac-web01-linux-20260101000000.tar.gz"
        self.assertTrue(os.path.isfile(os.path.join(self.out, item, f"{item}.plaso")))
        with open(os.path.join(self.out, item, "log2timeline.jsonl")) as fh:
            index = json.loads(fh.read())
        self.assertEqual((index["source"], index["parsers"]), ("uac", entry.DEFAULT_UAC_PARSERS))
        with open(self.l2t_argv) as fh:
            argv = fh.read().split("\n")
        # the staged host root is the source, under the work dir; the UAC
        # parser expression, and no image-only flags
        self.assertEqual(argv[argv.index("--parsers") + 1], "linux,macos,bodyfile,!filestat")
        self.assertIn(os.path.join(work, "uac-stage", item), argv)
        self.assertNotIn("--partitions", argv)
        # plaso's own log beside the item, never in the (read-only) cwd
        self.assertEqual(argv[argv.index("--logfile") + 1], os.path.join(self.out, item, "log2timeline-plaso.log"))
        self.assertNotIn("--vss-stores", argv)
        # the stage is gone (its root too), and every gomount child spooled on the work dir
        self.assertFalse(os.path.exists(os.path.join(work, "uac-stage")))
        with open(self.calls) as fh:
            calls = fh.read().splitlines()
        self.assertTrue(all(c.endswith(f"TMPDIR={work}") for c in calls), calls)
        archive = os.path.join(self.inp, item)
        self.assertIn(f"materialise --volume 1 --out {os.path.join(work, 'uac-stage', item)} --select * {archive} TMPDIR={work}", calls)
        self.assertIn(f"materialise --volume 2 --out {os.path.join(work, 'uac-stage', item, '[uac]')} "
                      f"--select bodyfile/* {archive} TMPDIR={work}", calls)
        # a rerun skips the collection without identifying it again
        os.remove(self.calls)
        code, s = self.run_batch("log2timeline")
        self.assertEqual((code, s["processed"], s["skipped"]), (0, 0, 1))
        with open(self.calls) as fh:
            self.assertNotIn(item, fh.read())
        # and psort renders its timeline beside the storage file
        code, s = self.run_batch("psort", PLASO_PSORT_INPUT_DIR=self.out, PLASO_PSORT_OUT_DIR=self.out)
        self.assertEqual(code, 0, s)
        self.assertTrue(os.path.isfile(os.path.join(self.out, item, "timeline.jsonl")))

    def test_log2timeline_uac_parsers_override(self):
        self._uac_fixture()
        code, _ = self.run_batch("log2timeline", PLASO_LOG2TIMELINE_UAC_PARSERS="linux",
                                 PLASO_LOG2TIMELINE_PARSERS="win7")
        self.assertEqual(code, 0)
        with open(self.l2t_argv) as fh:
            argv = fh.read().split("\n")
        self.assertEqual(argv[argv.index("--parsers") + 1], "linux")

    def test_log2timeline_unreadable_collection_fails_the_item(self):
        # identify confirmed it, but materialise cannot read it: a failed item
        # (the batch carries on), and no stage is left behind
        self._uac_fixture()
        body = STUB_GOMOUNT.replace('materialise)\n', 'materialise)\n  echo \'{"status":"partial","processed":0,"failed":1,"records":0,"failures":[{"item":"x","error":"uac: truncated"}],"exit":3}\'; exit 3\n', 1)
        with open(os.path.join(self.bin, "gomount"), "w") as fh:
            fh.write(body)
        code, s = self.run_batch("log2timeline")
        self.assertEqual((code, s["status"], s["failed"]), (1, "nothing", 1), s)
        self.assertIn("truncated", s["failures"][0]["error"])
        self.assertFalse(os.path.exists(os.path.join(self.tmp, "work", "uac-stage")))

    def test_partial_and_nothing(self):
        os.makedirs(os.path.join(self.inp, "good"))
        os.makedirs(os.path.join(self.inp, "fail-me"))
        code, s = self.run_batch("log2timeline")
        self.assertEqual((code, s["status"], s["failed"]), (3, "partial", 1))
        self.assertEqual(len(s["failures"]), 1)
        self.assertFalse(os.path.exists(os.path.join(self.out, "fail-me", "log2timeline.jsonl")))
        shutil.rmtree(os.path.join(self.inp, "good"))
        shutil.rmtree(self.out)
        code, s = self.run_batch("log2timeline")
        self.assertEqual((code, s["status"]), (1, "nothing"))
        shutil.rmtree(os.path.join(self.inp, "fail-me"))
        code, s = self.run_batch("log2timeline")
        self.assertEqual((code, s["status"], s["inputs"]), (1, "nothing", 0))

    def test_psort_counts_records(self):
        with open(os.path.join(self.inp, "case.plaso"), "wb") as fh:
            fh.write(b"plaso-storage")
        code, s = self.run_batch("psort")
        self.assertEqual((code, s["records"]), (0, 3))
        self.assertTrue(os.path.isfile(os.path.join(self.out, "case", "timeline.jsonl")))

    def test_image_export_argv_and_scratch(self):
        with open(os.path.join(self.inp, "disk.E01"), "wb") as fh:
            fh.write(b"EVF")
        code, s = self.run_batch("image_export")
        self.assertEqual((code, s["status"], s["inputs"], s["processed"], s["failed"]), (0, "ok", 1, 1, 0), s)
        export = os.path.join(self.out, "disk.E01", "export")
        self.assertTrue(os.path.isfile(os.path.join(export, "Windows", "System32", "winevt", "Logs", "System.evtx")))
        self.assertTrue(os.path.isfile(os.path.join(self.out, "disk.E01", "image_export.jsonl")))
        with open(os.path.join(export, ".tmpdir")) as fh:
            self.assertEqual(fh.read(), os.path.join(self.tmp, "work"))
        with open(os.path.join(export, ".argv")) as fh:
            argv = fh.read().split()
        # non-interactive over APFS/LVM images; plaso's own log beside the item
        # (its default is ./<tool>-<ts>.log.gz in the read-only rootfs)
        self.assertEqual(argv[argv.index("--volumes") + 1], "all")
        self.assertEqual(argv[argv.index("--logfile") + 1],
                         os.path.join(self.out, "disk.E01", "image_export-plaso.log"))
        # the env block drives it: a volume list passes through; empty means the default (all)
        code, s = self.run_batch("image_export", PLASO_IMAGE_EXPORT_FORCE="1", PLASO_IMAGE_EXPORT_VOLUMES="1,3..5")
        with open(os.path.join(export, ".argv")) as fh:
            argv = fh.read().split()
        self.assertEqual((code, argv[argv.index("--volumes") + 1]), (0, "1,3..5"))
        code, s = self.run_batch("image_export", PLASO_IMAGE_EXPORT_FORCE="1", PLASO_IMAGE_EXPORT_VOLUMES="")
        with open(os.path.join(export, ".argv")) as fh:
            argv = fh.read().split()
        self.assertEqual((code, argv[argv.index("--volumes") + 1]), (0, "all"))

    def test_config_errors(self):
        for env in ({"PLASO_PSORT_INPUT_DIR": os.path.join(self.tmp, "nope")},
                    {"PLASO_PSORT_FORCE": "maybe"},
                    {"PLASO_PSORT_LOG_LEVEL": "loud"},
                    {"PLASO_PSORT_OUT_DIR": os.path.join(self.inp, "x", "y") if False else "/proc/none/out"}):
            code, s = self.run_batch("psort", **env)
            self.assertEqual((code, s["status"]), (2, "config_error"), env)
            self.assertIn("error", s)

    def test_item_name(self):
        self.assertEqual(entry.item_name("/in", "/in/a/b c/$MFT"), "a_b_c_$MFT")
        self.assertEqual(entry.item_name("/in", "/elsewhere/x"), "x")

    def test_no_two_items_share_a_folder(self):
        # the names the Go tools give (gopinfo's toolkit.FoldNames, DeezzDetections)
        items = ["/in/a b.dd", "/in/a_b.dd", "/in/alone.dd"]
        names = entry.item_names("/in", items, entry.item_name)
        self.assertEqual(names["/in/alone.dd"], "alone.dd")
        for item in items[:2]:
            digest = hashlib.sha256(item[len("/in"):].encode()).hexdigest()[:32]
            self.assertEqual(names[item], f"a_b.dd-{digest}")
        # an item that is called what another one becomes, and names too long to carry the hash
        taken = "/in/" + names[items[0]]
        for more in ([*items, taken], ["/in/" + "é" * 120 + " x", "/in/" + "é" * 120 + "_x"]):
            names = entry.item_names("/in", more, entry.item_name)
            self.assertEqual(len(set(names.values())), len(more), names)
        self.assertTrue(all(len(n.encode()) <= entry.MAX_NAME for n in names.values()), names)

    def test_every_image_is_read(self):
        for name in ("a b.dd", "a_b.dd"):
            with open(os.path.join(self.inp, name), "wb") as fh:
                fh.write(b"disk")
        code, s = self.run_batch("log2timeline")
        self.assertEqual((code, s["processed"], s["skipped"]), (0, 2, 0), s)
        self.assertEqual(len(set(s["outputs"])), 2, s)

    def test_psort_item_name(self):
        # the extension goes; a same-named folder (log2timeline's own layout) collapses to the folder
        self.assertEqual(entry.psort_item_name("/in", "/in/img.E01/img.E01.plaso"), "img.E01")
        self.assertEqual(entry.psort_item_name("/in", "/in/case-a/img.E01/img.E01.plaso"), "case-a_img.E01")
        self.assertEqual(entry.psort_item_name("/in", "/in/storage/other.plaso"), "storage_other")
        self.assertEqual(entry.psort_item_name("/in", "/in/x y/host/OTHER.PLASO"), "x_y_host_OTHER")
        self.assertEqual(entry.psort_item_name("/in", "/elsewhere/img.plaso"), "img")

    def test_psort_renders_beside_the_storage_file(self):
        # log2timeline wrote <out>/<item>/<item>.plaso; psort over that root, into that
        # root, lands timeline.jsonl in the same <item>/ folder (no <item>_<item>.plaso/)
        os.makedirs(os.path.join(self.inp, "img.E01"))
        with open(os.path.join(self.inp, "img.E01", "img.E01.plaso"), "wb") as fh:
            fh.write(b"plaso-storage")
        code, s = self.run_batch("psort", PLASO_PSORT_OUT_DIR=self.inp)
        self.assertEqual(code, 0, s)
        self.assertTrue(os.path.isfile(os.path.join(self.inp, "img.E01", "timeline.jsonl")))
        self.assertTrue(os.path.isfile(os.path.join(self.inp, "img.E01", "psort.jsonl")))
        self.assertFalse(os.path.exists(os.path.join(self.inp, "img.E01_img.E01.plaso")))


if __name__ == "__main__":
    unittest.main(verbosity=1)
