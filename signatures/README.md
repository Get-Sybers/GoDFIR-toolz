# `get-sybers/signatures` — the detection lane in one image

One hardened image for the whole detection lane: **YARA** (built from its
release tag, `YARA_VERSION` + `YARA_COMMIT`) **+ Suricata** (from Debian's
backports, which carry upstream's newest release)
**+ Hayabusa** (pinned release zip, sha256-verified at build time —
`HAYABUSA_VERSION` + `HB_SHA_*` build args; the build asserts the baked binary
is that version and provides `dfir-timeline`) **+ Zircolite** (the pinned
[Zircolite](https://github.com/wagga40/Zircolite) release bundle, the same way:
`ZIRCOLITE_VERSION` + `ZC_SHA_*`; the build runs it and checks its rulesets) **+ the gomount→goyara
userspace NTFS scan pipe** ([goyara](https://github.com/Get-Sybers/DeezzDetections/blob/main/goyara/README.md)
links libyara through cgo and has no image of its
own). The DetectRaptor YARA merge and the ET Open Suricata ruleset are baked
at build time — their terms: [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md).
`sh`/`dash` stay as a declared deviation for the legacy
per-file YARA loop (`/opt/dxdfir/scan-list.sh`); bash, python, ansible, apt,
pip, sudo and setuid binaries are gone and the image runs as uid 2000.

The lane's own code, signatures-entry, goyara, the rule importers and
`scan-list.sh`, lives in [DeezzDetections](https://github.com/Get-Sybers/DeezzDetections).
The build installs it from that repository's releases (`TOOL_VERSION`,
`GOYARA_VERSION`), as it does gomount, and stops when [`contract.yml`](contract.yml)
here says something else than the one that release of signatures-entry carries.

The ENTRYPOINT is **signatures-entry**, a static Go dispatcher on the shared
batch runtime ([`contract.yml`](contract.yml)): named with a sub-tool and
nothing else, it self-orchestrates that sub-tool from the sub-tool's own env
block and prints one JSON summary line.

```text
signatures-entry yara       staged trees   -> YARA hits per target
signatures-entry suricata   captures       -> EVE JSON per capture
signatures-entry hayabusa   .evtx trees    -> sigma detections per tree
signatures-entry scan       disk images,   -> gomount stream | goyara hits per image
                            UAC collections   (per collection: its host's files)
signatures-entry zircolite  hosts, disk    -> Zircolite Sigma detections per host
                            images, UAC       (Windows .evtx, Linux auditd and
                            collections        Sysmon for Linux)
                            or Go parser   -> per asset, SigmaHQ fitted onto the
                            records           records (SOURCE=records)
```

## Input

Each sub-tool walks its own `SIGNATURES_<SUBTOOL>_INPUT_DIR` (default
`/input`, mounted read-only):

- `yara`: every immediate child of the input root (a staged tree or a single file) is one scan target, scanned recursively.
- `suricata`: every `*.pcap`/`*.pcapng`/`*.cap` anywhere under the tree is one item.
- `hayabusa`: every immediate subdirectory holding `.evtx` files (anywhere below it) is one item; when the root itself holds `.evtx` files directly, the root is the single item.
- `scan`: every disk image (`.E01 .Ex01 .raw .dd .img .vmdk .vhd .vhdx .001 .bin`) is one item, and so is
  every **UAC collection**: the `.tar.gz`/`.tgz`/`.tar`/`.zip` the
  [Unix-like Artifacts Collector](https://github.com/tclahr/uac) writes, confirmed by
  `gomount identify` (a volume of fstype `uac`). gomount reads its `[root]/` tree, the host's
  files, as the root volume, so it streams through goyara exactly like an image's. A zip or tar
  of anything else is skipped (and said so on stderr). A collection whose `scan.jsonl` already
  exists is taken without a second identify, except under `FORCE`. Every gomount child gets
  `TMPDIR=<WORK_DIR>`: a gzip'd collection is decompressed into a spool there.
- `zircolite` (records mode: see below, one item per evidence asset of a Go
  parser output root): one item per **host**: every immediate subdirectory holding a log Zircolite
  reads (Windows `*.evtx`; Linux auditd `audit.log*`; Sysmon for Linux in `syslog*` or
  `messages*`), plus every disk image and every UAC collection (confirmed as `scan` does)
  directly under the root; when the root itself holds such a log directly, the root is the
  single item. A Linux root tree's logs are read under its `var/log`, so a stray
  `audit.log` elsewhere in the tree is not the host's. For an image or a collection the
  baked gomount pulls the Windows event logs (`--set winevt`) and the Linux
  `var/log/audit/*`, `var/log/syslog*` and `var/log/messages*` into `<WORK_DIR>`; the
  scratch goes when the item ends.

## Env

Every sub-tool reads the reserved variables under its own prefix, plus `_ARGS`
(extra argv appended to the tool's command line, space-separated):

| Variable | Default | Meaning |
| --- | --- | --- |
| `SIGNATURES_<SUBTOOL>_INPUT_DIR` | `/input` | the sub-tool's input tree |
| `SIGNATURES_<SUBTOOL>_OUT_DIR` | `/output` | output root, one folder per item |
| `SIGNATURES_<SUBTOOL>_WORK_DIR` | `/work` | scratch (writable tmpfs) |
| `SIGNATURES_<SUBTOOL>_FORCE` | `0` | `1/true/yes/on`: rerun items that already have valid output |
| `SIGNATURES_<SUBTOOL>_FORMAT` | `json` | record format; `json` (JSONL) is the only format |
| `SIGNATURES_<SUBTOOL>_ARGS` | *(empty)* | extra argv for the tool |
| `SIGNATURES_<SUBTOOL>_LOG_LEVEL` | `info` | `error\|warn\|info\|debug`, stderr only |

`yara` — `SIGNATURES_YARA_INPUT_DIR`, `SIGNATURES_YARA_OUT_DIR`,
`SIGNATURES_YARA_WORK_DIR`, `SIGNATURES_YARA_FORCE`, `SIGNATURES_YARA_FORMAT`,
`SIGNATURES_YARA_ARGS`, `SIGNATURES_YARA_LOG_LEVEL`, and:

| Variable | Default | Meaning |
| --- | --- | --- |
| `SIGNATURES_YARA_RULES` | `/opt/dxdfir/yara-rules/detectraptor/detectraptor.yar` | the ruleset; a mounted operator ruleset overrides the baked DetectRaptor merge |

Each target is scanned with `yara -w -s -N -r <rules> <target>`; match and
no-match both succeed, any yara error fails the item.

`suricata` — `SIGNATURES_SURICATA_INPUT_DIR`, `SIGNATURES_SURICATA_OUT_DIR`,
`SIGNATURES_SURICATA_WORK_DIR`, `SIGNATURES_SURICATA_FORCE`,
`SIGNATURES_SURICATA_FORMAT`, `SIGNATURES_SURICATA_ARGS`,
`SIGNATURES_SURICATA_LOG_LEVEL`, and:

| Variable | Default | Meaning |
| --- | --- | --- |
| `SIGNATURES_SURICATA_RULES` | `/opt/dxdfir/suricata-rules/suricata.rules` | the ruleset (`-S`); a mounted file overrides the baked ET Open merge |
| `SIGNATURES_SURICATA_SET` | *(empty)* | comma- or space-separated `key=value` tuning entries passed as `--set` (`HOME_NET=…`) |

Each capture is replayed with `suricata -r <capture> -l <item dir> -k none -S
<rules> --set unix-command.enabled=no [--set …]`. Under a read-only rootfs
suricata also needs writable `/var/run/suricata` and `/var/log/suricata`
(tmpfs).

`hayabusa` — `SIGNATURES_HAYABUSA_INPUT_DIR`, `SIGNATURES_HAYABUSA_OUT_DIR`,
`SIGNATURES_HAYABUSA_WORK_DIR`, `SIGNATURES_HAYABUSA_FORCE`,
`SIGNATURES_HAYABUSA_FORMAT`, `SIGNATURES_HAYABUSA_ARGS`,
`SIGNATURES_HAYABUSA_LOG_LEVEL`, and:

| Variable | Default | Meaning |
| --- | --- | --- |
| `SIGNATURES_HAYABUSA_RULES` | `/opt/dxdfir/hayabusa/rules` | the sigma rules directory; a mounted directory overrides the baked set |
| `SIGNATURES_HAYABUSA_PROFILE` | `verbose` | output profile; `verbose` carries the MITRE ATT&CK columns |

Each item runs `hayabusa dfir-timeline --directory <item> --output
<item dir>/timeline.jsonl --output-type jsonl --profile <profile> --no-wizard
--enable-sacl-rules --utc --quiet --quiet-errors --rules <rules>` from the baked
hayabusa home (`dfir-timeline` is hayabusa 4's one timeline command;
`--enable-sacl-rules` keeps the rules that need file or registry auditing, which
hayabusa leaves out unless asked; `--quiet-errors` keeps
hayabusa from saving an error log under its home's `logs/`, read-only in the
image, which would abort the scan on an unreadable `.evtx`). An image with no
`.evtx` (a Linux or Mac disk) is an empty timeline, not a failure: hayabusa
is not run (it exits 1 on a tree with no `.evtx`).

`zircolite` — `SIGNATURES_ZIRCOLITE_INPUT_DIR`, `SIGNATURES_ZIRCOLITE_OUT_DIR`,
`SIGNATURES_ZIRCOLITE_WORK_DIR`, `SIGNATURES_ZIRCOLITE_FORCE`,
`SIGNATURES_ZIRCOLITE_FORMAT`, `SIGNATURES_ZIRCOLITE_ARGS`,
`SIGNATURES_ZIRCOLITE_LOG_LEVEL`, and:

| Variable | Default | Meaning |
| --- | --- | --- |
| `SIGNATURES_ZIRCOLITE_SOURCE` | `raw` | `raw`: the logs themselves, read by Zircolite's own parsers; `records`: what the Go parsers already emitted (below); anything else is a config error |
| `SIGNATURES_ZIRCOLITE_RECORDS_RULES` | `/opt/dxdfir/zircolite/records` | records mode: the rulesets and `records.json` manifest `sigma_records.py` writes; a mounted directory it built from other Sigma overrides the baked one |
| `SIGNATURES_ZIRCOLITE_WINDOWS_RULESET` | `/opt/dxdfir/zircolite/rules/rules_windows_merged.json` | the ruleset for `.evtx`: Zircolite's default (SigmaHQ, Sysmon and the generic Windows channels); any `rules_*_windows_*.json` the bundle ships, or a mounted one |
| `SIGNATURES_ZIRCOLITE_LINUX_RULESET` | `/opt/dxdfir/zircolite/rules/rules_linux.json` | the ruleset for auditd and Sysmon for Linux (SigmaHQ) |
| `SIGNATURES_ZIRCOLITE_RULES` | *(empty)* | a mounted operator ruleset (a Zircolite JSON ruleset, or a Sigma YAML rule or directory Zircolite converts) used for every log family instead of the two above |
| `SIGNATURES_ZIRCOLITE_MIN_LEVEL` | *(empty)* | load only rules at this level and above (`--min-level`): `informational\|low\|medium\|high\|critical`; empty = every level; anything else is a config error |

Each log family present on the host runs with its ruleset, one run per file
glob: `Zircolite --events <tree> [--auditd-input --timefield timestamp |
--sysmon-linux-input] [--file-pattern <glob>] --ruleset <rules> --timeline
<WORK_DIR>/.zircolite-<family>-<n>.jsonl --timeline-scope detections --nolog
-q [--min-level <level>]`, from `<WORK_DIR>` with `TMPDIR` and
`ZIRCOLITE_CACHE_DIR` there (the image is read-only). `--nolog` keeps Zircolite
from writing its own log and `detected_events.json`; the detections-scope
timeline is copied into the item's `zircolite.jsonl` and removed. Zircolite's
exit 0 covers a run with and without detections; any other exit fails the
item. A host with no log Zircolite reads is an empty result, not a failure.

**Records mode** (`SIGNATURES_ZIRCOLITE_SOURCE=records`) runs the same kind
of Sigma over what the Go parsers already emitted, so a host is detected on
whether its raw logs or its parsed records are at hand, or both. The input is
a parser output root in the Go lanes' flat layout,
`<INPUT_DIR>/<sub-tool>/<asset>.jsonl` (godaemonhunter's); every evidence
asset a target's parser wrote records for is one item, a Mac when `golaunchd`
or `gofsevents` wrote records for it, else Linux. Nothing here parses a log:
the parsers do, in their own native field names, and the rules are fitted to
them at image build by [`sigma_records.py`](https://github.com/Get-Sybers/DeezzDetections/blob/main/sigma_records.py). It converts
SigmaHQ, at the revision the bundle's own rulesets come from
(`SIGMA_COMMIT`), with pySigma's SQLite backend through one processing
pipeline per record shape. The pipeline maps the rule's fields onto the
record's (`Image` → `Exe`, `CommandLine` → `Proctitle`, …) and adds the
record-type condition. A rule needing a field the records do not carry is
dropped rather than half-matched, even when that field sits only in a filter.
It writes one ruleset per target and `records.json`:

| Target | Platform | Records (parser) | SigmaHQ rules |
| --- | --- | --- | --- |
| `auditd_exec` | Linux | execve events (`goauditd`: `Exe`, `Proctitle`, `PID`, `PPID`, `Cwd`) | `process_creation` (122) |
| `linux_command` | Linux | sudo and cron command lines (`gosyslog`, `gojournal`), shell history (`goshell`) | `process_creation` reading only the command line (13) |
| `linux_sudo` | Linux | typed sudo lines (`gosyslog`, `gojournal`) | `service: sudo` (1) |
| `linux_keyword_syslog` / `_journal` | Linux | syslog lines and journal entries, routed by the rule's service to the daemon's `Ident` / `Identifier` | keyword rules (26), over Zircolite's full-text column |
| `macos_command` | macOS | shell history (`goshell`) | `process_creation` reading only the command line (7) |

Each target runs once per parser it reads: `Zircolite --events
<INPUT_DIR>/<sub-tool> --jsonl --file-pattern <asset>.jsonl --timefield
EventTime --ruleset <target ruleset>` (then the timeline flags above), and
each row carries `LogType` (the target) and `Parser` (the sub-tool). The
operator `SIGNATURES_ZIRCOLITE_RULES` is raw mode's: in records mode it is a
config error, and other Sigma is fitted by running `sigma_records.py` over it
and mounting the result as `SIGNATURES_ZIRCOLITE_RECORDS_RULES`.

**Coverage across Windows, Linux and macOS.**

| Platform | Raw mode (Zircolite's parsers, its own rulesets) | Records mode (the Go parsers' records, SigmaHQ fitted at build) |
| --- | --- | --- |
| Windows | `.evtx` (Security, System, Sysmon, PowerShell, …): `rules_windows_merged.json` | not yet |
| Linux | auditd (`audit.log*`) and Sysmon for Linux (`syslog*`/`messages*`): `rules_linux.json` | execve events, sudo/cron command lines, shell history, syslog and journal keywords |
| macOS | none: Zircolite has no macOS parser and its rulesets no macOS rules | shell history |

SigmaHQ's 75 macOS rules are 70 `process_creation` and 5 `file_event`
rules over `Image`, `CommandLine`, `ParentImage` and `TargetFilename`. Any
source recording process executions or file creations feeds them, not only
an EDR: they wait on Go parsers that emit such records for a Mac (processes
from UAC's `live_response` listings, file creations from FSEvents). Zircolite's
own rulesets leave macOS out because its rules build has no macOS profile.
Sysmon for Linux detections need Sysmon for Linux installed on the host; a
plain syslog yields nothing in raw mode.

`scan` — `SIGNATURES_SCAN_INPUT_DIR`, `SIGNATURES_SCAN_OUT_DIR`,
`SIGNATURES_SCAN_WORK_DIR`, `SIGNATURES_SCAN_FORCE`, `SIGNATURES_SCAN_FORMAT`,
`SIGNATURES_SCAN_ARGS`, `SIGNATURES_SCAN_LOG_LEVEL`, and:

| Variable | Default | Meaning |
| --- | --- | --- |
| `SIGNATURES_SCAN_RULES` | `/opt/dxdfir/yara-rules/detectraptor/detectraptor.yar` | goyara's ruleset (`--rules`) |
| `SIGNATURES_SCAN_FILTER` | *(empty)* | gomount `--filter` glob over the volume paths to stream; empty = every file |
| `SIGNATURES_SCAN_VOLUME` | `0` | 1-based volume to stream; `0` = gomount's choice (a disk image's largest NTFS volume; a UAC collection's `[root]`) |
| `SIGNATURES_SCAN_MAX_BYTES` | `33554432` | goyara's per-file scan cap in bytes |

Each image runs `gomount stream [--filter …] [--volume N] <image> | goyara
--rules <rules> --json - --max-bytes N` in-process; exit 2 of either (some
files unreadable) is a warning, the hits are kept.

## Output

`<item>` is the input path relative to the sub-tool's `INPUT_DIR` with path
separators and whitespace folded to `_`. The record or index file named after
the sub-tool is written last and marks the item done; an item whose file
exists is skipped on the next run unless `FORCE` is set.

| Sub-tool | Per item | `records` |
| --- | --- | --- |
| `yara` | `<OUT_DIR>/<item>/yara.jsonl` — `{tool, rule, tags, target, strings[{offset,name,data}]}` per hit | hits |
| `suricata` | `<OUT_DIR>/<item>/eve.json` + suricata's own logs + `suricata.jsonl` (index) — `<item>` drops the capture extension (`cap.pcap` → `cap/`; two captures differing only by extension keep their full names) | EVE lines |
| `hayabusa` | `<OUT_DIR>/<item>/timeline.jsonl` + `hayabusa.jsonl` (index) | detections |
| `scan` | `<OUT_DIR>/<item>/scan.jsonl` — goyara's hit records | hits |
| `zircolite` | `<OUT_DIR>/<item>/zircolite.jsonl` (records mode: one folder per asset) — Zircolite's detections-scope timeline rows (`Timestamp`, `Computer`, `Channel`, `EventID`, `RecordID`, `Level`, `RuleTitle`, `Details`, `ExtraFields`, `RuleID`, `Tactics`, `Techniques`, `SourceFile`) plus `LogType` (raw: `evtx`, `auditd`, `sysmon_linux`; records: the target, plus `Parser`); an auditd row's `Computer` is Zircolite's placeholder (auditd carries no host name) | detections |

stdout is exactly one JSON object: `tool`, `subtool`, `version`, `status`,
`inputs`, `processed`, `skipped`, `failed`, `records`, `outputs`, `exit`,
`started`, `duration_s`, plus `failures` (item + error) when something failed
and `error` on a config error. The tools' own output, progress and errors go
to stderr.

## Exit codes

| Code | Status | Meaning |
| --- | --- | --- |
| 0 | `ok` | every item processed, or already up to date |
| 1 | `nothing` | no input found, or every item failed |
| 2 | `config_error` | no sub-tool named, bad variable, missing or unreadable input, unwritable output |
| 3 | `partial` | at least one item processed and at least one failed |

## Run

```sh
docker build -t get-sybers/signatures:latest -f signatures/Dockerfile .
docker run --rm --cap-drop ALL --security-opt no-new-privileges --network none \
  --read-only --tmpfs /tmp:rw,uid=2000,gid=2000 --tmpfs /work:rw,nosuid,nodev,uid=2000,gid=2000 \
  -v "$PWD/staged:/input:ro" -v "$PWD/out:/output" \
  get-sybers/signatures:latest yara
docker run --rm … --tmpfs /var/run/suricata:rw,nosuid,nodev --tmpfs /var/log/suricata:rw,nosuid,nodev \
  -v "$PWD/pcaps:/input:ro" -v "$PWD/out:/output" \
  -e SIGNATURES_SURICATA_SET='HOME_NET=[10.0.0.0/8]' \
  get-sybers/signatures:latest suricata
docker run --rm … -v "$PWD/hosts:/input:ro" -v "$PWD/out:/output" \
  -v "$PWD/scratch:/work" -e SIGNATURES_ZIRCOLITE_MIN_LEVEL=medium \
  get-sybers/signatures:latest zircolite
```

Builds with the repo root as context so `COPY hardening/harden.yml` is in reach.
`test/contract_test.sh` builds the image, runs `yara` over `test/fixtures/`
(a small staged tree), `suricata` over its capture and `hayabusa` over its
`.evtx` tree and `zircolite` over that `.evtx` host beside a synthetic Linux
host (`test/fixtures/linux/`: auditd with a rotation, Sysmon for Linux in
syslog), and asserts the summary line, the exit codes, idempotency, the
config-error exits, that `hayabusa`'s `timeline.jsonl` holds the detections
the summary counts, and that `zircolite` detects in all three log families;
the unit tests in [DeezzDetections](https://github.com/Get-Sybers/DeezzDetections) cover every
sub-tool's discovery and processing with stub tools.

## argv pass-through (debug only)

`signatures-entry <tool> <args…>` execs `yara`, `suricata`, `hayabusa` (the
baked `/opt/dxdfir/hayabusa/hayabusa`, by either name), `zircolite` (the baked
`/opt/dxdfir/zircolite/Zircolite`, by either name), `gomount`, `goyara`,
`/opt/dxdfir/scan-list.sh` or `sh` verbatim with that tool's exit code
(Zircolite runs from `$TMPDIR`, else `/tmp`, since it writes its log into
its working directory and the rootfs is read-only; its cache goes there too
unless `ZIRCOLITE_CACHE_DIR` is set);
`--version` prints the dispatcher's version and `--print-contract` prints
`contract.yml`. Any other first argument is a config error (exit 2).
`/opt/dxdfir/scan-list.sh` is the legacy per-file loop: it reads a mounted
`/list.txt` and scans each file with the mounted `/index.yar`; every file is
scanned even when one fails, and any yara error fails the run.
