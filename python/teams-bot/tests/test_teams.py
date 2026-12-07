"""The real `Chat`: what it asks of Teams, and how httpx2's errors come out ("The package")."""

import asyncio
import base64
import json
import logging
from collections.abc import Iterator
from types import SimpleNamespace
from typing import Any, cast
from uuid import UUID

import httpx
import httpx2
import pytest
from fastapi import FastAPI
from fastapi.testclient import TestClient
from microsoft_teams.api import AdaptiveCardInvokeActivity, ApiClientSettings
from microsoft_teams.api.auth.cloud_environment import PUBLIC
from microsoft_teams.apps.http.fastapi_adapter import FastAPIAdapter

from auro_models.generated import ApprovalSummary
from auro_teams_bot import teams
from auro_teams_bot.chat import NotReachable, Sent, TeamsUnavailable
from auro_teams_bot.checks import Press
from auro_teams_bot.registry import Decided, Failed, Outcome, Refused, Registry
from auro_teams_bot.settings import Settings

# Fictional values: Northwind is the demo client, and none of these is real.
SETTINGS = Settings(
    tenant_id="northwind-tenant",
    client_id="5eed0000-0000-4000-8000-000000000e01",
    client_secret="northwind-bot-secret",  # noqa: S106
    notify_token_sha256="ab" * 32,
    internal_api_url="http://registry:8081",
    bot_token="northwind-bot-token",  # noqa: S106
)
CARD: dict[str, object] = {"type": "AdaptiveCard", "version": "1.5"}
FAILED = Failed("network")
REQUEST = httpx2.Request("POST", "https://smba.northwind.test/v3/conversations")


def refusal(status: int, code: str | None = None, *, text: str | None = None) -> Exception:
    """A refusal as the SDK's client raises one: httpx2's error, with Teams' body."""
    if text is not None:
        response = httpx2.Response(status, text=text, request=REQUEST)
    else:
        body = {"error": {"code": code, "message": "Jordan Blake jordan-oid"}} if code else {}
        response = httpx2.Response(status, json=body, request=REQUEST)
    return httpx2.HTTPStatusError("refused", request=REQUEST, response=response)


class FakeApp:
    """The SDK's App, as far as `TeamsChat` uses it. Each step raises what it's given."""

    made: "FakeApp"

    def __init__(self, **options: Any) -> None:
        self.options = options
        self.initialized = 0
        self.opened: list[Any] = []
        self.sent: list[tuple[str, Any]] = []
        self.on_open: Exception | None = None
        self.on_send: Exception | None = None
        self.updated: list[tuple[str, str, Any]] = []
        self.on_update: Exception | None = None
        self.api = SimpleNamespace(
            conversations=SimpleNamespace(create=self._create, update_activity=self._update)
        )
        self.handlers: list[Any] = []
        FakeApp.made = self

    def on_card_action(self, handler: Any) -> Any:
        self.handlers.append(handler)
        return handler

    async def initialize(self) -> None:
        self.initialized += 1

    async def _create(self, params: Any) -> Any:
        self.opened.append(params)
        if self.on_open:
            raise self.on_open
        return SimpleNamespace(id="conv-1")

    async def send(self, conversation_id: str, activity: Any) -> Any:
        self.sent.append((conversation_id, activity))
        if self.on_send:
            raise self.on_send
        return SimpleNamespace(id="activity-1")

    async def _update(self, conversation_id: str, activity_id: str, activity: Any) -> Any:
        self.updated.append((conversation_id, activity_id, activity))
        if self.on_update:
            raise self.on_update
        return SimpleNamespace(id=activity_id)


class FakeRegistry:
    """The registry, as `Teams` uses it. It records each press and answers `outcome`."""

    def __init__(self, outcome: Outcome = FAILED) -> None:
        self.outcome = outcome
        self.presses: list[Press] = []

    async def answer(self, press: Press) -> Outcome:
        self.presses.append(press)
        return self.outcome


@pytest.fixture
def registry() -> FakeRegistry:
    return FakeRegistry()


@pytest.fixture
def chat(monkeypatch: pytest.MonkeyPatch, registry: FakeRegistry) -> teams.Teams:
    monkeypatch.setattr(teams, "App", FakeApp)
    return teams.Teams(SETTINGS, FastAPI(), cast(Registry, registry))


