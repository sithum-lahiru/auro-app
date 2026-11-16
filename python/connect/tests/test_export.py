"""The export source on fictional Northwind records, served through httpx.MockTransport."""

import asyncio
import base64
import json
import logging
import re
import traceback
from datetime import UTC, datetime, timedelta

import httpx
import pytest
from azure.core.credentials_async import AsyncTokenCredential

from auro_connect.config import Config
from auro_connect.microsoft.export import read
from auro_connect.microsoft.graph import Graph, MicrosoftError

NOW = datetime(2026, 11, 20, 10, tzinfo=UTC)
MAYA = "5eed0000-0000-4000-8000-0000000000b1"
SITE = "https://northwind.sharepoint.com/sites/NorthwindApplicantFiles"
ONEDRIVE = "https://northwind-my.sharepoint.com/personal/maya_northwind/Documents"
SITE_FILE = f"{SITE}/Shared%20Documents/NW-2026-0042%20Applicant%20intake.docx"
ONEDRIVE_FILE = f"{ONEDRIVE}/NW-2026-0042%20Applicant%20copy.docx"
REFUSED = f"{ONEDRIVE}/NW-2026-0099%20Deleted.docx"
# Text that must never leave the parser: bodies, a card, file names, URLs.
_PLAIN = [
    "Summarise NW-2026-0042 for Daniel Okafor-Reyes",
    "Daniel Okafor-Reyes earns 41,500",
    "NW-2026-0042 Applicant intake",
    "NW-2026-0099 Deleted",
    SITE_FILE,
    ONEDRIVE_FILE,
    REFUSED,
]
SECRETS = _PLAIN + [
    "u!" + base64.urlsafe_b64encode(u.encode()).decode().rstrip("=") for u in _PLAIN[-3:]
]


def record(
    kind: str, request: str, message: str, created: str, **fields: object
) -> dict[str, object]:
    return {
        "interactionType": kind,
        "requestId": request,
        "id": message,
        "sessionId": "nw-session-1",
        "createdDateTime": created,
        "appClass": fields.pop("app", "IPM.SkypeTeams.Message.Copilot.BizChat"),
        "from": {"user": {"id": MAYA}}
        if kind == "userPrompt"
        else {"application": {"id": "copilot"}},
        "body": {"contentType": "text", "content": _PLAIN[0]},
        **fields,
    }


CARD = {
    "contentType": "application/vnd.microsoft.card.adaptive",
    "content": json.dumps({"body": [{"text": f"{_PLAIN[1]} [intake]({SITE_FILE})"}]}),
}
RECORDS = [
    record(
        "userPrompt",
        "r1",
        "nw-msg-1",
        "2026-11-19T08:00:00Z",
        # A Web link to a site page isn't a file, so it's never looked up.
        links=[
            {"linkType": "File", "linkUrl": SITE_FILE},
            {"linkType": "Web", "linkUrl": f"{SITE}/SitePages/Home.aspx"},
        ],
    ),
    record(
        "aiResponse",
        "r1",
        "nw-msg-1r",
        "2026-11-19T08:00:05Z",
        attachments=[CARD, {"contentUrl": ONEDRIVE_FILE}],
    ),
    record(
        "userPrompt",
        "r2",
        "nw-msg-2",
        "2026-11-19T09:00:00Z",
        app="IPM.SkypeTeams.Message.Copilot.Word",
        contexts=[{"contextReference": REFUSED}],
    ),
    record("userPrompt", "r3", "nw-msg-3", "2026-11-19T09:30:00.250Z"),
    record("userPrompt", "r4", "nw-msg-4", "not a time"),
]
ITEMS = {
    SITE_FILE: (
        "5EED0A00-0000-4000-8000-0000000000A1",
        f"{SITE}/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00%7D",
        "nw-label-pi",
    ),
    ONEDRIVE_FILE: ("5eed0a00-0000-4000-8000-0000000000c1", ONEDRIVE_FILE, "nw-label-general"),
}


COPILOT_PLAN = "3F30311C-6B1E-48A4-AB79-725B469DA960"  # M365_COPILOT_BUSINESS_CHAT
STUDIO = "nw-oid-studio"  # licensed for Copilot Studio only, which isn't Copilot
REFUSED_USER = "nw-oid-refused"  # licensed, but Graph won't give their history


