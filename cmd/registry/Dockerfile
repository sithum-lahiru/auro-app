# auro-registry (ADR-004, ADR-006, ADR-015). Built from the repo root:
#   docker build -f cmd/registry/Dockerfile .
# The console is built in a Node stage and embedded in the binary, so one
# image serves the API and the console and the runtime has no Node. Base
# images are pinned by digest; Dependabot moves them. VERSION and COMMIT are
# build information, not configuration: nothing here varies by environment.
FROM docker.io/library/node:24.22.2-bookworm-slim@sha256:c86ecead9e55a5210ac1727de38a4ca840bf03dcaf34dc9749addbf383b1920c AS console
WORKDIR /src
# corepack installs the Yarn that package.json's packageManager field names.
ENV COREPACK_ENABLE_DOWNLOAD_PROMPT=0
RUN corepack enable
COPY package.json yarn.lock .yarnrc.yml ./
COPY console/package.json console/
COPY api/typespec/package.json api/typespec/
RUN --mount=type=cache,target=/root/.yarn/berry/cache yarn install --immutable
COPY console console
RUN yarn workspace auro-console run build

FROM docker.io/library/golang:1.27.3-bookworm@sha256:d9b6a1beb9474adc2a1ce842573639b44b2a0dd49b6669f51d3821baf9ec37c9 AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=console /src/internal/console/dist ./internal/console/dist
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath \
      -ldflags "-s -w -X github.com/Type-B-Digital/auro/internal/buildinfo.Version=${VERSION} -X github.com/Type-B-Digital/auro/internal/buildinfo.Commit=${COMMIT}" \
      -o /out/registry ./cmd/registry

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
LABEL org.opencontainers.image.source="https://github.com/Type-B-Digital/auro" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"
COPY --from=build /out/registry /registry
# The issuer file names its URL and secret by env var and holds no secret, like
# the Keycloak image's realm. A client's deployment mounts its own over it.
COPY config/identity/issuers.yaml /etc/auro/issuers.yaml
ENV ADDR=:8080 \
    AURO_ISSUERS_FILE=/etc/auro/issuers.yaml
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/registry"]
