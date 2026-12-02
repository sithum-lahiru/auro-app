"""Requirement: The bot logs an update's ids, never identities or content.

Every line the bot logs for an update holds only event names, the notification
id, `delivered`, reasons and error kinds.

The capture starts before the bot is built, so its start-up and shutdown lines
count too. It holds the bot's records from INFO and libraries' from WARNING, as a
deployment logs them, and every JSON line on stdout (update_card_harness.Logs).
"""

from __future__ import annotations

import sys
from pathlib import Path
from typing import Any

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import update_card_harness as h  # noqa: E402

CANARIES = (
    "Jordan Blake",
    "Maya Chen",
    "Update a case",
    "canary-notify-193",
)


@pytest.mark.acceptance
def test_an_updates_canaries(capfd: Any) -> None:
    update = h.jordans_update()
    notification_id = update["notificationId"]
    with h.capturing_logs(capfd) as logs:
        with h.running_bot(notify_token="canary-notify-193", logs=logs) as bot:
            answered = bot.update_card(update)
            assert answered.status_code == 200, (
                f"posting Jordan's update: want 200, got {answered.status_code} {answered.text}"
            )
        lines = logs.lines()
        update_lines = logs.events("teams_bot.update_card")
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

    assert len(update_lines) == 1, (
        f"want one teams_bot.update_card line, got {len(update_lines)}:\n{everything}"
    )
    assert notification_id in update_lines[0].text.casefold(), (
        f"the teams_bot.update_card line doesn't hold the notification id: {update_lines[0].text}"
    )
