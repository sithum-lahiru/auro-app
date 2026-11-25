"""Shared helpers for AURO-163's locked acceptance tests of the Teams bot (ADR-007,
ADR-008).

Written from the plan before the route exists. They reach the bot as AURO-29's
locked tests do (its design.md, decision 7), and these helpers are copied from
AURO-29's teamsbot_harness.py, cut to what a notice needs, so neither change's
locked files lean on the other's:

- `auro_teams_bot.app.build`, with a fake `Chat` and a test `cloud`, and the two
  FastAPI apps it returns driven in process through `TestClient`, each entered as
  a context manager so its lifespan runs
- `auro_teams_bot.settings.Settings.from_env` over a mapping, never the
  environment
- a key server on 127.0.0.1 that stands in for the Bot Framework's and Entra's
  endpoints, so nothing the SDK does on its own leaves the test
- a registry stub on 127.0.0.1 that the bot reaches through AURO_INTERNAL_API_URL.
  A notice never calls the registry, so it only records

"Maya's notice" is specs/teams-bot/spec.md's delta's term: a RequesterNotice with
`recipient` `maya-oid` under the bot's tenant, `status` `approved`, `decidedBy`
Jordan Blake, `actor` the Applicant helper, `action` `call`, and `resource`
"Update a case". Its recipient also holds Maya's Keycloak identity first, as the
registry sends every identity a person holds, so the bot has to pick the one
under its tenant's issuer. All data is the fictional Northwind Housing Agency's.

The bot's modules and the SDK are imported inside the helpers, so a test that
can't reach them fails on its own. This module isn't a test module: pytest
doesn't collect it, and the test modules import it.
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

# The bot's tenant, as AURO-29's tests name it.
TENANT = "northwind-tenant"
ENTRA_ISSUER = f"https://login.microsoftonline.com/{TENANT}/v2.0"
KEYCLOAK_ISSUER = "https://keycloak.northwind.test/realms/auro"

MAYA_OID = "maya-oid"
# Maya's identity in Keycloak, the subject the Northwind seed gives maya.chen.
MAYA_KEYCLOAK_SUBJECT = "a0000000-0000-4000-8000-000000000001"

ROUTE = "/api/notify-requester"

# The bot's Entra app, which is the audience of every token Teams sends it.
BOT_CLIENT_ID = "6b1e0f4a-29c3-4d2b-8a7e-5f0c9d2e1a29"

# The test cloud's token_issuer. It must not start with the key server's address,
# which is the cloud's login_endpoint (AURO-29's design.md, "The test key set").
TOKEN_ISSUER = "https://api.botframework.northwind.test"

# The refs the fake Teams answers for a card it was given.
FAKE_CONVERSATION = "conv-fake-163"
FAKE_ACTIVITY = "activity-fake-163"

CARD_TYPE = "application/vnd.microsoft.card.adaptive"

# The bot's own values ("Configuration" in AURO-29's design.md).
BOT_SETTINGS = (
    "TEAMS_BOT_CLIENT_ID",
    "TEAMS_BOT_CLIENT_SECRET",
    "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256",
    "AURO_INTERNAL_API_URL",
    "AURO_TEAMS_BOT_TOKEN",
)

_APPLICANT_HELPER = {
    "id": "0193a6f0-29a1-7c00-8000-000000000b01",
    "type": "vendor_agent",
    "displayName": "Applicant helper",
}
_JORDAN = {
    "id": "0193a6f0-29a1-7c00-8000-000000000b03",
    "type": "person",
    "displayName": "Jordan Blake",
}
_UPDATE_CASE = {
    "id": "0193a6f0-29a1-7c00-8000-000000000b04",
    "type": "tool",
    "displayName": "Update a case",
}


def _iso(moment: datetime) -> str:
    return moment.strftime("%Y-%m-%dT%H:%M:%SZ")


def sha256_hex(token: str) -> str:
    return hashlib.sha256(token.encode()).hexdigest()


# --- Notices ---------------------------------------------------------------------


def mayas_notice(**changes: Any) -> dict[str, Any]:
    """Maya's notice, with a new noticeId and approvalId, decided now. A change
    replaces a field, or adds one the contract doesn't have."""
    now = datetime.now(UTC).replace(microsecond=0)
    notice: dict[str, Any] = {
        "noticeId": str(uuid.uuid4()),
        "approvalId": str(uuid.uuid4()),
        "recipient": [
            {"issuer": KEYCLOAK_ISSUER, "subject": MAYA_KEYCLOAK_SUBJECT},
            {"issuer": ENTRA_ISSUER, "subject": MAYA_OID},
        ],
        "status": "approved",
        "decidedBy": dict(_JORDAN),
        "decidedAt": _iso(now),
        "actor": dict(_APPLICANT_HELPER),
        "action": "call",
        "resource": dict(_UPDATE_CASE),
        "retryExpiresAt": _iso(now + timedelta(minutes=15)),
    }
    notice.update(changes)
    return notice


