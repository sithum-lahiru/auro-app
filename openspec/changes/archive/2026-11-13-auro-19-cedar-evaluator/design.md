# Design: AURO-19 the Cedar evaluator

AURO-89's `design.md` is the contract this builds to: the passes (decision 2), rule ids (3), reload (4), labels (5), approvers (6), delegation (7), the pack conventions and loader refusals, the reason codes and "which rules a decision names". This document adds only what D-002 decides. ADR-028 places the code; ADR-029 and ADR-031 are the engine's rules.

**The split** (agreed on #141). This change is the core D-001 needs on `develop`: the loader, the evaluator, the packs, `Holder` and `-cases`. AURO-107 takes `Preview`, scene 4 through MCP and the reload loop, due Thu 26 Nov, with its own plan and locked tests. The A-007 spike's 38 ported cases go to AURO-108, in Sprint 2, because they're regression tests the demo doesn't need.

## Interfaces

### Go: `internal/policy` (added to AURO-89's package)

Pure: no SQL, no I/O, no logging. `Build` turns plain values into a snapshot, and a snapshot answers.

```go
// Ref names a registered principal, group or resource by its type and registry key.
type Ref struct {
	Type string // person, app, agent, vendor_agent, group, model, data_source, tool, system
	Key  string
}

// Source is one applied ruleset as plain values, read by registry.Ruleset.
type Source struct {
	ApplyID    uuid.UUID
	Principals []PrincipalRow // registered only: declared or seeded, active
	Identities []IdentityRow  // issuer, subject → principal key
	Groups     []string       // registered group keys
	Members    []MemberRow    // group_member
	ClaimMaps  []ClaimMapRow  // group_mapping: issuer, claim value → group key
	Resources  []ResourceRow  // with system, classification, purposes, model approval
	Tools      []ToolRow      // connector, name → tool key
	Labels     []LabelRow     // label_mapping
	Rules      []RuleRow      // active rules in active policies: key, policy key, Cedar source
}

// ErrRefused is wrapped by every Build error. The message names the policy's
// @id or the registry row, never a request value.
var ErrRefused = errors.New("policy: ruleset refused")

// Build validates src against packs.Schema and the pack conventions, and compiles
// it. It refuses the whole ruleset on any refusal in AURO-89's list, which
// includes a data source in no system and a data_class outside the schema's
// enum, and on two more, each naming the row: a rule whose condition doesn't
// parse to exactly one policy, and a policy whose @id isn't its row's key
// (ADR-029, ADR-031).
func Build(src Source) (*Snapshot, error)

// Snapshot is one apply's ruleset, compiled. It is safe for concurrent use.
type Snapshot struct{ /* unexported */ }

func (s *Snapshot) ApplyID() uuid.UUID
func (s *Snapshot) BuiltAt() time.Time

// Warnings are problems that don't refuse the ruleset, such as a gate whose
// @approvers group has no members. Each names the policy or row.
func (s *Snapshot) Warnings() []string

// Approval returns a gate's @approvers group and @expires, for D-001 to open the
// approval with.
func (s *Snapshot) Approval(rule string) (approvers string, expires time.Duration, ok bool)

// Call is a request whose names are resolved to registry keys. Cases build one
// directly; Resolve builds one from a Request.
type Call struct {
	EntryPoint     EntryPoint
	Actor          Ref
	ActorGroups    []string // group keys mapped from a signed token's claims, read when HasActorGroups
	HasActorGroups bool     // as AURO-89's Principal.HasGroupClaims: true means ActorGroups replaces group_member, even when empty
	OnBehalfOf     *Ref
	Action      Action
	Resource    Ref
	DataClasses []DataClass // the caller's, plus each mapped label's
	Purpose     string
	Approved    bool // true only after D-001 has checked and consumed the request's token
}

// Resolve maps a valid Request's identities, resource, tool and labels to keys.
// It returns a deny Decision instead when an identity, tool or label is unknown.
// It sets HasActorGroups from Request.Actor.HasGroupClaims, whatever the mapping
// yields. An identity maps only to a principal of the type the request names,
// except the actor on the gateway: there an identity registered as an agent or
// a vendor_agent resolves as that type, and the Call carries it.
func (s *Snapshot) Resolve(r Request) (Call, *Decision)

// Known reports whether ref names a registered principal, group or resource of
// that type: declared or seeded, and active. agent:applicant-helper is unknown,
// because applicant-helper is a vendor_agent.
func (s *Snapshot) Known(ref Ref) bool

// Evaluate first checks Actor, OnBehalfOf and Resource with Known, and denies an
// unknown one as ReasonUnknownPrincipal or ReasonUnknownResource, naming no rule.
// Every path reaches this check, Decide, -cases and AURO-107's Preview alike,
// so none can skip it. It then sets context.delegated to OnBehalfOf != nil and runs the
// passes of AURO-89 decision 2 for each principal, with the stricter answer
// winning. It never fails: any Cedar error is a deny with
// ReasonEvaluationError. It mints Decision.ID as a UUIDv7.
func (s *Snapshot) Evaluate(c Call) Decision

// Holder holds the current snapshot behind one atomic pointer.
type Holder struct{ /* unexported */ }

func (h *Holder) Swap(s *Snapshot)
// Current returns nil before the first good build, and nil once the snapshot is
// over 24 hours old (ADR-031): Decide then answers unavailable.
func (h *Holder) Current(now time.Time) *Snapshot
```

D-001 composes the contract's `Decide` from these: `Validate`, `Holder.Current`, `Resolve`, the token check, `Evaluate`, then the decision row. D-001 builds on `Holder`, `Resolve`, `Known` and `Evaluate`, so any change to them after this plan merges is sent to D-001's owner. AURO-107 adds `Previewer` on the same pieces.

**D-001 rebuilds on a timer until AURO-107's reload loop lands** (agreed on #141). D-001 builds the snapshot at start with `registry.Ruleset` and `policy.Build`, and rebuilds it every 5 minutes with `Holder.Swap`. Without a rebuild, `Holder`'s 24-hour limit would make the service answer `unavailable` a day after it starts. AURO-107's `reload.Run` replaces the timer, adding `NOTIFY auro_apply`, the 30-second poll and the stale-snapshot log.

**The name check is in `Evaluate`.** `Resolve` turns an issuer and subject into a key, so it denies an identity it can't map. `Evaluate` then checks every `Ref` by type and key, so a `Call` built some other way, as `-cases` builds one, fails closed on an unknown name too. A check only in `Resolve` is the one the next path would skip, as `-cases` would have.

### Go: `internal/registry`

```go
// Ruleset reads the latest applied ruleset in one REPEATABLE READ transaction, so
// every row comes from the same moment. It reads only; the caller's login holds
// auro_authorizer.
func Ruleset(ctx context.Context, tx pgx.Tx) (policy.Source, error)

// LatestApply returns the latest registry.apply with status applied.
func LatestApply(ctx context.Context, tx pgx.Tx) (uuid.UUID, error)
```

The queries go in `internal/registry/queries.sql`, generated by `make generate`.

### The binary: `authorizer -cases <file>`

```
authorizer -cases <path to a PolicyCaseFile>
  env DATABASE_URL   a login holding auro_authorizer
  stdout             one DecideResponse per case, in file order, one JSON object
                     per line: protojson with UseProtoNames, enums by name
                     (such as "RESULT_ALLOW"), unset fields left out
  stderr             a loader refusal, naming the policy @id or registry row
  exit 0             every case was answered
  exit 1             the ruleset was refused; nothing on stdout
  exit 2             usage, configuration, database or file error
```

It loads the ruleset once with `registry.Ruleset` and `policy.Build`, builds a `Call` from each case (`entry_point` defaults to `gateway`; `approved` sets `Call.Approved`), and prints `Evaluate`'s answer. It does no lookup of its own, so the unknown-name scenarios test `Evaluate`'s check, the one `Decide` runs. It compares nothing: the caller does. Without `-cases` the binary behaves as today until D-001.

## The packs

| Pack | Origin | Where | Rules |
|---|---|---|---|
| `privacy-act-starter` | `auro_default` | `packs/privacy-act-starter/` | `vendor-agents-act-for-a-person`, `no-pii-export-by-vendor-agents`, `no-pii-reads-by-vendor-agents`, `reads-only-for-a-held-purpose` and `case-writes-need-approval` (gate, `@approvers("finance-leads") @expires("1d")`). AURO-107 adds `case-updates-need-approval`, the same gate on a gateway `call` to the case system's update tool. Each rule says "agents and vendor agents", or "vendor agents", itself, matching the seed's `policy_scope` rows (decision 4 in draft 3) |
| `approved-models` | `auro_default` | `packs/approved-models/` | `pii-to-approved-model` (route) and `model-approval`, both for every principal, so a person and an agent sending personal information to Model X are treated alike. `model-approval` carries AURO-73's status rule: only an `approved` model takes traffic |
| `northwind-access` | `custom` | `demo/northwind/northwind-access.cedar` | Seven rules. The grants: `intake-agent-uses-models`, `intake-agent-writes-cases` (`write` on `system::"case-system"`), `staff-use-models` (every person may `invoke` any model), `finance-reads` (`group::"finance-leads"` may read any data source), `vendor-agents-read-for-a-person` and `staff-read-public-and-internal`, for AURO-76. Then `pii-stays-in-canada`, because Northwind is a Canadian agency and the seed's residency codes are `CA` and `US`. Every one arrives with this change; the seed has none of them today. AURO-107 adds `intake-agent-uses-case-tools` |

```
// packs/approved-models (extract): AURO-73's status rule, with no Go check behind it
@id("model-approval")
@rule("A model takes traffic only while it is approved, and only the data classes its approval allows.")
forbid (principal, action == Action::"invoke", resource is model)
unless {
  resource.approval == "approved" &&
  resource.allowed_data_classes.containsAll(context.data_classes)
};
```

`resource.approval` is the current `registry.model_approval`'s status, or `"none"` when the model has no approval row (AURO-89's schema). So a `proposed`, `deprecated` or `retired` model, and one never approved, is forbidden for every request, even one with no data classes. After a route, `model-approval` runs on the target, so a deprecated Model Y stops `pii` too.

