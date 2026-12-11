# Design: AURO-146 client-neutral packs

## Interfaces

None change. No TypeSpec, `.proto`, `PolicyFile` or `DefaultsFile` diff. The evaluator, `repo.Load` and the registry schema are untouched; only the repos' content and the seed move.

## The repos after the change

| Policy | Origin | Version | Rules |
|---|---|---|---|
| `privacy-act-starter` | `auro_default` | 0.2.0 | `vendor-agents-act-for-a-person`, `no-pii-export-by-vendor-agents`, `no-pii-reads-by-vendor-agents`, `reads-only-for-a-held-purpose` |
| `approved-models` | `auro_default` | 0.2.0 | `model-approval`, `pii-stays-in-canada` |
| `northwind-access` | `custom` | 0.2.0 | its other 10 in their order, then `case-writes-need-approval`, `case-updates-need-approval`, `pii-to-approved-model` at 11–13 |

- The three `.cedar` files move with `git mv`, byte for byte, so each `content_hash` is unchanged. A key in two repos is refused, so they leave `packs/`.
- `pii-stays-in-canada` moves the other way with `git mv`, byte for byte. It names no system, tool, model or group: it forbids `pii` to any model whose `residency` isn't `CA`. In `approved-models`, every client that pins the default gets the residency deny. `northwind-access` and `approved-models` are both unscoped, so the move changes no decision. The 19 rules stay 19.
- The two case gates already say `when { principal is agent || principal is vendor_agent }`, so leaving the starter's `principal_type` scope for the unscoped `northwind-access` changes no decision. `pii-to-approved-model` was unscoped already.
- The starter's scope, `maps_to` and `name` stay. `packs/README.md` says what a default may name: no client system, tool, group or model. It also says that, with no `@approvers`, a default can never hold a gate, because ADR-031 gives every pending rule a group of approvers.
- `defaults.yaml` pins both at `0.2.0`. `packs/` ships only `0.2.0`, so a pin of `0.1.0` is refused, as any version `packs/` doesn't ship is.

## Grants name their tools (AURO-146 point 3)

Cedar takes a list only for `action` in a policy's head, so the tools go in a `when` clause. Each rule keeps its annotations and comments; only the policy changes:

```cedar
// intake-agent-uses-case-tools
permit (principal == agent::"intake-agent", action == Action::"call", resource)
when { resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };

// applicant-helper-uses-case-tools
permit (principal == vendor_agent::"applicant-helper", action == Action::"call", resource)
when { resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };

// people-call-case-tools-through-an-agent
permit (principal is person, action == Action::"call", resource)
when { context.delegated && resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };
```

Before, each had `resource in system::"case-system"` in its head. Task 1.5 adds a unit test that `policy.Build` parses all three.

- Keys and `@rule` sentences stay. Their Cedar changes, so their `content_hash` and the seed's `condition` change.
- `send-case-file` was granted and then forbidden; now it's only forbidden, still by `case-files-stay-in-the-agency`, so its decisions and reasons don't change.
- A tool registered in the case system later is `no_permit` until a grant names it.
- The update gate and the grant that names `update-case` now sit in the same policy, so point 2 holds tool by tool.

## Data changes (seed only)

`demo/northwind/seed.sql`, no migration:

- `registry.rule`: the three moved rows' origin to `custom`, and `pii-stays-in-canada`'s to `auro_default`; the three grants' `condition` and `content_hash`.
- `registry.policy`: the two defaults' `version` and `base_version` to `0.2.0`, `northwind-access` to `0.2.0`.
- `registry.policy_rule`: the three rules' rows re-point to `northwind-access` at 11–13, and its other 10 renumber 1–10 in their order; `approved-models` holds `model-approval` at 1 and `pii-stays-in-canada` at 2; the starter's four keep their order at 1–4.
- `registry.apply`: unchanged. The new seed keeps its single apply, which every seeded decision was made under.
- Stored approvals and decisions that name the moved rules re-point to `northwind-access`'s id, and their reason text changes from "in the Privacy Act starter" or "in Approved models" to "in Northwind access". The seed keeps the display name, because `db_test.go`'s guard matches `p.name`. The evaluator writes the key (`evaluate.go:263`), so the console shows both forms side by side, as it does today. Making them one form is out of scope. The "Illustrative" rows naming `no-pii-export-by-vendor-agents` stay.
- `internal/db/db_test.go`'s guard, that a stored reason holds " in <its policy's name>", keeps holding.

