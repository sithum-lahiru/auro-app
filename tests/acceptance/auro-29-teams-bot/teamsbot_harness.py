"""Shared helpers for AURO-29's locked acceptance tests (ADR-007, ADR-008).

Written from the plan before the bot exists. design.md's decision 7 fixes how the
tests reach it:

- `auro_teams_bot.app.build`, with a fake `Chat` and a test `cloud`, and the two
  FastAPI apps it returns driven in process through `TestClient`, each entered as
  a context manager so its lifespan runs ("The builder")
- `auro_teams_bot.settings.Settings.from_env` over a mapping, never the
  environment ("Settings")
- a key server on 127.0.0.1 that stands in for the Bot Framework's key set and
  Entra's, given to the SDK through `with_overrides(PUBLIC, openid_metadata_url=...,
  token_issuer=..., login_endpoint=...)`, and invokes signed by its test key
  ("The test key set")
- a registry stub on 127.0.0.1 that the bot reaches through AURO_INTERNAL_API_URL
  ("The registry stub")

"The bot", "Jordan's card" and "a signed invoke" are design.md's terms, in its
test strategy. All data is the fictional Northwind Housing Agency's.

The bot's modules and the SDK are imported inside the helpers, so a test that
can't reach them fails on its own and the compose tests still run. This module
isn't a test module: pytest doesn't collect it, and the test modules import it.
"""

from __future__ import annotations

import base64
import contextlib
import copy
import functools
import hashlib
import json
import logging
import os
import re
import secrets
import threading
import time
import uuid
from collections.abc import Iterator, Mapping
from dataclasses import dataclass, field
from datetime import UTC, datetime, timedelta
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
from urllib.parse import urlsplit

import httpx
import jwt
from cryptography.hazmat.primitives.asymmetric import rsa
from fastapi.testclient import TestClient

# The bot's tenant, as design.md's test strategy names it. The bot doesn't check
# that it's a GUID ("Configuration").
TENANT = "northwind-tenant"
ENTRA_ISSUER = f"https://login.microsoftonline.com/{TENANT}/v2.0"
KEYCLOAK_ISSUER = "https://keycloak.northwind.test/realms/auro"

JORDAN_OID = "jordan-oid"
PRIYA_OID = "priya-oid"
# Jordan's identity in Keycloak, which his card's recipient also holds, so the bot
# has to pick the one under its tenant's issuer.
JORDAN_KEYCLOAK_SUBJECT = "6c1d3b52-29e4-4f0a-9d17-4b2e8a0c5f11"

INBOX_URL = "https://auro.northwind.test/approvals"
REASON = "Writes to the case system need a Finance lead's approval."

# The bot's Entra app, which is the audience of every token Teams sends it.
BOT_CLIENT_ID = "6b1e0f4a-29c3-4d2b-8a7e-5f0c9d2e1a29"
OTHER_AUDIENCE = "0f7d2c91-29b4-4e6a-8c3d-fab51ca0e029"

# The test cloud's token_issuer. It must not start with the key server's address,
# which is the cloud's login_endpoint (design.md, "The test key set").
TOKEN_ISSUER = "https://api.botframework.northwind.test"

# The refs the fake Teams answers for a card it was given.
FAKE_CONVERSATION = "conv-fake-29"
FAKE_ACTIVITY = "activity-fake-29"

CARD_TYPE = "application/vnd.microsoft.card.adaptive"
MESSAGE_TYPE = "application/vnd.microsoft.activity.message"
ERROR_TYPE = "application/vnd.microsoft.error"

# The bot's own values, and the sixth it needs with them ("Configuration").
BOT_SETTINGS = (
    "TEAMS_BOT_CLIENT_ID",
    "TEAMS_BOT_CLIENT_SECRET",
    "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256",
    "AURO_INTERNAL_API_URL",
    "AURO_TEAMS_BOT_TOKEN",
)

