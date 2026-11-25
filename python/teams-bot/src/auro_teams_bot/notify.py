"""`POST /api/notify`, on the private listener (AURO-29 design.md, "Sending a card").

The order is the design's: the registry's token, the body, a repeat, the
recipient, then the chat and the card inside one budget. AURO-153 tries each
identity the recipient holds in the bot's tenant, where the design took one. The bot stores
nothing. What it remembers of a notification lives in the process until the
card expires (decision 4), so a restart inside that time can send a card twice,
and the registry still decides once.
"""

import asyncio
import hashlib
import hmac
import json
import logging
import re
from collections.abc import Sequence
from datetime import UTC, datetime
from uuid import UUID

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

from auro_models.generated import ApprovalCard, CardDelivery, IdentityRef, Problem
from auro_teams_bot import card as cards
from auro_teams_bot.chat import Chat, NotReachable, TeamsUnavailable
from auro_teams_bot.settings import Settings

log = logging.getLogger(__name__)

# Every try shares this, chat and card, inside the registry's 10 seconds.
BUDGET_SECONDS = 8.0

_BEARER = "Bearer "
_KIND = re.compile(r"^[a-z0-9-]{1,32}$")


def problem(status: int, kind: str, title: str) -> JSONResponse:
    """A Problem body, as the registry answers one. It never carries a detail."""
    body = Problem(type=kind, status=status, title=title, detail=None)
    return JSONResponse(
        body.model_dump(exclude_none=True),
        status_code=status,
        media_type="application/problem+json",
    )


def token_matches(authorization: str | None, sha256_hex: str) -> bool:
    """Whether the header carries a bearer token whose SHA-256 is `sha256_hex`,
    compared in constant time. The bot holds the hash and never the token."""
    if authorization is None or not authorization.startswith(_BEARER):
        return False
    digest = hashlib.sha256(authorization.removeprefix(_BEARER).encode()).hexdigest()
    return hmac.compare_digest(digest, sha256_hex)


class Remembered:
    """Each 200 the bot gave, by notification id, until that card expires. The
    notice route keeps its own, by notice id (`requester.py`)."""

    def __init__(self) -> None:
        self._answers: dict[UUID, tuple[datetime, CardDelivery]] = {}
        # One post at a time, as the registry sends them: a card posted twice is sent once.
        self.sending = asyncio.Lock()

    def get(self, notification: UUID) -> CardDelivery | None:
        self._forget_expired()
        answer = self._answers.get(notification)
        return answer[1] if answer else None

    def keep(self, card: ApprovalCard, delivery: CardDelivery) -> None:
        self.remember(card.notificationId.root, card.expiresAt, delivery)

    def remember(self, key: UUID, until: datetime, delivery: CardDelivery) -> None:
        self._answers[key] = (until, delivery)

    def _forget_expired(self) -> None:
        now = datetime.now(UTC)
        for notification in [n for n, (expires, _) in self._answers.items() if expires <= now]:
            del self._answers[notification]


def add_routes(app: FastAPI, settings: Settings, chat: Chat) -> None:
    """Register `/api/notify` on the private app."""
    issuer = f"https://login.microsoftonline.com/{settings.tenant_id}/v2.0"
    remembered = Remembered()

    @app.post("/api/notify")
    async def notify(request: Request) -> JSONResponse:  # pyright: ignore[reportUnusedFunction]
        if not token_matches(request.headers.get("authorization"), settings.notify_token_sha256):
            _log("teams_bot.notify_refused", reason="token")
            refusal = problem(401, "unauthorized", "The notify token is missing or wrong.")
            refusal.headers["WWW-Authenticate"] = "Bearer"
            return refusal
        try:
            card = ApprovalCard.model_validate(await request.json())
        except ValueError:  # not JSON, or not a card: pydantic's error is a ValueError
            _log("teams_bot.notify_refused", reason="body")
            return problem(400, "invalid-card", "The body isn't an approval card.")

        notification = card.notificationId.root
        async with remembered.sending:
            return await _send(card, notification)

    async def _send(card: ApprovalCard, notification: UUID) -> JSONResponse:
        if (first := remembered.get(notification)) is not None:
            return _delivered(notification, first, repeat=True)
        delivery = CardDelivery(delivered=False, refs={})
        try:
            # One budget for every try, so the answer still fits the registry's 10 seconds.
            async with asyncio.timeout(BUDGET_SECONDS):
                for object_id in object_ids(card.recipient, issuer):
                    sent = await chat.send_card(object_id, cards.approval(card))
                    if isinstance(sent, NotReachable):
                        continue  # the approver's next identity, if they hold one (AURO-153)
                    refs = {"conversation": sent.conversation_id, "activity": sent.activity_id}
                    delivery = CardDelivery(delivered=True, refs=refs)
                    break
        except TimeoutError:
            return _failed(notification, "timeout")
        except TeamsUnavailable as error:
            return _failed(notification, str(error))
        except Exception:
            # No `Chat` should raise anything else. Its text isn't logged: a 502, not a 500.
            return _failed(notification, "teams")
        remembered.keep(card, delivery)
        return _delivered(notification, delivery, repeat=False)


def object_ids(recipient: Sequence[IdentityRef], issuer: str) -> list[str]:
    """A recipient's object ids: the subject of each identity they hold under the
    bot's tenant, in the registry's order. A seed can leave a test id beside the real
    one (AURO-153). The issuer is compared as a string, as the registry's ApproverFor does."""
    subjects: list[str] = []
    for identity in recipient:
        fields = identity.model_dump()
        if fields["issuer"] == issuer:
            subjects.append(str(fields["subject"]))
    return subjects


def _delivered(notification: UUID, delivery: CardDelivery, *, repeat: bool) -> JSONResponse:
    _log(
        "teams_bot.notify",
        notification_id=str(notification),
        delivered=delivery.delivered,
        repeat=repeat,
    )
    return JSONResponse(delivery.model_dump())


def _failed(notification: UUID, kind: str) -> JSONResponse:
    """A 502 the registry retries. Nothing is remembered, so the retry sends."""
    # The kind is a fixed word from this module or teams.py. Anything else isn't logged.
    error_kind = kind if _KIND.fullmatch(kind) else "teams"
    _log("teams_bot.notify_failed", notification_id=str(notification), error_kind=error_kind)
    return problem(502, "teams-unavailable", "Teams didn't take the card.")


def _log(event: str, **fields: str | bool) -> None:
    log.info(json.dumps({"msg": event, **fields}))
