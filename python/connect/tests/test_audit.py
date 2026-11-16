"""The audit source on fictional Northwind records, served through httpx.MockTransport."""

import asyncio
import base64
import logging
import traceback
from collections.abc import Sequence
from datetime import UTC, datetime
from typing import Any, cast

import httpx
import pytest
from azure.core.credentials_async import AsyncTokenCredential

from auro_connect.config import Config
from auro_connect.microsoft.audit import read
from auro_connect.microsoft.graph import Graph, Management, MicrosoftError

NOW = datetime(2026, 11, 20, 10, tzinfo=UTC)
TENANT = "5eed0000-0000-4000-8000-0000000000a1"
FEED = f"https://manage.office.com/api/v1.0/{TENANT}/activity/feed"
SP = "https://northwind.sharepoint.com"
SITE = f"{SP}/sites/NorthwindApplicantFiles"
POLICY = f"{SP}/sites/NorthwindPolicyLibrary/Shared%20Documents/NW%20policy.docx"
ONEDRIVE = "https://northwind-my.sharepoint.com/personal/maya_northwind"
DOC = "_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000"
C1_LINK = f"{ONEDRIVE}/{DOC}C1%7D&action=default"
C1_PATH = f"{ONEDRIVE}/Documents/NW-2026-0042%20Applicant%20copy.docx"
E1_LINK = f"{SP}/:w:/r/sites/NorthwindApplicantFiles/{DOC}E1%7D"
E1_PATH = f"{SITE}/Shared%20Documents/NW-2026-0042%20Applicant%20intake.docx"
E2_LINK = f"{SP}/:w:/s/NorthwindApplicantFiles/NW-2026-0042-share"  # its path names no site
GONE = f"{ONEDRIVE}/Documents/NW-2026-0099%20Deleted.docx"
E1 = "5eed0a00-0000-4000-8000-0000000000e1"
A1 = "5EED0A00-0000-4000-8000-0000000000A1"
# What Graph resolves each Contexts URL to: the item id, its webUrl and its label.
ITEMS = {
    C1_LINK: (
        "5eed0a00-0000-4000-8000-0000000000c1",
        f"{ONEDRIVE}/Documents/x.docx",
        "nw-label-pi",
    ),
    C1_PATH: (
        "5eed0a00-0000-4000-8000-0000000000c1",
        f"{ONEDRIVE}/Documents/x.docx",
        "nw-label-pi",
    ),
    E2_LINK: ("5eed0a00-0000-4000-8000-0000000000e2", E1_PATH, "nw-label-general"),
    E1_LINK: (
        E1,
        f"{SITE}/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00%7D&file=x.docx",
        "nw-label-pi",
    ),
}
_NAMES = ["Re: NW-2026-0042 income check", "NW-2026-0042 Applicant intake", "NW policy.docx"]
SECRETS = (
    _NAMES
    + [C1_LINK, C1_PATH, E1_LINK, E2_LINK, E1_PATH, GONE, POLICY]
    + [
        "u!" + base64.urlsafe_b64encode(u.encode()).decode().rstrip("=")
        for u in (C1_LINK, C1_PATH, E1_LINK, E2_LINK, GONE)
    ]
)


def record(
    message: str, app: str, *, accessed: list[dict[str, object]], contexts: Sequence[str] = ()
) -> dict[str, object]:
    return {
        "CreationTime": "2026-11-19T08:00:00",
        "Operation": "CopilotInteraction",
        "UserKey": "5EED0000-0000-4000-8000-0000000000B1",
        "CopilotEventData": {
            "AppHost": app,
            "ThreadId": "nw-thread-1",
            "AccessedResources": accessed,
            "Contexts": [{"Id": url, "Type": "docx"} for url in contexts],
            "Messages": [
                {"Id": message, "isPrompt": True},
                {"Id": f"{message}r", "isPrompt": False},
            ],
        },
    }