_APPLICANT_HELPER = {
    "id": "0193a6f0-29a1-7c00-8000-000000000a01",
    "type": "agent",
    "displayName": "Applicant helper",
}
_MAYA = {
    "id": "0193a6f0-29a1-7c00-8000-000000000a02",
    "type": "person",
    "displayName": "Maya Chen",
}
_JORDAN = {
    "id": "0193a6f0-29a1-7c00-8000-000000000a03",
    "type": "person",
    "displayName": "Jordan Blake",
}
_CASE_SYSTEM = {
    "id": "0193a6f0-29a1-7c00-8000-000000000a04",
    "type": "system",
    "displayName": "Case system",
}
# No description, so the card's Rule fact is the key (design.md, "The card").
_RULE = {
    "id": "0193a6f0-29a1-7c00-8000-000000000a05",
    "key": "case-writes-need-approval",
}


def _iso(moment: datetime) -> str:
    return moment.strftime("%Y-%m-%dT%H:%M:%SZ")


def sha256_hex(token: str) -> str:
    return hashlib.sha256(token.encode()).hexdigest()


# --- Cards, summaries and problems -------------------------------------------


def jordans_card(**changes: Any) -> dict[str, Any]:
    """Jordan's card: an ApprovalCard with a new notificationId (design.md's test
    strategy). A change replaces a field, or adds one the contract doesn't have."""
    now = datetime.now(UTC).replace(microsecond=0)
    card: dict[str, Any] = {
        "notificationId": str(uuid.uuid4()),
        "approvalId": str(uuid.uuid4()),
        "recipient": [
            {"issuer": KEYCLOAK_ISSUER, "subject": JORDAN_KEYCLOAK_SUBJECT},
            {"issuer": ENTRA_ISSUER, "subject": JORDAN_OID},
        ],
        "actor": dict(_APPLICANT_HELPER),
        "onBehalfOf": dict(_MAYA),
        "action": "write",
        "resource": dict(_CASE_SYSTEM),
        "rule": dict(_RULE),
        "reason": REASON,
        "requestedAt": _iso(now),
        "expiresAt": _iso(now + timedelta(hours=1)),
        "inboxUrl": INBOX_URL,
    }
    card.update(changes)
    return card


def approval_summary(status: str, card: Mapping[str, Any]) -> dict[str, Any]:
    """The ApprovalSummary the registry answers 200 with, decided by Jordan Blake."""
    return {
        "id": card["approvalId"],
        "status": status,
        "requestedAt": card["requestedAt"],
        "expiresAt": card["expiresAt"],
        "decidedAt": _iso(datetime.now(UTC)),
        "decidedBy": dict(_JORDAN),
        "actor": card["actor"],
        "onBehalfOf": card["onBehalfOf"],
        "action": card["action"],
        "resource": card["resource"],
        "rule": card["rule"],
    }


def problem(kind: str, status: int) -> dict[str, Any]:
    """A Problem as the registry answers one. The title is neutral, so whatever the
    person sees is the bot's own words."""
    title = (
        "The registry refused this request." if status < 500 else "The registry failed."
    )
    return {"type": kind, "status": status, "title": title}


# --- The fake Teams ------------------------------------------------------------


def sent() -> Any:
    from auro_teams_bot.chat import Sent

    return Sent(conversation_id=FAKE_CONVERSATION, activity_id=FAKE_ACTIVITY)


def not_reachable(reason: str = "not-installed") -> Any:
    from auro_teams_bot.chat import NotReachable

    return NotReachable(reason=reason)


def teams_unavailable() -> Exception:
    from auro_teams_bot.chat import TeamsUnavailable

    return TeamsUnavailable("timeout")


@dataclass(frozen=True)
class SendCall:
    object_id: str
    card: Any


class FakeChat:
    """Teams, behind chat.py's Chat protocol. It records what it's asked to send,
    and answers each call with the next result given, or with `sent()` once they
    run out. A result that's an exception is raised."""

    def __init__(self, *results: Any) -> None:
        self._lock = threading.Lock()
        self._results = list(results)
        self._calls: list[SendCall] = []

    async def send_card(self, object_id: str, card: dict[str, object]) -> Any:
        with self._lock:
            self._calls.append(SendCall(object_id, copy.deepcopy(card)))
            result = self._results.pop(0) if self._results else None
        if result is None:
            result = sent()
        if isinstance(result, BaseException):
            raise result
        return result

    @property
    def calls(self) -> list[SendCall]:
        with self._lock:
            return list(self._calls)


