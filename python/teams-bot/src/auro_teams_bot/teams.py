"""Teams itself: the one module that imports the SDK (AURO-29 design.md, "The package").

`Teams` puts the SDK on the public app. It refuses a token that isn't the Bot
Framework's before the SDK sees it, takes an approver's press, and is the real
`Chat` that sends a card and replaces one. It opens the approver's one-to-one chat from their
Entra object id on every send and keeps no map of people to conversations
(decision 5), because opening a chat that exists returns the same one.

The SDK's HTTP errors are httpx2's, not httpx's, so those are the ones caught
here. Nothing from Teams or Entra is passed on, and the bot logs none of it: an
error becomes one fixed word. The SDK itself logs Entra's description of a
refused credential once, which holds ids only.
"""

import asyncio
import base64
import contextlib
import json
import logging
from collections.abc import AsyncGenerator, Awaitable, Callable
from typing import Any, cast

import httpx2
from fastapi import FastAPI, Request, Response
from fastapi.responses import JSONResponse
from microsoft_teams.api import (
    Account,
    AdaptiveCardInvokeActivity,
    ApiClientSettings,
    Attachment,
    CreateConversationParams,
    MessageActivityInput,
)
from microsoft_teams.api.auth.cloud_environment import PUBLIC, CloudEnvironment
from microsoft_teams.apps import ActivityContext, App
from microsoft_teams.apps.http.fastapi_adapter import FastAPIAdapter

from auro_teams_bot import card as cards
from auro_teams_bot import checks
from auro_teams_bot.chat import NotReachable, Sent, TeamsUnavailable
from auro_teams_bot.registry import Decided, Failed, Outcome, Refused, Registry
from auro_teams_bot.settings import Settings

log = logging.getLogger(__name__)

MESSAGES = "/api/messages"
CARD_TYPE = "application/vnd.microsoft.card.adaptive"
MESSAGE_TYPE = "application/vnd.microsoft.activity.message"
ERROR_TYPE = "application/vnd.microsoft.error"
# Where the bot opens a chat and sends a card: Teams' global endpoint, which is the
# SDK's own default. Named here so SERVICE_URL in the environment can't move it.
SERVICE_URL = "https://smba.trafficmanager.net/teams"
# What Teams answers for an object id that belongs to nobody (deviations.md, task 0.3).
_NO_SUCH_PERSON = "MemberNotFoundInConversation"
# What Teams answers for an update to a card the bot deleted (AURO-193's deviations.md).
_NO_SUCH_CARD = "ActivityDeletedInConversation"
_BEARER = "Bearer "

type Json = dict[str, object]


