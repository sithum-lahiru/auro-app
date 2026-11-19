"""Requirement: The bot reports who pressed, as Teams verified them.

For a signed invoke, the bot posts a CardResponse to the registry's
/api/v1/approval-notifications/{notificationId}/approve or /deny, by the action's
verb, with its own token. The approver is the bot's tenant issuer and the invoke's
from.aadObjectId, answerRef is the invoke activity's id, and conversationRef its
conversation's id. The approver never comes from the card's data.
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

import teamsbot_harness as h  # noqa: E402


@pytest.mark.acceptance
def test_jordan_approves() -> None:
    card = h.jordans_card()
    notification = card["notificationId"]
    with h.running_bot() as bot:
        bot.registry.respond(200, h.approval_summary("approved", card))
        response = bot.signed_invoke(
            notification_id=notification,
            verb="approve",
            object_id=h.JORDAN_OID,
            activity_id="act-29",
            conversation_id="conv-29",
        )
        received = bot.registry.requests
        bot_token = bot.bot_token

    answer = h.read_answer(response)
    assert len(received) == 1, (
        f"want one post to the registry, got:\n{bot.registry.describe()}\nanswer: {answer.describe()}"
    )
    post = received[0]
    assert post.method == "POST", f"want POST, got {post.method}"
    assert post.path == f"/api/v1/approval-notifications/{notification}/approve", (
        f"posted to {post.path}"
    )
    assert post.authorization == f"Bearer {bot_token}", (
        "the post doesn't carry the bot's own token"
    )
    assert post.json() == {
        "approver": {"issuer": h.ENTRA_ISSUER, "subject": h.JORDAN_OID},
        "answerRef": "act-29",
        "conversationRef": "conv-29",
    }, f"the body is {post.body.decode(errors='replace')}"

    assert answer.replaces_card, f"want the card replaced, got {answer.describe()}"
    text = answer.text()
    assert re.search(r"\bapproved\b", text), (
        f"the replacement card doesn't say Approved: {answer.describe()}"
    )
    assert "jordan blake" in text, (
        f"the replacement card doesn't say Jordan Blake: {answer.describe()}"
    )
    assert not h.has_execute(answer.card), (
        f"the replacement card still has an Action.Execute: {answer.describe()}"
    )


@pytest.mark.acceptance
def test_jordan_denies() -> None:
    card = h.jordans_card()
    notification = card["notificationId"]
    with h.running_bot() as bot:
        bot.registry.respond(200, h.approval_summary("denied", card))
        response = bot.signed_invoke(
            notification_id=notification,
            verb="deny",
            object_id=h.JORDAN_OID,
            activity_id="act-29",
            conversation_id="conv-29",
        )
        received = bot.registry.requests

    answer = h.read_answer(response)
    assert len(received) == 1, (
        f"want one post to the registry, got:\n{bot.registry.describe()}\nanswer: {answer.describe()}"
    )
    assert received[0].method == "POST", f"want POST, got {received[0].method}"
    assert received[0].path == f"/api/v1/approval-notifications/{notification}/deny", (
        f"posted to {received[0].path}"
    )
    assert answer.replaces_card, f"want the card replaced, got {answer.describe()}"
    assert re.search(r"\bdenied\b", answer.text()), (
        f"the replacement card doesn't say Denied: {answer.describe()}"
    )


@pytest.mark.acceptance
def test_an_identity_in_the_cards_data_is_ignored() -> None:
    card = h.jordans_card()
    notification = card["notificationId"]
    with h.running_bot() as bot:
        bot.registry.respond(403, h.problem("not-an-approver", 403))
        bot.signed_invoke(
            notification_id=notification,
            object_id=h.PRIYA_OID,
            name="Priya Nair",
            data={"notificationId": notification, "approver": h.JORDAN_OID},
        )
        received = bot.registry.requests

    assert len(received) == 1, (
        f"want one post to the registry, got:\n{bot.registry.describe()}"
    )
    body = received[0].json()
    approver = body.get("approver") if isinstance(body, dict) else None
    subject = approver.get("subject") if isinstance(approver, dict) else None
    assert subject == h.PRIYA_OID, (
        f"want subject {h.PRIYA_OID!r}, got the body {json.dumps(body)}"
    )
