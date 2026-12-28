# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# get-sybers/signatures — the whole detection lane in one hardened image (YARA +
# Suricata + Hayabusa + Zircolite + the gomount→goyara scan pipe) behind the
# static signatures-entry dispatcher. Shape B; declared deviations shell=true,
# static_binary=false; no python interpreter at runtime (Zircolite's bundle
# carries an embedded runtime that runs only Zircolite). Semantics, env
# blocks and run docs: README.md. Its own code is installed from the releases of
# github.com/Get-Sybers/DeezzDetections: no Go source of it lives in this repo.
ARG BASE=debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
# YARA's release tag and the commit it names, which content-addresses the tree
ARG YARA_VERSION=4.6.0
ARG YARA_COMMIT=6d47342e825e59f5d8f20874d0778332bcec83a6
ARG HAYABUSA_VERSION=4.6.0
ARG ZIRCOLITE_VERSION=4.12.0
# SigmaHQ at the revision the pinned Zircolite's own rulesets were converted
# from (its rules/release-manifest.json), so raw and records mode run one
# rules revision; the git commit id content-addresses the whole tree
ARG SIGMA_COMMIT=7e5653f48a85fd2e12f79f2ead7451776e49dce0
# DetectRaptor's rules have no releases: its newest commit, whose id
# content-addresses every rule file
ARG DETECTRAPTOR_COMMIT=5d75cf8901e53d8bab1031e0f448d22929997e86
ARG GO_IMAGE=golang:1.27-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50
# signatures-entry, with the rule importers and scan-list.sh of its release
ARG TOOL_VERSION=0.6.2
ARG GOYARA_VERSION=0.1.3
ARG GOMOUNT_VERSION=0.7.1
ARG GODFIR_REVISION=unknown
# the get-sybers image release this Dockerfile ships as: the ONE version the
# workflow tags the pushed container with (synchronised across images, §31)
ARG GODFIR_RELEASE=v0.5.4

# gomount: imported from its published module at build time
# (github.com/Get-Sybers/gomount); CGO-free (the stream verb links nothing;
# mount only execs ntfs-3g) — no Go source lives in this repo.
FROM ${GO_IMAGE} AS gomount-build
ARG GOMOUNT_VERSION
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
RUN go install -trimpath -ldflags="-s -w -X main.version=${GOMOUNT_VERSION}" \
      github.com/Get-Sybers/gomount@v${GOMOUNT_VERSION}

