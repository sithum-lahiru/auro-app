"""Requirement: An invoke the bot can't trust decides nothing.

The bot calls the registry only for an invoke whose token has the Bot Framework's
issuer, the bot's client id as its audience and a signature by a published key,
whose serviceUrl matches the token's claim, whose channel is msteams and whose
tenant is the bot's.

Each test ends with a control: the same invoke, signed properly, does reach the
registry stub. Without it, a bot that refused everything would pass.
"""

from __future__ import annotations

import sys
from pathlib import Path
from typing import Any

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import teamsbot_harness as h  # noqa: E402


def _control(bot: h.Bot, notification: str) -> None:
    before = len(bot.registry.requests)
    response = bot.signed_invoke(notification_id=notification)
    after = len(bot.registry.requests)
    assert after == before + 1, (
        "control: a properly signed invoke from msteams in northwind-tenant didn't reach the registry stub, "
        f"so the refusals above prove nothing. Answer: {h.read_answer(response).describe()}"
    )


@pytest.mark.acceptance
def test_a_forged_invoke() -> None:
    card = h.jordans_card()
    notification = card["notificationId"]
    with h.running_bot() as bot:
        bot.registry.respond(200, h.approval_summary("approved", card))
        activity = bot.activity(notification_id=notification)
        attempts: dict[str, str | None] = {
            "no token": None,
            "a key the validator doesn't hold": bot.keys.token(key=h.stranger_key()),
            "a valid signature and another audience": bot.keys.token(
                audience=h.OTHER_AUDIENCE
            ),
            "another issuer": bot.keys.token(issuer="https://sts.fabrikam.test/"),
            "Entra's token for northwind-tenant to the Agent 365 platform's app": bot.keys.agent_365_token(),
            "a serviceurl claim that differs from the activity's serviceUrl": bot.keys.token(
                service_url=f"{bot.keys.base_url}/smba/fabrikam/"
            ),
        }
        answers = {
            name: bot.invoke(activity, token=token) for name, token in attempts.items()
        }
        received = bot.registry.requests
        _control(bot, notification)

    wrong = [
        f"{name}: {h.read_answer(r).describe()}"
        for name, r in answers.items()
        if r.status_code != 401
    ]
    assert not wrong, "want 401 for each, got:\n" + "\n".join(wrong)
    assert received == [], "the registry stub received:\n" + "\n".join(
        f"{r.method} {r.path}" for r in received
    )


@pytest.mark.acceptance
def test_the_wrong_channel_or_tenant(capfd: Any) -> None:
    card = h.jordans_card()
    notification = card["notificationId"]
    cases = [
        ("channel webchat", {"channel": "webchat"}, ("channel", "msteams")),
        ("tenant fabrikam-tenant", {"tenant": "fabrikam-tenant"}, ("tenant",)),
    ]
    problems = []
    with h.capturing_logs(capfd) as logs, h.running_bot(logs=logs) as bot:
        bot.registry.respond(200, h.approval_summary("approved", card))
        for label, changes, words in cases:
            logs.clear()
            before = len(bot.registry.requests)
            response = bot.signed_invoke(notification_id=notification, **changes)
            if len(bot.registry.requests) != before:
                problems.append(f"{label}: reached the registry stub")
            refused = logs.events("teams_bot.invoke_refused")
            if len(refused) != 1:
                problems.append(
                    f"{label}: want one teams_bot.invoke_refused line, got {len(refused)}. "
                    f"Answer: {h.read_answer(response).describe()}\nLines:\n{logs.describe()}"
                )
            else:
                # design.md's Observability table gives the line a `check` field. A
                # line without one is read whole.
                line = refused[0]
                named = str(line.fields.get("check", line.text)).casefold()
                if not any(word in named for word in words):
                    problems.append(
                        f"{label}: the teams_bot.invoke_refused line doesn't name the check: {line.text}"
                    )
        _control(bot, notification)

    assert not problems, "\n".join(problems)


@pytest.mark.acceptance
def test_not_an_action_the_bot_sent() -> None:
    card = h.jordans_card()
    notification = card["notificationId"]
    cases: list[tuple[str, dict[str, Any]]] = [
        ("verb delete", {"notification_id": notification, "verb": "delete"}),
        ("notificationId not-a-uuid", {"notification_id": "not-a-uuid"}),
        ("no from.aadObjectId", {"notification_id": notification, "object_id": None}),
    ]
    reached = []
    with h.running_bot() as bot:
        bot.registry.respond(200, h.approval_summary("approved", card))
        for label, changes in cases:
            before = len(bot.registry.requests)
            response = bot.signed_invoke(**changes)
            if len(bot.registry.requests) != before:
                reached.append(f"{label}: {h.read_answer(response).describe()}")
        _control(bot, notification)

    assert not reached, "these reached the registry stub:\n" + "\n".join(reached)


@pytest.mark.acceptance
def test_the_sdks_switch_in_the_environment_turns_no_check_off() -> None:
    """Not a scenario: the requirement, with DANGEROUSLY_ALLOW_UNAUTHENTICATED_REQUESTS
    in the environment. The SDK turns every check off for it, and the bot passes
    dangerously_allow_unauthenticated_requests=False itself, which wins
    (deviations.md, task 0.3's answers)."""
    card = h.jordans_card()
    notification = card["notificationId"]
    with h.running_bot(
        environ={"DANGEROUSLY_ALLOW_UNAUTHENTICATED_REQUESTS": "true"}
    ) as bot:
        bot.registry.respond(200, h.approval_summary("approved", card))
        activity = bot.activity(notification_id=notification)
        no_token = bot.invoke(activity, token=None)
        stranger = bot.invoke(activity, token=bot.keys.token(key=h.stranger_key()))
        received = bot.registry.requests

    assert no_token.status_code == 401, (
        f"no token: want 401, got {h.read_answer(no_token).describe()}"
    )
    assert stranger.status_code == 401, (
        f"a key it doesn't hold: want 401, got {h.read_answer(stranger).describe()}"
    )
    assert received == [], "the registry stub received:\n" + "\n".join(
        f"{r.method} {r.path}" for r in received
    )
