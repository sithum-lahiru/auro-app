# Tasks: AURO-18 the Authorizer's servers

Foundations first. Nine groups of under 500 changed lines each, excluding generated files, as stacked sub PRs into `AURO-18/mthahzan/Authorizer-Server`.

Groups 1 to 7 and 9 need nothing but `develop` as it is today. Group 8 waits for AURO-19's final PR. Group 9 can be built while it waits, and it's the first to be cut if the dates slip. Nothing here runs anywhere until the final PR reaches `develop`, and AURO-8's wiring waits for that. The sizes are estimates, and a group that passes 600 lines is split, which needs no amendment (ADR-007).

## 0. Before code

- [x] 0.1 Name the plan's reviewer, who also locks its tests. Thahsan, under ADR-008's exception for AURO-7, AURO-8 and AURO-18 (#155), decided on 10 Nov 2026. Check: the name is on `proposal.md`'s Plane line
- [x] 0.2 `/tests-from-plan`, run by Thahsan once the plan merges; done when `scripts/check-locked-tests.sh auro-18-authorizer-server` passes on the feature branch
- [x] 0.3 Run agentgateway v1.7.0 at the pinned digest against the spike's stubs, for four answers: whether one `extAuthz` `metadata` expression delivers the four `auro_*` values under `filter_metadata["auro"]`; whether two of them can be empty strings; whether a header named in `headers_to_remove` reaches the model; and where a call goes when `route` matches no target. Ran on 11 Nov, as one run with AURO-8's task 0.2, and all four allow the adapter as designed. Check: the results are in design.md's "Checked against v1.7.0 on 11 Nov", and AURO-8's task 0.2.1 puts the config on group 6's PR
- [x] 0.4 With Thahsan's go-ahead, comment each clash in `proposal.md` on its plan's PR or ticket: AURO-19, AURO-107, AURO-64, AURO-25, AURO-76 and AURO-62. Three of them carry an ask: Kishon's amendment to AURO-25 reads the four identity values as design.md's "The gateway's check" does, Kasun hears both orders for `coolify.uat.yaml`, and Sabesan, Kishon and Piyal hear that DAE's database is rebuilt in task 10.4. Done when each comment is linked from the plan PR
- [x] 0.5 Thahsan rewrites the Plane ticket to this plan's scope and puts "Tier: T2." first in its description, because agents can't write to Plane; done when the ticket shows both

## 1. The log writer (`-Log`, about 400 lines)

- [x] 1.1 `sqlc.yaml`: the entry for `internal/decisionlog` and the nullable-uuid override, as AURO-64 has them; `internal/decisionlog/queries.sql` with the lookups by key and the insert; verify a second `make generate` leaves no diff
- [x] 1.2 `Record`, `NewWriter` and `Append` as design.md's interfaces, filling each column as "Where each decision column comes from" and AURO-89's table say, for actors and people the registry holds; verify with 1.3
- [x] 1.3 Tests on `dbtest` as `auro_authorizer` through `PoolAs`: every column for a hook, a Connect and a gateway record, an unknown resource, `before` rolling back, and no token in any column; verify `make check` is green

## 2. Observed actors (`-Observed`, about 300 lines)

- [x] 2.1 `internal/registry`: `ObservePrincipal` and its queries, as design.md's interface says, reading and inserting only, under the subject's lock; `Append` calls it for the actor and the person; verify with 2.2
- [x] 2.2 Tests as `auro_authorizer`: an identity it knows, a retired principal's identity, which returns its id, a new one of each principal type, a second decision reusing both, two calls at once for one subject, one racing a sign-in for the same subject, and the row-level policies refusing anything but an observed row; verify `make check` is green

## 3. The service (`-Service`, about 480 lines)

- [x] 3.1 `internal/authorizer`: `Config`, `New`, `Rules`, `Ruleset`, `Evaluation`, `Log`, `Deferred`, `Approvals`, `Opening`, `ErrUnavailable` and `ErrTokenInvalid` as design.md, and `Decide` as "How `Decide` runs", with the record check of decision 9; verify with 3.3
- [x] 3.2 The `authorizer.decided`, `refused`, `unavailable` and `unknown_label` events of design.md's Observability table; verify with a log capture in 3.3
- [x] 3.3 Unit tests with fakes: the spec's "(unit test)" scenarios under "Every decision is recorded", "A request it can't decide leaves no row" and "Approvals wait for the approvals tickets", a NUL character in each string the check covers, each cause of `unavailable`, and a log capture holding no subject, ref, finding or token; verify `make check` is green

## 4. The `Decide` server (`-Rpc`, about 350 lines)

- [x] 4.1 `internal/authorizerrpc`: `Register`, the conversion both ways, design.md's status table, and one interceptor that logs the method, status and duration and turns a panic into `INTERNAL`; verify with 4.2
- [x] 4.2 Unit tests through `bufconn` with `policytest.Fake`: every enum and field both ways, each row of the status table, the panic and no-result scenarios, and no request value in the log; verify `make check` is green

## 5. The binary serves (`-Binary`, about 470 lines)

- [x] 5.1 `cmd/authorizer`: `ADDR` and `DATABASE_URL`, the pool, the writer, the service with no `Rules`, one gRPC server with a 16 MiB receive limit, the health service with its two names, and on a signal a stop within 10 seconds; verify with 5.4
- [x] 5.2 `Service.Summary` over the last 4,096 decisions of each entry point, called each minute with `false` and at shutdown with `true`; verify with the spec's percentile scenario
- [x] 5.3 `-healthcheck` and `-readycheck`; `cmd/authorizer/Dockerfile` sets `ADDR=:9090` and exposes 9090; verify `make image-authorizer` builds, and the image run with no `DATABASE_URL` exits naming it
- [x] 5.4 Tests: a missing `DATABASE_URL`, `-healthcheck` against a started server and against nothing, the named service `NOT_SERVING` and `Decide` `UNAVAILABLE` with no `Rules`; verify `make check` is green
- [x] 5.5 `cmd/authorizer/README.md`: what it serves, its env, flags and health names; verify its run command works as written

## 6. The gateway's check: the request (`-ExtAuthz`, about 330 lines)

- [x] 6.1 `go get github.com/envoyproxy/go-control-plane/envoy@v1.40.0`; verify `go mod tidy -diff` prints nothing
- [x] 6.2 `internal/extauthz`: `Register`, and `Check` building the request as design.md's mapping table says, with the four values required, `authorizer.refused` logged when one is missing, its own 450 ms deadline (decision 14), and every block answered as a bare 403 for now; `.golangci.yml`'s rule that only this package imports go-control-plane; verify the rule fails on an import added elsewhere
- [x] 6.3 Unit tests through `bufconn` with `policytest.Fake`, for the request half of the spec's scenarios: what `Decide` was asked, or that it wasn't, and that a blocked call gets a 403, for an allowed call, data classes and purpose, acting for a person, a dropped value and its log line, identity from the request, no model, an approval token, a decision slower than the deadline, the body never kept and a trace id. The slow decision uses a few lines of local fake for `extauthz.Decider`, because `policytest.Fake` never passes the context to `Answer` or `Fail`. The benchmark for a 64 KiB and a 1 MiB body, with its numbers on the PR beside the 11 Nov run's config. Verify `make check` is green

## 7. The gateway's check: the answer (`-ExtAuthz-Answer`, about 280 lines)

- [x] 7.1 The answers of design.md's table: the `route` metadata and `headers_to_remove` on allow, and the 403 with its headers and body for deny, pending, a result that isn't `allow`, and a request that wasn't decided; `extauthz` registered in `cmd/authorizer`; verify with 7.2
- [x] 7.2 Unit tests for the response half of every scenario under "The gateway's check decides every model call": the `route` and `headers_to_remove` of an allowed and a routed call, and the status, headers and body of a denied call, a pending call, an answer that isn't allow, a half-filled person, a dropped value, no model and "it can't decide"; verify `make check` is green, with every scenario of that requirement now passing whole

## 8. Wire the evaluator, and DAE (`-Wire`, about 430 lines)

The gate: AURO-19's final PR on `develop`, with its group 2b (#241), and `develop` merged in. Code may be prepared locally on top of AURO-19's feature branch, if Thahsan accepts design.md's proposal, but nothing is pushed until that final PR is on `develop`, and 8.1 wires `Resolve` in only once group 2b is on that branch, which it has been since #249 on 13 Nov.

- [x] 8.1 `cmd/authorizer`: the lines that fill `Rules` and `Ruleset` from `Holder`, `Resolve`, `Evaluate`, `Approval` and `BuiltAt`, with `-cases` kept as AURO-19 left it; verify with a test that decides Northwind's scene 2 and scene 3 cases on `dbtest` with the seed, and the Applicant helper's identity on the gateway, claimed as an `agent` and acting for Maya, decided as `vendor_agent:applicant-helper`
- [x] 8.2 The build at start, every 5 minutes, and every 5 seconds while there are no rules, with `registry.LatestApply`, `registry.Ruleset`, `policy.Build` and `Holder.Swap`, and the three `authorizer.rules_*` events; no applied apply counts as no rules; the named health service reads the current ruleset's `BuiltAt`, not the timer; verify with the spec's "(unit test)" scenarios under "The rules are built at start and kept fresh", "stale rules" and "rules the Authorizer's own rebuild didn't build", on an injected clock
- [x] 8.3 `deploy/compose/coolify.yaml`: the `authorizer` service, with `stop_grace_period: 30s`, and its header comment; `coolify.env.example`: `AURO_AUTHORIZER_DATABASE_URL`; `coolify.uat.yaml` and `coolify.uat.env.example` too if AURO-62 is on `develop`; verify each scenario of the `deploy-flow` delta with `docker compose config`
- [ ] 8.4 `docs/DEPLOYMENT.md`: "Adding the Authorizer to the running DAE", done once before the first deploy that carries it: the login from D-002's step, the value in Coolify, and the database rebuilt from the seed; under "Rolling back", that a tag names a build whose Authorizer serves; `docs/threat-model.md`, if AURO-4 is on `develop`: TM-AZ-4 to In place, with ADR-021's exception for the hook's queued rows; verify the steps by following them on DAE after the merge
- [x] 8.5 Verify the locked tests pass locally with `-tags acceptance`
- [x] 8.6 Before 8.2, check `develop` for AURO-107 and AURO-25. If AURO-107 is there, this change lands after it: stop and amend, so group 8 calls `reload.Run` and never builds the timer, and adds the parity test. If AURO-25 is there too, the amendment also registers `extmcp`. If AURO-107 isn't there, done when the PR says its groups 3 and 4 will do all three

## 9. The hook's queue (`-Queue`, about 420 lines)

- [x] 9.1 `decisionlog.Queue`: `NewQueue`, `Enqueue`, `Run` and `Oldest`, as design.md's decision 10: every failed write retried but a row the database refuses for its data, which is dropped; a retry that meets its own row counted as written; the drain, and the count it leaves; verify with 9.3
- [x] 9.2 `Service` enqueues a hook record when it has a queue; `cmd/authorizer` builds one of 1,024, runs it, and drains it at shutdown before `Summary(true)`; the named health service also needs the queue's oldest record to be under 60 seconds old (decision 13); `internal/policy`'s package doc says a hook decision is "recorded or queued"; verify with 9.3
- [x] 9.3 Unit tests: every scenario under "A hook decision answers before its row is written", and "a hook record that waits" under "The binary reports its own health"; verify `make check` is green and the locked tests still pass
- [x] 9.4 `docs/adrs/adr-021-store-the-decision-log-in-append-only-postgres.md`: under "Writes for the demo" and "Consequences", a queued hook record can also go unwritten when the database refuses its row, when the drain times out at shutdown, and when a restart clears a stuck record; done when the ADR and decision 10 name the same cases

## 10. Close

- [x] 10.1 Merge `develop`, and run design.md's local check; done when its result is on the final PR
- [x] 10.2 Compare the `deploy-flow` delta with `develop`'s spec. AURO-7 archived its change to "Coolify's compose file fails loudly" on 11 Nov, and the delta carries that text. If AURO-8 or AURO-62 has archived one too, stop and amend so the delta carries theirs; done when the final PR says which it was
- [x] 10.3 Before the final PR merges, on DAE: create the Authorizer's login by D-002's step in `docs/DEPLOYMENT.md`, and set `AURO_AUTHORIZER_DATABASE_URL` on `auro-dae` in Coolify; done when Coolify lists the value, so the next deploy can't fail on it
- [x] 10.4 With Thahsan's go-ahead, because it drops DAE's data: once AURO-19 is on `develop`, rebuild DAE's `auro` database from the migrations and the seed, as `docs/DEPLOYMENT.md` says; done when a rule's `condition` on DAE holds Cedar
- [x] 10.5 `/self-review`; done when its report is clean or its findings are answered. CI's `approvals` job fails on the final PR, under ADR-008's exception

## Workflow follow-up

- The final PR into `develop` archives this change.
- After it merges: deploy to DAE from `develop`, run design.md's DAE walkthrough, and put the result on the merged PR and on AURO-8's ticket, whose DAE group waits for it.
- Thahsan files TM-AZ-1's ticket in Plane, and its id goes into `docs/threat-model.md`.
- A follow-up on `develop` moves the NUL check into `Validate` (design.md, decision 9).
