"""mapping.py against the spec's mapping scenarios (AURO-76 group 8).

The audit's own parsing, keys in either spelling and Contexts lookups among it,
is group 9's. Here each record is already parsed into Entry values.
"""

import hashlib
import re
from dataclasses import replace
from datetime import UTC, datetime

import pytest

from auro_connect.config import Config
from auro_connect.microsoft.mapping import Entry, Stats, app_class, interaction, items, person

SP = "https://northwind.sharepoint.com"
APPLICANTS = f"{SP}/sites/NorthwindApplicantFiles"
POLICIES = f"{SP}/sites/NorthwindPolicyLibrary"
ONEDRIVE = "https://northwind-my.sharepoint.com/personal/maya_northwind/Documents"
INTAKE_PATH = f"{APPLICANTS}/Shared%20Documents/NW-2026-0042%20Applicant%20intake.docx"


def doc_aspx(site: str, item: str, query: str = "&web=1") -> str:
    return f"{site}/_layouts/15/Doc.aspx?sourcedoc=%7B{item}%7D{query}"


@pytest.fixture
def config(example_config: Config) -> Config:
    return example_config


def mapped(
    config: Config, *entries: Entry, stats: Stats | None = None
) -> list[dict[str, str | None]]:
    got: list[dict[str, str | None]] = [
        i.model_dump() for i in items(config, stats or Stats(), entries)
    ]
    for i in got:
        assert re.fullmatch(r"[0-9a-f]{64}", i["ref"] or ""), "every ref is a 64-character hex hash"
    return got


def test_refs_are_keyed(config: Config) -> None:
    url = f"{POLICIES}/Shared%20Documents/NW-policy.docx"
    other = replace(config, ref_key=bytes(range(1, 33)))
    first, again = mapped(config, Entry(url=url)), mapped(config, Entry(url=url))
    second = mapped(other, Entry(url=url))
    assert first[0]["ref"] == again[0]["ref"] != second[0]["ref"]
    assert first[0]["ref"] != hashlib.sha256(url.encode()).hexdigest()


def test_one_file_gives_one_ref_from_both_sources(config: Config) -> None:
    export = Entry(
        url=doc_aspx(APPLICANTS, "5EED0A00-0000-4000-8000-0000000000A1", "&action=default"),
        item_id="5eed0a00-0000-4000-8000-0000000000a1",
    )
    audit = Entry(url=f"{INTAKE_PATH}?web=1", item_id="5EED0A00-0000-4000-8000-0000000000A1")
    assert mapped(config, export)[0]["ref"] == mapped(config, audit)[0]["ref"]


def test_a_file_with_no_id_gives_one_ref_from_either_url(config: Config) -> None:
    encoded = Entry(url=f"{INTAKE_PATH}?web=1")
    plain = Entry(
        url=f"{SP}/sites/northwindapplicantfiles/Shared Documents/NW-2026-0042 Applicant"
        " intake.docx"
    )
    assert mapped(config, encoded)[0]["ref"] == mapped(config, plain)[0]["ref"]


def test_the_app_class_table() -> None:
    prefix = "IPM.SkypeTeams.Message.Copilot."
    assert app_class(prefix + "Word") == "word"
    assert app_class(prefix + "BizChat") == "chat"
    assert app_class(prefix + "Unheard") is None
    assert app_class("Word") == "word"  # the audit's AppHost
    # The demo tenant's audit gave these two for Copilot Chat and for SharePoint.
    assert (app_class("Office"), app_class("SharePoint")) == ("chat", "sharepoint")
    assert app_class(prefix + "SharePoint") == "sharepoint" and app_class("Unheard") is None
    assert app_class(None) is None


def test_too_many_items_keep_the_labelled_ones(config: Config) -> None:
    files = [Entry(url=f"{POLICIES}/Shared%20Documents/NW-{n:02}.docx") for n in range(33)]
    labelled = [
        Entry(url=f"{APPLICANTS}/NW-L{n}.docx", label_at_read="nw-label-pi") for n in range(3)
    ]
    prompt, response = files[:20], files[16:] + labelled  # 4 files in both, 36 distinct
    stats = Stats()
    got = mapped(config, *prompt, *response, stats=stats)
    assert len(got) == 32 and len({i["ref"] for i in got}) == 32
    assert sum(i["labelAtRead"] == "nw-label-pi" for i in got) == 3
    assert stats.dropped == 4


