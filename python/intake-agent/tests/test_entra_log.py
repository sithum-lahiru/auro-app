"""A refused Entra sign-in leaves no ID in the logs or on stderr (AURO-150, #382 S1).

The real credential runs, with its requests to Entra replaced: nothing leaves."""

import datetime
import logging
from pathlib import Path
from typing import Any, ClassVar, NoReturn

import pytest
from azure.core.exceptions import ClientAuthenticationError
from azure.identity import CertificateCredential
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import rsa
from cryptography.x509.oid import NameOID

from auro_intake_agent.settings import Entra
from auro_intake_agent.tokens import EntraToken, TokenError, quiet_azure_identity

TENANT = "tenant-canary-8a41"
CLIENT = "client-canary-5b3f"


class Refused(CertificateCredential):
    """Entra's answer when the app isn't in the tenant (AADSTS700016), with no request."""

    called: ClassVar[list[str]] = []

    def _acquire_token_silently(self, *scopes: str, **kwargs: Any) -> None:
        self.called.append("silently")
        return None  # no cached token, and no discovery request to Entra

    def _request_token(self, *scopes: str, **kwargs: Any) -> NoReturn:
        self.called.append("request")
        raise ClientAuthenticationError(
            f"AADSTS700016: Application with identifier '{CLIENT}' was not found "
            f"in the directory '{TENANT}'."
        )


def entra(tmp_path: Path) -> Entra:
    key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "intake-agent-test")])
    now = datetime.datetime.now(datetime.UTC)
    cert = (
        x509.CertificateBuilder(name, name, key.public_key(), x509.random_serial_number())
        .not_valid_before(now)
        .not_valid_after(now + datetime.timedelta(days=1))
        .sign(key, hashes.SHA256())
    )
    path = tmp_path / "cert.pem"
    path.write_bytes(
        key.private_bytes(
            serialization.Encoding.PEM,
            serialization.PrivateFormat.PKCS8,
            serialization.NoEncryption(),
        )
        + cert.public_bytes(serialization.Encoding.PEM)
    )
    return Entra(tenant_id=TENANT, client_id=CLIENT, certificate=path, scope="api://g/.default")


def refused_sign_in(tmp_path: Path) -> None:
    Refused.called.clear()
    with pytest.raises(TokenError) as e:
        EntraToken(entra(tmp_path), Refused).token()
    assert str(e.value) == "Entra didn't issue a token."
    # Both are private: if a bump renames one, the real one asks Entra (Thahsan, #382).
    assert Refused.called == ["silently", "request"]


def test_a_refused_sign_in_logs_no_id(tmp_path: Path, caplog: pytest.LogCaptureFixture) -> None:
    caplog.set_level(logging.DEBUG)
    refused_sign_in(tmp_path)
    assert not [c for c in (TENANT, CLIENT) if c in caplog.text]


def test_a_refused_sign_in_prints_no_id_with_no_logging_set_up(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    # With no handlers, as in the CLI, logging.lastResort writes WARNING to stderr.
    root = logging.getLogger()
    saved = root.handlers[:]
    root.handlers.clear()
    try:
        refused_sign_in(tmp_path)
    finally:
        root.handlers[:] = saved
    err = capsys.readouterr().err
    assert not [c for c in (TENANT, CLIENT) if c in err]


# Written out, not read from _QUIET, so deleting an entry fails a case (Piyal, #382, S1).
@pytest.mark.parametrize(
    ("name", "lowest"),
    [
        ("azure.identity", logging.ERROR),
        ("azure.identity._internal.get_token_mixin", logging.ERROR),
        ("azure.core.pipeline.policies.http_logging_policy", logging.WARNING),
        ("msal", logging.WARNING),
    ],
)
def test_a_later_set_level_cant_undo_the_quieting(
    name: str, lowest: int, caplog: pytest.LogCaptureFixture
) -> None:
    quiet_azure_identity()
    caplog.set_level(logging.DEBUG, logger=name)  # as a later logging setup would
    caplog.set_level(logging.DEBUG)
    logging.getLogger(name).log(lowest - 10, TENANT)
    logging.getLogger(name).log(lowest, "this level still shows")
    assert TENANT not in caplog.text
    assert "this level still shows" in caplog.text


# A logger's filter doesn't see its children's records, so only its level quiets them.
@pytest.mark.parametrize(
    ("name", "lowest"),
    [
        ("azure.identity._credentials.certificate", logging.ERROR),
        ("msal.token_cache", logging.WARNING),
    ],
)
def test_the_quieting_covers_child_loggers(
    name: str, lowest: int, caplog: pytest.LogCaptureFixture
) -> None:
    quiet_azure_identity()
    caplog.set_level(logging.DEBUG)
    logging.getLogger(name).log(lowest - 10, TENANT)
    logging.getLogger(name).log(lowest, "this level still shows")
    assert TENANT not in caplog.text
    assert "this level still shows" in caplog.text
