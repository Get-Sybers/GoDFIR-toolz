# godfir_signatures

The detection lane of [`get_sybers.godfir_run`](../../README.md): the YARA,
Suricata, Hayabusa, Zircolite and disk-`scan` sub-tools of the `get-sybers/signatures` image
over the evidence trees, under the `godfir_run` confinement skeleton. It declares
one run per **selected sub-tool** and **present evidence tree** — a tree left
empty or absent on disk is skipped.

- **yara** — the loose-files and/or memory trees.
- **suricata** — the PCAP tree.
- **hayabusa** — the loose event-log tree and, on the image, the disk-image and
  VM trees (event logs pulled by the baked gomount into `/work`).
- **scan** — every disk image of the disk-image and VM trees, and every UAC
  collection of the UAC tree (`godfir_signatures_uac_dir`: the
  `.tar.gz`/`.tar`/`.zip` the Unix-like Artifacts Collector writes, confirmed
  by `gomount identify`), streamed through gomount into goyara. A collection
  streams its `[root]/` tree, the host's files, into `yara/<archive>/scan.jsonl`;
  a gzip'd one is spooled on the run's `/work` (`godfir_signatures_work_dir`).
- **zircolite** — Sigma rules over every host it can read, one run per present
  tree: the loose event-log tree, the Linux hosts tree
  (`godfir_signatures_linux_dir`: one folder per host, loose logs or a root
  tree, read under its `var/log`) and, on the image, the disk-image, VM and UAC
  trees. It reads Windows `.evtx` with Zircolite's Windows ruleset, and Linux
  auditd (`audit.log*`) and Sysmon for Linux (`syslog*`/`messages*`) with its
  Linux ruleset. macOS has no Zircolite parser or ruleset: a Mac yields no
  detections. Records land in `zircolite/<host>/zircolite.jsonl`; each tree gets
  its own `/work` (`<work_dir>/zircolite-<tree>`) for the pulled logs,
  Zircolite's working databases and its rule cache.
  `godfir_signatures_zircolite_rules` mounts an operator ruleset (a Zircolite
  JSON ruleset, or a Sigma YAML rule or directory Zircolite converts) used for
  every family instead of the baked Windows and Linux rulesets;
  `godfir_signatures_zircolite_min_level` drops rules below a level.
  With `godfir_signatures_daemonhunter_dir` (godaemonhunter's output root) a
  `zircolite:daemonhunter` run adds **records mode**: the same Sigma, fitted
  at image build onto the Go parsers' native fields, over the records
  godaemonhunter already wrote, one item per evidence asset, into
  `zircolite-daemonhunter/<asset>/zircolite.jsonl`. A host is detected on its
  raw logs, its parsed records, or both.

`godfir_signatures_work_dir` is disk-backed scratch, required when hayabusa,
scan or zircolite runs: the image-reading runs (hayabusa, and scan over the
disk-image, VM and UAC trees) and every zircolite run bind their own directory
of it at `/work`.

Exits 1/3 are tolerated (`godfir_run_require_no_failures: false`; gate on output).
The lane takes the evidence-tree paths and the output/scratch roots as inputs —
evidence *discovery* is the caller's — and ships the tool's `contract.yml`.
Variables: `meta/argument_specs.yml`.

## Testing

Offline `godfir_run_build_only` molecule, without a daemon or the real
image: with only the files tree present and `lanes: [yara]` it asserts the
built `yara` run argv (image, `/input` ro, `/output` under `yara/`); with
only the UAC tree and `lanes: [scan]`, the `scan:uac` run on its own `/work`;
and with the evtx, Linux and UAC trees and `lanes: [zircolite]`, one
`zircolite` run per tree, each on its own `/work`, with the operator ruleset
and the minimum level passed through.

```bash
molecule test
```

## License

Apache-2.0.
