"""The labels source against a fictional Graph catalogue (AURO-76 group 8)."""

import asyncio

import httpx
from azure.core.credentials_async import AsyncTokenCredential

from auro_connect.microsoft.graph import Graph
from auro_connect.microsoft.labels import LABELS, catalogue
from auro_connect.microsoft.mapping import Stats

NEXT = f"https://graph.microsoft.com/v1.0{LABELS}?$skiptoken=nw-2"
PAGES = {
    "1": {
        "value": [
            {
                "id": "nw-label-confidential",
                "name": "Confidential",
                "sensitivity": 2,
                "sublabels": [
                    {"id": "nw-label-pi", "name": "Personal Information", "sensitivity": 3},
                    {"id": "", "name": "No id"},
                ],
            },
            {"id": "nw-label-general", "name": "General", "sensitivity": 1},
        ],
        "@odata.nextLink": NEXT,
    },
    "2": {
        "value": [
            {"id": "nw-label-public", "name": "P" * 300, "sensitivity": True},
            {"id": "nw-label-general", "name": "General again", "sensitivity": 1},
            {
                "id": "",
                "name": "A parent with no id",
                "sublabels": [{"id": "nw-label-orphan", "name": "Left out with its parent"}],
            },
        ]
    },
}


def test_the_whole_catalogue_with_parents_and_priority(credential: AsyncTokenCredential) -> None:
    asked: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        asked.append(request)
        return httpx.Response(200, json=PAGES["2" if "skiptoken" in str(request.url) else "1"])

    graph = Graph(credential, transport=httpx.MockTransport(handler))
    stats = Stats()
    got = [label.model_dump() for label in asyncio.run(catalogue(graph, stats))]
    assert [(g["externalId"], g["parentExternalId"], g["priority"]) for g in got] == [
        ("nw-label-confidential", None, 2),
        ("nw-label-pi", "nw-label-confidential", 3),
        ("nw-label-general", None, 1),
        ("nw-label-public", None, None),
    ]
    assert got[3]["name"] == "P" * 256
    # The sublabel with no id, the repeated id, and the parent with no id and its sublabel.
    assert stats.dropped == 4
    assert asked[0].url.params["$expand"] == "sublabels"
