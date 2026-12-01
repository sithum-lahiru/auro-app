Tier: T1

# AURO-190: one format for times, and plainer request wording

Plane: AURO-190, "Console: one format for times, and plainer request wording". Author: Kasun (`kasun`). Due on `develop` by Thu 3 Dec, ahead of the 8 Dec demo.

## Problem

The console doesn't match the UI prototype (`Auro_UI_Mockups.html`, screens 01 to 04) in five places, and the first changes with the viewer's browser.

1. **Times are written four ways, and the browser's locale changes them.** In en-GB, Recent decisions pads today's hour and not an older one: "09:26" beside "28 Nov, 9:26". In en-US, both take a 12-hour clock: "9:26 AM" and "Nov 28, 2:02 PM". Audit trail shows "30 Nov 2026, 09:26" in en-GB, where the prototype has "10:39". Waiting reads "9 min" in en-US and "9 mins" in en-GB, and the Overview's tile has its own "3 h".
2. **Requests read oddly:** "Call Update a case" and "Write Case system", in the table, the banner and the panel. The prototype's read as orders: "Create application", "Record eligibility decision".
3. **Waiting keeps counting after a decision.** An approval approved a minute after it was asked reads "6 days" a week later.
4. **The Policies tiles run on:** "Active 2 Auro defaults, 1 custom", where the prototype has "Active · 3 Auro defaults, 2 custom". The last tile reads "Not applied", where the prototype's reads "Defaults not applied".
5. **One status has two names.** The decision panel says "Waiting for an approver", and Approvals says "Needs approval".

The prototype is the target, and each item lands on its forms. The one planned difference is Waiting on a closed row, which the prototype shows as "yesterday" (design.md, decision 4). Thahsan chose it on 30 Nov and tells Nabeel.

Tier T1, as the ticket sets it: console only, with no contract, schema or request-path change. It isn't T0, because the `console` spec spells out "Call update_case", "9 min" and the Waiting rule. None of those scenarios is locked.

## What changes

- **Times:** three helpers in `shared/utils/format.ts`, with no locale: a timestamp ("24 Nov, 10:39"), a recent time ("10:39" today) and a span ("9 min"). Audit trail's Time column takes the recent time, as the prototype's screen 03 does. The expiry line keeps its words, and takes its unit from a fixed list too, so no time on screen follows the browser.
- **Requests:** a call reads as the name of what it called ("Update a case"), and other actions as Did what words them ("Write to Case system"). The panel keeps the prototype's Action and Resource rows. The banner's title becomes the prototype's sentence, "Applicant helper wants to update a case", and the line under it drops "Asked by …": "Acting for Maya Chen. Expires in 23 hours."
- **Waiting** is how long the approval waited, on every tab.
- **Policies tiles** take the prototype's " · ", and the not-applied tile takes its label, "Defaults not applied".
- **The decision panel** reads the shared status names.

## Non-goals

- Other differences from the prototype. The Overview's tiles and their "oldest" age stay, as the ticket says. The banner's Review button stays as AURO-39 built it. The Approver row, Policies' fourth tile and Recorded's layout are out of scope too. Vendor names the prototype shows, such as "Entra ID" and "Copilot Studio hook", stay out (ADR-009).
- A tool's system in the panel's Resource row, the prototype's "Case system" for a call. `ResourceRef` has no system, and adding one is a contract change for its own ticket.
- The Authorizer's reason text, the seed's "Illustrative:" reasons, and the Teams messages.
- The expiry line's words. It still reads "Expires in 23 hours". Only its unit's name stops following the browser.

## Blast radius

