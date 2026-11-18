Tier: T2

# AURO-107: Preview, scene 4 through MCP, and the reload loop (D-002b)

Plane: AURO-107 (D-002b). Author: Sabesan (`sabesan`). Reviewer: Thahsan, as tech lead.

## Problem

AURO-19 (D-002, plan PR #141) builds the Cedar evaluator's core: the loader, `Resolve`, `Known`, `Evaluate`, `Holder` and `-cases`. On #141 it was split so that core can reach `develop` by Thu 19 Nov, and three pieces moved here:

- **`Preview`**, AURO-89's decision 8. AURO-25's `tools/list` asks it about each tool without recording anything. Until it exists, AURO-25 tests against `policytest.Fake`, and AURO-18 (D-001) has no `Previewer` to hand it.
- **Scene 4 through the gateway's MCP route.** The gateway sends a `call` on a `tool`, so the seed needs the case system's tools, a gate on the update tool and a grant to call them (two tools in the first plan, three since the amendment below). AURO-19's `write` gate is one the MCP route never sends.
- **The reload loop.** ADR-031's `NOTIFY auro_apply`, the 30-second poll, the 5-minute rebuild and the stale-snapshot log. Until it lands, AURO-18 rebuilds the snapshot on a 5-minute timer (agreed on #141).

**Amended on 13 Nov: Demo 1's flow.** Thahsan settled the demo on 13 Nov. Maya Chen uses the Applicant helper, a Copilot Studio agent (`vendor_agent:applicant-helper`), which calls the case system's tools for her over MCP through the gateway's MCP route (AURO-114). It has three beats: `search_cases` is allowed, `send_case_file` is denied, and `update_case` is pending under `case-updates-need-approval` until a Finance lead approves. AURO-8's amendment (#230) puts Maya on the gateway token as the person the agent acts for, so delegation checks her too, and AURO-19's `vendor-agents-act-for-a-person` lets a vendor agent act only then. This change takes the rules, tools and cases the beats need. The intake agent's MCP cases stay, as the fallback if the Applicant helper isn't calling tools through the gateway by Fri 20 Nov.

Who has it: AURO-25 (Kishon), AURO-18 (D-001, Thahsan), and Demo 1's three beats. Why now: scene 4 through MCP and AURO-25's `tools/list` need this by the code freeze on Thu 26 Nov, and Demo 1 is Tue 1 Dec.

Tier T2: `Preview` is on the gateway's `tools/list` path, and the reload loop keeps the Authorizer's ruleset current, so both are on the request path.

## What this change owns

| Piece | Where |
|---|---|
| `Previewer`, `Preview` and `ErrNoSnapshot` | `internal/policy` |
| The reload loop | New `internal/policy/reload` |
| The case system's three tools, `case-updates-need-approval`, `intake-agent-uses-case-tools`, and the demo's `applicant-helper-uses-case-tools`, `people-call-case-tools-through-an-agent` and `case-files-stay-in-the-agency` | `demo/northwind/seed.sql`, `packs/privacy-act-starter/`, `demo/northwind/northwind-access.cedar` |
| The seven scene 4 MCP calls, the Applicant helper's five, and Copilot's one | `demo/northwind/cases.yaml` |
| AURO-19's "A vendor agent acts only for a person", which says a vendor agent may only read | The `cedar-evaluator` spec, as a MODIFIED requirement |
| If this lands after AURO-18: `reload.Run` in place of its timer, and the `Decide`-versus-`Preview` parity test. After AURO-25 too: registering `extmcp` | `cmd/authorizer`, AURO-18's `internal/authorizer` tests (groups 3 and 4) |

## Non-goals

- **Wiring that lands first elsewhere.** The parity test, registering `extmcp` and swapping the timer go with whichever of AURO-18, AURO-25 and AURO-107 reaches `develop` last, as AURO-18's plan says (its proposal, "Non-goals") and AURO-19's design.md implies ("I'm not sure about", "The update gate's shape"). If AURO-18 is last, it does them, and groups 3 and 4 here leave `cmd/authorizer` alone. Turning `policy.snapshot_stale` and `policy.reload_failed` into alerts is AURO-18's either way.
- **Anything in AURO-19's core**, except adding `Previewer` beside it. A change to `Holder`, `Resolve`, `Known` or `Evaluate` is AURO-19's, by plan amendment.
- **A batch `Preview`.** AURO-25 asks once per tool. A batch is additive in AURO-89, and only if per-call cost needs it.
- **Apply sending `NOTIFY auro_apply`.** R-003. Until it exists the poll and the 5-minute rebuild find changes.
- **The spike's ported cases.** AURO-108, Sprint 2.

## Blast radius

| Kind | Touched |
|---|---|
| Contracts | None changed. Uses AURO-89's `Request.ValidatePreview`, `Decision` and reason codes, and AURO-19's `Holder`, `Resolve` and `Evaluate` |
| Modules | `internal/policy` (new file for `Previewer`), new `internal/policy/reload`, and in groups 3 and 4 only, `cmd/authorizer` and a test beside AURO-18's `Service.Decide` |
| Tables | Read only, as AURO-19, plus `LISTEN auro_apply`. No migration |
| Specs | `cedar-evaluator`, including AURO-19's "A vendor agent acts only for a person" as MODIFIED, and a `decision-contract` delta: "Northwind's demo cases match the demo registry" names the seed's tools, and its scenarios become unit tests |
| Packs | `packs/privacy-act-starter/` gains one rule, `demo/northwind/northwind-access.cedar` gains four |
| Seed | `demo/northwind/seed.sql`: three `tool` resources in `case-system` and their `registry.tool` rows, five rules and their `policy_rule` rows, the apply's summary counts |
| Dependencies | None new |
| Config and docs | `packs/README.md` if its rule counts change; `cmd/authorizer/README.md` names `reload.Run` |
| Endpoints, jobs, flags | None |

Size: about 900 changed lines, excluding generated code, in four groups of under 600, plus about 150 of wiring in groups 3 and 4 if this lands after AURO-18 (`tasks.md`). The groups run in order of importance: scene 4, `Preview`, `extmcp`, then the reload loop, which is the first to drop and may slip past the freeze.

## Clashes with active plans

- **AURO-19** (Sabesan, plan PR #141). This change builds on its core and can't code until that core is on `develop` (design.md, Risks). It owns nothing AURO-19 owns, and its seed and pack edits land after AURO-19's, on the same files.
- **AURO-25** (Kishon, MCP routes). It calls `Preview` once per tool for `tools/list` and `Decide` for `tools/call`, and keeps a pending tool in the list unchanged. Its proposal still says AURO-19 seeds the tools and gates `update_case` with `case-writes-need-approval`. Since #141 that's this change, with `case-updates-need-approval`. Its locked tests name neither rule.
- **AURO-18** (D-001, Thahsan, branch `AURO-18/mthahzan/Authorizer-Server-Plan`). It owns `cmd/authorizer`, `Service.Decide` and the 5-minute timer this change's `reload.Run` replaces, and logs `authorizer.rules_*` until the `policy.*` events here arrive. Its task 8.6 and this change's groups 3 and 4 split the wiring by which lands last.
- **AURO-89** (on `develop`). Its locked seed-key check (`tests/acceptance/auro-89-decision-contract/cases_test.go:126`) refuses `tool:` keys in `cases.yaml`. That's expected under ADR-008, because AURO-89's suite no longer runs in CI. The `decision-contract` delta here makes that scenario a unit test that reads the seed's keys from a seeded database, so the next key that really isn't seeded is still caught.
- **AURO-8** (B-002, Thahsan, plan in #176, amended in #230). It gives the intake agent a client in the realm and an identity in the seed. #230 also names the person an agent acts for at the gateway and seeds the Applicant helper's identity, which the demo's beats need (design.md, Risks).
- **AURO-117** (the fictional case system's MCP server, `search_cases` and `update_case`). The Blocked beat needs it to expose `send_case_file` too.
- **AURO-25's amendment** (Kishon, #234). `Filter` lists a tool `Preview` denies as `forbidden`, hiding only `no_permit` and unknown tools. Without it, `send_case_file` is hidden from the Applicant helper, which never calls it, so the Blocked beat records nothing.
- **AURO-19's actor type on the gateway** (plan amendment #241, after #229). `Resolve` refuses an actor whose request names another type than its registered one, and the gateway's adapters always send `agent`, so the Applicant helper, a `vendor_agent`, needs #241: on the gateway an actor registered as an `agent` or a `vendor_agent` resolves as that type, and the `Call` carries it.
- **AURO-62** (Kasun, demo environment). Its `demo/northwind/WALKTHROUGH.md` uses a `get_case` placeholder in the Allow beat. Thahsan said on 13 Nov that it goes: the Allow beat calls `search_cases`.
- **AURO-114** (the MCP route, created on 11 Nov, no plan yet). It takes the MCP route, its ExtMcp processor and its service name from AURO-8, and the case system's MCP server. Scene 4 through the gateway needs them, and the seed's connector `case-system` must match its service name (design.md, Risks).
- **AURO-30 and AURO-28** (T-006 and T-004, approvals, not planned yet). Whichever fills AURO-18's `Approvals` turns the gated `update_case` from `unavailable` into pending through the gateway.
- **Agent identity ADR** (D-003, draft). #230 names the person on the gateway token ahead of it (Thahsan, 13 Nov), so the person's `call` permit is in this change now (design.md, "The packs and seed").
- **AURO-76** (Piyal) and **AURO-64** (Kishon) edit or read `demo/northwind/seed.sql`. Whichever lands second rebases. On UAT, Maya's Entra identity comes from AURO-76's seed settings (`auro.seed_microsoft_tenant`, `auro.seed_microsoft_people`), under the issuer #230 sends; AURO-114's #239 lists that identity on UAT as AURO-118, which has no owner yet. AURO-64's seeded scene 4 rows show the `write` gate, which stays.
