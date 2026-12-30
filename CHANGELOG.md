# Changelog — GoDFIR-toolz

## [Unreleased]

- **`byakugan v0.4.4`: the engine's release 0.4.4 (was 0.4.2).** No row and no id changes, so a
  case that is loaded stays as it is.
  - With `--derive`, a request is linked to the file it carried: the edge was never made.
  - Sysmon event 26, a file delete that is logged and not archived, is a row. It stayed raw.
  - The detection rules baked at `/rules` read the streams that DX_DFIR writes
    (`logs-dxdfir.windowlicker-*`, `log2timeline`, `anamnesis`, `detections`). Eight of the ten
    named streams of an earlier layout.
  - The model has two more classes, from the engine's 0.4.3: what it notes in a row's `native`,
    and the table of a case's evidence registry.
  - It takes the place of `byakugan v0.4.3` below, which was not published.
  - It is published. Both `images.yml` copies name it with its digest
    (`get_sybers.godfir_run` 0.2.18): `byakugan:v0.4.4` → `sha256:94cd6f4710e90888bcc88033a904cfdc195360af0e8005d6de5ae4a6fe6347c3`
- CI calls BalrogsGate v0.9.0 (was v0.8.0). Its check of the pin had begun to fail every pull
  request.
- **`anamnesis v0.6.3`: MemProcFS 5.19.9 (was 5.19.8).** Its publisher has taken the file of
  5.19.8 away, as it does with each patch, so the image could no longer be built and no pull
  request here could pass. Anamnesis itself stays 0.6.1. It takes the place of `anamnesis v0.6.2`
  below, which was not published.
  - It is published. Both `images.yml` copies name it with its digest
    (`get_sybers.godfir_run` 0.2.18): `anamnesis:v0.6.3` → `sha256:d6768e6b12be792bad6eda76ec1f7f913ef6df687ee26dfd8e211c1ef5bc7a51`
- **`slopmop v0.9.0`: a folder for each image, without the extension.** `dc01.E01` goes to `dc01/`
  and `uac-web01-linux-20261022093000.tar.gz` to `uac-web01-linux-20261022093000/`, no longer to
  a folder that is called like the file. The tool in it stays slopMop 0.8.1.
  - **No image is hidden by another of its name.** The same name in two trees, as in `disk_images/`
    and `VM_files/`, had one folder: the second image counted as done, or replaced the first.
    A folder says now which file it was read from, and another file gets one of its own, with
    a hash behind the name. The lane tells the trees apart by the new `SLOPMOP_SOURCE`.
  - **An image put in the place of another is read.** It had the results of the one before it
    until a run with `SLOPMOP_FORCE`. A changed size or modified time is enough now.
  - Output of `v0.8.1` stays where it is, and is read again under the new name.
  - It is published. Both `images.yml` copies name it with its digest
    (`get_sybers.godfir_run` 0.2.17): `slopmop:v0.9.0` → `sha256:c43fef4c64d24e50c0bab8979596bab2036cdabd737332c823a6fcc190cce59d`
