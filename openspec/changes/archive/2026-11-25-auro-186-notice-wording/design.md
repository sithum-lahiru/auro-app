# Design: AURO-186 warmer wording for the requester's Teams message

## Interfaces

None. `RequesterNotice` and `CardDelivery` are unchanged, and no TypeSpec or `.proto` file is touched.

## How it works

`notice()` in `notice_card.py` still builds two `RichTextBlock`s from the notice's fields, with the outcome as a bold run, read first. Only the words change:

| Case | First line, bold part first | Second line |
|---|---|---|
| Approved | **Jordan Blake approved** your “Update a case” request. | Ask Applicant helper to try again within 15 minutes. It hasn't done anything yet. |
| Denied | **Jordan Blake denied** your “Update a case” request. | Applicant helper didn't do it, and nothing has changed. |

- **The request is the person's.** "your … request", where it was the agent's.
- **The tool's name** goes in quotes, as the notice gives it, and is never lower-cased.
- **Missing names.** No approver name gives "An approver". No agent name gives "the agent", or "The agent" at the start of a sentence. No tool name, whether there is no resource or one with no name, gives "your request", with no quotes. The raw action, such as `call`, is never shown.
- **The countdown is as it was.** `_time_left` isn't touched, so a late message still says "within 4 minutes" or "within a minute".
- **A denied message never says "again".**

## Test strategy

T1, so there are no locked tests. `tests/test_notice_card.py` covers each row of the table, the missing names for both outcomes, a resource with no name, the tool's name kept as written, and the countdown. `make check` runs them.

AURO-163's locked `test_maya_is_approved` and `test_maya_is_denied` look for "Nothing has happened yet" and "Nothing was changed", so they fail once this lands. Nothing runs that suite again after AURO-163 merged, and a later change may alter what an earlier one locked (ADR-008). They aren't edited.

Walkthrough, on UAT after the release: Maya's approved and denied messages read as the table, and what her Teams banner shows is noted on AURO-186.

## Non-functional requirements

- **Performance:** N/A. The same two text blocks.
- **Security:** every value from the notice still goes in a `RichTextBlock` run, which renders no Markdown, so a display name can't format the card. The quotes are fixed characters around that run's value.
- **Accessibility:** the outcome stays the first, bold run, so a screen reader reads who decided and how first.
- **Privacy:** no new field is shown. The message holds no note and no argument, as before (ADR-022).

## Rollout and rollback

`release-0.3.0` is deployed and frozen. After the final PR merges, Thahsan cuts the next UAT version with this change, Kasun points `auro-uat` at it, and Thahsan deploys, before Kasun's acceptance reset on Fri 27 Nov. There's no migration and no setting.

Rollback is reverting the commit and releasing again. Only the words change back.

## Observability

Nothing new. The bot logs ids, never the message's text.

A card builder that raises would show within the hour. The bot catches it, answers 502, and logs `teams_bot.notify_requester_failed` with `error_kind` `teams`, so it reads like Teams failing when the fault is the card. The registry logs `approvals.tell_failed` and retries inside the window, and the walkthrough's one-hour query returns the unsent row.

## Risks

- **The words miss the acceptance runs.** If the release isn't on UAT before Fri 27 Nov, the walkthrough's quoted message won't match what Maya sees. The walkthrough changes in the same PR as the code, so the two always agree on a branch.
- **Someone runs AURO-163's locked suite by hand** and sees two failures. The test strategy above says why.
- **The banner.** The bot sends the card with nothing beside it, so Teams' notification may show no preview of the new words.

## I'm not sure about

Piyal had no open questions on the draft. These went to the reviewer on the plan PR, and Thahsan answered them on 25 Nov:

- **No locked test for the reworded scenarios.** "Maya is approved" and "Maya is denied" are locked scenarios, and T1 writes no locked tests. That's right: a later change may alter what an earlier one locked and can't edit those tests, locked suites aren't regression tests (ADR-008), and the unit tests carry the new words.
- **The no-name sentences.** The ticket gives the fallbacks, not the sentences. "An approver approved your request." and "The agent didn't do it, and nothing has changed." are the ones Thahsan had in mind.
- **The banner.** The card goes out with no text beside it. Noting what Maya's banner shows, in task 4.2, is enough here. If it shows no words, that's a follow-up ticket.
