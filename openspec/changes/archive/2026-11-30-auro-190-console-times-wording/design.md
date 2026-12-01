# Design: AURO-190 one format for times, and plainer request wording

See proposal.md for the why and the scope. The target is the UI prototype's screens 01 to 04.

## Decisions

1. **Times use no locale.** The helpers build their text from the `Date`'s local fields and a fixed list of month names ("Jan" to "Dec"), with a 24-hour clock and a two-digit hour. They don't use `Intl`, so every browser shows the same text, in its own time zone, as today. The expiry line keeps its words and rounding, "Expires in 23 hours", but takes its unit from a fixed list of names too ("minute", "hour" and "day", with "s" past one). Today a French browser shows "Expires in 23 heures" (Piyal, S1 on #473). After this, nothing in `format.ts` uses `Intl`.

   | Helper | Gives | Used for |
   |---|---|---|
   | `formatTime(iso, now?)` | "24 Nov, 10:39", or "24 Nov 2025, 10:39" outside the current year | Panel rows, titles, Recorded, earlier records, the newest pack's "created", a policy's apply |
   | `formatRecent(iso, now?)` | "10:39" today, otherwise `formatTime` | Recent decisions' and Audit trail's Time, as the prototype's screens 01 and 03 show it |
   | `formatSpan(from, to)` | "<1 min", "9 min", "3 hr", "1 day", "2 days" | Waiting, and the Overview tile's "oldest" |
   | `formatDate(isoDate)` | "1 Nov 2026", in UTC as today | Evidence's period, as the prototype's screen 07 writes it |
   | `formatExpiresIn(iso, now?)` | "Expires in 23 hours", "Expires in 1 minute", as today | The panel's and the banner's expiry |

   A span counts whole 24-hour days and rounds down, as `formatWaited` does today, so 90 minutes is "1 hr". A span that ends before it starts, from clock skew, reads "<1 min". Hours read "hr" and days "day" or "days", which is what en-US's short units give today, so an en-US viewer sees no change. The prototype only shows minutes. `recent-time.ts`, `formatWaited` and `waitingAge` go.

   The ticket's "yesterday" goes too. After decision 4, every age the console shows is a span, and nothing says how long ago something happened, so no helper writes it.
2. **Times in a table cell are in the mono font,** as the prototype's are: Time on Recent decisions and Audit trail, and Waiting. Time on Audit trail and Recent decisions moves into a `<time>`, which does AURO-191's `<time>` item for those two columns. The tile's age goes mono too, as its "+25%" already is. Times inside a sentence or a panel row keep the body font. Each `<time>` has the ISO in `dateTime`, and a recent time has the full timestamp as its title, so today's rows still give their date.
3. **A request reads as an order** (`askedLabel`):
   - A call to a resource with a name reads as that name: "Update a case". The prototype's own requests are written this way ("Create application"), and the seed's tools are named as verbs ("Search cases", "Send a case file").
   - A call to a resource with no name keeps "Call" and the id.
   - Other actions take Did what's verb and preposition (`actionPrepositions`): "Write to Case system", "Export Tenant arrears", "Read Applicant files".
   - The banner's title is a new `askedSentence`: the actor, "wants to", then the request, giving "Applicant helper wants to update a case". The request's first letter is lowered only when its second letter is lower case, so a tool named "SMS the tenant" gives "wants to SMS the tenant", not "sMS" (Piyal, #473).
   - The banner's second line drops "Asked by …", because the title names the actor now: "Acting for Maya Chen. Expires in 23 hours.", or "Expires in 23 hours." when no one is acted for. The prototype's line starts the same way, "Acting for D. Patel" (Piyal, #473). Its Review button doesn't change.
4. **Waiting is how long the approval waited,** on every tab, from `requestedAt` to:

   | Status | End | Reads |
   |---|---|---|
   | pending | now | "9 min" |
   | approved, denied | `decidedAt` | "10 min" |
   | expired | `expiresAt`, because `ExpireDue` (`internal/approvals/queries.sql:82`) sets only the status | "1 day" |
   | cancelled, or no end | none | "—" |

   The title gives both times, "Asked 24 Nov, 10:39 · decided 24 Nov, 10:41", or "· expired …". A pending row's title gives only when it was asked. This is the one planned difference from the prototype, whose decided rows read "yesterday" (Thahsan, 30 Nov).
5. **The panel keeps the prototype's Action and Resource rows.** A call puts its resource in Action, as the prototype's "case.write · update_decision" does: "Call · Update a case", with no Resource row. Other actions keep both: Action "Write", Resource "Case system". The prototype's Resource for a call, "Case system", needs the tool's system on `ResourceRef`, which is a contract change for another ticket.
6. **The Policies tiles' labels are one string,** "Active · 2 Auro defaults, 1 custom" and "Rules in use · 6 shared", so a screen reader reads them as the prototype writes them. With no counts, or no shared rules, the label is "Active" or "Rules in use" alone. The not-applied tile's label is the prototype's "Defaults not applied". Its count stays the tile's number, with no " · " detail, as screen 04 draws it. The label is true once AURO-188 counts only Auro defaults, and it's true today too, since nothing writes a custom `not_applied` policy (Sabesan, 30 Nov). The status chip in the table and the panel keeps "Not applied", because a custom policy that isn't applied is still not applied, and AURO-188 keeps it too.
7. **The decision panel reads `approvalStatusLabels`** from `shared/constants/approval-labels.ts`, and its own map goes.

## Interfaces

None in the contract. No TypeSpec or `.proto` changes. The shared helpers that screens call:

```ts
// console/src/shared/utils/format.ts
export function formatTime(iso: string, now?: Date): string;
export function formatRecent(iso: string, now?: Date): string;
export function formatSpan(fromIso: string, toIso?: string, now?: number): string; // with no toIso, up to now
export function formatDate(isoDate: string): string;
export function formatExpiresIn(iso: string, now?: number): string; // as today, with fixed unit names

// console/src/shared/utils/asked.ts
export function askedLabel(approval: ApprovalSummary): string;
export function askedSentence(approval: ApprovalSummary): string;
```

## Test strategy

No locked tests, as for T1.

- **Vitest** for each "(unit test)" scenario in the delta. `format.test.ts` uses fixed clocks in the suite's `America/Los_Angeles`, including the turn of a year. It runs the helpers again with `Intl` stubbed to en-GB, to en-US and to fr, before the module loads, and expects the same text each time.
- **Playwright** (`make e2e`): `approvals.spec.ts` and `direct-loads.spec.ts` find the panel by the request's new name.
- **By hand,** before the final PR, on `make up` after `make db-reset`, beside the prototype's screens 01 to 04, in light and dark: Overview, Approvals' Waiting and Decided tabs, Audit trail and Policies. Then once more with Chrome's language set to English (United Kingdom): Waiting still reads "min", and Recent decisions' times have two-digit hours.

## Non-functional requirements

- **Accessibility:** times are `<time>` elements with the full timestamp as the title. The tiles' labels read as one phrase. Status stays text, not colour alone.
- **Performance, security:** N/A. Formatting only.
- **Privacy:** no change. The same metadata, and nothing logged (ADR-022).

## Rollout and rollback

It ships in the console image with the next release from `develop`, and reaches UAT in Thahsan's cut before the 8 Dec demo. No flag, data or config. Rollback is a revert of the squash commit.

**If it's wrong, how we'd know within an hour.** After the next deploy, open `/approvals?tab=decided` as Maya. Pass: each approved or denied row's Waiting equals the gap between the two times in its title, so none counts on to today. This holds on any stack, whatever the rules' expiry. On a freshly seeded one, each reads "10 min". A failure is a revert.

## Observability

N/A, console only.

## Risks

- **AURO-189** (Piyal) edits the same three table views. This plan changes their cells, and AURO-189 their columns, so a merge should be small. Whoever lands second resolves it.
- **A call reads as its tool's name.** That reads well only when a tool is named as a verb, as the seed's are.
- **AURO-191 waits on this change** and on AURO-189. A slip past 3 Dec holds it up, and it's due on 4 Dec.

## Stop and amend

- Any change to `api/`, to Go, or to `ResourceRef`.
- A new npm dependency.
- A change to a primitive in `shared/components/ui/`, which AURO-189 owns this week.
- Changing the Overview tiles' words, beyond the age's form.

## I'm not sure about

- **The AURO-189 clash.** Both change `ApprovalTable`, `DecisionTable` and `RecentDecisions` this week, and AURO-189 drops the wrapper around Recent decisions' result chip, next to the time cell this plan changes. Both are due on 3 Dec, so the order isn't known yet.
- **Tool names as verbs.** A call reads as the tool's name. A client's tool named as a noun, such as "Case updater", would read "Case updater" in the table and "wants to case updater" in the banner.
- **Test churn.** About 20 test lines find the panel by "Call update_case", and the fixtures' tool takes the seed's name, "Update a case". Each line is small, but the change touches many test files.
