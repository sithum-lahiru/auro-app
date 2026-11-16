"""Connect's Auro client: where the token may go, what's sent, and what an error keeps."""

import asyncio
import email.utils
import http.server
import json
import socket
import threading
from collections.abc import Callable
from datetime import UTC, datetime, timedelta

import httpx
import pytest

from auro_connect.api import ApiConfigError, ApiError, Auro, Run, check_url
from auro_models.generated import ConnectInteraction, ConnectLabel, ConnectSourceKind

RUN = "5eed0000-0000-4000-8000-00000000c001"
TOKEN = "nw-connect-token"  # noqa: S105, fictional


def auro_answering(*answers: httpx.Response | Exception) -> tuple[Auro, list[httpx.Request]]:
    """An Auro whose nth call gets answers[n], or the last one; an exception is raised."""
    seen: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen.append(request)
        answer = answers[min(len(seen), len(answers)) - 1]
        if isinstance(answer, Exception):
            raise answer
        return answer

    return Auro("http://127.0.0.1:8080", TOKEN, transport=httpx.MockTransport(handler)), seen


@pytest.mark.parametrize(
    "url",
    [
        "https://auro.northwind.example",
        "https://auro.northwind.example/",
        "http://127.0.0.1:8080",
        "http://localhost:8080",
        "http://[::1]:8080",
    ],
)
def test_the_token_may_go_to_https_or_to_loopback(url: str) -> None:
    assert check_url(url) == url.rstrip("/")


@pytest.mark.parametrize(
    "url",
    [
        "http://registry:8080",  # plain HTTP inside a Compose network
        "http://10.0.0.5:8080",
        "http://127.0.0.1.northwind.example",
        "ftp://127.0.0.1",
        "https://nw-user:nw-secret@auro.northwind.example",
        "https://auro.northwind.example/?next=nw-secret",
        "https://auro.northwind.example:port",
        "auro.northwind.example",
        " https://auro.northwind.example",
        "https://auro.northwind.example\n",
        "https://auro.nörthwind.example",
        "",
    ],
)
def test_any_other_url_is_refused_without_quoting_it(url: str) -> None:
    with pytest.raises(ApiConfigError) as err:
        Auro(url, TOKEN)
    assert "AURO_API_URL" in str(err.value)
    assert "northwind" not in str(err.value) and "nw-secret" not in str(err.value)


@pytest.mark.parametrize("token", ["nw-token\n", "nw token", "nw-tökén"])
def test_a_token_no_header_can_carry_is_refused_without_quoting_it(token: str) -> None:
    with pytest.raises(ApiConfigError) as err:
        Auro("http://127.0.0.1:8080", token)
    assert "AURO_API_TOKEN" in str(err.value) and "nw" not in str(err.value)


def test_connect_wont_start_without_its_url_or_token() -> None:
    with pytest.raises(ApiConfigError, match="AURO_API_URL"):
        Auro.from_env({})
    with pytest.raises(ApiConfigError, match="AURO_API_TOKEN"):
        Auro.from_env({"AURO_API_URL": "http://127.0.0.1:8080"})


def test_a_run_opens_with_the_token_and_gives_its_id_and_cursor() -> None:
    answer = {
        "id": RUN,
        "sourceId": "5eed0000-0000-4000-8000-00000000c002",
        "kind": "audit",
        "status": "running",
        "cursor": "2026-11-12T09:00:00Z",
        "startedAt": "2026-11-13T09:00:00Z",
    }
    auro, seen = auro_answering(httpx.Response(201, json=answer))
    run = asyncio.run(auro.open_run("microsoft", ConnectSourceKind.audit, "nw-tenant"))
    assert run == Run(id=RUN, cursor="2026-11-12T09:00:00Z")
    assert seen[0].method == "POST" and seen[0].url.path == "/api/v1/connect-runs"
    assert seen[0].headers["Authorization"] == f"Bearer {TOKEN}"
    assert json.loads(seen[0].content) == {
        "vendor": "microsoft",
        "kind": "audit",
        "accountRef": "nw-tenant",
    }


def test_an_answer_that_isnt_a_run_fails_without_quoting_it() -> None:
    auro, _ = auro_answering(httpx.Response(201, json={"id": "NW-2026-0042"}))
    with pytest.raises(ApiError) as err:
        asyncio.run(auro.open_run("microsoft", ConnectSourceKind.audit, "nw-tenant"))
    assert err.value.problem == "not-a-run"
    assert "NW-2026-0042" not in f"{err.value!s} {err.value.__cause__!r} {err.value.__context__!r}"


def test_closing_a_run_sends_no_nulls() -> None:
    auro, seen = auro_answering(httpx.Response(200, json={}))
    asyncio.run(auro.succeed(RUN, None, 7))
    asyncio.run(auro.fail(RUN, "microsoft_throttled", 3))
    assert [r.url.path for r in seen] == [
        f"/api/v1/connect-runs/{RUN}/succeed",
        f"/api/v1/connect-runs/{RUN}/fail",
    ]
    assert json.loads(seen[0].content) == {"recordsRead": 7}
    assert json.loads(seen[1].content) == {"code": "microsoft_throttled", "recordsRead": 3}


