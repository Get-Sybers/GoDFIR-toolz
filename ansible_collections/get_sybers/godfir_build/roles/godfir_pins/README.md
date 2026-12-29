# godfir_pins

Keeps every image on the **latest release of its tools**. The role finds what each
project publishes, writes the pins into the Dockerfiles of a checkout, and raises
`GODFIR_RELEASE` of every image that changed. It changes files and nothing else:
the pull request is the weekly Update pins workflow's, the merge and the publishing
are a person's.

```sh
GITHUB_TOKEN="$(gh auth token)" ansible-playbook get_sybers.godfir_build.raise_pins
```

With `--check --diff` it looks, shows what it would raise, and changes nothing.

Run it from the repository's root. GitHub's API answers few requests without a
token; the token needs no permission.

## Where each pin comes from

| Tool | Pinned in | Latest release |
| --- | --- | --- |
| gomount, gowindowlicker, godaemonhunter, slopMop | their own images; gomount also in `signatures`, `plaso`, `gowindowlicker`, `godaemonhunter` | the Go module proxy |
| Byakugan | `byakugan` | the Go module proxy, with the commit: the engine's module is tagged with each release |
| Anamnesis | `anamnesis` | the Go module proxy, which leaves out the versions its `go.mod` retracts |
| MemProcFS | `anamnesis` | GitHub, with the file's hash |
| the base images, and the Dockerfile syntax | every image | Docker Hub: the digest that the tag has now |
| plaso | `plaso` | GitHub, with the commit the tag names; its five sister libraries from PyPI, each the newest that was out when that plaso was |
| Zeek | `zeek` | its package repository |
| signatures-entry, goyara | `signatures` | the Go module proxy: two modules of DeezzDetections, each with its own releases |
| YARA | `signatures` | GitHub, with the commit the tag names |
| Hayabusa | `signatures` | GitHub, with the hash for each architecture |
| Zircolite | `signatures` | GitHub, with the hashes; SigmaHQ's revision and the converter from its rule manifest |
| DetectRaptor | `signatures` | its newest commit |

Not raised here:

- **Suricata** is installed from Debian's backports, so every build takes the newest,
  and its rules for the release series of the one installed.
- **The `contract.yml` copies** of gomount, gowindowlicker and godaemonhunter: a new
  release may change its contract, and gowindowlicker's copy differs on purpose. The
  build of `signatures` stops when its copy says something else than the release's.

## Lists with checksums

`plaso/requirements.txt` and `signatures/sigma_records.requirements.txt` hold every package
that an image installs, with its checksums. Each is compiled from the short list beside it,
which ends in `.in`: where a raise changes that one, the role compiles the whole list again
with [uv](https://docs.astral.sh/uv/), which has to be on the `PATH`.

## Rules

- **A pin is never lowered.** A release that is older than the pin is left alone.
- **A third party's release has to be 7 days old**
  (`godfir_pins_min_age_days`), as with every other pin this repository raises.
  Get-Sybers' own tools are taken at once. So are Zeek and MemProcFS, whose
  publishers keep the newest file only: the one before it is gone. A base image is
  taken at once as well, because it is rebuilt to close a hole.
- **The highest version counts**, not the youngest, and no pre-release.
- **An image's version** rises by a patch. `gomount`, `gowindowlicker`,
  `godaemonhunter`, `slopmop`, `byakugan` and `anamnesis` take their tool's version
  instead where that is the higher.
- **A pin that is not found exactly once** stops the run.

The variables are documented in `meta/argument_specs.yml`
(`ansible-doc -t role get_sybers.godfir_build.godfir_pins`).
