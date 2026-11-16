"""A Doc.aspx link resolved by its sourcedoc, before /shares, on fictional Northwind files.

AURO-76 design.md, "A site file's Doc.aspx link". A None from resolve_file is
what holds an interaction back, counted `unresolved`: test_export.py and
test_audit.py cover that half.
"""

import asyncio
import base64
import logging
import traceback
from datetime import UTC, datetime

import httpx
import pytest
from azure.core.credentials_async import AsyncTokenCredential

from auro_connect.config import Config
from auro_connect.microsoft.export import ResolvedFile, Sites, resolve_file
from auro_connect.microsoft.graph import Graph, MicrosoftError
from auro_connect.microsoft.mapping import Entry, Stats, interaction

SOURCE = "5eed0a00-0000-4000-8000-0000000000d1"
SITE_PATH = "/sites/NorthwindApplicantFiles"
SITE = f"https://northwind.sharepoint.com{SITE_PATH}"
LINK = f"{SITE}/_layouts/15/Doc.aspx?sourcedoc=%7B{SOURCE.upper()}%7D&action=default"
ONEDRIVE = "https://northwind-my.sharepoint.com/personal/maya_northwind"
ONEDRIVE_LINK = f"{ONEDRIVE}/_layouts/15/Doc.aspx?sourcedoc=%7B{SOURCE}%7D"
WEB_URL = f"{SITE}/_layouts/15/Doc.aspx?sourcedoc=%7B{SOURCE.upper()}%7D&file=x.docx"
# What a library answers for the item: a status, or the listItemUniqueId it returns.
Library = int | str


def fake_graph(
    credential: AsyncTokenCredential,
    libraries: dict[str, Library],
    *,
    site_status: int = 200,
    shares_status: int = 200,
) -> tuple[Graph, list[str]]:
    paths: list[str] = []

    def handler(request: httpx.Request) -> httpx.Response:
        path = request.url.path
        paths.append(path)
        if path.startswith("/v1.0/sites/"):
            if site_status != 200:
                return httpx.Response(site_status, json={"error": {"code": "accessDenied"}})
            return httpx.Response(200, json={"value": [{"id": d} for d in libraries]})
        if path.startswith("/v1.0/shares/"):
            if shares_status != 200:
                return httpx.Response(shares_status, json={"error": {"code": "accessDenied"}})
            return httpx.Response(200, json=item("nw-shared-drive", SOURCE, "nw-by-share"))
        if path.endswith("/extractSensitivityLabels"):
            return httpx.Response(200, json={"labels": [{"sensitivityLabelId": "nw-label-pi"}]})
        answer = libraries[path.split("/")[3]]
        if isinstance(answer, int):
            return httpx.Response(answer, json={"error": {"code": "itemNotFound"}})
        return httpx.Response(200, json=item(None, answer, "nw-by-route"))

    async def no_wait(_: float) -> None:
        return None

    return Graph(credential, transport=httpx.MockTransport(handler), sleep=no_wait), paths


def item(drive: str | None, unique_id: str, item_id: str) -> dict[str, object]:
    found: dict[str, object] = {
        "id": item_id,
        "webUrl": WEB_URL,
        "sharepointIds": {"listItemUniqueId": unique_id},
    }
    # The route knows which library it asked, so it mustn't need parentReference.
    return found if drive is None else {**found, "parentReference": {"driveId": drive}}


def resolve(graph: Graph, *urls: str) -> list[ResolvedFile | None]:
    async def run() -> list[ResolvedFile | None]:
        sites: Sites = {}  # one run's
        return [await resolve_file(graph, url, sites) for url in urls]

    return asyncio.run(run())


@pytest.mark.parametrize("miss", [400, 403, 404, 423])
def test_a_site_files_link_is_found_in_its_library_without_shares(
    credential: AsyncTokenCredential, example_config: Config, miss: int
) -> None:
    graph, paths = fake_graph(credential, {"nw-lib-1": miss, "nw-lib-2": SOURCE})
    [found] = resolve(graph, LINK)
    assert found is not None
    assert found == ResolvedFile(url=WEB_URL, item_id=SOURCE, label="nw-label-pi")
    assert paths == [
        f"/v1.0/sites/northwind.sharepoint.com:{SITE_PATH}:/drives",
        f"/v1.0/drives/nw-lib-1/items/{SOURCE}",
        f"/v1.0/drives/nw-lib-2/items/{SOURCE}",
        "/v1.0/drives/nw-lib-2/items/nw-by-route/extractSensitivityLabels",
    ]
    stats = Stats()

    def sent(entry: Entry) -> dict[str, object]:
        made = interaction(
            example_config,
            stats,
            thread_ref="nw-thread-1",
            message_ref="nw-msg-1",
            occurred_at=datetime(2026, 11, 19, 8, tzinfo=UTC),
            person=None,
            app="Word",
            entries=[entry],
        )
        assert made is not None
        return made.model_dump()["items"][0]

    got = sent(Entry(url=found.url, item_id=found.item_id, label_at_check=found.label))
    assert got["resourceKey"] == "applicant-files" and got["labelAtCheck"] == "nw-label-pi"
    # The ref an export of that drive item gives, whatever URL named it.
    assert got["ref"] == sent(Entry(url=f"{SITE}/Shared%20Documents/x.docx", item_id=SOURCE))["ref"]


