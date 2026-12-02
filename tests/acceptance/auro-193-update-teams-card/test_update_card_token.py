"""Requirement: Only the registry's token updates a card.

`POST /api/update-card` is served only on the private listener, and takes only a
bearer token whose SHA-256 matches AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256. A body
that isn't a CardUpdate, whose `status` isn't approved, denied or expired, or
whose `refs` lack `conversation` or `activity`, is 400. With the bot
unconfigured, the route answers 404.
"""

from __future__ import annotations

import secrets
import sys
from pathlib import Path

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import update_card_harness as h  # noqa: E402


@pytest.mark.acceptance
def test_no_token_and_a_wrong_token() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        update = h.jordans_update()
        no_token = bot.update_card(update, token=None)
        wrong_token = bot.update_card(
            update, token=f"northwind-not-the-notify-token-{secrets.token_hex(8)}"
        )

    assert no_token.status_code == 401, (
        f"no Authorization header: want 401, got {no_token.status_code} {no_token.text}"
    )
    assert wrong_token.status_code == 401, (
        f"a token whose hash differs: want 401, got {wrong_token.status_code} {wrong_token.text}"
    )
    assert chat.asked() == [], f"the fake Teams was asked to change {chat.asked()}"


@pytest.mark.acceptance
def test_on_the_public_listener() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        response = bot.update_card(h.jordans_update(), listener="public")

    assert response.status_code == 404, (
        f"{h.ROUTE} on the public listener with the right token: want 404, got {response.status_code} {response.text}"
    )
    assert chat.asked() == [], f"the fake Teams was asked to change {chat.asked()}"


@pytest.mark.acceptance
def test_not_an_update() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        answers = [
            (
                '{"notificationId": "not-a-uuid"}',
                bot.update_card({"notificationId": "not-a-uuid"}),
            ),
            (
                "Jordan's update with status pending",
                bot.update_card(h.jordans_update(status="pending")),
            ),
            (
                'Jordan\'s update with refs {"conversation": "conv-29"}',
                bot.update_card(
                    h.jordans_update(refs={"conversation": h.CONVERSATION})
                ),
            ),
        ]

    problems = [
        f"{label}: want 400, got {answer.status_code} {answer.text}"
        for label, answer in answers
        if answer.status_code != 400
    ]
    assert not problems, "\n".join(problems)
    assert chat.asked() == [], f"the fake Teams was asked to change {chat.asked()}"


@pytest.mark.acceptance
def test_unconfigured() -> None:
    # "None of its own values": ENTRA_TENANT_ID isn't one of them, so the bot is
    # unconfigured with or without it, as AURO-29's "nothing set" has it. The
    # update carries a bearer token, so a 404 isn't a refused token.
    problems = []
    headers = {"Authorization": f"Bearer northwind-notify-{secrets.token_hex(16)}"}
    for label, environ in (
        ("none of the six values", {}),
        ("only ENTRA_TENANT_ID", {"ENTRA_TENANT_ID": h.TENANT}),
    ):
        with h.unconfigured_bot(environ) as (public, private):
            for name, client in (("public", public), ("private", private)):
                answered = client.post(
                    h.ROUTE, json=h.jordans_update(), headers=headers
                )
                if answered.status_code != 404:
                    problems.append(
                        f"{label}, {name} listener: POST {h.ROUTE} answered {answered.status_code}, want 404"
                    )

    assert not problems, "\n".join(problems)
