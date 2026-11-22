Tier: T1

# AURO-153: The Teams bot tries each of an approver's identities

Plane: AURO-153. Author: Piyal (`piyal`). Found by Kasun on AURO-123's task 4.3, 20 Nov.

## Problem

On UAT, an approval opened for Jordan reaches the Teams bot, the bot answers `delivered: false`, and no card arrives. The Teams card's gate is Wed 25 Nov. Until then Jordan approves from `/approvals`, so the demo's beats aren't blocked.

UAT's seed issuer is Entra's. So the seed's Keycloak block (`demo/northwind/seed.sql:32-40`) puts each person's fixed test ID under the Entra issuer, beside the real object ID from AURO-76's block. The registry sends every identity the approver holds, ordered by issuer then subject (`IdentitiesOf`, `internal/approvals/queries.sql:161-165`). The bot takes the first under its issuer (`_object_id`, `python/teams-bot/src/auro_teams_bot/notify.py:122`), Teams finds no such person, and nothing else is tried. DAE's seed issuer is Keycloak's, so it doesn't happen there.

Tier T1: one function and its caller in the bot, with no contract, schema or request-path change. `ApprovalCard` already carries a list of identities.

## Non-goals

- The seed. Keeping the test IDs from under an Entra issuer is AURO-154.
- The registry: the order of `recipient`, `ApproverFor`, or how a press is checked.
- Cutting a frozen branch and releasing to UAT, which are the tech lead's (ADR-003, and `docs/DEPLOYMENT.md`, "Releasing to UAT").
- Remembering which identity worked. The bot stores nothing (AURO-29, decision 4).

## Blast radius

| Kind | Touched |
|---|---|
| Python | `python/teams-bot/src/auro_teams_bot/notify.py` and `tests/test_notify.py` |
| Specs | `teams-bot`: "Each card reaches its approver once" |
| Contracts, tables, endpoints, jobs, flags | None |

Clashes: none in files. No plan in flight touches the bot's code, the notifier or the `teams-bot` spec. AURO-123 owns task 4.3, which this change's walkthrough re-runs.
