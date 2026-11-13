# Tasks: AURO-19 the Cedar evaluator

Foundations first. Four groups of under 600 changed lines each, excluding generated code, as stacked sub PRs into `AURO-19/sabesan/Cedar-Evaluator`. Sizes are estimates from 10 Nov, after the split on #141. `Preview`, scene 4 through MCP and the reload loop are AURO-107's, and the spike's ported cases are AURO-108's.

The gate before group 1: this plan merged, and Thahsan's locked tests from `specs/` committed. `develop`, with AURO-89's code (#138), is already merged into the feature branch. Thu 19 Nov is the hard date for scene 3, and only the final PR gets this change onto `develop`.

## 1. The loader (`-Loader`, about 560 lines)

- [x] `internal/registry/queries.sql`: the ruleset queries; `make generate`
- [x] `registry.Ruleset` and `registry.LatestApply`, in one `REPEATABLE READ` transaction
- [x] `policy.Source`, `policy.Build`, `ErrRefused` and `Snapshot.Warnings`, with every refusal in AURO-89's list (which includes the missing-system and data-class member checks) plus design.md's two: a `condition` that isn't exactly one policy, and an `@id` that isn't its row's key. Read the AST. Parse `@expires` with cedar-go's `types.ParseDuration`, refused unless positive
- [x] Unit tests: each refusal and warning names its `@id` or row
- [x] A `Build` benchmark at Northwind's size, on a fixture until group 3's packs land
- [x] `make check` is green

## 2. The evaluator (`-Evaluate`, about 520 lines)

- [x] `Ref`, `Call` (with `HasActorGroups`), `Snapshot.Known`, `Snapshot.Resolve` and `Snapshot.Evaluate`: `Known` on every `Ref` first, `context.delegated`, the three passes, the route as a forbid off the gateway, delegation, `winning` and `matched` as AURO-89's table says, UUIDv7 ids
- [x] Unit tests: the resolve and evaluate scenarios, including a wrong-type key, claims that map to nothing and an empty claim list, and a tool from a test fixture
- [x] An `Evaluate` benchmark at Northwind's size, on a fixture until group 3's packs land
- [x] `make check` is green

## 2b. The actor's type on the gateway (`-Gateway-Actor`, about 60 lines)

Amended on 13 Nov, after #229. Lands before AURO-18's group 8 wires `Resolve` in, and before the freeze on Thu 26 Nov.

- [x] `Resolve`: on `EntryPointGateway`, an actor claimed as an `agent` or a `vendor_agent` resolves as whichever of the two its identity is registered as, and the `Call` carries that type; any other claimed type, any other registered type, the actor on any other way in, and the person acted for keep the exact match
- [x] Unit tests: the Applicant helper's identity through the gateway, acting for Maya, resolves to `vendor_agent:applicant-helper`; the same identity claimed as an `agent` on the hook denies (today's "a subject registered under another type", `resolve_test.go:87-89`, moved from the gateway to the hook, since 2b makes it resolve there); an identity registered as a `person` and claimed as the gateway's actor denies
- [x] `make check` is green

## 3. Northwind's packs and seed (`-Packs`, about 480 lines)

The gate: AURO-106 (`delegated`) on `develop` and merged in. If it isn't there when this group starts, the vendor-agent check runs in `Evaluate` before the passes, `deviations.md` logs it, and `vendor-agents-act-for-a-person` replaces it as soon as the schema lands.

- [x] `packs/privacy-act-starter/` (with `vendor-agents-act-for-a-person`, `reads-only-for-a-held-purpose`, and `no-pii-reads-by-vendor-agents` reading the request's classes too), `packs/approved-models/` (with `model-approval` reading `resource.approval`), `demo/northwind/northwind-access.cedar` (the seven rules design.md names); `packs/README.md` rows
- [x] `demo/northwind/seed.sql`: one Cedar policy in each `condition`, its `@id` equal to the key, the two policies, `applicant-files`' system and purposes, `coverage`, the gate's approvers and expiry, the apply's summary
- [x] `demo/northwind/cases.yaml` gains: a person sending `pii` to Model X is routed, one sending `phi` is denied by `model-approval`, on the hook a matching route denies, a vendor agent with no person is denied by `vendor-agents-act-for-a-person`, the intake agent reading the applicant files for `marketing` is denied by `reads-only-for-a-held-purpose`, and Copilot's unlabelled read of the applicant files for Maya is denied by `no-pii-reads-by-vendor-agents` (AURO-76)
- [x] Scene 3's seeded decision names the route's new policy, `approved-models`
- [x] Not needed: AURO-106 was on `develop`, so no fallback. If the fallback is used: a vendor agent with no person expects `no_permit`, naming no rule, in `cases.yaml` and the unit tests until AURO-106 lands, and `deviations.md` logs it
- [x] Unit tests: the packs match the seed, the `data-model` delta's three scenarios (the origins, the empty default partition and the issuer), and Northwind's cases pass through `Build` and `Evaluate`
- [x] `make check` is green

## 4. The holder and the case-file mode (`-Binary`, about 410 lines)

- [x] `Holder`, with the 24-hour limit, and `Snapshot.Approval`
- [x] `authorizer -cases`, as design.md, building each `Call` with no lookup of its own; `cmd/authorizer/README.md`
- [x] The DAE `auro_authorizer_login` step in `docs/DEPLOYMENT.md`
- [x] Unit tests: `Holder`'s limit, and a `Swap` under concurrent `Evaluate` with `-race`
- [x] The locked tests under `tests/acceptance/auro-19-cedar-evaluator/` pass, apart from `TestAVendorAgentActsOnlyForAPerson`'s "with and without a person" and "two forbids, no person and personal information" if AURO-106 isn't on `develop` yet, since the fallback answers both before the forbids run
- [x] `make check` is green

## 5. Close

- [x] AURO-106 is on `develop`, and the fallback, if used, is replaced
- [x] Merge `develop`, then `/self-review`
- [x] The final PR into `develop` archives this change
