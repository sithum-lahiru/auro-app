# auro-authorizer (ADR-004, ADR-006). Built from the repo root:
#   docker build -f cmd/authorizer/Dockerfile .
# Base images are pinned by digest; Dependabot moves them. VERSION and COMMIT
# are build information, not configuration: nothing here varies by environment.
FROM docker.io/library/golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath \
      -ldflags "-s -w -X github.com/Type-B-Digital/auro/internal/buildinfo.Version=${VERSION} -X github.com/Type-B-Digital/auro/internal/buildinfo.Commit=${COMMIT}" \
      -o /out/authorizer ./cmd/authorizer

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
LABEL org.opencontainers.image.source="https://github.com/Type-B-Digital/auro" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"
COPY --from=build /out/authorizer /authorizer
USER nonroot:nonroot
# Listen on every interface inside the container. The port is never published:
# only the stack's own network reaches it.
ENV ADDR=:9090
EXPOSE 9090
ENTRYPOINT ["/authorizer"]
