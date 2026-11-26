Tier: T1

# AURO-38: the console shell

Plane: AURO-38, "U-001 · Console shell: the mockup's sidebar, unbuilt screens disabled", planned under AURO-174. Author: Kishon (`kishon`). Due on `develop` by Thu 26 Nov, morning, before the code freeze.

## Problem

The CEO's feedback on 24 Nov: Demo 1's console should look like the UI mockup (`Auro_UI_Mockups.html`, which isn't in the repo: it's attached to AURO-38 on Plane, task 0.2), with its sidebar on every screen and the screens not built yet shown but disabled. Today the console is a header with three links, Decisions, Approvals and Evidence, and its primitives have the Type B look but not the mockup's layout. AURO-64 left the shell to this ticket. The Overview, Approvals, Audit trail and Policies screens (AURO-39, AURO-40, AURO-41, AURO-42) are built inside this shell, so it goes first.

Tier T1, as the ticket sets it: console only. There's no contract, schema or request-path change, and the only reads are operations AURO-161 already defined. It isn't T0, because it changes the console spec's "the frame" scenario.

## What changes

- **The sidebar** replaces the header. It has the ticket's groups and order: Platform (Overview, Insights, Approvals, Requests, Audit trail, Assist), Govern (Policies, Rules, Models), Catalogue (Catalogue, Agents and MCP, Microsoft, Vendor drift), and Spend and proof (Costs and keys, Evidence).
- **Live items** are Approvals, Audit trail and Evidence. Every other item is disabled: greyed, not a live link, out of the tab order, with `aria-disabled`. AURO-39 enables Overview and AURO-42 enables Policies. Items a person's roles can't read stay hidden, as today.
- **The waiting count** on Approvals comes from `GET /api/v1/summary`'s `approvalsWaiting`, for admin and auditor. An approver-only session sees no count, because `/summary` refuses approvers.
- **The footer** has the organisation name from `GET /api/v1/deployment`, the signed-in person and their role, and sign-out. With no name, or before AURO-162 serves the operation, the line is left out.
- **"Decisions" becomes "Audit trail"** in the sidebar and the screen's heading. The `/decisions` address stays, so shared links and AURO-71's `return_to` keep working.
- **The restyle.** Table, Chip, Card, Button, DetailPanel and a new page header take the mockup's layout, spacing and shapes, in Type B tokens, light and dark. One new token pair is added for the sidebar.
- **`/` doesn't change here.** It still lands an approver-only session on `/approvals`, and everyone else on `/decisions`. AURO-39 moves it to Overview when that screen exists.

## Non-goals

- The Overview, Approvals, Audit trail and Policies screens' own content (AURO-39 to AURO-42).
- The mockup's dark-only hex palette and DM Sans. The console keeps the Type B tokens and fonts (ADR-016, `console-design-system`).
- Any Go, contract or seed change. `/summary` and `/deployment` are AURO-161's contract and AURO-162's handlers.
- Placeholder routes for unbuilt screens, and "2027" or "later" tags.
- A collapsible or mobile sidebar.

## Blast radius

| Kind | Touched |
|---|---|
| Session frame | `console/src/features/session/`: `SessionFrame`, `constants/screens.ts` (groups and disabled items), new `Sidebar` view, `ScreenNavSection` with the waiting count, new `OrganisationSection`, and `CurrentUserSection` into the footer. `shared/hooks/`: new `use-deployment-query.ts`, which AURO-39 also reads |
| Primitives | `console/src/shared/components/ui/`: `Table`, `Chip`, `Card`, `Button`, `DetailPanel`, `Link` (`isDisabled`, an optional `href`, and a `sidebar` variant). `layout/`: new `PageHeader`. Their unit tests |
| Screens | The `h1`s of `DecisionsScreen`, `ApprovalsScreen` and `EvidenceScreen` move to `PageHeader`, and Decisions' reads "Audit trail". `features/approvals/hooks/use-decide-approval-mutation.ts` invalidates the summary, so approve and deny refresh the waiting count |
| Tokens | `console/src/shared/styles/tokens.css`: `--color-sidebar` and `--color-sidebar-ink`, light and dark |
| Tests | Vitest for the sidebar and footer. `console/e2e/smoke.spec.ts` and the others that look for the "Screens" navigation or the "Decisions" heading |
| Specs | `console`: "The demo screens" modified. "The sidebar", "Unbuilt screens are disabled", "The sidebar follows the roles", "The waiting count" and "The sidebar's footer" added. `console-login`: "The console follows the session" modified, so its walkthrough scenarios name the sidebar's footer, not the header |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes: none with the code of the plans in flight. **AURO-162** (Sabesan) serves `/summary` and `/deployment` by the same Thursday. Until it does, the count and the organisation name are left out, so neither change waits for the other. **AURO-39, AURO-40, AURO-41 and AURO-42** build on this shell, and each enables its own sidebar item where it's disabled.

## Capabilities

### Modified Capabilities

- `console`: the frame becomes the sidebar, with live, disabled and hidden items, the waiting count and the footer. Decisions is labelled Audit trail at the same address.
- `console-login`: the walkthrough scenarios of "The console follows the session" find the person in the sidebar's footer, not the header.
