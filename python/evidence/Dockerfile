# auro-evidence (ADR-005, ADR-006). Built from the repo root:
#   docker build -f python/evidence/Dockerfile .
# uv installs this member and its locked dependencies into a venv in a build
# stage; the runtime stage copies the venv and nothing else. Base images are
# pinned by digest; Dependabot moves them. VERSION and COMMIT are build
# information, not configuration: nothing here varies by environment.
FROM ghcr.io/astral-sh/uv:0.13.8@sha256:5cc1805e2426484abca4ad46ea783bab281fdb225fd82d8ce6d66a81254bac85 AS uv

FROM docker.io/library/python:3.13.18-slim-bookworm@sha256:281d39ff02e3b389401586134ff9e6572954687822a58055ec07a60ded4e0b7f AS build
COPY --from=uv /uv /uvx /bin/
ENV UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=never
WORKDIR /app
# Third-party dependencies first, so they cache apart from our own code.
COPY python/pyproject.toml python/uv.lock ./
COPY python/connect/pyproject.toml connect/
COPY python/evidence/pyproject.toml evidence/
COPY python/redact/pyproject.toml redact/
COPY python/teams-bot/pyproject.toml teams-bot/
COPY python/models/pyproject.toml models/
COPY python/intake-agent/pyproject.toml intake-agent/
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --locked --no-dev --no-install-workspace --package auro-evidence
COPY python/ ./
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --locked --no-dev --no-editable --package auro-evidence

FROM docker.io/library/python:3.13.18-slim-bookworm@sha256:281d39ff02e3b389401586134ff9e6572954687822a58055ec07a60ded4e0b7f
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
LABEL org.opencontainers.image.source="https://github.com/Type-B-Digital/auro" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"
# WeasyPrint's native libraries (ADR-005). The Python package arrives with the
# evidence ticket; the image carries what it will need.
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
      libpango-1.0-0 libpangoft2-1.0-0 libharfbuzz-subset0 libffi8 libjpeg62-turbo libopenjp2-7 \
      fonts-dejavu-core shared-mime-info \
    && rm -rf /var/lib/apt/lists/*
RUN groupadd --system auro && useradd --system --gid auro --no-create-home --shell /usr/sbin/nologin auro
COPY --from=build --chown=auro:auro /app/.venv /app/.venv
ENV PATH="/app/.venv/bin:$PATH" HOST=0.0.0.0 PORT=8000
USER auro
EXPOSE 8000
ENTRYPOINT ["auro-evidence"]
