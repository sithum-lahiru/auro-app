"""Settings come from the environment only, and errors never quote a value (AURO-150)."""

from pathlib import Path

import pytest

from auro_intake_agent.settings import Entra, Keycloak, SettingError, load

KEYCLOAK = {
    "AURO_MCP_URL": "http://127.0.0.1:4002/mcp",
    "AURO_TOKEN_SOURCE": "keycloak",
    "KEYCLOAK_TOKEN_URL": "http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token",
    "KEYCLOAK_INTAKE_AGENT_SECRET": "secret-canary-2e8a",
}

ENTRA = {
    "AURO_MCP_URL": "https://gateway.example.test/mcp",
    "AURO_TOKEN_SOURCE": "entra",
    "ENTRA_TENANT_ID": "tenant-canary-8a41",
    "INTAKE_AGENT_CLIENT_ID": "client-canary-5b3f",
    "INTAKE_AGENT_CERTIFICATE": "/tmp/cert-canary-9d4e.pem",  # noqa: S108, never there
    "AURO_GATEWAY_SCOPE": "api://gateway-canary/.default",
}

CANARIES = ("secret-canary-2e8a", "tenant-canary-8a41", "client-canary-5b3f", "cert-canary-9d4e")

# Acting for a person (AURO-20): the device grant on Keycloak, a browser sign-in on Entra.
DEVICE_URL = "http://127.0.0.1:8081/realms/auro/protocol/openid-connect/auth/device"
PERSON_SCOPE = "api://gateway-canary/Gateway.CallForUser"
KEYCLOAK_PERSON = {**KEYCLOAK, "AURO_ACT_FOR": "person", "KEYCLOAK_DEVICE_URL": DEVICE_URL}
ENTRA_PERSON = {
    **{
        k: v
        for k, v in ENTRA.items()
        if k not in ("INTAKE_AGENT_CERTIFICATE", "AURO_GATEWAY_SCOPE")
    },
    "AURO_ACT_FOR": "person",
    "AURO_GATEWAY_PERSON_SCOPE": PERSON_SCOPE,
}


def test_keycloak() -> None:
    s = load(KEYCLOAK)
    assert s.mcp_url == "http://127.0.0.1:4002/mcp"
    assert s.source == Keycloak(
        token_url=KEYCLOAK["KEYCLOAK_TOKEN_URL"],
        secret="secret-canary-2e8a",  # noqa: S106, a canary
    )


@pytest.fixture
def entra(tmp_path: Path) -> dict[str, str]:
    """ENTRA, with a certificate file that's there."""
    certificate = tmp_path / "cert-canary-9d4e.pem"
    certificate.write_text("not read")
    return {**ENTRA, "INTAKE_AGENT_CERTIFICATE": str(certificate)}


def test_entra(entra: dict[str, str]) -> None:
    s = load(entra)
    assert s.source == Entra(
        tenant_id="tenant-canary-8a41",
        client_id="client-canary-5b3f",
        certificate=Path(entra["INTAKE_AGENT_CERTIFICATE"]),
        scope="api://gateway-canary/.default",
    )


def test_keycloak_for_a_person() -> None:
    s = load(KEYCLOAK_PERSON)
    assert s.for_person
    assert s.source == Keycloak(
        token_url=KEYCLOAK["KEYCLOAK_TOKEN_URL"],
        secret="secret-canary-2e8a",  # noqa: S106, a canary
        device_url=DEVICE_URL,
    )


# Unset, or naming a file that isn't there: a person's sign-in never reads it.
@pytest.mark.parametrize("certificate", [None, ENTRA["INTAKE_AGENT_CERTIFICATE"]])
def test_entra_for_a_person_needs_no_certificate(certificate: str | None) -> None:
    env = dict(ENTRA_PERSON)
    if certificate is not None:
        env["INTAKE_AGENT_CERTIFICATE"] = certificate
    s = load(env)
    assert s.for_person
    assert s.source == Entra(
        tenant_id="tenant-canary-8a41",
        client_id="client-canary-5b3f",
        certificate=None,
        scope=PERSON_SCOPE,
    )


@pytest.mark.parametrize("act_for", [None, "", "   "])
def test_acting_alone_ignores_a_persons_settings(
    act_for: str | None, entra: dict[str, str]
) -> None:
    person = {"KEYCLOAK_DEVICE_URL": DEVICE_URL, "AURO_GATEWAY_PERSON_SCOPE": PERSON_SCOPE}
    if act_for is not None:
        person["AURO_ACT_FOR"] = act_for
    keycloak = load({**KEYCLOAK, **person})
    assert not keycloak.for_person
    assert isinstance(keycloak.source, Keycloak)
    assert keycloak.source.device_url is None
    alone = load({**entra, **person})
    assert not alone.for_person
    assert alone.source == load(entra).source


