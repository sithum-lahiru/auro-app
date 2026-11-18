# Design: AURO-107 Preview, scene 4 through MCP, and the reload loop

AURO-19's `design.md` (#141) is the core this builds on: `Source`, `Build`, `Snapshot`, `Resolve`, `Known`, `Evaluate` and `Holder`. AURO-89's decision 8 defines `Preview`, and its decision 4 and ADR-031 define reload and the stale limits. This document adds only what AURO-107 decides.

## Interfaces

### Go: `internal/policy` (added beside AURO-19's evaluator)

```go
// ErrNoSnapshot is Preview's error when the holder has no current snapshot.
var ErrNoSnapshot = errors.New("policy: no current snapshot")

// Previewer is AURO-89 decision 8's Preview, built on the pieces Decide uses.
type Previewer struct {
	Holder *Holder
	Now    func() time.Time // nil means time.Now
}

// Preview runs r.ValidatePreview, Holder.Current, Resolve, then Evaluate with
// Approved false, and zeroes the answer's ID and ApprovalID. It writes nothing
// and logs nothing. Its errors follow Decide's: a deny with
// ReasonInvalidRequest and an error wrapping ErrInvalid when ValidatePreview
// refuses, and a deny with ReasonUnavailable and ErrNoSnapshot when there's no
// current snapshot.
func (p *Previewer) Preview(ctx context.Context, r Request) (Decision, error)
```

`Preview` is `Decide`'s path without the token check and the writes. AURO-18's `Ruleset` adapter in `cmd/authorizer` composes `Resolve` and `Evaluate` a second time, so the two could drift apart, and the parity test in group 3 is what catches it if they do. One shared function both of them call would make that true by design; it's a follow-up (F1, #153), not this change. It has the method signature AURO-25's `Decider` declares, so AURO-18 (D-001) can hand AURO-25 a `*Previewer` beside its `Decide`.

### Go: `internal/policy/reload`

```go
// Run keeps h current until ctx ends. Until its first good build it tries every
// 5 seconds. Then it rebuilds on NOTIFY policy.ApplyChannel, when the 30-second
// poll sees an apply id other than the snapshot's, and at least every 5
// minutes. A good build logs policy.reloaded and each of the snapshot's
// warnings. A failed build keeps the last good snapshot and logs
// policy.reload_failed. Past 15 minutes without a good build it logs
// policy.snapshot_stale on each tick. It returns ctx's error.
func Run(ctx context.Context, pool *pgxpool.Pool, h *policy.Holder, log *slog.Logger) error
```

`Run` is a thin wrapper over an unexported loop that takes a `now func() time.Time` and a tick channel, which the tests in package `reload` drive. So the 5-minute rebuild and the 15-minute stale log are tested without waiting, and the exported signature doesn't change to make them testable.

Each build is one `REPEATABLE READ`, read-only transaction: `registry.Ruleset`, then `policy.Build`, then `Holder.Swap`. The loop keeps the last good snapshot it built, and reads that snapshot's `ApplyID` for the poll's comparison with `registry.LatestApply`, and its `BuiltAt` for the stale log's age. It never reads `Holder.Current` for either, because that is nil before the first build and past 24 hours, which are exactly the cases the loop is for. `Run` holds one pool connection for `LISTEN`. A lost connection is logged, and the poll carries on until it's back. It replaces AURO-18's timer, including its 5-second retry while it holds no rules.

### Wiring, if this lands last (groups 3 and 4)

