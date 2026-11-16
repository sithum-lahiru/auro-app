"""The export source: Copilot interactions from Graph's interaction export.

AURO-76 design.md, "The export source", with the demo tenant's checks of 12 and
13 Nov. For each user with Copilot, it reads `getAllEnterpriseInteractions`
between both `createdDateTime` bounds. Each prompt is one interaction, joined
to its responses by `requestId`. Its files come from `attachments`, `contexts`
and `links` of type `File`. Each one on a configured SharePoint host is looked
up for its SharePoint id and `webUrl`, a `Doc.aspx` link by its `sourcedoc` in
its site's libraries and anything else, or a link that route misses, through
`/shares`. `extractSensitivityLabels` then gives `label_at_check`. A file Graph won't resolve
holds its interaction back, counted `unresolved`.

Content never leaves the parser. `$select` can't leave `body` out (the checks
showed Graph ignores it), so the parser reads only ids, times, URLs and the
app, and never `body`, a card's `content`, a name or a subject. URLs go only to
Graph's lookups and to mapping.py, and never into a log line or an error.
"""

import base64
from collections.abc import Iterable
from dataclasses import dataclass, field
from datetime import UTC, datetime, timedelta
from typing import cast
from urllib.parse import parse_qsl, quote, unquote, urlsplit

from auro_connect.config import Config
from auro_connect.microsoft.graph import Graph, Json, MicrosoftError
from auro_connect.microsoft.mapping import (
    Entry,
    Stats,
    guid,
    interaction,
    person,
    without_sharing_prefix,
)
from auro_models.generated import ConnectInteraction

FIRST_REACH = timedelta(days=7)  # a source's first run, the audit's reach too
OVERLAP = timedelta(minutes=5)  # read again before the cursor; the unique keys absorb it
# A file Graph won't resolve or label, as against a failing call: refused, gone,
# a URL /shares can't read, or locked, as extractSensitivityLabels answers for a
# double-key encrypted file. Failing the run instead would keep its cursor and
# meet the same file every tick, so one file would stop the source.
_UNRESOLVED = frozenset({400, 403, 404, 423})
_NO_HISTORY = frozenset({403, 404})  # a user whose history Graph won't give
# M365_COPILOT_BUSINESS_CHAT, the plan every Microsoft 365 Copilot licence has.
# A name match would take Copilot Studio's plans for it too.
_COPILOT_PLAN = "3f30311c-6b1e-48a4-ab79-725b469da960"
_DOC_ASPX = "/_layouts/15/doc.aspx"
_ITEM = {"$select": "id,webUrl,sharepointIds,parentReference"}
# A run's site lookups: each site's libraries by host and path, or None for a
# site Graph refused, so it's asked once a run.
Sites = dict[tuple[str, str], list[str] | None]


@dataclass
class ExportRead:
    """One run's read: the interactions to send, the new cursor, and its counts."""

    interactions: list[ConnectInteraction] = field(default_factory=list[ConnectInteraction])
    cursor: str | None = None  # the newest createdDateTime seen, as Graph wrote it
    records: int = 0
    stats: Stats = field(default_factory=Stats)


@dataclass
class _Record:
    """An export record as the parser keeps it: no body, no name, no card."""

    kind: str
    request: str
    message: str
    session: str
    created: str
    app: str | None
    person: str | None
    urls: list[str]


@dataclass
class ResolvedFile:
    """A file Graph resolved: its webUrl, SharePoint id and label. The audit's
    Contexts lookup shares it."""

    url: str
    item_id: str | None
    label: str | None


