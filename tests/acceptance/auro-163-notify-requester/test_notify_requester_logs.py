"""Requirement: The bot logs ids, never identities or content (modified).

Every line the bot logs holds only event names, notification and notice ids, the
channel's refs, verbs, statuses and error kinds.

"The canaries" is AURO-29's scenario, unchanged and already locked in
tests/acceptance/auro-29-teams-bot/test_teamsbot_logs.py, so only "a notice's
canaries" is here.

The capture starts before the bot is built, so its start-up and shutdown lines
count too. It holds the bot's records from INFO and libraries' from WARNING, as a
deployment logs them, and every JSON line on stdout (notify_requester_harness.Logs).
"""

from __future__ import annotations

import sys
from pathlib import Path
from typing import Any

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import notify_requester_harness as h  # noqa: E402

CANARIES = (
    h.MAYA_OID,
    "Maya Chen",
    "Jordan Blake",
    "Update a case",
    "canary-notify-163",
)


@pytest.mark.acceptance
def test_a_notices_canaries(capfd: Any) -> None:
    notice = h.mayas_notice()
    notice_id = notice["noticeId"]
    with h.capturing_logs(capfd) as logs:
        with h.running_bot(notify_token="canary-notify-163", logs=logs) as bot:
            answered = bot.notify_requester(notice)
            assert answered.status_code == 200, (
                f"posting Maya's notice: want 200, got {answered.status_code} {answered.text}"
            )
        lines = logs.lines()
        notice_lines = logs.events("teams_bot.notify_requester")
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

    assert len(notice_lines) == 1, (
        f"want one teams_bot.notify_requester line, got {len(notice_lines)}:\n{everything}"
    )
    assert notice_id in notice_lines[0].text.casefold(), (
        f"the teams_bot.notify_requester line doesn't hold the notice id: {notice_lines[0].text}"
    )
