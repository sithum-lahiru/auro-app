Tier: T1

# AURO-39: the Overview screen

Plane: AURO-39, "U-002 · Overview screen", planned under AURO-176. Author: Kishon (`kishon`). Due on `develop` by Fri 27 Nov. The contract is settled in AURO-161 (Thahsan's comment on AURO-39, 24 Nov).

## Problem

The CEO's feedback on 24 Nov puts the mockup's screen 01, Overview, in Demo 1. The mockup, `Auro_UI_Mockups.html`, isn't in the repo: it's attached to AURO-38 on Plane (AURO-38, task 0.2). Today `/` lands an admin or auditor on the decision list, and nothing shows the day at a glance: how many calls were checked, what was blocked, what is waiting for a person, and how much AI is in use. AURO-161 defined `/summary`, `/deployment` and `/policies` for this, AURO-162 serves them, and AURO-38 gives the screen its sidebar.

Tier T1, as the ticket sets it: console only, reading operations AURO-161 already defined. No contract, schema or request-path change. It isn't T0, because it changes the console spec's landing scenario.

## What changes

- **`/overview`**, for admin and auditor, with a title and the organisation name as its subtitle when the deployment has one.
- **Four tiles from `/summary`:**
  - Decisions today, every checked call with observations included, and the change from yesterday up to the same time of day.
  - Blocked today.
  - Waiting for a person, with the oldest one's age.
  - AI in use: apps, agents and vendor agents together.
- **A banner** with the oldest pending approval. Review opens it in AURO-40's approval panel, from `shared/`, beside the Overview, with `?approval=<id>` in the URL. Admins and approvers decide there, as on the Approvals screen.
- **Recent decisions:** the five newest, in the mockup's columns, Time, Who, Did what, Result and Rule, worded as Audit trail words them, linking to Audit trail.
- **Active policies:** from `/policies?status=active`, each with its name, version and rule count.
- **Evidence:** the newest pack with its status, and Download when it's ready. Generate is shown disabled.
- **`/` lands an admin or auditor on `/overview`**, and an approver-only session still on `/approvals`. The sidebar's Overview item becomes a link.

## Non-goals

- The mockup's "Tests passing", the hosting line (AURO-164), "Next quarterly pack due" and the Blocked tile's "unique rules", none of which the API has.
- Generating a pack (V-003).
- Any Go, contract or seed change, including a sort order for the approvals list.
- The approval panel, its decide mutation and their move to `shared/`, which are AURO-40's. This change hosts the panel and changes nothing in it.

## Where it differs from the mockup

- **The banner has Review, not Approve and Deny.** Review opens AURO-40's panel, so an approval is decided the same way on both screens, and an auditor, who can't decide, sees no buttons on the banner.
- **The policies card has no draft count.** The mockup reads "5 active · 1 draft", but the contract has no draft status (`PolicyStatus` is `active`, `not_applied` or `retired`).
- **The AI in use tile names no vendor.** The mockup reads "apps, agents, Copilot". The tile says "vendor agents", as the contract's `vendorAgents` does, so the console stays vendor-neutral (ADR-009).
- **Recent decisions has no source line under Who.** The mockup's "Copilot Studio · live hook" names a vendor's product, and the decision's summary carries only the entry point. The card leaves the line out.
- **Two additions:** the waiting tile shows the oldest approval's age, and the evidence card has Download when the newest pack is ready.

## Blast radius

| Kind | Touched |
|---|---|
| New feature | `console/src/features/overview/`: a container, Sections for the tiles, the banner, recent decisions, policies and evidence, their Views and hooks, and `services/overview-types.ts`, which re-exports the contract's types for the Views |
| Moved to `shared/` | `resultLabel` and `didWhat`, with their tests, to `shared/utils/`, `ResultChip` to `shared/components/domain/`, `packStatusLabels` to `shared/constants/`, and the types they take re-exported from `shared/services/` (design.md, decision 7) |
| Changed features | `features/decisions` and `features/evidence`, whose imports of those move to `shared/` |
| Shared UI | `shared/components/ui/Card.tsx` and its test, for the banner variant |
| Routes | New `routes/overview.tsx`, with `?approval=`. `features/session`'s `landingPath` and the Overview item in `features/session/constants/screens.ts` |
| Tests | Vitest with MSW for each Section. Playwright: a direct load of `/overview`, and the smoke test's landing |
| Specs | `console`: "The demo screens" modified for the landing, and "The Overview" added |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes:
- **AURO-38** (mine) modifies the same console requirement, "The demo screens", and adds the sidebar this screen enables. This change's delta is written against AURO-38's version, and its build starts after AURO-38 merges.
- **AURO-40** (Kasun, plan #420) replaces the decide dialog with `shared/components/domain/ApprovalPanel`, and moves the decide mutation, the labels, `asked.ts` and `approval-types.ts` to `shared/`. This change hosts that panel and builds against the props in AURO-40's design.md, so the banner's group starts after AURO-40's sub PR 3, where the panel decides.
- **AURO-162** (Sabesan) serves the data. The build runs against the MSW mocks until then.

## Capabilities

### Modified Capabilities

- `console`: `/` lands an admin or auditor on the new Overview screen, and the Overview requirement is added.
