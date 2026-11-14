Tier: T2

# AURO-18: the Authorizer's servers (D-001)

Plane: AURO-18 (D-001). Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes the locked tests, under ADR-008's exception for AURO-7, AURO-8 and AURO-18 (#155). CI's `approvals` check fails on the final PR for that reason.

## Problem

Nothing serves a decision. `cmd/authorizer` logs one line and exits, so the gateway calls models unchecked, and `decisions.decision` holds only what the seed wrote. AURO-89 put the contract on `develop` on 10 Nov, and D-002 (AURO-19) is planning the evaluator behind it. Every way in still needs the thing in between: a server that takes the question, asks the rules, writes the row and answers.

Who has it:

| Waiting | Ticket | Needs |
|---|---|---|
| The gateway's wiring | B-002 (AURO-8), Thahsan | An `ext_authz` server to point at (ADR-018). Its wiring group, and so the demo's gateway path, waits for this change on `develop` |
| Connect's observations | AURO-76, Piyal | `Decide` over gRPC at `AURO_AUTHORIZER_ADDR`. Until it's there, DAE answers 503 to every interactions batch |
| The Copilot Studio hook | HK-001 (AURO-77) | `Decide` over gRPC, answered without waiting for the database (ADR-023) |
| MCP tool access | AURO-25, Kishon | A gRPC server to register `extmcp` on |
| The demo console | AURO-64, Kishon | Rows written by real decisions, not only the seed's |
| The demo environment | AURO-62, Kasun | An Authorizer service to run on UAT |

Why now: Sprint 1 ends Fri 27 Nov, with the code freeze on Thu 26 Nov, and Demo 1 is Tue 1 Dec. Scenes 1, 2 and 3 can't run end to end without this.

The ticket names only an `ext_authz` server, wired to the gateway. AURO-89 gave D-001 the `Decide` server and the log writer too, and #141 added four pieces. The wiring is AURO-8's, by Thahsan's decision on 10 Nov (AURO-7's plan, #154), so this change can reach `develop` without waiting for the gateway. So the ticket is rewritten to this plan's scope. Its criteria "gateway calls authorizer on every request" and "allow/deny honoured" close with AURO-8. "p95 added latency logged" closes here, as the Authorizer's own time in its log. The same number through the gateway is AURO-8's walkthrough's, and this change doesn't wait for it.

Tier T2: every decision on the request path runs through this code, and it's the one writer of the decision log.

## What this change owns

| Piece | Where |
|---|---|
| `Decide`, composed: validate, evaluate, record, answer | New `internal/authorizer` |
| The decision log's writer, the one place a row is inserted | `internal/decisionlog` |
| An observed principal for an actor or a person nobody registered, written where sign-in writes its own | `internal/registry` |
| `auro.authorizer.v1` served over gRPC, for the hooks and registry binaries | New `internal/authorizerrpc` |
| Envoy's `ext_authz` `Check`, for the gateway's model routes | New `internal/extauthz` |
| The serving binary: one gRPC server, health, shutdown | `cmd/authorizer` |
| The evaluator wired in from D-002's `Holder`, with the rules built at start and every 5 minutes until AURO-107's reload loop replaces that | `cmd/authorizer` |
| The Authorizer running on DAE, and unhealthy there when its rules go stale | `deploy/` |
| Counting `unknown_label` | `internal/authorizer` |
| The hook's queued write (ADR-021) | `internal/decisionlog` |
| Latency on every row, and a p95 in the log | `internal/authorizer` |

The rebuild, the alert, the count and the DAE service are the four pieces #141 gave D-001.

## Non-goals

- **Evaluating.** No Cedar, no loader, no `NOTIFY`. D-002 builds the first two and AURO-107 the reload loop. This change wires them, and holds a timer until the loop exists.
- **Wiring the gateway.** The `extAuthz` block, the Authorizer in the local stack and the gateway walkthrough are AURO-8's. This change gives it a server to point at and fixes what the two agree on.
- **The gateway's routes, limits and JWT checks.** B-001 (AURO-7) and B-002 (AURO-8).
- **Approvals.** Opening an approval and consuming a token are T-006's (AURO-30), on T-004's approvals service (AURO-28). This change declares the interface `Decide` calls them through and ships with nothing behind it, so a gate or a token answers `unavailable`, and scene 4 waits.
- **`Preview`.** AURO-107 builds it. The test that `Decide` and `Preview` agree, and registering `extmcp`, go with whichever of this change, AURO-25 and AURO-107 reaches `develop` last.
- **`ext_authz` on MCP routes.** A request with no model is refused here. Tool calls are decided through ExtMcp (AURO-25).
- **Finding data classes.** On the gateway they're what the caller declares, until Redact finds them (X-001).
- **Knowing the caller.** No mutual TLS and no caller credential. TM-AZ-1 stays Open, with a ticket to file.
- **Failure rules.** `failure` stays false, and every failure denies. The planned "Behaviour When Auro Is Down" ADR decides the rest.
- **Hash chaining.** `prev_hash` and `hash` stay null until V-001.
- **Any change to `auro.authorizer.v1`, `internal/policy`'s types, a table or a grant.**
- **Telling an app or a person from an agent on the gateway.** The adapter's actor is an `agent`, as AURO-25's is. D-003 (AURO-20) decides the rest.