def send(chat: teams.Teams) -> Sent | NotReachable:
    return asyncio.run(chat.send_card("jordan-oid", CARD))


def test_the_sdk_is_given_the_cloud_and_the_switch_itself(chat: teams.Teams) -> None:
    options = dict(FakeApp.made.options)
    assert isinstance(options.pop("http_server_adapter"), FastAPIAdapter)
    assert options == {
        "messaging_endpoint": "/api/messages",
        "client_id": SETTINGS.client_id,
        "client_secret": SETTINGS.client_secret,
        "tenant_id": "northwind-tenant",
        "cloud": PUBLIC,
        "service_url": "https://smba.trafficmanager.net/teams",
        "api_client_settings": ApiClientSettings(oauth_url="https://token.botframework.com"),
        "dangerously_allow_unauthenticated_requests": False,
    }


def test_the_environment_cant_move_where_cards_go(monkeypatch: pytest.MonkeyPatch) -> None:
    # The real SDK reads SERVICE_URL and CLOUD when it's given neither.
    monkeypatch.setenv("SERVICE_URL", "https://evil.example/teams")
    monkeypatch.setenv("CLOUD", "China")
    monkeypatch.setenv("OAUTH_URL", "https://evil.example/token")
    monkeypatch.setenv("DANGEROUSLY_ALLOW_UNAUTHENTICATED_REQUESTS", "true")

    made = teams.Teams(SETTINGS, FastAPI(), cast(Registry, FakeRegistry()))
    app = made._app  # pyright: ignore[reportPrivateUsage]

    assert app.api.service_url == "https://smba.trafficmanager.net/teams"
    assert app.cloud is PUBLIC
    assert app.options.api_client_settings == ApiClientSettings(
        oauth_url="https://token.botframework.com"
    )
    assert app.options.dangerously_allow_unauthenticated_requests is False


def test_a_card_opens_the_chat_by_object_id_then_sends(chat: teams.Teams) -> None:
    assert send(chat) == Sent(conversation_id="conv-1", activity_id="activity-1")

    app = FakeApp.made
    opened = app.opened[0]
    assert [member.id for member in opened.members] == ["jordan-oid"]
    assert opened.tenant_id == "northwind-tenant"
    assert opened.channel_data == {"tenant": {"id": "northwind-tenant"}}
    conversation_id, message = app.sent[0]
    assert conversation_id == "conv-1"
    assert [(a.content_type, a.content) for a in message.attachments] == [
        ("application/vnd.microsoft.card.adaptive", CARD)
    ]


def test_the_sdk_is_set_up_once(chat: teams.Teams) -> None:
    async def twice() -> None:
        await asyncio.gather(chat.send_card("jordan-oid", CARD), chat.send_card("priya-oid", CARD))

    asyncio.run(twice())

    assert FakeApp.made.initialized == 1


@pytest.mark.parametrize(
    ("error", "reason"),
    [
        # What Teams answered on the demo tenant on 18 Nov (deviations.md, task 0.3).
        (refusal(403, "BadArgument"), "not-installed"),
        (refusal(403, "ForbiddenOperationException"), "not-installed"),
        (refusal(403), "not-installed"),
        (refusal(400, "MemberNotFoundInConversation"), "no-such-person"),
        (refusal(404), "no-such-person"),
    ],
)
def test_a_person_teams_cant_reach(chat: teams.Teams, error: Exception, reason: str) -> None:
    FakeApp.made.on_open = error

    assert send(chat) == NotReachable(reason=reason)  # pyright: ignore[reportArgumentType]
    assert FakeApp.made.sent == []


def test_a_person_who_blocked_the_bot_after_the_chat_opened(chat: teams.Teams) -> None:
    FakeApp.made.on_send = refusal(403, "ConversationBlockedByUser")

    assert send(chat) == NotReachable(reason="not-installed")


