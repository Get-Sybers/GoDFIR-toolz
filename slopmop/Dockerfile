# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# get-sybers/slopmop — slopMop behind slopmop-run, a static Go batch
# entrypoint. FROM scratch: two static binaries, no shell, no python, no libc.
# slopmop is imported from its published module at build time (go install) and
# links gomount, so it reads an image itself; only the entrypoint's source
# lives here. Batch semantics, env and run docs: README.md.
ARG GO_IMAGE=golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa
ARG TOOL_VERSION=0.8.1
ARG GODFIR_REVISION=unknown
# the get-sybers image release this Dockerfile ships as: the ONE version the
# workflow tags the pushed container with (synchronised across images, §31)
ARG GODFIR_RELEASE=v0.8.1

FROM ${GO_IMAGE} AS build
ARG TOOL_VERSION
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
RUN go install -trimpath -ldflags="-s -w" \
      github.com/get-sybers/slopmop/cmd/slopmop@v${TOOL_VERSION}
# build-stage sanity gate
RUN /go/bin/slopmop --help >/dev/null

FROM ${GO_IMAGE} AS runner
ARG TOOL_VERSION
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go contract.yml ./
RUN go build -trimpath -ldflags="-s -w -X main.version=${TOOL_VERSION}" -o /slopmop-run .
# build-stage sanity gate
RUN /slopmop-run --version

FROM scratch
COPY --from=build /go/bin/slopmop /slopmop
COPY --from=runner /slopmop-run /slopmop-run
COPY <<HARDENED /etc/dfir-hardened
schema=1
tool=slopmop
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
ENTRYPOINT ["/slopmop-run"]
LABEL org.opencontainers.image.title="get-sybers/slopmop" \
      org.opencontainers.image.description="slopMop fronted by a static Go batch entrypoint: one read-only pass per disk image or UAC collection under the input tree, into its own output folder (the report, its tables and one JSON Lines file of their rows), one JSON summary line. Traces what an AI agent framework left on a host. FROM scratch, runs as uid 2000." \
      org.opencontainers.image.source="https://github.com/Get-Sybers/GoDFIR-toolz" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${TOOL_VERSION}" \
      org.opencontainers.image.revision="${GODFIR_REVISION}" \
      com.get-sybers.tool="slopmop" \
      com.get-sybers.hardened="true" \
      com.get-sybers.contract="1" \
      com.get-sybers.godfir-release="${GODFIR_RELEASE}" \
      com.get-sybers.upstream="https://github.com/Get-Sybers/slopMop"