## AURO-21: routing and deny reasons

With the route in Northwind's repo, the live decisions are:

| Request | Result | Reason |
|---|---|---|
| intake agent, `pii` to Model X | allow, `routed` to Model Y | `Routed by pii-to-approved-model in northwind-access: Personal information goes to a model approved for it.` |
| `pii` to `model-u`, approved for `pii`, residency `US` | deny, `forbidden` | `Blocked by pii-stays-in-canada in approved-models: …` |
| a client with no route, `pii` to a Canadian model not approved for it | deny, `forbidden` | `Blocked by model-approval in approved-models: …` |
| a client with no route, `pii` to `model-u` | deny, `forbidden` | `Blocked by pii-stays-in-canada in approved-models: …` |

All four are spec scenarios (delta below). The last two are what a second client on the defaults alone sees, and the fourth is the denial AURO-21's acceptance criterion asks for. No case in `cases.yaml` changes: none names the residency rule's policy.

## The locked test

`tests/acceptance/auro-74-shared-rules/scope_test.go`, "a route sees the requested model", requires `pii-to-approved-model` to be held by `approved-models` alone. Its GIVEN is amended (delta, `cedar-evaluator`) to put the route in its own scoped policy, keeping both things it proves. With `pii-stays-in-canada` in `approved-models`, that scope also limits the residency rule to `model-x`; the scenario's request routes to Model Y, which is `CA`, so its outcome doesn't change.

`--replace` can't reach AURO-74: `/tests-from-plan` and `scripts/lock-tests.sh` read only active changes, and AURO-74 is archived with its branch gone. CI runs only a PR's own locked suite (`.github/workflows/ci.yml:482-484`). So the delta restates "A policy decides only within its scope" whole, and Thahsan locks it in this change's own first `/tests-from-plan` run, the new GIVEN included. AURO-74's old subtest then fails on `develop`, and is logged in `deviations.md`, as ADR-008 says. AURO-67's `seed_test.go:37-39` is the same: it already fails, it gains three rows, and it goes in `deviations.md`.

Every other locked test was checked: AURO-30, 163, 193 and 238 look a rule's policy up at runtime; AURO-28 builds its own rows; the "in the Privacy Act starter" text in AURO-163 and in `tool-access`'s locked scenarios is a fixed input to fakes, so it's stale and passes. Those specs keep the old wording; rewording a locked scenario for no behaviour is churn.

## Test strategy

| Check | Where |
|---|---|
| The upgrade script turns the old seed's ruleset into the new seed's, and the downgrade back: `registry.rule`, `registry.policy` and `registry.policy_rule` equal row for row, apart from `last_apply_id`; each run adds one `applied` row to `registry.apply`, which is the apply `LatestApply` then returns, even on a database whose seed clock is pinned, and points the changed rules' and policies' `last_apply_id` at it; logged decisions and approvals are unchanged; a second run refuses and changes nothing | unit test in `internal/db`, on a test database loaded from `develop`'s seed |
| Defaults name no client: no `packs/rules/*.cedar` names a `system::`, `tool::` or `model::` entity, `@approvers` or `@route_to` | new unit test, `internal/policy/packs_test.go` |
| Rules per policy, versions, positions | `packs_test.go`, `scope_test.go`, `ruleset_test.go`, `reader_test.go`, updated |
| Load equals the seed, row for row | `policy-repo`'s existing unit scenarios, unchanged in wording |
| A pin of `0.1.0` refused | `policy-repo` delta |
| No route: `model-approval` denies with its reason, and `pii-stays-in-canada` denies `pii` to `model-u` | new `cedar-evaluator` scenarios, unit tests in `internal/registry` on the seeded test database, with a snapshot built from `packs/` alone, so the models' approvals come from the registry |
| A new tool in the case system is closed | new `cedar-evaluator` scenario, locked |
| The route's reason names `northwind-access`, the residency reason `approved-models` | `cedar-evaluator` delta, locked |
| The demo decides as before | `authorizer -cases demo/northwind/cases.yaml`, every case passes; `make check` |
| The evidence pack | regenerated, opened, and its title checked by hand |

## Non-functional requirements

- Latency: N/A, no code on the request path changes; the snapshot holds the same 19 rules.
- Security: the gates keep their principal checks; the change of scope is proved decision-neutral by `cases.yaml`.
- Personal information: N/A, no logging change.
- Availability: N/A.

