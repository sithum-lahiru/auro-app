# CI gates

## MODIFIED Requirements

### Requirement: Language checks run only for what changed

The `go`, `python`, `console`, `generated` and `deploy` jobs SHALL run when their paths changed or when tooling changed, and SHALL be skipped otherwise. The `deploy` job's paths are `deploy/**`, and it runs `make check-deploy`.

#### Scenario: a Python-only PR

- **WHEN** a PR changes files under `python/**` only, other than `python/uv.lock` and the generated models
- **THEN** `python` runs and `go`, `console`, `generated` and `deploy` are skipped

#### Scenario: a compose-only PR

- **WHEN** a PR changes `deploy/compose/coolify.yaml` and nothing else
- **THEN** `deploy` runs `make check-deploy`, and `go`, `python`, `console` and `generated` are skipped

#### Scenario: a tooling change runs everything

- **WHEN** a PR changes a file under `scripts/**`, `.github/**` or `make/**`, or `.mise.toml` or `Makefile`
- **THEN** `go`, `python`, `console`, `generated` and `deploy` all run

#### Scenario: Docker is proven

- **WHEN** the `go` or `deploy` job runs
- **THEN** `docker info` succeeds before its `make` target
