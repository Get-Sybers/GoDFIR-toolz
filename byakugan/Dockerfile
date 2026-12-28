# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# get-sybers/byakugan — the external Byakugan MITRE CAR engine, cloned + built
# into the image at the pinned ref. The entry point is the engine's own command,
# a static Go binary (byakugan build|timeline|verify|load|car-vocab, plus the
# STIX/CTI exchange: stix-export|stix-behaviour|cti-pull|cti-sightings). It
# starts the parts of the engine that stay Python (the Elastic loader, the STIX
# projection and exchange) from the baked tree. The engine repo ships
# the Elastic detection rules-as-code (its rules/), baked from the clone at
# /rules and gated at build by its own rules/validate.py; a runtime mount
# overrides. Shape B; declared deviation python=true; no shell. Dispatch
# semantics, env blocks and run docs: README.md.
ARG BASE=debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ARG GO_BASE=golang:1.27-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e
ARG BYAKUGAN_REPO=https://github.com/Get-Sybers/Byakugan
# the ONE place the engine version is set; consumers build without a REF arg and
# inherit it: a release of the engine, by its version and the full commit SHA
# (immutable) its tag names. The role godfir_pins raises both.
ARG BYAKUGAN_REF=d50c32bf87192cbbd77e8bbc51550b42ed986a21
ARG TOOL_VERSION=0.4.2
ARG GODFIR_REVISION=unknown
# the get-sybers image release this Dockerfile ships as: the ONE version the
# workflow tags the pushed container with (synchronised across images, §31)
ARG GODFIR_RELEASE=v0.4.3

