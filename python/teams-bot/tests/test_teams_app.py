"""The Teams app package `make teams-app` writes (design.md, "The Teams app")."""

import importlib.util
import json
import zipfile
from pathlib import Path
from typing import Any

import pytest

SOURCE = Path(__file__).resolve().parents[1] / "teams-app" / "package.py"
# Fictional values: none of these is a real app or tenant.
ENV = {
    "TEAMS_APP_ID": "5eed0000-0000-4000-8000-0000000000a9",
    "TEAMS_BOT_CLIENT_ID": "5eed0000-0000-4000-8000-0000000000b9",
    "TEAMS_APP_SITE_URL": "https://auro.northwind.test",
}


@pytest.fixture(scope="module")
def package() -> Any:
    spec = importlib.util.spec_from_file_location("teams_app_package", SOURCE)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_the_zip_holds_the_filled_manifest_and_both_icons(package: Any, tmp_path: Path) -> None:
    out = tmp_path / "out" / "teams-app.zip"
    package.build(ENV, out)

    with zipfile.ZipFile(out) as built:
        assert sorted(built.namelist()) == ["color.png", "manifest.json", "outline.png"]
        manifest = json.loads(built.read("manifest.json"))
    assert manifest["id"] == ENV["TEAMS_APP_ID"]
    (bot,) = manifest["bots"]
    # One bot, in a person's own chat only, which sends cards and takes no messages.
    assert (bot["botId"], bot["scopes"], bot["isNotificationOnly"]) == (
        ENV["TEAMS_BOT_CLIENT_ID"],
        ["personal"],
        True,
    )
    assert set(manifest["developer"].values()) == {"Type B Digital", ENV["TEAMS_APP_SITE_URL"]}
    assert "${" not in json.dumps(manifest)


def test_the_manifest_in_the_repo_holds_no_id() -> None:
    template = (SOURCE.parent / "manifest.json").read_text()

    assert '"id": "${TEAMS_APP_ID}"' in template
    assert '"botId": "${TEAMS_BOT_CLIENT_ID}"' in template


@pytest.mark.parametrize(
    ("change", "named"),
    [
        ({"TEAMS_APP_ID": ""}, "TEAMS_APP_ID"),
        ({"TEAMS_BOT_CLIENT_ID": "not-a-guid"}, "TEAMS_BOT_CLIENT_ID"),
        ({"TEAMS_APP_SITE_URL": "http://auro.northwind.test"}, "TEAMS_APP_SITE_URL"),
        ({"TEAMS_APP_SITE_URL": 'https://x"},"y":"z'}, "TEAMS_APP_SITE_URL"),
        ({"TEAMS_APP_SITE_URL": ""}, "TEAMS_APP_SITE_URL"),
    ],
)
def test_a_missing_or_malformed_value_is_named_and_writes_nothing(
    package: Any, tmp_path: Path, change: dict[str, str], named: str
) -> None:
    out = tmp_path / "teams-app.zip"

    with pytest.raises(package.PackageError, match=named) as raised:
        package.build({**ENV, **change}, out)

    assert not out.exists()
    assert not any(value and value in str(raised.value) for value in change.values())