def mayas_denied_notice() -> dict[str, Any]:
    """Maya's notice with `status` `denied` and no `retryExpiresAt`."""
    notice = mayas_notice(status="denied")
    del notice["retryExpiresAt"]
    return notice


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
    """Text as a person reads it: Markdown's bold and its escapes dropped, curly
    apostrophes made straight, runs of white space made one, and case folded."""
    text = text.replace("**", "").replace("__", "")
    text = text.replace("’", "'").replace("‘", "'")
    text = re.sub(r"\\(.)", r"\1", text)
    return " ".join(text.split()).casefold()


def card_text(card: Any) -> str:
    """Everything a card says, as a person reads it."""
    return normal(" ".join(strings_in(card)))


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


# --- HTTP stubs on 127.0.0.1 ----------------------------------------------------


@dataclass(frozen=True)
class StubRequest:
    method: str
    path: str
    authorization: str | None
    body: bytes


class _Handler(BaseHTTPRequestHandler):
    def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
        pass  # keeps the stubs out of the test output

    def _serve(self) -> None:
        length = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(length) if length else b""
        request = StubRequest(
            self.command, self.path, self.headers.get("Authorization"), body
        )
        status, payload, content_type = self.server.stub.answer(request)  # type: ignore[attr-defined]
        data = json.dumps(payload).encode()
        try:
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        except (BrokenPipeError, ConnectionResetError):
            pass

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

    def answer(self, request: StubRequest) -> tuple[int, Any, str]:
        raise NotImplementedError

    def close(self) -> None:
        self._server.shutdown()
        self._server.server_close()

    def __enter__(self) -> _Stub:
        return self

    def __exit__(self, *exc: object) -> None:
        self.close()