class Teams:
    """The SDK on the public app: the issuer gate, an approver's press, and the real `Chat`."""

    def __init__(
        self,
        settings: Settings,
        public: FastAPI,
        registry: Registry,
        cloud: CloudEnvironment | None = None,
    ) -> None:
        self._tenant_id = settings.tenant_id
        self._registry = registry
        # Everything the SDK would read from the environment is passed here, so CLOUD,
        # SERVICE_URL, OAUTH_URL and DANGEROUSLY_ALLOW_UNAUTHENTICATED_REQUESTS change
        # nothing, whether a deployment or a .env file sets them.
        cloud = cloud or PUBLIC
        adapter = FastAPIAdapter(app=public)
        self._app = App(
            client_id=settings.client_id,
            client_secret=settings.client_secret,
            tenant_id=settings.tenant_id,
            cloud=cloud,
            service_url=SERVICE_URL,
            api_client_settings=ApiClientSettings(oauth_url=cloud.token_service_url),
            dangerously_allow_unauthenticated_requests=False,
            http_server_adapter=adapter,
            messaging_endpoint=MESSAGES,
        )
        self._starting = asyncio.Lock()
        self._started = False
        self._app.on_card_action(self._pressed)
        # The SDK registers POST /api/messages when it's set up, which is in the public
        # app's lifespan. The gate is added now, so it's in front from the first request.
        adapter.lifespans.append(self._lifespan)
        public.middleware("http")(_issuer_gate(cloud.token_issuer))

    async def send_card(self, object_id: str, card: dict[str, object]) -> Sent | NotReachable:
        try:
            await self._start()
            conversation = await self._app.api.conversations.create(
                CreateConversationParams(
                    members=[Account(id=object_id)],
                    tenant_id=self._tenant_id,
                    channel_data={"tenant": {"id": self._tenant_id}},
                )
            )
            message = MessageActivityInput().add_attachments(
                Attachment(content_type=CARD_TYPE, content=card)
            )
            sent = await self._app.send(conversation.id, message)
        except httpx2.HTTPStatusError as error:
            return _refused(error)
        except httpx2.TimeoutException:
            raise TeamsUnavailable("timeout") from None
        except httpx2.HTTPError:
            raise TeamsUnavailable("network") from None
        except Exception:
            # Entra's refusal of the bot's credential arrives as a ValueError, and the
            # cause isn't passed on. The SDK logs Entra's description once, which holds
            # ids only, and is the line that says the secret expired.
            raise TeamsUnavailable("teams-error") from None
        return Sent(conversation_id=conversation.id, activity_id=sent.id)

    async def update_card(
        self, conversation_id: str, activity_id: str, card: dict[str, object]
    ) -> Sent | NotReachable:
        """Put `card` in place of one the bot sent. The SDK's `activities()` accessor is
        deprecated, so this is its flattened `update_activity` (AURO-193)."""
        message = MessageActivityInput().add_attachments(
            Attachment(content_type=CARD_TYPE, content=card)
        )
        try:
            await self._start()
            await self._app.api.conversations.update_activity(conversation_id, activity_id, message)
        except httpx2.HTTPStatusError as error:
            return _update_refused(error)
        except httpx2.TimeoutException:
            raise TeamsUnavailable("timeout") from None
        except httpx2.HTTPError:
            raise TeamsUnavailable("network") from None
        except Exception:
            # As for a send: Entra's refusal of the credential is never passed on.
            raise TeamsUnavailable("teams-error") from None
        return Sent(conversation_id=conversation_id, activity_id=activity_id)

    async def _pressed(self, ctx: ActivityContext[AdaptiveCardInvokeActivity]) -> Any:
        """An `adaptiveCard/action` invoke whose token the gate and the SDK both accepted."""
        activity = ctx.activity
        data = channel_data.tenant if (channel_data := activity.channel_data) else None
        invoke = checks.Invoke(
            # The SDK fills in "msteams" for an activity that names no channel, so one
            # that didn't set it counts as naming none.
            channel=activity.channel_id if "channel_id" in activity.model_fields_set else None,
            tenants=(activity.conversation.tenant_id, data.id if data else None),
            object_id=activity.from_.aad_object_id,
            verb=activity.value.action.verb,
            data=activity.value.action.data,
            activity_id=activity.id,
            conversation_id=activity.conversation.id,
        )
        try:
            press = checks.press(invoke, self._tenant_id)
        except checks.Refused as refused:
            _log_refused(refused.check)
            return _error("This card can't be answered here.")
        return _answer(press, await self._registry.answer(press))

    @contextlib.asynccontextmanager
    async def _lifespan(self, _: object) -> AsyncGenerator[None]:
        await self._start()
        yield

    async def _start(self) -> None:
        """Set the SDK up once: before the public app serves, or before the first send,
        whichever comes first. It calls no network."""
        async with self._starting:
            if not self._started:
                await self._app.initialize()
                self._started = True


def _issuer_gate(
    token_issuer: str,
) -> Callable[[Request, Callable[[Request], Awaitable[Response]]], Awaitable[Response]]:
    """Middleware that answers 401 to a token whose issuer isn't the Bot Framework's,
    before the SDK sees it.

    Without it the SDK sends a token issued by Entra down a second path, for Agent
    365, which checks any tenant's keys and no `serviceUrl`. The claim is read
    unverified, which is safe because this can only refuse: the SDK still verifies
    everything that gets through. A request with no bearer token is left to the SDK,
    which answers 401.
    """

    async def gate(
        request: Request, call_next: Callable[[Request], Awaitable[Response]]
    ) -> Response:
        if request.url.path == MESSAGES:
            # The token is read as the SDK's adapter reads it, so the two can't check
            # different ones. A request that carries two is refused outright.
            authorization = dict(request.headers).get("authorization", "")
            twice = len(request.headers.getlist("authorization")) > 1
            bearer = authorization.startswith(_BEARER)
            if twice or (bearer and _issuer(authorization) != token_issuer):
                _log_refused("issuer")
                return JSONResponse({"error": "Unauthorized"}, status_code=401)
        return await call_next(request)

    return gate