def fake_graph(
    credential: AsyncTokenCredential,
    *,
    shares_status: int = 200,
    labels_status: int = 200,
    records: list[dict[str, object]] = RECORDS,
    history_status: int = 200,
) -> tuple[Graph, list[httpx.Request]]:
    seen: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen.append(request)
        path = request.url.path
        if path == "/v1.0/users":
            return httpx.Response(
                200,
                json={
                    "value": [
                        {"id": MAYA, "accountEnabled": True, "userType": "Member"},
                        {"id": "nw-oid-off", "accountEnabled": False, "userType": "Member"},
                        {"id": "nw-oid-guest", "accountEnabled": True, "userType": "Guest"},
                        {"id": "nw-oid-nocopilot", "accountEnabled": True, "userType": "Member"},
                        {"id": STUDIO, "accountEnabled": True, "userType": "Member"},
                        {"id": REFUSED_USER, "accountEnabled": True, "userType": "Member"},
                    ]
                },
            )
        if path.endswith("/licenseDetails"):
            plans = [
                {
                    "servicePlanName": "COPILOT_STUDIO_IN_COPILOT_FOR_M365",
                    "servicePlanId": "fe6c28b3-d468-44ea-bbd0-a10a5167435c",
                    "provisioningStatus": "Success",
                }
            ]
            if MAYA in path or REFUSED_USER in path:
                plans.append({"servicePlanId": COPILOT_PLAN, "provisioningStatus": "Success"})
            return httpx.Response(200, json={"value": [{"servicePlans": plans}]})
        if path.endswith("/getAllEnterpriseInteractions"):
            if REFUSED_USER in path or history_status != 200:
                refusal = 403 if history_status == 200 else history_status
                return httpx.Response(refusal, json={"error": {"code": "forbidden"}})
            return httpx.Response(200, json={"value": records})
        if path.startswith("/v1.0/shares/"):
            share = path.split("/")[3][2:]
            url = base64.urlsafe_b64decode(share + "=" * (-len(share) % 4)).decode()
            if shares_status != 200 or url not in ITEMS:
                return httpx.Response(
                    shares_status if shares_status != 200 else 403,
                    json={"error": {"code": "accessDenied", "message": url}},
                )
            item_id, web_url, _ = ITEMS[url]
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
            if labels_status != 200:  # such as 423 fileDoubleKeyEncrypted
                return httpx.Response(
                    labels_status, json={"error": {"code": "fileDoubleKeyEncrypted"}}
                )
            item_id = path.split("/")[5][len("item-") :]
            label = next(lbl for i, _, lbl in ITEMS.values() if i == item_id)
            return httpx.Response(200, json={"labels": [{"sensitivityLabelId": label}]})
        return httpx.Response(404, json={"error": {"code": "itemNotFound"}})

    async def no_wait(_: float) -> None:
        return None

    return Graph(credential, transport=httpx.MockTransport(handler), sleep=no_wait), seen


def test_a_first_run_reads_seven_days_and_maps_each_prompt(
    credential: AsyncTokenCredential, example_config: Config
) -> None:
    graph, seen = fake_graph(credential)
    got = asyncio.run(read(graph, example_config, None, NOW))
    asked = [r for r in seen if r.url.path.endswith("/getAllEnterpriseInteractions")]
    # Only the enabled members whose licence has the Copilot plan, by its id.
    assert [r.url.path.split("/")[4] for r in asked] == [MAYA, REFUSED_USER]
    assert got.stats.users_skipped == 1  # refused, and Maya's records still read
    assert asked[0].url.params["$filter"] == (
        "createdDateTime gt 2026-11-13T10:00:00Z and createdDateTime lt 2026-11-20T10:00:00Z"
    )
    assert got.records == 4 and got.cursor == "2026-11-19T09:30:00.250Z"
    assert (got.stats.unresolved, got.stats.unmapped) == (1, 1)
    [sent] = [i.model_dump(mode="json") for i in got.interactions]
    assert (sent["threadRef"], sent["messageRef"], sent["appClass"]) == (
        "nw-session-1",
        "nw-msg-1",
        "chat",
    )
    assert sent["person"]["subject"] == MAYA
    assert [(i["resourceKey"], i["labelAtCheck"]) for i in sent["items"]] == [
        ("applicant-files", "nw-label-pi"),
        ("northwind-onedrive", "nw-label-general"),
    ]


def test_a_later_run_reads_from_five_minutes_before_its_cursor(
    credential: AsyncTokenCredential, example_config: Config
) -> None:
    graph, seen = fake_graph(credential)
    asyncio.run(read(graph, example_config, "2026-11-19T09:30:00.250Z", NOW))
    asked = next(r for r in seen if r.url.path.endswith("/getAllEnterpriseInteractions"))
    assert asked.url.params["$filter"].startswith("createdDateTime gt 2026-11-19T09:25:00Z and")


QUIETED = (
    "msgraph",
    "kiota_http",
    "kiota_abstractions",
    "httpx",
    "httpcore",
    "azure",
    "azure.identity",
    "auro_connect",
)