The three pieces go with whichever of AURO-18, AURO-25 and AURO-107 reaches `develop` last (AURO-18's plan, its task 8.6). They're split by what they need, so the reload loop can slip without taking `extmcp` with it. What's on `develop` when each group starts decides what it does:

| On `develop` | Group 3 (`-Wire`, needs `Preview`) | Group 4 (`-Reload`) |
|---|---|---|
| AURO-18 | A unit test beside AURO-18's `Service.Decide`: each of Northwind's gateway cases gets the same result, reason code, winning rule and `routed_to` from `Decide` with no token as from `Preview`. `Decide` is AURO-18's `Service` built with a fake `Log` and a fake `Approvals` whose `Open` returns an id, so a pending case stays pending and keeps its winning rule, and every pending case stays in the comparison. The intake agent's identity is added as in the `Preview` tests | `cmd/authorizer` calls `reload.Run` in place of its timer, and the timer and its `authorizer.rules_*` logs go |
| AURO-18 and AURO-25 | The same, and `extmcp` is registered on AURO-18's gRPC server with one `Decider` holding `Service.Decide` and `Previewer.Preview` | The same |
| Neither | Nothing. The final PR says which change takes them | `reload.Run` only |

Groups 3 and 4 edit only those lines of `cmd/authorizer`, and no interface of AURO-18's. If they need more, that's a stop and amend.

**Readiness.** Group 4 assumes AURO-18's readiness reads `Holder.Current(now).BuiltAt()`, so it follows any build, not only the timer's (AURO-18's task 8.2). If it follows the timer instead, removing the timer would leave the Authorizer `NOT_SERVING` on DAE, so group 4 stops and AURO-18 settles it first (Thahsan, #153).

## The packs and seed

```
// packs/privacy-act-starter (extract)
@id("case-updates-need-approval")
@rule("Updating a case needs a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"call", resource == tool::"case-system.update-case")
when { principal is agent || principal is vendor_agent }
unless { context.approved };

// demo/northwind/northwind-access.cedar (extract)
@id("intake-agent-uses-case-tools")
@rule("The intake agent may call the case system's tools.")
permit (principal == agent::"intake-agent", action == Action::"call", resource in system::"case-system");

// The demo's beats (amended on 13 Nov)
@id("applicant-helper-uses-case-tools")
@rule("The Applicant helper may call the case system's tools for the person it acts for.")
permit (principal == vendor_agent::"applicant-helper", action == Action::"call", resource in system::"case-system");

@id("people-call-case-tools-through-an-agent")
@rule("A person may call the case system's tools through an agent acting for them.")
permit (principal is person, action == Action::"call", resource in system::"case-system")
when { context.delegated };

@id("case-files-stay-in-the-agency")
@rule("A case file is never sent outside the agency.")
forbid (principal, action == Action::"call", resource == tool::"case-system.send-case-file");
```

How the beats decide, with the Applicant helper acting for Maya (checked on 13 Nov by building these rules with AURO-19's packs and evaluating each call):

| Beat | The Applicant helper's side | Maya's side | Answer |
|---|---|---|---|
| `search_cases` | `applicant-helper-uses-case-tools` | `people-call-case-tools-through-an-agent` | allow |
| `send_case_file` | `case-files-stay-in-the-agency` | the same forbid | deny, `forbidden` |
| `update_case` | the grant, then `case-updates-need-approval` | the person's permit; the gate names agents only | pending, then allow once approved |
| Any, acting for no one | `vendor-agents-act-for-a-person` | none | deny, `forbidden` |

- **Not on `pii`.** AURO-25 sends a tool call with no data classes, because it never decodes the arguments, so a gate on `context.data_classes` would never match through MCP.
- **Its own `@id`.** AURO-19's `write` rule keeps `case-writes-need-approval`. The two never match the same request, so one approval can't lift both. Both stay (Thahsan, #141).
- **The principals.** "Agents and vendor agents", like the starter's other rules and its `policy_scope` rows (Thahsan, #141). Without a `call` grant a person is `no_permit` before any gate runs.
- **The permit is required.** Gates run only once the deciding set allows. Without a `call` permit the update tool answers `no_permit`, `Preview` hides it from the list, and scene 4 never starts.
- **Only the update tool.** `search_cases` stays allowed without approval. AURO-25 keeps a pending tool in the list unchanged, and the agent learns of the gate from the call's pending error.
- **The Applicant helper's grant names it alone.** Other vendor agents still only read, through AURO-19's `vendor-agents-read-for-a-person`, so Copilot calling `search_cases` or `update_case` stays `no_permit` (a scenario pins it), while `send_case_file` is `forbidden` for everyone, and AURO-19's locked "reads only" (a vendor agent exporting) still answers `no_permit`.
- **The person's permit.** With Maya on the token, delegation checks her too, so a person needs a `call` permit. It holds only `when { context.delegated }`, so her own call without an agent stays `no_permit`. That's safe only because `Request.Validate` refuses a person actor with `on_behalf_of` (`internal/policy/validate.go:78`), so `delegated` is true for a person only on the person's side of an agent's call. A change to that check would let a person act for another person here. It names every person: the seed's only groups are `administrators`, `finance-leads` and `auditors`, with no staff or case-worker group, so this is a Demo 1 simplification, to be scoped to a group once one exists.
- **`send_case_file` is refused by its tool, in Northwind's pack.** MCP calls carry no data classes, so the forbid can't read `pii` and keys on the tool instead. It names a Northwind tool, so it's in `northwind-access`, not the starter, which is meant for every client.
- **The forbidden tool is still listed, so the deny is recorded.** AURO-25's `Filter` lists a tool `Preview` allows or marks pending, and since its amendment (#234) one it denies as `forbidden` too, hiding only `no_permit` and unknown tools. So the Applicant helper is offered `send_case_file`, Maya's request calls it, and `Decide` denies it with `case-files-stay-in-the-agency` and writes the row the Proof beat shows. Both sides answer `forbidden`, by the same rule, so the code `Filter` sees is `forbidden` either way. Without #234 the tool would be hidden, the agent would never call it, and the Blocked beat would leave no record.

## Data changes

No migration and no backfill. `demo/northwind/seed.sql` changes:

- Three `registry.resource` rows of type `tool`, with `system_id` = `case-system`, the system's data classes, `CA` and empty `coverage`, and their `registry.tool` rows: `case-system.search-cases` (connector `case-system`, `tool_name` `search_cases`), `case-system.update-case` (`update_case`) and `case-system.send-case-file` (`send_case_file`).
- `case-updates-need-approval` as a `registry.rule` row, origin `auro_default`, action `call`, effect `require_approval`, in the starter's `policy_rule` rows. `intake-agent-uses-case-tools`, `applicant-helper-uses-case-tools` and `people-call-case-tools-through-an-agent` as rows with origin `custom`, action `call`, effect `allow`, and `case-files-stay-in-the-agency` with effect `deny`, in `northwind-access`'s.
- The seeded apply's `summary` counts follow.

Rollback is reverting the seed with the code. Scene 4's seeded `write` rows don't change, so AURO-64's console doesn't either.

## Test strategy

**Locked tests** (`/tests-from-plan`, by Thahsan) drive the built binary through AURO-19's `-cases`, as AURO-19's do: a database from `dbtest`, registry rows changed with SQL where a scenario needs it, a `PolicyCaseFile` in a temp folder, and each JSON line's `result`, `reason_code`, `winning.rule` and `routed_to` compared. They cover every spec scenario not marked "(unit test)": the MCP calls and the update gate's refusals.

**Unit tests** in `make check`:
- `Preview`: the test uses the seed's identities for `agent:intake-agent` and `vendor_agent:applicant-helper` once AURO-8's (#196, #230) are on `develop`, and adds whichever is missing itself, as AURO-18's tests do for its agents, logging that in `deviations.md`. Each of Northwind's gateway cases is built as a `Request` from it, with each tool as connector `case-system` and its `tool_name`, so this is the one test that resolves the seed's tools the way AURO-25 does. Each answer equals `Evaluate`'s on the case's `Call` built by key with `Approved` false, so a wrong mapping shows, with a zero `ID` and `ApprovalID`. A token, the hook and Connect are refused as `invalid_request`, and an empty `Holder` is `unavailable` with `ErrNoSnapshot`. `Preview` isn't locked: the binary has no way to call it, and `-cases` is for `Decide`'s answers.
- `reload`: the 5-second retry with no rules, NOTIFY, the poll, the 5-minute rebuild, warnings, and a failed build keeping the last good snapshot, with `dbtest` and injected ticks.
- The stale log, with an injected clock and ticks: past 15 minutes without a good build, `policy.snapshot_stale` on each tick, cleared by one good build. It can't be locked: the binary has no clock to inject.
- A rebuild under concurrent `Evaluate` and `Preview` gives no wrong answer (`-race`).
- A benchmark for `Preview` over a 50-tool `tools/list` on Northwind's snapshot.
- The packs still match the seed's `condition` text.
- The `decision-contract` delta's three scenarios for `cases.yaml`, with the keys read from a seeded database so the tools count. They're unit tests, not locked: AURO-89's locked copy lists no tools, and its suite no longer runs in CI. The delta says so in the requirement's text rather than in the scenarios' names, because OpenSpec refuses a renamed scenario in a MODIFIED block, as AURO-19 found.

- In group 3 only: `Decide` with no token and `Preview` agree on each of Northwind's gateway cases, with the fakes and the identity in "Wiring, if this lands last".

**Human walkthrough:** none for this change. Scene 4 through the gateway runs in whichever change registers `extmcp`, with AURO-25's "agent sees only permitted tools".

## Non-functional requirements

- **Performance.** `Preview` is `Resolve` and `Evaluate`, in memory, about 14 µs p95 for one Cedar decision (ADR-029). AURO-25 calls it once per tool, so a 50-tool list should cost under 1 ms here, which group 2's benchmark checks. A rebuild at Northwind's size takes milliseconds; the spike's client size rebuilt in 0.28 s at most (AURO-19).
- **Security.** Fail closed: `Preview` refuses a token and any entry point but the gateway, so it can't be used to skip `Decide`. A failed rebuild never replaces a good snapshot, and `Holder`'s 24-hour limit still applies.
- **Privacy.** Metadata only (ADR-022). `Preview` logs nothing. The reload logs carry apply ids, counts, durations, ages and the refusal's rule or row, never a request value.
- **Accessibility.** N/A.

## Rollout and rollback

Without the wiring in groups 3 and 4, nothing calls `Preview` or `reload.Run`, so merging changes no running behaviour. With it, `tools/list` filters through `Preview` once `extmcp` is registered, and the Authorizer reloads on `NOTIFY` and the poll instead of the 5-minute timer. The seed change shows on DAE after the next `make db-reset` there. Rollback is one revert, code and seed together, which brings AURO-18's timer back.

## Observability

- `policy.reloaded` (apply id, rules, entities, warnings, duration), `policy.reload_warning` (the warning, which names a policy or a registry row, such as AURO-19's `policy.approvers_empty`), `policy.reload_failed` (apply id, refusal), `policy.snapshot_stale` (age). They replace AURO-18's `authorizer.rules_loaded`, `authorizer.rules_warning` and `authorizer.rules_failed`, as its design.md says. AURO-18 turns the last two into alerts (agreed on #141).
- `Preview` logs nothing, as AURO-89's decision 8 says. Neither does AURO-25's filtering: a list writes no rows (AURO-25's design, Observability).

**If this is wrong, how we'd know within an hour.** Before merge, the locked MCP cases and the `Preview` unit tests fail. On DAE, once `extmcp` is registered, a wrong `Preview` shows at the first `tools/list`: `update_case` missing from the intake agent's list, or `search_cases` gated. If neither tool is in the list, check the intake agent's identity first: with no identity row, every tool is `unknown_principal` and AURO-25 hides them all, which looks the same. For the demo's flow, Maya's list through the Applicant helper should show all three tools, `send_case_file` included (#234), and a call to `send_case_file` should leave a deny under `case-files-stay-in-the-agency`. If `send_case_file` is missing, #234 isn't in AURO-25's `Filter`. If every call is `forbidden` by `vendor-agents-act-for-a-person`, the gateway isn't naming Maya (#230). If they're `unknown_principal`, check the Applicant helper's identity, then that the registered type decides on the gateway (#241). A reload that stops working shows as `policy.snapshot_stale` within 15 minutes, and AURO-18's alert carries it.

## Risks

- **This can't code until AURO-19's core is on `develop`.** High. It builds on `Holder`, `Resolve`, `Known` and `Evaluate`. AURO-19's final PR is due around Thu 19 to Fri 20 Nov, which leaves about four working days to the freeze on Thu 26 Nov for about 800 lines, peer review and the final PR. Mitigation: this plan, its review and its locked tests run now, alongside #141, so coding starts the day AURO-19 lands.
- **Scene 4 through MCP and AURO-25's `tools/list` depend on this by the freeze, with no slack.** High. If it slips, scene 4 has no gateway path for Demo 1: AURO-19's `write` gate is one the MCP route never sends. This change alone doesn't unblock it. The gateway path also needs AURO-8 (B-002, #176), which gives the intake agent a client in the realm and an identity in the seed; AURO-114, which takes the MCP route, its ExtMcp processor and the case system's MCP server, and has no plan yet; and AURO-30 or AURO-28 behind AURO-18's `Approvals`, without which the gated `update_case` answers `unavailable` instead of pending.
- **Groups 1 and 2 are one unit for the gateway.** High. `extmcp` is registered with one `Decider` holding both `Decide` and `Preview` (AURO-18's design.md, "The binary"). Without group 2 there's no `Preview` to register it with, and the agent can't list the tools it would call. So dropping group 2 drops scene 4 through the gateway too, and group 1 alone gives scene 4 only through `-cases` (Thahsan, #153).
- **The demo's beats need five other changes.** High. #230 must name Maya on the gateway token, or every beat is `forbidden` by `vendor-agents-act-for-a-person`. AURO-19 must let the registered type decide the actor on the gateway (#241), or the Applicant helper is `unknown_principal`. AURO-117 must expose `send_case_file`, or the Blocked beat has no tool to call. AURO-25 must list a forbidden tool (#234), or the agent never sees `send_case_file` and the Blocked beat records nothing. And on UAT, Maya's Entra identity must be seeded from AURO-76's settings, under the issuer #230 sends; AURO-114's #239 lists that identity on UAT as AURO-118, which has no owner yet. Mitigation: the intake agent's cases stay, and carry the demo if the Applicant helper isn't calling tools through the gateway by Fri 20 Nov (Thahsan, 13 Nov). They include its `send_case_file` call, forbidden by `case-files-stay-in-the-agency`, so the fallback keeps all three beats.
- **The wiring depends on AURO-18's order.** Medium. AURO-18 is likely on `develop` first, so groups 3 and 4 likely wire, adding about 150 lines to the four days before the freeze. If AURO-18 lands after this, it wires `Preview` and `reload.Run` directly and never needs its timer, and that wiring shrinks to nothing here.
- **The connector name.** Medium. The seed's connector `case-system` must equal the MCP service name AURO-25 takes from the gateway. AURO-7's plan (#154) handed the MCP route and its ExtMcp processor to AURO-8, and on 11 Nov Thahsan moved them to their own ticket, AURO-114, so the name to confirm is AURO-114's, and its plan isn't up yet. AURO-25's spec uses `case-system`, but no gateway config names it yet. If it differs, that's a seed value, not a contract change.

## Stop and amend, specific to this plan

- Any change to AURO-19's `Holder`, `Resolve`, `Known` or `Evaluate`: that's AURO-19's, by plan amendment.
- Any change to AURO-89's `Preview` contract, or a batch `Preview`.
- A migration, or a new registry column or table.
- Wiring beyond the table in "Wiring, if this lands last", or any change to AURO-18's interfaces: that's AURO-18's.

## I'm not sure about

Proposed by Sabesan. Thahsan answered each on #153.

- **When coding starts.** Proposed: prepare the code locally on top of AURO-19's feature branch, but push and open PRs only once AURO-19 is on `develop`, then rebase. AURO-19's interfaces are frozen, so the rebase is small, and this keeps one ticket per branch while gaining a few days. **Answered:** yes. The locked tests can land on this feature branch before then, because they only drive the binary.
- **`LISTEN` on a pooled connection.** Proposed: `Run` acquires one connection from the pool and holds it, rather than opening its own. If the pool is later fronted by a transaction-mode pooler, `LISTEN` won't work through it, and the poll is the fallback. **Answered:** agreed, and `cmd/authorizer/README.md` says a transaction-mode pooler would leave a replica on the 30-second poll alone.
- **The reason text in AURO-25's example.** AURO-25's spec uses "Waiting for approval under case-writes-need-approval in the Privacy Act starter." for its pending call. Since #141 the rule is `case-updates-need-approval`. It's a unit test against the fake, so it passes either way. Proposed: Kishon updates it when convenient, not as a blocker. **Answered:** agreed. AURO-25's proposal still gives the tools to AURO-19 under the old rule name, so Kishon can fix both in one docs change. Kishon's amendment, #177, does both.
- **If time runs short before 26 Nov, what drops?** Proposed: the reload loop first, since AURO-18's 5-minute timer covers the demo; then `Preview` (AURO-25's `tools/list`); the case system's tools, update gate and permit last, since scene 4 has no other path. **Answered:** agreed, with one note now in Risks: groups 1 and 2 are one unit for the gateway.
- **The delegated-person `call` permit from the D-003 risk.** Should it be added now, to protect scene 4 if D-003 puts the person on the gateway token before the freeze, or only once D-003 decides? **Answered:** wait for D-003. Until it decides, the gateway sends the person's two values as empty strings (AURO-7's plan, #154), so the rule could never fire, and it needs AURO-106's `context.delegated` on `develop`. The rule's text stays in Risks, so adding it is a one-rule plan amendment if D-003 decides before the freeze. **Superseded on 13 Nov:** #230 names the person ahead of D-003, and AURO-106 is on `develop`, so the permit is in this change as `people-call-case-tools-through-an-agent`.
- **The update gate names a Northwind tool from the starter.** `case-updates-need-approval` is in the starter, which is meant for every client, but names `tool::"case-system.update-case"`. That's F1 on #141, the default packs naming Northwind's keys, and the reason `case-files-stay-in-the-agency` goes in `northwind-access`. Proposed: leave the gate in the starter for Demo 1, as #141 decided, and move it with F1. Or move it to `northwind-access` now? **Answered:** leave it for Demo 1, so the room sees Auro's default pack gate the update, and move it with F1 once the demo is done, so all of Northwind's keys leave the default packs in one go (Thahsan, #233).
