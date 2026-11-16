"""The config file's refusals, and the example file loading (AURO-76 group 7)."""

import base64
from datetime import timedelta
from pathlib import Path

import pytest

from auro_connect.config import ConfigError, load, load_from_env

EXAMPLE = Path(__file__).resolve().parents[3] / "config" / "connect" / "connect.example.toml"

# Fictional values: Northwind is the demo client, and none of these is real.
REF_KEY = base64.urlsafe_b64encode(bytes(range(32))).decode().rstrip("=")
ENV = {
    "ENTRA_TENANT_ID": "5eed0000-0000-4000-8000-0000000000a1",
    "CONNECT_CLIENT_ID": "5eed0000-0000-4000-8000-0000000000a2",
    "CONNECT_REF_KEY": REF_KEY,
    "CONNECT_CERT_PATH": "/run/secrets/nw-connect.pem",
}

APPLICANTS_SITE = 'site = "https://northwind.sharepoint.com/sites/NorthwindApplicantFiles"'
# The same site, with another case and a trailing slash.
SAME_SITE = 'site = "https://NORTHWIND.sharepoint.com/sites/NorthwindApplicantFiles/"'

VALID = """
vendor = "microsoft"
tenant_id = "${ENTRA_TENANT_ID}"
client_id = "${CONNECT_CLIENT_ID}"
ref_key = "${CONNECT_REF_KEY}"

[credential]
kind = "certificate"
path = "${CONNECT_CERT_PATH}"

[schedules]
labels = "60m"
interaction_export = "5m"
audit = "15m"

[[resources]]
site = "https://northwind.sharepoint.com/sites/NorthwindApplicantFiles"
key = "applicant-files"
"""


def write(tmp_path: Path, text: str) -> Path:
    path = tmp_path / "connect.toml"
    path.write_text(text)
    return path


def test_the_example_loads_and_ends_with_the_catch_alls() -> None:
    config = load(EXAMPLE, ENV)
    assert config.tenant_id == ENV["ENTRA_TENANT_ID"]
    assert config.ref_key == bytes(range(32))
    assert config.credential.kind == "certificate"
    assert str(config.credential.path) == ENV["CONNECT_CERT_PATH"]
    assert config.schedules.interaction_export == timedelta(minutes=5)
    assert [r.key for r in config.resources][-2:] == ["northwind-sharepoint", "northwind-onedrive"]
    assert REF_KEY not in repr(config)


def test_workload_identity_needs_no_path(tmp_path: Path) -> None:
    text = VALID.replace(
        'kind = "certificate"\npath = "${CONNECT_CERT_PATH}"', 'kind = "workload_identity"'
    )
    config = load(write(tmp_path, text), ENV)
    assert config.credential.kind == "workload_identity"
    assert config.credential.path is None


PATH = 'path = "${CONNECT_CERT_PATH}"'
PEM = 'pem = "${CONNECT_CERTIFICATE}"'


def test_a_certificate_can_come_from_a_secret_variable(tmp_path: Path, a_certificate: str) -> None:
    env = {**ENV, "CONNECT_CERTIFICATE": a_certificate}
    config = load(write(tmp_path, VALID.replace(PATH, PEM)), env)
    assert config.credential.pem == a_certificate.encode() and config.credential.path is None
    assert "PRIVATE KEY" not in repr(config)


@pytest.mark.parametrize(
    ("setting", "value", "says"),
    [
        (PATH + "\n" + PEM, "", "credential has both path and pem"),
        (PEM, "nw-not-a-pem", "credential.pem must hold a certificate and its private key"),
        (PEM, None, "credential.pem names ${CONNECT_CERTIFICATE}, which isn't set"),
        ('pem = "nw-key-in-the-file"', "", "credential.pem must be one ${NAME}"),
    ],
)
def test_a_bad_pem_is_refused_without_echoing_it(
    tmp_path: Path, setting: str, value: str | None, says: str
) -> None:
    env = ENV if value is None else {**ENV, "CONNECT_CERTIFICATE": value or "nw-unused"}
    with pytest.raises(ConfigError) as err:
        load(write(tmp_path, VALID.replace(PATH, setting)), env)
    assert says in str(err.value) and "nw-" not in str(err.value)


def test_a_pem_with_an_encrypted_key_is_refused(
    tmp_path: Path, a_certificate: str, an_encrypted_certificate: str
) -> None:
    env = {**ENV, "CONNECT_CERTIFICATE": an_encrypted_certificate}
    with pytest.raises(ConfigError, match=r"credential\.pem's private key is encrypted"):
        load(write(tmp_path, VALID.replace(PATH, PEM)), env)
    legacy = a_certificate + "Proc-Type: 4,ENCRYPTED\n"  # the header of openssl's older form
    with pytest.raises(ConfigError, match="is encrypted"):
        load(write(tmp_path, VALID.replace(PATH, PEM)), {**ENV, "CONNECT_CERTIFICATE": legacy})


