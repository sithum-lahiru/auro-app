"""The MCP session, on the replies captured from a laptop stack (AURO-150, task 1.4)."""

import json
from collections.abc import Callable

import httpx
import pytest

from auro_intake_agent.mcp import (
    APPROVAL_HEADER,
    NO_ANSWER,
    NO_RESULT,
    NO_TEXT,
    TOKEN_REFUSED,
    Allowed,
    Outcome,
    Pending,
    Refused,
    Session,
    SetupFailure,
    outcome,
)

URL = "http://127.0.0.1:4002/mcp"
TOKEN = "token-canary-7c1d"  # noqa: S105, a canary
APPROVAL = "00000000-0000-0000-0000-000000000150"


Captured = Callable[[str], httpx.Response]
Reply = httpx.Response | Callable[[httpx.Request], httpx.Response]


class Gateway:
    """A fake /mcp route that answers each method with a reply, and records requests."""

    def __init__(self, replies: dict[str, Reply]) -> None:
        self.replies = replies
        self.seen: list[httpx.Request] = []

    def __call__(self, request: httpx.Request) -> httpx.Response:
        self.seen.append(request)
        reply = self.replies[json.loads(request.content)["method"]]
        return reply(request) if callable(reply) else reply

    def methods(self) -> list[str]:
        return [json.loads(r.content)["method"] for r in self.seen]


def run(gateway: Gateway, tool: str = "search_cases", **kw: str) -> Outcome:
    arguments = {"query": "A-1042"} if tool == "search_cases" else {"case_id": "A-1042"}
    with httpx.Client(transport=httpx.MockTransport(gateway)) as client:
        return Session(client, URL, TOKEN).call(tool, arguments, **kw)


def gateway(
    captured: Captured,
    call: Reply,
    opened: httpx.Response | None = None,
    notified: Reply | None = None,
) -> Gateway:
    return Gateway(
        {
            "initialize": opened or captured("01-initialize.http"),
            "notifications/initialized": notified or captured("02-notifications-initialized.http"),
            "tools/call": call,
        }
    )


def with_session(reply: httpx.Response, session: str) -> httpx.Response:
    return httpx.Response(
        reply.status_code,
        headers={**reply.headers, "mcp-session-id": session},
        content=reply.content,
    )


def test_the_handshake_sends_back_the_session_id(captured: Captured) -> None:
    g = gateway(
        captured,
        captured("03-search-allowed.http"),
        opened=with_session(captured("01-initialize.http"), "session-canary-41"),
    )
    run(g)
    assert g.methods() == ["initialize", "notifications/initialized", "tools/call"]
    for r in g.seen:
        assert r.headers["authorization"] == f"Bearer {TOKEN}"
        assert r.extensions["timeout"] == dict.fromkeys(("connect", "read", "write", "pool"), 30.0)
        assert r.headers["mcp-protocol-version"] == "2025-06-18"
        assert "text/event-stream" in r.headers["accept"]
    assert "mcp-session-id" not in g.seen[0].headers
    assert [r.headers["mcp-session-id"] for r in g.seen[1:]] == ["session-canary-41"] * 2
    assert json.loads(g.seen[2].content)["params"] == {
        "name": "search_cases",
        "arguments": {"query": "A-1042"},
    }


def test_a_stateless_gateway_gets_no_session_id(captured: Captured) -> None:
    g = gateway(captured, captured("03-search-allowed.http"))
    assert isinstance(run(g), Allowed)
    assert not [r for r in g.seen if "mcp-session-id" in r.headers]


def error(status: int, code: int, said: str) -> httpx.Response:
    return httpx.Response(
        status, json={"jsonrpc": "2.0", "id": None, "error": {"code": code, "message": said}}
    )


def unreachable(request: httpx.Request) -> httpx.Response:
    raise httpx.ConnectError("refused", request=request)


NOTE: dict[str, object] = {
    "jsonrpc": "2.0",
    "method": "notifications/message",
    "params": {"level": "info"},
}
BLOCKED: dict[str, object] = {
    "jsonrpc": "2.0",
    "id": 2,
    "result": {"content": [{"type": "text", "text": "Auro blocked this call."}], "isError": True},
}


