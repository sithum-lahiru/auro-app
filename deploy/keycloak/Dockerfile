# auro-keycloak (ADR-006, ADR-012): DAE's identity provider. Built from the repo
# root:
#   docker build -f deploy/keycloak/Dockerfile .
# The upstream image plus the DAE realm, which holds placeholders and no secret.
# The base image is pinned by digest; Dependabot moves it. Keycloak imports the
# realm only when it does not exist yet, so a later edit here never reaches a
# running DAE (docs/DEPLOYMENT.md). VERSION and COMMIT are build information.
FROM quay.io/keycloak/keycloak:26.8.2@sha256:7e66a96e4739239070aeaf72e4c5decf0f7f682cfc725b9f7ea2b336eaba38b3
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
LABEL org.opencontainers.image.source="https://github.com/Type-B-Digital/auro" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"
COPY config/keycloak/auro-realm.dae.json /opt/keycloak/data/import/auro-realm.json
CMD ["start", "--import-realm"]
