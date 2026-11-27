# Design: AURO-41 the Audit trail screen

The mockup is `Auro_UI_Mockups.html`, linked from AURO-38 on Plane as "UI". Its screen 03 is the reference.

## Interfaces

No contract change. One new search param on `/decisions`:

| Param | Values | Default | Sent to the API as |
|---|---|---|---|
| `range` | `1h`, `24h`, `7d`, `30d` | `30d`, kept out of the URL | `from`, and nothing for `30d` |

## Decisions

1. **The range is a fixed word in the URL, never a date.** A shared link with `range=24h` means the last 24 hours when it's opened, which is what "the same view" means for a log that keeps growing. It's also a fixed value, as `console/CLAUDE.md` asks of anything the app writes to the URL.
2. **The default is 30 days.** That's the API's own default and today's list, so a link with no `range` shows what it shows now, and the walkthrough's Proof beat still finds the seeded week. The mockup draws 24 h as chosen.
3. **`from` comes from one clock reading, retaken on focus.** The list Section reads the clock when it mounts, when the range changes, and when TanStack's focus listener (`focusManager.subscribe`) gets `true`, as AURO-39's decision 1 does. It rounds the reading down to the minute and sends `from` as that time less the range. `to` is never sent, so the API ends the range at its own clock. Without the reading on focus, 1 h picked at 09:00 and revisited at 12:00 would list 08:00 to 12:00 under "1 h". A focus in the same minute keeps the key and refetches as now. A later minute is a new key, so the list starts again at page one and the pages Load more added go, and `placeholderData: keepPreviousData` keeps the old rows on screen until the new ones arrive. Every page of one list keeps the same `from`. For 30 days it sends no `from`, as today, and the API slides that window itself.
4. **A new `SegmentedControl` primitive** draws the four ranges as the mockup does. It's a controlled group with one option chosen, on React Aria's `RadioGroup`, where an arrow key chooses the next option, in `shared/components/ui/`. A `ToggleButtonGroup` only moves focus on an arrow, so it isn't the part. The two filters stay `Select`s.
5. **The table's columns** are Time, Who, Did what, Entry point, Rule and Result. Source becomes Entry point and moves after Did what, as the mockup has it. Rule stays, though the mockup's table has none: the spec's "Scene 5's list" and the walkthrough read the rule key from the list.
6. **The header** gets the line "Every decision from the gateway, live hooks and activity checks, in one place.", and Export to SIEM as a disabled secondary `Button` in `PageHeader`'s actions.
7. **The detail panel** takes the mockup's shape:

   | Row | Shows | From |
   |---|---|---|
   | Title | "Decision" and the id's last eight characters, split as the mockup's "7f3a·91c2", with the result chip under it | `id`, `kind`, `result` |
   | Request | Who, acting for whom, and what they did, as the table words it | `actor`, `onBehalfOf`, `didWhat` |
   | Identity checked | How Auro knew who it was | `identification` |
   | Rule matched | The key, the description in quotes, the policy and its version. "No rule matched" for a decision with no rule, such as a failure deny | `rule`, `policy` |
   | Answer | The result in text and the reason | `result`, `reason` |
   | Recorded | The time, the hash shortened to its first and last four characters, and "chained to the previous record" with a `prevHash` | `at`, `hash`, `prevHash` |

   The title takes the last eight characters because the first eight don't tell decisions apart: an id is a UUIDv7, whose first eight are the top of its timestamp and change about once a minute, and every seeded id starts `5eed0e00`. The last eight are random in a v7 and the row's number in the seed.

   Entry point moves into the Request row's line. Approval, Expires, Decided and Earlier records stay below, unchanged.
8. **With no hash, Recorded shows the time alone.** That's every row today.

## Test strategy

T1, so there are no locked tests. Vitest covers each "(unit test)" scenario: `search-params` for `range`, the list Section's `from` with a fixed clock, across a second page and after a focus hours later, its empty state for each range, the filters and header, the detail View's five rows with and without a hash, a `prevHash` and a rule, two ids that share their first eight characters, and the primitive. Playwright adds a direct load of `/decisions?range=24h&result=deny`. `make check` and `make e2e` run them.

AURO-64's locked suite reads the API, not the console, so it's untouched. By hand: the screen in light and dark beside the mockup, and a keyboard pass through the range, the filters, a row and the panel.

## Non-functional requirements

- **Performance:** a shorter range asks for fewer rows than today. No new request.
- **Security:** N/A. The console still only hides, and the API still refuses (ADR-017).
- **Accessibility:** the range is one named group with one option chosen, reached and changed by keyboard, and the chosen one isn't marked by colour alone. The panel's rows stay a description list.
- **Privacy:** no new field leaves the API. The URL gains a fixed word, never a name or a date.

## Rollout and rollback

Console only, embedded in the registry image. It reaches UAT in whichever cut Thahsan picks it into. Rollback is reverting the commit. A link with `range` then falls back to no range, because the route drops what it doesn't know.

## Observability

Console only, so nothing new is logged, and `api.request` keeps the query string out on purpose (ADR-017), so it holds no `from`. The check within the hour is by hand, after the UAT cut: pick 1 h and then 24 h on `/decisions`, and see that the oldest row on screen is inside the range and the run's rows are there. The browser's network panel shows the `from` that was sent.

## Risks

- **One day.** The plan PR, the build and the final PR are all due Fri 27 Nov, the same day as AURO-186's UAT check.
- **Two stacks edit the same files.** AURO-39 and AURO-40 touch the two Views' imports and `direct-loads.spec.ts`. A conflict there is small, but it lands on the last day.
- **Size.** The primitive, the panel and the tests may pass 600 lines. `tasks.md` splits it in two for that case.

## I'm not sure about

Piyal had no open questions on the draft. These are the places where the mockup, the ticket and today's screen disagree. Thahsan agreed with each on the plan PR (#448):

- **The default range.** The mockup draws 24 h as chosen. This plan keeps 30 days, today's list, so the walkthrough's Proof beat still reads the seeded week (decision 2).
- **The Rule column.** The mockup's table has none. This plan keeps it, because "Scene 5's list" and the walkthrough read the rule key from the list (decision 5).
- **The hash chain.** The ticket says the hash and previous hash are already in the API. The fields are, but nothing writes them yet and the seed has none, so Recorded shows only the time on every row in Demo 1 (decision 8).
- **A new primitive.** `SegmentedControl` is new shared UI with its own requirement. A third `Select` would be less work and wouldn't match the mockup (decision 4). Thahsan: build it, on React Aria's `RadioGroup`.
