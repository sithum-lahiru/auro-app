"""Requirement: A card shows its approval's outcome once it closes.

The bot replaces the card the update's `refs` name with an Adaptive Card 1.5 that
has no `Action.Execute`, built only from the update's fields: the card a press
gets today for approved or denied, and the expired card for expired. It answers
200 with a CardDelivery holding the request's `refs`, `delivered` false when
Teams can no longer change the card, and 502 when Teams fails in a way worth
retrying.

"No names" and "how Teams refuses" are marked "(unit test)", so they aren't
locked here.
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import update_card_harness as h  # noqa: E402

REFS = {"conversation": h.CONVERSATION, "activity": h.ACTIVITY}
EXPIRED = re.compile(r"\bexpired\b")


def _the_one_update(chat: h.FakeChat) -> tuple[h.UpdateCall, dict, str]:
    """The one card the fake Teams was asked to change, as an Adaptive Card and as
    text a person reads. Nothing was sent."""
    assert chat.sends == [], f"the fake Teams was asked to send {chat.sends}"
    updates = chat.updates
    assert len(updates) == 1, (
        f"want the fake Teams asked to update once, got {len(updates)} calls: {updates}"
    )
    adaptive = h.adaptive_card(updates[0].card)
    shown = json.dumps(adaptive, indent=2, default=str)
    assert isinstance(adaptive, dict), f"the card isn't a JSON object: {shown}"
    return updates[0], adaptive, h.card_text(adaptive)


@pytest.mark.acceptance
def test_approved_elsewhere() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        response = bot.update_card(h.jordans_update())

    call, adaptive, text = _the_one_update(chat)
    shown = json.dumps(adaptive, indent=2, default=str)
    assert (call.conversation_id, call.activity_id) == (h.CONVERSATION, h.ACTIVITY), (
        f"the fake Teams was asked to update activity {call.activity_id!r} in conversation "
        f"{call.conversation_id!r}, want {h.ACTIVITY!r} in {h.CONVERSATION!r}"
    )
    assert adaptive.get("version") == "1.5", (
        f"want version 1.5, got {adaptive.get('version')!r}:\n{shown}"
    )
    for wanted in ("Approved", "Jordan Blake"):
        assert h.normal(wanted) in text, (
            f"the card's text doesn't hold {wanted!r}:\n{shown}"
        )
    assert not h.has_execute(adaptive), (
        f"the card still has an Action.Execute:\n{shown}"
    )

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    body = response.json()
    assert body.get("delivered") is True, f"want delivered true, got {body}"
    assert body.get("refs") == REFS, f"want refs {REFS}, got {body}"


@pytest.mark.acceptance
def test_denied_elsewhere() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        bot.update_card(h.jordans_update(status="denied"))

    _call, adaptive, text = _the_one_update(chat)
    shown = json.dumps(adaptive, indent=2, default=str)
    for wanted in ("Denied", "Jordan Blake"):
        assert h.normal(wanted) in text, (
            f"the card's text doesn't hold {wanted!r}:\n{shown}"
        )
    assert not h.has_execute(adaptive), (
        f"the card still has an Action.Execute:\n{shown}"
    )


@pytest.mark.acceptance
def test_expired() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        bot.update_card(h.jordans_expired_update())

    _call, adaptive, text = _the_one_update(chat)
    shown = json.dumps(adaptive, indent=2, default=str)
    assert EXPIRED.search(text), f"the card doesn't say Expired:\n{shown}"
    assert h.normal("Jordan Blake") not in text, (
        f"the expired card holds 'Jordan Blake':\n{shown}"
    )
    assert not h.has_execute(adaptive), (
        f"the card still has an Action.Execute:\n{shown}"
    )


@pytest.mark.acceptance
def test_sent_twice() -> None:
    chat = h.FakeChat()
    update = h.jordans_update()
    with h.running_bot(chat=chat) as bot:
        first = bot.update_card(update)
        second = bot.update_card(update)

    assert first.status_code == 200, (
        f"first: want 200, got {first.status_code} {first.text}"
    )
    assert second.status_code == 200, (
        f"second: want 200, got {second.status_code} {second.text}"
    )
    assert first.json() == second.json(), (
        f"want the same body, got {first.text} then {second.text}"
    )
    updates = chat.updates
    assert len(updates) == 2, (
        f"want the fake Teams asked to update twice, got {len(updates)} calls: {updates}"
    )
    assert updates[0] == updates[1], (
        f"want the same card both times, got:\n{updates[0]}\nthen:\n{updates[1]}"
    )


@pytest.mark.acceptance
def test_a_card_teams_cant_change() -> None:
    chat = h.FakeChat(h.not_reachable("no-such-card"))
    with h.running_bot(chat=chat) as bot:
        response = bot.update_card(h.jordans_update())

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    assert response.json().get("delivered") is False, (
        f"want delivered false, got {response.text}"
    )


@pytest.mark.acceptance
def test_teams_fails() -> None:
    # "Raises a timeout": chat.py's TeamsUnavailable is how a Chat says Teams timed
    # out, throttled or answered 5xx (AURO-29's design.md, "Teams, behind a
    # protocol").
    chat = h.FakeChat(h.teams_unavailable())
    update = h.jordans_update()
    with h.running_bot(chat=chat) as bot:
        first = bot.update_card(update)
        second = bot.update_card(update)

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
    canaries = ("canary-args-193", "canary-note-193", "canary-reason-193")
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        bot.update_card(
            h.jordans_update(
                arguments=canaries[0], note=canaries[1], reason=canaries[2]
            )
        )

    given = json.dumps([vars(call) for call in chat.asked()], default=str)
    for canary in canaries:
        assert canary not in given, f"the fake Teams was given {canary}:\n{given}"