# Four static Go binaries, built the way the engine repo builds them (its
# Makefile): the command, its stage binary, and the two readers it starts for a
# SQLite file (a memory image's car.db, a case's registry), the only ones with
# dependencies, verified against the engine's go.sum. GOTOOLCHAIN=local: the
# toolchain is the base image's; -s strips them (docs/framework 5.4), all but the
# command, whose own link flags set its version. The clone is not recursive: the
# engine embeds its generated model, and its submodules are the generators' inputs.
FROM ${GO_BASE} AS engine
ARG BYAKUGAN_REPO
ARG BYAKUGAN_REF
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS="-trimpath -ldflags=-s"
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends git ca-certificates; \
    rm -rf /var/lib/apt/lists/*; \
    git clone "${BYAKUGAN_REPO}" /src; \
    git -C /src checkout "${BYAKUGAN_REF}"; \
    make -C /src build; \
    for bin in byakugan byakugan-parse byakugan-anamnesis byakugan-l1physical; do test -x "/src/go/bin/$bin"; done; \
    # ship the tree + binaries, never the history
    rm -rf /src/.git

FROM ${BASE} AS hardened
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG BYAKUGAN_REF
ARG TOOL_VERSION
# Runtime Python deps from apt (no pip): byakugan's requirements.txt / pyproject
# [project] dependencies are pyyaml>=6 + jsonschema>=4.18, supplied here as
# python3-yaml and python3-jsonschema (trixie ships 4.19.2 and pulls in
# referencing/rpds/attr — with jsonschema the load sub-tool holds each row to
# elastic/loader/car_rows.schema.json, elastic.loader.load._row_validator).
# ca-certificates = TLS trust for the load sub-tool's push mode.
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends python3 python3-yaml python3-jsonschema python3-pip ca-certificates; \
    rm -rf /var/lib/apt/lists/*
# the Python parts resolve their model files relative to themselves: run from this tree via PYTHONPATH, never site-packages
COPY --from=engine /src /opt/byakugan
COPY byakugan/contract.yml /opt/byakugan/contract.yml
# the engine repo ships the rules-as-code: its rules/ rides the clone, baked
# at /rules where stix-export defaults its pattern resolution
COPY --from=engine /src/rules/ /rules/
COPY hardening/harden.yml hardening/requirements.txt /tmp/hardening/
# the command finds the other three binaries beside itself, through the link
RUN ln -s /opt/byakugan/go/bin/byakugan /usr/local/bin/byakugan && chmod 0644 /opt/byakugan/contract.yml
# the baked rules-as-code gate (the engine's own rules/validate.py, riding
# the clone): a malformed, dropped or unpinned rule FAILS THE BUILD; a
# runtime mount over /rules overrides the set
RUN set -eux; \
    python3 /opt/byakugan/rules/validate.py --rules-dir /rules >/dev/null; \
    find /rules -type d -exec chmod 0755 {} +; \
    find /rules -type f -exec chmod 0644 {} +
# sanity gate before the hardener strips the shell this RUN needs
RUN BYAKUGAN_VERSION=${TOOL_VERSION} BYAKUGAN_REF=${BYAKUGAN_REF} /usr/local/bin/byakugan --version
RUN set -eux; \
    # the hardening controller, pinned by hardening/requirements.txt, installed
    # into a throwaway dir removed below (python itself stays: five sub-tools are)
    pip3 install --no-cache-dir --break-system-packages --target /tmp/ansible \
      --require-hashes -r /tmp/hardening/requirements.txt; \
    PYTHONPATH=/tmp/ansible /tmp/ansible/bin/ansible-playbook -c local -i localhost, \
      /tmp/hardening/harden.yml \
      -e harden_uid=${DFIR_UID} -e harden_gid=${DFIR_GID} \
      -e harden_tool=byakugan -e harden_static_binary=false -e harden_shell=false -e harden_python=true; \
    # import the runtime deps explicitly (jsonschema, yaml): elastic.loader.load
    # and what it loads on first use would otherwise be missed only when the load
    # sub-tool validates its first row, at runtime, in production. The
    # modules are the ones the command starts, and what they load on first use.
    PYTHONPATH=/opt/byakugan python3 -c 'import jsonschema, yaml, elastic.loader.load, elastic.loader.entries, elastic.loader.projection, elastic.loader.inverse_projection, SSOT.utils.stix_export.stix, SSOT.utils.stix_export.exchange.cli, SSOT.utils.stix_export.exchange.behaviour, SSOT.utils.stix_export.exchange.opencti, SSOT.utils.stix_export.exchange.cti.indicators, SSOT.utils.stix_export.exchange.cti.sightings'; \
    # every shell goes; python3 + python3-yaml + the baked engine tree stay
    # pip goes, and wheel, which only came with it
    rm -rf /tmp/ansible /usr/bin/pip3* /usr/lib/python3/dist-packages/pip* \
           /usr/lib/python3/dist-packages/wheel* \
           /etc/ansible /root/.ansible /tmp/hardening \
           /usr/bin/bash /bin/bash /usr/bin/bashbug /usr/bin/perl* \
           /bin/sh /bin/dash /bin/rbash /usr/bin/sh /usr/bin/dash /usr/bin/rbash

FROM scratch
COPY --from=hardened / /
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG BYAKUGAN_REF
ARG TOOL_VERSION
ARG GODFIR_REVISION
ARG GODFIR_RELEASE
# PYTHONPATH = the baked source tree, for the parts the command starts as python3 -m; HOME=/tmp is the one writable path
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    HOME=/tmp \
    XDG_CACHE_HOME=/tmp/.cache \
    PYTHONPATH=/opt/byakugan \
    PYTHONDONTWRITEBYTECODE=1 \
    BYAKUGAN_VERSION=${TOOL_VERSION} \
    BYAKUGAN_REF=${BYAKUGAN_REF}
USER ${DFIR_UID}:${DFIR_GID}
ENTRYPOINT ["byakugan"]
LABEL org.opencontainers.image.title="get-sybers/byakugan" \
      org.opencontainers.image.description="The Byakugan MITRE CAR engine, cloned and built at the pinned ref: its own command, a static Go binary, is the entry point and starts the Python parts (the Elastic loader, the STIX projection and exchange) from the baked tree: byakugan build|timeline|verify|load and the STIX/CTI exchange (stix-export|stix-behaviour|cti-pull|cti-sightings) self-orchestrate from their env blocks with one JSON summary line each, byakugan car-vocab prints the car_action vocabulary. The deployment's detection rules-as-code ride baked at /rules (build-gated; a mount overrides). Hardened: uid0 renamed+locked, no ansible/apt/pip/sudo/setuid/shell, runs as uid 2000; python kept (declared); ca-certificates kept for the load and exchange push/pull TLS trust." \
      org.opencontainers.image.source="https://github.com/Get-Sybers/Byakugan" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${TOOL_VERSION}" \
      org.opencontainers.image.revision="${GODFIR_REVISION}" \
      com.get-sybers.tool="byakugan" \
      com.get-sybers.hardened="true" \
      com.get-sybers.contract="1" \
      com.get-sybers.godfir-release="${GODFIR_RELEASE}" \
      com.get-sybers.engine-ref="${BYAKUGAN_REF}" \
      com.get-sybers.byakugan.ref="${BYAKUGAN_REF}"
