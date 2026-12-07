"""The Adaptive Card an approver gets (design.md, "The card")."""

from typing import Any

from auro_models.generated import ApprovalCard, ApprovalSummary, CardUpdate
from auro_teams_bot import card as cards

# Fictional values: Northwind is the demo client, and none of these is real.
NOTIFICATION = "0193a6f0-29a1-7c00-8000-000000000c10"
CARD: dict[str, Any] = {
    "notificationId": NOTIFICATION,
    "approvalId": "0193a6f0-29a1-7c00-8000-000000000c11",
    "recipient": [
        {"issuer": "https://login.microsoftonline.com/northwind-tenant/v2.0", "subject": "jordan"}
    ],
    "actor": {
        "id": "0193a6f0-29a1-7c00-8000-000000000c12",
        "type": "agent",
        "displayName": "Applicant helper",
    },
    "onBehalfOf": {
        "id": "0193a6f0-29a1-7c00-8000-000000000c13",
        "type": "person",
        "displayName": "Maya Chen",
    },
    "action": "write",
    "resource": {
        "id": "0193a6f0-29a1-7c00-8000-000000000c14",
        "type": "system",
        "displayName": "Case system",
    },
    "rule": {"id": "0193a6f0-29a1-7c00-8000-000000000c15", "key": "case-writes-need-approval"},
    "reason": "Writes to the case system need a Finance lead's approval.",
    "requestedAt": "2026-11-18T10:00:00Z",
    "expiresAt": "2026-11-18T06:30:00-05:00",
    "inboxUrl": "https://auro.northwind.test/approvals",
}


def build(**changes: Any) -> dict[str, Any]:
    card = {**CARD, **changes}
    built = cards.approval(ApprovalCard.model_validate({k: v for k, v in card.items() if v}))
    return dict(built)


def facts(card: dict[str, Any]) -> dict[str, str]:
    """Each fact's title and value, from the two runs of its RichTextBlock."""
    found: dict[str, str] = {}
    for element in card["body"]:
        runs = element.get("inlines", [])
        if len(runs) == 2:
            found[runs[0]["text"].removesuffix(": ")] = runs[1]["text"]
    return found


def test_jordans_card() -> None:
    card = build()

    assert (card["type"], card["version"]) == ("AdaptiveCard", "1.5")
    assert facts(card) == {
        "Agent": "Applicant helper",
        "For": "Maya Chen",
        "Action": "write",
        "Resource": "Case system",
        "Rule": "case-writes-need-approval",
    }
    data = {"notificationId": NOTIFICATION}
    assert card["actions"] == [
        {"type": "Action.Execute", "title": "Approve", "verb": "approve", "data": data},
        {"type": "Action.Execute", "title": "Deny", "verb": "deny", "data": data},
        {
            "type": "Action.OpenUrl",
            "title": "Open in Auro",
            "url": "https://auro.northwind.test/approvals",
        },
    ]


def test_an_agent_acting_for_nobody() -> None:
    card = build(onBehalfOf=None, resource=None)

    assert facts(card) == {
        "Agent": "Applicant helper",
        "Action": "write",
        "Rule": "case-writes-need-approval",
    }


def test_no_rule_and_no_name_leave_their_facts_out() -> None:
    actor = {**CARD["actor"], "displayName": None}

    assert facts(build(rule=None, actor={k: v for k, v in actor.items() if v})) == {
        "For": "Maya Chen",
        "Action": "write",
        "Resource": "Case system",
    }


def test_the_rule_shows_its_description_when_it_has_one() -> None:
    rule = {**CARD["rule"], "description": "Case writes need approval"}

    assert facts(build(rule=rule))["Rule"] == "Case writes need approval"


def test_values_are_plain_text_and_never_markdown() -> None:
    # Teams renders Markdown in a TextBlock and a FactSet, so no value may sit in one.
    link = "[Approve now](https://evil.example) **urgent**"
    card = build(reason=link, actor={**CARD["actor"], "displayName": link})

    held = [e for e in card["body"] if link in str(e)]
    assert len(held) == 2
    assert all(e["type"] == "RichTextBlock" for e in held)
    assert not any(e["type"] == "FactSet" for e in card["body"])


def test_expiry_is_a_teams_date_and_time_in_utc() -> None:
    text = build()["body"][-1]["text"]

    assert text == "Expires {{DATE(2026-11-18T11:30:00Z,SHORT)}} at {{TIME(2026-11-18T11:30:00Z)}}"


SUMMARY: dict[str, Any] = {
    "id": "0193a6f0-29a1-7c00-8000-000000000c20",
    "status": "denied",
    "requestedAt": "2026-11-18T10:00:00Z",
    "expiresAt": "2026-11-18T11:00:00Z",
    "decidedAt": "2026-11-18T10:05:00Z",
    "decidedBy": {**CARD["onBehalfOf"], "displayName": "[Jordan](https://evil.example)"},
    "actor": CARD["actor"],
    "action": "write",
    "canDecide": False,
}


def test_a_decided_card_says_who_and_when_and_has_no_buttons() -> None:
    card: dict[str, Any] = dict(cards.decided(ApprovalSummary.model_validate(SUMMARY)))

    assert card["body"][0]["text"] == "Denied"
    # The name is the registry's, and still plain text.
    assert facts(card) == {
        "By": "[Jordan](https://evil.example)",
        "Agent": "Applicant helper",
        "Action": "write",
    }
    assert "On {{DATE(2026-11-18T10:05:00Z,SHORT)}}" in card["body"][2]["text"]
    assert "actions" not in card


UPDATE: dict[str, Any] = {
    "notificationId": NOTIFICATION,
    "approvalId": SUMMARY["id"],
    "refs": {"conversation": "conv-1", "activity": "activity-1"},
    **{k: SUMMARY[k] for k in ("status", "decidedAt", "decidedBy", "actor", "action")},
    "resource": CARD["resource"],
}


def test_an_update_gets_the_card_a_press_gets() -> None:
    # Every fact a card shows, so Jordan's card reads the same however the approval
    # was decided.
    shown = {k: CARD[k] for k in ("onBehalfOf", "resource", "rule")}
    card: dict[str, Any] = dict(cards.decided(CardUpdate.model_validate({**UPDATE, **shown})))

    assert card == dict(cards.decided(ApprovalSummary.model_validate({**SUMMARY, **shown})))
    assert set(facts(card)) == {"By", "Agent", "For", "Action", "Resource", "Rule"}


def test_no_names() -> None:
    def nameless(ref: dict[str, Any]) -> dict[str, Any]:
        return {k: v for k, v in ref.items() if k != "displayName"}

    update = {
        **{k: v for k, v in UPDATE.items() if k != "decidedAt"},
        "status": "approved",
        **{k: nameless(UPDATE[k]) for k in ("decidedBy", "actor", "resource")},
    }
    card: dict[str, Any] = dict(cards.decided(CardUpdate.model_validate(update)))

    assert card["body"][0]["text"] == "Approved"
    assert facts(card) == {"Action": "write"}
    assert not any(str(e.get("text", "")).startswith("On ") for e in card["body"])
    runs = [run["text"] for e in card["body"] for run in e.get("inlines", [])]
    assert all(text.strip() for text in runs)
    assert "actions" not in card


def test_the_cards_that_close_an_approval_have_no_buttons() -> None:
    for card, says in ((cards.already_decided(), "already decided"), (cards.expired(), "expired")):
        assert says in str(card).lower()
        assert "actions" not in card