def adaptive_card(card: Any) -> Any:
    """The Adaptive Card itself, whether `send_card` was given it bare or as an
    attachment."""
    if (
        isinstance(card, dict)
        and card.get("contentType") == CARD_TYPE
        and "content" in card
    ):
        return card["content"]
    return card


# --- HTTP stubs on 127.0.0.1 ----------------------------------------------------


@dataclass(frozen=True)
class StubRequest:
    method: str
    path: str
    authorization: str | None
    body: bytes

    def json(self) -> Any:
        return json.loads(self.body) if self.body else None


class _Handler(BaseHTTPRequestHandler):
    def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
        pass  # keeps the stubs out of the test output

    def _serve(self) -> None:
        length = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(length) if length else b""
        request = StubRequest(
            self.command, self.path, self.headers.get("Authorization"), body
        )
        status, payload, content_type, delay = self.server.stub.answer(request)  # type: ignore[attr-defined]
        if delay:
            time.sleep(delay)
        data = json.dumps(payload).encode()
        try:
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        except (BrokenPipeError, ConnectionResetError):
            pass  # the bot gave up waiting, which a scenario may want

    do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = _serve


class _Server(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, stub: _Stub) -> None:
        self.stub = stub
        super().__init__(("127.0.0.1", 0), _Handler)


class _Stub:
    def __init__(self) -> None:
        self._server = _Server(self)
        self.base_url = f"http://127.0.0.1:{self._server.server_address[1]}"
        self._thread = threading.Thread(
            target=self._server.serve_forever, name=type(self).__name__, daemon=True
        )
        self._thread.start()

    def answer(self, request: StubRequest) -> tuple[int, Any, str, float]:
        raise NotImplementedError

    def close(self) -> None:
        self._server.shutdown()
        self._server.server_close()

    def __enter__(self) -> _Stub:
        return self

    def __exit__(self, *exc: object) -> None:
        self.close()


