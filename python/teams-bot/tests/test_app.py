"""The two listeners' routes, and the notify token's gate (design.md, "The bot's endpoints")."""

import asyncio
import hashlib
import json
import logging
from typing import ClassVar

import pytest
import uvicorn
from fastapi.testclient import TestClient

from auro_teams_bot import __version__
from auro_teams_bot import app as bot
from auro_teams_bot.app import Listeners, build, serve
from auro_teams_bot.notify import token_matches
from auro_teams_bot.settings import OWN, Listen, Settings

# Fictional values: Northwind is the demo client, and none of these is real.
NOTIFY_TOKEN = "northwind-notify-token"  # noqa: S105
NOTIFY_HASH = hashlib.sha256(NOTIFY_TOKEN.encode()).hexdigest()
HEALTH = {"status": "ok", "service": "teams-bot", "version": __version__}
CARD = {
    "notificationId": "0193a6f0-29a1-7c00-8000-000000000b10",
    "approvalId": "0193a6f0-29a1-7c00-8000-000000000b11",
    "recipient": [
        {"issuer": "https://login.microsoftonline.com/northwind-tenant/v2.0", "subject": "jordan"}
    ],
    "actor": {
        "id": "0193a6f0-29a1-7c00-8000-000000000b12",
        "type": "agent",
        "displayName": "Applicant helper",
    },
    "action": "write",
    "resource": {
        "id": "0193a6f0-29a1-7c00-8000-000000000b13",
        "type": "system",
        "displayName": "Case system",
    },
    "rule": {"id": "0193a6f0-29a1-7c00-8000-000000000b14", "key": "case-writes-need-approval"},
    "reason": "Writes to the case system need a Finance lead's approval.",
    "requestedAt": "2026-11-18T10:00:00Z",
    "expiresAt": "2026-11-18T11:00:00Z",
    "inboxUrl": "https://auro.northwind.test/approvals",
}


def configured() -> Listeners:
    settings = Settings.from_env(
        {
            "ENTRA_TENANT_ID": "northwind-tenant",
            "TEAMS_BOT_CLIENT_ID": "5eed0000-0000-4000-8000-000000000b01",
            "TEAMS_BOT_CLIENT_SECRET": "northwind-bot-secret",
            "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256": NOTIFY_HASH,
            "AURO_INTERNAL_API_URL": "http://registry:8081",
            "AURO_TEAMS_BOT_TOKEN": "northwind-bot-token",
        }
    )
    assert settings is not None
    return build(settings)


def bearer(token: str = NOTIFY_TOKEN) -> dict[str, str]:
    return {"Authorization": f"Bearer {token}"}


def refusals(caplog: pytest.LogCaptureFixture) -> list[dict[str, object]]:
    return [json.loads(record.getMessage()) for record in caplog.records]


# What FastAPI serves by default, which the bot turns off.
FASTAPI_DEFAULTS = ("/docs", "/redoc", "/openapi.json", "/docs/oauth2-redirect")


def test_unconfigured_serves_health_and_nothing_else() -> None:
    listeners = build(None)

    for app in (listeners.public, listeners.private):
        with TestClient(app) as client:
            assert client.get("/healthz").json() == HEALTH
            assert client.post("/api/notify", json=CARD, headers=bearer()).status_code == 404
            assert client.post("/api/messages", json={}).status_code == 404
            assert [client.get(path).status_code for path in FASTAPI_DEFAULTS] == [404] * 4


def test_configured_serves_no_docs_or_route_list_either() -> None:
    listeners = configured()

    for app in (listeners.public, listeners.private):
        with TestClient(app) as client:
            assert [client.get(path).status_code for path in FASTAPI_DEFAULTS] == [404] * 4


def test_configured_serves_health_on_both() -> None:
    listeners = configured()

    for app in (listeners.public, listeners.private):
        with TestClient(app) as client:
            assert client.get("/healthz").json() == HEALTH


def test_notify_is_not_on_the_public_listener() -> None:
    with TestClient(configured().public) as client:
        assert client.post("/api/notify", json=CARD, headers=bearer()).status_code == 404


@pytest.mark.parametrize(
    "headers",
    [
        {},
        bearer("northwind-not-the-token"),
        {"Authorization": NOTIFY_TOKEN},  # no scheme
        {"Authorization": f"Basic {NOTIFY_TOKEN}"},
        {"Authorization": f"bearer{NOTIFY_TOKEN}"},
        {"Authorization": "Bearer "},
    ],
)
def test_notify_refuses_without_the_token(
    headers: dict[str, str], caplog: pytest.LogCaptureFixture
) -> None:
    with caplog.at_level(logging.INFO, "auro_teams_bot"), TestClient(configured().private) as c:
        response = c.post("/api/notify", json=CARD, headers=headers)

    assert response.status_code == 401
    assert response.headers["content-type"] == "application/problem+json"
    assert response.headers["www-authenticate"] == "Bearer"
    assert response.json()["type"] == "unauthorized"
    assert refusals(caplog) == [{"msg": "teams_bot.notify_refused", "reason": "token"}]