async def read(graph: Graph, config: Config, cursor: str | None, now: datetime) -> ExportRead:
    """Every interaction since cursor, less OVERLAP, or FIRST_REACH back, to now.
    A failed Graph call raises MicrosoftError, so the run fails and keeps its cursor."""
    since = _parse_time(cursor) - OVERLAP if cursor else now - FIRST_REACH
    window = f"createdDateTime gt {_iso(since)} and createdDateTime lt {_iso(now)}"
    out = ExportRead(cursor=cursor)
    files: dict[str, ResolvedFile | None] = {}  # this run's lookups, by URL
    sites: Sites = {}
    users = await copilot_users(graph)
    refused: MicrosoftError | None = None
    for user in users:
        records: list[_Record] = []
        path = f"/copilot/users/{user}/interactionHistory/getAllEnterpriseInteractions"
        try:
            async for raw in graph.pages(path, {"$filter": window, "$top": "100"}):
                record = _parse(raw)
                if record is not None:
                    records.append(record)
        except MicrosoftError as e:
            if e.status not in _NO_HISTORY:
                raise
            # One user Graph refuses mustn't stop the source for everyone else.
            # The cursor is the source's, so the others' records move it past this
            # user's, and the export never reads them. The audit still records
            # their prompts, as rows of its own.
            out.stats.users_skipped += 1
            refused = e
            continue
        for record in records:
            out.records += 1
            if out.cursor is None or _parse_time(record.created) > _parse_time(out.cursor):
                out.cursor = record.created
        for prompt, related in _joined(records):
            if not related and now - _parse_time(prompt.created) < OVERLAP:
                # Its response, with the files it read, may not be listed yet, and
                # a row is decided once. The next run reads OVERLAP back, past it.
                continue
            sent = await _interaction(graph, config, out.stats, files, sites, prompt, related)
            if sent is not None:
                out.interactions.append(sent)
    if refused is not None and out.stats.users_skipped == len(users):
        # Every user refused is Connect's own access, such as a missing consent,
        # not one user's. Fail the run, so it shows, and keep the cursor.
        raise refused
    return out


async def copilot_users(graph: Graph) -> list[str]:
    """The enabled member users whose licence has the Copilot service plan, provisioned."""
    users: list[str] = []
    async for user in graph.pages("/users", {"$select": "id,accountEnabled,userType"}):
        user_id = user.get("id")
        if not isinstance(user_id, str) or user.get("accountEnabled") is not True:
            continue
        if user.get("userType") not in (None, "Member"):
            continue
        async for licence in graph.pages(
            f"/users/{user_id}/licenseDetails", {"$select": "servicePlans"}
        ):
            if any(_copilot(p) for p in cast(list[object], licence.get("servicePlans") or [])):
                users.append(user_id)
                break
    return users


def _copilot(plan: object) -> bool:
    if not isinstance(plan, dict):
        return False
    p = cast(Json, plan)
    plan_id, status = p.get("servicePlanId"), p.get("provisioningStatus")
    return isinstance(plan_id, str) and plan_id.lower() == _COPILOT_PLAN and status == "Success"


def _parse(raw: Json) -> _Record | None:
    """The fields Connect uses, and nothing else. A record without them is skipped."""
    text = {
        k: raw.get(k)
        for k in ("interactionType", "requestId", "id", "sessionId", "createdDateTime")
    }
    if not all(isinstance(v, str) and v for v in text.values()):
        return None
    try:
        _parse_time(cast(str, text["createdDateTime"]))
    except ValueError:
        return None  # a time Graph mangled can't place the record or move the cursor
    sender = raw.get("from")
    user = cast(Json, sender).get("user") if isinstance(sender, dict) else None
    oid = cast(Json, user).get("id") if isinstance(user, dict) else None
    app = raw.get("appClass")
    return _Record(
        kind=cast(str, text["interactionType"]),
        request=cast(str, text["requestId"]),
        message=cast(str, text["id"]),
        session=cast(str, text["sessionId"]),
        created=cast(str, text["createdDateTime"]),
        app=app if isinstance(app, str) else None,
        person=oid if isinstance(oid, str) and oid else None,
        urls=list(_urls(raw)),
    )


def _urls(raw: Json) -> Iterable[str]:
    """Every file URL the record names: attachments, contexts and File links."""
    for field_name, key, kind in (
        ("attachments", "contentUrl", None),
        ("contexts", "contextReference", None),
        ("links", "linkUrl", "file"),
    ):
        for entry in cast(list[object], raw.get(field_name) or []):
            if not isinstance(entry, dict):
                continue
            e = cast(Json, entry)
            link_type = e.get("linkType")
            if kind and not (isinstance(link_type, str) and link_type.lower() == kind):
                continue
            url = e.get(key)
            if isinstance(url, str) and url.startswith(("https://", "http://")):
                yield url


def _joined(records: list[_Record]) -> Iterable[tuple[_Record, list[_Record]]]:
    """Each prompt with the responses that share its requestId."""
    responses: dict[str, list[_Record]] = {}
    for r in records:
        if r.kind == "aiResponse":
            responses.setdefault(r.request, []).append(r)
    for r in records:
        if r.kind == "userPrompt":
            yield r, responses.get(r.request, [])


