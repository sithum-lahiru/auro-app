# Design: AURO-5 finish the local stack

## Interfaces

No TypeSpec or `.proto` change. What a developer sees on the laptop:

| Service | Address | Starts with |
|---|---|---|
| agentgateway | `http://127.0.0.1:4000/v1/chat/completions` | `make up` |
| Ollama | `http://127.0.0.1:11434` | `make up` |
| OTel collector | The Compose network only, OTLP on 4317 and 4318 | `make up OBSERVE=1` |
| Langfuse v4 | `http://127.0.0.1:3000`, signed in as the user from `.env` | `make up OBSERVE=1` |

Langfuse's worker, ClickHouse, Redis, MinIO and `langfuse-db` are on the Compose network only. Postgres on 5432 and Keycloak on 8081 don't change. Nothing new uses 8080, because the registry runs there on a laptop: `cmd/registry` defaults to it, and the console's dev server and the realm's redirect URIs point at it.

```
curl ─► agentgateway:4000 ─► ollama:11434
            └─ OTLP ─► otel-collector:4317 ─► langfuse-web:3000/api/public/otel   (OBSERVE=1 only)
```

## Shape

- **Pins.** Every image is `name:tag@sha256:digest`, resolved with `docker buildx imagetools inspect` on the day its group is written (ADR-006). The one exception to a versioned tag is MinIO: Langfuse uses `cgr.dev/chainguard/minio`, which publishes only `latest`, so it's pinned as `latest@sha256:…`. Thahsan accepted that on the plan PR, and a comment beside the image in `compose.yaml` says so. agentgateway is configuration only, never a fork (ADR-018). ADR-018's test on Thu 5 Nov 2026 kept it, so the LiteLLM fallback isn't needed.
- **Ollama.** `ollama` keeps models in the `ollama-data` volume. A one-shot `ollama-pull` runs `ollama pull` for `OLLAMA_MODEL` against it, and agentgateway waits for that with `service_completed_successfully`, so `make up` returns only once the model is there. The default is `qwen2.5:0.5b`, about 400 MB, named in the README. It is small, so a cold start stays short and a laptop without a GPU can run it.
- **agentgateway.** `config/agentgateway/config.yaml` holds one listener on 4000, one route and one `ai` backend: provider `openAI`, host `ollama:11434`. There's no key, JWT or `ext_authz`. Tracing is set under `frontendPolicies.tracing`, with `host: otel-collector:4317` and `protocol: grpc`, and adds no attributes. agentgateway doesn't `depends_on` the collector, because Compose rejects a dependency on a service whose profile is off. Without `OBSERVE=1` its exports fail and are logged, and calls still go through.
- **Database.** Langfuse gets its own Postgres container, `langfuse-db`, under `observe`. It uses the same pinned `postgres:16` image as `postgres`, which meets Langfuse v4's minimum of Postgres 15. This is how we read `docs/data-model.md`, which says "Traces live in Langfuse's own database". `POSTGRES_DB` creates the database on first start, so there's no SQL anywhere and `initdb/` stays empty. Nothing Auro does to its own database, including `make db-reset`, can reach it. It also matches Langfuse's reference compose, which ships its own Postgres. Sharing `postgres` was the other option. It would need a `CREATE DATABASE` step, and that step can't live in `initdb/`, because a laptop with an existing volume never runs it.
- **No OpenFGA.** ADR-029 chose Cedar for policy rules. Cedar is a library the Authorizer embeds, so the local stack has no policy or relationship service to run. Thahsan confirmed on 5 Nov 2026 that OpenFGA is out of this change, so its database, migration, API and playground are gone from the plan.
- **Collector.** It runs under `observe`, because Langfuse is the only place it sends to. `config/otel/collector.yaml`: OTLP in, a batch processor, then `otlphttp` out to Langfuse's `/api/public/otel`. It authenticates with the `basicauth` extension, using the Langfuse project keys that Compose passes in as environment variables, so the file holds no secret and needs no base64 step. It also sends the `x-langfuse-ingestion-version: 4` header. Langfuse says an exporter that doesn't send it can wait up to 15 minutes before its spans appear in the v2 API.
- **Langfuse v4, not v3.** The brief names v3. We pin v4 because Langfuse's reference compose ships it and it is generally available for self-hosting. It also runs on the same services as v3, and starting on v3 would mean migrating later. v4 needs ClickHouse 25.12 or later, Postgres 15 or later, and Redis 7. In v4 a trace is a root observation. Calls are read with `GET /api/public/v2/observations`, because `GET /api/public/traces` returns 404.
- **Langfuse.** Under `profiles: [observe]`: web, worker, ClickHouse, Redis, MinIO and `langfuse-db`, following Langfuse's v4 reference compose but keeping only the variables we use. Headless initialisation (`LANGFUSE_INIT_*`) creates the organisation, an `auro-local` project, its keys and the user `developer@northwind.example` on first start, so the collector's keys work without opening the UI. It sits behind a profile because ClickHouse, Redis and MinIO make it the heaviest part of the stack, and most work doesn't need it.
- **Principal.** A trace shows the model, tokens and latency, but no principal, because agentgateway validates no JWT until D-001. If Thahsan's auth work lands while group 2 is open, the principal is added by a plan amendment, because it changes auth and the smoke test's curl. Otherwise it gets a follow-up ticket.
- **Make.** `OBSERVE=1` adds `--profile observe` to `up` and `logs`. `down` always names that profile, so it stops everything, and `VOLUMES=1` still drops every volume. `COMPOSE` itself is unchanged, because AURO-67's `make/db.mk` reads it.
- **Values.** New values go into `deploy/.env.example` as placeholders that work as copied, each with a comment, and required ones use `${VAR:?message}`. Langfuse's values are prefixed `LANGFUSE_` in `.env`, so none collides with AURO-67's database values or AURO-71's sign-in values.

