# auro-case-system (AURO-117): the Northwind Housing Agency's fictional case
# system, the MCP server AURO-114's gateway route reaches. A demo image Type B's
# environments run, not a shipped one. Built from the repo root:
#   docker build -f deploy/case-system/Dockerfile .
# Base images are pinned by digest; Dependabot moves them.
FROM docker.io/library/golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags "-s -w" -o /out/case-system ./demo/northwind/case-system

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
LABEL org.opencontainers.image.source="https://github.com/Type-B-Digital/auro" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"
COPY --from=build /out/case-system /case-system
USER nonroot:nonroot
# Only the stack's own network reaches it. The port is never published.
ENV ADDR=:8090
EXPOSE 8090
ENTRYPOINT ["/case-system"]