@pytest.mark.parametrize(
    ("error", "kind"),
    [
        (refusal(429), "throttled"),
        (refusal(500), "teams-5xx"),
        (refusal(503, text="<html>bad gateway</html>"), "teams-5xx"),
        # The body's code counts only on a 400: a fault that names it is still retried.
        (refusal(500, "MemberNotFoundInConversation"), "teams-5xx"),
        (refusal(429, "MemberNotFoundInConversation"), "throttled"),
        (refusal(401), "teams-refused"),
        (refusal(400, "BadArgument"), "teams-refused"),
        (refusal(400, text="not json"), "teams-refused"),
        (httpx2.ReadTimeout("slow", request=REQUEST), "timeout"),
        (httpx2.ConnectTimeout("slow", request=REQUEST), "timeout"),
        (httpx2.ConnectError("down", request=REQUEST), "network"),
        # Entra refusing the bot's credential: the SDK raises a ValueError that holds ids.
        (ValueError("AADSTS7000215: Invalid client secret for app 5eed0000"), "teams-error"),
    ],
)
@pytest.mark.parametrize("step", ["on_open", "on_send"])
def test_teams_failing_is_one_fixed_word(
    chat: teams.Teams, error: Exception, kind: str, step: str
) -> None:
    setattr(FakeApp.made, step, error)

    with pytest.raises(TeamsUnavailable) as raised:
        send(chat)

    assert str(raised.value) == kind
    # Nothing of Teams' or Entra's own words travels with it.
    assert raised.value.__cause__ is None
    assert raised.value.__suppress_context__


def update(chat: teams.Teams) -> Sent | NotReachable:
    return asyncio.run(chat.update_card("conv-1", "activity-1", CARD))


def test_an_update_replaces_the_card_teams_named(chat: teams.Teams) -> None:
    assert update(chat) == Sent(conversation_id="conv-1", activity_id="activity-1")

    app = FakeApp.made
    assert app.initialized == 1
    assert app.opened == []
    conversation_id, activity_id, message = app.updated[0]
    assert (conversation_id, activity_id) == ("conv-1", "activity-1")
    assert [(a.content_type, a.content) for a in message.attachments] == [
        ("application/vnd.microsoft.card.adaptive", CARD)
    ]


@pytest.mark.parametrize(
    ("error", "kind"),
    [
        # What Teams answered on the demo tenant on 1 Dec (AURO-193's deviations.md): it
        # refused a card the bot deleted, and took the update after "Remove chat
        # history" and after the app was removed, so neither has a refusal to map.
        (refusal(403, "ActivityDeletedInConversation"), None),
        (refusal(403, "BadArgument"), "teams-refused"),
        (refusal(403), "teams-refused"),
        (refusal(404), "teams-refused"),
        (refusal(500, "ActivityDeletedInConversation"), "teams-5xx"),
        (refusal(429), "throttled"),
        (refusal(500), "teams-5xx"),
        (httpx2.ReadTimeout("slow", request=REQUEST), "timeout"),
        (httpx2.ConnectError("down", request=REQUEST), "network"),
        (ValueError("AADSTS7000215: Invalid client secret for app 5eed0000"), "teams-error"),
    ],
)
def test_how_teams_refuses_an_update(chat: teams.Teams, error: Exception, kind: str | None) -> None:
    FakeApp.made.on_update = error

    if kind is None:
        assert update(chat) == NotReachable(reason="no-such-card")
        return
    with pytest.raises(TeamsUnavailable) as raised:
        update(chat)
    assert str(raised.value) == kind
    assert raised.value.__cause__ is None
    assert raised.value.__suppress_context__


def test_httpx_errors_are_not_the_sdks() -> None:
    # The SDK's client is httpx2. Catching httpx's classes would miss every refusal.
    assert not issubclass(httpx2.HTTPStatusError, httpx.HTTPError)


# --- The press handler --------------------------------------------------------------

NOTIFICATION = "0193a6f0-29a1-7c00-8000-000000000e10"
PRESS = Press(
    verb="approve",
    notification_id=UUID(NOTIFICATION),
    object_id="jordan-oid",
    answer_ref="act-1",
    conversation_ref="conv-1",
)
IDS = {
    "notification_id": NOTIFICATION,
    "verb": "approve",
    "answer_ref": "act-1",
    "conversation_ref": "conv-1",
}
SUMMARY = ApprovalSummary.model_validate(
    {
        "id": "0193a6f0-29a1-7c00-8000-000000000e11",
        "status": "approved",
        "requestedAt": "2026-11-18T10:00:00Z",
        "expiresAt": "2026-11-18T11:00:00Z",
        "decidedAt": "2026-11-18T10:05:00Z",
        "decidedBy": {
            "id": "0193a6f0-29a1-7c00-8000-000000000e12",
            "type": "person",
            "displayName": "Jordan Blake",
        },
        "actor": {
            "id": "0193a6f0-29a1-7c00-8000-000000000e13",
            "type": "agent",
            "displayName": "Applicant helper",
        },
        "action": "write",
        "canDecide": False,
    }
)


