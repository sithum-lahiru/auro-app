# Tasks: AURO-5 finish the local stack

Foundations first. Each group is one sub PR into `AURO-5/kasun/LocalStack`, under 600 changed lines. Images are pinned to a digest on the day their group is written. ADR-018's test on Thu 5 Nov 2026 kept agentgateway.

## 1. agentgateway and Ollama (`-Gateway`)

- [x] 1.1 `compose.yaml`: `ollama` with the `ollama-data` volume, a healthcheck and `127.0.0.1:11434`, plus the one-shot `ollama-pull`. Check: on an empty volume, `make up` returns only after `ollama list` shows `OLLAMA_MODEL`
- [x] 1.2 `config/agentgateway/config.yaml` with one listener on 4000 and one `ai` route to `ollama:11434`, and `agentgateway` in `compose.yaml` mounting it read-only and waiting for `ollama-pull`. Check: the say-hello scenario passes
- [x] 1.3 `deploy/.env.example`: `OLLAMA_MODEL=qwen2.5:0.5b` with a comment. Check: removing it fails `make up` naming the variable
- [x] 1.4 `deploy/compose/README.md`: the two new rows, the curl smoke test, and what to do when Ollama has no model yet. Check: the README's commands run as written
- [x] 1.5 Confirm that `make up --wait` accepts `ollama-pull` exiting with 0 on the pinned versions, tell Thahsan if it doesn't, and log any difference in `deviations.md`. Check: `make check` passes and `/self-review` is clean

## 2. The collector and Langfuse (`-Observe`)

- [x] 2.1 Langfuse v4 under `profiles: [observe]` (web, worker, ClickHouse, Redis, MinIO, `langfuse-db`), with healthchecks, named volumes and `LANGFUSE_INIT_*`. MinIO is pinned as `latest@sha256:…`, with a comment saying Thahsan accepted that on the plan PR. Check: the sign-in, db-reset-leaves-Langfuse-alone and registry's-port-stays-free scenarios pass, and Langfuse-stays-off-by-default passes without `OBSERVE`
- [x] 2.2 `config/otel/collector.yaml`, sending `x-langfuse-ingestion-version: 4`, and `otel-collector` in `compose.yaml` under `profiles: [observe]`. In `config/agentgateway/config.yaml`, `frontendPolicies.tracing` with `host: otel-collector:4317`, `protocol: grpc` and no attributes, and no `depends_on` on the collector. Check: the call-is-a-trace, no-prompt-content and a-call-works-without-the-collector scenarios pass
- [x] 2.3 `make/compose.mk`: `OBSERVE=1` on `up` and `logs`, `down` across every profile, `COMPOSE` unchanged. Check: the down-stops-every-profile, Langfuse-survives and VOLUMES=1 scenarios pass, and `make down VOLUMES=1` still drops every volume
- [x] 2.4 `deploy/.env.example`: the Langfuse placeholders, including its database's password, with a comment each. Check: `trivy fs --scanners secret --secret-config trivy-secret.yaml .` finds nothing
- [x] 2.5 `deploy/compose/README.md`: the full service table with sign-ins, `OBSERVE=1`, and the full smoke test, including the restart check. Check: the README's smoke test runs as written
- [x] 2.6 Time a cold `make up OBSERVE=1` with images and volumes removed first. Check: the time is noted in `deviations.md` and on the PR, and it's raised with Thahsan if it's over ten minutes

## 3. Close

- [x] 3.1 Merge `develop` into the feature branch, then run every scenario in `specs/` on a fresh `.env`. Check: each one passes, and the result is noted on the final PR
- [x] 3.2 Run `trivy image --scanners vuln --severity CRITICAL --ignore-unfixed` on each pinned image in `compose.yaml`, because CI's image scan covers only Auro's own images. Then `/self-review`, and the final PR into `develop`. Check: CI is green, including the secret scan, and Trivy finds nothing, or the final PR lists what it finds

## Workflow follow-up

- Archive this change inside the final PR into `develop`, not as a separate PR.
- Dependabot for the digests in `compose.yaml` gets its own ticket, as Thahsan asked on the plan PR.
- The principal on a trace gets its own ticket, unless Thahsan's auth work lands while group 2 is open (`design.md`).
- Before the gateway runs anywhere its caller is a person, decide which caller attributes spans keep, including whether `frontendPolicies.tracing.remove` drops `client.address`. It belongs on the principal-on-a-trace ticket, because both decide what a span says about who called (Thahsan on #100).
