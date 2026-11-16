"""Connect's Graph client: retries, Retry-After, fail codes, and quiet loggers."""

import asyncio
import email.utils
import logging
from collections.abc import Sequence
from datetime import UTC, datetime, timedelta

import httpx
import pytest
from azure.core.credentials_async import AsyncTokenCredential

from auro_connect.microsoft.graph import MAX_WAIT, Graph, Json, MicrosoftError

SHARE = "u!aHR0cHM6Ly9ub3J0aHdpbmQuc2hhcmVwb2ludC5jb20vc2l0ZXMvTlctc2VjcmV0"


def graph_answering(
    credential: AsyncTokenCredential,
    answers: Sequence[httpx.Response | Exception],
    waits: list[float],
) -> tuple[Graph, list[httpx.Request]]:
    """A Graph whose nth call gets answers[n], or the last one; an exception is raised."""
    seen: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen.append(request)
        answer = answers[min(len(seen), len(answers)) - 1]
        if isinstance(answer, Exception):
            raise answer
        return answer

    async def sleep(seconds: float) -> None:
        waits.append(seconds)

    return Graph(credential, transport=httpx.MockTransport(handler), sleep=sleep), seen


def test_a_retry_honours_retry_after_and_the_cap(credential: AsyncTokenCredential) -> None:
    waits: list[float] = []
    answers = [
        httpx.Response(503, headers={"Retry-After": "3"}),
        httpx.Response(429, headers={"Retry-After": "999"}),
        httpx.Response(200, json={"ok": True}),
    ]
    graph, seen = graph_answering(credential, answers, waits)
    assert asyncio.run(graph.get(f"/shares/{SHARE}/driveItem")) == {"ok": True}
    assert waits == [3.0, MAX_WAIT] and len(seen) == 3
    assert seen[0].headers["Authorization"] == "Bearer nw-token"


def test_retries_are_capped(credential: AsyncTokenCredential) -> None:
    waits: list[float] = []
    graph, seen = graph_answering(credential, [httpx.Response(504)], waits)
    with pytest.raises(MicrosoftError) as err:
        asyncio.run(graph.get("/copilot/users/x/interactionHistory/getAllEnterpriseInteractions"))
    assert err.value.code == "microsoft_unavailable" and len(seen) == 4 and len(waits) == 3


@pytest.mark.parametrize(
    ("status", "code"),
    [
        (401, "microsoft_unauthorized"),
        (403, "microsoft_forbidden"),
        (404, "microsoft_not_found"),
        (400, "microsoft_error"),
        (302, "microsoft_error"),
    ],
)
def test_a_refusal_fails_at_once_with_its_own_code(
    credential: AsyncTokenCredential, status: int, code: str
) -> None:
    waits: list[float] = []
    body = {"error": {"code": "accessDenied", "message": f"No access: {SHARE} NW-2026-0042"}}
    graph, seen = graph_answering(credential, [httpx.Response(status, json=body)], waits)
    with pytest.raises(MicrosoftError) as err:
        asyncio.run(graph.get(f"/shares/{SHARE}/driveItem"))
    assert err.value.code == code and len(seen) == 1 and waits == []
    text = f"{err.value!s} {err.value!r} {err.value.__cause__!r} {err.value.__context__!r}"
    assert SHARE not in text and "NW-2026-0042" not in text and "accessDenied" in text


def test_a_failed_request_never_carries_the_url(credential: AsyncTokenCredential) -> None:
    waits: list[float] = []
    failure = httpx.DecodingError(f"bad body from https://graph.microsoft.com/v1.0/shares/{SHARE}")
    graph, seen = graph_answering(credential, [failure], waits)
    with pytest.raises(MicrosoftError) as err:
        asyncio.run(graph.get(f"/shares/{SHARE}/driveItem"))
    assert err.value.code == "microsoft_unavailable" and len(seen) == 4 and len(waits) == 3
    assert (
        err.value.__cause__ is None
        and err.value.__context__ is None
        and SHARE not in str(err.value)
    )


def test_pages_follow_the_next_link(credential: AsyncTokenCredential) -> None:
    answers = [
        httpx.Response(
            200,
            json={
                "value": [{"id": "a"}],
                "@odata.nextLink": "https://graph.microsoft.com/v1.0/x?$skiptoken=2",
            },
        ),
        httpx.Response(200, json={"value": [{"id": "b"}, "not an object"]}),
    ]
    graph, seen = graph_answering(credential, answers, [])

    async def collect() -> list[object]:
        return [item.get("id") async for item in graph.pages("/x")]

    assert asyncio.run(collect()) == ["a", "b"]
    assert str(seen[1].url) == "https://graph.microsoft.com/v1.0/x?$skiptoken=2"


