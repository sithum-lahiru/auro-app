# Design: AURO-153 the Teams bot tries each of an approver's identities

## Interfaces

No TypeSpec or `.proto` change. `ApprovalCard.recipient` is already a list, and `CardDelivery` is unchanged.

## How it works

- `_object_id` becomes `_object_ids`: every identity in `recipient` whose issuer is the bot's, in the order the registry sent them. Issuers are still compared as strings.
- `_send` tries them in that order and stops at the first card Teams takes. When Teams can't reach one (`NotReachable`), it moves on. With none left, the answer is `delivered: false`, remembered as today.
- All tries share the one 8-second budget (`BUDGET_SECONDS`), so the answer still fits the registry's 10 seconds. A timeout or `TeamsUnavailable` on any try is a 502, as today, and the registry's retry starts again from the first.
- Every identity tried is a row on the approver's own principal, and a press is still checked by the registry (`ApproverFor`), which already matches any of them. So this widens where a card can land, not who can approve: a wrong row on Jordan's principal could already press as Jordan. `docs/DEPLOYMENT.md`'s check for swapped identities guards that.

This changes AURO-29's design, "Sending a card", steps 4 and 5, which take one identity.

## Test strategy

T1, so no locked tests. Four pytest cases in `tests/test_notify.py`, on the fake `Chat`, one per `(unit test)` scenario in the spec. The first runs for both of Teams' reasons, as the one-identity case already does, so narrowing the rule to "no such person" fails a test. The existing tests use one identity in the tenant and stay as they are. AURO-29's locked folder is run by hand, because CI no longer runs an archived change's suite. Its other files post to `/api/notify` too, and `test_teamsbot_logs.py` is what holds "the bot's log lines don't change". The Coolify file is left out: it needs `docker compose` and doesn't touch the bot's code. At this plan's base it gives 22 passed (Kasun, #391):

```bash
uv --directory python run --all-packages pytest -c pyproject.toml -m acceptance ../tests/acceptance/auro-29-teams-bot --ignore=../tests/acceptance/auro-29-teams-bot/test_deploy_flow_coolify.py
```

**Walkthrough on UAT,** after the final PR (tasks, group 3). It isn't a spec scenario, because it names a release and a seed state that AURO-154 removes. With the fix on UAT and the test identities still seeded, an approval is opened for Jordan. Pass: the card arrives in Jordan's Teams, his Approve is recorded as his, and the bot's `teams_bot.notify` line shows `delivered` true, where `release-0.2.0` answered false for the same card.

## Non-functional requirements

- **Performance:** one more chat open per unreachable identity, inside the same budget.
- **Security:** no new input is trusted. The identities come from the registry, over the private listener, behind its token.
- **Privacy:** no object ID is logged. The bot's log lines don't change.
- **Accessibility:** N/A.

## Rollout and rollback

A PR to `develop`, then DAE's deploy and its gateway restart, by Piyal. DAE's approvers hold one identity under the bot's issuer, added by hand, so nothing changes there.

UAT follows `docs/DEPLOYMENT.md`, "Releasing to UAT": the fix reaches a frozen branch by pull request, twin to `develop`'s (ADR-003), Kasun re-points `auro-uat` if the branch is new, the tech lead releases it with no reset, and whoever releases restarts the gateway, because the release recreates the Authorizer. That matters beside the gateway's gate on Mon 23 Nov.

The days, counting back from the Teams card's gate on Wed 25 Nov. Tue 24 Nov is Poya:

| Day | What | Needs |
|---|---|---|
| Fri 20 Nov | The plan PR, and task 0.2's check of UAT's rows | Kasun |
| Mon 23 Nov | The tier and the frozen branch (task 0.1), then the code and the final PR | The tech lead, then a reviewer |
| Wed 25 Nov, morning | The twin PR, the release, the gateway restart and the walkthrough | The tech lead and Kasun |

Rolling back is the runbook's "Rolling back", by the tech lead: pin `IMAGE_TAG` on `auro-uat` to the earlier build's `:<sha12>`, never `:0.2.0`, redeploy, and restart the gateway again. Jordan approves from `/approvals` meanwhile.

## Observability

The bot's log lines don't change. The walkthrough's `delivered` true and the card in Jordan's Teams are how we'd know within the hour.

## Risks

- **The diagnosis is inferred.** The bot logs `delivered` and never Teams' reason, so "no such person" comes from UAT's rows, not from a log. If the real ID isn't reachable either, this fix changes nothing → task 0.2 checks the rows first. Jordan's real ID took a card on DAE on 19 Nov, in the same tenant.
- **The fix isn't on UAT by the morning of Wed 25 Nov.** The gate then runs with Jordan approving in the console, as the tech lead decided on 17 Nov, and the fix follows after.
- **Two slow tries pass the budget.** Low: the answer is a 502 and the registry retries from 3 seconds, meeting the unknown ID first each time. How long Teams takes to say no isn't measured → the walkthrough notes how long the card took.

## I'm not sure about

Settled by Piyal on 20 Nov:

- The bot moves on after any `NotReachable`, the app not being installed included, not only "no such person". The simpler rule tries only the approver's own rows.
- No `tried` count on the notify line. The `teams-bot` spec's "The bot logs ids, never identities or content" lists what a line may hold, a count isn't on it, and changing that locked requirement isn't worth it for this fix.

Still open, all the tech lead's, who is away on 20 Nov:

- Whether T1 holds, since the requirement's other scenarios are AURO-29's locked ones. They aren't changed, and the new ones are unit tests.
- Which frozen branch takes the fix. The ticket names a new `hotfix-0.2.1`. The runbook's "Rolling back" also lets a fix go to `release-0.2.0` itself by PR, which needs no cut and no re-point.
- Who releases to UAT. The runbook says only the tech lead does. He let Kasun run UAT's deploy on 19 Nov, and Kasun offers the same here (#391).