- **New image: `slopmop v0.8.1`, what an AI agent framework left on a host.** It runs
  [slopMop](https://github.com/Get-Sybers/slopMop) 0.8.1 over every disk image and every UAC
  collection under its input tree, one folder each: slopMop's report and tables, plus
  `slopmop.jsonl`, the rows of those tables as one record per line.
  - slopMop reads an image itself, so nothing is mounted or exported. Of a UAC collection it reads
    the host's files and not what the collector wrote beside them.
  - It reads every script as one an agent wrote. `SLOPMOP_FOLDER`, `SLOPMOP_START` and
    `SLOPMOP_STOP` narrow a run to the place and the time of the intrusion.
  - An image of which a part cannot be read keeps what was read: the summary names it under
    `incomplete` and the run ends as `partial` (exit 3).
  - `get_sybers.godfir_run` 0.2.14 has its lane, `godfir_slopmop`. The weekly raise takes each
    release of slopMop, and the release workflow offers the image.
  - It is published. Both `images.yml` copies name it with its digest
    (`get_sybers.godfir_run` 0.2.15): `slopmop:v0.8.1` → `sha256:1cbef5a9e48b027a88d99f3e5949b73d21732e4717c3632563b1aee813fdcc9d`
- **Everything that a build takes in is held to a checksum.** Every image changes and gets a new
  version: `signatures v0.5.4`, `byakugan v0.4.3`, `zeek v0.2.5`, `anamnesis v0.6.2`, `plaso v0.3.6`,
  `gowindowlicker v0.4.2`, `godaemonhunter v0.5.1` and `gomount v0.7.2`. The tools in them stay, but
  for MemProcFS in `anamnesis`: 5.19.8 (was 5.19.7), whose file its publisher has taken away.
  - The base images and the Dockerfile syntax are named by their digest. The build arguments
    `GO_VERSION` are `GO_IMAGE` now, with the whole name of the image.
  - pip installs nothing without a checksum: `hardening/requirements.txt`, the list of the Sigma
    converter, the one of `build-all.sh` (`scripts/controller.requirements.txt`) and a new one for
    `plaso`, whose 71 libraries were whatever PyPI had that day. Plaso itself comes from the commit
    of its release, and no longer from its tag.
  - The collections in `requirements.yml` are pinned to a commit.
  - The weekly raise renews the digests and compiles the lists again, and `conform.sh` fails for an
    image without a digest.
- **Ansible collections come from GitHub, and none from Ansible Galaxy.** Both `requirements.yml`
  name the repository of `community.docker` in the version it had, and
  `community.library_inventory_filtering_v1` 1.1.5, which it needs. `build-all.sh` installs them
  with `--offline`: it needs `git` and a route to github.com once, and asks no Galaxy server.
- **Read every disk image and every memory image again.** Every image that has gomount gave
  empty or wrong content for files that Windows compresses, and did not say so: event logs,
  registry snapshots, crash dumps, and programs packed by CompactOS or by `compact.exe /exe`.
  On a public sample disk 107 of 141 event logs were empty.
  - `gomount v0.7.1`: gomount 0.7.1 (was 0.6.2), which reads those files whole, lists a file
    under each of its names, and tells when an artefact is there and cannot be read. The same
    gomount is baked into `godaemonhunter`, `gowindowlicker`, `plaso v0.3.5` and
    `signatures v0.5.3`.
  - `gowindowlicker v0.4.1`: gowindowlicker 0.4.1 (was 0.3.3). Jump lists of Windows 10, the
    names in shellbags, alternate data streams, events with an empty value and columns of
    `ntds.dit` were wrong or missing.
  - `godaemonhunter v0.5.0`: godaemonhunter 0.5.0 (was 0.4.3). Commands of the audit log,
    accounts and sudoers rules in unusual forms and the logins of 64-bit ARM hosts were missing.
  - Both hunters read the rest of an image of which something cannot be read, and end as
    `partial` (exit 3). One such file used to cost the whole image.
  - `signatures v0.5.3`: also the signatures engine 0.6.2 (was 0.6.1), in which two inputs
    whose names become one are both scanned, and goyara 0.1.3 (was 0.1.2).
  - `anamnesis v0.6.1`: Anamnesis 0.6.1 (was 0.5.0). The host name, the TCP states and the
    user of a registry row were missing or wrong for every image, and one crafted image could
    end, stall or fill a run.
  - `byakugan v0.4.2`: the engine 0.4.2 (was 0.4.0). A record of an unusual shape costs itself
    and no longer the build of its whole source.
- **`zeek v0.2.4`, `plaso v0.3.5`: no input hides behind the name of another.** `a b.pcap` and
  `a_b.pcap`, or two disk images named that way, had one output folder, so the second counted
  as done and nobody looked at it. Each of them has a hash of its path behind its name now, as
  in the other tools. An input whose name is its own keeps its folder. `zeek` runs on
  gopinfo's `framework` in the place of a copy of it.
- **All eight are published.** Both `images.yml` copies name these releases with the digests
  that ghcr.io serves, so they are pulled by tag and verified by digest
  (`get_sybers.godfir_run` 0.2.13):
  - `signatures:v0.5.3` → `sha256:1bf63435e6ba05fb22eaaa4054bf8d328ed902fbc6ad373339730a6c8d60eddd`
  - `byakugan:v0.4.2` → `sha256:34b4f15464c4342c525b2b332a28859ecc1ab71613285cda72e0d9278ef077e1`
  - `zeek:v0.2.4` → `sha256:937b09049719be5962622c1104b68483f5585a3dcf27be91d63e1b7120ca5b2a`
  - `anamnesis:v0.6.1` → `sha256:91d5a09323f2a5753639c77edae97803b4cd2af292605e421b440eb45dad4c5e`
  - `plaso:v0.3.5` → `sha256:5d2e958fd5e52adaa5d3964c5e35e29060fce4dafc3efa390fe8cae59a73eb29`
  - `gowindowlicker:v0.4.1` → `sha256:f975e2cfd94c544d1a344edca9823037bfb7ebd0a688c3d4cb3c945feed0ca35`
  - `godaemonhunter:v0.5.0` → `sha256:dd4fe711ac9819e72309d16ebbe952f7c9d38aa005e87142c94d56fa50fcbab4`
  - `gomount:v0.7.1` → `sha256:e17a9d5a2ac4ca21fda7a286da78f3ca79533f272459b7885549ea17e3f41f86`
- **CI runs the contract test of every image it builds**, with BalrogsGate v0.8.0 (was
  v0.7.0). Nothing ran them before. Those of `byakugan`, `plaso` and `zeek` failed for a user
  who is not root, on files of the container's user that they could not delete at the end.
- **The practices of the [OpenSSF](https://openssf.org/).** Its Scorecard runs every
  week and shows what it finds under *Security, Code scanning*. `SECURITY.md` says by
  when a report is answered, and GitHub's form for a private report is switched on.
- **`byakugan v0.4.0`: the engine's release 0.4.0, which writes each value in one form.**
  A registry key starts with `HKLM` and no longer with `HKEY_LOCAL_MACHINE`, a value's
  type is `REG_SZ`, and hashes, DNS names and integrity levels are in small letters,
  whatever the source wrote. So an indicator from a feed finds the row it is about.
  - **Build each case again, and load it again.** No id of a row changes. Who comes from
    `v0.2.6` has to do that anyway.
  - A STIX bundle follows version 9 of its contract, and some of its objects get another
    id ([what changed](https://github.com/Get-Sybers/Byakugan/blob/v0.4.0/SSOT/model/stix/changelog/v9.md)).
  - No sub-tool, variable, default, mount or exit code changes.
  - It is published. Both `images.yml` copies name it with its digest
    (`get_sybers.godfir_run` 0.2.12): `byakugan:v0.4.0` → `sha256:b724d27bbbf7f4cdd3c583d56bb59c9bdddc614be6f853427845882d90dfced7`
- **`byakugan v0.3.0`: the engine's release 0.3.0, and Elasticsearch takes the rows it
  refused.** The image builds a release of the engine now, and carries its number:
  `byakugan --version` and the summary lines say 0.3.0. They had a number of the
  image's own before, 0.5.0 in the published `v0.2.6`. `v0.2.9` and `v0.2.10` were
  never published.
  - **The published `v0.2.6` loses rows on the way to Elasticsearch**: every
    Windows logon (4624 and 4625), Zeek DNS queries, the processes of a memory
    image that have a SID, and its UDP sockets. The loader wrote to a name that
    the templates made an alias, and Elasticsearch refuses a whole document for
    that. The load ended as `partial`. The built trees have every row.
  - **A case that is loaded already has to be loaded again**, because its streams
    keep their old mapping. `byakugan/README.md` says how.
  - **A column of a row holds one kind of value** whatever the source wrote. A
    Sysmon process id was text in `car_process.jsonl` and is a number now. No id
    of a row changes.
  - **`load` fails on a stream that was made without the engine's templates**, and
    says what to do. Elasticsearch had guessed the types of its fields, and such a
    load could end as `ok`. A new cluster needs `BYAKUGAN_LOAD_SETUP=1` once.
  - The edge from a logon to its session is written once when the session it opened
    is the one it was asked from. It was written twice.
  - The engine's `elastic/` tree is laid out by product now
    (`elasticsearch/templates/`, `kibana/dashboards/`): the descriptions in both
    copies of `contract.yml` say so. No variable, default, mount or exit code
    changes.
- **CI is a caller of [BalrogsGate](https://github.com/Get-Sybers/BalrogsGate),
  pinned to `v0.7.0`, which fails a pin that falls behind its latest release.**
  - `ci.yml` is new. On every pull request it lints the whole tree, checks the
    documentation, and holds a changed Dockerfile to a raised
    `GODFIR_RELEASE` (what `version-gate.yml` did, now deleted). Unless only
    documentation or files no image is built from changed, it also builds all
    eight images without a cache and scans each with Trivy.
  - **A policy change:** a HIGH or CRITICAL finding that has a fix now fails the
    pull request. A finding without a fix does not.
  - `release.yml` releases one image by hand, for `linux/amd64`, in place of
    `build-container.yml`. The owner is asked for every release, in the
    environment `release`, and nobody else can answer. It runs from `main` only,
    refuses a version that is published already before the owner is asked,
    pushes a candidate, scans that, gives the same digest the version's tag,
    signs it, and tags the commit `<name>/vX.Y.Z`. Its build uses no cache.
  - `docker-bake.hcl` is new: one target per image, which both workflows build
    from. A new image is added there, in `images.yml` and in the `image` list of
    `release.yml`.
- **Every image builds the latest release of its tools.** Raised:
  - `gomount v0.6.2`: gomount 0.6.2 (was 0.4.0), which reads ordinary archives
    too. The same gomount is baked into `signatures`, `plaso`, `gowindowlicker`
    and `godaemonhunter`. The scan refused 0.5.0 for a flaw in a library
    (CVE-2026-56851), which later ones fix.
    `gomount mount` works in the image, as its unprivileged user: `ntfs-3g` had given
    the mount up there. The image's own mount test runs again, too: it wrote to
    `/work`, which the image does not have, and the README's command started gomount
    instead of it.
  - `godaemonhunter v0.4.4`: godaemonhunter 0.4.3 (was 0.4.1).
  - `gowindowlicker v0.3.5`: gowindowlicker 0.3.3 (was 0.3.1), with SQLite 1.64.0
    and Go 1.27.5.
  - `plaso v0.3.4`: gomount alone. plaso itself was current (20261027).
  - `anamnesis v0.5.0`: Anamnesis 0.5.0 and MemProcFS 5.19.7 (was 5.18.11). The engine
    went back to 0.x and is newer than the v1.1.2 before it, which called itself 2.0.0.
    Tag, engine and image have one number now. `user` is `SYSTEM`, `LOCAL SERVICE` or
    `NETWORK SERVICE` for the service accounts, the names Byakugan gives them.
  - `signatures v0.5.2`: YARA 4.6.0, built from its release tag (was Debian's
    4.5.2); Suricata 8.0.9 from Debian's backports (was 7.0.10), with ET Open's
    rules for the 8.0 series; Hayabusa 4.6.0 (was 4.1.0); Zircolite 4.12.0 (was
    4.10.2), with the SigmaHQ revision its own rulesets come from; DetectRaptor of
    20 December.

  `zeek` (9.0.2) was current.
- **The images stay on the latest releases.** The new role
  `get_sybers.godfir_build.godfir_pins` finds the latest release of every tool,
  writes the pins and raises the version of each image that changed. The weekly
  Update pins workflow runs it and opens the pull request. Dependabot takes
  BalrogsGate and the modules of Get-Sybers without its cooldown. A third party's release
  has to be 7 days old first; a pin is never lowered. `get_sybers.godfir_build`
  0.3.0.
- **`signatures` follows its tools.** Hayabusa 4.6 leaves out the rules that need
  file or registry auditing unless it is asked for them, so the lane asks
  (`--enable-sacl-rules`) and loses no detection. gomount's exit 2, some files of
  an image could not be read, is a warning now and keeps the hits, as goyara's is.
- **`signatures v0.5.2`: its scanner comes from the releases of
  [DeezzDetections](https://github.com/Get-Sybers/DeezzDetections).** That repository took
  this code over on 22 December, and the image was still built from the copy here.
  It installs `signatures-entry` 0.6.1 and goyara 0.1.2 from the published modules
  now, and takes the rule importers and `scan-list.sh` from the same release.
  - **The copy is gone** (`signatures/*.go`, `signatures/goyara/`, the importers).
    The Dockerfile, the contract, the contract test and its fixtures stay.
  - No variable, default, mount or exit code changes, and a disk image is read as
    before. `SIGNATURES_SCAN_RULES` takes rules that YARA has compiled, too.
  - **The build checks more.** It stops when YARA cannot compile one of the baked
    rules, and when `contract.yml` says something else than the one of the release.
    Suricata's rules are taken for the release series of the Suricata that was
    installed.
  - DetectRaptor is pinned by its commit in the Dockerfile, without a hash for
    each file: the commit's id names every byte.
  - The weekly raise looks for the newest release of both modules.
    `raise_pins --check --diff` shows what a raise would change, and changes
    nothing. `get_sybers.godfir_build` 0.3.1.
- **The contract tests of `godaemonhunter` and `gowindowlicker` work again.** They
  looked for the output folders from before the flat layout, and for sources and
  test data that left with the tools. They take both from the published modules
  now, and hold a second run to the same files with the same content.
- **Suricata 8 writes DNS events in another shape** in `eve.json`: `queries` is a
  list, and `type` is `request` or `response`
  ([its notes](https://docs.suricata.io/en/suricata-8.0.9/upgrade/8.0-dns-logging-changes.html)).
  Alerts keep theirs.
- **`byakugan v0.2.8`, `anamnesis v0.2.2`, `plaso v0.3.1`, `zeek v0.2.3`.** Their
  Dockerfiles changed, so their versions rise. The first builds in CI showed that
  two of them could no longer be built:
  - `byakugan` no longer ships Debian's `python3-wheel` (CVE-2026-24049, fixable,
    HIGH). It only came with `pip`, which the image removes too.
  - `anamnesis` finds the engine's module directory with `find` instead of `ls`.
  - `plaso` could not be built since `dtfabric` 20261220 came out, which refuses
    a definition that plaso 20261027 has twice. The five libraries of plaso's own
    project are now pinned at the versions the published image has. It also
    installs `plaso==${PLASO_VERSION}` from the wheels it built, instead of
    whatever version lies there.
  - `zeek` could not be built since its package repository, which keeps the
    newest release only, dropped 9.0.0. It ships Zeek 9.0.2 now.

  All eight are published. Both `images.yml` copies name these releases with the
  digests that ghcr.io serves, so they are pulled by tag and verified by digest
  (`get_sybers.godfir_run` 0.2.11):
  - `signatures:v0.5.2` → `sha256:5a7f563bfaa1d402108e8c2dff19aefae0846256fea1cbc505c89738bd0130d2`
  - `byakugan:v0.3.0` → `sha256:4d7e158987f48dad07ae78da56dafea1a7352a5234ee24fbe6382ae6109bbdba`
  - `zeek:v0.2.3` → `sha256:23a9c53d541a2aef97247dc4978c94445a3ecd5eead88be7202c8e5f7af1684f`
  - `anamnesis:v0.5.0` → `sha256:6b376f207a0672ab847262db12a793ba06afb027d960b5e66b9ee74d48e683be`
  - `plaso:v0.3.4` → `sha256:e6604a60a2a798b21ed89eabc34e2cce30d395402c5f38596be38be46f311cd5`
  - `gowindowlicker:v0.3.5` → `sha256:5601c0df68f98fbed3ed436721c41e1d5eef9bee3dbbcb045d29a625bdf63ede`
  - `godaemonhunter:v0.4.4` → `sha256:c12b9f0caf3ec38dd01a005a7dd4e750f3f0927d27ac77bcd3ff8b09ac91be10`
  - `gomount:v0.6.2` → `sha256:9442f5c19541ef5e6c3a3f9158e5c2cff8d2ec9979f0f9ee5ff19dd404e737db`
- **Files brought to the lint rules, behaviour unchanged.** The `contract.yml`
  files are in block style and load to the same data; shell scripts, Markdown and
  YAML are formatted. `--help` of `conform.sh`, `cve-scan.sh` and `build-all.sh`
  prints the script's header and no longer the first lines of its code.

- **`byakugan` image on the restructured engine (`v0.2.6` → `v0.2.7`).** The
  engine's `SSOT` branch, which replaces its `main`, has no Python engine any
  more: it is Go, and its model is one schema. `BYAKUGAN_REF` moves to
  `0bb53b4` (the engine's #165 merge) and the image is built for it
  (`TOOL_VERSION` 0.4.3 → 0.5.0).
  - **Entry point.** The engine's own command, the static Go binary
    `byakugan`, in place of `byakugan/byakugan-entry.py`, which is deleted. The
    engine's Makefile builds it with the three binaries it needs beside it.
    Python stays for the parts of the engine that are Python (the Elastic
    loader, the STIX projection and exchange).
  - **The contract is unchanged**: the same sub-tools, variables, defaults,
    mounts, exit codes and summary line. Only descriptions in `contract.yml`
    that named the old Python modules are reworded, in both shipped copies.
  - **What it writes.** The same evidence through both images, with every
    sub-tool: against the old image's engine at its `main`, 117 of 118 files are
    byte-identical and the last differs only in its run timestamp. Against
    `v0.2.6` itself, the differences are what the engine's `main` had gained
    since that pin: Kerberos and NTLM logons, workstation lock and unlock, more
    of the Services hive, BITS start and stop events paired, logon ids in lower
    case.
  - **No submodules.** The engine's submodules are its generators' inputs, so
    the build no longer clones them.
  - **The contract test covers the success paths.** It sent only empty trees, so
    an image without one of its binaries or Python parts passed. It now also
    sends a few made-up records through `build` (with the derived pass and the
    STIX projection), `verify`, `timeline`, `load` and `stix-export`.
  - The content digest lands in `images.yml` once Build & Push publishes the
    image.

- **`signatures v0.4.0` content digest recorded.** Build & Push (run
  46855780677, from main @ `c95020b`, the #135 merge) published
  `ghcr.io/get-sybers/godfir-toolz/signatures:v0.4.0`; its image-index digest,
  read from the build log and from ghcr.io (they match), is recorded in both
  `images.yml` copies under its `release:`, so the Zircolite release is again
  pulled by tag and verified by digest:
  - `signatures:v0.4.0` → `sha256:20656009ec5b361255a3395879fa873f1a1b0aefea8d638b784c86ca89c31533`

- **Zircolite in the detection lane (`signatures v0.4.0`).** The image bakes
  the pinned [Zircolite](https://github.com/wagga40/Zircolite) `4.10.2`
  standalone bundle (LGPL-3.0-or-later; `ZIRCOLITE_VERSION` + `ZC_SHA_*`,
  sha256-verified against the release's `SHA256SUMS`, its version and the two
  default rulesets checked at build) under `/opt/dxdfir/zircolite`, behind a
  new `zircolite` sub-tool (signatures-entry `TOOL_VERSION` 0.5.0). It runs
  Sigma over every host it can read: an item is each immediate subdirectory
  holding a log Zircolite reads, and each disk image and UAC collection
  directly under the input (their logs pulled by the baked gomount into
  `<WORK_DIR>` while it runs).
  - **Coverage.** Windows `.evtx` with `rules_windows_merged.json` (SigmaHQ,
    4529 rules); Linux auditd (`audit.log*`, `--auditd-input --timefield
    timestamp`) and Sysmon for Linux (`syslog*`/`messages*`,
    `--sysmon-linux-input`) with `rules_linux.json` (SigmaHQ, 217 rules), both
    DRL-1.1. A Linux root tree's logs are read under its `var/log`. **macOS has
    no Zircolite parser or ruleset** (SigmaHQ's macOS rules need EDR
    telemetry a disk image or UAC collection does not hold): a Mac is an
    item with no detections, and `scan` still runs YARA over its files.
  - **Output.** `<OUT_DIR>/<item>/zircolite.jsonl`: Zircolite's
    detections-scope timeline rows plus `LogType` (`evtx`, `auditd`,
    `sysmon_linux`). Zircolite runs with `--nolog` from `<WORK_DIR>`, with
    `TMPDIR` and `ZIRCOLITE_CACHE_DIR` there (the rootfs is read-only).
  - **Variables.** `SIGNATURES_ZIRCOLITE_WINDOWS_RULESET`, `_LINUX_RULESET`,
    `_RULES` (an operator Zircolite JSON ruleset or Sigma YAML rule or
    directory, for every family) and `_MIN_LEVEL` (a bad level is a config
    error), plus the reserved ones.
  - **Image.** The bundle's byte-identical second copies of `rules/` and
    `gui/` under `_internal/` are dropped (the build diffs them first),
    and the bundle is root-owned (unzip kept the archive's uid 1000). The
    image is ~300 MB larger (Zircolite's embedded runtime and DuckDB).
    `zircolite` is a pass-through tool too; it runs from `$TMPDIR`, since it
    writes its log into its working directory.
  - **Records mode: Sigma over the Go parsers' records.**
    `SIGNATURES_ZIRCOLITE_SOURCE=records` runs Zircolite over what the Go
    parsers already emitted (godaemonhunter's flat
    `<sub-tool>/<asset>.jsonl`), one item per evidence asset, so a host is
    detected on its raw logs, its parsed records, or both. Signatures
    parses no log for it: a new build stage fetches SigmaHQ at the commit
    the bundle's rulesets come from (`SIGMA_COMMIT`) and
    `signatures/sigma_records.py` (pinned pySigma 2.1.2 and SQLite backend
    2.3.0, `sigma_records.requirements.txt`) fits the rules onto each record
    shape's native fields through a processing pipeline, one ruleset per
    target plus the `records.json` manifest the sub-tool reads:
    `auditd_exec` (122 `process_creation` rules over `goauditd`'s execve
    events), `linux_command` (13, over sudo/cron command lines and shell
    history), `linux_sudo` (1), `linux_keyword_syslog`/`_journal` (26
    keyword rules, routed to the daemon by the rule's service) and
    `macos_command` (7, over shell history). A Mac is an asset with
    `golaunchd` or `gofsevents` records. A rule needing a field the records
    lack is dropped, never half-matched. Rows carry the target as `LogType`
    and the sub-tool as `Parser`. `SIGNATURES_ZIRCOLITE_RECORDS_RULES`
    points at another converted set; the operator `_RULES` stays raw
    mode's. The coverage notes no longer claim the macOS rules need an
    EDR: they need process and file-creation records, which wait on Go
    parsers that emit them for a Mac.
  - **Fix: `hayabusa` on a disk image with no event logs.** A Linux or Mac
    disk image failed its `hayabusa` item ("No .evtx files were found",
    exit 1), so every run over a mixed disk-image tree ended `partial`. An
    image with no `.evtx` is now an empty timeline, as a no-detection run is.
  - **Tests.** Unit tests cover discovery, the three families and their
    flags, a stray `audit.log` outside `var/log`, images and collections,
    the operator ruleset, `MIN_LEVEL`, the pass-through and the hayabusa
    fix. `test/contract_test.sh` gains a `zircolite` stage over the `.evtx`
    fixture and a new synthetic Linux host (`test/fixtures/linux/`) that
    must detect in all three families, a records-mode stage over
    godaemonhunter records for a Linux and a macOS asset
    (`test/fixtures/records/`), plus a bad-`MIN_LEVEL` exit 2.
  - **`godfir_signatures`**: `zircolite` is a fifth sub-tool (the default
    set is all five), with one run per present host tree (the evtx tree,
    the new `godfir_signatures_linux_dir`, and the disk-image, VM and UAC
    trees) into `<out_dir>/zircolite/`, each on `<work_dir>/zircolite-<tree>`
    (the work dir is now required when zircolite is selected).
    `godfir_signatures_zircolite_rules` mounts an operator ruleset under its
    own name at `/rules/zircolite/`; `godfir_signatures_zircolite_min_level`
    passes `--min-level`. `godfir_signatures_daemonhunter_dir`
    (godaemonhunter's output root) adds a `zircolite:daemonhunter` records
    run into `<out_dir>/zircolite-daemonhunter/` on its own `/work`. The
    molecule covers the runs, their work dirs, the rules mount, the level
    and the records run. `images.yml` (both copies) records
    `release: v0.4.0`, adds the `zircolite` alias and drops the digest until
    Build & Push publishes the tag. Collections 0.2.10.

- **UAC-release image digests recorded (`plaso v0.3.0`, `signatures v0.3.0`).**
  The two Build & Push runs (46828888891, 46828892511, from main @ `c6b3f92`,
  the #132 merge) published the images to `ghcr.io/get-sybers/godfir-toolz/`;
  each image-index digest is recorded in both `images.yml` copies under its
  `release:`, so both are again pulled by tag and verified by digest:
  - `plaso:v0.3.0` → `sha256:3196b67714fe2ec67360858876a7ab0febf2c87c23fc370dd35208f21e4dc9ff`
  - `signatures:v0.3.0` → `sha256:93e2138ed739fd9c6abe2c12d2fa4a05fe0980d11265b95d6652ea6d406119b4`
- **UAC collections in the `plaso` and `signatures` lanes (`plaso v0.3.0`,
  `signatures v0.3.0`).** Both tools now read the archive the Unix-like
  Artifacts Collector writes (`uac-<host>-<os>-<ts>.tar.gz`, `.tar` or
  `.zip`) directly, the way `godaemonhunter` already does. An archive is a
  candidate by name and a collection only when `gomount identify` confirms
  it by content (a volume of fstype `uac`). A zip or tar of anything else is
  skipped and said so on stderr. A collection that already has output is
  not identified again, except under `FORCE`, so a rerun never re-decompresses
  it just to skip it. Every gomount child gets `TMPDIR=<WORK_DIR>`, because a
  gzip'd collection is spooled there.
  - **`plaso`**: `log2timeline` stages a collection's host root (volume 1,
    `[root]/`, every file at its own path and mtime) and UAC's bodyfile
    (volume 2, into the stage's `[uac]/`) under `<WORK_DIR>/uac-stage/<item>/`
    with the baked gomount (`GOMOUNT_VERSION=0.4.0`, new in this image). It
    timelines that with the new `PLASO_LOG2TIMELINE_UAC_PARSERS` (default
    `linux,macos,bodyfile,!filestat`: the bodyfile carries the host's real
    file-system times, and `filestat` would report the staging run's change
    and birth times), then removes the stage. The stage root is the host
    root, so preprocessing finds the OS, hostname and timezone.
  - **`plaso` storage file named after its folder.** `log2timeline` wrote
    `<item>/<stem>.plaso` (`disk.E01/disk.plaso`), so psort, which co-locates
    only `<item>/<item>.plaso`, rendered every image's timeline into a second
    folder (`disk.E01_disk/`). The storage file is now `<item>/<item>.plaso`,
    and a rerun removes an earlier run's storage file whatever it was named.
    An `<item>_<stem>/` folder an older run left behind is not touched.
  - **`plaso`'s `log2timeline` and `psort` keep their own log beside the
    item.** Plaso defaults `--logfile` to `./<tool>-<ts>.log.gz`, and the
    container's working directory is the read-only rootfs, which is the
    failure `image_export` already had fixed. Both now pass
    `--logfile <item>/<tool>-plaso.log`; log2timeline's workers log beside
    it as `Worker_<n>_log2timeline-plaso.log`. A UAC collection's file-backed
    events carry `display_name` `OS:<WORK_DIR>/uac-stage/<item>/<host path>`,
    now stated in the contract for consumers that map it to a host path.
  - **`plaso` builds again: `PLASO_VERSION` `20260928` → `20261027`.** The
    pinned `20260928` is not a tag of log2timeline/plaso (`git ls-remote
    --tags`), so the image could not be rebuilt; `20261027` is the newest
    release tag.
  - **`signatures`**: the `scan` sub-tool streams a collection's `[root]/`
    tree through goyara like an image's volume, hits under
    `yara/<archive>/scan.jsonl` (signatures-entry `TOOL_VERSION` 0.4.0).
  - **`godfir_plaso`**: `godfir_plaso_uac_dir` (a log2timeline run over the
    UAC tree), `godfir_plaso_uac_parsers`, and `godfir_plaso_work_dir`
    (disk-backed `/work` per run, required with the UAC tree). Every source
    tree, the primary included, now gets a run only when it exists on disk,
    and a lane with none notes it and stops. **`godfir_signatures`**:
    `godfir_signatures_uac_dir` (a `scan:uac` run on `<work_dir>/scan-uac`).
    Both molecules cover the UAC run; the plaso one also covers the work-dir
    assert. `images.yml` (both copies) records `release: v0.3.0` for both and
    drops their digests, re-recorded once Build & Push publishes the new
    tags. Collections 0.2.9.

- **`byakugan v0.2.6` content digest recorded.** Build & Push published
  `ghcr.io/get-sybers/godfir-toolz/byakugan:v0.2.6` from #130's Dockerfile; both
  `images.yml` copies now record its index digest
  (`sha256:870377124f9e995971a5924dcfaca638f9dd665e7f0955458618bb4edfabac03`), so
  the image is pulled by tag and verified by digest.
- **`byakugan` image bumped to the flat-layout CAR fix (`v0.2.5` → `v0.2.6`).**
  `byakugan/Dockerfile` pins `BYAKUGAN_REF` at the engine's #134 merge
  (`14a2812`), which teaches the CAR build to read the flat lane layout
  (`<subtool>/<asset-id>.jsonl`) the output flatten produces — without it
  `byakugan build` discovers no sources and writes no `car_*.jsonl`
  (`Get-Sybers/DX_DFIR#363` smoke failed at this step). `GODFIR_RELEASE` →
  `v0.2.6`; the content digest lands in `images.yml` once Build & Push publishes
  the image.
- **`gowindowlicker` `input` mount re-vendored as optional.** The flattened
  loose event-log lane binds a host at `/input/<host>` (so its one flat file is
  named for the host), not `/input`, so `godfir_run`'s argv gate rejected the run
  while the vendored contract still declared `input` `required: true`
  (`unbound required mounts ['/input']`). Re-copied `gowindowlicker`'s contract
  into both shipped copies (`gowindowlicker/contract.yml` and the
  `godfir_gowindowlicker` role's `files/`) with `input` now `required: false`,
  matching `godaemonhunter` and the tool's own fix
  (`Get-Sybers/gowindowlicker#13`). Fixes the DX_DFIR smoke failure
  (`Get-Sybers/DX_DFIR#363`). No image rebuild — the flag is metadata the argv
  gate reads, never baked behaviour, and the tool does not self-enforce it.
- **Flat-output image digests recorded (`gowindowlicker v0.3.1`,
  `godaemonhunter v0.4.1`).** The two Build & Push runs published the flattened
  parser images to `ghcr.io/get-sybers/godfir-toolz/`; each image-index digest is
  recorded in both `images.yml` copies under its `release:`, so the image is
  pulled by tag and verified by digest:
  - `gowindowlicker:v0.3.1` → `sha256:c128a94401c43a86e00e311a8f32f9b9fe992913035398d0633e51e262776768`
  - `godaemonhunter:v0.4.1` → `sha256:7a1afdd751050ad105223db557fd49fe03dd912005801c62c8187da0e51f788f`
- **Flat lane output wired into the two parser images + loose-host lanes.**
  Bumped the images to the flattened tools (`gowindowlicker` `TOOL_VERSION`/`GODFIR_RELEASE`
  `0.3.0`→`0.3.1`; `godaemonhunter` `0.4.0`→`0.4.1`; `gomount` and all other
  images untouched) and re-synced the vendored `contract.yml` copies. Realigned
  the loose-host `/output` mounts in `godfir_gowindowlicker` (goevtx) and
  `godfir_godaemonhunter` (Layer 2): the host dir mounts at `/input/<host>` with
  `<SUB>_INPUT_DIR` pointing there and `/output` at the `<subtool>` dir, so the
  flattened tool writes `<subtool>/<host>.jsonl` (one file per host, no collision).
  Disk-image sweeps (`/output = <out_dir>`) and the Layer-1 `knowledge/<host>/`
  store are unchanged. Needs the `gowindowlicker v0.3.1` / `godaemonhunter v0.4.1`
  tags published before the images build.
- **Identity-release image digests recorded (`gomount v0.4.0`,
  `godaemonhunter v0.4.0`, `gowindowlicker v0.3.0`, `signatures v0.2.2`).** The
  four Build & Push runs published the images to
  `ghcr.io/get-sybers/godfir-toolz/`; each image-index digest is now recorded in
  both `images.yml` copies under its `release:`, so every image is again pulled
  by tag and verified by digest:
  - `gomount:v0.4.0` → `sha256:0619ddef7ec63d558d249044d88fcf0c1699e2b3c3906490513082ff4d1b1871`
  - `godaemonhunter:v0.4.0` → `sha256:07948b27fc4399360eb87590402ed39ba536797199c82f4de50d5f0eb647d891`
  - `gowindowlicker:v0.3.0` → `sha256:9db30b29be20f77772310e2d6b143dc446e6873b9c49620fda27a07f282733eb`
  - `signatures:v0.2.2` → `sha256:04e7209204a0aa936425c24261fc841ba2b631bd66a7a8152abcfb71c5e2bdd0`
- **Evidence-asset identity across the parser images (`gomount v0.4.0`,
  `godaemonhunter v0.4.0`, `gowindowlicker v0.3.0`; shared `gopinfo v0.3.0`).**
  The engine release that stamps every JSONL record with its host id,
  disk/device serial, volume GUID and image SHA-256 lands in the images. Each
  Dockerfile moves to its released engine tag: `godaemonhunter/Dockerfile` →
  `TOOL_VERSION=0.4.0`, `GOMOUNT_VERSION=0.4.0`, `GODFIR_RELEASE=v0.4.0`;
  `gowindowlicker/Dockerfile` → `TOOL_VERSION=0.3.0`, `GOMOUNT_VERSION=0.4.0`,
  `GODFIR_RELEASE=v0.3.0`; `gomount/Dockerfile` → `TOOL_VERSION=0.4.0`,
  `GODFIR_RELEASE=v0.4.0`. gopinfo 0.3.0, the shared-core carrier, is baked in
  transitively (no image of its own). gomount 0.4.0 surfaces the ids into its
  `materialise.jsonl` manifest and `identify` output (`disk_serial`, `disk_id`,
  `image_sha256`, `volume_guid`, `part_guid`, `part_offset`), resolves a UAC
  collection as two volumes, and adds `--all`/`--hash`; godaemonhunter 0.4.0
  adds the `gofsevents` macOS parser; gowindowlicker 0.3.0 adds
  live-Windows-host collection (`GOWINDOWLICKER_LIVE`, the `live` sub-tool). The
  vendored contracts are resynced from the released tags —
  `godaemonhunter/contract.yml`, `gowindowlicker/contract.yml` and
  `gomount/contract.yml`, the first two mirrored into their `godfir_run` lane
  roles — and `gowindowlicker`'s README gains the `GOWINDOWLICKER_LIVE` row
  (conform 06.5). `images.yml` (both copies) records `release:`
  `v0.4.0`/`v0.3.0`/`v0.4.0` for the three and drops each stale `digest:`,
  re-recorded once the Build & Push publishes the new tags. Collections 0.2.8.
- **`signatures` image raises its baked gomount to 0.4.0 (release `v0.2.2`).**
  The detection lane bakes gomount for its `scan` sub-tool
  (`gomount stream | goyara`); its pin had lagged at `GOMOUNT_VERSION=0.2.1`.
  The image Dockerfile moves to `GOMOUNT_VERSION=0.4.0` and `GODFIR_RELEASE`
  `v0.2.1 → v0.2.2` — a dependency-only raise (signatures-entry `TOOL_VERSION`
  stays 0.3.0 and the contract is unchanged). `images.yml` (both copies) records
  `release: v0.2.2` and drops the old `digest:`, re-recorded once the Build &
  Push publishes the new tag.
- **gomount `v0.3.1` image digest recorded.** The Build & Push of the
  gomount image (run 38630172013) published
  `ghcr.io/get-sybers/godfir-toolz/gomount:v0.3.1`; its image-index digest
  `sha256:1f3f8fee5d9f81605740d3caf71347d9f9676f34eb0328b644d17dd2dac2a041`
  is recorded in both `images.yml` copies, so both v0.3.1 images are now
  pulled by tag and verified by digest.
- **The standalone `gomount` image ships gomount 0.3.1, released `v0.3.1`.**
  The `gomount` tool advanced to 0.3.1 (the `uac` package, `stream --all`,
  and the hard-link-to-symlink fix), but its own image still pinned
  `TOOL_VERSION=0.2.1`/`GODFIR_RELEASE=v0.2.1`, so a Build & Push of it hit
  the no-overwrite guard (`gomount:v0.2.1` already published). The image
  Dockerfile moves to `0.3.1`/`v0.3.1`; `images.yml` records `release:
  v0.3.1` for it (digest added once this build pushes). The published
  **godaemonhunter `v0.3.1`** image index digest is recorded in both
  `images.yml` copies
  (`sha256:99d82f3935c96d5cb2c249f29be92b72b731cce7bc15bb2e8430500df931e2cb`,
  Build & Push run 38627404728).
- **`godaemonhunter` hunts UAC collections.** The image moves to
  godaemonhunter 0.3.0 and gomount 0.3.1 (`TOOL_VERSION`, `GOMOUNT_VERSION`;
  gomount 0.3.1 over 0.3.0 reads a hard link to a symlink as that symlink —
  89 of the 400 hard links of a real collection, every one a merged-usr
  systemd unit, came out of 0.3.0 as empty files, so the image never shipped
  with 0.3.0):
  gomount reads the archive the Unix-like Artifacts Collector writes
  (`uac-<host>-<os>-<ts>.tar.gz`, `.tar` or `.zip`, the host's files under
  `[root]/`) as an image whose root volume is that tree, and godaemonhunter
  hunts it ON like a disk image — `GODAEMONHUNTER_IMAGE` may name one, and
  without `IMAGE` every archive under `/input` that `gomount identify`
  confirms as a collection is hunted beside the disk images, the records
  under `<subtool>/<archive>/`, the summary listing them under `collections`.
  The contract (`godaemonhunter/contract.yml`, mirrored into the lane role)
  describes it under `GODAEMONHUNTER_INPUT_DIR`, `_IMAGE` and `_WORK_DIR`
  (a gzip'd collection is spooled on `/work` while gomount reads it). The
  `godfir_godaemonhunter` lane needs no change: a collection arrives in
  `godfir_godaemonhunter_images` as another `{tree, rel, name}` item
  (DX_DFIR's `dxdfir_evidence` discovers them under its new `UAC` lane). The
  contract smoke's fixtures gain a collection and assert it is hunted as its
  own host. Image 0.3.0, release v0.3.1 (digest recorded when the release
  build pushes; v0.3.0 was pinned but never built). Collections 0.2.6.
- **`byakugan` advances to the car-relationships lookup index (engine #132).**
  The engine pin advances to the merge of Byakugan #132 (`da48ad6`): `load`
  now also populates a `car-relationships-<namespace>` LOOKUP index
  (`index.mode: lookup`) beside the `logs-car.rel-*` edge stream — a
  native-Elastic ES|QL `LOOKUP JOIN` layer that resolves a CAR object to its
  relationships inline (`FROM logs-car.*-<ns> | LOOKUP JOIN
  car-relationships-<ns> ON event.id`), rendered from the engine's new
  `model/projection/rel_lookup.yml` into its baked `elastic/templates/lookup/`
  and PUT by `BYAKUGAN_LOAD_SETUP`. Additive — the `logs-car.rel-*` edge stream
  and `byakugan timeline` are unchanged — so the image's own contract, env
  blocks and `/rules` gate are untouched; only the pinned engine ref moves.
  Image 0.4.3, release v0.2.5 (both image manifests, now re-synced — the root
  `images.yml` had drifted to v0.2.3; the v0.2.4 digest is dropped and the
  v0.2.5 one recorded (Build & Push run 25:
  `sha256:0988d9b68f6ecec98b0d925949acf642f9c5f13ce973e608a2a70a19aede5b0e`)).
  Collections 0.2.5.
- **Consumers pull by the release tag and verify the digest — not pull by
  digest — and every image records one.** `godfir_images` `ensure_present` now
  always pulls `<registry>/<tool>:<release>` and then asserts the freshly
  pulled image's `RepoDigests` carries the manifest `digest:`, so the local
  image keeps its readable `:<release>` tag while staying pinned to the exact
  bytes the release build pushed (a moved tag is refused). `images.yml` (both
  copies) now records a `digest:` for **every** image, not just byakugan —
  signatures/anamnesis/gowindowlicker/godaemonhunter/gomount `v0.2.1`,
  zeek/plaso `v0.2.2`, byakugan `v0.2.3`. The `godfir_images_tag` override
  still bypasses the check, and an image with no recorded digest is pulled by
  tag and not verified. The role defaults/argument-specs/README and the
  manifest-schema docs describe the pull-then-verify model. Collections 0.2.4.
- **`byakugan` follows the engine's elastic layout.** The Byakugan repository
  now keeps its CAR→ECS contract under `model/projection/` and renders one
  Elastic config tree from it at `elastic/` — `templates/component`
  (`logs-car@<model>`), `templates/index` (`logs-car-<stream>`) and
  `dashboards/byakugan/`, the engine's own Kibana space — in the same shape as
  DX_DFIR's `elastic/`; its standalone docker-compose stack is gone (this
  image IS the standalone form, loading into any Elasticsearch). Nothing in
  the Dockerfile changes — the tree rides the recursive clone into
  `/opt/byakugan/elastic/` — but `load`'s `BYAKUGAN_LOAD_SETUP` now PUTs the
  `logs-car@<name>` components and, with `BYAKUGAN_LOAD_KIBANA_URL`, creates
  the **`byakugan` Kibana space** (steel blue, `/s/byakugan`) and imports the
  `logs-car.*` data view and the CAR timeline dashboard into it instead of
  the default space. `contract.yml` (both copies) and the README describe the
  space; the README gains the standalone push-mode run against any cluster.
  The engine pin advances to the merge of Byakugan #131 (`3f4cc68`). Image
  0.4.2, release v0.2.3 (both image manifests; the v0.2.2 digest is dropped
  and the v0.2.3 one recorded once its Build & Push has run).
- **The manifest records the digest of each published image, and pulls pin
  to it.** `images.yml` (both copies) gains `digest:` beside `release:` —
  the content digest the Build & Push workflow pushed for that release,
  recorded after the build (byakugan `v0.2.2` first, run 22 on `6a4ef48`:
  `sha256:f1be72a6cdd1377f0197f91df4a222065ce39e659306d3c689ae499fa70b249e`) — and
  `godfir_images` `ensure_present` pulls `<registry>/<tool>@<digest>` when
  one is recorded, `:<release>` otherwise (`godfir_images_tag` still
  overrides every image to one tag and bypasses the digests; a malformed
  digest is refused before the pull). Collections released as 0.2.3.
- **`byakugan` bakes the engine's layout cleanup** — the engine pin advances
  to the merge of Byakugan #130 (`2935e04`): one home per declaration
  (routing and the spindle registry are read from the Go-authored IR; the
  committed `sources/` manifests are retired, built from the IR on demand),
  the CAR submodule at `model/sources/car` beside the engine's other upstream
  inputs, the dead Python predicate modules and migration scripts gone, the
  four tests red on the engine's main fixed, and STIX contract v7 — every
  URL-valued property on the wire takes its GitHub path, schema set 7.0.0,
  no id moves, so consumers see the same ids with later `modified` stamps.
  Nothing in this image's own contract changes: the recursive clone
  initialises the submodule at its new path, and the baked `/rules` gate,
  the dispatcher and the summary line are as before. Image 0.4.1, release
  v0.2.2 (both image manifests).
- **Image pulls resolve each image's own release, never `:latest`.** The
  `godfir_images` role pulled `<registry>/<tool>:latest` — a tag nothing
  publishes any more (and §31 forbids): seven of eight pulls 404'd and the
  eighth was a v0.1.0-era leftover. The manifest (`images.yml`, both
  copies) now carries each image's `release:` (kept in step with its
  Dockerfile's `GODFIR_RELEASE`), `ensure_present` resolves the pull tag
  per image from it (asserting a release exists before pulling), and
  `godfir_images_tag` becomes an empty-by-default global override. Also
  fixes the registry constant's casing (`GoDFIR-toolz` → `godfir-toolz` —
  Docker repository names are lowercase, so every pull failed regardless
  of tag). Verified live: gomount pulled at v0.2.1 and tagged to its
  local contract name. Collections released as 0.2.2.

- **Every pin raised to its hard ceiling (§13 `upgrade`), fleet-wide and
  simulated before release.** Builders `golang:1.26-*` → `1.27-*` and the
  in-repo Go modules' directives → 1.27.1 (current stable); plaso base
  `python:3.12-slim` → `3.14-slim`; workflow actions raised to their
  latest releases and re-pinned by SHA (checkout v7.0.1, setup-buildx
  v4.4.1, login v4.6.0, build-push v7.4.0 — also clears the node20
  deprecation warning); DetectRaptor pin advanced to `c67158a`
  (2026-09-27) with all seven asset sha256s regenerated; ET Open feed
  moved to the `suricata-7.0.10` path matching trixie's suricata;
  `build-all.sh` controller lock refreshed (charset-normalizer 3.5.2,
  cryptography 50.0.2, idna 3.20, MarkupSafe 3.0.4, urllib3 2.8.0 —
  ansible-core 2.19.13 is the py3.11 contract ceiling). Engine releases
  this wave: gomount/godaemonhunter/gowindowlicker/gopinfo v0.2.1,
  Anamnesis v1.1.1, Byakugan v0.2.1 (submodule gitlinks restored);
  image pins follow. At ceiling already: zeek-lts 8.0.10-0, Hayabusa
  4.1.0, MemProcFS 5.18.11, ansible-core 2.21.4 (hardening),
  community.docker 4.8.8 (`<5.0.0` bound), go-yara v4.3.4.
- **Collections released as 0.2.1** (`galaxy.yml` version in both
  godfir_build and godfir_run) and the repo gains release tags so
  git-pinned collection installs (DX_DFIR's `godfir_run` requirement)
  resolve again.
- **zeek Dockerfile**: `ZEEK_KEY_FPR` ARG renamed `ZEEK_REPO_FPR` — the
  value is a public repo-signing fingerprint; the old name tripped
  BuildKit's SecretsUsedInArgOrEnv lint on every build.

- **Every cross-repo pin points at published, verifiable history.** The clean
  import rewrote the engine repos' history and left every pin dangling: the
  three Go-module images pinned `@v0.2.0` tags that never existed, byakugan
  pinned a commit absent from its repo, and anamnesis pinned an orphaned
  commit. gopinfo/gomount/godaemonhunter/gowindowlicker are now tagged
  `v0.2.0` on their rewritten main (with the dependents' stale gopinfo
  checksums refreshed to the canonical module hashes first), anamnesis is
  imported from its published module at tag `v1.1.0` (`go install
  …/cmd/anamnesis@v1.1.0`, seeds staged from the module cache — the git
  clone stage is gone), and `BYAKUGAN_REF` pins the commit tagged `v0.2.0`.
  Floating `golang:trixie` builder tags are pinned to `golang:1.26-trixie`.
- **The in-image hardening controller is pinned in one place.** Every
  Dockerfile that runs `harden.yml` installed `ansible-core` unpinned (apt in
  zeek/byakugan/signatures, pip in anamnesis/plaso). All five now pip-install
  from `hardening/requirements.txt` (`ansible-core==2.21.4`, the single
  source of that pin per ansible-standards §2) into a throwaway
  `/tmp/ansible` the hardener removes behind itself.
- **`community.docker` raised to 4.8.8** in both collections'
  `requirements.yml` — the ceiling the `<5.0.0` `galaxy.yml` bound allows
  (§13 `upgrade`).
- **Build & Push workflow hardened.** The checkout no longer persists the
  job token into the work tree (`persist-credentials: false`); the runner is
  pinned to `ubuntu-24.04`; the free-text `tag` input is validated against
  the OCI tag grammar through an env var (never shell-interpolated); the
  workflow token is empty by default with the job granting only
  `contents: read` + `packages: write`; and a per-tool concurrency group
  serialises builds without cancelling a push mid-flight.

- **READMEs state fact after the engine extraction.** The root README and the
  gowindowlicker / godaemonhunter / gomount image READMEs still narrated the
  pre-extraction monolith: 35 links to parser packages that now live in the
  engine repositories (gowindowlicker, godaemonhunter, gomount, gopinfo), and
  build claims — "self-contained module", "copies the sibling `pinfo/`",
  "builds with the repo root as context because it bakes the sibling
  gomount" — that contradict the published-module imports the Dockerfiles
  actually perform. Every parser link now points at its engine repository,
  the shared batch runtime is credited to gopinfo, and the license note no
  longer claims the Go parsers ride this repo.

- **This registry is the public pull endpoint.** A `v*` release tag on
  `Get-Sybers/godfir-containers` (the private build+verify pipeline) now
  triggers a promotion pipeline here, per tool: `promote` resolves the
  handed tag to its digest once and `crane cp`s that digest
  byte-identically into `ghcr.io/get-sybers/GoDFIR-toolz/<tool>`
  (plus a moving `latest`), and `sign` keyless-signs the promoted digest
  as this pipeline's OIDC identity (Sigstore; cosign pinned by release
  checksum, crane by image digest). Job tokens only — no stored
  credentials on either side; the conform gates are excluded from
  promotion pipelines and promotion jobs from every other pipeline. The
  verify command was in the former GitLab CI promotion pipeline.
- **Ansible split into native collections (ansible-standards §1).** The single
  root `get_sybers.godfir_toolz` collection is retired in favour of native
  `ansible_collections/get_sybers/` collections, split by role:
  `get_sybers.godfir_build` (the producer — the `godfir_build` role and
  `build_images` playbook, now at
  `ansible_collections/get_sybers/godfir_build/`) and, next,
  `get_sybers.godfir_run` (the consumer — pull the published images from the
  registry and run each under its confinement contract). The root `galaxy.yml`,
  `roles/`, `playbooks/` and `meta/` are gone; each collection carries its own
  `galaxy.yml`, `requirements.yml` (the single source of exact pins, §2),
  `README.md`, `CHANGELOG.md` and `.ansible-lint`. `ansible.cfg` now sets
  `collections_path` for in-repo resolution (no submodule, no galaxy pull for
  `get_sybers.*`); `build-all.sh` launches the FQCN playbook
  `get_sybers.godfir_build.build_images` and installs `community.docker` from
  `requirements.yml`.

## 0.4.0 (unreleased)

- **`byakugan` bakes the post-schema-mission engine** — the engine pin
  advances 56 commits to Byakugan `608879d`: the STIX v6 projection
  contract, the Phase 1–7 schema/model layers of the schema-mission epic,
  and attack-datasources vendored into the engine tree in place of the
  retired submodule (the model's external source submodule is now
  `model/sources/forensicartifacts`). The dispatch surface is unchanged —
  the nine sub-tools of `contract.yml` — and `python3-yaml` still covers
  the runtime, so only the pin, the image version and the submodule note
  move. Image 0.4.0.
- **The parsers run ON the disk image.** `gowindowlicker` and
  `godaemonhunter` take a disk image as an item (`GOWINDOWLICKER_IMAGE` /
  `GODAEMONHUNTER_IMAGE`, or every image directly under the input tree; a
  sub-tool run reads `<SUBTOOL>_IMAGE`): the baked-in gomount pulls the
  parsers' artefact sets out of the OS volume into the work dir, the batch
  loop runs over that as over a loose folder, records land under
  `<OUT_DIR>/<subtool>/<image>/…` (the hunt's knowledge store under
  `<KNOWLEDGE_DIR>/<image>/`), the scratch goes — nothing is exported, nothing
  is mounted. Both images bake gomount from its published module
  (`GOMOUNT_VERSION`), and their summaries carry `images` and `failures`.
- **gomount reads VM disks.** VMDK (monolithic and split sparse extents,
  streamOptimized, text descriptors with flat/zero extents, snapshot chains
  through `parentFileNameHint`, descriptor-less `-sNNN` sets), VHDX and VHD
  (fixed, dynamic, differencing), QCOW2 (backing files, compressed clusters)
  and VDI (dynamic, differencing) — detected by content, never by name.
  The decoders are ported from [VMkatz](https://github.com/nikaiw/VMkatz)
  (MIT); `identify` labels the container.
- **gomount reads APFS.** A clean-room backend (`gomount/fsx/apfs`): the
  container's newest checkpoint, the object maps, fixed and variable
  B-trees, every volume's file-system tree (inodes with extended fields,
  hashed and plain directory records, xattrs, data streams, extents), the
  sealed — hashed, headerless — tree of a System volume with its extents in
  the fext tree, and file content including decmpfs compression (zlib,
  LZVN, LZFSE; inline or resource fork — the LZVN/LZFSE decoders are ported
  from Apple's lzfse, BSD-3, in `gomount/lzfse`). The stack resolver peels a
  container into its volumes (`identify` lists them as `<partition>/apfsN`
  with name, role, UUID and the sealed/FileVault flags; `--volume 0` prefers
  the Data volume, then the System volume; a FileVault volume lists but its
  content does not read), `identify` guesses `macos (data)` / `macos
  (system)` and labels the Apple partition GUIDs. Snapshots, Fusion
  containers and LZBITMAP are out of scope.
- **The contract declares the layers; the Apple disk images are items.**
  `godaemonhunter/contract.yml` carries `layer1` and `layer2` — the
  registry hunt runs — so a driver that runs the parsers one container at
  a time over a staged host (DX_DFIR's loose-host path) reads the lists
  from the contract instead of keeping a copy; a test holds the contract
  and the binary's registry in step. gowindowlicker, godaemonhunter and
  the signatures scan take `.dmg` and `.sparseimage` files as disk-image
  items now that gomount reads them.
- **godaemonhunter hunts a Mac.** The same layered run over a macOS image
  or staged tree: Layer 1 gains `gomachost` (SystemVersion.plist, the
  SystemConfiguration host names and model, the system time zone and
  locale) and `gomacusers` (the OpenDirectory local node — dslocal users
  and groups, the account-policy times, the authentication authority; the
  hash blob reported present, never carried), both emitting the record
  types gohost and gousers do so the knowledge store reads a Mac
  unchanged; Layer 2 gains `golaunchd` (launchd jobs from every
  LaunchDaemons/LaunchAgents domain with the location's kind, domain and
  owner, and the `disabled*.plist` override tables) in the `service`
  stream. The Linux parsers read the macOS shapes of their artefacts:
  gosyslog `system.log`/`install.log`/`wifi.log` (two-digit zone offsets,
  the wifi dialect, bzip2 rotations through `discover.OpenAuto`), gowtmp
  the 628-byte `utmpx`, gocron `var/at/tabs`, `var/at/jobs` and
  `etc/periodic`, goshell the per-session histories, gousers
  `master.passwd`, gohost a staged `localtime` symlink's zone name. A new
  `pinfo/plist` package decodes XML (UTF-8 or UTF-16) and binary property lists (clean-room;
  proven against a reference encoder's bytes). gomount's catalogue gains
  the `macos-core` and `macos-system` sets; the image pull asks for
  `linux-core` and `macos-core`, then — when `gomount identify` shows a
  Data volume beside a System volume — pulls `macos-system` off the
  System volume in a second pass merged into the same staged tree, so the
  OS version and Apple's own launchd jobs are on the record. Not yet: the
  unified log, ASL, BTM, the TCC/KnowledgeC/quarantine databases,
  fseventsd.
- **Image runs carry provenance.** godaemonhunter's pull now asks gomount
  for the manifest, so every record from a disk image carries `Origin`
  (image, volume, path, inode) as the loose-tree path always could.
  `gomount materialise` gives each staged file the volume's modification
  time, so `SourceModified` and the year a yearless syslog stamp is
  anchored on speak of the evidence, not of the pull. gosyslog's own host
  field is now `Hostname` (as gojournal's): as `Host` it hid the
  envelope's knowledge block on every syslog record.
- **gomount reads HFS+.** A clean-room backend (`gomount/fsx/hfsplus`)
  for the Mac filesystem before APFS: the volume header, directly or
  through the classic HFS wrapper; the catalog, extents-overflow and
  attributes B-trees; forks that spill into the overflow tree; symbolic
  links; file and directory hard links through the private metadata
  directories; extended attributes; decmpfs content through the shared
  `gomount/fsx/decmpfs` package (the APFS backend now uses it too). HFSX
  is case-sensitive, HFS+ case-folded on lookup. The partition layer reads
  the **Apple Partition Map** (PowerPC-era disks, older external media,
  uncompressed DMGs), and `--volume 0` prefers an HFS+ volume holding
  `SystemVersion.plist` ahead of the Linux rule. Fixtures come from
  `gomount/fsx/hfsplus/hfstest` (`mkhfs`): no Linux build host can format
  HFS+, so the volume is written from the format — with a real index
  level, fragmented forks, links and every decmpfs shape — and both Mac
  backends are also tested against volumes Apple's own tools wrote: the
  raw disks of Homebrew's `transmission-2.61.dmg` and `container-apfs.dmg`
  cask fixtures (BSD-2, `THIRD_PARTY_NOTICES.md`), committed under
  `gomount/fsx/testdata/`.
- **gomount reads Apple disk images.** A clean-room UDIF reader
  (`gomount/image/dmg.go`): the `koly` trailer, the `mish` block tables
  from the XML plist or the classic resource fork, and the chunks decoded
  on demand behind a small cache — zero-fill, raw, ADC, zlib, bzip2 and
  LZFSE — so a `.dmg` is the raw disk it holds and the partition layer and
  the HFS+/APFS backends read it unchanged (`identify` labels it `dmg`).
  LZMA (ULMO) chunks, segmented `.dmgpart` sets and encrypted images are
  refused with a clear error. `.sparseimage` and `.sparsebundle` (the
  directory as `<image>`) read too, unwritten bands as zeros. The LZFSE
  decoder now lets a match reach into an earlier block of the same stream,
  as Apple's does — a DMG's 1 MiB chunks span several blocks. Tested
  byte for byte against Homebrew's hdiutil-made fixtures (committed under
  `gomount/image/testdata/`) and dfvfs's `hfsplus.sparseimage` (Apache-2.0).
- **gomount `materialise` speaks the batch contract**: ONE JSON summary line
  on stdout and the 0/1/2/3 exit table (0 ok, 1 nothing pulled, 2 config
  error, 3 partial), so a lane can run it per image like any dispatcher.
  New sets: `winevt`, `prefetch`, `mft`, `recent`, `recyclebin`, and
  `windows-core` (every Windows set in one); `linux-core` gains
  `usr/lib/os-release`, `utmp` and `.Trash-*`. The Dockerfile stamps
  `main.version`.
- **Versions.** The galaxy is 0.4.0; the images byakugan 0.4.0, gomount
  0.2.0, gowindowlicker 0.2.0, godaemonhunter 0.2.0, signatures 0.3.0
  (`TOOL_VERSION`; the Go images build the engines' published `v0.2.0`
  module tags, which carry every feature above). The ported VM-disk
  readers and the LZFSE/LZVN decoders are attributed in
  `THIRD_PARTY_NOTICES.md`.
- **plaso `image_export` runs again.** The dispatcher handed it
  `--temporary_directory`, which only `log2timeline`/`psort` accept —
  argparse exit 2 on every image; it now points `TMPDIR` at the work dir
  instead. Plaso's own log defaults to `./image_export-<ts>.log.gz`, opened
  lazily on the first warning, and the container's cwd is the read-only
  rootfs — the first warning was an `OSError` and a failed item; the
  sub-tool passes `--logfile` beside its item (`image_export-plaso.log`).
  An APFS/LVM image stopped at plaso's interactive volume prompt and, with
  stdin closed, exported nothing: the contract gains
  `PLASO_IMAGE_EXPORT_VOLUMES` (default `all`), so `--volumes` is never
  left to the prompt. With an argparse-strict stub test. (#81)

## 0.3.2

- **`byakugan` discovers DX_DFIR's per-collection, per-host processed
  tree** — the engine pin advances to Byakugan #126 (`1d1b837`, merged): sources
  are found by the files each tool writes, at any depth under the
  tool-named leaf (`processed/<tool>/[<collection>/]<host>/…`), one
  isolated store each and named after the path under the leaf so two
  collections never share a store; the older flat leaves keep building
  beside them, and the exchange's behaviour bridge reads the signatures
  image's per-item detection folders. Image 0.3.2.
- **A capture's output folder drops its extension** — `zeek` and the
  `signatures` suricata sub-tool name the per-capture folder
  `captures_cap/`, not `captures_cap.pcap/` (the extension says nothing
  about the evidence and the CAR engine names its source after the
  folder); two captures differing only by extension keep their full names
  rather than one being skipped as the other's "done" output.
- **`plaso`'s `psort` renders beside the storage file.** Its per-item
  folder is the storage file's name without `.plaso`, collapsing
  log2timeline's own `<item>/<item>.plaso` to `<item>`: with `OUT_DIR` at
  the log2timeline output root, `timeline.jsonl` (and `psort.log`,
  `psort.jsonl`) land in the one `<item>/` folder the `.plaso` already sits
  in, never in a second `<item>_<item>.plaso/` tree beside it. A consumer
  that kept psort's output root separate is unaffected (its item names
  only lose the extension).
- **`build-all.sh` provisions a bare standalone clone itself, and is
  standalone ONLY.** It used to demand an `ansible-playbook` on PATH and
  stop there, leaving the `community.docker` collection and the docker SDK
  its modules import for the operator to discover one failure at a time.
  It now installs the pinned controller layer (ansible-core + the docker
  SDK, an exact lock written in the script itself) into `<repo>/.venv` and
  the pinned `community.docker 3.10.3` into `<repo>/.ansible/collections`,
  put on `ANSIBLE_COLLECTIONS_PATH` for the run — per checkout, as the
  invoking user, no sudo, nothing written to `ansible.cfg` or anywhere a
  consumer's tooling could pick it up, reinstalling only when the pins
  change — and preflights what it cannot install (python3 ≥ 3.11 with the
  venv module, the docker CLI, a daemon this user may talk to, BuildKit)
  with the fix named on each failure. `--preflight` prepares and verifies
  without building; `GODFIR_ANSIBLE` uses a host's own ansible (its python
  checked for the docker SDK); `GODFIR_VENV` relocates the venv; unknown
  options are refused instead of being forwarded as image names. The
  script refuses to run from a checkout that is a submodule of another
  repository: a consumer builds through the `godfir_build` role from its
  own tooling (DX_DFIR: `dxdfir build-docker`). `.venv` and `.ansible` are
  gitignored and `build_ignore`d from the collection artifact.

## 0.3.1

- **`byakugan` bakes the engine's Elastic detection rules-as-code** — the
  detections move out of DX_DFIR's retired host-python package into the
  byakugan repo itself (its `rules/`: the pinned top-level rule set, the
  `car-detections/` lookup-index contract, the `cti/` indicator-match rule
  — the image clones that repo at the pin anyway, so the rules ride the
  clone). The engine pin advances to the merged move (Byakugan #125) and
  the image bakes `/rules` from it, where `stix-export` already defaults
  its pattern resolution; the `rules` mount now *overrides* the baked set
  instead of supplying the only one. The engine's own `rules/validate.py`
  gates the set during the build: a malformed rule, or drift from its
  `PINNED_IDS`, fails the image — and the engine's test suite holds the
  same gate plus the cti-* template cross-checks. New
  `THIRD_PARTY_NOTICES.md` records the terms of everything the builds
  fetch (DetectRaptor, ET Open, Hayabusa); image 0.3.1.

## 0.3.0

- **`byakugan` carries the STIX/CTI exchange** — the engine pin advances to
  the merged `byakugan.exchange` (Byakugan #124) and the image version to
  0.3.0: four new dispatcher sub-tools beside
  `build|timeline|verify|load|car-vocab` — `stix-export` (detection hits →
  STIX 2.1 sightings +
  indicators, the projection's `stix_bundle.json` merged through),
  `stix-behaviour` (the detection lanes joined to CAR entities as sightings
  over spindle-keyed observed-data), `cti-pull` (OpenCTI indicators → the
  `cti-*` Elastic `_bulk` copy; the one input-less sub-tool) and
  `cti-sightings` (indicator-match alerts → sightings pushed back). The
  contract declares each sub-tool's env block, the shared
  `BYAKUGAN_OPENCTI_*` wire (the token rides env only, never argv), the
  optional `/rules` mount (the deployment's rules-as-code — the engine
  ships none), and the widened `network: optional` note; the `input` mount
  is `required: false` now, for cti-pull's sake, with the engine itself
  refusing a missing input everywhere else.

## 0.2.0

- **`gowindowlicker`** — the Windows matrix as one structured binary: the
  twelve Windows Go parsers move under one directory, one module and one
  FROM-scratch image, every parser a package (`gowindowlicker/prefetch`,
  `gowindowlicker/rb`, …) and a sub-tool of one ~8 MB static binary. Bare
  invocation (or `lick`) is the sweep — every parser over one evidence
  tree, each into its own `<OUT_DIR>/<subtool>/` tree, one aggregate JSON
  summary line — and the argv debug modes ride the dispatcher
  (`gowindowlicker gorb -f FILE`). Each parser keeps its canonical tool
  name, `<SUBTOOL>_*` env block, record shapes and record-file names — the
  interface byakugan and the pipeline consume. The per-tool `batch.go`
  copies collapse into the module's shared `batch/` package
  (`<TOOL>_FORMAT`/CSV kept). The standalone per-parser images, contracts
  and Dockerfiles are retired; `images.yml` replaces the twelve entries
  with one `gowindowlicker` entry whose `subtool_aliases` carry the parser
  names and their EZ-tool names, so `build-all.sh goprefetch` (or `pecmd`)
  resolves to the one image with the "that's a sub-tool now" note.
- **The .NET per-tool lane is retired** — `godfir-tool/` and its five
  images (`sqlecmd`, `bstrings`, `iisgeolocate`, `recentfilecacheparser`,
  `rla`) are removed as succeeded. The five names move to `images.yml`'s
  `unbuildable`, so a consumer naming one gets the stated refusal instead
  of "unknown tool".

## 0.1.0

The repository becomes the plug-and-play BUILD galaxy for the `get-sybers/*`
hardened tool images:

- **`images.yml`** — the canonical root inventory of every image this repo
  builds (the Windows Go parsers, godaemonhunter, gomount, the `.NET`
  per-tool images from the parameterized `godfir-tool/Dockerfile`, and the
  pipeline images), with contexts, dockerfiles, build args, aliases, the
  environment-overridable engine pins (`env_args`), the `unbuildable`
  refusals, and the namespace's `non_tool_repos`. `conform.sh`'s inventory
  consistency check runs against it, and consumers (DX_DFIR at its submodule
  pin) read exactly this file — no consumer-side image list to drift.
- **`godfir_build` role + `playbooks/build_images.yml`** — the build logic as
  ansible tasks end to end: manifest/alias resolution, BuildKit builds
  stamped with the source revision (`com.get-sybers.src`, staleness-replaced
  without `--force`), and the hardening verification on every result (static
  contract, shell-free filesystem scan, and each image's own
  `/etc/dfir-hardened` posture declaration held to the actual filesystem).
- **`build-all.sh`** — now a thin launcher of the collection playbook: no
  image list, no logic. It exists solely for standalone use of this repo;
  integrating consumers use the role.
- **`godfir_build` runtime entries** — `tasks_from: verify` (the supply-chain
  gate: every namespace ref a caller is about to run must be a manifest image
  still carrying the hardened contract on the host; digest pins normalize for
  membership, non-namespace refs pass) and `tasks_from: audit` (every
  manifest image present + hardened, no unexpected namespace image; allow-list
  = the manifest + `non_tool_repos`) — the ansible successors of DX_DFIR's
  retired python guard.
- **molecule coverage** — `roles/godfir_build/molecule/default` runs the whole
  gate matrix offline against a committed FROM-scratch fixture (`molecule
  test`): the build with stamps and env pins, molecule's own idempotence
  gate, staleness replacement, alias/subtool resolution, the four build
  negatives (unknown, unbuildable, declared-shell violation, missing
  declaration), the runtime verify gate (pass / unknown / digest pin /
  wrong uid) and the audit (clean + aggregated violations with the
  `non_tool_repos` exemption honoured).
- **`galaxy.yml`** — the repo installs as the `get_sybers.godfir_toolz`
  collection (`ansible-galaxy collection install git+https://github.com/Get-Sybers/GoDFIR-toolz.git`),
  carrying the manifest, the build role and every build context.