## Rollout and rollback

- DAE and UAT already hold the old seed, and `seed.sql` loads only once (`docs/DEPLOYMENT.md`, step 10). So the change ships a one-off script, `demo/northwind/upgrade-0.2.0.sql`, run once in `psql` after each deploy, in one transaction. It:
  - flips the three moved rules' origin to `custom`, and `pii-stays-in-canada`'s to `auro_default`;
  - re-points the four rules' `policy_rule` rows, and renumbers `northwind-access` and `approved-models`, as the seed has them;
  - sets both defaults and `northwind-access` to `0.2.0`;
  - rewrites the three grants' `condition` and `content_hash`;
  - inserts an `applied` row in `registry.apply`, with repo `northwind/policy`, a `commit_sha` that names the upgrade, and summary `{"rules": 19, "policies": 3}`, and points `last_apply_id` on the rules and policies it changes at it. The Authorizer stamps each decision with the newest applied row (`internal/registry/queries.sql:112-116`, ADR-031), so decisions after the upgrade name the new ruleset, and the Policies screen shows it as the last write.

  It deletes no row and touches no decision, approval or session. Logged decisions and approvals keep their old `apply_id` and reason text, which is history. It refuses to run, changing nothing, unless the rows are as the old seed left them, so a second run is harmless.
- Nothing at runtime reads `packs/`: no code outside tests imports `internal/policy/repo`, and the Authorizer decides from the registry. So until the script runs, DAE and UAT keep the old rules, with Northwind's gates in the starter and grants over the whole case system. Nothing fails and nothing alerts.
- So running the script on UAT is a hard prerequisite for the CMHC run on Fri 18 Dec. Order: deploy to DAE, run the script, check `cases.yaml` passes against DAE; then UAT the same, by Thu 17 Dec. Sabesan runs both, with the deploy's owner.
- The sign it's done is the Authorizer's log after the next rebuild: `authorizer.policy_loaded` with `privacy-act-starter` at 4 rules, `approved-models` at 2 and `northwind-access` at 13, the two defaults at `0.2.0`, and `authorizer.rules_loaded` with the upgrade's new `apply_id`.
- Rollback: revert the final PR's commit, and run the script's reverse, `demo/northwind/downgrade-0.1.0.sql`, which the change also ships. It records its own `applied` row the same way and deletes nothing, the upgrade's apply included. No migration, so the schema is untouched.

## Observability

The Authorizer logs `authorizer.policy_loaded` for each policy on every rebuild, with `version` and `rules` (`cmd/authorizer/rules.go`). After the script it shows `privacy-act-starter` with 4 rules and `approved-models` with 2, both at `0.2.0`, and `northwind-access` with 13, and `authorizer.rules_loaded` carries the upgrade's `apply_id`. A log still showing 6, 2 and 11, or the seed's `apply_id`, means the script hasn't run. A script that fails its checks refuses whole and changes nothing, so a half-upgraded registry can't happen.

## Risks

- A decision silently changes because a gate left the starter's scope. Mitigated by the Cedar's own principal check and `cases.yaml`.
- The seed's hand-edited reasons drift from what the evaluator would say. `db_test.go`'s guard catches the policy name, not the sentence.
- The upgrade script not run: DAE or UAT silently keeps the old rules, and the CMHC run on UAT sees a starter that names Northwind's keys. Rollout makes it a prerequisite for 18 Dec, and the snapshot log shows whether it ran.
- The script run on a database that differs from the seed: it checks the rows first and refuses whole.

## Stop and amend, specific to this plan

- Any change to the evaluator, the loader or a contract.
- Any decision in `cases.yaml` that changes, the grants' rewrite included.
- A locked test that fails, other than AURO-74's `scope_test.go` subtest "a route sees the requested model" and AURO-67's `seed_test.go:37-39`, both logged in `deviations.md`.

## I'm not sure about

- CMHC needs its own gates. This makes the defaults safe to pin, but CMHC has no case gates or route until someone writes them, and that isn't in this plan.
- 16 Dec is tight: plan review, the locked-test rerun, the seed and the evidence pack all land in about a week.
- `packs/` ships one version per default. Once `0.1.0` is gone, a client pinned to it is refused at its next load, so it must upgrade when Auro does. That sits awkwardly with pack ADR 15's "never auto-upgraded". Only Northwind pins today.
