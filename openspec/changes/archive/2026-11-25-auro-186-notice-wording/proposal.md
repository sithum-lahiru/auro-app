Tier: T1

# AURO-186: Warmer wording for the requester's Teams message

Plane: AURO-186. Author: Piyal (`piyal`). Wording chosen by Thahsan, 25 Nov.

## Problem

AURO-163 tells the person an approval acted for, in Teams, once it's decided. On UAT on 25 Nov Maya's message read like a log line: "Jordan Blake approved Applicant helper's request: Update a case. Nothing has happened yet. Ask Applicant helper again within 15 minutes." It calls her request the agent's, and doesn't say what to ask. The denied message ends with a curt "Nothing was changed."

The walkthrough quotes the approved message in full, and Kasun resets UAT for acceptance on Fri 27 Nov, so the new words have to be on UAT before then.

Tier T1: one function in the bot, built after the decision and off the request path, with no contract or schema change. It isn't T0, because the `teams-bot` spec's scenarios "Maya is approved", "Maya is denied" and "no names" spell out the current words.

## Non-goals

- The agent's sentence "Auro Approvals will message you when it's decided." It comes from ExtMcp on the request path, so changing it is T2 and redoes AURO-163's task 4.2.
- The rule and pack names in the pending reason.
- Jordan's card.
- AURO-163's locked tests. They aren't edited (ADR-008).
- Text beside the card for Teams' notification banner. This change only looks at what the banner shows.
- The cue cards and the recording brief, which aren't in the repo. Thahsan gives them the new words.

## Blast radius

| Kind | Touched |
|---|---|
| Python | `python/teams-bot/src/auro_teams_bot/notice_card.py` and `tests/test_notice_card.py` |
| Specs | `teams-bot`: "The person who asked is told once", and the "deny" walkthrough scenario of "Maya hears in Teams that Jordan decided" |
| Docs | `demo/northwind/WALKTHROUGH.md`: the quoted message in "Pending, then approve", and the pass mark in "A deny" |
| Contracts, tables, endpoints, jobs, flags | None |

Clashes: AURO-40 (Kasun) plans to edit the walkthrough's Proof beat, the line before "A deny". Whoever lands second resolves it. AURO-123 (Kasun) runs the walkthrough and reads these words, so he hears before the cut (tasks.md, 0.2). No plan in flight touches the bot's code or the `teams-bot` spec.
