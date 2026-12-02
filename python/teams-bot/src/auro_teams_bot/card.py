"""An `ApprovalCard` as an Adaptive Card 1.5 (AURO-29 design.md, "The card").

The card is built from the contract's fields and nothing else, and every value
from it is plain text. Teams renders Markdown in a `TextBlock` and in a
`FactSet`'s values, so those values go in `RichTextBlock` runs, which render
none. The one `TextBlock` with a value holds only a timestamp the bot formats.
"""

from datetime import UTC, datetime

from auro_models.generated import ApprovalCard, ApprovalStatus, ApprovalSummary, CardUpdate

type Json = dict[str, object]

SCHEMA = "http://adaptivecards.io/schemas/adaptive-card.json"
VERSION = "1.5"


def approval(card: ApprovalCard) -> Json:
    """The card an approver gets: what is asked, by whom, and Approve, Deny and a way to Auro."""
    # Who is answering never comes from the card, so its data is the id alone.
    data: Json = {"notificationId": str(card.notificationId.root)}
    return _card(
        [
            _title("Approval needed"),
            _plain(card.reason),
            *_facts(card),
            _when("Expires", card.expiresAt),
        ],
        [
            {"type": "Action.Execute", "title": "Approve", "verb": "approve", "data": data},
            {"type": "Action.Execute", "title": "Deny", "verb": "deny", "data": data},
            {"type": "Action.OpenUrl", "title": "Open in Auro", "url": str(card.inboxUrl)},
        ],
    )


def decided(summary: ApprovalSummary | CardUpdate) -> Json:
    """What replaces the card once the registry recorded the press: the outcome, by
    whom and when, from the registry's summary. It has no buttons. An update, once
    the approval was decided anywhere, names the same fields (AURO-193)."""
    by = summary.decidedBy.displayName if summary.decidedBy else None
    return _card(
        [
            _title("Approved" if summary.status is ApprovalStatus.approved else "Denied"),
            *([_fact("By", by)] if by else []),
            *([_when("On", summary.decidedAt)] if summary.decidedAt else []),
            *_facts(summary),
        ]
    )


def already_decided() -> Json:
    """What replaces a card whose approval someone already decided."""
    return _card(
        [
            _title("Already decided"),
            _plain("This approval was already decided. The approvals inbox in Auro shows how."),
        ]
    )


def expired() -> Json:
    """What replaces a card whose approval ran out of time."""
    return _card([_title("Expired"), _plain("This approval expired before it was answered.")])


def _card(body: list[Json], actions: list[Json] | None = None) -> Json:
    card: Json = {"type": "AdaptiveCard", "$schema": SCHEMA, "version": VERSION, "body": body}
    if actions:
        card["actions"] = actions
    return card


def _facts(about: ApprovalCard | ApprovalSummary | CardUpdate) -> list[Json]:
    """What is asked, as the contract's fields give it. An absent value has no fact."""
    facts = [
        ("Agent", about.actor.displayName),
        ("For", about.onBehalfOf.displayName if about.onBehalfOf else None),
        ("Action", about.action.value),
        ("Resource", about.resource.displayName if about.resource else None),
        ("Rule", (about.rule.description or about.rule.key) if about.rule else None),
    ]
    return [_fact(title, value) for title, value in facts if value]


def _title(text: str) -> Json:
    return {"type": "TextBlock", "text": text, "weight": "Bolder", "size": "Medium"}


def _when(label: str, moment: datetime) -> Json:
    """A date and time, which Teams shows in the reader's own time zone and language."""
    stamp = moment.astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
    return {
        "type": "TextBlock",
        "text": f"{label} {{{{DATE({stamp},SHORT)}}}} at {{{{TIME({stamp})}}}}",
        "wrap": True,
        "isSubtle": True,
    }


def _plain(text: str) -> Json:
    return {"type": "RichTextBlock", "inlines": [{"type": "TextRun", "text": text}]}


def _fact(title: str, value: str) -> Json:
    return {
        "type": "RichTextBlock",
        "spacing": "Small",
        "inlines": [
            {"type": "TextRun", "text": f"{title}: ", "weight": "Bolder"},
            {"type": "TextRun", "text": value},
        ],
    }