# YARA at its upstream release: the package of Debian's stable release trails
# it. The options are the package's. goyara links the library, the yara
# sub-tool and scan-list.sh run the program.
FROM ${BASE} AS yara-build
ARG YARA_VERSION
ARG YARA_COMMIT
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates git autoconf automake libtool \
        make gcc libc6-dev pkg-config flex bison libjansson-dev libmagic-dev libssl-dev; \
    rm -rf /var/lib/apt/lists/*
WORKDIR /src/yara
RUN set -eux; \
    git init -q .; \
    git fetch -q --depth 1 https://github.com/VirusTotal/yara.git "${YARA_COMMIT}"; \
    git -c advice.detachedHead=false checkout -q FETCH_HEAD; \
    test "$(git rev-parse HEAD)" = "${YARA_COMMIT}"; \
    ./bootstrap.sh; \
    ./configure --prefix=/usr/local --disable-static --with-crypto \
        --enable-cuckoo --enable-magic --enable-macho --enable-dex; \
    make -j "$(nproc)"; \
    make install DESTDIR=/out
# sanity gate: exactly the pinned version
RUN LD_LIBRARY_PATH=/out/usr/local/lib /out/usr/local/bin/yara --version | grep -Fx "${YARA_VERSION}"

# goyara: imported from its published module, with cgo against the libyara
# built above
FROM ${GO_IMAGE} AS goyara-build
ARG GOYARA_VERSION
ENV GOTOOLCHAIN=auto CGO_ENABLED=1
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends pkg-config libjansson-dev libmagic-dev libssl-dev; \
    rm -rf /var/lib/apt/lists/*
COPY --from=yara-build /out/usr/local/ /usr/local/
RUN go install -trimpath -ldflags="-s -w" \
      github.com/Get-Sybers/DeezzDetections/goyara@v${GOYARA_VERSION}

# signatures-entry: the static dispatcher, imported from its published module.
# The module also holds what the stages below run or bake, at the same version:
# the rule importers and the legacy YARA loop.
FROM ${GO_IMAGE} AS entry-build
ARG TOOL_VERSION
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
RUN set -eux; \
    go install -trimpath -ldflags="-s -w -X main.version=${TOOL_VERSION}" \
      "github.com/Get-Sybers/DeezzDetections@v${TOOL_VERSION}"; \
    mkdir -p /out/module; \
    mv /go/bin/DeezzDetections /out/signatures-entry; \
    module="$(go list -m -f '{{.Dir}}' "github.com/Get-Sybers/DeezzDetections@v${TOOL_VERSION}")"; \
    for file in detectraptor.py suricata_rules.py sigma_records.py scan-list.sh; do \
      cp "$module/$file" /out/module/; \
    done
# build-stage sanity gate, and the contract this release carries
RUN set -eux; \
    /out/signatures-entry --version; \
    /out/signatures-entry --print-contract > /out/module/contract.yml

# git and python for the two rule stages below; neither reaches the image
FROM ${BASE} AS rules-base
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends python3 python3-venv git ca-certificates; \
    rm -rf /var/lib/apt/lists/*

# DetectRaptor's YARA rules, read from the pinned commit and merged into one
# ruleset without duplicate names
FROM rules-base AS detectraptor
ARG DETECTRAPTOR_COMMIT
COPY --from=entry-build /out/module/detectraptor.py /src/
RUN set -eux; \
    git init -q /src/detectraptor; \
    git -C /src/detectraptor remote add origin https://github.com/mgreen27/DetectRaptor.git; \
    git -C /src/detectraptor sparse-checkout set yara; \
    git -C /src/detectraptor fetch -q --depth 1 --filter=blob:none origin "${DETECTRAPTOR_COMMIT}"; \
    git -C /src/detectraptor -c advice.detachedHead=false checkout -q FETCH_HEAD; \
    test "$(git -C /src/detectraptor rev-parse HEAD)" = "${DETECTRAPTOR_COMMIT}"; \
    python3 /src/detectraptor.py --rules-dir /out/yara-rules --checkout /src/detectraptor; \
    test -s /out/yara-rules/detectraptor/detectraptor.yar

# SigmaHQ fitted onto the Go parsers' records (the zircolite sub-tool's
# records mode): sigma_records.py converts the pinned tree with pySigma's
# SQLite backend into one Zircolite ruleset per record shape plus the
# records.json manifest the sub-tool reads. Build stage only: pySigma, git
# and the rule tree never reach the image, only the rulesets and the licence.
FROM rules-base AS sigma-records
ARG SIGMA_COMMIT
COPY --from=entry-build /out/module/sigma_records.py /src/
COPY signatures/sigma_records.requirements.txt /src/
RUN set -eux; \
    git init -q /src/sigma; \
    git -C /src/sigma fetch -q --depth 1 https://github.com/SigmaHQ/sigma.git "${SIGMA_COMMIT}"; \
    git -C /src/sigma -c advice.detachedHead=false checkout -q FETCH_HEAD; \
    test "$(git -C /src/sigma rev-parse HEAD)" = "${SIGMA_COMMIT}"; \
    python3 -m venv /venv; \
    /venv/bin/pip install --no-cache-dir --require-hashes -r /src/sigma_records.requirements.txt; \
    /venv/bin/python /src/sigma_records.py --sigma-dir /src/sigma --out-dir /out/records --revision "${SIGMA_COMMIT}"; \
    cp /src/sigma/LICENSE /out/records/LICENSE.SigmaHQ; \
    test -s /out/records/records.json

FROM ${BASE} AS hardened
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG HAYABUSA_VERSION
ARG TARGETARCH
# pinned Hayabusa, downloaded + sha256-verified at build time (the release's own published checksums)
ARG HB_SHA_amd64=50a6edb61720e3b41130dd9e6346371c44be595d736c59a5296397b00f371d7b
ARG HB_SHA_arm64=a99575062474f86ac1212572618833b4c65e929a2db8c55841dd2db1a42f1174
RUN set -eux; \
    # Suricata comes from Debian's backports, which carry upstream's newest
    # release; the stable package is a major version behind
    sed -i 's/^Suites: trixie trixie-updates$/& trixie-backports/' /etc/apt/sources.list.d/debian.sources; \
    grep -q 'trixie-backports' /etc/apt/sources.list.d/debian.sources; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        python3 python3-pip ca-certificates curl unzip \
        ewf-tools ntfs-3g fuse3 libjansson4 libmagic1t64 libssl3t64; \
    apt-get install -y --no-install-recommends -t trixie-backports suricata; \
    case "${TARGETARCH:-amd64}" in \
      amd64) hbarch=x64;     hbsha="${HB_SHA_amd64}" ;; \
      arm64) hbarch=aarch64; hbsha="${HB_SHA_arm64}" ;; \
      *) echo "unsupported TARGETARCH '${TARGETARCH}'" >&2; exit 1 ;; \
    esac; \
    zip="hayabusa-${HAYABUSA_VERSION}-lin-${hbarch}-gnu.zip"; \
    curl -fsSL "https://github.com/Yamato-Security/hayabusa/releases/download/v${HAYABUSA_VERSION}/${zip}" -o /tmp/hb.zip; \
    printf '%s  /tmp/hb.zip\n' "${hbsha}" | sha256sum -c -; \
    mkdir -p /opt/dxdfir/hayabusa; \
    unzip -q /tmp/hb.zip -d /opt/dxdfir/hayabusa; \
    mv "/opt/dxdfir/hayabusa/hayabusa-${HAYABUSA_VERSION}-lin-${hbarch}-gnu" /opt/dxdfir/hayabusa/hayabusa; \
    chmod 0755 /opt/dxdfir/hayabusa/hayabusa; \
    rm -rf /opt/dxdfir/hayabusa/rules/.git /tmp/hb.zip; \
    # sanity gate: exactly the pinned version (fixed-string match on the banner's first two words),
    # and the dfir-timeline command signatures-entry drives exists (hayabusa 4 renamed it)
    /opt/dxdfir/hayabusa/hayabusa help | head -n 1 | cut -d' ' -f1-2 | grep -Fqx "Hayabusa v${HAYABUSA_VERSION}"; \
    /opt/dxdfir/hayabusa/hayabusa dfir-timeline --help >/dev/null
COPY --from=yara-build /out/usr/local/bin/yara /usr/local/bin/yara
COPY --from=yara-build /out/usr/local/lib/libyara.so.10* /usr/local/lib/
RUN ldconfig && yara --version
# pinned Zircolite, the standalone release bundle (its own Python runtime,
# dependencies and Sigma rulesets; LGPL-3.0-or-later, rules under their own
# licences in rules/licenses/), downloaded + sha256-verified against the
# release's SHA256SUMS. The signatures-entry `zircolite` sub-tool drives it.
ARG ZIRCOLITE_VERSION
ARG ZC_SHA_amd64=bf4b0e4c4de16e0ed854b1bbc313ea3f47d4c4a0569c5c6bd2d5d79ec502e680
ARG ZC_SHA_arm64=cde76d909f37746e77cfa78fef941eb255515c67347a93282b1f495c9f33d3a1
RUN set -eux; \
    case "${TARGETARCH:-amd64}" in \
      amd64) zcarch=linux-x64;   zcsha="${ZC_SHA_amd64}" ;; \
      arm64) zcarch=linux-arm64; zcsha="${ZC_SHA_arm64}" ;; \
      *) echo "unsupported TARGETARCH '${TARGETARCH}'" >&2; exit 1 ;; \
    esac; \
    zip="Zircolite-${ZIRCOLITE_VERSION}-${zcarch}.zip"; \
    curl -fsSL "https://github.com/wagga40/Zircolite/releases/download/v${ZIRCOLITE_VERSION}/${zip}" -o /tmp/zc.zip; \
    printf '%s  /tmp/zc.zip\n' "${zcsha}" | sha256sum -c -; \
    unzip -q /tmp/zc.zip -d /opt/dxdfir; \
    mv "/opt/dxdfir/Zircolite-${ZIRCOLITE_VERSION}-${zcarch}" /opt/dxdfir/zircolite; \
    # the manual and its pictures are not runtime; LICENSE, THIRD_PARTY_LICENSES and rules/licenses stay
    rm -rf /opt/dxdfir/zircolite/docs /opt/dxdfir/zircolite/pics /tmp/zc.zip; \
    # the bundle carries its rulesets and GUI twice (rules/ + _internal/rules,
    # gui/ + _internal/gui, ~65 MB); the sub-tool reads rules/, so the
    # _internal copies go, and only while they are byte-identical
    diff -rq /opt/dxdfir/zircolite/rules /opt/dxdfir/zircolite/_internal/rules; \
    diff -rq /opt/dxdfir/zircolite/gui /opt/dxdfir/zircolite/_internal/gui; \
    rm -rf /opt/dxdfir/zircolite/_internal/rules /opt/dxdfir/zircolite/_internal/gui; \
    # unzip keeps the archive's uid/gid: root owns the bundle like the rest of /opt/dxdfir
    chown -R 0:0 /opt/dxdfir/zircolite; \
    # sanity gate: exactly the pinned version, and the two rulesets the sub-tool defaults to
    HOME=/tmp /opt/dxdfir/zircolite/Zircolite --version 2>&1 | grep -Fq "${ZIRCOLITE_VERSION}"; \
    test -s /opt/dxdfir/zircolite/rules/rules_windows_merged.json; \
    test -s /opt/dxdfir/zircolite/rules/rules_linux.json; \
    rm -rf /tmp/.cache
# records mode's rulesets (SigmaHQ fitted onto the Go parsers' records)
COPY --from=sigma-records /out/records /opt/dxdfir/zircolite/records
COPY --from=entry-build /out/module/scan-list.sh /opt/dxdfir/scan-list.sh
COPY signatures/contract.yml /opt/dxdfir/contract.yml
COPY --from=detectraptor /out/yara-rules /opt/dxdfir/yara-rules
# sanity gate: this YARA compiles every rule (one bad rule fails the whole lane)
RUN yara --no-warnings /opt/dxdfir/yara-rules/detectraptor/detectraptor.yar /etc/debian_version
# bake the ET Open ruleset for the release series of the Suricata installed above
COPY --from=entry-build /out/module/suricata_rules.py /tmp/suricata_rules.py
RUN set -eux; \
    series="$(suricata -V | sed -nE 's/.*Suricata version ([0-9]+\.[0-9]+)\..*/\1/p')"; \
    python3 /tmp/suricata_rules.py --rules-dir /opt/dxdfir/suricata-rules --engine-version "$series"; \
    test -s /opt/dxdfir/suricata-rules/suricata.rules; \
    rm -f /tmp/suricata_rules.py
