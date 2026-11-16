"""Connect's loop: one run per tick, batches of 100, a code for every failure, one log line."""

import asyncio
import json
import logging
from collections.abc import Callable
from typing import cast

import httpx
import pytest
from fastapi.testclient import TestClient

from auro_connect.api import ApiConfigError, Auro
from auro_connect.app import app
from auro_connect.config import Config
from auro_connect.loop import Loop
from auro_connect.microsoft import audit, export, labels
from auro_connect.microsoft.graph import Graph, Management, MicrosoftError
from auro_connect.microsoft.mapping import Stats
from auro_models.generated import ConnectInteraction, ConnectLabel, ConnectSourceKind

RUN = "5eed0000-0000-4000-8000-00000000c001"
EXPORT = ConnectSourceKind.interaction_export
type Make = Callable[[int], ConnectInteraction]


class Registry:
    """Auro's Connect operations, as the loop sees them. Each call is kept as its
    last path segment and its body, and answers 2xx unless `answers` holds one,
    which is raised if it's an exception."""

    def __init__(self, config: Config, sleeps: list[float] | None = None) -> None:
        self.calls: list[tuple[str, dict[str, object]]] = []
        self.answers: dict[str, list[httpx.Response | Exception]] = {}
        self._sleeps = sleeps
        auro = Auro(
            "http://127.0.0.1:8080", "nw-token", transport=httpx.MockTransport(self._handle)
        )
        none = cast(object, None)  # the tests replace every read, so neither client is called
        self.loop = Loop(config, auro, cast(Graph, none), cast(Management, none), sleep=self._sleep)

    def _handle(self, request: httpx.Request) -> httpx.Response:
        op = request.url.path.rsplit("/", 1)[-1]
        self.calls.append((op, json.loads(request.content)))
        if self.answers.get(op):
            answer = self.answers[op].pop(0)
            if isinstance(answer, Exception):
                raise answer
            return answer
        run = {"id": RUN, "sourceId": RUN, "kind": "audit", "status": "running"}
        run |= {"cursor": "2026-11-13T08:00:00Z", "startedAt": "2026-11-13T09:00:00Z"}
        return httpx.Response(201 if op == "connect-runs" else 200, json=run)

    async def _sleep(self, seconds: float) -> None:
        if self._sleeps is not None:
            self._sleeps.append(seconds)
        await asyncio.Event().wait()  # the test cancels the loop before any second tick

    def ops(self) -> list[str]:
        return [op for op, _ in self.calls]


def problem(status: int, kind: str, **more: str) -> httpx.Response:
    headers = {"Retry-After": more.pop("retry_after")} if "retry_after" in more else {}
    body = {"type": kind, "status": status, "title": "…", **more}
    return httpx.Response(status, json=body, headers=headers)


def reads(
    monkeypatch: pytest.MonkeyPatch, got: object, cursors: list[str | None] | None = None
) -> None:
    """Make every source read `got`, or raise it."""

    async def read(*args: object) -> object:
        if cursors is not None:
            cursors.append(cast(str | None, args[-2]))
        if isinstance(got, BaseException):
            raise got
        return got

    monkeypatch.setattr(export, "read", read)
    monkeypatch.setattr(audit, "read", read)
    monkeypatch.setattr(labels, "catalogue", read)


def lines(caplog: pytest.LogCaptureFixture, event: str = "connect.run") -> list[dict[str, object]]:
    found = [json.loads(r.getMessage()) for r in caplog.records if r.name == "auro_connect.loop"]
    return [line for line in found if line["event"] == event]


@pytest.fixture(autouse=True)
def _capture(caplog: pytest.LogCaptureFixture) -> None:  # pyright: ignore[reportUnusedFunction]
    caplog.set_level(logging.INFO, logger="auro_connect.loop")