@pytest.mark.parametrize("shares_status", [200, 404, 429])
def test_nothing_from_a_record_reaches_a_log_line_or_traceback(
    credential: AsyncTokenCredential,
    example_config: Config,
    caplog: pytest.LogCaptureFixture,
    shares_status: int,
) -> None:
    graph, _ = fake_graph(credential, shares_status=shares_status)
    for name in QUIETED:  # after the client quiets its own, as a DEBUG setting elsewhere would
        logging.getLogger(name).setLevel(logging.DEBUG)
    caplog.set_level(logging.DEBUG)
    failure = ""
    try:
        got = asyncio.run(read(graph, example_config, None, NOW))
        dumped = [sent.model_dump() for sent in got.interactions]
        assert all(
            re.fullmatch(r"[0-9a-f]{64}", item["ref"]) for d in dumped for item in d["items"]
        )
    except MicrosoftError as e:
        assert shares_status == 429 and e.code == "microsoft_throttled"
        failure = "".join(traceback.format_exception(e))
    logged = "\n".join(caplog.handler.format(r) for r in caplog.records)
    for secret in SECRETS:
        assert secret not in logged and secret not in failure


@pytest.mark.parametrize(
    ("shares_status", "labels_status"), [(400, 200), (423, 200), (200, 423), (200, 400)]
)
def test_a_file_graph_cant_read_or_label_holds_back_only_its_interaction(
    credential: AsyncTokenCredential, example_config: Config, shares_status: int, labels_status: int
) -> None:
    graph, _ = fake_graph(credential, shares_status=shares_status, labels_status=labels_status)
    got = asyncio.run(read(graph, example_config, None, NOW))  # no MicrosoftError: the run goes on
    assert (
        got.interactions == []
        and got.stats.unresolved == 2
        and got.cursor == "2026-11-19T09:30:00.250Z"
    )


def test_a_chat_prompts_export_record_names_no_file(
    credential: AsyncTokenCredential, example_config: Config
) -> None:
    # Copilot Chat lists a file it read only inside a card's text, which is content.
    records = [
        record("userPrompt", "r1", "nw-msg-1", "2026-11-19T08:00:00Z", contexts=[], links=[]),
        record("aiResponse", "r1", "nw-msg-1r", "2026-11-19T08:00:05Z", attachments=[CARD]),
    ]
    graph, seen = fake_graph(credential, records=records)
    got = asyncio.run(read(graph, example_config, None, NOW))
    assert got.interactions == [] and got.stats.unmapped == 1
    assert not any("/shares/" in r.url.path or "/drives/" in r.url.path for r in seen)


def test_a_prompt_with_no_response_yet_waits_for_the_next_run(
    credential: AsyncTokenCredential, example_config: Config
) -> None:
    prompt = record("userPrompt", "r1", "nw-msg-1", "2026-11-20T09:57:00Z")
    response = record(
        "aiResponse",
        "r1",
        "nw-msg-1r",
        "2026-11-20T09:57:30Z",
        attachments=[{"contentUrl": SITE_FILE}],
    )
    graph, _ = fake_graph(credential, records=[prompt])
    first = asyncio.run(read(graph, example_config, None, NOW))
    # Not sent and not counted unmapped: a row is decided once, and its files aren't in yet.
    assert first.interactions == [] and first.stats.unmapped == 0
    assert first.cursor == "2026-11-20T09:57:00Z"  # the next run reads 5 minutes back, past it
    graph, _ = fake_graph(credential, records=[prompt, response])
    later = asyncio.run(read(graph, example_config, first.cursor, NOW + timedelta(minutes=1)))
    assert [len(i.items) for i in later.interactions] == [1]
    # Alone for longer than the overlap, it's sent as it is: here, with nothing to map.
    graph, _ = fake_graph(credential, records=[prompt])
    old = asyncio.run(read(graph, example_config, first.cursor, NOW + timedelta(minutes=3)))
    assert old.interactions == [] and old.stats.unmapped == 1


@pytest.mark.parametrize(
    ("status", "code"), [(403, "microsoft_forbidden"), (404, "microsoft_not_found")]
)
def test_every_user_refused_fails_the_run(
    credential: AsyncTokenCredential, example_config: Config, status: int, code: str
) -> None:
    # As without AiEnterpriseInteraction.Read.All: a quiet success would hide it.
    graph, _ = fake_graph(credential, history_status=status)
    with pytest.raises(MicrosoftError) as err:
        asyncio.run(read(graph, example_config, "2026-11-19T09:00:00Z", NOW))
    assert err.value.status == status and err.value.code == code