def _issuer(authorization: str) -> str | None:
    """The `iss` claim of a bearer token, unverified, or None when it can't be read."""
    parts = authorization.removeprefix(_BEARER).split(".")
    if len(parts) != 3:
        return None
    try:
        payload = parts[1] + "=" * (-len(parts[1]) % 4)
        claims = cast(object, json.loads(base64.urlsafe_b64decode(payload)))
    except ValueError:
        return None
    issuer = cast(dict[str, object], claims).get("iss") if isinstance(claims, dict) else None
    return issuer if isinstance(issuer, str) else None


def _log_refused(check: str) -> None:
    _log("teams_bot.invoke_refused", check=check)


def _log(event: str, **fields: str | int) -> None:
    log.info(json.dumps({"msg": event, **fields}))


def _answer(press: checks.Press, outcome: Outcome) -> Json:
    """What the person who pressed sees, and the one line that says what happened. The
    card is replaced only when the registry's answer settles it: otherwise it stays, so
    they can press again or go to the inbox."""
    ids = {
        "notification_id": str(press.notification_id),
        "verb": press.verb,
        "answer_ref": press.answer_ref,
        "conversation_ref": press.conversation_ref,
    }
    match outcome:
        case Decided(summary):
            _log("teams_bot.answer", **ids, status=200, type=summary.status.value)
            return _replace(cards.decided(summary))
        case Refused(kind, status):
            _log("teams_bot.answer", **ids, status=status, type=kind)
            if kind == "not-an-approver":
                return _message("This approval wasn't sent to you, so your answer doesn't count.")
            return _replace(cards.expired() if kind == "expired" else cards.already_decided())
        case Failed(error_kind, status):
            if status:
                _log("teams_bot.answer", **ids, status=status, type=error_kind)
            else:
                failed = {"notification_id": ids["notification_id"], "verb": press.verb}
                _log("teams_bot.answer_failed", **failed, error_kind=error_kind)
            return _message(
                "Your answer wasn't recorded. Try again, or use the approvals inbox in Auro."
            )


def _replace(card: Json) -> Json:
    """An invoke's answer that puts `card` in place of the one that was pressed."""
    return {"statusCode": 200, "type": CARD_TYPE, "value": card}


def _message(text: str) -> Json:
    """An invoke's answer that shows the person a message and leaves the card in place."""
    return {"statusCode": 200, "type": MESSAGE_TYPE, "value": text}


def _error(text: str) -> Json:
    """An invoke's answer for a press the bot refused."""
    return {"statusCode": 400, "type": ERROR_TYPE, "value": {"code": "BadRequest", "message": text}}


def _refused(error: httpx2.HTTPStatusError) -> NotReachable:
    """A person Teams can't reach, or `TeamsUnavailable` for a refusal worth a retry."""
    status = error.response.status_code
    if status == 403:
        # The app isn't installed for them, or they blocked it. Teams' code for the
        # first is BadArgument, not the one its docs give, so the status decides.
        return NotReachable(reason="not-installed")
    if status == 404 or (status == 400 and _code(error.response) == _NO_SUCH_PERSON):
        return NotReachable(reason="no-such-person")
    if status == 429:
        raise TeamsUnavailable("throttled") from None
    raise TeamsUnavailable("teams-5xx" if status >= 500 else "teams-refused") from None


def _update_refused(error: httpx2.HTTPStatusError) -> NotReachable:
    """A card Teams can no longer change, or `TeamsUnavailable` for anything else. Of
    AURO-193's spike's four cases, Teams refused only a card the bot deleted, so any
    other refusal is retried until the registry's hour runs out."""
    status = error.response.status_code
    if status == 403 and _code(error.response) == _NO_SUCH_CARD:
        return NotReachable(reason="no-such-card")
    if status == 429:
        raise TeamsUnavailable("throttled") from None
    raise TeamsUnavailable("teams-5xx" if status >= 500 else "teams-refused") from None


def _code(response: httpx2.Response) -> str | None:
    """Teams' error code from a refusal's body, when it has one."""
    try:
        body = cast(object, response.json())
    except ValueError:
        return None
    if not isinstance(body, dict):
        return None
    error = cast(dict[str, object], body).get("error")
    code = cast(dict[str, object], error).get("code") if isinstance(error, dict) else None
    return code if isinstance(code, str) else None
