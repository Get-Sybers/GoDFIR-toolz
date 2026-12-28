# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# get-sybers/godaemonhunter — the Linux daemon-parser matrix as one static
# binary (every parser a sub-tool; hunt is the layered all-streams run).
# Imported from the published module at build time (go install); the shared
# gopinfo module is pulled transitively. No Go source lives in this repo.

ARG GO_IMAGE=golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa
ARG TOOL_VERSION=0.5.0
ARG GOMOUNT_VERSION=0.7.1
ARG GODFIR_REVISION=unknown
# the get-sybers image release this Dockerfile ships as: the ONE version the
# workflow tags the pushed container with (synchronised across images, §31)
ARG GODFIR_RELEASE=v0.5.1

# godaemonhunter is imported from its published module at build time
# (github.com/Get-Sybers/godaemonhunter), which pulls the shared gopinfo module
# transitively — no Go source lives in this repo.
FROM ${GO_IMAGE} AS build
ARG TOOL_VERSION
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
RUN go install -trimpath -ldflags="-s -w -X main.version=${TOOL_VERSION}" \
      github.com/Get-Sybers/godaemonhunter@v${TOOL_VERSION}
# build-stage sanity gate
RUN /go/bin/godaemonhunter --version

# gomount: the CGO-free static disk-image reader the lane runs, imported from its
# published module (github.com/Get-Sybers/gomount) — 0.3.x reads a UAC collection
# (uac-<host>-<os>-<ts>.tar.gz|.tar|.zip) as an image, which godaemonhunter 0.3.0
# hunts ON like a disk image; 0.3.1 reads a hard link to a symlink as that
# symlink (the merged-usr systemd units of a real collection)
FROM ${GO_IMAGE} AS gomount-build
ARG GOMOUNT_VERSION
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
RUN go install -trimpath -ldflags="-s -w -X main.version=${GOMOUNT_VERSION}" \
      github.com/Get-Sybers/gomount@v${GOMOUNT_VERSION}

FROM scratch
COPY --from=build /go/bin/godaemonhunter /godaemonhunter
COPY --from=gomount-build /go/bin/gomount /usr/local/bin/gomount
COPY <<HARDENED /etc/dfir-hardened
schema=1
tool=godaemonhunter
user=dfir uid=2000 gid=2000
static_binary=true
shell=false python=false pkg_mgr=false
HARDENED
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG TOOL_VERSION
ARG GODFIR_REVISION
ARG GODFIR_RELEASE
ENV HOME=/tmp XDG_CACHE_HOME=/tmp/.cache
USER ${DFIR_UID}:${DFIR_GID}
ENTRYPOINT ["/godaemonhunter"]
LABEL org.opencontainers.image.title="get-sybers/godaemonhunter" \
      org.opencontainers.image.description="The Linux matrix as one structured binary: every daemon parser embedded as a sub-tool, plus hunt — the layered run that builds the Layer-1 knowledge store and runs every daemon parser enriched by it. Env-driven multi-tool entrypoint on the shared pinfo module; FROM scratch, runs as uid 2000." \
      org.opencontainers.image.source="https://github.com/Get-Sybers/GoDFIR-toolz" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="${TOOL_VERSION}" \
      org.opencontainers.image.revision="${GODFIR_REVISION}" \
      com.get-sybers.tool="godaemonhunter" \
      com.get-sybers.hardened="true" \
      com.get-sybers.contract="1" \
      com.get-sybers.godfir-release="${GODFIR_RELEASE}"
