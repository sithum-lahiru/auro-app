"""The audit source: CopilotInteraction records from the Management Activity API.

AURO-76 design.md, "The audit source". It starts the `Audit.General`
subscription if it isn't running, then reads the content blobs from the cursor
to now in windows of at most 24 hours on `contentCreated`, never earlier than 7
days ago, following `NextPageUri`. It keeps `CopilotInteraction` records only.
Each prompt in `Messages` is one interaction, keyed by `ThreadId` and its `Id`.

Microsoft's schema and its samples spell keys differently, so every key is read
without regard to case. Items come from `AccessedResources`, by `SiteUrl` with
the label Microsoft reported as `labelAtRead`, or by `Id` for a labelled entry
with no URL, such as an email. An entry's `Name` is a file name or an email's
subject, so it's never read. `Contexts` gives the document Copilot was open in:
each URL on a configured host is looked up as the export's files are, and its
label is sent as `labelAtCheck`. A `Contexts` file Graph won't resolve holds the
interaction back, counted `unresolved`.
"""

from collections.abc import Iterable
from dataclasses import dataclass, field
from datetime import UTC, datetime, timedelta
from typing import cast
from urllib.parse import urlsplit

from auro_connect.config import Config
from auro_connect.microsoft.export import ResolvedFile, Sites, resolve_file
from auro_connect.microsoft.graph import Graph, Json, Management
from auro_connect.microsoft.mapping import Entry, Stats, guid, interaction, person
from auro_models.generated import ConnectInteraction

CONTENT_TYPE = "Audit.General"
REACH = timedelta(days=7)  # the API's own limit on startTime
MARGIN = timedelta(minutes=5)  # kept clear of that limit, so a slow run isn't refused
WINDOW = timedelta(hours=24)  # the API's limit on endTime - startTime


@dataclass
class AuditRead:
    """One run's read: the interactions to send, the new cursor, and its counts."""

    interactions: list[ConnectInteraction] = field(default_factory=list[ConnectInteraction])
    cursor: str | None = None  # the end of the last window read in full
    records: int = 0
    stats: Stats = field(default_factory=Stats)


async def read(
    management: Management, graph: Graph, config: Config, cursor: str | None, now: datetime
) -> AuditRead:
    """Every CopilotInteraction since cursor, in windows, to now. A failed call
    raises MicrosoftError, so the run fails and keeps its cursor."""
    await ensure_subscription(management)
    floor = now - REACH + MARGIN
    start = max(_parse_time(cursor), floor) if cursor else floor
    out = AuditRead(cursor=cursor)
    files: dict[str, ResolvedFile | None] = {}
    sites: Sites = {}
    while start < now:
        end = min(start + WINDOW, now)
        params = {"contentType": CONTENT_TYPE, "startTime": _api(start), "endTime": _api(end)}
        async for blob in management.listing("/subscriptions/content", params):
            uri = _key(blob, "contentUri")
            if not isinstance(uri, str):
                continue
            async for raw in management.listing(uri):
                if str(_key(raw, "Operation") or "").lower() != "copilotinteraction":
                    continue
                out.records += 1
                for sent in await _interactions(graph, config, out.stats, files, sites, raw):
                    out.interactions.append(sent)
        out.cursor, start = _iso(end), end  # this window is read in full
    return out


async def ensure_subscription(management: Management) -> None:
    """Start Audit.General unless it's enabled. Listing first keeps it idempotent."""
    async for sub in management.listing("/subscriptions/list"):
        if (
            _key(sub, "contentType") == CONTENT_TYPE
            and str(_key(sub, "status")).lower() == "enabled"
        ):
            return
    await management.post(f"/subscriptions/start?contentType={CONTENT_TYPE}")


def _key(raw: Json, name: str) -> object:
    """raw[name], whatever case Microsoft spelled it in."""
    if name in raw:
        return raw[name]
    lower = name.lower()
    return next((v for k, v in raw.items() if k.lower() == lower), None)


def _objects(value: object) -> Iterable[Json]:
    for item in cast(list[object], value if isinstance(value, list) else []):
        if isinstance(item, dict):
            yield cast(Json, item)


def _text(value: object) -> str | None:
    return value if isinstance(value, str) and value else None


async def _interactions(
    graph: Graph,
    config: Config,
    stats: Stats,
    files: dict[str, ResolvedFile | None],
    sites: Sites,
    raw: Json,
) -> list[ConnectInteraction]:
    """One interaction per prompt in the record's Messages, sharing its items."""
    data = _key(raw, "CopilotEventData")
    event = cast(Json, data) if isinstance(data, dict) else {}
    thread, created = _text(_key(event, "ThreadId")), _text(_key(raw, "CreationTime"))
    prompts = [
        m
        for m in _objects(_key(event, "Messages"))
        if _key(m, "isPrompt") is True and _text(_key(m, "Id"))
    ]
    if thread is None or created is None or not prompts:
        return []
    try:
        occurred = _parse_time(created)
    except ValueError:
        return []
    entries = list(_accessed(event))
    for url in dict.fromkeys(_contexts(event, config)):
        if url not in files:
            files[url] = await resolve_file(graph, url, sites)
        found = files[url]
        if found is None:
            stats.unresolved += len(prompts)  # sending without it could lose its label
            return []
        entries.append(Entry(url=found.url, item_id=found.item_id, label_at_check=found.label))
    oid = guid(_text(_key(raw, "UserKey")))
    out: list[ConnectInteraction] = []
    for message in prompts:
        sent = interaction(
            config,
            stats,
            thread_ref=thread,
            message_ref=cast(str, _key(message, "Id")),
            occurred_at=occurred,
            person=person(config.tenant_id, oid) if oid else None,
            app=_text(_key(event, "AppHost")),
            entries=entries,
        )
        if sent is not None:
            out.append(sent)
    return out


def _accessed(event: Json) -> Iterable[Entry]:
    """AccessedResources as entries: a file by its SiteUrl, or an entry with no
    URL, such as an email, by its Id. Name is never read."""
    for res in _objects(_key(event, "AccessedResources")):
        label = _text(_key(res, "SensitivityLabelId"))
        url = _text(_key(res, "SiteUrl"))
        if url:
            yield Entry(url=url, item_id=_text(_key(res, "listItemUniqueId")), label_at_read=label)
        elif entry_id := _text(_key(res, "Id")):
            yield Entry(entry_id=entry_id, label_at_read=label)


def _contexts(event: Json, config: Config) -> Iterable[str]:
    """The Contexts URLs on a configured host. Others, such as a Teams chat, aren't files."""
    hosts = {urlsplit(r.site).hostname for r in config.resources}
    for ctx in _objects(_key(event, "Contexts")):
        url = _text(_key(ctx, "Id"))
        if url and url.startswith("https://") and urlsplit(url).hostname in hosts:
            yield url


def _parse_time(text: str) -> datetime:
    """An audit time, which has no zone and is UTC, or one of Connect's cursors."""
    when = datetime.fromisoformat(text)
    return (when if when.tzinfo else when.replace(tzinfo=UTC)).astimezone(UTC)


def _api(when: datetime) -> str:
    """The Management API's form: UTC, to the second, with no zone."""
    return when.astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%S")


def _iso(when: datetime) -> str:
    return when.astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
