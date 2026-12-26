# `get-sybers/gowindowlicker` — the Windows artefact matrix as one structured binary

Every Windows Go parser is a package of this module and a sub-tool of this
single static binary — the multi-tool dispatcher shape of
[docs/framework/04 §4.3](../docs/framework/04-self-orchestration.md). It is
the **only** shipped shape: the parsers live here as packages, and there are
no standalone per-parser binaries or images. gowindowlicker *is* the
Windows tool.

**Each parser keeps its canonical tool name, its `<SUBTOOL>_*` env block,
its record shapes and its record-file name** (`goprefetch.jsonl`,
`gore.jsonl`, `goevtx.jsonl`, …) — the interface byakugan and the pipeline
consume. One binary, one image, one run, one structured output tree, one
JSON summary line.

## The sub-tool is the parameter

```text
gowindowlicker                     every parser (the default sweep)
gowindowlicker <subtool>           one parser's env-driven batch mode, under
                                   its canonical <SUBTOOL>_* block
gowindowlicker <subtool> <args>    that parser's argv debug pass-through
gowindowlicker --version | --print-contract
```

`lick` stays accepted as the explicit word for the default run. The calling
vocabulary is the sub-tool names — there is **no stream or model-word
vocabulary** — and there is no layered knowledge store: the Windows
artefacts are self-contained, so every sub-run is independent and the sweep
has no layers.

Sub-tools — each one a package of this module with its own README
documenting what it parses, its `<SUBTOOL>_*` env block and its record
shapes:

| Sub-tool | Parses |
| --- | --- |
| [`goprefetch`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/prefetch/README.md) | Windows Prefetch: XP→Win11 `.pf`, MAM decompression in pure Go |
| [`goese`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/ese/README.md) | ESE databases: SRUM `SRUDB.dat` (IdMap/SID enrichment) and SUM `Current.mdb` |
| [`gorb`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/rb/README.md) | Recycle Bin `$I` records, v1 + v2 |
| [`gomft`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/mft/README.md) | raw `$MFT`: MACB from 0x10 + 0x30, ADS, full paths |
| [`goamcache`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/amcache/README.md) | `Amcache.hve`, with `.LOG` replay |
| [`goappcompat`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/appcompat/README.md) | ShimCache from SYSTEM hives, with `.LOG` replay |
| [`goevtx`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/evtx/README.md) | `.evtx` event logs → the JSON record shape byakugan's evtx maps consume |
| [`gore`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/re/README.md) | batch-driven registry key/value dumps (bundled `/batch/default.reb`) |
| [`gosbe`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/sbe/README.md) | ShellBags (BagMRU) with reconstructed paths |
| [`gole`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/le/README.md) | `.lnk` shell links |
| [`gojle`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/jle/README.md) | AutomaticDestinations jump lists |
| [`gowxt`](https://github.com/Get-Sybers/gowindowlicker/-/blob/main/wxt/README.md) | Windows Timeline ActivitiesCache.db |

All parsing is content-driven where the artefact allows it, so one evidence
tree — a mounted image root, a `gomount materialise` tree, or a staged
export — feeds every parser without routing.

## Input

The evidence tree at `GOWINDOWLICKER_INPUT_DIR` (default `/input`), mounted
read-only and shared by every sub-run.

## Env (the sweep)

| Variable | Default | Meaning |
| --- | --- | --- |
| `GOWINDOWLICKER_INPUT_DIR` | `/input` | evidence tree, recursed read-only, shared by every sub-run |
| `GOWINDOWLICKER_OUT_DIR` | `/output` | output root: one `<subtool>/` tree per parser |
| `GOWINDOWLICKER_WORK_DIR` | `/work` | scratch (writable tmpfs), shared by every sub-run; a disk image's artefact sets are pulled here while its parsers run — bind a disk-backed directory for large images |
| `GOWINDOWLICKER_IMAGE` | *(empty)* | run **on a disk image**: its path relative to `INPUT_DIR` (E01/Ex01, raw, VMDK, VHDX, VHD, QCOW2, VDI, DMG (.dmg), sparseimage (.sparseimage)). The baked-in [gomount](../gomount) pulls every parser's artefact set (`windows-core`) out of the OS volume into `WORK_DIR`, the parsers run over that, records land under `<OUT_DIR>/<subtool>/<image>/…`, the scratch goes — nothing is exported. Empty = the loose tree itself plus every image directly under it. A sub-tool run reads `<SUBTOOL>_IMAGE` and writes `<OUT_DIR>/<image>/…` |
| `GOWINDOWLICKER_LIVE` | *(empty)* | run **on the live Windows host** (the `live` word is the same): `1/true/yes/on/auto` take the system drive, a drive letter (`C` or `C:`) names a volume. Every parser's artefact set (`windows-core`) is read off the raw NTFS volume (`\\.\C:`) by go-ntfs — so files the OS holds open are collected from their clusters — into `WORK_DIR`, the parsers run over that, records land under `<OUT_DIR>/<subtool>/live/…`, the scratch goes — nothing is written back. Read-only, **Windows only**, Administrator required; mutually exclusive with `GOWINDOWLICKER_IMAGE`. A sub-tool run reads `<SUBTOOL>_LIVE` and writes `<OUT_DIR>/live/…` |
| `GOWINDOWLICKER_FORCE` | `0` | `1/true/yes/on`: rerun items that already have valid output, in every sub-run |
| `GOWINDOWLICKER_LOG_LEVEL` | `info` | `error\|warn\|info\|debug`, stderr only, applied to every sub-run |

A single-parser sub-run (`gowindowlicker gorb`) ignores the
`GOWINDOWLICKER_*` block and reads that tool's canonical `<SUBTOOL>_*`
variables instead (`GORB_INPUT_DIR`, `GORB_OUT_DIR`, …) — each parser
package's README documents its block. Under the sweep a sub-tool's own
non-reserved variables fall through untouched: **format stays per parser**
(`GORB_FORMAT=csv` beside the sweep is honoured; three of the twelve are
JSONL-only), and `GORE_BATCH` keeps selecting gore's `.reb` definition
(default: the bundled `/batch/default.reb`).

## Output

The sweep (bare or `lick`) writes one structured tree under
`GOWINDOWLICKER_OUT_DIR`:

```text
<OUT_DIR>/<subtool>/<asset-id>.jsonl   per parser, all of its records for one asset
```

`<asset-id>` is the serial number of the image's disk, else the GUID of its volume, its
hash or its name; two images whose names become one have a hash of their path behind it.
The source of a record is its `Origin.Path`. CSV files (`<SUBTOOL>_FORMAT=csv`) keep a
folder for each artefact, those of an image in a folder with its name.

It prints **one** aggregate JSON summary line with every sub-tool's own
summary embedded under `subtools` (plus the roll-up counters, `status`,
`exit`). A single-parser sub-run prints that parser's ordinary summary line
and writes as its own README declares.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | success — every sub-run succeeded (or was already up-to-date) |
| 1 | nothing produced — no sub-run found anything to parse |
| 2 | config error — any sub-run hit a bad variable / missing input / unwritable output |
| 3 | partial — work was produced but at least one item or sub-run failed |

Roll-up order: any config error → 2; else any partial → 3; else any work → 0;
else 1.

## Run

```sh
docker build -t get-sybers/gowindowlicker:latest -f gowindowlicker/Dockerfile gowindowlicker
docker run --rm --cap-drop ALL --security-opt no-new-privileges --network none \
  --read-only --tmpfs /work:rw,nosuid,nodev,uid=2000,gid=2000 \
  -v "$PWD/in:/input:ro" -v "$PWD/out:/output" \
  get-sybers/gowindowlicker:latest              # every parser (the default)
```

Scoped, the sub-tool is the only thing that changes:

```sh
docker run --rm … get-sybers/gowindowlicker:latest gorb
```

(The module lives in [its own repository](https://github.com/Get-Sybers/gowindowlicker)
and is imported as a published module at image build; the shared batch
runtime is [gopinfo](https://github.com/Get-Sybers/gopinfo)'s `batch/` package.)

## argv pass-through (debug only)

`gowindowlicker <subtool> <args>` hands the rest of the command line to that
parser's own argv debug mode: `-f FILE | -d DIR | --tar` (a `gomount stream`
tar on stdin) and each parser's own flags; records stream to stdout — see
each package README for its exact flags. `--version` prints the version;
`--print-contract` prints [`contract.yml`](contract.yml).

`test/contract_test.sh` builds the image (or the host binary under
`CONTRACT_LOCAL=1`), assembles one evidence tree from the packages'
committed `testdata/`, and asserts the sweep, idempotency, the config-error
exit, the argv pass-through and a single-subtool run.