BLOB_1 = [
    record(
        "m1",
        "Bing",
        accessed=[
            {"Id": "nw-mail-1", "Name": _NAMES[0], "SensitivityLabelId": "nw-label-pi"},
            {"SiteUrl": POLICY, "Name": _NAMES[2], "Type": "docx"},
        ],
    ),
    record(
        "m2",
        "Word",
        accessed=[],
        contexts=[C1_LINK, C1_PATH, "https://teams.microsoft.com/l/meetup-join/nw-meeting"],
    ),
    {"CreationTime": "2026-11-19T08:00:00", "Operation": "FileAccessed", "SiteUrl": POLICY},
]
BLOB_2 = [
    record(
        "m3",
        "Office",
        accessed=[
            {
                "ListItemUniqueId": E1,
                "ID": "nw-e1",
                "SiteUrl": E1_PATH,
                "Name": _NAMES[1],
                "SensitivityLabelId": "nw-label-general",
            },
        ],
        contexts=[E1_LINK],
    ),
    record("m4", "Office", accessed=[{"listItemUniqueId": E1, "Id": "nw-e1", "SiteUrl": E1_PATH}]),
    record("m5", "Word", accessed=[{"SiteUrl": POLICY}], contexts=[GONE]),
    record(
        "m6",
        "Bing",
        accessed=[
            {"SiteUrl": "https://www.office.com/search?q=Northwind", "Type": "HyperLink"},
            {
                "SiteUrl": f"{SITE}/_layouts/15/Doc.aspx?sourcedoc=%7B{A1}%7D&file=x.docx",
                "Type": "HyperLink",
            },
            {
                "listItemUniqueId": A1,
                "SiteUrl": E1_PATH.replace("intake", "other"),
                "SensitivityLabelId": "nw-label-pi",
            },
        ],
    ),
    record("m7", "Word", accessed=[], contexts=[E2_LINK]),
    record("m8", "Bing", accessed=[]),
]


def clients(
    credential: AsyncTokenCredential, *, enabled: bool = True, shares_status: int = 200
) -> tuple[Management, Graph, list[httpx.Request]]:
    seen: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen.append(request)
        url, path = str(request.url), request.url.path
        if path.endswith("/subscriptions/list"):
            status = "enabled" if enabled else "disabled"
            return httpx.Response(200, json=[{"contentType": "Audit.General", "status": status}])
        if path.endswith("/subscriptions/start"):
            return httpx.Response(200, json={"contentType": "Audit.General", "status": "enabled"})
        if path.endswith("/subscriptions/content"):
            if request.url.params.get("page") == "2":
                # Microsoft may spell the tenant id in a contentUri in capitals.
                upper = FEED.replace(TENANT, TENANT.upper())
                return httpx.Response(200, json=[{"contentUri": f"{upper}/audit/blob-2"}])
            day = request.url.params["startTime"][:10]
            more = (
                {"NextPageUri": f"{FEED.replace('v1.0', 'v1')}/subscriptions/content?page=2"}
                if day == "2026-11-19"
                else {}
            )
            first = [{"contentUri": f"{FEED}/audit/blob-1"}] if day == "2026-11-19" else []
            return httpx.Response(200, json=first, headers=more)
        if url.endswith("/audit/blob-1"):
            return httpx.Response(200, json=BLOB_1)
        if url.endswith("/audit/blob-2"):
            return httpx.Response(200, json=BLOB_2)
        if path.startswith("/v1.0/shares/"):
            share = path.split("/")[3][2:]
            target = base64.urlsafe_b64decode(share + "=" * (-len(share) % 4)).decode()
            if shares_status != 200 or target not in ITEMS:
                code = shares_status if shares_status != 200 else 404
                return httpx.Response(
                    code, json={"error": {"code": "itemNotFound", "message": target}}
                )
            item_id, web_url, _ = ITEMS[target]
            return httpx.Response(
                200,
                json={
                    "id": f"item-{item_id}",
                    "webUrl": web_url,
                    "sharepointIds": {"listItemUniqueId": item_id},
                    "parentReference": {"driveId": "nw-drive"},
                },
            )
        if path.endswith("/extractSensitivityLabels"):
            item_id = path.split("/")[5][len("item-") :]
            label = next(lbl for i, _, lbl in ITEMS.values() if i == item_id)
            return httpx.Response(200, json={"labels": [{"sensitivityLabelId": label}]})
        return httpx.Response(404, json={"error": {"code": "notFound"}})

    async def no_wait(_: float) -> None:
        return None

    transport = httpx.MockTransport(handler)
    management = Management(credential, TENANT, transport=transport, sleep=no_wait)
    graph = Graph(credential, transport=transport, sleep=no_wait)
    return management, graph, seen


def by_message(got: list[dict[str, Any]]) -> dict[str, list[tuple[object, ...]]]:
    """Each sent interaction's items, by its message, as (resourceKey, read, check)."""
    out: dict[str, list[tuple[object, ...]]] = {}
    for i in got:
        items = cast(list[dict[str, object]], i["items"])
        out[str(i["messageRef"])] = [
            (x["resourceKey"], x["labelAtRead"], x["labelAtCheck"]) for x in items
        ]
    return out