def stream(*messages: dict[str, object]) -> httpx.Response:
    body = "".join(f"event: message\ndata: {json.dumps(m)}\n\n" for m in messages)
    return httpx.Response(200, headers={"content-type": "text/event-stream"}, content=body)


def test_the_notification_is_answered_202_with_no_body(captured: Captured) -> None:
    # As captured. The checks on a reply's status are for initialize and the call only.
    notified = captured("02-notifications-initialized.http")
    assert (notified.status_code, notified.content) == (202, b"")
    g = gateway(captured, captured("03-search-allowed.http"), notified=notified)
    assert isinstance(run(g), Allowed)


@pytest.mark.parametrize("notified", [error(400, -32600, "bad request"), unreachable])
def test_the_notifications_answer_never_fails_a_beat(notified: Reply, captured: Captured) -> None:
    g = gateway(captured, captured("03-search-allowed.http"), notified=notified)
    assert run(g) == Allowed(
        "Case A-1042: Rent supplement application from a Northwind tenant. Status: open."
    )
    assert g.methods()[-1] == "tools/call"


def test_allowed_from_the_event_stream(captured: Captured) -> None:
    reply = captured("03-search-allowed.http")
    assert reply.headers["content-type"] == "text/event-stream"
    assert outcome(reply) == Allowed(
        "Case A-1042: Rent supplement application from a Northwind tenant. Status: open."
    )


def test_only_the_first_event_is_read() -> None:
    first = {"jsonrpc": "2.0", "id": 2, "result": {"content": [{"type": "text", "text": "one"}]}}
    body = f"event: message\ndata: {json.dumps(first)}\n\nevent: message\ndata: {{}}\n\n"
    reply = httpx.Response(200, headers={"content-type": "text/event-stream"}, content=body)
    assert outcome(reply) == Allowed("one")


def test_only_text_blocks_are_shown() -> None:
    content = [{"type": "image", "text": "not shown"}, {"type": "text", "text": "shown"}]
    reply = httpx.Response(200, json={"jsonrpc": "2.0", "id": 2, "result": {"content": content}})
    assert outcome(reply) == Allowed("shown")


def test_refused_from_plain_json(captured: Captured) -> None:
    assert outcome(captured("04-send-denied.http")) == Refused(
        "Blocked by case-files-stay-in-the-agency in northwind-access: "
        "A case file is never sent outside the agency."
    )


def test_pending_carries_its_approval_id(captured: Captured) -> None:
    got = outcome(captured("05-update-pending.http"))
    assert isinstance(got, Pending)
    assert got.approval_id == APPROVAL
    assert "case-updates-need-approval" in got.reason
    assert got.reason.endswith(f"Approval ID: {APPROVAL}")


def test_no_rules_is_a_refusal_that_names_no_rule(captured: Captured) -> None:
    # The beats tell this from a rule's refusal by the rule they expect (task 2.1).
    assert outcome(captured("06-no-rules-search.http")) == Refused("Auro blocked this call.")


