"""Requirement: A card shows metadata only.

The Adaptive Card is version 1.5 and built only from the ApprovalCard's fields. Its
two Action.Execute actions carry the verbs approve and deny, and data holding the
notificationId and nothing else.

"An agent acting for nobody" is marked "(unit test)", so it isn't locked here.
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


def _shown(strings: list[str], value: str) -> bool:
    """Whether the card shows `value` on its own, not only as part of the reason
    or another word: "write" is in "Writes to the case system" and in
    "case-writes-need-approval", and "Case system" is in the reason too."""
    reason = h.normal(h.REASON)
    pattern = re.compile(r"(?<![\w-])" + re.escape(h.normal(value)) + r"(?![\w-])")
    return any(
        pattern.search(h.normal(s)) and reason not in h.normal(s) for s in strings
    )


@pytest.mark.acceptance
def test_what_jordan_sees() -> None:
    chat = h.FakeChat()
    card = h.jordans_card()
    with h.running_bot(chat=chat) as bot:
        response = bot.notify(card)

    assert response.status_code == 200, (
        f"want 200, got {response.status_code} {response.text}"
    )
    assert len(chat.calls) == 1, f"want one card sent, got {len(chat.calls)}"
    adaptive = h.adaptive_card(chat.calls[0].card)
    shown = json.dumps(adaptive, indent=2, default=str)

    assert isinstance(adaptive, dict), f"the card isn't a JSON object: {shown}"
    assert adaptive.get("type") == "AdaptiveCard", (
        f"want an AdaptiveCard, got:\n{shown}"
    )
    assert adaptive.get("version") == "1.5", (
        f"want version 1.5, got {adaptive.get('version')!r}"
    )

    strings = h.strings_in(adaptive)
    for value in (
        "Applicant helper",
        "Maya Chen",
        "write",
        "Case system",
        "case-writes-need-approval",
    ):
        assert _shown(strings, value), (
            f"the card's text doesn't hold {value!r}:\n{shown}"
        )
    assert any(h.normal(h.REASON) in h.normal(s) for s in strings), (
        f"the card's text doesn't hold the reason:\n{shown}"
    )

    actions = h.actions_in(adaptive)
    assert len(actions) == 3, (
        f"want three actions, got {len(actions)}:\n{json.dumps(actions, indent=2)}"
    )
    executes = [a for a in actions if a.get("type") == "Action.Execute"]
    verbs = sorted(str(a.get("verb")) for a in executes)
    assert verbs == ["approve", "deny"], (
        f"want Action.Execute with verbs approve and deny, got {verbs}"
    )
    for action in executes:
        data = action.get("data")
        normalised = (
            {
                k: (str(v).lower() if k == "notificationId" else v)
                for k, v in data.items()
            }
            if isinstance(data, dict)
            else data
        )
        assert normalised == {"notificationId": card["notificationId"]}, (
            f"{action.get('verb')}'s data is {data!r}, want only the card's notificationId"
        )
    opens = [a for a in actions if a.get("type") == "Action.OpenUrl"]
    assert len(opens) == 1, f"want one Action.OpenUrl, got {opens}"
    assert opens[0].get("url") == h.INBOX_URL, (
        f"Action.OpenUrl goes to {opens[0].get('url')!r}, want {h.INBOX_URL}"
    )


@pytest.mark.acceptance
def test_nothing_beyond_the_contract() -> None:
    chat = h.FakeChat()
    with h.running_bot(chat=chat) as bot:
        bot.notify(h.jordans_card(arguments="canary-args-29"))

    for call in chat.calls:
        given = call.object_id + json.dumps(call.card, default=str)
        assert "canary-args-29" not in given, (
            f"the fake Teams was given canary-args-29:\n{given}"
        )