def test_a_sharing_links_prefix_isnt_part_of_its_site(credential: AsyncTokenCredential) -> None:
    graph, paths = fake_graph(credential, {"nw-lib-1": SOURCE})
    link = LINK.replace(SITE_PATH, "/:w:/r" + SITE_PATH)
    assert resolve(graph, link)[0] is not None
    assert paths[0] == f"/v1.0/sites/northwind.sharepoint.com:{SITE_PATH}:/drives"


def test_a_link_no_library_holds_goes_to_shares(credential: AsyncTokenCredential) -> None:
    graph, paths = fake_graph(credential, {"nw-lib-1": 404, "nw-lib-2": 404})
    [found] = resolve(graph, ONEDRIVE_LINK)
    assert found is not None and paths[-2].startswith("/v1.0/shares/")
    assert paths[-1] == "/v1.0/drives/nw-shared-drive/items/nw-by-share/extractSensitivityLabels"


def test_another_files_label_is_never_sent(credential: AsyncTokenCredential) -> None:
    other = "5eed0a00-0000-4000-8000-0000000000ff"
    graph, paths = fake_graph(credential, {"nw-lib-1": other}, shares_status=403)
    assert resolve(graph, LINK) == [None]
    assert not any(p.endswith("/extractSensitivityLabels") for p in paths)


@pytest.mark.parametrize("refusal", [400, 403, 404, 423])
def test_a_refused_site_is_asked_once_a_run(credential: AsyncTokenCredential, refusal: int) -> None:
    graph, paths = fake_graph(credential, {}, site_status=refusal)
    second = ONEDRIVE_LINK.replace("d1", "d2")
    assert None not in resolve(graph, ONEDRIVE_LINK, second)
    assert [p.startswith("/v1.0/sites/") for p in paths] == [True, False, False, False, False]


def test_a_sites_libraries_are_read_once_a_run(credential: AsyncTokenCredential) -> None:
    graph, paths = fake_graph(credential, {"nw-lib-1": SOURCE})
    resolve(graph, LINK, LINK + "&web=1")
    assert sum(p.startswith("/v1.0/sites/") for p in paths) == 1


@pytest.mark.parametrize(
    "url",
    [
        f"https://northwind.sharepoint.com/_layouts/15/Doc.aspx?sourcedoc=%7B{SOURCE}%7D",
        f"{SITE}/_layouts/15/Doc.aspx?sourcedoc=nw-not-a-guid",
        f"{SITE}/Shared%20Documents/NW-2026-0042%20Applicant%20intake.docx",
    ],
)
def test_other_urls_go_straight_to_shares(credential: AsyncTokenCredential, url: str) -> None:
    graph, paths = fake_graph(credential, {"nw-lib-1": SOURCE})
    assert resolve(graph, url)[0] is not None
    assert paths[0].startswith("/v1.0/shares/") and len(paths) == 2


@pytest.mark.parametrize(("site_status", "library"), [(200, SOURCE), (200, 404), (429, 404)])
def test_nothing_from_a_link_reaches_a_log_line_or_traceback(
    credential: AsyncTokenCredential,
    caplog: pytest.LogCaptureFixture,
    site_status: int,
    library: Library,
) -> None:
    graph, _ = fake_graph(credential, {"nw-lib-1": library}, site_status=site_status)
    for name in ("httpx", "httpcore", "azure", "auro_connect"):  # after the client quiets its own
        logging.getLogger(name).setLevel(logging.DEBUG)
    caplog.set_level(logging.DEBUG)
    failure = ""
    try:
        resolve(graph, LINK)
    except MicrosoftError as e:
        assert site_status == 429 and e.code == "microsoft_throttled"
        failure = "".join(traceback.format_exception(e))
    logged = "\n".join(caplog.handler.format(r) for r in caplog.records)
    share = "u!" + base64.urlsafe_b64encode(LINK.encode()).decode().rstrip("=")
    for secret in (LINK, SITE_PATH, "NorthwindApplicantFiles", SOURCE, SOURCE.upper(), share):
        assert secret not in logged and secret not in failure
