Tier: T1

# AURO-41: The Audit trail screen, as the mockup's screen 03

Plane: AURO-41 (U-004). Author: Piyal (`piyal`). Scope set by Thahsan on 24 Nov.

## Problem

The CEO's feedback on 24 Nov asks Demo 1's console to match the UI mockup. `/decisions`, labelled Audit trail since AURO-38, still shows AURO-64's screen: two filters, a table and a plain list of fields. The mockup's screen 03 has a time range, an Entry point column, a detail panel in five rows, and a disabled Export to SIEM. The ticket is due on `develop` by Fri 27 Nov.

Tier T1: console only. The API already takes `from` and `to` and already returns `identification`, `hash` and `prevHash`, so no contract, schema or request-path change. It isn't T0, because the `console` spec's "Decisions list", "Filters and selection live in the URL" and "Decision detail" spell out today's screen.

## What changes

- **A time range:** 1 h, 24 h, 7 days or 30 days, as `?range=`, beside the two filters.
- **The table:** an Entry point column where Source was, in the mockup's place, and the filter is labelled Entry point too.
- **The header:** a vendor-neutral line under the title, and a disabled Export to SIEM.
- **The detail panel:** the decision's short id, its last eight characters, as its title, then Request, Identity checked, Rule matched, Answer and Recorded. The approval's rows and the earlier records stay as they are.

## Non-goals

- A filter by who. The API has none.
- Exporting to a SIEM. The button is shown disabled.
- Vendor names for the entry points, which wait for AURO-164. The mockup's line and labels name vendors, and this screen doesn't (ADR-009).
- Writing the hash chain. Nothing fills `hash` or `prev_hash` yet (`internal/decisionlog`, V-001), and the seed has none.
- The mockup's short times, such as "10:39". AURO-39 adds `recentTime` inside its own feature, and sharing it is a move for whoever needs it second.
- Any change to the API, the Go code or the seed.

## Blast radius

| Kind | Touched |
|---|---|
| Decisions feature | `console/src/features/decisions/`: `search-params.ts`, `use-decisions-list-query.ts`, `DecisionsScreen`, `DecisionFilters`, `DecisionTable`, `DecisionListSection`, `DecisionDetailView`, `DecisionDetailSection`, `constants/labels.ts`, and their tests |
| Route | `console/src/routes/decisions.tsx`: `range` |
| Primitive | New `console/src/shared/components/ui/SegmentedControl`, on React Aria, which the console already has. No existing primitive changes |
| Tests | Vitest for each scenario. `console/e2e/direct-loads.spec.ts`: a direct load with a range |
| Specs | `console`: three requirements modified. `console-primitives`: one added |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes:

- **AURO-39** (Kishon, #440) moves `ResultChip`, `didWhat` and `resultLabel` to `shared/` and edits the imports at the top of `DecisionTable` and `DecisionDetailView`, the two Views this change rewrites. It also edits `direct-loads.spec.ts`. Whoever lands second resolves it, and takes the imports from `shared/`.
- **AURO-40** (Kasun) adds `identificationLabels` to `shared/constants/approval-labels.ts`, with the wording this panel's Identity checked row wants, and edits `direct-loads.spec.ts`. It also edits `features/decisions/utils/search-params.ts`, the file task 1.2 changes: `uuidOf` from `shared/utils/search-params` replaces the file's own `uuidPattern`. If it's on `develop` first, this change uses its labels and takes `uuidOf`. If not, the labels start in this feature and move when the second user arrives.
- **AURO-164** renames the entry points. This change keeps today's three labels.
- **The walkthrough** (AURO-123, Kasun) reads `/decisions` in its admin and auditor steps and the Proof beat, by the Result filter, the rows and the panel's Approval and Expires. The default range stays 30 days, so the seeded week still shows below the run's rows.
