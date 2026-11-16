"""Connect's loop: one task per source, each on its schedule from the config.

AURO-76 design.md, "One run" and "Observability". A run opens with
`POST /connect-runs`, reads Microsoft since the source's cursor, sends what it
read in batches of 100, then closes: succeeded with the new cursor, or failed
with a code, which leaves the cursor where it was so the next tick reads the
same span again. A 409 `run-in-progress` skips the tick.

Each run writes one `connect.run` line, of counts, ids and a code only. A batch
Auro refuses also gets a `connect.rejected_batch` line with the interaction's
index and the field's name. No line holds a record, a value or an exception's
text, since any of them could quote what Microsoft sent.
"""

import asyncio
import contextlib
import json
import logging
import time
from collections.abc import Awaitable, Callable
from dataclasses import asdict, dataclass, field
from datetime import UTC, datetime, timedelta

from auro_connect.api import ApiError, Auro, Run
from auro_connect.config import Config
from auro_connect.microsoft import audit, export, labels
from auro_connect.microsoft.graph import Graph, Management, MicrosoftError
from auro_connect.microsoft.mapping import Stats
from auro_models.generated import ConnectSourceKind

BATCH = 100  # the contract's limit on an interactions batch
MAX_WAIT = 3600.0  # seconds, whatever Auro's Retry-After asks for
# Closing a failed run mustn't hold up the source, or Connect's own shutdown.
FAIL_LIMIT = 10.0

log = logging.getLogger(__name__)


@dataclass
class _Result:
    """What one run did, for its connect.run line."""

    kind: ConnectSourceKind
    run_id: str | None = None  # none when the run never opened
    outcome: str = "connect_error"  # until the run says otherwise
    read: int = 0
    sent: int = 0
    stats: Stats = field(default_factory=Stats)
    wait: float = 0.0  # Auro's Retry-After


class _RunError(Exception):
    """A run that can't go on, with the code it fails with."""

    def __init__(self, code: str) -> None:
        self.code = code
        super().__init__(code)


class Loop:
    """Every source of one tenant, run against one Auro."""

    def __init__(
        self,
        config: Config,
        auro: Auro,
        graph: Graph,
        management: Management,
        *,
        sleep: Callable[[float], Awaitable[None]] = asyncio.sleep,
    ) -> None:
        self._config, self._auro, self._graph, self._management = config, auro, graph, management
        self._sleep = sleep

    async def run(self) -> None:
        """Every source on its schedule, each starting now, until cancelled."""
        s = self._config.schedules
        async with asyncio.TaskGroup() as group:
            group.create_task(self._source(ConnectSourceKind.labels, s.labels))
            group.create_task(
                self._source(ConnectSourceKind.interaction_export, s.interaction_export)
            )
            group.create_task(self._source(ConnectSourceKind.audit, s.audit))

    async def _source(self, kind: ConnectSourceKind, every: timedelta) -> None:
        while True:
            wait = await self.tick(kind)
            # Never sooner than Auro asked, if it asked.
            await self._sleep(max(every.total_seconds(), min(wait, MAX_WAIT)))

    async def tick(self, kind: ConnectSourceKind) -> float:
        """One run of one source, and its connect.run line. It answers how long
        Auro asked Connect to wait, or 0."""
        result = _Result(kind)
        started = time.monotonic()
        try:
            await self._run(result)
        except asyncio.CancelledError:
            # Connect is stopping. Left open, the run would block its source
            # for the hour Auro takes to call it abandoned.
            result.outcome = "connect_stopped"
            await self._fail(result)
            raise
        finally:
            _line(
                logging.INFO,
                "connect.run",
                result,
                outcome=result.outcome,
                read=result.read,
                sent=result.sent,
                **asdict(
                    result.stats
                ),  # dropped, ref_conflicts, unmapped, unresolved, users_skipped
                duration_ms=round((time.monotonic() - started) * 1000),
            )
        return result.wait

    async def _run(self, result: _Result) -> None:
        """Open the run, read, send and close it. Whatever goes wrong becomes
        the run's outcome, so one bad run never ends its source's task."""
        try:
            run = await self._auro.open_run(
                self._config.vendor, result.kind, self._config.tenant_id
            )
            result.run_id = run.id
            cursor = await self._read_and_send(run, result)
            await self._auro.succeed(run.id, cursor, result.read)
            result.outcome = "ok"
            return
        except (MicrosoftError, _RunError) as e:
            result.outcome = e.code
        except ApiError as e:
            result.outcome, result.wait = _code(e), e.retry_after or 0.0
            if result.outcome == "rejected_batch":
                _line(
                    logging.ERROR,
                    "connect.rejected_batch",
                    result,
                    batch=result.sent // BATCH,
                    index=e.index,
                    field=e.field,
                )
        except Exception as e:
            # A bug in Connect, such as a record the mapping let through and the
            # contract refuses. Only its class is logged: its text may quote a value.
            result.outcome = "connect_error"
            _line(logging.ERROR, "connect.error", result, error=type(e).__name__)
        await self._fail(result)

    async def _read_and_send(self, run: Run, result: _Result) -> str | None:
        """Read the source since the run's cursor and send it. Answers the new cursor."""
        if result.kind is ConnectSourceKind.labels:
            catalogue = await labels.catalogue(self._graph, result.stats)
            result.read = len(catalogue)
            if not catalogue:
                # Sending none would retire every label, and no labels at all is
                # likelier Microsoft's fault than the tenant's state.
                raise _RunError("microsoft_no_labels")
            await self._auro.put_labels(run.id, catalogue)
            result.sent = len(catalogue)
            return None  # the whole catalogue is read every run
        now = datetime.now(UTC)
        if result.kind is ConnectSourceKind.interaction_export:
            got = await export.read(self._graph, self._config, run.cursor, now)
        else:
            got = await audit.read(self._management, self._graph, self._config, run.cursor, now)
        result.read, result.stats = got.records, got.stats
        for start in range(0, len(got.interactions), BATCH):
            batch = got.interactions[start : start + BATCH]
            await self._auro.put_interactions(run.id, batch)
            result.sent += len(batch)
        return got.cursor

    async def _fail(self, result: _Result) -> None:
        """Close the run as failed, if it opened. If Auro can't be told, it calls
        the run abandoned after an hour, and the source's ticks skip until then."""
        if result.run_id is None:
            return
        # Whatever stops the call, the run has already failed, and raising here
        # would end every source's task while /healthz still answered.
        with contextlib.suppress(Exception):
            async with asyncio.timeout(FAIL_LIMIT):
                await self._auro.fail(result.run_id, result.outcome, result.read)


def _code(e: ApiError) -> str:
    """The run's outcome for a call Auro refused or didn't answer."""
    if e.operation == "create" and e.problem == "run-in-progress":
        return "run_in_progress"  # the tick is skipped
    if e.operation == "interactions" and e.status == 503:
        return "authorizer_unavailable"  # passing: the next tick retries
    if e.operation in ("labels", "interactions") and e.status == 400:
        return "rejected_batch"
    if e.operation == "interactions" and e.status == 500:
        return "rejected_batch"  # Auro and its Authorizer disagree about the contract
    if e.status == 401:
        return "auro_unauthorized"
    return "auro_unavailable" if e.status == 0 or e.status >= 500 else "auro_error"


def _line(level: int, event: str, result: _Result, **fields: object) -> None:
    """One JSON log line for a run."""
    out = {
        "time": datetime.now(UTC).isoformat(timespec="milliseconds"),
        "event": event,
        "kind": result.kind.value,
        "run_id": result.run_id,
        **fields,
    }
    log.log(level, json.dumps(out))