**A vendor agent acts only for a person** (#141, S2). AURO-89 merged without `delegated` in `request_context`, so it arrives under its own ticket on `develop`, AURO-106: one line in `packs/auro.cedarschema`, `delegated: Bool`. `Evaluate` sets it to `OnBehalfOf != nil`, so the `.proto` doesn't change. The check is then a forbid in the starter with its own `@id`, and the record names it:

```
// packs/privacy-act-starter (extract)
@id("vendor-agents-act-for-a-person")
@rule("A vendor agent acts only for a person.")
forbid (principal is vendor_agent, action, resource)
unless { context.delegated };
```

It's a starter rule, not Northwind's, because no client's vendor agent should act alone. The grant then needs no condition, and delegation checks the person, so the person's own access decides.

**If AURO-106 is late.** When group 3 starts without it on `develop`, the check runs in `Evaluate` before the passes instead, as a deny with `no_permit` naming no rule, and `deviations.md` logs it. An auditor then can't tell that answer from a missing grant. When the schema lands, the forbid replaces it, in group 3 or the next group. Two locked scenarios in `TestAVendorAgentActsOnlyForAPerson`, "with and without a person" and "two forbids, no person and personal information", expect a forbid to decide, and the fallback answers both before the forbids run. So the final PR into `develop` needs AURO-106 on `develop` first, or those two fail as a deviation under ADR-008. Both versions passed the dry run on 10 Nov, the fallback with `no_permit` expected for the reads for no one.

```
// demo/northwind/northwind-access.cedar (extract)
@id("vendor-agents-read-for-a-person")
@rule("A vendor agent may read data sources for the person it acts for; that person's own access still decides.")
permit (principal is vendor_agent, action == Action::"read", resource is data_source);

@id("pii-stays-in-canada")
@rule("Personal information goes only to models hosted in Canada.")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  resource.residency != "CA"
};
```

```
// packs/privacy-act-starter (extract)
@id("reads-only-for-a-held-purpose")
@rule("A data source is read only for a purpose it is held for.")
forbid (principal, action == Action::"read", resource is data_source)
when {
  (principal is agent || principal is vendor_agent) &&
  context.purpose != "" &&
  !resource.purposes.isEmpty() &&
  !resource.purposes.contains(context.purpose)
};
```

**Connect's reads for a person** (AURO-76's asks, its `design.md` "the Authorizer's part"). Connect maps every SharePoint and OneDrive file to a registered data source, including catch-alls that declare no data classes, so a file's labels decide. Two rules make that work:

```
// packs/privacy-act-starter (extract): scene 1 reads the request's classes too
@id("no-pii-reads-by-vendor-agents")
@rule("A vendor agent should not read data sources that hold personal information.")
forbid (principal is vendor_agent, action == Action::"read", resource is data_source)
when {
  resource.data_classes.contains(data_class::"pii") ||
  context.data_classes.contains(data_class::"pii")
};

// demo/northwind/northwind-access.cedar (extract)
@id("staff-read-public-and-internal")
@rule("Northwind staff may read data sources that hold only public or internal data.")
permit (principal is person, action == Action::"read", resource is data_source)
when {
  [data_class::"public", data_class::"internal"].containsAll(resource.data_classes) &&
  [data_class::"public", data_class::"internal"].containsAll(context.data_classes)
};
```

- **The forbid reads both.** A `pii`-labelled file on a catch-all, which declares nothing, is flagged by the request's classes. An unlabelled file on `applicant-files`, declared `pii`, is flagged by the resource's.
- **The permit is an allow-list.** It allows only `public` and `internal`, so `phi`, `pci` and any class added later stay closed, rather than "anything but `pii`". It's written on data classes, not resource keys, so it covers AURO-76's catch-alls without naming a vendor's product (ADR-009). Delegation needs it: Copilot's read for Maya is checked as Maya too, and without it her unlabelled read would be `no_permit`.
- **Checked on 10 Nov.** All 31 earlier cases gave the same answers, and every case expecting `no_permit` still did. Six new cases passed: AURO-76's three, plus a `phi` file, a `pci` file and Maya reading `applicant-files` herself, each denied.

