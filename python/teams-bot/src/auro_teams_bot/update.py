"""`POST /api/update-card`, on the private listener (AURO-193 design.md, "The bot").

Once an approval closes, the registry posts a `CardUpdate` for each card it
delivered, and the bot puts the outcome in place of that card's buttons. It's
`/api/notify`'s token, listener and budget. The bot remembers no update, because a
repeat replaces the card with the same one (decision 4).
"""

import asyncio
import json
import logging
import re
from uuid import UUID

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

from auro_models.generated import ApprovalStatus, CardDelivery, CardUpdate
from auro_teams_bot import card as cards
from auro_teams_bot.chat import Chat, NotReachable, TeamsUnavailable
from auro_teams_bot.notify import BUDGET_SECONDS, problem, token_matches
from auro_teams_bot.settings import Settings

log = logging.getLogger(__name__)

ROUTE = "/api/update-card"
_KIND = re.compile(r"^[a-z0-9-]{1,32}$")  # a fixed word, as notify.py checks it
CLOSED = (ApprovalStatus.approved, ApprovalStatus.denied, ApprovalStatus.expired)


def add_routes(app: FastAPI, settings: Settings, chat: Chat) -> None:
    """Register `/api/update-card` on the private app."""

    @app.post(ROUTE)
    async def update_card(request: Request) -> JSONResponse:  # pyright: ignore[reportUnusedFunction]
        if not token_matches(request.headers.get("authorization"), settings.notify_token_sha256):
            _log("teams_bot.update_card_refused", reason="token")
            refusal = problem(401, "unauthorized", "The notify token is missing or wrong.")
            refusal.headers["WWW-Authenticate"] = "Bearer"
            return refusal
        try:
            u = CardUpdate.model_validate(await request.json())
        except ValueError:  # not JSON, or not an update: pydantic's error is a ValueError
            _log("teams_bot.update_card_refused", reason="body")
            return problem(400, "invalid-update", "The body isn't a card's update.")
        if u.status not in CLOSED:
            _log("teams_bot.update_card_refused", reason="status")
            return problem(
                400,
                "invalid-update",
                "An update is only for an approved, denied or expired approval.",
            )
        conversation, activity = u.refs.get("conversation"), u.refs.get("activity")
        if not conversation or not activity:
            _log("teams_bot.update_card_refused", reason="refs")
            return problem(400, "invalid-update", "The update's refs don't name a card.")

        notification = u.notificationId.root
        card = cards.expired() if u.status is ApprovalStatus.expired else cards.decided(u)
        try:
            # The same budget as a send, so the answer fits the registry's 10 seconds.
            async with asyncio.timeout(BUDGET_SECONDS):
                result = await chat.update_card(conversation, activity, card)
        except TimeoutError:
            return _failed(notification, "timeout")
        except TeamsUnavailable as error:
            return _failed(notification, str(error))
        except Exception:
            # No `Chat` should raise anything else. Its text isn't logged: a 502, not a 500.
            return _failed(notification, "teams")
        # The request's refs either way, as the card is the one they name.
        delivery = CardDelivery(delivered=not isinstance(result, NotReachable), refs=u.refs)
        _log(
            "teams_bot.update_card", notification_id=str(notification), delivered=delivery.delivered
        )
        return JSONResponse(delivery.model_dump())


def _failed(notification: UUID, kind: str) -> JSONResponse:
    """A 502 the registry retries until its hour runs out."""
    # The kind is a fixed word from this module or teams.py, as in notify.py.
    error_kind = kind if _KIND.fullmatch(kind) else "teams"
    _log("teams_bot.update_card_failed", notification_id=str(notification), error_kind=error_kind)
    return problem(502, "teams-unavailable", "Teams didn't take the card's update.")


def _log(event: str, **fields: str | bool) -> None:
    log.info(json.dumps({"msg": event, **fields}))
