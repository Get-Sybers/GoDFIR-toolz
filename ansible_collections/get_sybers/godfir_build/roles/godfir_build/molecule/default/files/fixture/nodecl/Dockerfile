# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
FROM scratch
ARG DFIR_UID=2000
ARG DFIR_GID=2000
ARG GODFIR_REVISION=""
ARG GODFIR_RELEASE=""
COPY payload /payload
LABEL com.get-sybers.hardened="true"
USER ${DFIR_UID}:${DFIR_GID}
ENTRYPOINT ["/payload"]
