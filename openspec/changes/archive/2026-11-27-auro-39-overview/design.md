# Design: AURO-39 the Overview screen

See proposal.md for the why and the scope. This is the how, kept to what applies to a T1 console change. It builds on AURO-38's shell, and its spec delta is written against AURO-38's version of the `console` spec.

## Decisions

1. **"Today" is the browser's local calendar day, up to one `now`.** `SummaryTilesSection` holds one `now`, the start of the next minute, and builds both spans from it: today is local midnight to `now`, and yesterday is yesterday's local midnight to `now` moved back one calendar day. The day is the one the clock is in when `now` is taken, so at 23:59:30 today runs to the next midnight. Rounding up counts a call made earlier in the current minute, keeps `to` after `from` in the first minute after midnight, and covers a laptop clock a few seconds behind the Authorizer's. The handler accepts a `to` in the future (`summary.go:40-43`). Both requests send `from` and `to`, so the spans end at the same time of day and neither depends on the server's clock. `now` is taken on mount and again on TanStack's focus event, through `focusManager.subscribe`, when the listener gets `true`, so the Section takes a new `now` on the same `visibilitychange` that refetches the other queries. The listener also gets `false` when the page is hidden, and that changes nothing. A `window` `focus` listener would follow a different event. The query keys stay stable between those, a refetch after a decision asks the same spans, and a page left open past midnight moves to the new day on the next focus. The two summary hooks set `refetchOnWindowFocus: false`, so a focus in a later minute asks only the new spans, not the old ones too. A focus that leaves `now` where it was refetches the two summaries itself, so "Decisions today" and the waiting count keep up with the banner, which refetches on that focus. Both spans are built from calendar dates, not by subtracting 24 hours, so a daylight-saving day is still midnight to midnight. With yesterday at 0, there's no change line, rather than an infinite percentage. The tile counts `decisions.all`, every checked call, observations included (`console.tsp:264`): the contract has no count without them, and an observation is still a call Auro checked.
2. **The oldest pending approval** comes from the approvals list with `status=pending` and `limit=200`. The contract lists approvals newest first, by `requestedAt` then id (`console.tsp:147`), so it is the last item of the last page, and the hook follows `nextCursor` until there is none. In practice the queue is one page. The waiting tile's age reads the same query, so the tile and the banner agree.
3. **The banner decides through AURO-40's approval panel.** AURO-40 (#420) puts `ApprovalPanel` in `shared/components/domain/` for this screen, with the decide mutation, the labels, `asked.ts` and `approval-types.ts` beside it in `shared/`. This change hosts the panel and changes nothing in it, building against the props in AURO-40's design.md: `approval`, `onClose` and `onDecided`, rendered with `key={approval.id}`. The open approval is `?approval=<id>`, owned by the Page and validated as `/decisions` does, because an open panel belongs in the URL (`console/CLAUDE.md`). Review adds a history entry, and the close after a decision replaces it, as AURO-40's decision 9 does. Close with nothing decided drops `?approval=` in a new history entry, as AURO-40 and `/decisions` do, and returns focus to the banner's Review. `PendingBannerSection` finds the id among the pending list's loaded rows, keeps that copy while the selection stands, and for an id it never found renders a `DetailPanel` with Close itself, as `/decisions` and AURO-40's inbox do, because `ApprovalPanel` has no not-found state. On `onDecided` it drops `?approval=` and moves focus to the banner's Review, or to the page's heading with none left. The mutation's `refresh` invalidates every approvals list by prefix and the summary (AURO-38, task 3.1), so the tiles and the banner follow a decision with no change here.
4. **One denied state for the screen.** The Page reads the session's roles from `useMeQuery`. Without `admin` or `auditor`, it renders a denied state and mounts no Section, so an approver sees one message, not four failing cards. The API still refuses, and the console only hides (ADR-017).
5. **Lists use their infinite hooks** (ADR-030): recent decisions at `limit=5` with only the first page shown, policies with `status=active`, and the newest pack at `limit=1`. The newest pack can be queued, generating or failed, so the evidence card shows its status, and Download only when it's `ready`, as `EvidencePackTable` does. A pack that isn't ready answers its download with 409.
6. **No new primitive.** The tiles and cards are `Card`s, and the banner is a new `Card` variant with the brand's "needs review" tint (`brand-soft`), as the mockup's pending banner is. Generate is a disabled `Button`, and Download is the existing `Link` with `download`.
7. **Labels a second feature needs move to `shared/`** (`console/CLAUDE.md`). Recent decisions shows the mockup's Time, Who, Did what, Result and Rule in the console's wording, as `DecisionTable` does. `formatTime` and `Who` are already in `shared/`. `resultLabel` and `didWhat` move from `features/decisions/utils/` to `shared/utils/` with their tests. `didWhat`'s argument, today a `Pick` of `DecisionSummary` from `features/decisions`, is typed from `DecisionKind`, `Result`, `Action` and `ResourceRef` instead, so nothing in `shared/` imports a feature. `Action` and `ResourceRef` are already in `shared/services/ref-types.ts`. and `ResultChip` from `features/decisions/views/` to `shared/components/domain/`. The evidence card shows a pack's status, so `packStatusLabels` moves from `features/evidence/constants/labels.ts` to `shared/constants/`. The types they take, `DecisionKind`, `Result` and `EvidencePackStatus`, are re-exported from `shared/services/` beside AURO-40's `approval-types.ts`. `features/decisions` and `features/evidence` import them from there, with no other change. The download URL doesn't move: `overview-types.ts` re-exports `getEvidencePacksDownloadUrl` with `EvidencePackStatus`, as `evidence-types.ts` does.