**Scene 4 through the gateway's MCP route** (AURO-89 `design.md`, "Scene 4 through MCP") is AURO-107's: the case system's two tools, `case-updates-need-approval` and `intake-agent-uses-case-tools`, with their scenarios. Here scene 4 is the `write` gate, which the hook and Connect use, and which is what scene 4's seeded rows and AURO-64's console show.

The residency rule can't change scene 3: routes run first, so it is asked about Model Y, which is `CA`. On the hook and Connect, the route decides before it. The purpose rule fires only on a stated purpose, so scenes 1 and 2, which state none, are decided by the rules they name today. So a read with no purpose is looser than one with a wrong purpose. That is a known exception to safety rule 6 ("callers can only make a request stricter") for Demo 1, until purpose has a trusted supplier. It's unit-tested and not locked, so tightening it later needs no re-lock.

Data classes are written `data_class::"pii"`. The files are the source; the seed copies each policy's text into `registry.rule.condition`, and a unit test fails if the two differ. A draft of all three was checked on 9 Nov with cedar-go v1.9.0 against PR #101's schema: Northwind's 10 cases passed, and 12 deliberate breaks were all refused. On 10 Nov it was checked again against the schema as merged, with no `delegated`, and with the purpose, residency and scene 4 MCP rules, the vendor-agent grant and the check before Cedar. 31 cases passed: AURO-89's eight, and every gateway, hook and Connect scenario in `specs/`. No case was decided by two forbids at once. After #141's review it was run twice more: with `delegated` and `vendor-agents-act-for-a-person`, and with the fallback instead. Both passed 43 cases, the 37 before plus a deprecated model, a model with no approval row (with and without data classes), a vendor agent named as an agent, a read for an unregistered person and an export for no one. The only changed answer is the read for no one, which now names the forbid. A 44th case, a vendor agent reading the applicant files for no one, is the one case two forbids decide: `no-pii-reads-by-vendor-agents` wins on rule key, and it's locked. The not-applied policy, the retired rule and the two targets each passed as separate rulesets. Five of the 44, the scene 4 MCP calls, move to AURO-107 with the split.