COPY hardening/harden.yml hardening/requirements.txt /tmp/hardening/
COPY --from=entry-build /out/module/contract.yml /tmp/hardening/contract.release.yml
RUN set -eux; \
    chmod 0755 /opt/dxdfir/scan-list.sh; \
    chmod 0644 /opt/dxdfir/contract.yml; \
    chmod -R a+rX /opt/dxdfir/yara-rules /opt/dxdfir/suricata-rules /opt/dxdfir/hayabusa /opt/dxdfir/zircolite; \
    # the hardening controller, pinned by hardening/requirements.txt, installed
    # into a throwaway dir the last line removes with the rest of python
    pip3 install --no-cache-dir --break-system-packages --target /tmp/ansible \
      --require-hashes -r /tmp/hardening/requirements.txt; \
    # sanity gate: the contract DX_DFIR drives this image by says what the one
    # of the installed release says
    PYTHONPATH=/tmp/ansible /tmp/ansible/bin/ansible localhost -c local -i localhost, \
      -e contract=/opt/dxdfir/contract.yml -e release=/tmp/hardening/contract.release.yml \
      -m ansible.builtin.assert \
      -a '{"that": "lookup(\"ansible.builtin.file\", contract) | from_yaml == lookup(\"ansible.builtin.file\", release) | from_yaml"}'; \
    PYTHONPATH=/tmp/ansible /tmp/ansible/bin/ansible-playbook -c local -i localhost, \
      /tmp/hardening/harden.yml \
      -e harden_uid=${DFIR_UID} -e harden_gid=${DFIR_GID} \
      -e harden_tool=signatures -e harden_static_binary=false -e harden_shell=true -e harden_python=false \
      -e '{"harden_extra_remove": ["/usr/bin/suricata-update", "/usr/bin/suricatasc", "/usr/bin/suricatactl", "/var/lib/suricata/update"]}'; \
    # ansible, python and bash go; sh/dash stay (declared); glibc/libgcc stay for the gnu Hayabusa build
    rm -rf /tmp/ansible \
           /etc/ansible /root/.ansible /tmp/hardening \
           /usr/bin/python3* /usr/lib/python3* /usr/bin/bash /bin/bash /usr/bin/perl* \
           /usr/bin/curl /usr/bin/unzip