class RegistryStub(_Stub):
    """The registry's internal listener. A notice never calls it, so it records
    every request and answers each with a 500 Problem."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._requests: list[StubRequest] = []
        super().__init__()

    def answer(self, request: StubRequest) -> tuple[int, Any, str]:
        with self._lock:
            self._requests.append(request)
        problem = {"type": "unscripted", "status": 500, "title": "The registry failed."}
        return 500, problem, "application/problem+json"

    @property
    def requests(self) -> list[StubRequest]:
        with self._lock:
            return list(self._requests)


KEY_ID = "northwind-test-key-163"
_BF_METADATA_PATH = "/botframework/v1/.well-known/openidconfiguration"
# The SDK swaps the metadata URL's /openidconfiguration ending for /keys.
_BF_KEYS_PATH = "/botframework/v1/.well-known/keys"


@functools.cache
def _signing_key() -> rsa.RSAPrivateKey:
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
    """The test cloud, as AURO-29's harness serves it: the Bot Framework's and
    Entra's metadata and keys, a token endpoint, and anything under a serviceUrl,
    so a call the SDK makes on its own reaches nothing outside the test."""

    def cloud(self) -> Any:
        from microsoft_teams.api.auth.cloud_environment import PUBLIC, with_overrides

        return with_overrides(
            PUBLIC,
            openid_metadata_url=f"{self.base_url}{_BF_METADATA_PATH}",
            token_issuer=TOKEN_ISSUER,
            login_endpoint=self.base_url,
        )

    def answer(self, request: StubRequest) -> tuple[int, Any, str]:
        path = urlsplit(request.path).path
        if path == _BF_METADATA_PATH:
            metadata = {
                "issuer": TOKEN_ISSUER,
                "jwks_uri": f"{self.base_url}{_BF_KEYS_PATH}",
                "id_token_signing_alg_values_supported": ["RS256"],
            }
            return 200, metadata, "application/json"
        if path == _BF_KEYS_PATH or re.fullmatch(
            r"/[^/]+/discovery(?:/v2\.0)?/keys", path
        ):
            return 200, _key_set(), "application/json"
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
            return 200, metadata, "application/json"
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
            return 200, body, "application/json"
        if path.startswith("/smba/"):
            return 200, {"id": "connector-activity-163"}, "application/json"
        return 404, {"error": "not found"}, "application/json"


# --- The bot ----------------------------------------------------------------------

RIGHT_TOKEN: Any = object()

# Values the SDK or httpx read from the environment, cleared so a developer's shell
# can't change what a test sees.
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
def clean_environment() -> Iterator[None]:
    names = {*_CLEARED_ENV, "NO_PROXY", "no_proxy"}
    saved = {name: os.environ.get(name) for name in names}
    for name in _CLEARED_ENV:
        os.environ.pop(name, None)
    os.environ["NO_PROXY"] = os.environ["no_proxy"] = "127.0.0.1,localhost"
    try:
        yield
    finally:
        for name, value in saved.items():
            if value is None:
                os.environ.pop(name, None)
            else:
                os.environ[name] = value


def _post(
    client: TestClient, body: Any, token: Any, right_token: str
) -> httpx.Response:
    token = right_token if token is RIGHT_TOKEN else token
    headers = {} if token is None else {"Authorization": f"Bearer {token}"}
    return client.post(ROUTE, json=body, headers=headers)


class Bot:
    """The bot, configured for northwind-tenant, with its two listeners entered."""

    def __init__(
        self,
        *,
        public: TestClient,
        private: TestClient,
        chat: FakeChat,
        registry: RegistryStub,
        notify_token: str,
    ) -> None:
        self.public = public
        self.private = private
        self.chat = chat
        self.registry = registry
        self.notify_token = notify_token

    def notify_requester(
        self, notice: Any, *, token: Any = RIGHT_TOKEN, listener: str = "private"
    ) -> httpx.Response:
        """POST /api/notify-requester, with the registry's notify token unless
        another, or None for no Authorization header, is given."""
        client = self.private if listener == "private" else self.public
        return _post(client, notice, token, self.notify_token)


@contextlib.contextmanager
def running_bot(
    *,
    chat: FakeChat | None = None,
    notify_token: str | None = None,
    logs: Logs | None = None,
) -> Iterator[Bot]:
    """The bot, built as main builds it, with all six values set, a fake Teams,
    the test cloud, and its registry at a stub."""
    from auro_teams_bot.app import build
    from auro_teams_bot.settings import Settings

    chat = chat if chat is not None else FakeChat()
    notify_token = notify_token or f"northwind-notify-{secrets.token_hex(16)}"
    with clean_environment(), KeyServer() as keys, RegistryStub() as registry:
        settings = Settings.from_env(
            {
                "ENTRA_TENANT_ID": TENANT,
                "TEAMS_BOT_CLIENT_ID": BOT_CLIENT_ID,
                "TEAMS_BOT_CLIENT_SECRET": f"northwind-bot-secret-{secrets.token_hex(16)}",
                "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256": sha256_hex(notify_token),
                "AURO_INTERNAL_API_URL": registry.base_url,
                "AURO_TEAMS_BOT_TOKEN": f"northwind-bot-{secrets.token_hex(16)}",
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
                notify_token=notify_token,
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

# Libraries log from WARNING in a deployment, so below that their lines aren't the
# bot's to answer for.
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
    """A log capture on the bot, as AURO-29's harness makes it. It holds every
    record the bot's loggers emit at INFO and above, and libraries' at WARNING and
    above, through a handler on the root logger, and every JSON line on stdout,
    for a bot whose logger doesn't propagate."""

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