## Data changes

No migration and no backfill. `demo/northwind/seed.sql` changes:

- Every rule's `condition` holds exactly one Cedar policy, `@id` and `@rule` included, and the `@id` equals the row's `key`. Rule ids stay the same.
- `vendor-agents-act-for-a-person` joins the starter, once AURO-106 is on `develop`.
- `model-approval` and `pii-to-approved-model` move from the starter to a new `approved-models` policy (`policy_rule` rows). No seeded decision names `model-approval`. Scene 3's seeded decision names the route, so its `winning_policy_id`, its `matched` entry's `policy_id` and its reason ("in the Privacy Act starter" becomes "in Approved models") follow. AURO-64 shows that row.
- A new `northwind-access` policy, origin `custom`, with its grants as rules.
- `applicant-files` gets `system_id` = `case-system`, and `attributes` = `{"purposes": ["application_assessment"]}`. Every resource gets `coverage` = `'{}'`.
- The starter's `policy_scope` rows stay, and agree with the Cedar.
- The seeded apply's `summary` counts follow.

Rollback is reverting the seed with the code.

## Test strategy

**Locked tests** (`/tests-from-plan`, by Thahsan) drive the built binary, as AURO-71's drive `cmd/registry`. They compile today: they import only `os/exec`, `encoding/json`, `go.yaml.in/yaml/v3` and `internal/db/dbtest`, never `internal/policy` or `authorizerpb`. Each test:

1. starts a database with `dbtest.New` and `Seed`, and creates a login holding `auro_authorizer` through the superuser pool;
2. adds or changes registry rows with SQL where its scenario needs them;
3. writes a `PolicyCaseFile` to a temp folder, builds `./cmd/authorizer`, and runs `-cases`;
4. compares each JSON line's `result`, `reason_code`, `winning.rule` and `routed_to` with the case's `expect`, `reason_code`, `rule` and `routed_to`.

They cover every spec scenario not marked "(unit test)".

**Two safety rules are unit tests only.** AURO-89's `PolicyCase` has no `labels` field and no group claims, so a case file can't express them. That leaves draft 3's safety rule 6 ("leaving out `pii` with a `pii` label still denies") and the group-claims rule without a locked test. AURO-89 merged without them, so they're checked only by the unit tests below, and the final PR says so. Adding them to the case format later is a change to AURO-89's contract, under its own ticket.

**AURO-67's locked seed test fails on `origin`.** `northwind-access` and its rules are `custom`, so "the seed loads" in `tests/acceptance/auro-67-data-model/seed_test.go:37-39`, which wants `auro_default` on every `registry.rule` and `registry.policy` row, fails from group 3 on. That's expected under ADR-008: AURO-67's suite no longer runs in CI, but anyone running it locally will see that failure, and it isn't a regression. This change's `data-model` delta makes its scenarios unit tests, so nothing is relocked, and unit tests check them. The delta says so in the requirement's text rather than in the scenario's name, because OpenSpec reads a renamed scenario as a new one and refuses the MODIFIED block.

