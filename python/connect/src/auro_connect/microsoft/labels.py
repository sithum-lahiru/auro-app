"""The labels source: the tenant's whole sensitivity label catalogue, every run.

AURO-76 design.md, "The labels source". Each label's `sensitivity` becomes its
`priority`, and a sublabel names its parent. There's no cursor, since the
registry replaces the account's catalogue and retires what's missing.
"""

from typing import cast

from auro_connect.microsoft.graph import Graph, Json
from auro_connect.microsoft.mapping import Stats
from auro_models.generated import ConnectLabel

LABELS = "/security/dataSecurityAndGovernance/sensitivityLabels"
_MAX_TEXT = 256  # the contract's limit on an id, a name or a parent id


async def catalogue(graph: Graph, stats: Stats) -> list[ConnectLabel]:
    """Every label in the tenant, parents before their sublabels, each once.

    A label left out, and each sublabel of a parent left out, adds one to
    `stats.dropped`, so the run's connect.run line shows it.
    """
    out: list[ConnectLabel] = []
    seen: set[str] = set()
    async for label in graph.pages(LABELS, {"$expand": "sublabels"}):
        subs = [
            cast(Json, sub)
            for sub in cast(list[object], label.get("sublabels") or [])
            if isinstance(sub, dict)
        ]
        parent = _label(label, None, seen)
        if parent is None:
            stats.dropped += 1 + len(subs)
            continue
        out.append(parent)
        for sub in subs:
            child = _label(sub, _text(label.get("id")), seen)
            if child is None:
                stats.dropped += 1
            else:
                out.append(child)
    return out


def _label(label: Json, parent: str | None, seen: set[str]) -> ConnectLabel | None:
    """A label as the contract takes it, or None for one with no usable id or
    seen already. A name over the contract's limit is cut, never refused, so a
    name Microsoft allows can't stop the source."""
    label_id = _text(label.get("id"))
    if label_id is None or len(label_id) > _MAX_TEXT or label_id in seen:
        return None
    seen.add(label_id)
    name = _text(label.get("name"))
    sensitivity = label.get("sensitivity")
    return ConnectLabel(
        externalId=label_id,
        name=name[:_MAX_TEXT] if name else None,
        priority=sensitivity
        if isinstance(sensitivity, int) and not isinstance(sensitivity, bool)
        else None,
        parentExternalId=parent,
    )


def _text(value: object) -> str | None:
    return value if isinstance(value, str) and value else None