@pytest.mark.parametrize(
    ("change", "says"),
    [
        (('vendor = "microsoft"', 'vendor = "google"'), "vendor must be microsoft"),
        (
            ('vendor = "microsoft"', 'vendor = "microsoft"\nverbose = true'),
            "verbose isn't a setting",
        ),
        (('vendor = "microsoft"\n', ""), "vendor is missing"),
        (('ref_key = "${CONNECT_REF_KEY}"\n', ""), "ref_key is missing"),
        (('audit = "15m"', 'audit = "15m"\nteams = "5m"'), "schedules.teams isn't a setting"),
        (('audit = "15m"', 'audit = "15 minutes"'), "schedules.audit must be a whole number"),
        (('audit = "15m"', 'audit = "0m"'), "schedules.audit must be a whole number"),
        (('audit = "15m"', 'audit = "99999999999h"'), "schedules.audit must be a whole number"),
        (
            ('path = "${CONNECT_CERT_PATH}"', 'path = "${connect_cert_path}"'),
            "credential.path has a ${...} that isn't a NAME in capitals",
        ),
        (
            ('kind = "certificate"', 'kind = "secret"'),
            "credential.kind must be certificate or workload_identity",
        ),
        (('path = "${CONNECT_CERT_PATH}"\n', ""), "credential.path is missing"),
        (('kind = "certificate"', 'kind = "workload_identity"'), "credential.path isn't a setting"),
        (
            ('key = "applicant-files"', 'key = "Applicant Files"'),
            "resources[0].key must be a resource key",
        ),
        (
            ('key = "applicant-files"', 'key = "applicant-files"\nlabel = "pii"'),
            "resources[0].label isn't a setting",
        ),
        (
            ("https://northwind.sharepoint.com/sites", "http://northwind.sharepoint.com/sites"),
            "resources[0].site must be an https URL",
        ),
        (
            ("NorthwindApplicantFiles", "NorthwindApplicantFiles?web=1"),
            "resources[0].site must be an https URL",
        ),
        (
            (
                'key = "applicant-files"',
                'key = "applicant-files"\n\n[[resources]]\n' + SAME_SITE + '\nkey = "again"',
            ),
            "resources[1].site repeats an earlier site",
        ),
        (
            ("[[resources]]\n" + APPLICANTS_SITE + '\nkey = "applicant-files"\n', ""),
            "resources is missing",
        ),
        (('tenant_id = "${ENTRA_TENANT_ID}"', "tenant_id = 42"), "tenant_id must be a string"),
        (('vendor = "microsoft"', 'vendor = "microsoft'), "isn't valid TOML"),
    ],
)
def test_a_bad_file_is_refused(tmp_path: Path, change: tuple[str, str], says: str) -> None:
    old, new = change
    assert old in VALID
    with pytest.raises(ConfigError) as err:
        load(write(tmp_path, VALID.replace(old, new, 1)), ENV)
    assert says in str(err.value)


@pytest.mark.parametrize(
    ("var", "value", "says"),
    [
        ("ENTRA_TENANT_ID", None, "tenant_id names ${ENTRA_TENANT_ID}, which isn't set"),
        ("CONNECT_REF_KEY", "", "ref_key names ${CONNECT_REF_KEY}, which isn't set"),
        ("ENTRA_TENANT_ID", "northwind.onmicrosoft.com", "tenant_id must be a GUID"),
        ("CONNECT_REF_KEY", "not base64url!", "ref_key isn't base64url"),
        (
            "CONNECT_REF_KEY",
            base64.urlsafe_b64encode(bytes(16)).decode(),
            "ref_key must be 32 bytes",
        ),
    ],
)
def test_a_bad_value_is_refused_without_echoing_it(
    tmp_path: Path, var: str, value: str | None, says: str
) -> None:
    env = {k: v for k, v in ENV.items() if k != var}
    if value is not None:
        env[var] = value
    with pytest.raises(ConfigError) as err:
        load(write(tmp_path, VALID), env)
    assert says in str(err.value)
    if value:
        assert value not in str(err.value)


def test_no_config_file_is_refused(tmp_path: Path) -> None:
    with pytest.raises(ConfigError, match="CONNECT_CONFIG isn't set"):
        load_from_env({})
    with pytest.raises(ConfigError, match="can't read the config file"):
        load_from_env({"CONNECT_CONFIG": str(tmp_path / "missing.toml")})