**Unit tests** in `make check`:
- `Build`: every refusal and warning, with the row or `@id` named.
- `Resolve`: identities, tools by connector and name (with a test fixture's tool, since the seed's arrive with AURO-107), group claims through `group_mapping` (including a claim that maps to nothing, and an empty claim list), labels and `unknown_label`.
- `Evaluate`: `Known` on every `Ref`, the passes, delegation, `context.delegated`, `matched` and `winning` as AURO-89's table says, `evaluation_error`, and the no-purpose read the purpose rule leaves alone (the Demo 1 exception).
- `context.delegated` set while the schema doesn't declare it yet: every Northwind case gives the same answer with it as without it, because cedar-go validates policies at load, not each request's context. So group 2 can set it before AURO-106 lands.
- The packs match the seed's `condition` text.
- The `data-model` delta's three scenarios, since CI no longer runs AURO-67's suite and group 3 rewrites the seed: the seed's origins (`northwind-access` and its rules are `custom`, and every other rule and policy is `auro_default`) and `decisions.decision_default` empty, beside the seed in `internal/db/db_test.go`, and `auro.seed_issuer` on every `oidc` identity, on a fresh `dbtest.New`.
- `Holder`'s 24-hour limit (ADR-031), with an injected clock: past 24 hours `Holder.Current` returns nil, so `Decide` answers `unavailable`, and a `Swap` clears it. It can't be locked: the binary has no clock to inject, and a locked test can't wait a day.
- A `Swap` under concurrent `Evaluate` gives no wrong answer (`-race`), since D-001's timer swaps while requests run.
- A benchmark for `Evaluate` and for `Build` at Northwind's size. The client-size `Build` benchmark goes with the spike's cases to AURO-108.

**Human walkthrough:** none for this change. D-001's first walkthrough runs scene 3 on DAE.

## Non-functional requirements

- **Performance.** `Evaluate` is in-memory; ADR-029 measured 14 µs p95 for one Cedar decision. On 9 Nov the spike's client size (13,800 entities, 4,502 policies) rebuilt in 0.28 s at most and held 20 MB, against draft 3's 2 s and 200 MB. `Resolve` and `Evaluate` read no database (ADR-023).
- **Security.** Fail closed: an unknown name, an unmapped label, a Cedar error, no snapshot or one over 24 hours old all deny. A refused ruleset never replaces a good one. `Approved` comes only from D-001's token check.
- **Privacy.** Metadata only (ADR-022). Logs carry rule ids, registry keys and counts, never a request's purpose, findings or a Cedar error's values.
- **Accessibility.** N/A.

## Rollout and rollback

Nothing calls the evaluator until D-001 wires it in, so merging changes no running behaviour. The seed change shows on DAE after the next `make db-reset` there. Rollback is one revert, code and seed together.

## Observability

- `internal/policy` logs nothing. `Build` returns `ErrRefused` naming the row, and `Snapshot.Warnings` carries `policy.approvers_empty` (rule, group), for the caller to log.
- `unknown_label` is a `ReasonCode` on the `Decision`. D-001 logs each of the request's labels (vendor, account, label id) when it records an `unknown_label` decision.
- Every `Decision` carries `ApplyID` and `ReasonCode`. D-001 records them.
- `policy.reloaded`, `policy.reload_failed` and `policy.snapshot_stale` are AURO-107's, with the reload loop. D-001 turns the last two into alerts (agreed on #141). Until then, D-001's timer logs a failed rebuild.

**If this is wrong, how we'd know within an hour.** Nothing serves the evaluator until D-001, so a wrong answer first shows in three places. Before merge, the locked tests and Northwind's cases in `make check` fail. After the next `make db-reset` on DAE, the seed is the first thing anyone sees: AURO-64's console reads scene 3's seeded row, so a wrong policy id or reason there shows on the first page load. Once D-001 serves, a refused ruleset fails the next 5-minute rebuild, and D-001 logs it.

## Risks