class RegistryStub(_Stub):
    """The registry's internal listener. It records every request, and answers each
    with what the scenario set last through `respond`, after `delay` seconds."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._requests: list[StubRequest] = []
        self._answer: tuple[int, Any, float] = (500, problem("unscripted", 500), 0.0)
        super().__init__()

    def respond(self, status: int, body: Any, *, delay: float = 0.0) -> None:
        with self._lock:
            self._answer = (status, body, delay)

    def answer(self, request: StubRequest) -> tuple[int, Any, str, float]:
        with self._lock:
            self._requests.append(request)
            status, body, delay = self._answer
        content_type = (
            "application/problem+json" if status >= 400 else "application/json"
        )
        return status, body, content_type, delay

    @property
    def requests(self) -> list[StubRequest]:
        with self._lock:
            return list(self._requests)

    def describe(self) -> str:
        lines = [
            f"{r.method} {r.path} {r.body.decode(errors='replace')}"
            for r in self.requests
        ]
        return "\n".join(lines) or "(no requests)"


KEY_ID = "northwind-test-key-29"
_BF_METADATA_PATH = "/botframework/v1/.well-known/openidconfiguration"
# The SDK swaps the metadata URL's /openidconfiguration ending for /keys.
_BF_KEYS_PATH = "/botframework/v1/.well-known/keys"


@functools.cache
def _signing_key() -> rsa.RSAPrivateKey:
    return rsa.generate_private_key(public_exponent=65537, key_size=2048)


@functools.cache
def stranger_key() -> rsa.RSAPrivateKey:
    """A key the validator doesn't hold. Tokens signed with it name the test key's
    kid, so only the signature is wrong."""
    return rsa.generate_private_key(public_exponent=65537, key_size=2048)


def _b64url_uint(value: int) -> str:
    raw = value.to_bytes((value.bit_length() + 7) // 8, "big")
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()


def _key_set() -> dict[str, Any]:
    numbers = _signing_key().public_key().public_numbers()
    return {
        "keys": [
            {
                "kty": "RSA",
                "use": "sig",
                "alg": "RS256",
                "kid": KEY_ID,
                "n": _b64url_uint(numbers.n),
                "e": _b64url_uint(numbers.e),
            }
        ]
    }


class KeyServer(_Stub):
    """The test key set (design.md, decision 7), served where the SDK's Bot
    Framework path and its Agent 365 path look for it. It also answers anything
    under the activities' serviceUrl, and a token request, so a call the SDK makes
    on its own reaches nothing outside the test."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._connector: list[StubRequest] = []
        super().__init__()

    @property
    def service_url(self) -> str:
        return f"{self.base_url}/smba/northwind/"

    def cloud(self) -> Any:
        from microsoft_teams.api.auth.cloud_environment import PUBLIC, with_overrides

        return with_overrides(
            PUBLIC,
            openid_metadata_url=f"{self.base_url}{_BF_METADATA_PATH}",
            token_issuer=TOKEN_ISSUER,
            login_endpoint=self.base_url,
        )

    def token(
        self,
        *,
        service_url: str | None = None,
        audience: str = BOT_CLIENT_ID,
        issuer: str = TOKEN_ISSUER,
        key: rsa.RSAPrivateKey | None = None,
        **claims: Any,
    ) -> str:
        """A token as the Bot Framework signs one for an invoke, by the test key
        unless another is given."""
        now = int(time.time())
        payload: dict[str, Any] = {
            "iss": issuer,
            "aud": audience,
            "iat": now - 30,
            "nbf": now - 30,
            "exp": now + 3600,
            "serviceurl": service_url or self.service_url,
        }
        payload.update(claims)
        return jwt.encode(
            payload, key or _signing_key(), algorithm="RS256", headers={"kid": KEY_ID}
        )

    def agent_365_token(self) -> str:
        """The token only the issuer gate refuses (design.md, decision 7): Entra's,
        for northwind-tenant, to the Agent 365 platform's app, with the bot's
        client id as its audience."""
        from microsoft_teams.apps.auth.token_validator import AGENT_365_PLATFORM_APP_ID

        return self.token(
            issuer=f"{self.base_url}/{TENANT}/v2.0",
            tid=TENANT,
            azp=AGENT_365_PLATFORM_APP_ID,
            appid=AGENT_365_PLATFORM_APP_ID,
            ver="2.0",
        )

    def answer(self, request: StubRequest) -> tuple[int, Any, str, float]:
        path = urlsplit(request.path).path
        if path == _BF_METADATA_PATH:
            metadata = {
                "issuer": TOKEN_ISSUER,
                "jwks_uri": f"{self.base_url}{_BF_KEYS_PATH}",
                "id_token_signing_alg_values_supported": ["RS256"],
            }
            return 200, metadata, "application/json", 0.0
        if path == _BF_KEYS_PATH or re.fullmatch(
            r"/[^/]+/discovery(?:/v2\.0)?/keys", path
        ):
            return 200, _key_set(), "application/json", 0.0
        if found := re.fullmatch(
            r"/([^/]+)/v2\.0/\.well-known/openid-configuration", path
        ):
            tenant = found[1]
            metadata = {
                "issuer": f"{self.base_url}/{tenant}/v2.0",
                "jwks_uri": f"{self.base_url}/{tenant}/discovery/v2.0/keys",
                "token_endpoint": f"{self.base_url}/{tenant}/oauth2/v2.0/token",
                "authorization_endpoint": f"{self.base_url}/{tenant}/oauth2/v2.0/authorize",
            }
            return 200, metadata, "application/json", 0.0
        if re.fullmatch(r"/[^/]+/oauth2/v2\.0/token", path):
            now = int(time.time())
            access = jwt.encode(
                {
                    "aud": "https://api.botframework.com",
                    "iat": now,
                    "nbf": now,
                    "exp": now + 3600,
                },
                _signing_key(),
                algorithm="RS256",
                headers={"kid": KEY_ID},
            )
            body = {
                "token_type": "Bearer",
                "expires_in": 3600,
                "ext_expires_in": 3600,
                "access_token": access,
            }
            return 200, body, "application/json", 0.0
        if path.startswith("/smba/"):
            with self._lock:
                self._connector.append(request)
            return 200, {"id": "connector-activity-29"}, "application/json", 0.0
        return 404, {"error": "not found"}, "application/json", 0.0


