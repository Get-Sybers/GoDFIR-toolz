# godfir_plaso

The Plaso lane of [`get_sybers.godfir_run`](../../README.md): disk images / VM
exports / loose trees / UAC collections -> Plaso JSON Lines, via the
`get-sybers/plaso` image under the `godfir_run` confinement skeleton. It declares
one `log2timeline` run per present source tree (the primary input and the
optional VM, loose and UAC trees; a tree absent on disk is skipped), then a final
`psort` render over the same tree, so `timeline.jsonl` lands beside each
`<host>/<host>.plaso`.

**UAC collections** (`godfir_plaso_uac_dir`): the image confirms each
`.tar.gz`/`.tar`/`.zip` with its baked gomount. It stages the collection's host
root (`[root]/`) and UAC's bodyfile under `/work`, timelines that with
`godfir_plaso_uac_parsers` (empty = the image's
`linux,macos,bodyfile,!filestat`), and removes the stage. That needs disk, so
`godfir_plaso_work_dir` (bound at `/work` for every run, per run) is required
whenever the UAC tree is present.

Per-image failures are tolerated (`godfir_run_require_no_failures: false`; gate on
output). The lane takes the source trees and output root as inputs — evidence
*discovery* is the caller's — and ships the tool's `contract.yml`. Variables:
`meta/argument_specs.yml`.

## Testing

Offline `godfir_run_build_only` molecule: asserts the built argv for the
log2timeline + psort runs (image, `/input` ro, `/output` rw, `PLASO_*` env),
the UAC tree's run with its disk-backed `/work`, a missing tree skipped, and the
work-dir assert, without a daemon or the real image.

```bash
molecule test
```

## License

Apache-2.0.
