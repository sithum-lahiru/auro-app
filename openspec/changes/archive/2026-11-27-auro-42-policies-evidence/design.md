# Design: AURO-42

## Interfaces

None. The screen reads three operations AURO-161 defined and AURO-162 serves, through the generated client and its MSW mocks: `GET /api/v1/policies` (`usePoliciesListInfinite`), `GET /api/v1/policies/{key}` (`usePoliciesGet`) and `GET /api/v1/summary` (`useGetSummary`). No TypeSpec or `.proto` change.

## Decisions

1. **The table lists `active` and `not_applied`,** as Thahsan's contract comment asks, so a retired policy doesn't show. A page at a time, with Load more, through `LoadMoreTable`, as `/evidence` does.
2. **The tiles read the summary with no range,** with the same query key as the sidebar's waiting count (`useGetSummary(undefined)`), so one request serves both. The `policies` block doesn't depend on the range. The tiles read:
   - "Active": `activeAuroDefault + activeCustom`, with "n Auro defaults, n custom".
   - "Rules in use": `rulesInUse`, with "n shared" only when `rulesShared` is above 0.
   - "Not applied": `notApplied`. The mockup says "Defaults not applied", but `notApplied` counts custom policies too (`internal/registry/queries.sql`, `PolicyCounts`).
   - While the summary loads, and after a failed first load, each number reads "—", with no error, so the table still renders. A failed refresh keeps the last numbers, as the sidebar keeps its count (`use-waiting-count-query.ts` on AURO-39's branch): the tiles check for `data`, not `isError`.
3. **The open policy lives in the URL as `?policy=<key>`,** as `/decisions` keeps `?decision=` (ADR-017). A key is an identifier, not record content. Opening a row adds a history entry, and closing the panel adds another, keeping the scroll position. `beforeLoad` keeps `?policy=` only when it has a registry key's shape, `^[a-z0-9][a-z0-9._-]{0,127}$` (`internal/policy/validate.go`), and drops anything else, an empty value included, with a `replace` redirect and no request. The generated client puts the key into the path unencoded, so `../summary` or `%2E%2E/decisions` would load another API path (Thahsan, S1 on #453), and `encodeURIComponent` alone leaves `..` as it is. The rule also fits the contract's 128-character cap. A key of that shape with no policy gets the panel's not-found state, from the 404's title.
4. **The panel fetches the detail itself,** with `usePoliciesGet(key)`, rather than finding the row in the list. The rules are only in the detail, and a shared link may name a policy past the first page.
5. **What a rule shows:** its position (or nothing), its sentence (`description`, or its `key` when absent), its effect as a chip ("Allows", "Blocks", "Needs approval", "Reroutes", "Redacts"), and "Shared · n" when `activePolicyCount` is 2 or more. A rule with no effect shows no chip. The Cedar source isn't shown: the mockup doesn't, and the Rules screen (AURO-165) is its home.
6. **Maps to** is the header's chip, "Maps to Privacy Act", with the regulations joined by commas. With `mapsTo: []` there's no chip.
7. **Applied from** reads the commit's first 7 characters, its repo and ref when present, and when it finished, with no time when `finishedAt` is absent. With no `lastApply`, it reads "Not applied from Git yet".
8. **Status labels:** `active` reads "Active" (success), `not_applied` reads "Not applied" (neutral), and `retired` reads "Retired" (neutral). The mockup says "Available"; "Not applied" matches the tile and the API, and Thahsan agreed on #453. The table never lists a retired policy, but a shared link can open one, because `GET /policies/{key}` answers whatever the status. So the panel's heading carries the status chip, and a retired policy's rules don't read as in force.
9. **Absent fields:** with no `name`, the row and the panel's heading show the key, as the Overview's card does. The version cell reads "v14 · base v14", "v14" with no base version, "base v14" with no version, and "—" with neither.
10. **`policyOriginLabels` lives in `features/policies/constants/`,** with the same labels as AURO-39's `features/overview/constants/`. This lands first, and `develop` has no copy, so Policies is the only feature that needs it here. AURO-39, landing second, moves it to `shared/constants/`, as `console/CLAUDE.md` asks when a second feature needs it.
11. **Disabled actions are disabled `Button`s,** with no tag such as "later", as the sidebar's unbuilt items are.
12. **Evidence keeps its Section,** and changes only its View's columns and the Container's header: the subtitle "Proof for your auditors, privacy reviews and leadership." and a disabled "Generate privacy pack".

| Layer | Name | Owns | Error and denied |
|---|---|---|---|
| Page | `routes/policies.tsx` | The role guard, `?policy=` and its callbacks | N/A |
| Container | `PoliciesScreen` | The header, the tiles above the table, and the panel beside it | N/A |
| Section | `PolicyTilesSection` | `usePolicyCountsQuery` | Each number reads "—" while loading and after a failed first load, with no error, so the table still renders |
| Section | `PolicyListSection` | `usePoliciesListQuery` | Loading rows, then the empty state "No policies yet. They appear after the first apply from Git.", `LoadProblem` with the Problem's title, and the denied state on 403 |
| Section | `PolicyDetailSection` | `usePolicyQuery(key)` | Loading inside the panel, not-found on 404, otherwise `LoadProblem` inside the panel |
| View | `PolicyTiles`, `PolicyTable`, `PolicyDetail` | Rendering | N/A |

## Test strategy

- **Vitest, Views and Sections with Orval's MSW handlers:** each `(unit test)` scenario in the spec delta.
- **Playwright (`make e2e`):** a direct load of `/policies` and `/policies?policy=privacy-act-starter`, a bad `?policy=`, and `/evidence`'s columns. `smoke.spec.ts`'s live links gain Policies.
- **By hand, the "seeded policies" walkthrough scenario** on the local stack after `make db-reset`, with AURO-162 merged: Priya Nair (`priya.nair`, `auditor` in `config/keycloak/auro-realm.json`) sees the three seeded policies, their rules match `psql`, and the evidence pack downloads. Jordan, approver only, gets the denied state and no Policies item. The screen in light and dark beside the mockup, and a keyboard pass from a row through the panel and back.
- No locked tests: T1.

## Non-functional requirements

- **Performance:** three requests on load, one shared with the sidebar. N/A beyond that.
- **Security:** the API refuses an approver. The console hides the item, and enforces nothing.
- **Accessibility:** the panel is `DetailPanel`, so focus moves to its heading and back to the row. Chips carry text, not colour alone. Disabled buttons are out of the tab order.
- **Privacy:** N/A. Policies hold no personal information, and the URL holds only a key.

## Rollout and rollback

Console only, in the registry image. Rollback is reverting the final PR's squash commit. On UAT it arrives with the next frozen branch, with AURO-162, as Kasun said on 26 Nov.

## Observability

N/A. No server change.

## Risks

- **This lands before AURO-39.** The Fri 27 Nov, 10:00 cut-off agreed on #453 fired: Kishon said on 27 Nov that AURO-39 still waits on AURO-40, and to land first. So the delta modifies `develop`'s wording: four screens, `/` lands on `/decisions`, and Overview stays disabled. AURO-39's MODIFIED blocks replace the demo screens, the sidebar and unbuilt screens whole, and its `Sidebar.test.tsx` expects four live links and eleven disabled items, so AURO-39 carries Policies in both when it lands. Kishon is told.
- **"n shared" and "Shared · n" always read 0 today.** `internal/policy/build.go` refuses one rule in two active policies, so no ruleset the Authorizer loads has a shared rule (Thahsan, F1 on #449). The tile and chip are built, and show what the API says.
- **`console/e2e/direct-loads.spec.ts` is shared.** AURO-40 (Kasun) and AURO-41 (Piyal) both add to it. Whoever merges second resolves it, by adding tests, not rewriting them. Nothing else here overlaps their files. Evidence keeps `packStatusLabels` in `features/evidence/constants/`, where it is on `develop`; AURO-39 moves it.

## Stop and amend

- Any change to the contract or the generated client.
- Any change to the approvals or decisions screens beyond the moved import.

## I'm not sure about

Nothing open.

Settled by Thahsan on #453 (26 Nov): hide "n shared" at 0 and keep the "Shared · n" chip, F1 being his to settle; the contract's wording is meant, so a not-applied policy is an Auro default, and the `origin = 'auro_default'` guard is a follow-up under its own ticket; keep "Not applied" rather than "Available". On 27 Nov, approving: the key rule is enough. Nothing enforces it on a policy key, but only the Northwind seed writes `registry.policy` today, and the job that applies policies from Git should check it when it's planned.