def test_the_settings_repr_holds_no_secret_or_id(entra: dict[str, str]) -> None:
    for env in (KEYCLOAK, entra, KEYCLOAK_PERSON, ENTRA_PERSON):
        shown = repr(load(env))
        assert not [c for c in CANARIES if c in shown]


# A typo, or a quoted ~ that the shell didn't expand, is the setting's fault, not Entra's.
def test_a_certificate_that_isnt_a_file_is_named(tmp_path: Path) -> None:
    for path in (str(tmp_path / "cert-canary-9d4e.pem"), str(tmp_path), "~/cert-canary-9d4e.pem"):
        with pytest.raises(SettingError) as e:
            load({**ENTRA, "INTAKE_AGENT_CERTIFICATE": path})
        assert str(e.value) == "INTAKE_AGENT_CERTIFICATE isn't a file."


def test_a_certificate_under_home_is_expanded(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, entra: dict[str, str]
) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setenv("USERPROFILE", str(tmp_path))
    (tmp_path / "cert.pem").write_text("not read")
    s = load({**entra, "INTAKE_AGENT_CERTIFICATE": "~/cert.pem"})
    assert isinstance(s.source, Entra)
    assert s.source.certificate == tmp_path / "cert.pem"


@pytest.mark.parametrize(
    ("env", "name"),
    [(KEYCLOAK, name) for name in KEYCLOAK]
    + [(ENTRA, name) for name in ENTRA if name not in KEYCLOAK],
)
@pytest.mark.parametrize("value", ["", "   ", None])
def test_a_missing_or_empty_setting_is_named(
    env: dict[str, str], name: str, value: str | None
) -> None:
    changed = {k: v for k, v in env.items() if k != name}
    if value is not None:
        changed[name] = value
    with pytest.raises(SettingError) as e:
        load(changed)
    assert name in str(e.value)
    assert not [c for c in CANARIES if c in str(e.value)]


# AURO_ACT_FOR itself is left out: without it, the client acts alone (above).
@pytest.mark.parametrize(
    ("env", "name"),
    [(KEYCLOAK_PERSON, name) for name in KEYCLOAK_PERSON if name != "AURO_ACT_FOR"]
    + [(ENTRA_PERSON, name) for name in ENTRA_PERSON if name not in KEYCLOAK_PERSON],
)
@pytest.mark.parametrize("value", ["", "   ", None])
def test_a_missing_or_empty_setting_for_a_person_is_named(
    env: dict[str, str], name: str, value: str | None
) -> None:
    changed = {k: v for k, v in env.items() if k != name}
    if value is not None:
        changed[name] = value
    with pytest.raises(SettingError) as e:
        load(changed)
    assert name in str(e.value)
    assert not [c for c in CANARIES if c in str(e.value)]


# Anything but person is an error, never acting alone, and the value is never quoted.
@pytest.mark.parametrize("value", ["maya.chen", "Person", "alone", "secret-canary-2e8a"])
def test_an_unknown_act_for_is_named(value: str) -> None:
    with pytest.raises(SettingError) as e:
        load({**KEYCLOAK_PERSON, "AURO_ACT_FOR": value})
    assert str(e.value) == "AURO_ACT_FOR must be unset or person."


def test_an_unknown_token_source() -> None:
    with pytest.raises(SettingError, match="AURO_TOKEN_SOURCE must be keycloak or entra"):
        load({**KEYCLOAK, "AURO_TOKEN_SOURCE": "secret-canary-2e8a"})


# A typo here never reaches httpx, whose InvalidURL isn't an HTTPError.
@pytest.mark.parametrize("name", ["AURO_MCP_URL", "KEYCLOAK_TOKEN_URL", "KEYCLOAK_DEVICE_URL"])
@pytest.mark.parametrize(
    "value",
    [
        "http://127.0.0.1:80a/secret-canary-2e8a",
        "127.0.0.1:4002/mcp",
        "localhost:4002/mcp",
        "ftp://127.0.0.1/mcp",
        "http:///mcp",
    ],
)
def test_a_url_that_isnt_one_is_named(name: str, value: str) -> None:
    with pytest.raises(SettingError) as e:
        load({**KEYCLOAK_PERSON, name: value})
    assert str(e.value) == f"{name} isn't an http or https URL."
