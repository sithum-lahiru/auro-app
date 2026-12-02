"""`/api/notify` after the gate: the recipient, a repeat, and Teams failing ("Sending a card")."""

import asyncio
import hashlib
import json
import logging
from datetime import UTC, datetime, timedelta
from typing import Any

import httpx
import pytest
from fastapi.testclient import TestClient

from auro_teams_bot import notify
from auro_teams_bot.app import Listeners, build
from auro_teams_bot.chat import NotReachable, Sent, TeamsUnavailable
from auro_teams_bot.settings import Settings

# Fictional values: Northwind is the demo client, and none of these is real.
NOTIFY_TOKEN = "northwind-notify-token"  # noqa: S105
ENTRA = "https://login.microsoftonline.com/northwind-tenant/v2.0"
KEYCLOAK = "https://keycloak.northwind.test/realms/auro"
NOTIFICATION = "0193a6f0-29a1-7c00-8000-000000000d10"
SENT = Sent(conversation_id="conv-1", activity_id="activity-1")
DELIVERED = {"delivered": True, "refs": {"conversation": "conv-1", "activity": "activity-1"}}
UNDELIVERED: dict[str, object] = {"delivered": False, "refs": {}}


def card(**changes: Any) -> dict[str, Any]:
    expires = datetime.now(UTC) + timedelta(hours=1)
    return {
        "notificationId": NOTIFICATION,
        "approvalId": "0193a6f0-29a1-7c00-8000-000000000d11",
        "recipient": [
            {"issuer": KEYCLOAK, "subject": "jordan-in-keycloak"},
            {"issuer": ENTRA, "subject": "jordan-oid"},
        ],
        "actor": {
            "id": "0193a6f0-29a1-7c00-8000-000000000d12",
            "type": "agent",
            "displayName": "Applicant helper",
        },
        "action": "write",
        "reason": "Writes to the case system need a Finance lead's approval.",
        "requestedAt": "2026-11-18T10:00:00Z",
        "expiresAt": expires.strftime("%Y-%m-%dT%H:%M:%SZ"),
        "inboxUrl": "https://auro.northwind.test/approvals",
        **changes,
    }


class FakeChat:
    """Teams. It answers each send with the next result, then with SENT, and raises
    a result that's an exception. `hang` makes every send wait until cancelled."""

    def __init__(
        self, *results: Sent | NotReachable | Exception, hang: bool = False, delay: float = 0
    ) -> None:
        self.results = list(results)
        self.hang, self.delay = hang, delay
        self.sent_to: list[str] = []
        self.cards: list[dict[str, object]] = []

    async def send_card(self, object_id: str, card: dict[str, object]) -> Sent | NotReachable:
        self.sent_to.append(object_id)
        self.cards.append(card)
        if self.hang:
            await asyncio.Event().wait()
        await asyncio.sleep(self.delay)
        result = self.results.pop(0) if self.results else SENT
        if isinstance(result, Exception):
            raise result
        return result

    async def update_card(
        self, conversation_id: str, activity_id: str, card: dict[str, object]
    ) -> Sent | NotReachable:
        raise AssertionError("/api/notify never updates a card")


def settings_bot(chat: FakeChat) -> Listeners:
    settings = Settings.from_env(
        {
            "ENTRA_TENANT_ID": "northwind-tenant",
            "TEAMS_BOT_CLIENT_ID": "5eed0000-0000-4000-8000-000000000d01",
            "TEAMS_BOT_CLIENT_SECRET": "northwind-bot-secret",
            "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256": hashlib.sha256(NOTIFY_TOKEN.encode()).hexdigest(),
            "AURO_INTERNAL_API_URL": "http://registry:8081",
            "AURO_TEAMS_BOT_TOKEN": "northwind-bot-token",
        }
    )
    assert settings is not None
    return build(settings, chat=chat)


def bot(chat: FakeChat) -> TestClient:
    return TestClient(settings_bot(chat).private)


def post(client: TestClient, body: dict[str, Any]) -> Any:
    return client.post(
        "/api/notify", json=body, headers={"Authorization": f"Bearer {NOTIFY_TOKEN}"}
    )


def events(caplog: pytest.LogCaptureFixture) -> list[dict[str, object]]:
    return [json.loads(record.getMessage()) for record in caplog.records]


def test_the_card_goes_to_the_identity_in_the_bots_tenant(caplog: pytest.LogCaptureFixture) -> None:
    chat = FakeChat()
    with caplog.at_level(logging.INFO, "auro_teams_bot"), bot(chat) as client:
        response = post(client, card())

    assert (response.status_code, response.json()) == (200, DELIVERED)
    assert chat.sent_to == ["jordan-oid"]
    assert chat.cards[0]["type"] == "AdaptiveCard"
    assert events(caplog) == [
        {
            "msg": "teams_bot.notify",
            "notification_id": NOTIFICATION,
            "delivered": True,
            "repeat": False,
        }
    ]


