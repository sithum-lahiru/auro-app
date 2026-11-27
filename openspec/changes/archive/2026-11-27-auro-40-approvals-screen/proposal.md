Tier: T1

# AURO-40: the Approvals screen

Plane: AURO-40, "U-003 · Approvals screen: the mockup's layout, deciding inline". Author: Kasun (`kasun`). Due on `develop` by Thu 26 Nov. The tabs may follow on Fri 27 Nov, once AURO-162 serves them.

## Problem

The CEO's feedback on 24 Nov: Demo 1's Approvals screen should match screen 02 of the UI mockup (`Auro_UI_Mockups.html`). Approvals is the demo's approval beat. Today `/approvals` is a status select over a table of Requested, Who, Asked to, Rule and Expires or Decided, and each row's Approve and Deny open AURO-132's dialog. The mockup has tabs, a shorter table, and a panel beside it where the approver reads the request in context and decides there.

Tier T1, as the ticket sets it: console only. The only reads are operations already in the contract: the approvals list with AURO-161's `statuses`, and `GET /decisions/{id}`. It isn't T0, because it changes the `console` spec's Approvals inbox scenarios. None of them is locked: AURO-132 locked no tests, and AURO-64's locked `approvals_test.go` reads the API, not the screen.

## What changes

- **Tabs:** Waiting, with its count, Decided and All, in the page header. Waiting lists pending approvals, as today. Decided sends `statuses` for approved, denied, expired and cancelled, and All sends all five. The tab is `?tab=` in the URL, with Waiting, the default, left out. The status select goes, but only once AURO-162 serves `statuses`, because until then it's the only way to list an approved approval.
- **The Waiting count** is the length of the pending list's first page at `limit=200`, which is the page the Waiting tab shows, so it costs no extra request. With a `nextCursor` it reads "200+". It doesn't use the summary's `approvalsWaiting`, which approvers can't read.
- **The table:** Who (the actor, and "for" the person), Request (the action on its resource), Status (Needs approval, Approved, Denied, Expired or Cancelled, in text) and Waiting (how long since it was requested).
- **The panel:** selecting a row opens it beside the table, as on `/decisions`, with the selection as `?approval=<id>`. It shows the request and its status, when it expires, acting for, the action, the resource and the rule. For `admin` and `auditor` it adds the identity check, from the pending decision's `identification`. For a pending approval and a session with `admin` or `approver`, it has a note field, "Deny with reason" and Approve.
- **AURO-132's rules carry over to the panel:** a refusal keeps the note and shows the Problem's title, a 409 or 404 refreshes the list, a 401 shows the session-ended state, and an auditor gets no buttons. `DecideDialog` goes.
- **Shared with Overview:** the panel, its decide mutation and its identity query live in `shared/`, because AURO-39's Overview opens approvals in it and features never import each other (`console/CLAUDE.md`). The mutation keeps AURO-38's summary refresh, so a decision made on Overview updates the sidebar's count too.
- **Walkthrough:** steps 11 and 12 say to select the row and use Approve in its panel, not the dialog. Step 15 checks that Priya's panel has no note and no buttons, and the acceptance run's Proof beat reads "the Decided tab".

## Non-goals

- What the mockup shows but the API doesn't hold: the approver pool ("Approver"), "Model approved · Canada-hosted", and a decided approval's note.
- Two of the mockup's lines, which aren't true of Auro. The note is kept on the approval, not "recorded in the evidence log". And after expiry, a retry opens a new approval and nothing tells the agent (`authorizer-server`, "a waiting approval that has expired"), so the banner doesn't say "the action is denied and the agent is told why".
- "Entra ID" in the identity line, and "Approvers also get them in Teams" under the heading. Both name a vendor (ADR-009), and the second isn't true where no chat channel is set up.
- The identity check for approver-only sessions. `/decisions/{id}` refuses them, and putting it on `ApprovalSummary` is a contract change for its own ticket.
- The sidebar and the page header (AURO-38), and the handlers behind `statuses` (AURO-162).
- Restyling any primitive. They're taken as AURO-38 leaves them, as Thahsan asked on 25 Nov.
- A link from the panel to its decision. If one is added later, it names the screen "Audit trail".
- Removing the `Dialog` primitive, which nothing uses after this.

## Blast radius

| Kind | Touched |
|---|---|
| Approvals feature | `console/src/features/approvals/`: `ApprovalsScreen`, `ApprovalInboxSection`, `ApprovalTable`, `search-params.ts`, `use-approvals-list-query.ts`. New: `ApprovalTabsSection` and `ApprovalTabs`. Removed: `DecideDialog` and `ApprovalStatusFilter`. Moved to `shared/`: `use-decide-approval-mutation.ts`, `labels.ts`, `asked.ts` and `services/approval-types.ts` |
| Shared | `console/src/shared/`: new `components/domain/ApprovalPanel` (a Section) and `ApprovalPanelView`, `hooks/use-decide-approval-mutation.ts` (moved, with its `refresh`), new `hooks/use-identification-query.ts`, `constants/approval-labels.ts` and `utils/asked.ts` (moved), `services/approval-types.ts` (moved, so shared Views and constants take `ApprovalSummary` and `ApprovalStatus` without importing `shared/api`, which Biome refuses outside `services` and `hooks`), and Waiting's and the expiry line's formatting in `utils/format.ts` |
| Route | `console/src/routes/approvals.tsx`: `tab` and `approval` |
| Primitives | `console/src/shared/components/ui/`: new `Tabs`, `TabList`, `Tab` and `TabPanel`, on React Aria's, which the console already has. No existing primitive changes |
| Tests | Vitest for each "(unit test)" scenario, replacing the dialog's. `console/e2e/approvals.spec.ts` and `direct-loads.spec.ts`, whose pending approval's action becomes `call` |
| Docs | `demo/northwind/WALKTHROUGH.md`: steps 11, 12 and 15, and the acceptance run's Proof beat |
| Specs | `console`: "Approvals inbox" modified, and "The approval tabs", "The open approval follows the URL" and "The approval panel" added. Its Purpose is reworded by hand at archive (task 6.2). `console-primitives`: "The tabs are controlled and keyboard operable" added |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes with plans in flight:

- **AURO-38** (Kishon) restyles `Table`, `Chip`, `Card`, `Button` and `DetailPanel`, moves this screen's `h1` into a new `PageHeader`, and, in its task 2.3, adds `getGetSummaryQueryKey()` to the `refresh` in `use-decide-approval-mutation.ts`, so approve and deny update the sidebar's count. Thahsan's review of its plan (#416) asks that AURO-40's code start on top of AURO-38, take its primitives as they are, and keep that invalidation in whatever mutation the panel uses (design.md, Risks). Its task 3.2 also rewords the `console` spec's Purpose, so whoever archives second merges the two.
- **AURO-162** (Sabesan) serves `statuses`. Group 5, the tabs, merges only once that's on `develop`, and the final PR waits for it.
- **AURO-39** (Kishon) imports the panel from `shared/`.
- **AURO-158** (Kishon) rebuilds the seeded `approvals.approval` rows, which walkthrough steps 11, 12 and 15, the Proof beat and the by-hand check read, so those run after it lands. The scenarios use mocked rows.
- **AURO-163** (Thahsan) and #407 edit `WALKTHROUGH.md` near steps 11, 12 and 15 and the Proof beat. Whoever lands second resolves it.

## Capabilities

### Modified Capabilities

- `console`: the Approvals inbox gets the tabs, the mockup's table, and the panel where an approval is decided. AURO-132's dialog goes.
- `console-primitives`: a `Tabs` primitive.
