"""`POST /api/notify-requester`, on the private listener (AURO-163 design.md, "The bot").

Once an approval that acted for a person is decided, the registry posts a
`RequesterNotice`, and the bot tells that person in their one-to-one chat. It's
`/api/notify` for a second shape: the same token, listener, budget, recipient
lookup and answer. A notice is only for an approved or denied approval. What the
bot remembers of a notice lives in the process until asking again stops working,
so a restart inside that time can send a notice twice.
"""

import asyncio
import json
import logging
import re
from datetime import timedelta
from uuid import UUID

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

from auro_models.generated import ApprovalStatus, CardDelivery, RequesterNotice
from auro_teams_bot import notice_card
from auro_teams_bot.chat import Chat, NotReachable, TeamsUnavailable
from auro_teams_bot.notify import BUDGET_SECONDS, Remembered, object_ids, problem, token_matches
from auro_teams_bot.settings import Settings

log = logging.getLogger(__name__)

ROUTE = "/api/notify-requester"
_KIND = re.compile(r"^[a-z0-9-]{1,32}$")  # a fixed word, as notify.py checks it
DECIDED = (ApprovalStatus.approved, ApprovalStatus.denied)
# How long a notice's answer is kept: as long as asking again works.
REMEMBER = timedelta(minutes=notice_card.RETRY_MINUTES)


def add_routes(app: FastAPI, settings: Settings, chat: Chat) -> None:
    """Register `/api/notify-requester` on the private app."""
    issuer = f"https://login.microsoftonline.com/{settings.tenant_id}/v2.0"
    remembered = Remembered()

    @app.post(ROUTE)
    async def notify_requester(request: Request) -> JSONResponse:  # pyright: ignore[reportUnusedFunction]
        if not token_matches(request.headers.get("authorization"), settings.notify_token_sha256):
            _log("teams_bot.notify_requester_refused", reason="token")
            refusal = problem(401, "unauthorized", "The notify token is missing or wrong.")
            refusal.headers["WWW-Authenticate"] = "Bearer"
            return refusal
        try:
            n = RequesterNotice.model_validate(await request.json())
        except ValueError:  # not JSON, or not a notice: pydantic's error is a ValueError
            _log("teams_bot.notify_requester_refused", reason="body")
            return problem(400, "invalid-notice", "The body isn't a requester notice.")
        if n.status not in DECIDED:
            _log("teams_bot.notify_requester_refused", reason="status")
            return problem(
                400, "invalid-notice", "A notice is only for an approved or denied approval."
            )

        notice = n.noticeId.root
        async with remembered.sending:
            return await _send(n, notice)

    async def _send(n: RequesterNotice, notice: UUID) -> JSONResponse:
        if (first := remembered.get(notice)) is not None:
            return _delivered(notice, first, repeat=True)
        delivery = CardDelivery(delivered=False, refs={})
        try:
            # One budget for every try, so the answer still fits the registry's 10 seconds.
            async with asyncio.timeout(BUDGET_SECONDS):
                for object_id in object_ids(n.recipient, issuer):
                    sent = await chat.send_card(object_id, notice_card.notice(n))
                    if isinstance(sent, NotReachable):
                        continue  # the person's next identity, if they hold one
                    refs = {"conversation": sent.conversation_id, "activity": sent.activity_id}
                    delivery = CardDelivery(delivered=True, refs=refs)
                    break
        except TimeoutError:
            return _failed(notice, "timeout")
        except TeamsUnavailable as error:
            return _failed(notice, str(error))
        except Exception:
            # No `Chat` should raise anything else. Its text isn't logged: a 502, not a 500.
            return _failed(notice, "teams")
        remembered.remember(notice, n.decidedAt + REMEMBER, delivery)
        return _delivered(notice, delivery, repeat=False)


def _delivered(notice: UUID, delivery: CardDelivery, *, repeat: bool) -> JSONResponse:
    _log(
        "teams_bot.notify_requester",
        notice_id=str(notice),
        delivered=delivery.delivered,
        repeat=repeat,
    )
    return JSONResponse(delivery.model_dump())


def _failed(notice: UUID, kind: str) -> JSONResponse:
    """A 502 the registry retries. Nothing is remembered, so the retry sends."""
    # The kind is a fixed word from this module or teams.py, as in notify.py.
    error_kind = kind if _KIND.fullmatch(kind) else "teams"
    _log("teams_bot.notify_requester_failed", notice_id=str(notice), error_kind=error_kind)
    return problem(502, "teams-unavailable", "Teams didn't take the notice.")


def _log(event: str, **fields: str | bool) -> None:
    log.info(json.dumps({"msg": event, **fields}))