def test_a_repeat_gets_the_first_answer_and_sends_nothing(caplog: pytest.LogCaptureFixture) -> None:
    chat = FakeChat()
    with caplog.at_level(logging.INFO, "auro_teams_bot"), bot(chat) as client:
        first, second = post(client, card()), post(client, card())

    assert first.json() == second.json() == DELIVERED
    assert chat.sent_to == ["jordan-oid"]
    assert [event["repeat"] for event in events(caplog)] == [False, True]


@pytest.mark.parametrize(
    "recipient",
    [
        [{"issuer": KEYCLOAK, "subject": "jordan-in-keycloak"}],
        [],
        # Issuers are compared as strings: another tenant, and the same one in another case.
        [{"issuer": "https://login.microsoftonline.com/fabrikam-tenant/v2.0", "subject": "x"}],
        [{"issuer": ENTRA.replace("northwind", "Northwind"), "subject": "jordan-oid"}],
        [{"issuer": ENTRA + "/", "subject": "jordan-oid"}],
    ],
)
def test_no_identity_in_this_tenant_sends_nothing(recipient: list[dict[str, str]]) -> None:
    chat = FakeChat()
    with bot(chat) as client:
        response = post(client, card(recipient=recipient))

    assert (response.status_code, response.json()) == (200, UNDELIVERED)
    assert chat.sent_to == []


@pytest.mark.parametrize("reason", ["not-installed", "no-such-person"])
def test_a_person_teams_cant_reach_is_undelivered_and_remembered(reason: Any) -> None:
    chat = FakeChat(NotReachable(reason=reason))
    with bot(chat) as client:
        first, second = post(client, card()), post(client, card())

    assert first.json() == second.json() == UNDELIVERED
    assert len(chat.sent_to) == 1


# AURO-153: UAT's seed puts a Keycloak test id under the Entra issuer, beside the real one.
TEST_ID = "a0000000-0000-4000-8000-000000000002"
TWO = [{"issuer": ENTRA, "subject": TEST_ID}, {"issuer": ENTRA, "subject": "jordan-oid"}]
SECOND = Sent(conversation_id="conv-2", activity_id="activity-2")


# Both reasons move on, so narrowing the rule to "no such person" fails one case.
@pytest.mark.parametrize("reason", ["not-installed", "no-such-person"])
def test_the_next_identity_is_tried_when_teams_cant_reach_one(reason: Any) -> None:
    chat = FakeChat(NotReachable(reason=reason), SECOND)
    with bot(chat) as client:
        response = post(client, card(recipient=TWO))

    assert chat.sent_to == [TEST_ID, "jordan-oid"]
    refs = {"conversation": "conv-2", "activity": "activity-2"}
    assert (response.status_code, response.json()) == (200, {"delivered": True, "refs": refs})


def test_the_first_identity_teams_takes_is_the_only_one_sent_to() -> None:
    chat = FakeChat()
    with bot(chat) as client:
        response = post(client, card(recipient=TWO))

    assert chat.sent_to == [TEST_ID]
    assert (response.status_code, response.json()) == (200, DELIVERED)


def test_no_identity_teams_can_reach_is_undelivered_and_remembered() -> None:
    chat = FakeChat(NotReachable(reason="no-such-person"), NotReachable(reason="not-installed"))
    with bot(chat) as client:
        first, second = post(client, card(recipient=TWO)), post(client, card(recipient=TWO))

    assert first.json() == second.json() == UNDELIVERED
    assert chat.sent_to == [TEST_ID, "jordan-oid"]


def test_teams_failing_on_a_later_identity_is_502_and_the_retry_tries_both() -> None:
    unknown = NotReachable(reason="no-such-person")
    # The third answer is for the retry: the fake sends once its answers run out.
    chat = FakeChat(unknown, TeamsUnavailable("timeout"), unknown)
    with bot(chat) as client:
        first, second = post(client, card(recipient=TWO)), post(client, card(recipient=TWO))

    assert first.status_code == 502
    assert (second.status_code, second.json()) == (200, DELIVERED)
    assert chat.sent_to == [TEST_ID, "jordan-oid"] * 2


def test_every_try_shares_one_budget(monkeypatch: pytest.MonkeyPatch) -> None:
    # Each send fits the budget alone, and the two together don't.
    monkeypatch.setattr(notify, "BUDGET_SECONDS", 0.5)
    chat = FakeChat(NotReachable(reason="no-such-person"), delay=0.3)
    with bot(chat) as client:
        response = post(client, card(recipient=TWO))

    assert response.status_code == 502
    assert chat.sent_to == [TEST_ID, "jordan-oid"]


