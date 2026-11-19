"""The checks on an invoke that the SDK doesn't make (AURO-29 design.md, "Taking an answer").

By the time these run, the public app has refused any token that isn't the Bot
Framework's, and the SDK has verified the token's signature, audience and
`serviceUrl`. What's left is ADR-025's rest: the channel, the tenant and who
pressed, then whether the action is one the bot's own card carries. This module
imports no SDK, so `teams.py` hands it plain values.

Who pressed comes from the activity's `from`, which Teams sets. It never comes
from the card's data, which the person who holds the card controls.
"""

from collections.abc import Mapping
from dataclasses import dataclass
from typing import Literal, cast
from uuid import UUID

CHANNEL = "msteams"
# The contract's bound on answerRef and conversationRef (CardResponse).
_REF_MAX = 256


@dataclass(frozen=True)
class Invoke:
    """What an `adaptiveCard/action` activity holds, as far as the checks need it."""

    channel: str | None  # None when the activity named no channel
    tenants: tuple[str | None, ...]  # the conversation's, and the channel data's
    object_id: str | None  # from.aadObjectId
    verb: str | None
    data: Mapping[str, object]
    activity_id: str | None
    conversation_id: str | None


@dataclass(frozen=True)
class Press:
    """An approver's press that passed every check: what the registry is told."""

    verb: Literal["approve", "deny"]
    notification_id: UUID
    object_id: str
    answer_ref: str
    conversation_ref: str


class Refused(Exception):  # noqa: N818, it's an outcome, and its check is what gets logged
    """An invoke the bot won't act on. `check` names the one that failed, and nothing else."""

    def __init__(self, check: str) -> None:
        self.check = check
        super().__init__(check)


def press(invoke: Invoke, tenant_id: str) -> Press:
    """The press an invoke carries, or `Refused` with the first check it fails."""
    if invoke.channel != CHANNEL:
        raise Refused("channel")
    # Teams names the tenant on the conversation and in its channel data. One must be
    # there, and each that is must be the bot's own.
    named = [tenant for tenant in invoke.tenants if tenant is not None]
    if not named or any(tenant != tenant_id for tenant in named):
        raise Refused("tenant")
    if not invoke.object_id or len(invoke.object_id) > _REF_MAX:
        raise Refused("from")
    if invoke.verb not in ("approve", "deny"):
        raise Refused("verb")
    notification = invoke.data.get("notificationId")
    try:
        notification_id = UUID(notification) if isinstance(notification, str) else None
    except ValueError:
        notification_id = None
    if notification_id is None:
        raise Refused("notification")
    for ref in (invoke.activity_id, invoke.conversation_id):
        if not ref or len(ref) > _REF_MAX:
            raise Refused("refs")
    return Press(
        verb=invoke.verb,
        notification_id=notification_id,
        object_id=invoke.object_id,
        answer_ref=cast(str, invoke.activity_id),
        conversation_ref=cast(str, invoke.conversation_id),
    )
