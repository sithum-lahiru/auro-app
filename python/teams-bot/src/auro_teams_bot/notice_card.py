"""A `RequesterNotice` as an Adaptive Card 1.5 (AURO-163 design.md, "The bot").

The person an approval acted for learns it was decided, and, when it was
approved, that they have to ask again: Auro keeps no arguments to replay the
call (ADR-022, ADR-032). The card is built from the notice's fields and nothing
else, and has no actions. As in `card.py`, every value from the notice goes in a
`RichTextBlock` run, which renders no Markdown, so a display name can't format
the card. The outcome is a bold run, read first.
"""

import math
from datetime import UTC, datetime, timedelta

from auro_models.generated import ApprovalStatus, RequesterNotice
from auro_teams_bot.card import SCHEMA, VERSION, Json

# How long asking again works, as the registry's RetryWindow sets it.
RETRY_MINUTES = 15


def notice(n: RequesterNotice, now: datetime | None = None) -> Json:
    """The message to the person a decided approval acted for, as of `now`."""
    approver = n.decidedBy.displayName or "An approver"
    agent = n.actor.displayName
    whose = f"{agent}'s" if agent else "the agent's"
    what = n.resource.displayName if n.resource and n.resource.displayName else n.action.value
    approved = n.status is ApprovalStatus.approved
    outcome = f"{approver} {'approved' if approved else 'denied'}"
    if approved:
        ask = agent or "the agent"
        within = _time_left(n, now or datetime.now(UTC))
        follow_up = f"Nothing has happened yet. Ask {ask} again within {within}."
    else:
        follow_up = "Nothing was changed."
    return {
        "type": "AdaptiveCard",
        "$schema": SCHEMA,
        "version": VERSION,
        "body": [
            {
                "type": "RichTextBlock",
                "inlines": [
                    {"type": "TextRun", "text": outcome, "weight": "Bolder"},
                    {"type": "TextRun", "text": f" {whose} request: {what}."},
                ],
            },
            {"type": "RichTextBlock", "inlines": [{"type": "TextRun", "text": follow_up}]},
        ],
    }


def _time_left(n: RequesterNotice, now: datetime) -> str:
    """How long asking again still works. A notice the registry retried can go
    out minutes after the decision, so it counts from `retryExpiresAt`, or with
    no expiry from the decision plus the window, rounded up so a fresh notice
    still says 15 minutes."""
    expires = n.retryExpiresAt or n.decidedAt + timedelta(minutes=RETRY_MINUTES)
    left = (expires - now).total_seconds()
    minutes = min(max(math.ceil(left / 60), 1), RETRY_MINUTES)
    return "a minute" if minutes == 1 else f"{minutes} minutes"