## Blast radius

| Kind | Touched |
|---|---|
| Contracts | None changed. `auro.authorizer.v1` is served as AURO-89 wrote it. New and unversioned: three request headers the gateway's callers may send, and the values the gateway passes to the Authorizer (`design.md`, "The gateway's check") |
| Modules | New: `internal/authorizer`, `internal/authorizerrpc`, `internal/extauthz`. Changed: `internal/decisionlog` gains the writer and the queue, `internal/registry` gains `ObservePrincipal` and its queries, and `cmd/authorizer` serves |
| Tables | Written: `decisions.decision` (insert), and through `internal/registry`, `registry.principal` and `registry.principal_identity` (observed rows only). Read: `registry.resource`, `tool`, `rule` and `policy`, and what D-002's `registry.Ruleset` reads. No migration and no new grant |
| Dependencies | New: `github.com/envoyproxy/go-control-plane/envoy` v1.40.0. ADR-004 names go-control-plane for `ext_authz`, and v1.40.0 is what the AURO-7 spike ran |
| Build and lint | `.golangci.yml`: a `depguard` rule that only `internal/extauthz` imports go-control-plane. `cmd/authorizer/Dockerfile`: `ADDR` and the port |
| Ports | The Authorizer listens for gRPC on `ADDR`, 9090 in the image. Never published to a host |
| Config | `cmd/authorizer`: `ADDR` and `DATABASE_URL`. `sqlc.yaml`: an entry for `internal/decisionlog`. `deploy/compose/coolify.yaml` and `coolify.env.example`: the service and its database URL |
| Flags | `authorizer -healthcheck` and `-readycheck` |
| Docs | `cmd/authorizer/README.md`, `docs/DEPLOYMENT.md`, the status of TM-AZ-4 in `docs/threat-model.md`, one line of `internal/policy`'s package doc, for the hook's queued rows, and ADR-021's account of the hook rows that can go unwritten |
| Logs | New events: `authorizer.decided`, `authorizer.refused`, `authorizer.unavailable`, `authorizer.unknown_label`, `authorizer.latency`, `authorizer.rules_loaded`, `authorizer.rules_warning`, `authorizer.rules_failed`, `decisionlog.queue_full`, `decisionlog.write_failed`, `decisionlog.record_dropped` and `decisionlog.records_lost` |
| Endpoints, jobs | None |

Size: about 3,500 changed lines, excluding generated files, in nine groups of under 500 each (`tasks.md`). About half is tests. The sizes are estimates.

## Clashes with active plans

