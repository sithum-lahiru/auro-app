"""The bot's call to the registry, and what each answer becomes (design.md, "Taking an answer")."""

import asyncio
from collections.abc import Callable
from typing import Any
from uuid import UUID

import httpx
import pytest

from auro_teams_bot import registry
from auro_teams_bot.checks import Press
from auro_teams_bot.registry import Decided, Failed, Outcome, Refused, Registry
from auro_teams_bot.settings import Settings

# Fictional values: Northwind is the demo client, and none of these is real.
NOTIFICATION = "0193a6f0-29a1-7c00-8000-000000000f20"
SETTINGS = Settings(
    tenant_id="northwind-tenant",
    client_id="5eed0000-0000-4000-8000-000000000f01",
    client_secret="northwind-bot-secret",  # noqa: S106
    notify_token_sha256="ab" * 32,
    internal_api_url="http://registry:8081",
    bot_token="canary-bot-token",  # noqa: S106
)
PRESS = Press(
    verb="approve",
    notification_id=UUID(NOTIFICATION),
    object_id="jordan-oid",
    answer_ref="act-1",
    conversation_ref="conv-1",
)
SUMMARY: dict[str, Any] = {
    "id": "0193a6f0-29a1-7c00-8000-000000000f21",
    "status": "approved",
    "requestedAt": "2026-11-18T10:00:00Z",
    "expiresAt": "2026-11-18T11:00:00Z",
    "decidedAt": "2026-11-18T10:05:00Z",
    "decidedBy": {
        "id": "0193a6f0-29a1-7c00-8000-000000000f22",
        "type": "person",
        "displayName": "Jordan Blake",
    },
    "actor": {
        "id": "0193a6f0-29a1-7c00-8000-000000000f23",
        "type": "agent",
        "displayName": "Applicant helper",
    },
    "action": "write",
    "canDecide": False,
}


def answered(
    monkeypatch: pytest.MonkeyPatch,
    answer: httpx.Response | Callable[[httpx.Request], httpx.Response],
    press: Press = PRESS,
) -> tuple[Outcome, list[httpx.Request]]:
    """The outcome of one press, with the registry played by `answer`."""
    seen: list[httpx.Request] = []

    def record(request: httpx.Request) -> httpx.Response:
        seen.append(request)
        return answer if isinstance(answer, httpx.Response) else answer(request)

    real = httpx.AsyncClient

    def client(**options: Any) -> httpx.AsyncClient:
        return real(transport=httpx.MockTransport(record), **options)

    monkeypatch.setattr(httpx, "AsyncClient", client)
    return asyncio.run(Registry(SETTINGS).answer(press)), seen


def test_the_press_is_posted_with_the_bots_token_and_who_teams_verified(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    outcome, seen = answered(monkeypatch, httpx.Response(200, json=SUMMARY))

    assert isinstance(outcome, Decided)
    assert outcome.summary.status.value == "approved"
    (request,) = seen
    assert request.method == "POST"
    assert (
        str(request.url)
        == f"http://registry:8081/api/v1/approval-notifications/{NOTIFICATION}/approve"
    )
    assert request.headers["authorization"] == "Bearer canary-bot-token"
    assert httpx.Response(200, content=request.content).json() == {
        "approver": {
            "issuer": "https://login.microsoftonline.com/northwind-tenant/v2.0",
            "subject": "jordan-oid",
        },
        "answerRef": "act-1",
        "conversationRef": "conv-1",
    }


def test_deny_goes_to_its_own_path(monkeypatch: pytest.MonkeyPatch) -> None:
    deny = Press("deny", PRESS.notification_id, "jordan-oid", "act-1", "conv-1")
    _, seen = answered(monkeypatch, httpx.Response(200, json={**SUMMARY, "status": "denied"}), deny)

    assert seen[0].url.path == f"/api/v1/approval-notifications/{NOTIFICATION}/deny"


def problem(status: int, kind: str) -> httpx.Response:
    return httpx.Response(status, json={"type": kind, "status": status, "title": "Refused."})


@pytest.mark.parametrize(
    ("response", "outcome"),
    [
        (problem(403, "not-an-approver"), Refused("not-an-approver", 403)),
        (problem(409, "already-decided"), Refused("already-decided", 409)),
        (problem(409, "expired"), Refused("expired", 409)),
        # A type on the wrong status isn't the refusal it names.
        (problem(403, "expired"), Failed("refused", 403)),
        (problem(409, "not-an-approver"), Failed("refused", 409)),
        (problem(401, "unauthorized"), Failed("refused", 401)),
        (problem(404, "not-found"), Failed("refused", 404)),
        (problem(500, "internal"), Failed("failed", 500)),
        (httpx.Response(502, text="<html>bad gateway</html>"), Failed("bad-answer", 502)),
        (httpx.Response(200, text="not json"), Failed("bad-answer", 200)),
        (httpx.Response(200, json={"status": "approved"}), Failed("bad-answer", 200)),
        # A 200 that isn't a decision doesn't replace the card.
        (httpx.Response(200, json={**SUMMARY, "status": "pending"}), Failed("bad-answer", 200)),
        (httpx.Response(409, json=["already-decided"]), Failed("refused", 409)),
    ],
)
def test_what_each_answer_becomes(
    monkeypatch: pytest.MonkeyPatch, response: httpx.Response, outcome: Outcome
) -> None:
    assert answered(monkeypatch, response)[0] == outcome


@pytest.mark.parametrize(
    ("error", "kind"),
    [
        (httpx.ReadTimeout("slow"), "timeout"),
        (httpx.ConnectTimeout("slow"), "timeout"),
        (httpx.ConnectError("down"), "network"),
        # Not an httpx.HTTPError: its parent is Exception.
        (httpx.InvalidURL("bad"), "network"),
        # httpx's error for a bad header prints the header, token and all.
        (httpx.LocalProtocolError("Illegal header value b'Bearer canary-bot-token '"), "network"),
    ],
)
def test_a_press_always_gets_an_outcome(
    monkeypatch: pytest.MonkeyPatch, error: Exception, kind: str
) -> None:
    def raises(_: httpx.Request) -> httpx.Response:
        raise error

    outcome, _ = answered(monkeypatch, raises)

    assert outcome == Failed(kind)
    assert "canary" not in repr(outcome)


def test_the_whole_call_has_one_budget(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(registry, "TIMEOUT_SECONDS", 0.05)

    class Hangs:
        def __init__(self, **_: Any) -> None:
            pass

        async def __aenter__(self) -> "Hangs":
            return self

        async def __aexit__(self, *_: object) -> None:
            pass

        async def post(self, *_: Any, **__: Any) -> httpx.Response:
            await asyncio.Event().wait()
            raise AssertionError

    monkeypatch.setattr(httpx, "AsyncClient", Hangs)

    assert asyncio.run(Registry(SETTINGS).answer(PRESS)) == Failed("timeout")
