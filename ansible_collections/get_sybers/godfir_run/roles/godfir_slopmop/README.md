# godfir_slopmop

The slopMop lane of [`get_sybers.godfir_run`](../../README.md): disk images, VM
exports and UAC collections -> what an AI agent framework left on the host, by
the `get-sybers/slopmop` image under the `godfir_run` confinement skeleton.
[slopMop](https://github.com/Get-Sybers/slopMop) traces and raises no alert.

It declares one run per **present evidence tree** — a tree left empty or absent
on disk is skipped:

- **disk** and **vm** (`godfir_slopmop_disk_dir`, `godfir_slopmop_vm_dir`): every
  disk image, every volume of it.
- **uac** (`godfir_slopmop_uac_dir`): every UAC collection, known by its content.
  slopMop reads the `[root]/` tree, the host's files, and not what the collector
  wrote beside them.

Each image or collection is one item, read in place: nothing is mounted,
exported or executed. Its folder under `godfir_slopmop_out_dir` has the name of the
file without the extension (`dc01.E01` -> `dc01/`), and a hash behind it where a
file of another tree or container has that name already. It holds slopMop's
report (`report.html`, `.md`, `.txt`), its tables and `slopmop.jsonl`, the rows
of those tables as one record per line. Secrets stand there as they stand in the
evidence.

`godfir_slopmop_work_dir` is required and disk-backed: a gzip'd collection is
unpacked there while it is read, never on the run's 1 GiB tmpfs.

## Scope

slopMop reads every script as one an agent wrote, so over a whole host it names
what the system's own scripts do as well. Where the place or the time of the
intrusion is known, narrow the run:

| Variable | Example |
| --- | --- |
| `godfir_slopmop_folder` | `/Users/*/Downloads`, `p2:/inetpub`, `/srv/**/tasks` |
| `godfir_slopmop_start`, `godfir_slopmop_stop` | `2026-10-22`, `2026-10-22T09:30:00Z` |

An item that has output is skipped, unless its file has changed since: a changed
scope needs `godfir_slopmop_force`.
The first record of `slopmop.jsonl` (`"class":"run"`) says what scope a run had.

`godfir_slopmop_intel_file` mounts a watchlist (JSON or STIX 2.1) to attribute
the indicators to; `godfir_slopmop_cores` and `godfir_slopmop_memory` limit a run
to a percentage of the machine.

Exits 1/3 are tolerated (`godfir_run_require_no_failures: false`; gate on
output): an image slopMop could read only in part keeps what was read, is named
under `incomplete` in the summary line and ends the run as partial. Evidence
*discovery* is the caller's. The lane ships the tool's `contract.yml`.
Variables: `meta/argument_specs.yml`.

## Testing

Offline `godfir_run_build_only` molecule, without a daemon or the real image: it
asserts one run per present tree, each on its own `/work`, and that a scope and a
watchlist reach the container.

```bash
molecule test
```

## License

Apache-2.0.