def test_a_first_run_reads_seven_days_in_windows_and_maps_each_prompt(
    credential: AsyncTokenCredential, example_config: Config
) -> None:
    management, graph, seen = clients(credential)
    got = asyncio.run(read(management, graph, example_config, None, NOW))
    windows = [
        (r.url.params["startTime"], r.url.params["endTime"])
        for r in seen
        if r.url.path.endswith("/subscriptions/content") and "page" not in r.url.params
    ]
    assert windows[0] == ("2026-11-13T10:05:00", "2026-11-14T10:05:00")
    assert windows[-1][1] == "2026-11-20T10:00:00" and len(windows) == 7
    assert got.cursor == "2026-11-20T10:00:00Z" and got.records == 8
    assert not any(r.url.path.endswith("/subscriptions/start") for r in seen)
    sent = [i.model_dump(mode="json") for i in got.interactions]
    items = by_message(sent)
    assert items["m1"] == [("policy-library", None, None), (None, "nw-label-pi", None)]
    assert items["m2"] == [("northwind-onedrive", None, "nw-label-pi")]
    assert items["m3"] == [("applicant-files", "nw-label-general", "nw-label-pi")]
    assert items["m6"] == [("applicant-files", "nw-label-pi", None)]
    assert items["m7"] == [("applicant-files", None, "nw-label-general")]  # by its webUrl
    refs = {i["messageRef"]: [x["ref"] for x in i["items"]] for i in sent}
    assert refs["m3"] == refs["m4"]  # either spelling, one file
    assert "m5" not in items and "m8" not in items and "m1r" not in items
    assert (got.stats.unresolved, got.stats.unmapped, got.stats.ref_conflicts) == (1, 1, 0)
    m4 = next(i for i in sent if i["messageRef"] == "m4")
    assert m4["appClass"] == "chat"  # AppHost Office, as the demo tenant's Copilot Chat gave
    m2 = next(i for i in sent if i["messageRef"] == "m2")
    assert (
        m2["appClass"] == "word"
        and m2["person"]["subject"] == "5eed0000-0000-4000-8000-0000000000b1"
    )


def test_a_stopped_subscription_is_started_and_a_cursor_is_kept_to(
    credential: AsyncTokenCredential, example_config: Config
) -> None:
    management, graph, seen = clients(credential, enabled=False)
    got = asyncio.run(read(management, graph, example_config, "2026-11-19T22:00:00Z", NOW))
    starts = [r for r in seen if r.url.path.endswith("/subscriptions/start")]
    assert len(starts) == 1 and starts[0].url.params["contentType"] == "Audit.General"
    windows = [
        r.url.params["startTime"]
        for r in seen
        if r.url.path.endswith("/subscriptions/content") and "startTime" in r.url.params
    ]
    assert windows == ["2026-11-19T22:00:00"] and got.cursor == "2026-11-20T10:00:00Z"
    asyncio.run(read(management, graph, example_config, "2026-11-12T10:00:00Z", NOW))
    again = [r.url.params["startTime"] for r in seen if "startTime" in r.url.params]
    assert again[len(windows)] == "2026-11-13T10:05:00"  # an old cursor starts at the floor


QUIETED = ("msgraph", "kiota_http", "httpx", "httpcore", "azure", "azure.identity", "auro_connect")


@pytest.mark.parametrize("shares_status", [200, 404, 429])
def test_nothing_from_a_record_reaches_a_log_line_or_traceback(
    credential: AsyncTokenCredential,
    example_config: Config,
    caplog: pytest.LogCaptureFixture,
    shares_status: int,
) -> None:
    management, graph, _ = clients(credential, shares_status=shares_status)
    for name in QUIETED:
        logging.getLogger(name).setLevel(logging.DEBUG)
    caplog.set_level(logging.DEBUG)
    failure = ""
    try:
        asyncio.run(read(management, graph, example_config, None, NOW))
    except MicrosoftError as e:
        assert (
            shares_status == 429 and e.code == "microsoft_throttled"
        )  # the run fails; its cursor stays
        failure = "".join(traceback.format_exception(e))
    logged = "\n".join(caplog.handler.format(r) for r in caplog.records)
    for secret in SECRETS:
        assert secret not in logged and secret not in failure


@pytest.mark.parametrize(
    "uri", ["http://manage.office.com/blob", "https://nw-elsewhere.example/blob"]
)
def test_a_content_uri_off_the_api_is_never_fetched(
    credential: AsyncTokenCredential, example_config: Config, uri: str
) -> None:
    sent: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        sent.append(request)
        if request.url.path.endswith("/subscriptions/list"):
            return httpx.Response(200, json=[{"contentType": "Audit.General", "status": "enabled"}])
        return httpx.Response(200, json=[{"contentUri": uri}])

    management = Management(credential, TENANT, transport=httpx.MockTransport(handler))
    with pytest.raises(MicrosoftError) as err:
        asyncio.run(read(management, Graph(credential), example_config, None, NOW))
    assert err.value.code == "microsoft_error" and not any(
        r.url.host != "manage.office.com" or r.url.scheme != "https" for r in sent
    )
