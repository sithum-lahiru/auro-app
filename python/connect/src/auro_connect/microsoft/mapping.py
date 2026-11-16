"""Microsoft's records to `ConnectInteraction`s the contract accepts.

AURO-76 design.md, "Every valid batch" and "Connect (Python)". The export and
the audit parse their own records into `Entry`s, which hold ids, URLs and label
ids and never a name, a subject or a body. This module turns them into items:
keyed refs, resource keys from the config's site map, de-duplicated without
losing a label, capped at 32, and the named site first. What it can't send it
counts, for the run's `connect.run` line. URLs go only into the keyed hash and
the site match, and never into a log line or the registry.
"""

import hashlib
import hmac
import re
from collections.abc import Iterable
from dataclasses import dataclass, field
from datetime import datetime
from urllib.parse import parse_qs, unquote, urlsplit

from auro_connect.config import Config
from auro_models.generated import ConnectActor, ConnectInteraction, ConnectItem, PrincipalType

MAX_ITEMS = 32

COPILOT = ConnectActor(
    type=PrincipalType.vendor_agent,
    issuer="urn:auro:microsoft:copilot",
    subject="microsoft-365-copilot",
)

# Microsoft's app names, from the export's appClass after its prefix and the
# audit's AppHost, to Connect's own. A name not here is left out, never sent raw.
_APP_CLASSES = {
    "word": "word",
    "excel": "excel",
    "powerpoint": "powerpoint",
    "teams": "teams",
    "outlook": "outlook",
    "onenote": "onenote",
    "loop": "loop",
    "bizchat": "chat",
    "office": "chat",  # the audit's AppHost for Copilot Chat, on the demo tenant
    "sharepoint": "sharepoint",
    "webchat": "web_chat",
    "coworkchat": "cowork_chat",
}
_EXPORT_APP_PREFIX = "ipm.skypeteams.message.copilot."

_GUID = re.compile(
    r"^\{?([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\}?$", re.IGNORECASE
)
_SHARING_LINK = re.compile(r"^:[a-z]:$")  # a sharing link's first segment, such as :w:
_DOC_ASPX = "/_layouts/15/doc.aspx"


class _Lost:
    """A labelled entry that can't be an item."""


_LOST = _Lost()


@dataclass(frozen=True)
class Entry:
    """One thing an interaction read, as a source parsed it: no names, no text.

    url is the file's URL, the drive item's webUrl or the audit's SiteUrl. An
    entry without one, such as an email, has entry_id, the audit's Id.
    """

    url: str | None = None
    item_id: str | None = None
    entry_id: str | None = None
    label_at_read: str | None = None
    label_at_check: str | None = None


@dataclass
class Stats:
    """What mapping couldn't send, for the run's connect.run line."""

    dropped: int = 0  # items over the cap of 32, or in a labels run, labels left out
    ref_conflicts: int = 0  # one ref read with two labels in one field
    unmapped: int = 0  # interactions with no item on a mapped site
    unresolved: int = 0  # interactions held back, so that no label is lost
    users_skipped: int = 0  # the export's: users whose history Graph refused


@dataclass
class _Item:
    ref: str
    resource_key: str | None
    match: int  # segments of the matched site, -1 with none
    order: int
    label_at_read: str | None = None
    label_at_check: str | None = None
    keyed: dict[str, str] = field(default_factory=dict[str, str])


def app_class(value: str | None) -> str | None:
    """Connect's name for Microsoft's app, or None for one the table doesn't know."""
    if not value:
        return None
    name = value.lower()
    if name.startswith(_EXPORT_APP_PREFIX):
        name = name[len(_EXPORT_APP_PREFIX) :]
    return _APP_CLASSES.get(name)


def guid(value: str | None) -> str | None:
    """A SharePoint item id, lowercased without braces, or None if it isn't a GUID."""
    m = _GUID.match(value.strip()) if value else None
    return m.group(1).lower() if m else None


def person(tenant_id: str, object_id: str) -> ConnectActor:
    """The person, by the issuer the console's Entra sign-in uses."""
    return ConnectActor(
        type=PrincipalType.person,
        issuer=f"https://login.microsoftonline.com/{tenant_id}/v2.0",
        subject=object_id,
    )


def interaction(
    config: Config,
    stats: Stats,
    *,
    thread_ref: str,
    message_ref: str,
    occurred_at: datetime,
    person: ConnectActor | None,
    app: str | None,
    entries: Iterable[Entry],
) -> ConnectInteraction | None:
    """The interaction to send, or None: counted unresolved if a label has nothing
    to key it on, and unmapped if no item is on a mapped site."""
    kept, lost = _items(config, stats, entries)
    if lost:
        # A label with nothing to key it on: sending the rest would drop it, and
        # could turn a flag into an allow.
        stats.unresolved += 1
        return None
    if not any(i.resource_key for i in kept):
        stats.unmapped += 1
        return None
    return ConnectInteraction(
        threadRef=thread_ref,
        messageRef=message_ref,
        occurredAt=occurred_at,
        agent=COPILOT,
        person=person,
        items=[_model(i) for i in kept],
        appClass=app_class(app),
    )


def items(config: Config, stats: Stats, entries: Iterable[Entry]) -> list[ConnectItem]:
    """The entries as items: merged by ref, capped, then the longest matched site
    first. For inspection and tests only, never for building a batch: it drops
    the held-back flag, which only `interaction` acts on."""
    return [_model(i) for i in _items(config, stats, entries)[0]]