def activity(**changes: Any) -> Any:
    """An adaptiveCard/action invoke as Teams sends one from a one-to-one chat."""
    body: dict[str, Any] = {
        "type": "invoke",
        "name": "adaptiveCard/action",
        "id": "act-1",
        "channelId": "msteams",
        "serviceUrl": "https://smba.northwind.test/amer/",
        "from": {"id": "29:jordan", "aadObjectId": "jordan-oid"},
        "recipient": {"id": "28:bot"},
        "conversation": {"id": "conv-1", "tenantId": "northwind-tenant"},
        "channelData": {"tenant": {"id": "northwind-tenant"}},
        "value": {
            "action": {
                "type": "Action.Execute",
                "verb": "approve",
                "data": {"notificationId": NOTIFICATION},
            }
        },
        **changes,
    }
    return AdaptiveCardInvokeActivity.model_validate({k: v for k, v in body.items() if v})


def pressed(chat: teams.Teams, invoke: Any) -> dict[str, Any]:
    (handler,) = FakeApp.made.handlers
    return asyncio.run(handler(SimpleNamespace(activity=invoke)))


def events(caplog: pytest.LogCaptureFixture) -> list[dict[str, object]]:
    """The bot's own lines. The SDK logs its refusals too, in its own words."""
    own = [r for r in caplog.records if r.name.startswith("auro_teams_bot")]
    return [json.loads(record.getMessage()) for record in own]


def test_a_press_goes_to_the_registry_as_teams_gave_it(
    chat: teams.Teams, registry: FakeRegistry
) -> None:
    pressed(chat, activity())

    assert registry.presses == [PRESS]


@pytest.mark.parametrize(
    ("changes", "check"),
    [
        ({"channelId": "webchat"}, "channel"),
        # The SDK fills in "msteams" for an activity that names no channel.
        ({"channelId": None}, "channel"),
        ({"conversation": {"id": "conv-1", "tenantId": "fabrikam-tenant"}}, "tenant"),
        ({"channelData": {"tenant": {"id": "fabrikam-tenant"}}}, "tenant"),
        ({"from": {"id": "29:jordan"}}, "from"),
    ],
)
def test_a_press_that_fails_a_check_reaches_nothing(
    chat: teams.Teams,
    registry: FakeRegistry,
    caplog: pytest.LogCaptureFixture,
    changes: dict[str, Any],
    check: str,
) -> None:
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        answer = pressed(chat, activity(**changes))

    assert registry.presses == []
    assert (answer["statusCode"], answer["type"]) == (400, "application/vnd.microsoft.error")
    assert events(caplog) == [{"msg": "teams_bot.invoke_refused", "check": check}]


def test_the_registrys_yes_replaces_the_card_with_no_buttons(
    chat: teams.Teams, registry: FakeRegistry, caplog: pytest.LogCaptureFixture
) -> None:
    registry.outcome = Decided(SUMMARY)
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        answer = pressed(chat, activity())

    assert answer["type"] == "application/vnd.microsoft.card.adaptive"
    shown = json.dumps(answer["value"])
    assert "Approved" in shown and "Jordan Blake" in shown and "Applicant helper" in shown
    assert "actions" not in answer["value"]
    assert events(caplog) == [{"msg": "teams_bot.answer", **IDS, "status": 200, "type": "approved"}]