# --- Invokes ----------------------------------------------------------------------


def card_action(
    *,
    notification_id: str,
    service_url: str,
    verb: str = "approve",
    object_id: str | None = JORDAN_OID,
    name: str = "Jordan Blake",
    activity_id: str = "act-29",
    conversation_id: str = "conv-29",
    channel: str = "msteams",
    tenant: str = TENANT,
    data: dict[str, Any] | None = None,
) -> dict[str, Any]:
    """An adaptiveCard/action invoke as Teams sends one when a card's Action.Execute
    is pressed in a one-to-one chat. object_id None leaves out from.aadObjectId."""
    now = _iso(datetime.now(UTC))
    sender: dict[str, Any] = {
        "id": f"29:1{name.split()[0].lower()}-teams-user",
        "name": name,
    }
    if object_id is not None:
        sender["aadObjectId"] = object_id
    return {
        "type": "invoke",
        "name": "adaptiveCard/action",
        "id": activity_id,
        "timestamp": now,
        "localTimestamp": now,
        "channelId": channel,
        "serviceUrl": service_url,
        "from": sender,
        "conversation": {
            "id": conversation_id,
            "conversationType": "personal",
            "tenantId": tenant,
        },
        "recipient": {"id": f"28:{BOT_CLIENT_ID}", "name": "Auro"},
        "channelData": {"tenant": {"id": tenant}, "source": {"name": "message"}},
        "replyToId": "1763460000000",
        "locale": "en-CA",
        "value": {
            "action": {
                "type": "Action.Execute",
                "verb": verb,
                "data": {"notificationId": notification_id} if data is None else data,
            },
            "trigger": "manual",
        },
    }


def strings_in(value: Any) -> list[str]:
    """Every string in a JSON value, keys aside."""
    if isinstance(value, str):
        return [value]
    if isinstance(value, Mapping):
        return [s for item in value.values() for s in strings_in(item)]
    if isinstance(value, list | tuple):
        return [s for item in value for s in strings_in(item)]
    return []


def normal(text: str) -> str:
    """Text as a person reads it: curly apostrophes made straight, Markdown escapes
    dropped, runs of white space made one, and case folded."""
    text = text.replace("’", "'").replace("‘", "'")
    text = re.sub(r"\\(.)", r"\1", text)
    return " ".join(text.split()).casefold()


def actions_in(value: Any) -> list[dict[str, Any]]:
    """Every action in a card, wherever it sits."""
    found: list[dict[str, Any]] = []
    if isinstance(value, Mapping):
        if isinstance(value.get("type"), str) and value["type"].startswith("Action."):
            found.append(dict(value))
        for item in value.values():
            found.extend(actions_in(item))
    elif isinstance(value, list):
        for item in value:
            found.extend(actions_in(item))
    return found


def has_execute(card: Any) -> bool:
    return any(action.get("type") == "Action.Execute" for action in actions_in(card))


@dataclass(frozen=True)
class InvokeAnswer:
    """The bot's answer to an invoke, read as Teams reads an adaptiveCard/action
    response: a card that replaces the one pressed, or a message, or an error."""

    status: int
    type: str | None
    value: Any
    raw: str

    @property
    def replaces_card(self) -> bool:
        return self.type == CARD_TYPE and isinstance(self.value, Mapping)

    @property
    def card(self) -> Any:
        return self.value if self.replaces_card else None

    @property
    def is_message(self) -> bool:
        """A message Teams shows the person, leaving the card in place: a message
        response, or an error response, which is the one other non-card type an
        adaptiveCard/action answer has. The plan doesn't say which."""
        return self.type in (MESSAGE_TYPE, ERROR_TYPE)

    def text(self) -> str:
        return normal(" ".join(strings_in(self.value)))

    def describe(self) -> str:
        return f"HTTP {self.status}: {self.raw[:2000]}"