def test_a_shared_ref_keeps_its_label(config: Config) -> None:
    stats = Stats()
    one = mapped(
        config,
        Entry(url=APPLICANTS),
        Entry(url=APPLICANTS, label_at_read="nw-label-pi"),
        stats=stats,
    )
    assert [i["labelAtRead"] for i in one] == ["nw-label-pi"]
    assert stats.ref_conflicts == 0
    two = mapped(
        config,
        Entry(url=APPLICANTS, label_at_read="nw-label-general"),
        Entry(url=APPLICANTS, label_at_read="nw-label-pi"),
        stats=stats,
    )
    assert [i["labelAtRead"] for i in two] == ["nw-label-general", "nw-label-pi"]
    assert two[0]["ref"] != two[1]["ref"]
    assert stats.ref_conflicts == 1


def test_a_label_check_goes_on_the_plain_ref_after_a_conflict(config: Config) -> None:
    stats = Stats()
    got = mapped(
        config,
        Entry(url=APPLICANTS, label_at_read="nw-label-general"),
        Entry(url=APPLICANTS, label_at_read="nw-label-pi"),
        Entry(url=APPLICANTS, label_at_check="nw-label-pi"),
        stats=stats,
    )
    plain = mapped(config, Entry(url=APPLICANTS))[0]["ref"]
    assert [(i["ref"] == plain, i["labelAtRead"], i["labelAtCheck"]) for i in got] == [
        (True, "nw-label-general", "nw-label-pi"),
        (False, "nw-label-pi", None),
    ]
    assert stats.ref_conflicts == 1


def test_doc_aspx_links_are_told_apart_by_sourcedoc(config: Config) -> None:
    got = mapped(
        config,
        Entry(url=doc_aspx(APPLICANTS, "5EED0A00-0000-4000-8000-0000000000B1")),
        Entry(url=doc_aspx(APPLICANTS, "5EED0A00-0000-4000-8000-0000000000B2")),
    )
    assert len(got) == 2 and got[0]["ref"] != got[1]["ref"]


def test_an_empty_label_id_is_no_label(config: Config) -> None:
    assert mapped(config, Entry(url=INTAKE_PATH, label_at_read=""))[0]["labelAtRead"] is None


def test_nothing_mapped_is_not_sent(config: Config) -> None:
    stats = Stats()
    records = [
        [],  # a prompt that named no file, or only BingWebSearch in AISystemPlugin
        [Entry(entry_id="nw-mail-1")],
        [Entry(entry_id="nw-mail-2", label_at_read="nw-label-pi")],
        [Entry(url="https://www.office.com/search?q=Northwind")],
    ]
    sent = [
        interaction(
            config,
            stats,
            thread_ref="nw-thread-1",
            message_ref=f"nw-msg-{n}",
            occurred_at=datetime(2026, 11, 20, 10, tzinfo=UTC),
            person=None,
            app="Word",
            entries=entries,
        )
        for n, entries in enumerate(records)
    ]
    assert sent == [None] * 4 and stats.unmapped == 4


def test_a_label_with_nothing_to_key_it_on_holds_the_interaction_back(config: Config) -> None:
    stats = Stats()
    sent = interaction(
        config,
        stats,
        thread_ref="nw-thread-1",
        message_ref="nw-msg-lost",
        occurred_at=datetime(2026, 11, 20, 10, tzinfo=UTC),
        person=None,
        app="BizChat",
        entries=[
            Entry(entry_id="", label_at_read="nw-label-pi"),
            Entry(url=f"{POLICIES}/Shared%20Documents/NW-policy.docx"),
        ],
    )
    assert sent is None and stats.unresolved == 1 and stats.unmapped == 0


def test_a_labelled_email_with_a_file(config: Config) -> None:
    got = mapped(
        config,
        Entry(entry_id="nw-mail-1", label_at_read="nw-label-pi"),
        Entry(url=f"{POLICIES}/Shared%20Documents/NW-policy.docx"),
    )
    assert [(i["resourceKey"], i["labelAtRead"]) for i in got] == [
        ("policy-library", None),
        (None, "nw-label-pi"),
    ]


