## MODIFIED Requirements

### Requirement: Images are built, inventoried and scanned

The `images` job SHALL build every image without pushing it, SHALL upload an SPDX SBOM per image on PRs into `develop`, SHALL fail on a fixed CRITICAL vulnerability there, and SHALL remove its images afterwards.

#### Scenario: an SBOM per image

- **WHEN** a PR into `develop` runs
- **THEN** the run's Artifacts hold `sbom-<sha12>` with `auro-<svc>.spdx.json` for the seven shipped images, `auro-keycloak`, `auro-agentgateway` and `auro-case-system`, each with a non-empty `packages` list, kept for 30 days

#### Scenario: a CRITICAL in an image

- **WHEN** a draft PR into `develop` moves `python/connect/Dockerfile` to a 2023 `python:3.11-slim` digest
- **THEN** `images` builds the image locally, Trivy exits 1 on a fixed CRITICAL, nothing is pushed, and the `always()` step removes that run's `:ci-*` images

#### Scenario: HIGH findings are visible

- **WHEN** Trivy finds HIGH vulnerabilities and no fixed CRITICAL
- **THEN** `images` passes and the HIGH findings appear in the step summary

#### Scenario: a sub PR touching a Dockerfile

- **WHEN** a sub PR changes a `Dockerfile`
- **THEN** `images` builds the images and neither Syft nor Trivy runs

#### Scenario: a change to the gateway's config

- **WHEN** a PR changes only `config/agentgateway/config.yaml`
- **THEN** `images` runs, because that file is baked into `auro-agentgateway`

#### Scenario: a change to the case system's code

- **WHEN** a PR changes only a file under `demo/northwind/case-system/`
- **THEN** `images` runs, because that code is built into `auro-case-system`