FROM scratch
COPY --from=hardened / /
# goyara's libyara.so and its deps ride in with the hardened rootfs above; nothing extra needed
COPY --from=gomount-build /go/bin/gomount /usr/local/bin/gomount
COPY --from=goyara-build  /go/bin/goyara  /usr/local/bin/goyara
COPY --from=entry-build   /out/signatures-entry /usr/local/bin/signatures-entry
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    HOME=/tmp XDG_CACHE_HOME=/tmp/.cache
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG TOOL_VERSION
ARG GODFIR_REVISION
ARG GODFIR_RELEASE
# re-declared so the com.get-sybers.hayabusa.version / .zircolite.version / .sigma.revision labels carry them
ARG HAYABUSA_VERSION
ARG ZIRCOLITE_VERSION
ARG SIGMA_COMMIT
USER ${DFIR_UID}:${DFIR_GID}
ENTRYPOINT ["/usr/local/bin/signatures-entry"]
LABEL org.opencontainers.image.title="get-sybers/signatures" \
      org.opencontainers.image.description="The detection lane in one hardened image (YARA + Suricata + Hayabusa + Zircolite + the gomount->goyara scan pipe) behind a static Go dispatcher: signatures-entry yara|suricata|hayabusa|scan|zircolite self-orchestrates that sub-tool from its env block, one output folder per item, one JSON summary line. uid0 renamed+locked, no ansible/apt/pip/sudo/setuid, no python, runs as uid 2000; sh kept (declared) for the legacy per-file YARA loop." \
      org.opencontainers.image.source="https://github.com/Get-Sybers/GoDFIR-toolz" \
      org.opencontainers.image.licenses="MIT AND GPL-2.0-only AND GPL-3.0-only AND BSD-3-Clause AND LGPL-3.0-or-later AND DRL-1.1" \
      org.opencontainers.image.version="${TOOL_VERSION}" \
      org.opencontainers.image.revision="${GODFIR_REVISION}" \
      com.get-sybers.tool="signatures" \
      com.get-sybers.hardened="true" \
      com.get-sybers.contract="1" \
      com.get-sybers.godfir-release="${GODFIR_RELEASE}" \
      com.get-sybers.hayabusa.version="${HAYABUSA_VERSION}" \
      com.get-sybers.zircolite.version="${ZIRCOLITE_VERSION}" \
      com.get-sybers.sigma.revision="${SIGMA_COMMIT}"