- **AURO-19** (Sabesan, the Cedar evaluator, plan merged in #141 and amended in #151 and #241, tests locked on 10 Nov). It's the loader, the evaluator, the packs, `Holder` and `-cases`, in four groups, with Thu 19 Nov as its hard date. This change declares its own `Rules` interface in types `develop` has today, so groups 1 to 7 and 9 need nothing of AURO-19's. Group 8 fills `Rules` from `Holder`, `Resolve`, `Evaluate`, `Approval` and `BuiltAt`, and builds the rules with `registry.Ruleset`, `policy.Build` and `Holder.Swap`, so it waits for AURO-19's final PR. Both changes edit `cmd/authorizer/main.go` and its README: AURO-19 adds `-cases`, and this adds serving. Whichever reaches `develop` second merges the two. Both also add to `internal/registry` and its `queries.sql`: AURO-19 adds `Ruleset` and `LatestApply`, and this adds `ObservePrincipal`. Its seed reaches DAE only when DAE's database is rebuilt, which no task of its own does, so task 10.4 here does. Its `Call.Approved` comment says a token is "checked and consumed" before `Evaluate`. This plan follows `docs/data-model.md`: checked first, and consumed in the allow row's transaction. Its #241, from Thahsan's review of #229, lets the gateway's actor resolve as its registered type: there an identity registered as an `agent` or a `vendor_agent` resolves as that type, and the `Call` carries it. The code is its group 2b, which merged into its feature branch in #249 on 13 Nov, before group 8 wires `Resolve` in. This change's adapter still sends `agent`.
- **AURO-107** (Sabesan, `Preview`, scene 4 through MCP and the reload loop, due Thu 26 Nov, plan merged in #153). Its `reload.Run` replaces this change's timer, and brings `policy.reloaded`, `policy.reload_failed` and `policy.snapshot_stale`. Readiness here reads the ruleset's own build time, not the timer, so it keeps working once the timer goes (`design.md`, decision 13), which answers the question on #153. Its `Previewer` is what the parity test and `extmcp` need (see "Non-goals"), and its plan's groups 3 and 4 and this plan's task 8.6 split that wiring by which lands last. If it lands first, this change never builds the timer.
- **AURO-64** (Kishon, demo console, implementing). It creates `internal/decisionlog` as a reader, with `queries.sql`, a `sqlc.yaml` entry and a nullable-uuid override. This change adds the writer to the same package and the same three files. The second to reach `develop` keeps both halves and runs `make generate`. The two share no Go names: the reader has `Reader`, `ListFilter`, `Summary` and `Detail`, and the writer has `Writer`, `Record` and `Queue`. Both also edit `coolify.yaml`. Rebuilding DAE's database (task 10.4) drops its rows there, and the seed brings them back.
- **AURO-25** (Kishon, MCP routes). Its plan says D-001 registers `extmcp`, opens approvals and checks tokens behind the `Decider`, and that its walkthrough, "agent sees only permitted tools", is noted for D-001's plan. Here the registration and that walkthrough go with whichever change lands last, and approvals wait for the approvals tickets. If the last is AURO-25, the registration is a few lines in `cmd/authorizer` its plan doesn't list today, so Kishon amends it. Its `extmcp` also reads the person's two values differently: either one present is a person, and both absent is none. With AURO-8's two empty strings that refuses every tool call, and with a dropped value it decides the agent alone. Its amendment takes this plan's rule: any value absent denies, and two empty strings mean no person.
- **AURO-76** (Piyal, Connect, implementing). Its registry dials `AURO_AUTHORIZER_ADDR` over plain gRPC with a 2-second deadline, through its own `internal/authorizerclient`, and maps gRPC codes to unavailable or internal. This change serves exactly that: plain gRPC, `INVALID_ARGUMENT` or `UNAVAILABLE`, and `authorizer:9090` on DAE. Both edit `coolify.yaml`, `coolify.env.example` and `docs/DEPLOYMENT.md`. Its design says DAE's seed can't run twice, so its own seed values also reach DAE with the rebuild in task 10.4.
- **AURO-62** (Kasun, demo environment, plan merged in #132, tests locked). Its drift check fails CI when a service is in `coolify.yaml` and not in `coolify.uat.yaml`, and its allow-list doesn't excuse the Authorizer. If AURO-62 is on `develop` first, group 8 adds the Authorizer to both files and both env examples. If this change is first, AURO-62 adds it to `coolify.uat.yaml` before its final PR, or its own drift test goes red. Kasun hears both orders in task 0.4.
- **The `deploy-flow` requirement "Coolify's compose file fails loudly".** Three plans modify it: AURO-62 drops "only" from its list of services, AURO-7 adds `agentgateway`, and this one adds the Authorizer and two scenarios. A modified requirement replaces the whole text, so each one to archive after the first carries what's already on `develop`, by a plan PR. AURO-7 was first, in #178 on 11 Nov, and the delta has carried its text since then: `agentgateway` in the list, the scenario "a missing gateway value", and its wording of "the registry waits for the migrations".
- **AURO-7** (Thahsan, B-001, on `develop` since 11 Nov in #178). It names the gateway's routes by registry key, as `design.md`'s decision 5 needs, and puts the gateway on DAE with placeholder credentials. It didn't take the wiring. Group 8 adds to the same `coolify.yaml`, `coolify.env.example` and `docs/DEPLOYMENT.md`. Its DAE walkthrough, run on the first deploy after its merge, records whether a service name resolves on Coolify's network, which decides whether `authorizer:9090` works there (`design.md`, "Risks"). Its design cites this plan's "What AURO-8 builds against" by its first title, "What AURO-7 builds against".
- **AURO-8** (Thahsan, B-002, plan merged in #176). It takes the wiring: the `extAuthz` block, the four identity values from its claims, the Authorizer in the local stack with its `repo-scaffolding` changes, and the gateway walkthrough with its p95. `design.md`'s "The gateway's check" and "What AURO-8 builds against" fix what the two agree on, including that its `requestTimeout` stays above `Check`'s 450 ms. Its wiring group needs this change and AURO-19 on `develop`, where AURO-7 already is, and its DAE group needs this change's `authorizer` running there. Its task 0.2 and this plan's task 0.3 were one run, on 11 Nov, and its answers allow the adapter as designed.
- **AURO-30 and AURO-28** (T-006, Thahsan, and T-004, Piyal; both Todo, neither planned). T-006 is the Authorizer's half and fills `authorizer.Approvals`, on T-004's approvals service in the registry binary. It may reshape the interface by its own plan, since nothing else uses it. It also takes on one gap: an approval opened for a pending decision whose row then isn't written (design.md, decision 8).
- **AURO-77** (HK-001, Thahsan and Sabesan, not planned). It calls `Decide` with the `hook` entry point. Group 9's queue is what keeps the database off its answering path.
- **AURO-4** (Thahsan, threat model, closing). TM-AZ-4 becomes In place for the gateway and Connect when this lands, and keeps ADR-021's exception for the hook's queued rows. TM-GW-7 is in place only once AURO-8 sets the gateway's `failureMode`. TM-AZ-1 stays Open. Whichever lands second updates `docs/threat-model.md`.
- **AURO-106, AURO-73 and AURO-86.** No overlap.
