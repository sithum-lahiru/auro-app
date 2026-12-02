"""Teams, behind a protocol (AURO-29 design.md, "The package").

This module imports no SDK, so `notify.py` and the tests reach Teams through it
and a test fakes Teams without the network. `teams.py` holds the real `Chat`.
"""

from dataclasses import dataclass
from typing import Literal, Protocol


@dataclass(frozen=True)
class Sent:
    """A card Teams took. The two ids become `CardDelivery.refs`."""

    conversation_id: str
    activity_id: str


@dataclass(frozen=True)
class NotReachable:
    """A person Teams can't reach, or a card it can no longer change, which isn't worth a retry."""

    reason: Literal["not-installed", "no-such-person", "no-such-card"]


class TeamsUnavailable(Exception):  # noqa: N818, the name design.md gives it
    """A timeout, throttling or a 5xx from Teams, which is worth a retry."""


class Chat(Protocol):
    """Sends one card to a person's one-to-one chat with the bot, by Entra object id,
    and replaces a card it sent, by Teams' ids for it (AURO-193)."""

    async def send_card(self, object_id: str, card: dict[str, object]) -> Sent | NotReachable: ...

    async def update_card(
        self, conversation_id: str, activity_id: str, card: dict[str, object]
    ) -> Sent | NotReachable: ...