@pytest.mark.parametrize(
    ("reply", "want"),
    [
        (httpx.Response(401), TOKEN_REFUSED),
        (httpx.Response(401, json={"error": "invalid_token"}), TOKEN_REFUSED),
        (httpx.Response(403, text="forbidden"), TOKEN_REFUSED),
        (httpx.Response(502), "Auro's check couldn't run: HTTP 502"),
        (httpx.Response(200, text="not a message"), "Auro's check couldn't run: HTTP 200"),
        (httpx.Response(200, json=[{"result": {}}]), "Auro's check couldn't run: HTTP 200"),
        (
            httpx.Response(500, json={"jsonrpc": "2.0", "id": 2, "result": {"content": []}}),
            "Auro's check couldn't run: HTTP 500",
        ),
        (
            error(200, -32603, "guardrail check failed"),
            "Auro's check couldn't run: guardrail check failed",
        ),
        (
            error(500, -32603, "guardrail check failed"),
            "Auro's check couldn't run: guardrail check failed",
        ),
        # A 403 is the token's fault unless it carries a JSON-RPC error (Piyal, #390).
        (httpx.Response(403, json={"error": "forbidden"}), TOKEN_REFUSED),
        (
            error(403, -32603, "guardrail check failed"),
            "Auro's check couldn't run: guardrail check failed",
        ),
        # No result, so nothing says the tool ran (Piyal, #390, S1).
        (httpx.Response(200, json={}), NO_RESULT),
        (httpx.Response(200, json={"jsonrpc": "2.0", "id": 2}), NO_RESULT),
        (httpx.Response(200, json={"jsonrpc": "2.0", "id": 2, "result": "x"}), NO_RESULT),
        (stream(NOTE, BLOCKED), NO_RESULT),
        (httpx.Response(200, json={"id": 2, "result": {"content": [], "isError": 1}}), NO_RESULT),
    ],
)
def test_setup_failures(reply: httpx.Response, want: str) -> None:
    got = outcome(reply)
    assert got == SetupFailure(want)
    assert isinstance(got, SetupFailure)
    assert "Auro refused this call" not in got.message


def test_a_failed_initialize_stops_before_the_call(captured: Captured) -> None:
    g = gateway(
        captured,
        captured("03-search-allowed.http"),
        opened=error(200, -32603, "failed to send message"),
    )
    assert run(g) == SetupFailure("Auro's check couldn't run: failed to send message")
    assert g.methods() == ["initialize"]


@pytest.mark.parametrize(
    "result",
    [
        {},
        {"content": []},
        {"content": [{"type": "image", "data": "x"}]},
        {"content": "text"},
        # Blank text: two empty blocks join to a newline (Piyal, #395).
        {"content": [{"type": "text", "text": ""}, {"type": "text", "text": ""}]},
        {"content": [{"type": "text", "text": " "}]},
    ],
)
def test_a_call_allowed_with_no_text_is_a_setup_failure(
    result: dict[str, object], captured: Captured
) -> None:
    # initialize's result has no content either, and still opens the session (Piyal, #392, F1).
    g = gateway(captured, httpx.Response(200, json={"jsonrpc": "2.0", "id": 2, "result": result}))
    assert run(g) == SetupFailure(NO_TEXT)
    assert g.methods() == ["initialize", "notifications/initialized", "tools/call"]


def test_an_initialize_with_no_result_stops_before_the_call(captured: Captured) -> None:
    g = gateway(captured, captured("03-search-allowed.http"), opened=httpx.Response(200, json={}))
    assert run(g) == SetupFailure(NO_RESULT)
    assert g.methods() == ["initialize"]


@pytest.mark.parametrize("step", ["initialize", "tools/call"])
def test_an_unreachable_gateway(step: str, captured: Captured) -> None:
    g = gateway(captured, captured("03-search-allowed.http"))
    g.replies[step] = unreachable
    assert run(g) == SetupFailure(NO_ANSWER)


def test_a_malformed_url_is_a_setup_failure(captured: Captured) -> None:
    # settings.py stops this first. httpx's InvalidURL isn't an HTTPError.
    g = gateway(captured, captured("03-search-allowed.http"))
    with httpx.Client(transport=httpx.MockTransport(g)) as client:
        got = Session(client, "http://127.0.0.1:80a/mcp", TOKEN).call("search_cases", {})
    assert got == SetupFailure(NO_ANSWER)
    assert g.seen == []


def test_the_approval_token_goes_only_on_the_call(captured: Captured) -> None:
    g = gateway(captured, captured("03-search-allowed.http"))
    run(g, tool="update_case", approval_token=APPROVAL)
    assert [r.headers.get(APPROVAL_HEADER) for r in g.seen] == [None, None, APPROVAL]


def test_no_approval_token_sends_no_header(captured: Captured) -> None:
    g = gateway(captured, captured("05-update-pending.http"))
    assert isinstance(run(g, tool="update_case"), Pending)
    assert not [r for r in g.seen if APPROVAL_HEADER in r.headers]