async def _interaction(
    graph: Graph,
    config: Config,
    stats: Stats,
    files: dict[str, ResolvedFile | None],
    sites: Sites,
    prompt: _Record,
    related: list[_Record],
) -> ConnectInteraction | None:
    hosts = {urlsplit(r.site).hostname for r in config.resources}
    entries: list[Entry] = []
    for url in dict.fromkeys(u for r in (prompt, *related) for u in r.urls):
        if urlsplit(url).hostname not in hosts:
            entries.append(Entry(url=url))  # mapping leaves it out, unlabelled
            continue
        if url not in files:
            files[url] = await resolve_file(graph, url, sites)
        found = files[url]
        if found is None:
            stats.unresolved += 1  # sending without it could lose its label
            return None
        entries.append(Entry(url=found.url, item_id=found.item_id, label_at_check=found.label))
    return interaction(
        config,
        stats,
        thread_ref=prompt.session,
        message_ref=prompt.message,
        occurred_at=_parse_time(prompt.created),
        person=person(config.tenant_id, prompt.person) if prompt.person else None,
        app=prompt.app,
        entries=entries,
    )


async def resolve_file(graph: Graph, url: str, sites: Sites) -> ResolvedFile | None:
    """The file behind url, with its label, or None when Graph answers one of
    _UNRESOLVED for it. A Doc.aspx link is tried by its sourcedoc first, and the
    share id is the fallback, so that route only adds. Any other failure raises,
    failing the run."""
    share = "u!" + base64.urlsafe_b64encode(url.replace(" ", "%20").encode()).decode().rstrip("=")
    try:
        item = await _by_sourcedoc(graph, url, sites)
        if item is None:
            item = await graph.get(f"/shares/{share}/driveItem", _ITEM)
        drive = cast(Json, item.get("parentReference") or {}).get("driveId")
        item_id, web_url = item.get("id"), item.get("webUrl")
        if not (isinstance(drive, str) and isinstance(item_id, str) and isinstance(web_url, str)):
            return None
        labels = await graph.post(f"/drives/{drive}/items/{item_id}/extractSensitivityLabels")
    except MicrosoftError as e:
        if e.status in _UNRESOLVED:
            return None
        raise
    ids = cast(Json, item.get("sharepointIds") or {})
    found = [
        cast(Json, label).get("sensitivityLabelId")
        for label in cast(list[object], labels.get("labels") or [])
        if isinstance(label, dict)
    ]
    first = next((f for f in found if isinstance(f, str) and f), None)
    return ResolvedFile(
        url=web_url, item_id=guid(cast(str | None, ids.get("listItemUniqueId"))), label=first
    )


async def _by_sourcedoc(graph: Graph, url: str, sites: Sites) -> Json | None:
    """The drive item a Doc.aspx link names, found by its sourcedoc in one of its
    site's libraries (design.md, "A site file's Doc.aspx link"), or None for
    /shares to try: another kind of URL, a link with no site path, a site Graph
    won't list, or no library holding an item whose id is the sourcedoc."""
    parts = urlsplit(url)
    path = unquote(parts.path)
    if not path.lower().endswith(_DOC_ASPX) or not parts.hostname:
        return None
    query = {k.lower(): v for k, v in parse_qsl(parts.query)}
    source = guid(query.get("sourcedoc"))
    site = "/".join(without_sharing_prefix(path[: -len(_DOC_ASPX)].strip("/").split("/")))
    if source is None or not site:
        return None  # not a GUID, or a host's root site
    key = (parts.hostname.lower(), site.lower())
    if key not in sites:
        sites[key] = await _libraries(graph, parts.hostname, site)
    for drive in sites[key] or []:
        try:
            item = await graph.get(f"/drives/{drive}/items/{source}", _ITEM)
        except MicrosoftError as e:
            if e.status in _UNRESOLVED:
                continue  # not in this library, the usual answer for all but one
            raise
        ids = cast(Json, item.get("sharepointIds") or {})
        # A library that read the id some other way mustn't hand back another file.
        if guid(cast(str | None, ids.get("listItemUniqueId"))) == source:
            return {**item, "parentReference": {"driveId": drive}}
    return None


async def _libraries(graph: Graph, host: str, site: str) -> list[str] | None:
    """A site's document libraries, by its path, or None when Graph refuses it."""
    try:
        drives = graph.pages(f"/sites/{host}:/{quote(site)}:/drives", {"$select": "id"})
        return [d for item in [i async for i in drives] if isinstance(d := item.get("id"), str)]
    except MicrosoftError as e:
        if e.status in _UNRESOLVED:  # 423 too, or it would hold the link back unasked
            return None
        raise


def _parse_time(text: str) -> datetime:
    return datetime.fromisoformat(text).astimezone(UTC)


def _iso(when: datetime) -> str:
    return when.astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