- **AURO-89's code lands late.** Resolved: AURO-89's code has been on `develop` since #138 on 10 Nov, and `develop` is merged into the feature branch.
- **Thu 19 Nov has no fallback.** High. AURO-89 ruled out a temporary Go check, so scene 3's model rule waits for this change on `develop`, and only the final PR gets it there. Mitigation: the split. This change is only what the final PR's locked tests need (about 1,970 lines in four groups), and `Preview`, MCP and reload follow in AURO-107. It's still tight: about five working days from the locked tests, with same-day peer review on each sub PR.
- **Scene 4 through MCP and AURO-25's `tools/list` wait for AURO-107.** High. They need `Preview`, the update gate and the tools, which land with AURO-107 by the freeze on Thu 26 Nov, with no slack. Until then AURO-25 tests against `policytest.Fake`. Mitigation: AURO-107's plan is written now, so its review and locked tests run alongside this change's. If it slips, scene 4 has no gateway path for Demo 1: the `write` gate this change locks is one the MCP route never sends.
- **AURO-106 (`delegated`) lands late.** Medium. Group 3 doesn't wait for it: the check runs before Cedar as a logged deviation, as "If AURO-106 is late" says. The final PR does wait, because two locked scenarios expect a forbid to decide.
- **AURO-89 merged without this plan's remaining asks.** Settled on 10 Nov. The route asks landed. `labels` and group claims in the case format didn't, so they're unit tests. `delegated` comes through AURO-106.
- **DAE uses Keycloak, UAT and the demo use Entra.** Medium. Group claims differ. Run Northwind's cases with Entra's claims before the cut.
- **The actor's type on the gateway.** Medium. On the gateway, `Resolve` takes the actor's type from the registry. An identity registered as an `agent` or a `vendor_agent` resolves as that type, whichever of the two the request claims, and any other claimed or registered type still denies with `unknown_principal`. The gateway's adapters can't know the type, so ExtAuthz and ExtMcp send `agent` for every caller, and the exact match denied every call from Demo 1's Applicant helper, a `vendor_agent`. The hook, Connect and the person acted for keep the exact match. The spec's requirement that names deny unless registered with that type still holds for the `Call`, which carries the registered type. (Amended on 13 Nov, after #229.)
- **cedar-go's `x/exp` changes.** Low. Pinned at v1.9.0 by AURO-89.

## Stop and amend, specific to this plan

- Any change to AURO-89's `.proto`, Go types, schema or case format.
- A migration, or a new registry column or table.
- A new dependency.
- Serving, writing decision rows, or consuming tokens: that's D-001 and T-004.
- A change to how routes, gates or delegation decide.
- Any change to `Holder`, `Resolve`, `Known` or `Evaluate` after this plan merges: amend the plan, and tell D-001's and AURO-107's owners.
- Anything AURO-107 owns: `Preview`, the case system's tools and their gate, or the reload loop.

## I'm not sure about

From Sabesan, each with a proposed answer. Thahsan answered the rest on #141.

- **The vendor-agent grant.** Without one, Connect would flag every ordinary Copilot read as `no_permit`, not only the ones a rule names. Settled: grant vendor agents **reads** only. Answered on #141: the no-person check is `vendor-agents-act-for-a-person` in the starter, through AURO-106, with the check before Cedar only as the fallback (the packs, above). Delegation then checks the person, so the person's own access decides.
- **The route for every principal.** Settled: it moves to `approved-models` with `model-approval`, so a person and an agent sending personal information to Model X are both routed to Model Y. Keeping it in the agent-only starter would have routed agents and blocked people.
- **An empty approvers group.** A gate whose `@approvers` group has no members can never be approved. Proposed: load it, and log `policy.approvers_empty` with the rule and group. Don't refuse, because members can arrive through claims at sign-in.
- **Who deploys the Authorizer.** Answered on #141: split it. The local `auro_authorizer_login` already exists, from AURO-67 (`scripts/db-reset.sh`), so D-002 adds only the DAE login step to `docs/DEPLOYMENT.md`, because `-cases` and D-001's rebuild need it there. D-001 adds the service to `coolify.yaml`, because that's when the binary serves.
- **Labels and group claims locked or not.** See "Test strategy": unit tests, because AURO-89 merged without them in the case format.
- **A read with no stated purpose.** The hook and Connect carry none, and AURO-89 leaves open who supplies one. Answered on #141: accepted for Demo 1. The purpose rule bites only on a stated purpose that the data source doesn't hold, so a request can't fail for lacking a field its way in can't send. A data source that declares no purposes isn't restricted. The purpose is whatever the caller says, so even a strict rule would only catch honest mistakes. **Open before the pilot:** who supplies a purpose, and how. Requiring one for `pii` reads is a later rule, once it has a supplier.
- **Residency for `pii` only, and `CA` written in the rule.** Proposed: yes for the demo. `phi` and `pci` have no Northwind story. The country is Northwind's choice, so the rule sits in Northwind's own pack, not the starter.
- **The update gate's shape.** Answered on #141: keep both rules, the `write` gate as it is here, and `case-updates-need-approval` on `call` to the update tool in AURO-107. That changes #135's note, which had the `write` rule rewritten as a `call` rule, and leaves scene 4's seeded rows and AURO-64's console alone before 19 Nov. `Preview`'s parity test, the update gate's principals, the MCP connector name and the D-003 risk move to AURO-107's plan with it.
- **`routed_to` on a deny after a route.** Settled: on the gateway it names the target even when the target's rules deny, as in "the target's rules deny" (`routed_to` `model-w`). AURO-89 defines it as the model the request was evaluated against: decision 2 step 1 sets it when the route moves the request, and `routed_to_id` is "the `@route_to` key, when step 1 moved the request". So the record says which model's rules denied. Only the hook and Connect leave it empty, because there no route happened.
- **The `@expires` format.** Settled: Cedar's duration format, as AURO-89's pack conventions say, so `"1d"` is valid, as in AURO-89's own `packs/packs_test.go`. The loader parses it with cedar-go's `types.ParseDuration`, never Go's `time.ParseDuration`, which has no days unit and would refuse every Northwind gate. Both accept `"0s"` and `"-1h"`, so the loader still refuses a duration that isn't positive.
- **Purpose keys.** The repo declares none for Northwind. Proposed: `application_assessment` for the applicant files, and `marketing` as the denied example, after the spike's tenancy-records case.

## Follow-ups

Raised in review and left out of this change, each with where it goes.

- **One approval clears every matching gate** (Thahsan, F1 on #228). Every gate reads `unless { context.approved }`, so when two gates with different `@approvers` match, one approval clears both. Northwind has one gate per action, so the demo is unaffected. For AURO-89's contract, with T-004 and D-001.
- **Auro's default packs name Northwind's keys** (F1 on #141 and #231). `case-writes-need-approval` names `system::"case-system"` and `finance-leads`, `pii-to-approved-model` routes to `model-y`, and AURO-107's `case-updates-need-approval` names Northwind's update tool. They move to `northwind-access` after Demo 1 and before a second client, all in one go (Thahsan, #233).
- **CI doesn't run `-race`** (Thahsan, F1 on #235). `make check-go` runs `go test ./...`, so `TestHolderSwapUnderLoad` can't see a race in CI. A CI ticket adds `-race`, at least for `internal/policy`.
- **Scene 1's allowed case** (Piyal, F1 on #232): Copilot's unlabelled read for Maya on a source that declares only `internal`, allowed. It needs AURO-76's `policy-library`, so it goes into `cases.yaml` with whichever of the two seeds reaches `develop` second.
- **Nothing reads `registry.policy_scope`** (Thahsan, F1 on #266). `RulesetRules` ignores it, and the packs restate each rule's scope in Cedar, so they're safe today. But a pack scoped only by its `policy_scope` rows would apply to every principal, and nothing checks that the rows and the Cedar agree. For AURO-17's apply, or with the default-packs move above.
- **A rule isn't tied to the apply that wrote it** (Thahsan, F2 on #266). `Ruleset` reads every active rule and stamps the snapshot with the latest applied apply. Only the seed writes rules today, so they agree. AURO-17's `auro apply` has to commit the rows and the apply's `applied` status in one transaction, or a decision can cite an apply whose rules didn't decide it.
- **One `packRules` helper** (Piyal, on #232). `internal/policy/packs_test.go` and `internal/registry/northwind_test.go` each split a pack file into policies, and the seed must match that split to the character. A shared test helper, outside `packs` so it doesn't pull in `cedar-go`.
