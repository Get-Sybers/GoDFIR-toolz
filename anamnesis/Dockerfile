# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# get-sybers/anamnesis — the Anamnesis memory-forensics engine (pure Go on
# MemProcFS) in one hardened image. The engine is imported from its published
# module at build time (github.com/Get-Sybers/Anamnesis via the Go module
# proxy, checksum-verified against sum.golang.org) — no git clone, no Go
# source in this repo. Runtime interface: contract.yml; symbol cache, offline
# recovery and hardening shape: README.md.
ARG GO_IMAGE=golang:1.27-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50
ARG BASE=debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
# the ONE place the engine version is set: a release tag of the published
# module; consumers build without a REF arg and inherit it
ARG ANAMNESIS_REF=v0.6.1
# MemProcFS pin: the release TAG is major.minor but the asset name carries the full
# patch + date stamp — bump tag, asset and checksum together
ARG MEMPROCFS_VERSION=5.19.7
ARG MEMPROCFS_TAG=v5.19
ARG MEMPROCFS_ASSET=MemProcFS_files_and_binaries_v5.19.7-linux_x64-20261219.tar.gz
ARG MEMPROCFS_SHA256=4e1c45fd0fe84d445c548849f15bedc947dd39c70c788fd0c7bd28edfd283571
ARG DFIR_UID=2000
ARG DFIR_GID=2000
# what the engine binary self-reports (`anamnesis --version`): that release's version
ARG TOOL_VERSION=0.6.1
ARG GODFIR_REVISION=unknown
# the get-sybers image release this Dockerfile ships as: the ONE version the
# workflow tags the pushed container with (synchronised across images, §31)
ARG GODFIR_RELEASE=v0.6.2

# glibc builder, NOT alpine: purego's cgo-free dlopen still links libc, so the
# binary carries a dynamic loader reference — built on musl it cannot exec on
# the trixie (glibc) runtime rootfs
FROM ${GO_IMAGE} AS build
ARG ANAMNESIS_REF
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
# ANAMNESIS_REF is the pin, a tag or a commit; hadolint sees no version in it
# hadolint ignore=DL3062
RUN go install -trimpath -ldflags='-s -w' -tags memprocfs \
      "github.com/Get-Sybers/Anamnesis/cmd/anamnesis@${ANAMNESIS_REF}"
# build-stage sanity gate
RUN /go/bin/anamnesis --version
# the engine's seed data travels with the published module; stage it out of the
# module cache. Globbed, not spelled from ANAMNESIS_REF: a commit-sha override
# lands in the cache under its resolved pseudo-version, not the raw ref, and
# this stage's cache holds exactly one anamnesis version either way.
RUN set -eux; \
    MODDIR="$(find "$(go env GOMODCACHE)/github.com/!get-!sybers" -maxdepth 1 -name '!anamnesis@*' -print -quit)"; \
    cp -a "$MODDIR/seeds/anamnesis-offsets" /seed-offsets; \
    cp -a "$MODDIR/seeds/anamnesis-signatures" /seed-signatures

