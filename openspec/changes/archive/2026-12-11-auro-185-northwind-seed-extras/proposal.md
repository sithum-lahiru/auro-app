Tier: T1

# AURO-185: more Northwind staff, a residency deny and varied Copilot reads

Plane: AURO-185, the should-dos AURO-158 left out (agreed with Chamika on #412, 25 Nov). Author: Kasun (`kasun`). Reviewer: Thahsan. The build starts once AURO-146 is on `develop`.

## Problem

The seeded week is what Priya and the client read first in the console, and three things make it look thin:

1. **Three people.** Every row acts for Maya or Jordan, and Priya only signs in. An agency's week has more staff than that.
2. **No personal-information deny at the gateway.** Every seeded personal-information call is routed to Model Y. The ticket asks for a deny of an unapproved model, but Northwind's rules can't give one. `pii-to-approved-model` reroutes every model that isn't approved for personal information before any other rule runs. The only personal-information deny the rules give is `pii-stays-in-canada`'s, for Model E, which is approved for it but hosted in the US (AURO-44's seed, and `cases.yaml`'s case for it).
3. **The same Copilot read, day after day.** One read a day alternates an applicant file for Maya and the policy library for Jordan.

Why now: AURO-74 and L-001 are on `develop`, the order Thahsan set on 7 Dec. AURO-146 rewrites the same seed rows and rebuilds the PDF, so this plan builds on what it leaves.

Tier T1: seed rows, two realm files and one static file. There's no contract, schema, migration or request-path change. It isn't T0, because the figures are pinned in `TestNorthwindWeek`, and the realm is imported on every `make up`. No locked scenario spells out a row this changes, so the new scenarios are unit tests.

## What changes

- **Three more staff:** Sam Okafor, Lena Ortiz and Arjun Mehta.
  - Each gets a seed principal and a Keycloak user in both realm files, with a fixed id the seed uses as their subject.
  - None of them has a realm role or a group. So none of them approves or gets a Teams card, and the console shows them only its no-role screen.
- **One residency deny:** on Wednesday, the intake agent sends personal information to Model E, and `pii-stays-in-canada` blocks it.
  - The gateway asks the Authorizer before it picks a target, so a live call writes the same row. Its reason is the Authorizer's own, word for word.
  - The Auro gateway figures go from 24 / 1 / 7 to 24 / 2 / 7.
- **Copilot's six reads:** one a working day, each for a different person, over at least three resources.
  - The flagged and allowed split stays the same, so Activity check stays at 3 and 4.
- **The pack:** rebuilt with the new gateway figure. Its hash changes in `seed.sql` and `docs/DEPLOYMENT.md`.

## Non-goals

- **Item 3, clearer wording on the routing row.** AURO-146's locked `route_test.go` spells out the live routing reason. Rewording `pii-to-approved-model` would make this change T2 and need Sabesan's agreement, so it goes to a follow-up ticket.
- **A `model-e` target in the gateway.** The deny comes before a target is picked.
- **Entra accounts for the new staff on UAT.** On UAT they're only the people in the rows.
- **A fourth realm role, or a second Finance lead.**
- **Any new rule.**

## Blast radius

| Kind | Touched |
|---|---|
| Seed | `demo/northwind/seed.sql`: three principals and identities, Copilot's interactions and reads, one gateway row, and the pack's `sha256` |
| Config | `config/keycloak/auro-realm.json` and `auro-realm.dae.json`: three users. `config/keycloak/README.md`: the users table |
| Files | `demo/northwind/evidence-pack.py`'s figures, and the PDF rebuilt as `evidence/northwind/policy-evidence-pack-2.pdf`, replacing AURO-146's in the repo |
| Docs | `docs/DEPLOYMENT.md`: the pack's file and hash. `demo/northwind/WALKTHROUGH.md` step 16: the first UAT reset after this prints 3 more principals, 3 more identities and 1 more decision |
| Tests | `internal/registry/northwind_test.go`: the figures, and new unit tests. `internal/registry/ruleset_test.go`: the seed's principals (`:98-101`), their identities by realm user id (`:117-120`) and the principal count (`:211`) |
| Rows | `registry.principal`, `registry.principal_identity`, `connect.interaction`, `decisions.decision`, `evidence.pack`, as seeded |
| Environments | The new PDF copied into UAT's `evidence-packs` volume before its next reset, and into DAE's before its database is next rebuilt |
| Specs | `demo-environment`: one requirement modified, one added |
| Contracts, tables, endpoints, jobs, flags | None |

Clashes:
- **AURO-146** (Sabesan, due merged 16 Dec) rewrites the seed's routing rows, moves `pii-stays-in-canada` into `approved-models`, and rebuilds the PDF. This plan's build starts on top of it.
- **AURO-212**'s `-Seed` (Piyal, #579) adds Claude as principal `…0007`, with identity `…0007`, and the new staff take `…0008` to `…000a`.
  - It adds no decision and doesn't touch the pack, so only this change rebuilds the PDF.
  - Whichever lands second merges the seed's principal block, `ruleset_test.go`'s lists and WALKTHROUGH step 16.
- **AURO-236** (Kishon) and **AURO-211** (Thahsan) change console sign-in. Under both, a person with no role still sees only the no-role screen.