def read_answer(response: httpx.Response) -> InvokeAnswer:
    try:
        body: Any = response.json()
    except ValueError:
        body = None
    inner = body
    if (
        isinstance(body, Mapping)
        and "statusCode" not in body
        and isinstance(body.get("body"), Mapping)
    ):
        inner = body["body"]  # an InvokeResponse's status and body
    kind = inner.get("type") if isinstance(inner, Mapping) else None
    value = inner.get("value") if isinstance(inner, Mapping) else None
    return InvokeAnswer(
        response.status_code,
        kind if isinstance(kind, str) else None,
        value,
        response.text,
    )


# --- The bot ----------------------------------------------------------------------

RIGHT_TOKEN: Any = object()

# Values the SDK or httpx read from the environment, cleared so a developer's shell
# can't change what a test sees (deviations.md, task 0.3).
_CLEARED_ENV = (
    "HTTP_PROXY",
    "HTTPS_PROXY",
    "ALL_PROXY",
    "http_proxy",
    "https_proxy",
    "all_proxy",
    "CLOUD",
    "SERVICE_URL",
    "DANGEROUSLY_ALLOW_UNAUTHENTICATED_REQUESTS",
    "CLIENT_ID",
    "CLIENT_SECRET",
    "TENANT_ID",
    "ENTRA_TENANT_ID",
    *BOT_SETTINGS,
)


@contextlib.contextmanager
def clean_environment(extra: Mapping[str, str] | None = None) -> Iterator[None]:
    names = {*_CLEARED_ENV, "NO_PROXY", "no_proxy", *(extra or {})}
    saved = {name: os.environ.get(name) for name in names}
    for name in _CLEARED_ENV:
        os.environ.pop(name, None)
    os.environ["NO_PROXY"] = os.environ["no_proxy"] = "127.0.0.1,localhost"
    os.environ.update(extra or {})
    try:
        yield
    finally:
        for name, value in saved.items():
            if value is None:
                os.environ.pop(name, None)
            else:
                os.environ[name] = value


class Bot:
    """The bot, configured for northwind-tenant, with its two listeners entered."""

    def __init__(
        self,
        *,
        public: TestClient,
        private: TestClient,
        chat: FakeChat,
        registry: RegistryStub,
        keys: KeyServer,
        notify_token: str,
        bot_token: str,
    ) -> None:
        self.public = public
        self.private = private
        self.chat = chat
        self.registry = registry
        self.keys = keys
        self.notify_token = notify_token
        self.bot_token = bot_token

    def notify(
        self, card: Any, *, token: Any = RIGHT_TOKEN, listener: str = "private"
    ) -> httpx.Response:
        """POST /api/notify, with the registry's notify token unless another, or
        None for no Authorization header, is given."""
        client = self.private if listener == "private" else self.public
        token = self.notify_token if token is RIGHT_TOKEN else token
        headers = {} if token is None else {"Authorization": f"Bearer {token}"}
        return client.post("/api/notify", json=card, headers=headers)

    def activity(self, **changes: Any) -> dict[str, Any]:
        return card_action(service_url=self.keys.service_url, **changes)

    def invoke(
        self, activity: Mapping[str, Any], *, token: str | None
    ) -> httpx.Response:
        headers = {} if token is None else {"Authorization": f"Bearer {token}"}
        return self.public.post("/api/messages", json=dict(activity), headers=headers)

    def signed_invoke(self, **changes: Any) -> httpx.Response:
        """A signed invoke: the activity, with a token the bot's validator accepts."""
        activity = self.activity(**changes)
        return self.invoke(
            activity, token=self.keys.token(service_url=activity["serviceUrl"])
        )