@pytest.mark.parametrize("kind", [EXPORT, ConnectSourceKind.audit])
def test_a_run_sends_batches_of_100_then_moves_the_cursor_and_logs_one_line(
    example_config: Config,
    an_interaction: Make,
    monkeypatch: pytest.MonkeyPatch,
    caplog: pytest.LogCaptureFixture,
    kind: ConnectSourceKind,
) -> None:
    got = export.ExportRead(
        interactions=[an_interaction(n) for n in range(250)],
        cursor="2026-11-13T08:59:00Z",
        records=510,
        stats=Stats(dropped=4, ref_conflicts=1, unmapped=3, unresolved=2),
    )
    cursors: list[str | None] = []
    reads(monkeypatch, got, cursors)
    registry = Registry(example_config)
    assert asyncio.run(registry.loop.tick(kind)) == 0.0

    assert registry.ops() == ["connect-runs", *["interactions"] * 3, "succeed"]
    opened = {"vendor": "microsoft", "kind": kind.value, "accountRef": example_config.tenant_id}
    assert registry.calls[0][1] == opened and cursors == ["2026-11-13T08:00:00Z"]
    sizes = [len(cast(list[object], body["interactions"])) for _, body in registry.calls[1:4]]
    assert sizes == [100, 100, 50]
    assert registry.calls[4][1] == {"cursorAfter": "2026-11-13T08:59:00Z", "recordsRead": 510}
    (line,) = lines(caplog)
    assert isinstance(line.pop("time"), str) and isinstance(line.pop("duration_ms"), int)
    counts = {"dropped": 4, "ref_conflicts": 1, "unmapped": 3, "unresolved": 2, "users_skipped": 0}
    run = {"event": "connect.run", "kind": kind.value, "run_id": RUN, "outcome": "ok"}
    assert line == run | {"read": 510, "sent": 250} | counts


@pytest.mark.parametrize(
    ("catalogue", "ops", "last"),
    [
        (
            [ConnectLabel(externalId="nw-label-pi"), ConnectLabel(externalId="nw-label-general")],
            ["connect-runs", "labels", "succeed"],
            {"recordsRead": 2},  # no cursor: the whole catalogue is read every run
        ),
        # None at all would retire every label, so it's never sent.
        ([], ["connect-runs", "fail"], {"code": "microsoft_no_labels", "recordsRead": 0}),
    ],
)
def test_a_labels_run_sends_the_catalogue_unless_its_empty(
    example_config: Config,
    monkeypatch: pytest.MonkeyPatch,
    catalogue: list[ConnectLabel],
    ops: list[str],
    last: dict[str, object],
) -> None:
    reads(monkeypatch, catalogue)
    registry = Registry(example_config)
    asyncio.run(registry.loop.tick(ConnectSourceKind.labels))
    assert registry.ops() == ops and registry.calls[-1][1] == last


@pytest.mark.parametrize(
    ("answer", "code"),
    [
        (problem(503, "unavailable"), "authorizer_unavailable"),
        (problem(500, "internal"), "rejected_batch"),
        (
            problem(400, "invalid-request", detail="Interaction 7: actor.type is NW-2026-0042."),
            "rejected_batch",
        ),
    ],
)
def test_a_batch_auro_wont_take_fails_the_run_and_keeps_the_cursor(
    example_config: Config,
    an_interaction: Make,
    monkeypatch: pytest.MonkeyPatch,
    caplog: pytest.LogCaptureFixture,
    answer: httpx.Response,
    code: str,
) -> None:
    reads(monkeypatch, export.ExportRead(interactions=[an_interaction(n) for n in range(150)]))
    registry = Registry(example_config)
    registry.answers["interactions"] = [httpx.Response(200, json={"results": []}), answer]
    asyncio.run(registry.loop.tick(EXPORT))

    assert registry.ops() == ["connect-runs", "interactions", "interactions", "fail"]
    assert registry.calls[-1][1] == {"code": code, "recordsRead": 0}
    (line,) = lines(caplog)
    assert (line["outcome"], line["sent"]) == (code, 100)
    rejected = lines(caplog, "connect.rejected_batch")
    if answer.status_code == 400:  # the second batch, its eighth interaction, and no value
        assert [(r["batch"], r["index"], r["field"]) for r in rejected] == [(1, 7, "actor.type")]
    assert len(rejected) == (code == "rejected_batch") and "NW-2026-0042" not in caplog.text


@pytest.mark.parametrize(
    ("raised", "code"),
    [
        (MicrosoftError(429, "TooManyRequests"), "microsoft_throttled"),
        (ValueError("Summarise NW-2026-0042"), "connect_error"),  # a bug: only its class is logged
    ],
)
def test_a_failed_read_fails_the_run_with_a_code_and_the_source_goes_on(
    example_config: Config,
    monkeypatch: pytest.MonkeyPatch,
    caplog: pytest.LogCaptureFixture,
    raised: Exception,
    code: str,
) -> None:
    reads(monkeypatch, raised)
    registry = Registry(example_config)
    asyncio.run(registry.loop.tick(ConnectSourceKind.audit))  # it doesn't raise
    assert registry.ops() == ["connect-runs", "fail"]
    assert registry.calls[-1][1] == {"code": code, "recordsRead": 0}
    assert [line["outcome"] for line in lines(caplog)] == [code]
    assert [e["error"] for e in lines(caplog, "connect.error")] == ["ValueError"] * (
        code == "connect_error"
    )
    assert "NW-2026-0042" not in caplog.text


