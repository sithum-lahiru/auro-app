"""The settings: what counts as unconfigured, and each refusal (design.md, "Configuration")."""

from urllib.parse import urlsplit

import pytest

from auro_teams_bot.settings import OWN, Listen, Settings, SettingsError

# Fictional values: Northwind is the demo client, and none of these is real.
NOTIFY_HASH = "ab" * 32
ENV = {
    "ENTRA_TENANT_ID": "northwind-tenant",
    "TEAMS_BOT_CLIENT_ID": "5eed0000-0000-4000-8000-000000000b01",
    "TEAMS_BOT_CLIENT_SECRET": "northwind-bot-secret",
    "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256": NOTIFY_HASH,
    "AURO_INTERNAL_API_URL": "http://registry:8081",
    "AURO_TEAMS_BOT_TOKEN": "northwind-bot-token",
}


def without(*names: str) -> dict[str, str]:
    return {name: value for name, value in ENV.items() if name not in names}


@pytest.mark.parametrize(
    "env",
    [
        {},
        {"ENTRA_TENANT_ID": "northwind-tenant"},
        {"ENTRA_TENANT_ID": "northwind-tenant", "PORT": "not-a-port", "HOST": "0.0.0.0"},  # noqa: S104
        # The Coolify files pass an empty string for a value nobody set.
        {"ENTRA_TENANT_ID": "northwind-tenant", **dict.fromkeys(OWN, "")},
    ],
)
def test_unconfigured_is_none(env: dict[str, str]) -> None:
    assert Settings.from_env(env) is None


def test_all_six_valid() -> None:
    settings = Settings.from_env(
        {
            **ENV,
            "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256": NOTIFY_HASH.upper(),
            "AURO_INTERNAL_API_URL": "http://registry:8081/",
        }
    )

    assert settings == Settings(
        tenant_id="northwind-tenant",
        client_id="5eed0000-0000-4000-8000-000000000b01",
        client_secret="northwind-bot-secret",  # noqa: S106, fictional
        notify_token_sha256=NOTIFY_HASH,
        internal_api_url="http://registry:8081",
        bot_token="northwind-bot-token",  # noqa: S106, fictional
    )


def test_the_tenant_is_any_string() -> None:
    settings = Settings.from_env({**ENV, "ENTRA_TENANT_ID": "Not-A-GUID"})

    assert settings is not None
    assert settings.tenant_id == "Not-A-GUID"


def test_secrets_stay_out_of_the_repr() -> None:
    shown = repr(Settings.from_env(ENV))

    assert "northwind-bot-secret" not in shown
    assert "northwind-bot-token" not in shown
    assert NOTIFY_HASH not in shown


@pytest.mark.parametrize("missing", list(ENV))
def test_half_set_names_the_missing_setting(missing: str) -> None:
    with pytest.raises(SettingsError) as raised:
        Settings.from_env(without(missing))

    assert raised.value.setting == missing
    assert missing in str(raised.value)
    assert not any(value in str(raised.value) for value in ENV.values())


@pytest.mark.parametrize(
    ("setting", "value"),
    [
        ("AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256", "abc123def4"),  # 10 characters
        ("AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256", "zz" * 32),  # 64, but not hex
        ("AURO_INTERNAL_API_URL", "registry:8081"),
        ("AURO_INTERNAL_API_URL", "ftp://registry:8081"),
        ("AURO_INTERNAL_API_URL", "http://bot:hunter2@registry:8081"),
        ("AURO_INTERNAL_API_URL", "http://registry:8081/?token=hunter2"),
        ("AURO_INTERNAL_API_URL", "http://registry:port"),
    ],
)
def test_malformed_names_the_setting_and_no_value(setting: str, value: str) -> None:
    with pytest.raises(SettingsError) as raised:
        Settings.from_env({**ENV, setting: value})

    assert raised.value.setting == setting
    assert setting in str(raised.value)
    assert value not in str(raised.value)
    assert not any(other in str(raised.value) for other in ENV.values())


@pytest.mark.parametrize("setting", list(ENV))
@pytest.mark.parametrize(
    "mangle",
    ["{}\n", "{}\r\n", "{} ", " {}", "\t{}", "{}\x00", " ", "\u201c{}\u201d", "{}\u2013"],
)
def test_a_value_a_paste_mangled_is_refused_and_never_trimmed(setting: str, mangle: str) -> None:
    value = mangle.format(ENV[setting])

    with pytest.raises(SettingsError) as raised:
        Settings.from_env({**ENV, setting: value})

    assert raised.value.setting == setting
    assert ENV[setting] not in str(raised.value)


@pytest.mark.parametrize(
    "url",
    [
        "http://regi\tstry:8081",  # urlsplit would drop the tab and accept it
        "http://regi\nstry:8081",
        "http://regi stry:8081",
        "http://registry:8081?",  # an empty query still moves the path into it
        "http://registry:8081#",
        "http://registry:8081/#frag",
    ],
)
def test_the_url_is_checked_as_it_is_kept(url: str) -> None:
    with pytest.raises(SettingsError) as raised:
        Settings.from_env({**ENV, "AURO_INTERNAL_API_URL": url})

    assert raised.value.setting == "AURO_INTERNAL_API_URL"


def test_a_kept_url_takes_a_path_as_given() -> None:
    settings = Settings.from_env({**ENV, "AURO_INTERNAL_API_URL": "http://registry:8081"})

    assert settings is not None
    joined = urlsplit(f"{settings.internal_api_url}/api/v1/approval-notifications/x/approve")
    assert (joined.path, joined.query) == ("/api/v1/approval-notifications/x/approve", "")


def test_the_first_wrong_setting_is_named() -> None:
    with pytest.raises(SettingsError) as raised:
        Settings.from_env(
            {**without("TEAMS_BOT_CLIENT_SECRET"), "AURO_INTERNAL_API_URL": "registry"}
        )

    assert raised.value.setting == "TEAMS_BOT_CLIENT_SECRET"


def test_listen_defaults() -> None:
    assert Listen.from_env({}) == Listen(host="127.0.0.1", port=3978, internal_port=8080)


def test_listen_reads_the_three() -> None:
    listen = Listen.from_env({"HOST": "0.0.0.0", "PORT": "3979", "INTERNAL_PORT": "8090"})  # noqa: S104

    assert listen == Listen(host="0.0.0.0", port=3979, internal_port=8090)  # noqa: S104


@pytest.mark.parametrize("host", ["0.0.0.0\n", " 127.0.0.1", "local\thost"])
def test_listen_refuses_a_mangled_host(host: str) -> None:
    with pytest.raises(SettingsError) as raised:
        Listen.from_env({"HOST": host})

    assert raised.value.setting == "HOST"


@pytest.mark.parametrize(
    ("env", "setting"),
    [
        ({"PORT": "http"}, "PORT"),
        ({"PORT": "0"}, "PORT"),
        ({"PORT": "65536"}, "PORT"),
        ({"INTERNAL_PORT": "-1"}, "INTERNAL_PORT"),
        ({"INTERNAL_PORT": "8080.5"}, "INTERNAL_PORT"),
        ({"PORT": "8080"}, "INTERNAL_PORT"),  # the same as the private port's default
    ],
)
def test_listen_refuses_a_bad_port(env: dict[str, str], setting: str) -> None:
    with pytest.raises(SettingsError) as raised:
        Listen.from_env(env)

    assert raised.value.setting == setting