def test_the_named_site_comes_first(config: Config) -> None:
    got = mapped(
        config,
        Entry(url=f"{ONEDRIVE}/NW-copy.docx", label_at_read="nw-label-general"),
        Entry(url=INTAKE_PATH),
    )
    assert [i["resourceKey"] for i in got] == ["applicant-files", "northwind-onedrive"]


def test_a_onedrive_file_reaches_its_catch_all(config: Config) -> None:
    got = mapped(config, Entry(url=f"{ONEDRIVE}/NW-copy.docx", label_at_read="nw-label-pi"))
    assert [(i["resourceKey"], i["labelAtRead"]) for i in got] == [
        ("northwind-onedrive", "nw-label-pi")
    ]


@pytest.mark.parametrize(
    ("url", "key"),
    [
        (f"{SP}/sites/NorthwindPolicyLibrary/NW-a.docx", "policy-library"),
        (
            "https://NORTHWIND.sharepoint.com/sites/northwindpolicylibrary/NW-b.docx",
            "policy-library",
        ),
        (f"{SP}/sites/NorthwindPolicyLibraryOld/NW-c.docx", "northwind-sharepoint"),
    ],
)
def test_sites_match_on_whole_segments(config: Config, url: str, key: str) -> None:
    assert mapped(config, Entry(url=url))[0]["resourceKey"] == key


def test_links_on_other_hosts_are_left_out(config: Config) -> None:
    item = "5EED0A00-0000-4000-8000-0000000000A1"
    got = mapped(
        config,
        Entry(url="https://www.office.com/search?q=Northwind"),
        Entry(url=doc_aspx(APPLICANTS, item, "&file=x.docx")),
        Entry(url=INTAKE_PATH, item_id=item, label_at_read="nw-label-pi"),
    )
    assert [(i["resourceKey"], i["labelAtRead"]) for i in got] == [
        ("applicant-files", "nw-label-pi")
    ]


def test_a_file_in_both_lists_is_one_item_with_both_labels(config: Config) -> None:
    stats = Stats()
    item = "5eed0a00-0000-4000-8000-0000000000e1"
    got = mapped(
        config,
        Entry(url=INTAKE_PATH, item_id=item, label_at_read="nw-label-general"),
        Entry(
            url=doc_aspx(APPLICANTS, item.upper(), "&file=x.docx"),
            item_id=item,
            label_at_check="nw-label-pi",
        ),
        stats=stats,
    )
    assert [(i["resourceKey"], i["labelAtRead"], i["labelAtCheck"]) for i in got] == [
        ("applicant-files", "nw-label-general", "nw-label-pi")
    ]
    assert stats.ref_conflicts == 0


def test_a_sharing_links_path_reaches_its_site(config: Config) -> None:
    link = doc_aspx(
        f"{SP}/:w:/r/sites/NorthwindApplicantFiles", "5EED0A00-0000-4000-8000-0000000000F1", ""
    )
    assert mapped(config, Entry(url=link))[0]["resourceKey"] == "applicant-files"


def test_a_shared_item_takes_the_longer_matched_site(config: Config) -> None:
    item = "5eed0a00-0000-4000-8000-0000000000d1"
    got = mapped(
        config,
        Entry(
            url=f"{SP}/:w:/s/elsewhere/NW-d.docx", item_id=item, label_at_read="nw-label-general"
        ),
        Entry(
            url=doc_aspx(APPLICANTS, item, "&file=x.docx"),
            item_id=item,
            label_at_check="nw-label-pi",
        ),
    )
    assert [i["resourceKey"] for i in got] == ["applicant-files"]


def test_an_interaction_is_sent_with_its_person_and_app(config: Config) -> None:
    stats = Stats()
    sent = interaction(
        config,
        stats,
        thread_ref="nw-thread-1",
        message_ref="nw-msg-1",
        occurred_at=datetime(2026, 11, 20, 10, tzinfo=UTC),
        person=person(config.tenant_id, "nw-oid-maya"),
        app="IPM.SkypeTeams.Message.Copilot.Word",
        entries=[Entry(url=INTAKE_PATH, label_at_check="nw-label-pi")],
    )
    assert sent is not None
    got = sent.model_dump(mode="json")
    assert got["appClass"] == "word"
    assert got["agent"]["subject"] == "microsoft-365-copilot"
    assert got["person"]["issuer"] == f"https://login.microsoftonline.com/{config.tenant_id}/v2.0"
    assert stats == Stats()
