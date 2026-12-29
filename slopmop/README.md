# `get-sybers/slopmop` — what an AI agent framework left on a host

[slopMop](https://github.com/Get-Sybers/slopMop) traces the chains AI-enabled
attack campaigns leave behind: what was done, in what order and to what, with
the file and the line that shows it. This image runs it over evidence items: a
disk image or a UAC (Unix-like Artifacts Collector) collection each. `slopmop`
is imported from its published module at build time and links
[gomount](https://github.com/Get-Sybers/gomount), so it reads an image itself:
read-only, nothing mounted, nothing exported, nothing in it executed. FROM
scratch: no shell, no python, no libc.

The image is self-orchestrating and env-driven: with no arguments
**slopmop-run**, a static Go batch entrypoint, reads the environment contract in
[`contract.yml`](contract.yml), runs slopmop once per item under the input tree,
and prints one JSON summary line.

## Input

`SLOPMOP_INPUT_DIR` (default `/input`, mounted read-only) is walked recursively.
An item is

- a **disk image**, by extension: E01/Ex01, raw, VMDK, VHDX, VHD, QCOW2, VDI,
  DMG, sparseimage. An image of several files (`.E02`, `-flat.vmdk`,
  `-s001.vmdk`) counts once. Every volume of it is read.
- a **UAC collection**, by content: the `.tar.gz`, `.tar` or `.zip` that holds a
  host's files under `[root]/`. Those files are read, and not what the collector
  wrote beside them: its hash lists and command output are no trace of an agent.
  An archive of anything else is no item.

## Scope

slopMop traces and raises no alert. It reads every script as one an agent wrote,
so over a whole host it names what the system's own scripts do as well: a clean
Debian root shows account creation, in the scripts of its packages. Where the
place or the time of the intrusion is known, `SLOPMOP_FOLDER`, `SLOPMOP_START`
and `SLOPMOP_STOP` narrow a run to it. An item that has output is skipped, so a
changed scope needs `SLOPMOP_FORCE`.

## Env

| Variable | Default | Meaning |
| --- | --- | --- |
| `SLOPMOP_INPUT_DIR` | `/input` | evidence tree, recursed |
| `SLOPMOP_OUT_DIR` | `/output` | output root, one folder per image or collection |
| `SLOPMOP_WORK_DIR` | `/work` | scratch; a gzip'd collection is unpacked here while it is read, so bind a disk-backed directory for large ones |
| `SLOPMOP_FORCE` | `0` | `1/true/yes/on`: rerun items that already have valid output; one whose file has changed since is rerun without it |
| `SLOPMOP_SOURCE` | *(empty)* | a name for the input tree: runs over several trees into one output root give each its own, so that the same path in two of them is two items |
| `SLOPMOP_FORMAT` | `json` | the record format of `slopmop.jsonl`; `json` is the only one |
| `SLOPMOP_FOLDER` | `/` | the folder read in each item, from the root of a volume, 16 levels down; `*`, `?`, `[...]` and `**` are wildcards (`/Users/*/Downloads`), a volume before a colon keeps the run to it (`p2:/inetpub`) |
| `SLOPMOP_START` | *(empty)* | read only files, and requests of a web-server log, of this time or later: `2026-10-22`, `2026-10-22T09:30:00Z` |
| `SLOPMOP_STOP` | *(empty)* | the same, of this time or earlier; a day is counted to its end |
| `SLOPMOP_INTELFILE` | *(empty)* | the mounted path of a watchlist, JSON or STIX 2.1, to attribute the indicators to |
| `SLOPMOP_CORES` | *(empty)* | percentage of the processors a run may use; empty = all |
| `SLOPMOP_MEMORY` | *(empty)* | percentage of the memory a run tries to stay within; empty = 75 |
| `SLOPMOP_LOG_LEVEL` | `info` | `error\|warn\|info\|debug`, stderr only |

## Output

Per item, `<OUT_DIR>/<item>/` holds the twelve files slopmop saves
([its output schema](https://github.com/Get-Sybers/slopMop/blob/main/docs/02-Output-Schema.md)):
`report.html`, `report.md`, `report.txt`, `files.csv`, `trace.json`,
`intents.csv`, `findings.csv`, `findings.json`, `targeted.json`, `exposure.csv`,
`report.json` and the database `knowledge.db`.

`<item>` is the path relative to `SLOPMOP_INPUT_DIR` without its extension, with
path separators and whitespace folded to `_`:

| File | Folder |
| --- | --- |
| `dc01.E01` | `dc01/` |
| `web-vm/web.vmdk` | `web-vm_web/` |
| `uac-web01-linux-20261022093000.tar.gz` | `uac-web01-linux-20261022093000/` |
| `dc01.vmdk`, beside `dc01.E01` | `dc01-1f3a9c2e/` |

A folder holds the results of one file. The first record of its `slopmop.jsonl`
says which: the path, the size, the modified time and `SLOPMOP_SOURCE`. Where
another file has the name already, a hash follows it, and each file keeps its
folder on every later run. A file whose size or modified time has changed is read
again, so the results of one image never stand for the image put in its place.

Beside them `slopmop.jsonl` holds their rows, one record per line, each under the
name of its class. It is written last and marks the item done:

```json
{"class":"finding","finding":{"finding":"AccountCreation","severity":"high","tactic":"Persistence","first":"2026-10-22T09:05:00Z","attack":"T1136.001"}}
```

| Class | A record is |
| --- | --- |
| `run` | the run itself, first: the version, the file that was read, the folder and the times it was narrowed to, and `incomplete` where the item was read in part |
| `report` | a count of the summary, an impact, a remediation or a mitigation |
| `intent` | an intent of the agent's plan: when it ran and what it did |
| `finding` | an activity, an indicator, a tactic, a known tool or an injected code |
| `targeted` | an address, a host or an email a script names |
| `exposure` | a password, a token, a key, an account or another value the files hold |
| `trace`, `file` | a file that shows something: what it shows; its path, times, SHA-256, volume and inode |

The keys are those of slopMop's schema. A value that does not apply is left out.
A text past 32,000 bytes is cut, and `cut` beside the class names it; the saved
files hold it whole. `trace` and `file` leave out the files that show nothing:
`trace.json` and `files.csv` list every one.

**Secrets stand in the output as they stand in the evidence**: slopMop hides
none, so the output is to be kept as the evidence is.

stdout is exactly one JSON object: `tool`, `version`, `status`, `inputs`,
`processed`, `skipped`, `failed`, `records`, `outputs`, `exit`, `started`,
`duration_s`, plus `failures` (item + error) when something failed, `error` on a
config error, and `incomplete` (item + error) for an image or a collection of
which a part could not be read: what was read is kept. slopmop's progress, its
summary and errors go to stderr.

## Exit codes

| Code | Status | Meaning |
| --- | --- | --- |
| 0 | `ok` | every item read, or already up to date |
| 1 | `nothing` | no item found, or every item failed |
| 2 | `config_error` | bad variable, missing or unreadable input, unwritable output |
| 3 | `partial` | some item failed or was read in part, and at least one was read |

## Run

```sh
docker build -t get-sybers/slopmop:latest slopmop
docker run --rm --cap-drop ALL --security-opt no-new-privileges --network none \
  --read-only --tmpfs /tmp:rw,uid=2000,gid=2000 \
  -v "$PWD/images:/input:ro" -v "$PWD/out:/output" -v "$PWD/work:/work" \
  -e SLOPMOP_START=2026-10-22 \
  get-sybers/slopmop:latest
```

`test/contract_test.sh` builds the image, runs it over `test/fixtures/` (a small
ext4 disk image and a UAC collection of one made-up host; `test/gen_fixtures.sh`
remakes them), and asserts the summary line, the exit code, idempotency, the
config-error exit, what was read of each fixture, and that images of one name and
an image put in the place of another keep their results apart.

## argv pass-through (debug only)

Any argument is handed to the slopmop binary verbatim with slopmop's own exit
code, so `… get-sybers/slopmop -m /input/host7.E01 -inputdir /tmp -outdir
/output/host7 report` behaves exactly like calling slopmop; `--version` prints
the version and `--print-contract` prints `contract.yml`.
