"""One MCP tool call through the gateway's /mcp route, and what Auro did (AURO-150).

Each call is its own session: `initialize`, then `notifications/initialized`,
then the one `tools/call`, with the intake agent's token on each. The gateway
answers with plain JSON or an event stream whose `data:` line holds the
message (deploy/compose/README.md:110). Pending and refused look alike on the
wire, because the gateway passes on only the reason (ADR-018), so only the
"Approval ID:" ExtMcp appends tells them apart (internal/extmcp/extmcp.go, the
pending case). It always ends the reason (AURO-163).
"""

import contextlib
import json
import re
from dataclasses import dataclass
from typing import cast

import httpx

PROTOCOL_VERSION = "2025-06-18"
TIMEOUT = 30.0  # seconds, per request (design.md, Performance)
SESSION_HEADER = "mcp-session-id"
APPROVAL_HEADER = "x-auro-approval-token"
_APPROVAL_ID = re.compile(r"Approval ID: ([0-9a-fA-F-]{36})")


@dataclass(frozen=True)
class Allowed:
    """The tool ran. text is its text content."""

    text: str


@dataclass(frozen=True)
class Refused:
    """Auro refused the call, or something refused it in Auro's words. reason is all it said."""

    reason: str


@dataclass(frozen=True)
class Pending:
    """A rule held the call for approval."""

    reason: str
    approval_id: str


@dataclass(frozen=True)
class SetupFailure:
    """The call never reached a decision: the token, the gateway or Auro's check failed."""

    message: str


type Outcome = Allowed | Refused | Pending | SetupFailure

TOKEN_REFUSED = "The gateway refused the intake agent's token."  # noqa: S105, words, not a token
NO_ANSWER = "Auro's check couldn't run: the gateway didn't answer."
NO_RESULT = "Auro's check couldn't run: the gateway's reply had no result."
NO_TEXT = "The call was allowed, but the tool's reply had no text, so nothing shows it ran."


def _message(response: httpx.Response) -> dict[str, object] | None:
    """The JSON-RPC message in a reply: plain JSON, or the first event's data lines."""
    text = response.text
    if "text/event-stream" in response.headers.get("content-type", ""):
        data: list[str] = []
        for line in text.splitlines():
            if line.startswith("data:"):
                data.append(line.removeprefix("data:"))
            elif not line.strip() and data:
                break
        text = "\n".join(data)
    try:
        message: object = json.loads(text)
    except ValueError:
        return None
    return cast("dict[str, object]", message) if isinstance(message, dict) else None


def _field(obj: object, key: str) -> object:
    return cast("dict[str, object]", obj).get(key) if isinstance(obj, dict) else None


def _is_object(value: object) -> bool:
    return isinstance(value, dict)


def _text(result: object) -> str:
    content = _field(result, "content")
    blocks = cast("list[object]", content) if isinstance(content, list) else []
    texts = [_field(b, "text") for b in blocks if _field(b, "type") == "text"]
    return "\n".join(t for t in texts if isinstance(t, str))


def outcome(response: httpx.Response) -> Outcome:
    """What a reply says Auro did, by design.md's checks, in order."""
    message = _message(response)
    error = _field(message, "error")
    # A 403 with no JSON-RPC error object is the listener's own refusal of the token.
    if response.status_code == 401 or (response.status_code == 403 and not _is_object(error)):
        return SetupFailure(TOKEN_REFUSED)
    if response.status_code != 200 or message is None or error is not None:
        said = _field(error, "message")
        detail = said if isinstance(said, str) and said else f"HTTP {response.status_code}"
        return SetupFailure(f"Auro's check couldn't run: {detail}")
    result = _field(message, "result")
    # Allowed needs a result, and isError true, false or absent (Piyal, #390). Else it fails closed.
    if not _is_object(result) or not isinstance(_field(result, "isError"), bool | None):
        return SetupFailure(NO_RESULT)
    text = _text(result)
    if _field(result, "isError") is True:
        found = _APPROVAL_ID.search(text)
        return Pending(text, found.group(1)) if found else Refused(text)
    return Allowed(text)


class Session:
    """The gateway's /mcp route, as the intake agent, with one token for the run."""

    def __init__(self, client: httpx.Client, url: str, token: str) -> None:
        self._client = client
        self._url = url
        self._token = token

    def _post(
        self, body: dict[str, object], headers: dict[str, str] | None = None
    ) -> httpx.Response:
        return self._client.post(
            self._url,
            json=body,
            timeout=TIMEOUT,
            headers={
                "authorization": f"Bearer {self._token}",
                "accept": "application/json, text/event-stream",
                "mcp-protocol-version": PROTOCOL_VERSION,
                **(headers or {}),
            },
        )

    def call(
        self, tool: str, arguments: dict[str, str], approval_token: str | None = None
    ) -> Outcome:
        """Run one tool call. approval_token, when given, goes in x-auro-approval-token."""
        try:
            opened = self._post(
                {
                    "jsonrpc": "2.0",
                    "id": 1,
                    "method": "initialize",
                    "params": {
                        "protocolVersion": PROTOCOL_VERSION,
                        "capabilities": {},
                        "clientInfo": {"name": "auro-intake-agent", "version": "0"},
                    },
                }
            )
        except (httpx.HTTPError, httpx.InvalidURL):  # InvalidURL isn't an HTTPError
            return SetupFailure(NO_ANSWER)
        started = outcome(opened)
        if not isinstance(started, Allowed):
            return started
        session = opened.headers.get(SESSION_HEADER)
        headers = {SESSION_HEADER: session} if session else {}
        # Its answer never fails a beat: 202 today, and no decision row.
        with contextlib.suppress(httpx.HTTPError):
            self._post({"jsonrpc": "2.0", "method": "notifications/initialized"}, headers)
        if approval_token is not None:
            headers = {**headers, APPROVAL_HEADER: approval_token}
        try:
            called = self._post(
                {
                    "jsonrpc": "2.0",
                    "id": 2,
                    "method": "tools/call",
                    "params": {"name": tool, "arguments": arguments},
                },
                headers,
            )
        except (httpx.HTTPError, httpx.InvalidURL):  # InvalidURL isn't an HTTPError
            return SetupFailure(NO_ANSWER)
        # The call's own result must say something, unlike initialize's (Piyal, #392, F1).
        # Blank text says nothing either (Piyal, #395).
        decided = outcome(called)
        if isinstance(decided, Allowed) and not decided.text.strip():
            return SetupFailure(NO_TEXT)
        return decided