def test_teams_failing_is_502_and_the_retry_sends(caplog: pytest.LogCaptureFixture) -> None:
    chat = FakeChat(TeamsUnavailable("throttled"))
    with caplog.at_level(logging.INFO, "auro_teams_bot"), bot(chat) as client:
        first, second = post(client, card()), post(client, card())

    assert first.status_code == 502
    assert first.json() == {
        "type": "teams-unavailable",
        "status": 502,
        "title": "Teams didn't take the card.",
    }
    assert (second.status_code, second.json()) == (200, DELIVERED)
    assert len(chat.sent_to) == 2
    assert events(caplog)[0] == {
        "msg": "teams_bot.notify_failed",
        "notification_id": NOTIFICATION,
        "error_kind": "throttled",
    }


def test_a_send_past_the_budget_is_502(
    monkeypatch: pytest.MonkeyPatch, caplog: pytest.LogCaptureFixture
) -> None:
    monkeypatch.setattr(notify, "BUDGET_SECONDS", 0.05)
    with caplog.at_level(logging.INFO, "auro_teams_bot"), bot(FakeChat(hang=True)) as client:
        response = post(client, card())

    assert response.status_code == 502
    assert events(caplog)[0]["error_kind"] == "timeout"


def test_an_error_kind_that_isnt_a_fixed_word_is_not_logged(
    caplog: pytest.LogCaptureFixture,
) -> None:
    chat = FakeChat(TeamsUnavailable("Jordan Blake <jordan-oid> can't be reached"))
    with caplog.at_level(logging.INFO, "auro_teams_bot"), bot(chat) as client:
        post(client, card())

    assert events(caplog)[0]["error_kind"] == "teams"
    assert "jordan" not in caplog.text.lower()


def test_a_card_past_its_expiry_isnt_remembered() -> None:
    chat = FakeChat()
    expired = card(expiresAt="2026-11-18T00:00:00Z")
    with bot(chat) as client:
        post(client, expired)
        post(client, expired)

    assert len(chat.sent_to) == 2


def test_the_same_card_posted_twice_at_once_is_sent_once() -> None:
    chat = FakeChat(delay=0.05)
    app = settings_bot(chat).private

    async def both() -> list[httpx.Response]:
        transport = httpx.ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://bot") as client:
            headers = {"Authorization": f"Bearer {NOTIFY_TOKEN}"}
            posts = (client.post("/api/notify", json=card(), headers=headers) for _ in range(2))
            return list(await asyncio.gather(*posts))

    first, second = asyncio.run(both())

    assert first.json() == second.json() == DELIVERED
    assert chat.sent_to == ["jordan-oid"]


def test_a_post_waiting_on_a_failed_one_still_keeps_a_third_out() -> None:
    # A's send fails while B waits for it. C arrives while B is sending, and must wait for B.
    chat = FakeChat(TeamsUnavailable("throttled"), delay=0.05)
    app = settings_bot(chat).private

    async def three() -> list[httpx.Response]:
        transport = httpx.ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://bot") as client:
            headers = {"Authorization": f"Bearer {NOTIFY_TOKEN}"}

            async def post_after(seconds: float) -> httpx.Response:
                await asyncio.sleep(seconds)
                return await client.post("/api/notify", json=card(), headers=headers)

            return list(await asyncio.gather(post_after(0), post_after(0.01), post_after(0.075)))

    a, b, c = asyncio.run(three())

    assert a.status_code == 502
    assert b.json() == c.json() == DELIVERED
    assert chat.sent_to == ["jordan-oid"] * 2


def test_any_other_failure_from_the_chat_is_502_and_says_nothing(
    caplog: pytest.LogCaptureFixture,
) -> None:
    chat = FakeChat(ValueError("Jordan Blake <jordan-oid> can't be reached"))
    with caplog.at_level(logging.INFO, "auro_teams_bot"), bot(chat) as client:
        first, second = post(client, card()), post(client, card())

    assert first.status_code == 502
    assert first.headers["content-type"] == "application/problem+json"
    assert (second.status_code, second.json()) == (200, DELIVERED)
    assert events(caplog)[0]["error_kind"] == "teams"
    assert "jordan" not in caplog.text.lower()


def test_nothing_beyond_the_contract_reaches_teams() -> None:
    chat = FakeChat()
    with bot(chat) as client:
        post(client, card(arguments="canary-args", findings=["canary-finding"]))

    assert "canary" not in json.dumps(chat.cards)