## Layers

Per ADR-017 and `console/CLAUDE.md`: one Section for each thing that loads or fails on its own, no Section inside a View, and the generated client imported only from `hooks`.

| Layer | Piece | Reads |
|---|---|---|
| Page | `routes/overview.tsx` | `useMeQuery`, for the role guard (decision 4), and `?approval=`, validated in `beforeLoad` |
| Container | `OverviewScreen` | Nothing. The header, then the Sections in the mockup's grid |
| Section | `OverviewHeaderSection` | `useDeploymentQuery` from `shared/hooks/` (AURO-38, decision 5). No subtitle on failure |
| Section | `SummaryTilesSection` | `useTodaySummaryQuery` and `useYesterdaySummaryQuery`, both given the Section's `now` (decision 1), and `useOldestPendingQuery` for the age |
| Section | `PendingBannerSection` | `useOldestPendingQuery`. It finds `?approval=` among the pending rows, keeps that copy, and renders AURO-40's `ApprovalPanel` beside the grid (decision 3) |
| Section | `RecentDecisionsSection`, `ActivePoliciesSection`, `LatestEvidenceSection` | One list hook each |
| View | `SummaryTiles`, `PendingBanner`, `RecentDecisions`, `ActivePolicies`, `LatestEvidence` | Props only |

The hooks are in `features/overview/hooks/`, each wrapping one generated hook. Biome refuses `shared/api` imports outside `services` and `hooks`, so the Views take `Summary`, `DecisionSummary`, `PolicySummary` and `EvidencePack` from `features/overview/services/overview-types.ts`, which re-exports them as `decision-types.ts` and `evidence-types.ts` do, and `ApprovalSummary` from AURO-40's `shared/services/approval-types.ts`.

## Interfaces

None. `getSummary`, `getDeployment`, `policiesList`, `approvalsList`, `decisionsList` and `evidencePacksList` are in the contract, and the generated client and MSW mocks have them.

## Test strategy

No locked tests, as for T1.

- **Vitest with MSW** for each "(unit test)" scenario. The clock is fixed, so "today" and "yesterday" are known. A fixed clock hides a query key that changes on every render, so the tiles' test also renders, advances the clock, invalidates the summary and renders again, and asserts one request for each span, with spans of equal length. Other tests open the screen a few seconds into a minute, just after midnight and just before it, so the rounding up and the day are checked, and one regains focus in the same minute, so the summaries still refetch. Focus tests call `focusManager.setFocused(false)` and then `setFocused(true)`, because the manager is shared across tests and notifies only on a change, and they check that hiding asks for nothing.
- **Playwright** (`make e2e`): a direct load of `/overview`, and the smoke test's landing for the admin, as "the frame" now says. The smoke test finds the live links with `getByRole("link", { disabled: false })`, as AURO-38's does. Playwright runs locally, not in CI, so the final PR's description carries the `make e2e` result at its head.
- **By hand**, the "direct load" walkthrough scenario: on the seeded local stack, after `make db-reset` and with AURO-162 merged, Priya's tiles against the walkthrough's counting queries (AURO-162, task 4.1). Also the screen in light and dark next to the mockup, and a keyboard pass from the banner's Review through the panel and back.