@contextlib.contextmanager
def running_bot(
    *,
    chat: FakeChat | None = None,
    notify_token: str | None = None,
    bot_token: str | None = None,
    logs: Logs | None = None,
    environ: Mapping[str, str] | None = None,
) -> Iterator[Bot]:
    """The bot, built as main builds it, with all six values set, a fake Teams,
    the test cloud, and its registry at a stub."""
    from auro_teams_bot.app import build
    from auro_teams_bot.settings import Settings

    chat = chat if chat is not None else FakeChat()
    notify_token = notify_token or f"northwind-notify-{secrets.token_hex(16)}"
    bot_token = bot_token or f"northwind-bot-{secrets.token_hex(16)}"
    with clean_environment(environ), KeyServer() as keys, RegistryStub() as registry:
        settings = Settings.from_env(
            {
                "ENTRA_TENANT_ID": TENANT,
                "TEAMS_BOT_CLIENT_ID": BOT_CLIENT_ID,
                "TEAMS_BOT_CLIENT_SECRET": f"northwind-bot-secret-{secrets.token_hex(16)}",
                "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256": sha256_hex(notify_token),
                "AURO_INTERNAL_API_URL": registry.base_url,
                "AURO_TEAMS_BOT_TOKEN": bot_token,
            }
        )
        if settings is None:
            raise AssertionError(
                "Settings.from_env returned None with all six values set"
            )
        listeners = build(settings, chat=chat, cloud=keys.cloud())
        if logs is not None:
            logs.attach()  # again, in case build configured logging
        with (
            TestClient(listeners.public, raise_server_exceptions=False) as public,
            TestClient(listeners.private, raise_server_exceptions=False) as private,
        ):
            if logs is not None:
                logs.attach()
            yield Bot(
                public=public,
                private=private,
                chat=chat,
                registry=registry,
                keys=keys,
                notify_token=notify_token,
                bot_token=bot_token,
            )


@contextlib.contextmanager
def unconfigured_bot(
    environ: Mapping[str, str],
) -> Iterator[tuple[TestClient, TestClient]]:
    """The bot as main starts it from `environ`: Settings.from_env, then build."""
    from auro_teams_bot.app import build
    from auro_teams_bot.settings import Settings

    with clean_environment():
        listeners = build(Settings.from_env(dict(environ)))
        with (
            TestClient(listeners.public, raise_server_exceptions=False) as public,
            TestClient(listeners.private, raise_server_exceptions=False) as private,
        ):
            yield public, private


# --- The log capture ------------------------------------------------------------------

_RECORD_ATTRS = frozenset(
    vars(logging.LogRecord("x", logging.INFO, __file__, 0, "x", None, None))
) | {
    "message",
    "asctime",
    "taskName",
}

# Libraries log from WARNING in a deployment (AURO-76's deviations.md, "Connect's
# log is JSON lines on stdout, as the Teams bot's is"), so below that their lines
# aren't the bot's to answer for.
_LIBRARY_LOGGERS = (
    "microsoft_teams",
    "microsoft",
    "@teams",
    "httpx",
    "httpx2",
    "httpcore",
    "h11",
    "uvicorn",
    "starlette",
    "fastapi",
    "anyio",
    "asyncio",
    "urllib3",
    "jwt",
    "msal",
    "azure",
    "pydantic",
    "concurrent",
)

_EVENT = re.compile(r"teams_bot\.[a-z_]+")


def _is_library(name: str) -> bool:
    return any(
        name == p or name.startswith(p + ".") or name.startswith(p + "/")
        for p in _LIBRARY_LOGGERS
    )


def _json_object(text: str) -> dict[str, Any] | None:
    try:
        value = json.loads(text)
    except ValueError:
        return None
    return value if isinstance(value, dict) else None


def _event_of(message: str, fields: Mapping[str, Any]) -> str | None:
    for key in ("msg", "event", "message"):
        value = fields.get(key)
        if isinstance(value, str) and (found := _EVENT.match(value.strip())):
            return found.group(0)
    if found := _EVENT.match(message.strip()):
        return found.group(0)
    return None


