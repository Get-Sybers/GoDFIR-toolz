# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# get-sybers/plaso — Plaso at a pinned upstream git tag (libyal built from source)
# behind the plaso-entry dispatcher, with gomount baked in to read UAC
# collections. Shape B; declared deviations python=true, shell=true (sh/dash
# for the console-script wrappers; bash removed).
# Dispatch semantics, env blocks and run docs: README.md.
ARG BASE=python:3.14-slim@sha256:6d1ef73b35eb9aa9e2e268517bc82e2e8ec7a74dbac397b46c70b020331084d0
# an upstream release, and the commit its tag names: the build fetches exactly
# this commit. What it needs is locked in plaso/requirements.txt
ARG PLASO_VERSION=20261027
ARG PLASO_COMMIT=ee5a0ab4f7af07f61b0554ba8edc0700514efc5a
ARG GO_IMAGE=golang:1.27-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50
ARG GOMOUNT_VERSION=0.7.1
ARG GODFIR_REVISION=unknown
# the get-sybers image release this Dockerfile ships as: the ONE version the
# workflow tags the pushed container with (synchronised across images, §31)
ARG GODFIR_RELEASE=v0.3.6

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
ARG PLASO_COMMIT
COPY plaso/requirements.txt plaso/build.requirements.txt /src/
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends build-essential pkg-config \
        zlib1g-dev libssl-dev libfuse3-dev git; \
    # every package by its checksum, and what builds the ones that come as
    # source (libyal) as well: a build of its own would fetch that unchecked
    pip install --no-cache-dir --require-hashes -r /src/build.requirements.txt; \
    pip wheel --no-cache-dir --no-build-isolation --require-hashes \
      --wheel-dir /wheels -r /src/requirements.txt; \
    # the upstream commit, not PyPI: upstream releases (20261027) run ahead of
    # the PyPI release train
    git init -q /src/plaso; \
    git -C /src/plaso fetch -q --depth 1 https://github.com/log2timeline/plaso.git "${PLASO_COMMIT}"; \
    git -C /src/plaso -c advice.detachedHead=false checkout -q FETCH_HEAD; \
    test "$(git -C /src/plaso rev-parse HEAD)" = "${PLASO_COMMIT}"; \
    pip wheel --no-cache-dir --no-build-isolation --no-deps --wheel-dir /wheels /src/plaso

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
      --require-hashes -r /tmp/hardening/requirements.txt; \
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
