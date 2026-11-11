# auro-agentgateway (ADR-018): agentgateway as DAE runs it, with this repo's
# shipped config inside. Built from the repo root:
#   docker build -f deploy/agentgateway/Dockerfile .
# Configuration only, never a fork. The upstream image is pinned by digest, the
# same one deploy/compose/compose.yaml pins, so move both together and test the
# upgrade. Dependabot doesn't watch this file for that reason. The config names
# its variables and holds no secret. VERSION and COMMIT are build information.
FROM cr.agentgateway.dev/agentgateway:v1.7.0@sha256:60216aafb03d37f94e952ff3d51d2f630a65b10ecaebdc0a864882f92610c45b
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
LABEL org.opencontainers.image.source="https://github.com/Type-B-Digital/auro" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"
COPY config/agentgateway/config.yaml /config.yaml
CMD ["-f", "/config.yaml"]