| Kind | Touched |
|---|---|
| Shared | `console/src/shared/utils/format.ts` (the three helpers, `formatDate`, and `formatExpiresIn`'s unit), `asked.ts` (the request's words, and the banner's sentence), `components/domain/ApprovalPanelView.tsx` (Action and Resource) |
| Approvals | `features/approvals/views/ApprovalTable.tsx`: Waiting and its title |
| Overview | `features/overview/views/RecentDecisions.tsx`, `PendingBanner.tsx`, `SummaryTiles.tsx` and `sections/SummaryTilesSection.tsx`. Removed: `utils/recent-time.ts` and `tile-labels.ts`'s `waitingAge` |
| Audit trail | `features/decisions/views/DecisionTable.tsx` (Time) and `DecisionDetailView.tsx` (the shared status names) |
| Policies | `features/policies/views/PolicyTiles.tsx` |
| Text only, no code change | `features/policies/views/PolicyDetail.tsx` and `features/overview/views/NewestPack.tsx`, through `formatTime`; `features/evidence/views/EvidencePackTable.tsx`, through `formatDate`; and `shared/components/domain/ApprovalPanel.tsx`, whose title is `askedLabel` |
| Tests | The Vitest files of each file above. The fixtures' tool takes the seed's name, "Update a case", so about 20 lines that find the panel as "Call update_case" change. `e2e/approvals.spec.ts` and `direct-loads.spec.ts` the same. `EvidencePackTable.test.tsx` and `format.test.ts` build their expected dates with `Intl`, `PendingBannerSection.test.tsx` and `routes/-overview.test.tsx` expect "Asked by …", and `PolicyTilesSection.test.tsx` and `PoliciesScreen.test.tsx` find a tile by "Not applied", so they change too |
| Specs | `console`: "Approvals inbox", "The approval panel", "The Overview's approval banner" and "The Policies screen" modified; "Times read the same in every browser", "Timestamps and recent times", "Spans and dates" and "One name for each approval status" added |
| Go, contracts, endpoints, tables, jobs, flags | None |

`formatDate` isn't in the ticket. It has the same fault ("Nov 1, 2026" in en-US, "1 Nov 2026" in en-GB), and the prototype's screen 07 writes "30 Sep 2026". Fixing it is three lines and one test, so it's here. More points go beyond the ticket's words, to match the prototype. Audit trail's Time reads "10:39" for today's rows, as screen 03 does, with the date kept in its title. The banner's title becomes screen 01's sentence, and its second line drops "Asked by …", since the title names the actor. Piyal agreed each on #473 (task 0.1). The expiry line's unit is one of the two fixes he offered there for S1, so that the requirement that times don't follow the browser holds for every time on screen. The not-applied tile's label came later, by amendment: Sabesan asked for it on 30 Nov, so that AURO-188 stays backend only.

Clashes with plans in flight:

- **AURO-189** (Piyal, `AURO-189/piyal/PrimitiveFixes-Plan`) changes the same table views. It adds `noWrap` to `TableColumn` and sets it on `DecisionTable`'s and `RecentDecisions`' columns, and it drops the wrapper around Recent decisions' result chip. It touches `ApprovalTable` only if a column still wraps at 1280. This plan changes those views' cells, not their columns. In one cell they meet: AURO-189 takes `whitespace-nowrap` off Recent decisions' time cell, where this plan puts its `<time>`. Whoever lands second keeps both, this plan's `<time>` and mono class and AURO-189's `noWrap` on the column, as Piyal set out on #473.
- **AURO-191** (unassigned, due 4 Dec) starts after this change and AURO-189. Its "use `<time dateTime>` everywhere" item overlaps design.md's decision 2, which puts Time on Audit trail and Recent decisions in a `<time>`, so this plan does that part for those two columns. Its `Text` mono variant and `StatTile` will later rework this plan's mono classes and its lines in `PolicyTiles` and `SummaryTiles`. A slip here holds it up.
- **AURO-188** (Sabesan, `AURO-188/sabesan/NotAppliedDefaults-Plan`) makes the summary's `notApplied` count only Auro defaults, as the contract says. Its plan leaves the tile's label to this one, so only this plan rewrites "The Policies screen", and its `console-api` delta doesn't touch the `console` spec. Merge order doesn't matter: as its plan says, nothing writes a custom `not_applied` policy today, so the count is Auro defaults alone either way.
- No other plan in flight touches the console.

## Capabilities

### Modified Capabilities

- `console`: times, request wording, Waiting, the Policies tiles and the status names, as above.
