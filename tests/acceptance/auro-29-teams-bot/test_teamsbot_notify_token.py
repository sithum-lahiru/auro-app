"""Requirement: Only the registry's token sends a card.

`POST /api/notify` is served only on the private listener, and takes only a bearer
token whose SHA-256 matches AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256.
"""

from __future__ import annotations

import secrets
import sys
from pathlib import Path

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import teamsbot_harness as h  # noqa: E402


@pytest.mark.acceptance
def test_no_token_and_a_wrong_token() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        card = h.jordans_card()
        no_token = bot.notify(card, token=None)
        wrong_token = bot.notify(
            card, token=f"northwind-not-the-notify-token-{secrets.token_hex(8)}"
        )

    assert no_token.status_code == 401, (
        f"no Authorization header: want 401, got {no_token.status_code} {no_token.text}"
    )
    assert wrong_token.status_code == 401, (
        f"a token whose hash differs: want 401, got {wrong_token.status_code} {wrong_token.text}"
    )
    assert chat.calls == [], f"the fake Teams was asked to send {chat.calls}"


@pytest.mark.acceptance
def test_on_the_public_listener() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        response = bot.notify(h.jordans_card(), listener="public")

    assert response.status_code == 404, (
        f"/api/notify on the public listener with the right token: want 404, got {response.status_code} {response.text}"
    )
    assert chat.calls == [], f"the fake Teams was asked to send {chat.calls}"


@pytest.mark.acceptance
def test_not_a_card() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        response = bot.notify({"notificationId": "not-a-uuid"})

    assert response.status_code == 400, (
        f"want 400, got {response.status_code} {response.text}"
    )
    assert chat.calls == [], f"the fake Teams was asked to send {chat.calls}"