def _model(i: "_Item") -> ConnectItem:
    return ConnectItem(
        ref=i.ref,
        resourceKey=i.resource_key,
        labelAtRead=i.label_at_read,
        labelAtCheck=i.label_at_check,
    )


def _items(config: Config, stats: Stats, entries: Iterable[Entry]) -> tuple[list["_Item"], bool]:
    """The items, and whether a labelled entry couldn't be one."""
    hosts = {(urlsplit(r.site).hostname or "") for r in config.resources}
    by_ref: dict[str, _Item] = {}
    out: list[_Item] = []
    lost = False
    for entry in entries:
        made = _item(config, hosts, entry, len(out))
        if isinstance(made, _Lost):
            lost = True
            continue
        if made is None:
            continue
        base, item = made
        plain = by_ref.get(item.ref)
        if plain is None:
            by_ref[item.ref] = item
            out.append(item)
            continue
        if item.match > plain.match:
            plain.resource_key, plain.match = item.resource_key, item.match
        for label_field in ("label_at_read", "label_at_check"):
            extra = _merge(config, plain, item, base, label_field)
            if extra is not None:
                stats.ref_conflicts += 1
                out.append(extra)
    if len(out) > MAX_ITEMS:
        # Labelled items first, then those with a resource, then Microsoft's order.
        ranked = sorted(out, key=lambda i: (not _labelled(i), i.resource_key is None, i.order))
        kept = set(map(id, ranked[:MAX_ITEMS]))
        stats.dropped += len(out) - MAX_ITEMS
        out = [i for i in out if id(i) in kept]
    out.sort(key=lambda i: -i.match)  # stable: Microsoft's order within one site
    return out, lost


def _labelled(i: _Item) -> bool:
    return i.label_at_read is not None or i.label_at_check is not None


def _merge(
    config: Config, plain: _Item, incoming: _Item, base: str, label_field: str
) -> _Item | None:
    """Put incoming's label in label_field on plain, or answer a second item when
    plain already has a different one. That item's ref is keyed over the same id
    or URL and its label, so both labels reach Decide."""
    label: str | None = getattr(incoming, label_field)
    if label is None or getattr(plain, label_field) == label:
        return None
    if getattr(plain, label_field) is None:
        setattr(plain, label_field, label)
        return None
    if f"{label_field}:{label}" in plain.keyed:
        return None  # this conflict already has its item
    ref = _ref(config, f"{base}\nlabel:{label}")
    plain.keyed[f"{label_field}:{label}"] = ref
    extra = _Item(
        ref=ref,
        resource_key=plain.resource_key,
        match=plain.match,
        order=incoming.order,
    )
    setattr(extra, label_field, label)
    return extra


def _item(
    config: Config, hosts: set[str], entry: Entry, order: int
) -> "tuple[str, _Item] | _Lost | None":
    """An entry's item, with the text its ref is keyed over, None if it isn't one,
    or _LOST if it's labelled but has neither a URL nor an id to key it on."""
    read, check = entry.label_at_read or None, entry.label_at_check or None  # "" is no label
    labelled = read is not None or check is not None
    if entry.url:
        parts = urlsplit(entry.url)
        on_ours = (parts.hostname or "") in hosts
        if not on_ours and not labelled:
            return None  # such as a link Copilot showed on www.office.com
        item_id = guid(entry.item_id) or _sourcedoc(entry.url)
        base = f"item:{item_id}" if item_id else f"url:{normalise(entry.url)}"
        key, match = _site(config, entry.url) if on_ours else (None, -1)
    elif entry.entry_id and labelled:
        base, key, match = f"entry:{entry.entry_id}", None, -1  # such as a labelled email
    elif labelled:
        return _LOST
    else:
        return None
    item = _Item(ref=_ref(config, base), resource_key=key, match=match, order=order)
    item.label_at_read, item.label_at_check = read, check
    return base, item


def _ref(config: Config, text: str) -> str:
    return hmac.new(config.ref_key, text.encode(), hashlib.sha256).hexdigest()


def _sourcedoc(url: str) -> str | None:
    """A Doc.aspx link's sourcedoc, which is the file's SharePoint item id."""
    parts = urlsplit(url)
    if not unquote(parts.path).lower().endswith(_DOC_ASPX):
        return None
    for value in parse_qs(parts.query).get("sourcedoc", []):
        if found := guid(value):
            return found
    return None


def normalise(url: str) -> str:
    """The URL without its query or fragment, its path decoded, all lowercase."""
    parts = urlsplit(url)
    return f"{parts.scheme}://{parts.netloc}{unquote(parts.path)}".lower()


def _segments(path: str) -> list[str]:
    return [s for s in unquote(path).lower().split("/") if s]


def without_sharing_prefix(segments: list[str]) -> list[str]:
    """A path's segments less a sharing link's two, such as /:w:/r/sites/…"""
    if len(segments) >= 2 and _SHARING_LINK.match(segments[0].lower()) and len(segments[1]) == 1:
        return segments[2:]
    return segments


def _site(config: Config, url: str) -> tuple[str | None, int]:
    """The resource key of the longest site that matches url on whole path
    segments, after a sharing link's two segments, and the site's length."""
    parts = urlsplit(url)
    path = without_sharing_prefix(_segments(parts.path))
    best: tuple[str | None, int] = (None, -1)
    for r in config.resources:
        site = urlsplit(r.site)
        if site.scheme.lower() != parts.scheme.lower() or (site.hostname or "") != (
            parts.hostname or ""
        ):
            continue
        prefix = _segments(site.path)
        if path[: len(prefix)] == prefix and len(prefix) > best[1]:
            best = (r.key, len(prefix))
    return best