@pytest.mark.parametrize(
    "body",
    [b"not json", b"[]", b'{"notificationId": "not-a-uuid"}', b"\xff\xfe"],
)
def test_notify_refuses_a_body_that_is_not_a_card(
    body: bytes, caplog: pytest.LogCaptureFixture
) -> None:
    with caplog.at_level(logging.INFO, "auro_teams_bot"), TestClient(configured().private) as c:
        response = c.post("/api/notify", content=body, headers=bearer())

    assert response.status_code == 400
    assert response.json() == {
        "type": "invalid-card",
        "status": 400,
        "title": "The body isn't an approval card.",
    }
    assert refusals(caplog) == [{"msg": "teams_bot.notify_refused", "reason": "body"}]


def test_the_token_is_checked_before_the_body() -> None:
    with TestClient(configured().private) as client:
        assert client.post("/api/notify", content=b"not json").status_code == 401


def test_without_a_chat_the_real_one_is_built_with_no_network_call() -> None:
    with TestClient(configured().private) as client:
        assert client.post("/api/notify", json=CARD).status_code == 401


def test_main_reads_the_environment_before_the_sdk_can_change_it(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    served: list[Listen] = []

    def build_as_the_sdk_import_does(settings: Settings | None) -> Listeners:
        # Importing the SDK loads a .env file into os.environ. This stands in for one.
        monkeypatch.setenv("PORT", "1")
        monkeypatch.setenv("TEAMS_BOT_CLIENT_ID", "from-a-dotenv-file")
        assert settings is None
        return build(None)

    async def capture(listeners: Listeners, listen: Listen) -> None:
        served.append(listen)

    for name in ("PORT", "INTERNAL_PORT", "HOST", *OWN):
        monkeypatch.delenv(name, raising=False)
    monkeypatch.setattr(bot, "build", build_as_the_sdk_import_does)
    monkeypatch.setattr(bot, "serve", capture)

    bot.main()

    assert served == [Listen(host="127.0.0.1", port=3978, internal_port=8080)]


def test_token_matches() -> None:
    assert token_matches(f"Bearer {NOTIFY_TOKEN}", NOTIFY_HASH)
    assert not token_matches(f"Bearer {NOTIFY_TOKEN} ", NOTIFY_HASH)
    assert not token_matches(None, NOTIFY_HASH)
    assert not token_matches(f"Bearer {NOTIFY_HASH}", NOTIFY_HASH)  # the hash isn't the token


class FakeServer:
    """uvicorn's Server, as far as `serve` uses it. The public one ends at once, in
    the way `ends` says, and the private one serves until it's told to exit."""

    made: ClassVar[list["FakeServer"]] = []
    ends: ClassVar[BaseException | None] = None

    def __init__(self, config: uvicorn.Config) -> None:
        self.port = config.port
        self.should_exit = False
        self.finished = False
        FakeServer.made.append(self)

    async def serve(self) -> None:
        if self.port == 3978 and FakeServer.ends is not None:
            raise FakeServer.ends
        while self.port != 3978 and not self.should_exit:
            await asyncio.sleep(0)
        self.finished = True


@pytest.fixture
def fake_servers(monkeypatch: pytest.MonkeyPatch) -> Listen:
    monkeypatch.setattr(FakeServer, "made", [])
    monkeypatch.setattr(FakeServer, "ends", None)
    monkeypatch.setattr(uvicorn, "Server", FakeServer)
    return Listen(host="127.0.0.1", port=3978, internal_port=8080)


def test_when_one_listener_stops_the_other_is_stopped(fake_servers: Listen) -> None:
    asyncio.run(asyncio.wait_for(serve(build(None), fake_servers), timeout=5))

    assert [(server.port, server.finished) for server in FakeServer.made] == [
        (3978, True),
        (8080, True),
    ]


def test_a_listener_that_crashes_stops_the_other_and_raises(fake_servers: Listen) -> None:
    FakeServer.ends = RuntimeError("a listener crashed")

    with pytest.raises(RuntimeError, match="a listener crashed"):
        asyncio.run(asyncio.wait_for(serve(build(None), fake_servers), timeout=5))

    assert [(server.port, server.finished) for server in FakeServer.made] == [
        (3978, False),
        (8080, True),
    ]


def test_a_taken_port_leaves_as_uvicorn_exits(fake_servers: Listen) -> None:
    # A real listener whose port is taken doesn't return: uvicorn calls sys.exit(3).
    FakeServer.ends = SystemExit(3)

    with pytest.raises(SystemExit) as raised:
        asyncio.run(asyncio.wait_for(serve(build(None), fake_servers), timeout=5))

    assert raised.value.code == 3