@dataclass(frozen=True)
class LogLine:
    text: str  # everything the line holds, for searching
    event: str | None  # its teams_bot.* event, when it has one
    source: str  # "record" or "stdout"
    logger: str = ""
    level: str = ""
    # its named fields: a record's extras and a JSON message's keys, or a stdout
    # line's keys
    fields: Mapping[str, Any] = field(default_factory=dict)


class _Collector(logging.Handler):
    def __init__(self) -> None:
        super().__init__(logging.DEBUG)
        self._lock_records = threading.Lock()
        self.records: list[logging.LogRecord] = []

    def emit(self, record: logging.LogRecord) -> None:
        with self._lock_records:
            self.records.append(record)

    def take(self) -> list[logging.LogRecord]:
        with self._lock_records:
            return list(self.records)

    def clear(self) -> None:
        with self._lock_records:
            self.records.clear()


def _record_line(record: logging.LogRecord) -> LogLine:
    try:
        message = record.getMessage()
    except Exception:  # noqa: BLE001 - a bad format string still holds its text
        message = str(record.msg)
    extras = {k: v for k, v in vars(record).items() if k not in _RECORD_ATTRS}
    fields = {**extras, **(_json_object(message) or {})}
    parts = [message, json.dumps(extras, default=str, ensure_ascii=False)]
    if record.exc_info:
        parts.append(logging.Formatter().formatException(record.exc_info))
    if record.exc_text:
        parts.append(record.exc_text)
    if record.stack_info:
        parts.append(record.stack_info)
    return LogLine(
        "\n".join(parts),
        _event_of(message, fields),
        "record",
        record.name,
        record.levelname,
        fields,
    )


class Logs:
    """A log capture on the bot. It holds every record the bot's loggers emit at
    INFO and above, and libraries' at WARNING and above, through a handler on the
    root logger, and every JSON line on stdout, for a bot whose logger doesn't
    propagate."""

    def __init__(self, capfd: Any) -> None:
        self._capfd = capfd
        self._collector = _Collector()
        self._stdout: list[str] = []
        self._saved_level: int | None = None

    def attach(self) -> None:
        root = logging.getLogger()
        if self._saved_level is None:
            self._saved_level = root.level
        if self._collector not in root.handlers:
            root.addHandler(self._collector)
        if root.level > logging.INFO:
            root.setLevel(logging.INFO)

    def detach(self) -> None:
        root = logging.getLogger()
        root.removeHandler(self._collector)
        if self._saved_level is not None:
            root.setLevel(self._saved_level)

    def _drain(self) -> None:
        out, _err = self._capfd.readouterr()
        self._stdout.extend(out.splitlines())

    def clear(self) -> None:
        self._drain()
        self._stdout.clear()
        self._collector.clear()

    def lines(self) -> list[LogLine]:
        self._drain()
        lines = []
        for record in self._collector.take():
            floor = logging.WARNING if _is_library(record.name) else logging.INFO
            if record.levelno >= floor:
                lines.append(_record_line(record))
        for raw in self._stdout:
            obj = _json_object(raw.strip())
            if obj is not None:
                message = obj.get("msg") if isinstance(obj.get("msg"), str) else ""
                lines.append(
                    LogLine(raw, _event_of(message, obj), "stdout", fields=obj)
                )
        return lines

    def events(self, name: str) -> list[LogLine]:
        """The lines of one event. Records are read first, and stdout only when no
        record carries an event, so a line that went both ways counts once."""
        lines = self.lines()
        from_records = [line for line in lines if line.source == "record"]
        pool = (
            from_records
            if any(line.event for line in from_records)
            else [line for line in lines if line.source == "stdout"]
        )
        return [line for line in pool if line.event == name]

    def describe(self) -> str:
        shown = [
            f"[{line.source} {line.logger} {line.level}] {line.text}"
            for line in self.lines()
        ]
        return "\n".join(shown[-60:]) or "(no lines)"


@contextlib.contextmanager
def capturing_logs(capfd: Any) -> Iterator[Logs]:
    logs = Logs(capfd)
    capfd.readouterr()  # what came before isn't the bot's
    logs.attach()
    try:
        yield logs
    finally:
        logs.detach()
