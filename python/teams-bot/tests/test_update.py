"""`/api/update-card`'s log lines and failures, beyond its locked tests (AURO-193)."""

import asyncio
import hashlib
import json
import logging
from typing import Any

import pytest
from fastapi.testclient import TestClient

from auro_teams_bot import update
from auro_teams_bot.app import build
from auro_teams_bot.chat import NotReachable, Sent
from auro_teams_bot.settings import Settings

# Fictional values: Northwind is the demo client, and none of these is real.
NOTIFY_TOKEN = "northwind-notify-token"  # noqa: S105
NOTIFICATION = "0193a6f0-29a1-7c00-8000-000000000f10"
REFS = {"conversation": "conv-1", "activity": "activity-1"}
UPDATE: dict[str, Any] = {
    "notificationId": NOTIFICATION,
    "approvalId": "0193a6f0-29a1-7c00-8000-000000000f11",
    "refs": REFS,
    "status": "expired",
    "actor": {"id": "0193a6f0-29a1-7c00-8000-000000000f12", "type": "agent"},
    "action": "write",
}


class FakeChat:
    """Teams. It answers each update with `result`, or raises it, or waits until
    cancelled when `hang`."""

    def __init__(
        self, result: Sent | NotReachable | Exception | None = None, *, hang: bool = False
    ):
        self.result = result or Sent(conversation_id="conv-1", activity_id="activity-1")
        self.hang = hang

    async def send_card(self, object_id: str, card: dict[str, object]) -> Sent | NotReachable:
        raise AssertionError("/api/update-card never sends a card")

    async def update_card(
        self, conversation_id: str, activity_id: str, card: dict[str, object]
    ) -> Sent | NotReachable:
        if self.hang:
            await asyncio.Event().wait()
        if isinstance(self.result, Exception):
            raise self.result
        return self.result


def post(chat: FakeChat, body: Any, token: str = NOTIFY_TOKEN) -> Any:
    settings = Settings.from_env(
        {
            "ENTRA_TENANT_ID": "northwind-tenant",
            "TEAMS_BOT_CLIENT_ID": "5eed0000-0000-4000-8000-000000000f01",
            "TEAMS_BOT_CLIENT_SECRET": "northwind-bot-secret",
            "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256": hashlib.sha256(NOTIFY_TOKEN.encode()).hexdigest(),
            "AURO_INTERNAL_API_URL": "http://registry:8081",
            "AURO_TEAMS_BOT_TOKEN": "northwind-bot-token",
        }
    )
    assert settings is not None
    with TestClient(build(settings, chat=chat).private) as client:
        return client.post(update.ROUTE, json=body, headers={"Authorization": f"Bearer {token}"})


def events(caplog: pytest.LogCaptureFixture) -> list[dict[str, object]]:
    return [json.loads(r.getMessage()) for r in caplog.records if r.name.startswith("auro_")]


@pytest.mark.parametrize(
    ("body", "token", "reason"),
    [
        (UPDATE, "not-the-token", "token"),
        ([UPDATE], NOTIFY_TOKEN, "body"),
        ({**UPDATE, "status": "cancelled"}, NOTIFY_TOKEN, "status"),
        ({**UPDATE, "refs": {"conversation": "conv-1", "activity": ""}}, NOTIFY_TOKEN, "refs"),
    ],
)
def test_a_refused_update_logs_why(
    caplog: pytest.LogCaptureFixture, body: Any, token: str, reason: str
) -> None:
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        response = post(FakeChat(), body, token)

    assert response.status_code == (401 if reason == "token" else 400)
    assert events(caplog) == [{"msg": "teams_bot.update_card_refused", "reason": reason}]


@pytest.mark.parametrize(
    ("result", "delivered"), [(None, True), (NotReachable("no-such-card"), False)]
)
def test_an_update_logs_its_id_and_delivered(
    caplog: pytest.LogCaptureFixture, result: NotReachable | None, delivered: bool
) -> None:
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        response = post(FakeChat(result), UPDATE)

    assert (response.status_code, response.json()) == (200, {"delivered": delivered, "refs": REFS})
    assert events(caplog) == [
        {"msg": "teams_bot.update_card", "notification_id": NOTIFICATION, "delivered": delivered}
    ]


@pytest.mark.parametrize(
    ("chat", "kind"),
    [
        (FakeChat(hang=True), "timeout"),
        # Anything a `Chat` shouldn't raise is one fixed word, and its text isn't logged.
        (FakeChat(RuntimeError("Jordan Blake jordan-oid")), "teams"),
    ],
)
def test_teams_failing_is_a_502_with_one_word(
    caplog: pytest.LogCaptureFixture, monkeypatch: pytest.MonkeyPatch, chat: FakeChat, kind: str
) -> None:
    monkeypatch.setattr(update, "BUDGET_SECONDS", 0.05)
    with caplog.at_level(logging.INFO, "auro_teams_bot"):
        response = post(chat, UPDATE)

    assert response.status_code == 502
    assert events(caplog) == [
        {"msg": "teams_bot.update_card_failed", "notification_id": NOTIFICATION, "error_kind": kind}
    ]