def test_request_lines_stay_out_of_the_log_even_at_debug(
    credential: AsyncTokenCredential, caplog: pytest.LogCaptureFixture
) -> None:
    graph, _ = graph_answering(credential, [httpx.Response(200, json={})], [])
    # After the client quiets them, as a DEBUG setting elsewhere would.
    for name in ("httpx", "httpcore"):
        logging.getLogger(name).setLevel(logging.DEBUG)
    caplog.set_level(logging.DEBUG)
    asyncio.run(graph.get(f"/shares/{SHARE}/driveItem"))
    assert SHARE not in caplog.text
    assert not [
        r
        for r in caplog.records
        if r.name.startswith(("httpx", "httpcore")) and r.levelno < logging.WARNING
    ]


def test_a_refused_sign_in_names_neither_tenant_nor_app(
    refused_credential: AsyncTokenCredential,
) -> None:
    sent: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        sent.append(request)
        return httpx.Response(200, json={})

    graph = Graph(refused_credential, transport=httpx.MockTransport(handler))
    with pytest.raises(MicrosoftError) as err:
        asyncio.run(graph.get("/security/dataSecurityAndGovernance/sensitivityLabels"))
    text = f"{err.value!s} {err.value.__cause__!r} {err.value.__context__!r}"
    assert err.value.code == "microsoft_unauthorized" and err.value.__context__ is None
    assert "nw-tenant-id" not in text and "nw-app-id" not in text and sent == []


def test_azure_identity_s_sign_in_warnings_stay_out_of_the_log(
    credential: AsyncTokenCredential, caplog: pytest.LogCaptureFixture
) -> None:
    Graph(credential)
    name = "azure.identity.aio._internal.get_token_mixin"
    logging.getLogger(name).setLevel(logging.DEBUG)
    caplog.set_level(logging.DEBUG)
    logging.getLogger(name).warning(
        "CertificateCredential.get_token failed: AADSTS for nw-tenant-id"
    )
    logging.getLogger(name).error("an error still shows")
    assert "nw-tenant-id" not in caplog.text and "an error still shows" in caplog.text


def test_a_next_link_off_graph_is_never_followed(credential: AsyncTokenCredential) -> None:
    answers = [
        httpx.Response(
            200, json={"value": [], "@odata.nextLink": "https://nw-elsewhere.example/v1.0/x"}
        ),
        httpx.Response(200, json={"value": []}),
    ]
    graph, seen = graph_answering(credential, answers, [])

    async def collect() -> list[Json]:
        return [item async for item in graph.pages("/x")]

    with pytest.raises(MicrosoftError) as err:
        asyncio.run(collect())
    assert err.value.code == "microsoft_error" and len(seen) == 1


def test_an_answer_that_isnt_json_fails_with_a_code(credential: AsyncTokenCredential) -> None:
    graph, _ = graph_answering(
        credential, [httpx.Response(200, text="<html>NW-2026-0042</html>")], []
    )
    with pytest.raises(MicrosoftError) as err:
        asyncio.run(graph.get("/x"))
    assert err.value.code == "microsoft_error" and "NW-2026-0042" not in str(err.value)


def test_retry_after_as_a_date_is_honoured_and_capped(credential: AsyncTokenCredential) -> None:
    waits: list[float] = []
    soon = email.utils.format_datetime(datetime.now(UTC) + timedelta(seconds=20), usegmt=True)
    late = email.utils.format_datetime(datetime.now(UTC) + timedelta(hours=1), usegmt=True)
    answers = [
        httpx.Response(503, headers={"Retry-After": soon}),
        httpx.Response(503, headers={"Retry-After": late}),
        httpx.Response(503, headers={"Retry-After": "not a date"}),
        httpx.Response(200, json={}),
    ]
    graph, _ = graph_answering(credential, answers, waits)
    asyncio.run(graph.get("/x"))
    assert 15 < waits[0] <= 20 and waits[1] == MAX_WAIT and waits[2] == 8.0


@pytest.mark.parametrize("body", [["accessDenied"], "accessDenied", 7])
def test_an_error_body_that_isnt_an_object_still_fails_with_a_code(
    credential: AsyncTokenCredential, body: object
) -> None:
    graph, _ = graph_answering(credential, [httpx.Response(403, json=body)], [])
    with pytest.raises(MicrosoftError) as err:
        asyncio.run(graph.get("/x"))
    assert (err.value.code, err.value.graph_code) == ("microsoft_forbidden", "no_error_code")
