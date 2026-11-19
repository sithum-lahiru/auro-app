"""Requirement: The person who pressed sees what happened.

The bot answers each invoke according to the registry's answer, and leaves the card
in place whenever the answer wasn't recorded.

What a message says is read for design.md's words in "Taking an answer", step 5's
table: "this approval wasn't sent to you", and "your answer wasn't recorded".
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import teamsbot_harness as h  # noqa: E402


@pytest.mark.acceptance
def test_a_forwarded_card() -> None:
    card = h.jordans_card()
    with h.running_bot() as bot:
        bot.registry.respond(403, h.problem("not-an-approver", 403))
        response = bot.signed_invoke(
            notification_id=card["notificationId"],
            object_id=h.PRIYA_OID,
            name="Priya Nair",
        )
        received = bot.registry.requests

    answer = h.read_answer(response)
    assert len(received) == 1, (
        f"want the invoke posted to the registry stub, got:\n{bot.registry.describe()}"
    )
    assert not answer.replaces_card, f"want no card replaced, got {answer.describe()}"
    assert answer.is_message and "sent to you" in answer.text(), (
        f"want a message that the approval wasn't sent to you, got {answer.describe()}"
    )


@pytest.mark.acceptance
def test_already_decided_and_expired() -> None:
    card = h.jordans_card()
    cases = [
        ("already-decided", "act-29-decided", re.compile(r"already (?:been )?decided")),
        ("expired", "act-29-expired", re.compile(r"\bexpired\b")),
    ]
    problems = []
    with h.running_bot() as bot:
        for kind, activity_id, says in cases:
            bot.registry.respond(409, h.problem(kind, 409))
            answer = h.read_answer(
                bot.signed_invoke(
                    notification_id=card["notificationId"], activity_id=activity_id
                )
            )
            if not answer.replaces_card:
                problems.append(
                    f"409 {kind}: want the card replaced, got {answer.describe()}"
                )
                continue
            if not says.search(answer.text()):
                problems.append(
                    f"409 {kind}: the replacement card doesn't say so: {answer.describe()}"
                )
            if h.has_execute(answer.card):
                problems.append(
                    f"409 {kind}: the replacement card still has an Action.Execute: {answer.describe()}"
                )

    assert not problems, "\n".join(problems)


@pytest.mark.acceptance
def test_the_registry_is_down() -> None:
    # The second answer is a 200 that comes 8 seconds late, past the bot's 5. A bot
    # that waited for it would replace the card with Approved.
    card = h.jordans_card()
    cases = [
        ("500", 500, h.problem("internal", 500), 0.0, "act-29-500"),
        (
            "no answer within 5 seconds",
            200,
            h.approval_summary("approved", card),
            8.0,
            "act-29-slow",
        ),
    ]
    problems = []
    with h.running_bot() as bot:
        for label, status, body, delay, activity_id in cases:
            bot.registry.respond(status, body, delay=delay)
            answer = h.read_answer(
                bot.signed_invoke(
                    notification_id=card["notificationId"], activity_id=activity_id
                )
            )
            if answer.replaces_card:
                problems.append(
                    f"{label}: want no card replaced, got {answer.describe()}"
                )
            elif not answer.is_message or "recorded" not in answer.text():
                problems.append(
                    f"{label}: want a message that the answer wasn't recorded, got {answer.describe()}"
                )

    assert not problems, "\n".join(problems)
