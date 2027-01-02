# syntax=docker/dockerfile:1

# GORE (Go With Return Error) toolchain image.
#
# Build from the gore repository root:
#   docker build -t gore:go1.28rc1-gore.1 .
# or consume the source as a named BuildKit context:
#   COPY --from=gore / /gore   (additional_contexts: gore: ../gore)
#
# GORE_VERSION is kept in sync with the GORE_VERSION file at the repo root.
ARG GORE_VERSION=go1.28rc1-gore.1
ARG GORE_BASE=golang:1.28rc1-bookworm

FROM ${GORE_BASE} AS build-stage
WORKDIR /gore
COPY . .
# Bootstrap the fork with the Go 1.28rc1 toolchain already in the base image.
RUN cd src && GOROOT_BOOTSTRAP=/usr/local/go GOTOOLCHAIN=local ./make.bash

FROM ${GORE_BASE}
ARG GORE_VERSION
LABEL org.opencontainers.image.title="GORE (Go With Return Error)" \
      org.opencontainers.image.description="Go 1.28rc1 fork with -gore blank-target error propagation" \
      org.opencontainers.image.version="${GORE_VERSION}" \
      org.opencontainers.image.source="https://github.com/edson-dev/gore" \
      org.opencontainers.image.licenses="BSD-3-Clause"
COPY --from=build-stage /gore /usr/local/gore
RUN printf '%s\n' "${GORE_VERSION}" > /usr/local/gore/GORE_VERSION
ENV GOROOT=/usr/local/gore \
    GOTOOLCHAIN=local \
    PATH="/usr/local/gore/bin:${PATH}"
RUN go version && go env GOROOT GOTOOLCHAIN
