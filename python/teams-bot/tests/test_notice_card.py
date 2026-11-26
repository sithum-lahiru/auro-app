"""The requester's notice as an Adaptive Card (AURO-163 design.md, "The bot")."""

from datetime import UTC, datetime, timedelta
from typing import Any, cast

from auro_models.generated import RequesterNotice
from auro_teams_bot import notice_card

# Fictional values: Northwind is the demo client, and none of these is real.
DECIDED_AT = "2026-11-25T09:00:00Z"
# A fresh notice goes out a few seconds after the decision.
SENT = datetime(2026, 11, 25, 9, 0, 3, tzinfo=UTC)


def notice(**changes: Any) -> RequesterNotice:
    fields: dict[str, Any] = {
        "noticeId": "0193a6f0-29a1-7c00-8000-000000000e10",
        "approvalId": "0193a6f0-29a1-7c00-8000-000000000e11",
        "recipient": [{"issuer": "https://login.northwind.test", "subject": "maya-oid"}],
        "status": "approved",
        "decidedBy": {
            "id": "0193a6f0-29a1-7c00-8000-000000000e12",
            "type": "person",
            "displayName": "Jordan Blake",
        },
        "decidedAt": DECIDED_AT,
        "actor": {
            "id": "0193a6f0-29a1-7c00-8000-000000000e13",
            "type": "vendor_agent",
            "displayName": "Applicant helper",
        },
        "action": "call",
        "resource": {
            "id": "0193a6f0-29a1-7c00-8000-000000000e14",
            "type": "tool",
            "displayName": "Update a case",
        },
        "retryExpiresAt": "2026-11-25T09:15:00Z",
    }
    fields.update(changes)
    return RequesterNotice.model_validate(fields)


def blocks(card: dict[str, object]) -> list[dict[str, Any]]:
    """The card's body, typed for indexing."""
    return cast(list[dict[str, Any]], card["body"])


def texts(card: dict[str, object]) -> list[str]:
    """Each block's runs joined, in order."""
    return ["".join(run["text"] for run in block["inlines"]) for block in blocks(card)]


def test_approved() -> None:
    card = notice_card.notice(notice(), SENT)
    assert card["type"] == "AdaptiveCard"
    assert card["version"] == "1.5"
    assert "actions" not in card
    assert texts(card) == [
        "Jordan Blake approved your “Update a case” request.",
        "Ask Applicant helper to try again within 15 minutes. It hasn't done anything yet.",
    ]
    first = blocks(card)[0]["inlines"][0]
    assert first == {"type": "TextRun", "text": "Jordan Blake approved", "weight": "Bolder"}


def test_denied() -> None:
    card = notice_card.notice(notice(status="denied", retryExpiresAt=None))
    assert texts(card) == [
        "Jordan Blake denied your “Update a case” request.",
        "Applicant helper didn't do it, and nothing has changed.",
    ]
    assert "again" not in " ".join(texts(card))


# A notice with no display name on the approver or the agent, and no resource.
NO_NAMES: dict[str, Any] = {
    "decidedBy": {"id": "0193a6f0-29a1-7c00-8000-000000000e12", "type": "person"},
    "actor": {"id": "0193a6f0-29a1-7c00-8000-000000000e13", "type": "agent"},
    "resource": None,
}


def test_no_names() -> None:
    card = notice_card.notice(notice(**NO_NAMES), SENT)
    assert texts(card) == [
        "An approver approved your request.",
        "Ask the agent to try again within 15 minutes. It hasn't done anything yet.",
    ]


def test_no_names_denied() -> None:
    card = notice_card.notice(notice(**NO_NAMES, status="denied", retryExpiresAt=None))
    assert texts(card) == [
        "An approver denied your request.",
        "The agent didn't do it, and nothing has changed.",
    ]


def test_a_resource_with_no_name() -> None:
    # A resource can be there with no display name. The raw action is never shown.
    resource = {"id": "0193a6f0-29a1-7c00-8000-000000000e14", "type": "tool"}
    first = texts(notice_card.notice(notice(resource=resource), SENT))[0]
    assert first == "Jordan Blake approved your request."


def test_the_tools_name_as_written() -> None:
    resource = {
        "id": "0193a6f0-29a1-7c00-8000-000000000e14",
        "type": "tool",
        "displayName": "Update a Case File",
    }
    first = texts(notice_card.notice(notice(resource=resource), SENT))[0]
    assert "“Update a Case File”" in first


def test_a_late_notice_says_the_time_left() -> None:
    # After eight failed sends, the registry's ninth try goes 11m21s after the
    # first, which is a tick or so after the decision. With about 3m39s left,
    # the card rounds up to 4 minutes.
    decided = datetime(2026, 11, 25, 9, 0, tzinfo=UTC)
    for sent, want in (
        (decided + timedelta(minutes=11, seconds=21), "within 4 minutes. It"),
        (decided + timedelta(minutes=14, seconds=30), "within a minute. It"),
        # A send that starts inside the window can land a moment after it.
        (decided + timedelta(minutes=15, seconds=2), "within a minute. It"),
        # A bot clock running behind never promises more than the window.
        (decided - timedelta(seconds=30), "within 15 minutes. It"),
    ):
        assert want in texts(notice_card.notice(notice(), sent))[1], sent


def test_an_approved_notice_without_an_expiry_counts_from_the_decision() -> None:
    # Decided at 09:00 and sent at 09:10:03, so 4m57s of the window is left.
    card = notice_card.notice(notice(retryExpiresAt=None), SENT + timedelta(minutes=10))
    assert texts(card)[1] == (
        "Ask Applicant helper to try again within 5 minutes. It hasn't done anything yet."
    )


def test_a_name_is_never_markdown() -> None:
    # Every value goes in a RichTextBlock's TextRun, which Teams doesn't render as
    # Markdown, so a display name can't format the card or add a link.
    card = notice_card.notice(
        notice(
            decidedBy={
                "id": "0193a6f0-29a1-7c00-8000-000000000e12",
                "type": "person",
                "displayName": "[Jordan](https://example.net)",
            }
        )
    )
    for block in blocks(card):
        assert block["type"] == "RichTextBlock"
        assert all(run["type"] == "TextRun" for run in block["inlines"])
