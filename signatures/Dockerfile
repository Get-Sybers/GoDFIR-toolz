# syntax=docker/dockerfile:1
# get-sybers/signatures — the whole detection lane in one hardened image (YARA +
# Suricata + Hayabusa + Zircolite + the gomount→goyara scan pipe) behind the
# static signatures-entry dispatcher. Shape B; declared deviations shell=true,
# static_binary=false; no python interpreter at runtime (Zircolite's bundle
# carries an embedded runtime that runs only Zircolite). Semantics, env
# blocks and run docs: README.md.
ARG BASE=debian:trixie-slim
# YARA's release tag and the commit it names, which content-addresses the tree
ARG YARA_VERSION=4.6.0
ARG YARA_COMMIT=6d47342e825e59f5d8f20874d0778332bcec83a6
ARG HAYABUSA_VERSION=4.6.0
ARG ZIRCOLITE_VERSION=4.11.0
# SigmaHQ at the revision the pinned Zircolite's own rulesets were converted
# from (its rules/release-manifest.json), so raw and records mode run one
# rules revision; the git commit id content-addresses the whole tree
ARG SIGMA_COMMIT=97a340da810a1dc0a0f937caf462c912a9923528
ARG GO_IMAGE=golang:1.27-trixie
ARG TOOL_VERSION=0.5.1
ARG GOMOUNT_VERSION=0.5.0
ARG GODFIR_REVISION=unknown
# the get-sybers image release this Dockerfile ships as: the ONE version the
# workflow tags the pushed container with (synchronised across images, §31)
ARG GODFIR_RELEASE=v0.4.1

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

# goyara: cgo against the libyara built above
FROM ${GO_IMAGE} AS goyara-build
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends pkg-config libjansson-dev libmagic-dev libssl-dev; \
    rm -rf /var/lib/apt/lists/*
COPY --from=yara-build /out/usr/local/ /usr/local/
WORKDIR /src/goyara
COPY signatures/goyara/go.mod signatures/goyara/go.sum ./
RUN go mod download
COPY signatures/goyara/ ./
RUN CGO_ENABLED=1 go build -trimpath -ldflags='-s -w' -o /out/goyara .

# signatures-entry: the static dispatcher (this directory's module)
FROM ${GO_IMAGE} AS entry-build
ARG TOOL_VERSION
WORKDIR /src/signatures
COPY signatures/go.mod signatures/go.sum ./
RUN go mod download
COPY signatures/*.go signatures/contract.yml ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${TOOL_VERSION}" -o /out/signatures-entry .
# build-stage sanity gate
RUN /out/signatures-entry --version

# SigmaHQ fitted onto the Go parsers' records (the zircolite sub-tool's
# records mode): sigma_records.py converts the pinned tree with pySigma's
# SQLite backend into one Zircolite ruleset per record shape plus the
# records.json manifest the sub-tool reads. Build stage only: pySigma, git
# and the rule tree never reach the image, only the rulesets and the licence.
FROM ${BASE} AS sigma-records
ARG SIGMA_COMMIT
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends python3 python3-venv git ca-certificates; \
    rm -rf /var/lib/apt/lists/*
COPY signatures/sigma_records.py signatures/sigma_records.requirements.txt /src/
RUN set -eux; \
    git init -q /src/sigma; \
    git -C /src/sigma fetch -q --depth 1 https://github.com/SigmaHQ/sigma.git "${SIGMA_COMMIT}"; \
    git -C /src/sigma -c advice.detachedHead=false checkout -q FETCH_HEAD; \
    test "$(git -C /src/sigma rev-parse HEAD)" = "${SIGMA_COMMIT}"; \
    python3 -m venv /venv; \
    /venv/bin/pip install --no-cache-dir -r /src/sigma_records.requirements.txt; \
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
    # sanity gate: the series suricata_rules.py takes its rules for
    suricata -V | grep -Fq 'Suricata version 8.0.'; \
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
ARG ZC_SHA_amd64=461ff87d74f820d19ccd73a32dedfebd66232b30dcd165ce8ca1804209a5d55a
ARG ZC_SHA_arm64=182205a315760ec0bfaa43860e4c1fbcebe23d3042a4f27c65af5e3044020efc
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
COPY signatures/scan-list.sh /opt/dxdfir/scan-list.sh
COPY signatures/contract.yml /opt/dxdfir/contract.yml
# bake the pinned DetectRaptor YARA ruleset (download, per-asset sha256, dedup-merge) at build time
COPY signatures/detectraptor.py /tmp/detectraptor.py
RUN set -eux; \
    python3 /tmp/detectraptor.py --rules-dir /opt/dxdfir/yara-rules; \
    test -s /opt/dxdfir/yara-rules/detectraptor/detectraptor.yar; \
    rm -f /tmp/detectraptor.py
# bake the pinned ET Open Suricata ruleset the same way
COPY signatures/suricata_rules.py /tmp/suricata_rules.py
RUN set -eux; \
    python3 /tmp/suricata_rules.py --rules-dir /opt/dxdfir/suricata-rules; \
    test -s /opt/dxdfir/suricata-rules/suricata.rules; \
    rm -f /tmp/suricata_rules.py
COPY hardening/harden.yml hardening/requirements.txt /tmp/hardening/
RUN set -eux; \
    chmod 0755 /opt/dxdfir/scan-list.sh; \
    chmod 0644 /opt/dxdfir/contract.yml; \
    chmod -R a+rX /opt/dxdfir/yara-rules /opt/dxdfir/suricata-rules /opt/dxdfir/hayabusa /opt/dxdfir/zircolite; \
    # the hardening controller, pinned by hardening/requirements.txt, installed
    # into a throwaway dir the last line removes with the rest of python
    pip3 install --no-cache-dir --break-system-packages --target /tmp/ansible \
      -r /tmp/hardening/requirements.txt; \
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
COPY --from=goyara-build  /out/goyara  /usr/local/bin/goyara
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
