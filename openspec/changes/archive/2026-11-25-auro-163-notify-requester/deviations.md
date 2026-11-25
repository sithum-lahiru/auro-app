# Deviations: AURO-163 tell the requester when an approval is decided

## Group 2 went as two sub PRs

- **Severity:** Low
- **Plan:** design.md, decision 7, puts group 2 in one sub PR, `-Registry`, estimated at about 500 lines.
- **What happened:** with its unit tests, group 2 came to 639 changed lines, over the 600 cap. It went as two stacked sub PRs. `-Registry` has `Decide`, the notices and the notifier, tasks 2.1 and 2.2. `-Client` has the bot client's `Tell`, the registry's wiring and its README, tasks 2.3 and 2.4.
- **Effect:** the `approvals` check on the final PR names `-Client` too, beside the plan PR, `-Contract` and `-Registry`. It's a sub PR Thahsan writes, so ADR-008's exception for AURO-163 (#414) covers it. Nothing else changes.

## Thahsan built group 3

- **Severity:** Low
- **Plan:** task 0.3 gives group 3 to Piyal, and if he can't take it, to Thahsan as a sub PR of his own, `AURO-163/mthahzan/NotifyRequester-Bot`, logged here.
- **What happened:** on 25 Nov Thahsan asked for every sub PR to be built, so group 3 went as his own sub PR, stacked on `-Contract`.
- **Effect:** task 5.1's `approvals` check also names `-Bot`, and no sub PR in the change has an independent approval, which ADR-008's exception for AURO-163 (#414) allows. Piyal can still review it or take it over before it merges. Tasks 4.1 and 4.2, the tenant steps, stay his.

## The message's bold is a text run, not Markdown

- **Severity:** Low
- **Plan:** design.md, "The bot", writes the message as Markdown, with the outcome in `**bold**`, and its accessibility line says "plain text in one `TextBlock`".
- **What happened:** the card puts every value from the notice in `RichTextBlock` text runs, with the outcome as a run of weight `Bolder`, as `card.py` already does for every value on Jordan's card. Teams renders Markdown in a `TextBlock`, so a display name there could format the message or add a link. The message is two `RichTextBlock`s, not one block: the outcome sentence, then the follow-up. Joined, the words are design.md's exactly.
- **Effect:** none on what Maya reads, or on the locked tests, which strip Markdown before matching. A screen reader still reads the outcome first.

## `InsertNotice` checks the status and the person itself

- **Severity:** Low
- **Plan:** design.md's Interfaces write `InsertNotice` with a join on `p.type = 'person'` only.
- **What happened:** after #417's review, it also needs `p.status = 'active'` and `a.status IN ('approved', 'denied')`.
  - The status check holds the plan's stop-and-amend rule, "approved and denied only", in the query, not only in `Decide`, which already refuses every other status.
  - A person retired between the pending call and the decision isn't told, the same as `InsertPool`, which leaves retired people out of a pool.
  - `insert_notice_internal_test.go` covers each case.
- **Effect:** none in Demo 1. ExtMcp's sentence still goes in whenever a person is named. So a retired person, or an identity that resolves to something other than a person, is promised a message that never comes. That's a case of the over-promise design.md's "I'm not sure about" already accepts. A person retired after their notice is written, inside the 15 minutes, is still told. `DueNotices` doesn't read the person's status, and holding the notice back there would go against "The notifier tells the person while asking again still works". The spec delta now says "an active `person`", so the sync in task 5.3 carries the rule.

## `CardDelivery`'s field docs name a notice too

- **Severity:** Low
- **Plan:** design.md changes only `CardDelivery`'s model comment, to "a card or a notice".
- **What happened:** after #417's review, its two field comments changed too, from "the approver" and "the card" to "the person, approver or requester" and "what it sent". They flow into the console's generated TS models and into the Python models that `-Bot` reads.
- **Effect:** doc comments only. No field, type or required flag changed, so `v1` still only grows.

## The notifier logs a third `tick_failed` kind, `channel`

- **Severity:** Low
- **Plan:** design.md's notifier tick names two new `approvals.tick_failed` kinds, `notices` and `told`.
- **What happened:** after #418's second review, a Teller with no channel logs `channel` and sends nothing, so it can't be mistaken for a lock under `notices` (62cb356d). Task 2.4 and `cmd/registry/README.md` name it.
- **Effect:** none in practice. `teamsbot.Client`, the only Teller, always reports `teams`, so the kind would mean a bug in the code.

## A late notice counts its minutes from `retryExpiresAt`

- **Severity:** Low
- **Plan:** design.md's table, "The bot", writes "Ask Applicant helper again within 15 minutes", and its "I'm not sure about" keeps a relative time, counted from the decision.
- **What happened:** after #421's review, an approved notice counts the minutes left from its `retryExpiresAt`, rounded up, at most 15, with "a minute" for one. The registry retries a failed send until the window ends, so a notice can go out late. After eight failures, the ninth try goes 11m21s after the first, which is a tick or so after the decision, and "15 minutes" would overstate the 3m39s or so left. With no `retryExpiresAt`, which `Decide` never leaves an approve without today, it counts from `decidedAt` plus 15 minutes.
- **Effect:** none for a fresh notice, which still reads design.md's words exactly, so the locked tests are unchanged. A notice that goes out late says how long asking again still works. The card now reads the bot's clock as well as the notice. The teams-bot spec's "built only from the notice's fields" still holds, because it's a rule about content: nothing beyond the notice goes in.