@pytest.mark.parametrize(
    ("outcome", "replaces", "says", "logged"),
    [
        (Refused("not-an-approver", 403), False, "sent to you", (403, "not-an-approver")),
        (Refused("already-decided", 409), True, "already decided", (409, "already-decided")),
        (Refused("expired", 409), True, "expired", (409, "expired")),
        (Failed("failed", 500), False, "wasn't recorded", (500, "failed")),
        (Failed("bad-answer", 200), False, "wasn't recorded", (200, "bad-answer")),
    ],
)
def test_what_the_person_sees_for_each_answer(
    chat: teams.Teams,
    registry: FakeRegistry,
    caplog: pytest.LogCaptureFixture,
    outcome: Outcome,
    replaces: bool,
    says: str,
    logged: tuple[int, str],
) -> None:
    registry.outcome = outcome
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        answer = pressed(chat, activity())

    card = "application/vnd.microsoft.card.adaptive"
    assert (answer["type"] == card) is replaces
    assert says in json.dumps(answer["value"]).lower()
    assert "Action.Execute" not in json.dumps(answer["value"])
    assert events(caplog) == [
        {"msg": "teams_bot.answer", **IDS, "status": logged[0], "type": logged[1]}
    ]


def test_no_answer_from_the_registry_leaves_the_card_and_logs_no_refs(
    chat: teams.Teams, registry: FakeRegistry, caplog: pytest.LogCaptureFixture
) -> None:
    registry.outcome = Failed("timeout")
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        answer = pressed(chat, activity())

    assert answer["type"] == "application/vnd.microsoft.activity.message"
    assert events(caplog) == [
        {
            "msg": "teams_bot.answer_failed",
            "notification_id": NOTIFICATION,
            "verb": "approve",
            "error_kind": "timeout",
        }
    ]


def test_no_line_holds_who_pressed(
    chat: teams.Teams, registry: FakeRegistry, caplog: pytest.LogCaptureFixture
) -> None:
    registry.outcome = Decided(SUMMARY)
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        pressed(chat, activity())
        pressed(chat, activity(channelId="webchat"))

    assert "jordan" not in caplog.text.lower()


# --- The issuer gate, on the real SDK -------------------------------------------------


def unsigned(**claims: object) -> str:
    """A token nobody signed. The gate reads its issuer and refuses, so no key is fetched."""

    def part(value: object) -> str:
        return base64.urlsafe_b64encode(json.dumps(value).encode()).rstrip(b"=").decode()

    return f"{part({'alg': 'RS256', 'kid': 'k'})}.{part(claims)}.c2ln"


@pytest.fixture
def public() -> Iterator[TestClient]:
    app = FastAPI()
    teams.Teams(SETTINGS, app, cast(Registry, FakeRegistry()))
    with TestClient(app) as client:
        yield client


@pytest.mark.parametrize(
    "authorization",
    [
        f"Bearer {unsigned(iss='https://login.microsoftonline.com/northwind-tenant/v2.0')}",
        f"Bearer {unsigned(iss='https://sts.windows.net/northwind-tenant/')}",
        f"Bearer {unsigned(iss='https://api.botframework.com/')}",  # not exactly the issuer
        f"Bearer {unsigned(iss=['https://api.botframework.com'])}",
        f"Bearer {unsigned(aud='no issuer at all')}",
        "Bearer not-a-token",
        "Bearer a.b.c",
        "Bearer ",
    ],
)
def test_a_token_that_isnt_the_bot_frameworks_never_reaches_the_sdk(
    public: TestClient, caplog: pytest.LogCaptureFixture, authorization: str
) -> None:
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        response = public.post("/api/messages", json={}, headers={"Authorization": authorization})

    assert (response.status_code, response.json()) == (401, {"error": "Unauthorized"})
    assert events(caplog) == [{"msg": "teams_bot.invoke_refused", "check": "issuer"}]


def test_two_authorization_headers_are_refused(public: TestClient) -> None:
    good = f"Bearer {unsigned(iss='https://api.botframework.com')}"
    entra = f"Bearer {unsigned(iss='https://login.microsoftonline.com/northwind-tenant/v2.0')}"

    for pair in ((good, entra), (entra, good)):
        headers = [("Authorization", pair[0]), ("Authorization", pair[1])]
        assert public.post("/api/messages", json={}, headers=headers).status_code == 401


def test_no_token_is_left_to_the_sdk_which_refuses_it(
    public: TestClient, caplog: pytest.LogCaptureFixture
) -> None:
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        response = public.post("/api/messages", json={})

    assert response.status_code == 401
    assert events(caplog) == []


def test_the_gate_is_only_on_the_messaging_endpoint(public: TestClient) -> None:
    assert public.get("/elsewhere", headers={"Authorization": "Bearer a.b.c"}).status_code == 404
