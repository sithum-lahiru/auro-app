"""Requirement: The bot logs ids, never identities or content.

Every line the bot logs holds only event names, notification ids, the channel's
refs, verbs, statuses and error kinds.

The capture starts before the bot is built, so its start-up and shutdown lines
count too. It holds the bot's records from INFO and libraries' from WARNING, as a
deployment logs them, and every JSON line on stdout (teamsbot_harness.Logs).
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

CANARIES = (
    h.JORDAN_OID,
    "Jordan Blake",
    "Maya Chen",
    h.REASON,
    "canary-notify-29",
    "canary-bot-29",
)


@pytest.mark.acceptance
def test_the_canaries(capfd: Any) -> None:
    card = h.jordans_card()
    notification = card["notificationId"]
    with h.capturing_logs(capfd) as logs:
        with h.running_bot(
            notify_token="canary-notify-29", bot_token="canary-bot-29", logs=logs
        ) as bot:
            bot.registry.respond(200, h.approval_summary("approved", card))
            notified = bot.notify(card)
            assert notified.status_code == 200, (
                f"posting Jordan's card: want 200, got {notified.status_code} {notified.text}"
            )
            bot.signed_invoke(
                notification_id=notification,
                verb="approve",
                object_id=h.JORDAN_OID,
                activity_id="act-29",
                conversation_id="conv-29",
            )
            assert len(bot.registry.requests) == 1, (
                f"Jordan's approval didn't reach the registry stub:\n{bot.registry.describe()}"
            )
        lines = logs.lines()
        notify_lines = logs.events("teams_bot.notify")
        answer_lines = logs.events("teams_bot.answer")
        everything = logs.describe()

    leaks = [
        f"{canary!r} in [{line.source} {line.logger}] {line.text}"
        for line in lines
        for canary in CANARIES
        if canary.casefold() in line.text.casefold()
    ]
    assert not leaks, (
        "captured lines hold identities, content or tokens:\n" + "\n".join(leaks)
    )

    assert len(notify_lines) == 1, (
        f"want one teams_bot.notify line, got {len(notify_lines)}:\n{everything}"
    )
    assert notification in notify_lines[0].text.casefold(), (
        f"the teams_bot.notify line doesn't hold the notification id: {notify_lines[0].text}"
    )

    assert len(answer_lines) == 1, (
        f"want one teams_bot.answer line, got {len(answer_lines)}:\n{everything}"
    )
    for wanted in (notification, "act-29", "conv-29"):
        assert wanted in answer_lines[0].text.casefold(), (
            f"the teams_bot.answer line doesn't hold {wanted}: {answer_lines[0].text}"
        )
