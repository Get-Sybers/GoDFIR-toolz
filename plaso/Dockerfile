# syntax=docker/dockerfile:1
# get-sybers/plaso — Plaso at a pinned upstream git tag (libyal built from source)
# behind the plaso-entry dispatcher, with gomount baked in to read UAC
# collections. Shape B; declared deviations python=true, shell=true (sh/dash
# for the console-script wrappers; bash removed).
# Dispatch semantics, env blocks and run docs: README.md.
ARG BASE=python:3.14-slim
# an upstream release tag that exists (git ls-remote --tags
# https://github.com/log2timeline/plaso): the build fetches exactly this ref
ARG PLASO_VERSION=20261027
# plaso's sister libraries, each the newest that was out when this plaso was: a
# younger one is made for the next plaso (dtfabric 20261220 refuses a definition
# that 20261027 has twice). Raise them together with PLASO_VERSION
ARG ACSTORE_VERSION=20260411
ARG DFDATETIME_VERSION=20261027
ARG DFVFS_VERSION=20260924
ARG DFWINREG_VERSION=20260411
ARG DTFABRIC_VERSION=20260506
ARG GO_IMAGE=golang:1.27-trixie
ARG GOMOUNT_VERSION=0.6.0
ARG GODFIR_REVISION=unknown
# the get-sybers image release this Dockerfile ships as: the ONE version the
# workflow tags the pushed container with (synchronised across images, §31)
ARG GODFIR_RELEASE=v0.3.2

# gomount: imported from its published module at build time
# (github.com/Get-Sybers/gomount), static (CGO off). log2timeline reads a UAC
# collection through it: identify confirms the archive, materialise stages the
# host's [root]/ tree and the collector's bodyfile under the work dir.
FROM ${GO_IMAGE} AS gomount-build
ARG GOMOUNT_VERSION
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
RUN go install -trimpath -ldflags="-s -w -X main.version=${GOMOUNT_VERSION}" \
      github.com/Get-Sybers/gomount@v${GOMOUNT_VERSION}

FROM ${BASE} AS wheels
ARG PLASO_VERSION
ARG ACSTORE_VERSION
ARG DFDATETIME_VERSION
ARG DFVFS_VERSION
ARG DFWINREG_VERSION
ARG DTFABRIC_VERSION
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends build-essential pkg-config \
        zlib1g-dev libssl-dev libfuse3-dev git; \
    printf '%s\n' "acstore==${ACSTORE_VERSION}" "dfdatetime==${DFDATETIME_VERSION}" \
      "dfvfs==${DFVFS_VERSION}" "dfwinreg==${DFWINREG_VERSION}" \
      "dtfabric==${DTFABRIC_VERSION}" > /tmp/constraints.txt; \
    # the upstream git tag, not PyPI: upstream tags (20261027) run ahead of
    # the PyPI release train; the tag is the pin, the other dependencies still
    # resolve from PyPI as wheels
    pip wheel --no-cache-dir --wheel-dir /wheels --constraint /tmp/constraints.txt \
      "plaso @ git+https://github.com/log2timeline/plaso@${PLASO_VERSION}"

FROM ${BASE} AS hardened
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG PLASO_VERSION
COPY --from=wheels /wheels /wheels
RUN set -eux; \
    pip install --no-cache-dir --no-index --find-links /wheels "plaso==${PLASO_VERSION}"; \
    rm -rf /wheels; \
    ln -s /usr/local/bin/log2timeline /usr/local/bin/log2timeline.py; \
    ln -s /usr/local/bin/psort /usr/local/bin/psort.py; \
    ln -s /usr/local/bin/image_export /usr/local/bin/image_export.py; \
    printf 'plaso %s (upstream git tag, libyal built from source)\n' "${PLASO_VERSION}" > /etc/dxdfir-plaso-version
# modes pinned below, not inherited: the build context's umask varies and uid 2000 must read these
COPY plaso/psort_wrapper.py /opt/dxdfir/psort_wrapper.py
COPY plaso/plaso-entry.py /opt/dxdfir/plaso-entry.py
COPY plaso/contract.yml /opt/dxdfir/contract.yml
COPY hardening/harden.yml hardening/requirements.txt /tmp/hardening/
RUN set -eux; \
    chmod 0644 /opt/dxdfir/psort_wrapper.py /opt/dxdfir/contract.yml; \
    chmod 0755 /opt/dxdfir/plaso-entry.py; \
    # the hardening controller, pinned by hardening/requirements.txt, installed
    # into a throwaway dir removed below (never into plaso's site-packages)
    pip install --no-cache-dir --target /tmp/ansible \
      -r /tmp/hardening/requirements.txt; \
    PYTHONPATH=/tmp/ansible /tmp/ansible/bin/ansible-playbook -c local -i localhost, \
      /tmp/hardening/harden.yml \
      -e harden_uid=${DFIR_UID} -e harden_gid=${DFIR_GID} \
      -e harden_tool=plaso -e harden_static_binary=false -e harden_shell=true -e harden_python=true; \
    rm -rf /tmp/ansible \
           /etc/ansible /root/.ansible /tmp/hardening \
           /bin/bash /usr/bin/bash /bin/rbash /usr/bin/rbash /usr/bin/bashbug
# the static gomount, copied in after hardening like the other images bake it
COPY --from=gomount-build /go/bin/gomount /usr/local/bin/gomount
# build-stage sanity gate: the dispatcher answers --version, plaso's tools load,
# and gomount runs (no arguments: its usage, exit 1 — a panic exits otherwise)
RUN python3 /opt/dxdfir/plaso-entry.py --version && log2timeline --version \
    && { gomount >/dev/null 2>&1; test $? -eq 1; }

FROM scratch
COPY --from=hardened / /
ENV PATH=/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin \
    HOME=/tmp XDG_CACHE_HOME=/tmp/.cache LANG=C.UTF-8 PYTHONDONTWRITEBYTECODE=1
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG PLASO_VERSION
ARG GOMOUNT_VERSION
ARG GODFIR_REVISION
ARG GODFIR_RELEASE
USER ${DFIR_UID}:${DFIR_GID}
ENTRYPOINT ["python3", "/opt/dxdfir/plaso-entry.py"]
LABEL org.opencontainers.image.title="get-sybers/plaso" \
      org.opencontainers.image.description="Plaso (pinned upstream git tag, libyal from source) behind a multi-tool dispatcher: plaso-entry log2timeline|psort|image_export self-orchestrates that sub-tool from its env block, one output folder per item, one JSON summary line; log2timeline reads disk images, staged trees and UAC collections (through the baked gomount). Hardened: uid0 renamed+locked, no ansible/apt/pip/sudo/setuid, runs as uid 2000; python and sh kept (declared)." \
      org.opencontainers.image.source="https://github.com/Get-Sybers/GoDFIR-toolz" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="${PLASO_VERSION}" \
      org.opencontainers.image.revision="${GODFIR_REVISION}" \
      com.get-sybers.tool="plaso" \
      com.get-sybers.hardened="true" \
      com.get-sybers.contract="1" \
      com.get-sybers.godfir-release="${GODFIR_RELEASE}" \
      com.get-sybers.upstream="https://github.com/log2timeline/plaso" \
      com.get-sybers.gomount.version="${GOMOUNT_VERSION}"
