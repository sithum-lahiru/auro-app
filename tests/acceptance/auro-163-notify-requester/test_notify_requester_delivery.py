"""Requirement: The person who asked is told once.

The bot sends one Adaptive Card 1.5, with no actions, to the one-to-one chat of
the recipient's identity in its tenant, built only from the notice's fields and
holding no note or argument. It answers 200 with a CardDelivery, a repeated
noticeId with its first answer and no send, `delivered` false when it can't
reach the person, and 502 when Teams fails in a way worth retrying.

"No names" is marked "(unit test)", so it isn't locked here.
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import notify_requester_harness as h  # noqa: E402

UNDELIVERED = {"delivered": False, "refs": {}}


def _the_one_card(chat: h.FakeChat) -> tuple[h.SendCall, dict, str]:
    """The one card the fake Teams was asked to send, as an Adaptive Card and as
    text a person reads."""
    calls = chat.calls
    assert len(calls) == 1, (
        f"want the fake Teams asked once, got {len(calls)} calls: {calls}"
    )
    adaptive = h.adaptive_card(calls[0].card)
    shown = json.dumps(adaptive, indent=2, default=str)
    assert isinstance(adaptive, dict), f"the card isn't a JSON object: {shown}"
    return calls[0], adaptive, h.card_text(adaptive)


@pytest.mark.acceptance
def test_maya_is_approved() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        response = bot.notify_requester(h.mayas_notice())

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    call, adaptive, text = _the_one_card(chat)
    shown = json.dumps(adaptive, indent=2, default=str)
    assert call.object_id == h.MAYA_OID, (
        f"the card went to {call.object_id!r}, want {h.MAYA_OID!r}"
    )
    assert adaptive.get("type") == "AdaptiveCard", (
        f"want an AdaptiveCard, got:\n{shown}"
    )
    assert adaptive.get("version") == "1.5", (
        f"want version 1.5, got {adaptive.get('version')!r}"
    )
    actions = h.actions_in(adaptive)
    assert not actions and not adaptive.get("actions"), (
        f"want no actions, got:\n{json.dumps(actions or adaptive.get('actions'), indent=2)}"
    )
    for wanted in (
        "Jordan Blake approved",
        "Applicant helper",
        "Update a case",
        "Nothing has happened yet",
        "again within 15 minutes",
    ):
        assert h.normal(wanted) in text, (
            f"the card's text doesn't hold {wanted!r}:\n{shown}"
        )

    body = response.json()
    assert body.get("delivered") is True, f"want delivered true, got {body}"
    refs = body.get("refs")
    assert isinstance(refs, dict), f"want refs, got {body}"
    assert refs.get("conversation") == h.FAKE_CONVERSATION, f"refs.conversation: {refs}"
    assert refs.get("activity") == h.FAKE_ACTIVITY, f"refs.activity: {refs}"


@pytest.mark.acceptance
def test_maya_is_denied() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        response = bot.notify_requester(h.mayas_denied_notice())

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    _call, adaptive, text = _the_one_card(chat)
    shown = json.dumps(adaptive, indent=2, default=str)
    for wanted in (
        "Jordan Blake denied",
        "Applicant helper",
        "Update a case",
        "Nothing was changed",
    ):
        assert h.normal(wanted) in text, (
            f"the card's text doesn't hold {wanted!r}:\n{shown}"
        )
    assert "again" not in text, (
        f"the card's text holds 'again', but a denied request can't be asked again:\n{shown}"
    )


@pytest.mark.acceptance
def test_sent_twice() -> None:
    chat = h.FakeChat()
    notice = h.mayas_notice()
    with h.running_bot(chat=chat) as bot:
        first = bot.notify_requester(notice)
        second = bot.notify_requester(notice)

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
def test_the_app_isnt_installed_for_maya() -> None:
    chat = h.FakeChat(h.not_reachable("not-installed"))
    with h.running_bot(chat=chat) as bot:
        response = bot.notify_requester(h.mayas_notice())

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    assert response.json() == UNDELIVERED, f"want {UNDELIVERED}, got {response.text}"


@pytest.mark.acceptance
def test_teams_fails() -> None:
    # "Raises a timeout": chat.py's TeamsUnavailable is how a Chat says Teams timed
    # out, throttled or answered 5xx (AURO-29's design.md, "Teams, behind a
    # protocol").
    chat = h.FakeChat(h.teams_unavailable())
    notice = h.mayas_notice()
    with h.running_bot(chat=chat) as bot:
        first = bot.notify_requester(notice)
        second = bot.notify_requester(notice)

    assert first.status_code == 502, (
        f"while Teams fails: want 502, got {first.status_code} {first.text}"
    )
    assert second.status_code == 200, (
        f"once Teams works: want 200, got {second.status_code} {second.text}"
    )
    assert second.json().get("delivered") is True, (
        f"once Teams works: want delivered true, got {second.text}"
    )


@pytest.mark.acceptance
def test_nothing_beyond_the_contract() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        bot.notify_requester(
            h.mayas_notice(arguments="canary-args-163", note="canary-note-163")
        )

    for call in chat.calls:
        given = call.object_id + json.dumps(call.card, default=str)
        for canary in ("canary-args-163", "canary-note-163"):
            assert canary not in given, (
                f"the fake Teams was given {canary}:\n{given}"
            )