## Data changes

None in Auro's database. New named volumes: `ollama-data`, and Langfuse's for `langfuse-db`, ClickHouse and MinIO. `make down VOLUMES=1` drops them with the rest.

## Test strategy

No locked tests (T1). Each scenario in `specs/` is a command, run by hand before every PR and written into the README as the smoke test. The cold-start time is measured once on Kasun's laptop, with images and volumes removed first, and noted on the final PR.

## Non-functional requirements

- **Performance.** N/A, because nothing is on Auro's request path. A cold `make up OBSERVE=1` stays under ten minutes, measured.
- **Security.** Images are pinned by digest, ports bind to `127.0.0.1` only, and `.env.example` holds placeholders that pass the Trivy secret scan.
- **Accessibility.** N/A.
- **Privacy.** Traces carry the model, token counts and latency, not prompt or completion text (ADR-022). Example prompts are "Say hello" or Northwind text.

## Rollout and rollback

Laptops only. Each group is one sub PR, and reverting it rolls it back. Developers re-copy `.env.example`, or add its new values to their own `.env`.

## Observability

Langfuse shows each call through the gateway, and `make logs` follows every service.

## Risks

- **Medium.** Langfuse plus Ollama may need more memory or time than a laptop has. It's measured in group 2. If a cold start is over ten minutes, the PR says so and we scope down rather than hide it.
- **Medium.** agentgateway may put prompt text on spans by default. The no-content scenario checks it. If configuration can't remove it, that's a stop and amend.
- **Low.** Some images may have no shell, so a healthcheck can't run inside them. That's logged as a Low deviation, and the services that depend on them become the check.
- **Low.** Without `OBSERVE=1` there's no collector, so agentgateway's exports fail. The a-call-works-without-the-collector scenario checks that this only logs errors. If it blocks calls or stops agentgateway starting, that's raised with Thahsan before group 2's PR.
- **Low.** AURO-64 also changes `deploy/.env.example`, and the conflict only adds lines. AURO-67's and AURO-71's changes are already on the feature branch.

**If this is wrong, and how we would know.** Within an hour, the smoke test fails on a fresh `.env`. Within a week, D-001 or B-004 has to restructure the services added here. That's logged against this change and fixed by a follow-up ticket.

## Stop and amend, specific to this plan

- Any image we build ourselves rather than pull and pin.
- Any SQL in `deploy/compose/postgres/initdb/`, or any change to Keycloak or `coolify.yaml`.
- Prompt or completion text in Langfuse that configuration can't remove.
- A principal on traces, because it needs agentgateway to validate a JWT.

## I'm not sure about

Thahsan answered the first version's six questions on the plan PR, and the sections above follow those answers. Group 1 settled the `--wait` question: Compose v2.40.3 accepts `ollama-pull` exiting with 0. These are still open.

1. **Prompt text on agentgateway's spans.** With no attributes added there should be none, but agentgateway's docs don't say what it records by default. The no-prompt-content scenario checks it.
2. **The principal, if it comes in.** Which ticket Thahsan's auth work is, and which claim names the principal. The token's `sub` puts an ID on the trace rather than an email.