FROM ${BASE} AS memprocfs
ARG MEMPROCFS_TAG
ARG MEMPROCFS_ASSET
ARG MEMPROCFS_SHA256
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends curl ca-certificates; \
    rm -rf /var/lib/apt/lists/*
RUN set -eux; \
    test -n "${MEMPROCFS_SHA256}" || { echo "MEMPROCFS_SHA256 must be pinned in this Dockerfile" >&2; exit 1; }; \
    url="https://github.com/ufrisk/MemProcFS/releases/download/${MEMPROCFS_TAG}/${MEMPROCFS_ASSET}"; \
    curl -fsSL "$url" -o /tmp/mpfs.tgz; \
    echo "${MEMPROCFS_SHA256}  /tmp/mpfs.tgz" | sha256sum -c -; \
    mkdir -p /extract /opt/anamnesis/lib; \
    tar -xzf /tmp/mpfs.tgz -C /extract; \
    cp "$(find /extract -name vmm.so | head -1)" /opt/anamnesis/lib/; \
    cp "$(find /extract -name leechcore.so | head -1)" /opt/anamnesis/lib/; \
    # libpdbcrust*: THE Linux PDB parser vmm.so dlopens (no symbols at all without it);
    # libMSCompression: Win10 XPRESS compressed-memory pages — all three must exist in the release
    cp "$(find /extract -name libpdbcrust.so | head -1)" /opt/anamnesis/lib/; \
    cp "$(find /extract -name libpdbcrust2.so | head -1)" /opt/anamnesis/lib/; \
    cp "$(find /extract -name libMSCompression.so | head -1)" /opt/anamnesis/lib/; \
    if find /extract -name info.db | head -1 | grep -q .; then \
      cp "$(find /extract -name info.db | head -1)" /opt/anamnesis/lib/; \
    fi

# glibc + libusb-1.0 stay (the .so need them); the hardener installs into a throwaway dir and leaves no python
FROM ${BASE} AS hardened
ARG DFIR_UID
ARG DFIR_GID
COPY --from=build /go/bin/anamnesis /opt/anamnesis/anamnesis
COPY --from=memprocfs /opt/anamnesis/lib /opt/anamnesis/lib
COPY --from=build /seed-offsets/ /opt/anamnesis/seed-offsets/
COPY --from=build /seed-signatures/ /opt/anamnesis/seed-signatures/
COPY anamnesis/contract.yml /opt/anamnesis/contract.yml
COPY hardening/harden.yml hardening/requirements.txt /tmp/hardening/
RUN set -eux; \
    # the symbol-cache mount point (contract mount `symbols`; README: Symbols)
    mkdir -p /opt/anamnesis/lib/Symbols; \
    apt-get update; \
    apt-get install -y --no-install-recommends python3 python3-pip libusb-1.0-0; \
    # keep libusb next to the bundled MemProcFS libs so it survives the scratch copy via LD_LIBRARY_PATH
    cp -a /usr/lib/*/libusb-1.0.so.0* /opt/anamnesis/lib/ 2>/dev/null || true; \
    if ! find /opt/anamnesis/lib -maxdepth 1 -name 'libusb-1.0.so.0*' -print -quit | grep -q .; then \
      libusb_path="$(find / -name 'libusb-1.0.so.0*' 2>/dev/null | head -1)"; \
      test -n "$libusb_path"; \
      cp -a "$libusb_path" /opt/anamnesis/lib/; \
    fi; \
    pip3 install --no-cache-dir --break-system-packages --target /tmp/ansible \
      --require-hashes -r /tmp/hardening/requirements.txt; \
    chmod -R a+rX /opt/anamnesis; \
    PYTHONPATH=/tmp/ansible /tmp/ansible/bin/ansible-playbook -c local -i localhost, \
      /tmp/hardening/harden.yml \
      -e harden_uid=${DFIR_UID} -e harden_gid=${DFIR_GID} \
      -e harden_tool=anamnesis -e harden_static_binary=false -e harden_shell=false -e harden_python=false; \
    rm -rf /tmp/ansible /etc/ansible /root/.ansible /tmp/hardening \
           /usr/bin/python3* /usr/lib/python3* /usr/local/lib/python3* \
           /usr/lib/python3.* /etc/python3* \
           /bin/sh /bin/dash /bin/bash /bin/rbash \
           /usr/bin/sh /usr/bin/dash /usr/bin/bash /usr/bin/rbash /usr/bin/perl*

FROM scratch
COPY --from=hardened / /
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG ANAMNESIS_REF
ARG MEMPROCFS_VERSION
ARG TOOL_VERSION
ARG GODFIR_REVISION
ARG GODFIR_RELEASE
# vmm.so is dlopen'd from ANAMNESIS_VMM_LIB; LD_LIBRARY_PATH resolves leechcore.so beside it
ENV PATH=/opt/anamnesis:/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin \
    HOME=/tmp \
    XDG_CACHE_HOME=/tmp/.cache \
    LD_LIBRARY_PATH=/opt/anamnesis/lib \
    ANAMNESIS_VMM_LIB=/opt/anamnesis/lib/vmm.so
USER ${DFIR_UID}:${DFIR_GID}
ENTRYPOINT ["/opt/anamnesis/anamnesis"]
LABEL org.opencontainers.image.title="get-sybers/anamnesis" \
      org.opencontainers.image.description="Anamnesis (pure-Go memory forensics on MemProcFS) for the DX_DFIR memory lane: the engine imported from its published Go module at the pinned release tag (-tags memprocfs, CGO_ENABLED=0, proxy + checksum-db verified), the MemProcFS vmm/leechcore/libpdbcrust/libMSCompression libraries bundled at a pinned, sha256-verified release, and the PDB symbol cache supplied by a read-write bind mount at /opt/anamnesis/lib/Symbols that persists across runs (always offline — no symbol variable, no PDB download, no network). Self-orchestrating, env-driven batch over a mounted memory-image tree, one JSON summary line. Hardened: uid0 renamed+locked, no python/apt/pip/sudo/setuid/shell, runs as uid 2000; glibc + libusb-1.0 kept for the native libraries." \
      org.opencontainers.image.source="https://github.com/Get-Sybers/Anamnesis" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${TOOL_VERSION}" \
      org.opencontainers.image.revision="${GODFIR_REVISION}" \
      com.get-sybers.tool="anamnesis" \
      com.get-sybers.hardened="true" \
      com.get-sybers.contract="1" \
      com.get-sybers.godfir-release="${GODFIR_RELEASE}" \
      com.get-sybers.engine-ref="${ANAMNESIS_REF}" \
      com.get-sybers.anamnesis.ref="${ANAMNESIS_REF}" \
      com.get-sybers.memprocfs.version="${MEMPROCFS_VERSION}"