@pytest.mark.parametrize(
    ("op", "answer", "code"),
    [
        ("connect-runs", problem(409, "run-in-progress"), "run_in_progress"),  # the tick is skipped
        ("connect-runs", httpx.Response(401), "auro_unauthorized"),
        ("connect-runs", httpx.Response(404), "auro_error"),
        ("connect-runs", httpx.ConnectError("refused"), "auro_unavailable"),
        ("labels", problem(400, "invalid-request"), "rejected_batch"),
        (
            "labels",
            problem(503, "unavailable"),
            "auro_unavailable",
        ),  # no Authorizer in a labels run
        ("fail", RuntimeError("closed"), "microsoft_no_labels"),  # Auro can't even be told
    ],
)
def test_any_other_refusal_has_its_outcome_and_never_ends_the_source(
    example_config: Config,
    monkeypatch: pytest.MonkeyPatch,
    caplog: pytest.LogCaptureFixture,
    op: str,
    answer: httpx.Response | Exception,
    code: str,
) -> None:
    reads(monkeypatch, [] if op == "fail" else [ConnectLabel(externalId="nw-label-pi")])
    registry = Registry(example_config)
    registry.answers[op] = [answer]
    asyncio.run(registry.loop.tick(ConnectSourceKind.labels))  # it doesn't raise
    (line,) = lines(caplog)
    assert line["outcome"] == code
    if op == "connect-runs":  # no run opened, so there's nothing to read, send or close
        assert registry.ops() == [op] and line["run_id"] is None


def test_stopping_connect_closes_the_open_run(
    example_config: Config, monkeypatch: pytest.MonkeyPatch, caplog: pytest.LogCaptureFixture
) -> None:
    reading = asyncio.Event()

    async def read(*args: object) -> None:
        reading.set()
        await asyncio.Event().wait()

    monkeypatch.setattr(export, "read", read)
    registry = Registry(example_config)

    async def stop_mid_read() -> None:
        task = asyncio.create_task(registry.loop.tick(EXPORT))
        await reading.wait()
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task

    asyncio.run(stop_mid_read())
    assert registry.calls[-1] == ("fail", {"code": "connect_stopped", "recordsRead": 0})
    assert [line["outcome"] for line in lines(caplog)] == ["connect_stopped"]


@pytest.mark.parametrize(
    ("retry_after", "waits"),
    [(None, [300, 900, 3600]), ("1200", [1200, 1200, 3600]), ("99999", [3600, 3600, 3600])],
)
def test_each_source_keeps_its_schedule_and_waits_longer_if_auro_asks(
    example_config: Config, retry_after: str | None, waits: list[float]
) -> None:
    sleeps: list[float] = []
    registry = Registry(example_config, sleeps)
    for _ in range(3):  # one refusal for each source's first tick
        asked = problem(409, "run-in-progress", retry_after=retry_after) if retry_after else None
        registry.answers.setdefault("connect-runs", []).append(asked or httpx.Response(401))

    async def first_ticks() -> None:
        task = asyncio.create_task(registry.loop.run())
        while len(sleeps) < 3:
            await asyncio.sleep(0)
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task

    asyncio.run(first_ticks())
    assert sorted(sleeps) == waits and len(registry.calls) == 3


def test_the_app_runs_the_loop_only_once_its_configured_and_refuses_a_plain_http_auro(
    example_env: dict[str, str], credential: object, monkeypatch: pytest.MonkeyPatch
) -> None:
    loop: list[str] = []

    async def run(self: Loop) -> None:
        loop.append("started")
        try:
            await asyncio.Event().wait()
        finally:
            loop.append("stopped")

    def signed_in(config: Config) -> object:
        return credential

    monkeypatch.setattr(Loop, "run", run)
    monkeypatch.setattr("auro_connect.app.credential", signed_in)
    monkeypatch.delenv("CONNECT_CONFIG", raising=False)
    with TestClient(app) as client:
        assert client.get("/healthz").status_code == 200 and loop == []
    auro = {"AURO_API_URL": "http://127.0.0.1:8080", "AURO_API_TOKEN": "nw-token"}
    for name, value in (example_env | auro).items():
        monkeypatch.setenv(name, value)
    with TestClient(app) as client:
        assert client.get("/healthz").status_code == 200 and loop == ["started"]
    assert loop == ["started", "stopped"]
    monkeypatch.setenv("AURO_API_URL", "http://registry:8080")
    with pytest.raises(ApiConfigError, match="AURO_API_URL"), TestClient(app):
        pass
