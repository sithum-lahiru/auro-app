"""Requirement: Only the registry's token sends a notice.

`POST /api/notify-requester` is served only on the private listener, and takes
only a bearer token whose SHA-256 matches AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256. A
body that isn't a RequesterNotice, or whose `status` is neither `approved` nor
`denied`, is 400. With the bot unconfigured, the route answers 404.
"""

from __future__ import annotations

import secrets
import sys
from pathlib import Path

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import notify_requester_harness as h  # noqa: E402


@pytest.mark.acceptance
def test_no_token_and_a_wrong_token() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        notice = h.mayas_notice()
        no_token = bot.notify_requester(notice, token=None)
        wrong_token = bot.notify_requester(
            notice, token=f"northwind-not-the-notify-token-{secrets.token_hex(8)}"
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
        response = bot.notify_requester(h.mayas_notice(), listener="public")

    assert response.status_code == 404, (
        f"{h.ROUTE} on the public listener with the right token: want 404, got {response.status_code} {response.text}"
    )
    assert chat.calls == [], f"the fake Teams was asked to send {chat.calls}"


@pytest.mark.acceptance
def test_not_a_notice() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        not_a_notice = bot.notify_requester({"noticeId": "not-a-uuid"})
        pending = bot.notify_requester(h.mayas_notice(status="pending"))

    assert not_a_notice.status_code == 400, (
        f'{{"noticeId": "not-a-uuid"}}: want 400, got {not_a_notice.status_code} {not_a_notice.text}'
    )
    assert pending.status_code == 400, (
        f"Maya's notice with status pending: want 400, got {pending.status_code} {pending.text}"
    )
    assert chat.calls == [], f"the fake Teams was asked to send {chat.calls}"


@pytest.mark.acceptance
def test_unconfigured() -> None:
    # "None of its own values": ENTRA_TENANT_ID isn't one of them, so the bot is
    # unconfigured with or without it, as AURO-29's "nothing set" has it.
    problems = []
    for label, environ in (
        ("none of the six values", {}),
        ("only ENTRA_TENANT_ID", {"ENTRA_TENANT_ID": h.TENANT}),
    ):
        with h.unconfigured_bot(environ) as (public, private):
            for name, client in (("public", public), ("private", private)):
                answered = client.post(h.ROUTE, json=h.mayas_notice())
                if answered.status_code != 404:
                    problems.append(
                        f"{label}, {name} listener: POST {h.ROUTE} answered {answered.status_code}, want 404"
                    )

    assert not problems, "\n".join(problems)