@pytest.mark.parametrize(
    ("detail", "field"),
    [
        ("Interaction 7: on_behalf_of isn't a person.", "on_behalf_of"),  # the registry's own
        ("Interaction 7: actor.type must be person, not NW-2026-0042.", "actor.type"),
    ],
)
def test_a_refused_batch_keeps_the_index_and_the_field_and_nothing_else(
    an_interaction: Callable[[int], ConnectInteraction], detail: str, field: str
) -> None:
    problem = {"type": "invalid-request", "status": 400, "title": "T", "detail": detail}
    auro, _ = auro_answering(httpx.Response(400, json=problem))
    with pytest.raises(ApiError) as err:
        asyncio.run(auro.put_interactions(RUN, [an_interaction(1)]))
    e = err.value
    assert (e.operation, e.status, e.problem) == ("interactions", 400, "invalid-request")
    assert (e.index, e.field) == (7, field)
    assert "NW-2026-0042" not in f"{e!s} {e!r} {vars(e)}" and "person" not in f"{vars(e)}"


def test_a_catalogue_is_sent_and_an_empty_one_raises_before_any_call() -> None:
    auro, seen = auro_answering(httpx.Response(200, json={}))
    asyncio.run(auro.put_labels(RUN, [ConnectLabel(externalId="nw-label-pi")]))
    assert seen[0].method == "PUT" and seen[0].url.path == f"/api/v1/connect-runs/{RUN}/labels"
    with pytest.raises(ValueError, match="labels"):  # pydantic's, not ApiError
        asyncio.run(auro.put_labels(RUN, []))
    assert len(seen) == 1


def test_a_problem_type_that_isnt_a_slug_is_never_kept() -> None:
    problem = {"type": "https://problems.example/NW-2026-0042", "status": 400}
    auro, _ = auro_answering(httpx.Response(400, json=problem))
    with pytest.raises(ApiError) as err:
        asyncio.run(auro.fail(RUN, "microsoft_error", 0))
    assert err.value.problem == "no-type"
    assert "NW-2026-0042" not in f"{err.value!s} {vars(err.value)}"


@pytest.mark.parametrize(
    ("retry_after", "seconds"),
    [
        ("120", 120.0),
        (timedelta(seconds=90), 90.0),  # as a date, that long from now
        (timedelta(hours=-1), 0.0),
        ("soon", None),
    ],
)
def test_an_error_carries_auros_retry_after(
    an_interaction: Callable[[int], ConnectInteraction],
    retry_after: str | timedelta,
    seconds: float | None,
) -> None:
    # A date is made here, not when pytest collects the tests, so a slow run
    # can't use up the 2 s the last line allows.
    header = (
        retry_after
        if isinstance(retry_after, str)
        else email.utils.format_datetime(datetime.now(UTC) + retry_after)
    )
    answer = httpx.Response(503, headers={"Retry-After": header}, text="Bad gateway")
    auro, seen = auro_answering(answer)
    with pytest.raises(ApiError) as err:
        asyncio.run(auro.put_interactions(RUN, [an_interaction(1)]))
    assert (err.value.status, err.value.problem) == (503, "no-type")
    sent = json.loads(seen[0].content)["interactions"][0]
    assert seen[0].method == "PUT" and "person" not in sent and "appClass" not in sent
    got = err.value.retry_after
    assert got is None if seconds is None else got is not None and abs(got - seconds) < 2


def test_no_answer_and_a_redirect_both_fail_and_the_token_stays_put() -> None:
    elsewhere = httpx.Response(307, headers={"Location": "https://elsewhere.example/"})
    auro, seen = auro_answering(httpx.ConnectError(f"refused {TOKEN}"), elsewhere)
    with pytest.raises(ApiError) as err:
        asyncio.run(auro.fail(RUN, "microsoft_error", 0))
    assert (err.value.status, err.value.problem) == (0, "no-answer")
    assert TOKEN not in f"{err.value!s} {err.value.__cause__!r} {err.value.__context__!r}"
    with pytest.raises(ApiError) as err:
        asyncio.run(auro.fail(RUN, "microsoft_error", 0))
    assert err.value.status == 307 and len(seen) == 2


def test_a_proxy_in_the_environment_never_carries_a_loopback_call(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    got: list[str] = []

    class Registry(http.server.BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            got.append(self.headers["Authorization"])
            self.send_response(200)
            self.send_header("Content-Length", "2")
            self.end_headers()
            self.wfile.write(b"{}")

        def log_message(self, format: str, *args: object) -> None:
            return None

    with socket.socket() as unused:  # a port nothing listens on, for the proxy
        unused.bind(("127.0.0.1", 0))
        proxy = f"http://127.0.0.1:{unused.getsockname()[1]}"
    for name in ("HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"):
        monkeypatch.setenv(name, proxy)
    monkeypatch.delenv("NO_PROXY", raising=False)
    monkeypatch.delenv("no_proxy", raising=False)
    with http.server.HTTPServer(("127.0.0.1", 0), Registry) as registry:
        threading.Thread(target=registry.serve_forever, daemon=True).start()
        auro = Auro(f"http://127.0.0.1:{registry.server_port}", TOKEN)
        asyncio.run(auro.fail(RUN, "microsoft_error", 0))  # through the proxy, it would raise
        registry.shutdown()
    assert got == [f"Bearer {TOKEN}"]
