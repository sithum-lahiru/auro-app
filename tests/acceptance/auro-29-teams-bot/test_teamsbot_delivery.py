"""Requirement: Each card reaches its approver once.

The bot sends one Adaptive Card to the one-to-one chat of the recipient's identity
in its tenant, and answers 200 with a CardDelivery. It answers a repeated
notificationId with its first answer and sends nothing, `delivered` false when it
can't reach the approver, and 502 when Teams fails in a way worth retrying.
"""

from __future__ import annotations

import sys
from pathlib import Path

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import teamsbot_harness as h  # noqa: E402

UNDELIVERED = {"delivered": False, "refs": {}}


@pytest.mark.acceptance
def test_jordans_card() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        response = bot.notify(h.jordans_card())

    calls = chat.calls
    assert len(calls) == 1, (
        f"want the fake Teams asked once, got {len(calls)} calls: {calls}"
    )
    assert calls[0].object_id == h.JORDAN_OID, (
        f"the card went to {calls[0].object_id!r}, want {h.JORDAN_OID!r}"
    )

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    body = response.json()
    assert body.get("delivered") is True, f"want delivered true, got {body}"
    refs = body.get("refs")
    assert isinstance(refs, dict), f"want refs, got {body}"
    assert refs.get("conversation") == h.FAKE_CONVERSATION, f"refs.conversation: {refs}"
    assert refs.get("activity") == h.FAKE_ACTIVITY, f"refs.activity: {refs}"


@pytest.mark.acceptance
def test_sent_twice() -> None:
    chat = h.FakeChat()
    card = h.jordans_card()
    with h.running_bot(chat=chat) as bot:
        first = bot.notify(card)
        second = bot.notify(card)

    assert first.status_code == 200, (
        f"first: want 200, got {first.status_code} {first.text}"
    )
    assert second.status_code == 200, (
        f"second: want 200, got {second.status_code} {second.text}"
    )
    assert first.json() == second.json(), (
        f"want the same body, got {first.text} then {second.text}"
    )
    assert len(chat.calls) == 1, (
        f"want the fake Teams asked once, got {len(chat.calls)} calls"
    )


@pytest.mark.acceptance
def test_no_identity_in_this_tenant() -> None:
    chat = h.FakeChat()
    card = h.jordans_card(
        recipient=[{"issuer": h.KEYCLOAK_ISSUER, "subject": h.JORDAN_KEYCLOAK_SUBJECT}]
    )
    with h.running_bot(chat=chat) as bot:
        response = bot.notify(card)

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    assert response.json() == UNDELIVERED, f"want {UNDELIVERED}, got {response.text}"
    assert chat.calls == [], f"the fake Teams was asked to send {chat.calls}"


@pytest.mark.acceptance
def test_the_app_isnt_installed_for_the_approver() -> None:
    chat = h.FakeChat(h.not_reachable("not-installed"))
    with h.running_bot(chat=chat) as bot:
        response = bot.notify(h.jordans_card())

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    assert response.json() == UNDELIVERED, f"want {UNDELIVERED}, got {response.text}"


@pytest.mark.acceptance
def test_teams_fails() -> None:
    # "Raises a timeout": chat.py's TeamsUnavailable is how a Chat says Teams timed
    # out, throttled or answered 5xx (design.md, "Teams, behind a protocol").
    chat = h.FakeChat(h.teams_unavailable())
    card = h.jordans_card()
    with h.running_bot(chat=chat) as bot:
        first = bot.notify(card)
        second = bot.notify(card)

    assert first.status_code == 502, (
        f"while Teams fails: want 502, got {first.status_code} {first.text}"
    )
    assert second.status_code == 200, (
        f"once Teams works: want 200, got {second.status_code} {second.text}"
    )
    assert second.json().get("delivered") is True, (
        f"once Teams works: want delivered true, got {second.text}"
    )