## Non-functional requirements

- **Accessibility:** each tile's number and label read as one, such as "30 decisions today, up 25% on yesterday". The banner is a region named "Waiting for a decision", which reads right for an auditor, who can't decide. The panel takes focus when it opens, as AURO-40 has it, and focus returns to the banner after a decision (decision 3).
- **Performance:** seven requests on load: two summaries, the deployment, and four lists. Each is small, and React Query caches them. The two summaries cost the most. Their query cost is AURO-162's.
- **Security:** nothing new. Go checks every role, and the decide endpoints check the approval's pool.
- **Privacy:** no new data. The banner shows what the Approvals screen already shows.

## Rollout and rollback

It ships in the console image with the next release from `develop`, and reaches UAT, where the demo runs, through Thahsan's next UAT cut. No flag, data or config. Rollback is a revert of the squash commit, which puts `/` back on `/decisions`.

**On demo day, 1 Dec.** UAT is last reset on Fri 27 Nov, and the seed puts the scenes at the reset time and the week before it. On Tuesday, "today" and Monday's "yesterday" hold no seeded rows, and scene 4's seeded approval has expired a day after the reset (`internal/approvals/notifier.go:155`). So the Overview is shown after the live run's pending beat and before Jordan approves in Teams: the tiles count its allow, deny and pending, the banner and the waiting tile show its approval, and there's no "vs yesterday" line. Once Jordan approves, the banner is gone. Midnight is the presenter's browser's, so the demo laptop runs on Ottawa time, the seed's. The cue cards say the order and the time zone. Rehearsals show up too: a live approval waits a day (`demo/northwind/seed.sql:325`), so every rehearsal approval is decided before the demo, or the banner shows the rehearsal's and the waiting tile counts it. A rehearsal on the day adds to "today", and one on Monday brings the "vs yesterday" line back.

**If it's wrong, how we'd know within an hour.** Within the hour after DAE's next deploy from `develop`, and again after the UAT cut, the deployer signs in as Maya (admin) and Priya (auditor) and checks the tiles against the walkthrough's counting queries, and that Jordan (approver) still lands on `/approvals`. A wrong count or a blank screen is a revert.

## Observability

N/A, console only. Failing requests show in `api.request`'s logs as before.

## Risks

- **The banner waits for AURO-40's panel.** AURO-40's groups 1 to 4 are due Thursday, and this change is due Friday. Mitigation: the tiles and the cards don't need the panel, so they go first. If the panel slips, the banner ships with Review opening `/approvals?approval=<id>` instead, with a deviation.
- **AURO-40's panel props could change.** Mitigation: they're in AURO-40's design.md, and its task 2.3 posts them on AURO-39. A change there is a stop-and-amend here.
- **The spec delta depends on AURO-38's.** `openspec validate` notes that "The sidebar" isn't on `develop` yet. Mitigation: the feature branch merges `develop` after AURO-38's final PR, and the delta is checked again before this change's final PR.

## Stop and amend

- Any change to `api/`, to Go code, or to the roles the operations accept, including a sort order on the approvals list.
- A new npm dependency or primitive, or a token change.
- Any change to AURO-40's `ApprovalPanel`, its props or the decide mutation from this change. They're AURO-40's.

## I'm not sure about

- **Three blockers at once.** AURO-38's shell, AURO-162's data and AURO-40's panel all have to land before Friday, so the build starts on the MSW mocks.
- **Tiles against the walkthrough.** The done-when says the tiles match the walkthrough's queries. That depends on AURO-162's counting and on the seeded week (AURO-158), both still moving.
- **The time zone of "today".** Midnight is the browser's local time. A viewer outside Ottawa sees a different "today" from the seed's working days. For the demo, the laptop runs on Ottawa time (Rollout).
- **Size.** Four tiles, a banner, three cards and their states may need more than the three sub PRs tasks.md plans.
