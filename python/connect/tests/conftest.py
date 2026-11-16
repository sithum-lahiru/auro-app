"""Fixtures shared by Connect's tests. Every value is fictional: Northwind is the demo client."""

import base64
from collections.abc import Callable
from datetime import UTC, datetime, timedelta
from pathlib import Path

import pytest
from azure.core.credentials import AccessToken
from azure.core.exceptions import ClientAuthenticationError
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import rsa
from cryptography.x509.oid import NameOID

from auro_connect.config import Config, load
from auro_connect.microsoft.mapping import COPILOT
from auro_models.generated import ConnectInteraction, ConnectItem

EXAMPLE = Path(__file__).resolve().parents[3] / "config" / "connect" / "connect.example.toml"


@pytest.fixture
def example_env() -> dict[str, str]:
    """The environment a laptop gives Connect to load the repo's example config."""
    return {
        "CONNECT_CONFIG": str(EXAMPLE),
        "ENTRA_TENANT_ID": "5eed0000-0000-4000-8000-0000000000a1",
        "CONNECT_CLIENT_ID": "5eed0000-0000-4000-8000-0000000000a2",
        "CONNECT_REF_KEY": base64.urlsafe_b64encode(bytes(range(32))).decode().rstrip("="),
        "CONNECT_CERT_PATH": "/run/secrets/nw-connect.pem",
    }


@pytest.fixture(scope="session")
def a_certificate() -> str:
    """A self-signed certificate and its key as PEM, made here so no key is in the repo."""
    return _certificate(serialization.NoEncryption())


@pytest.fixture
def an_encrypted_certificate() -> str:
    """The same, with the key encrypted, as `openssl req` makes it without `-noenc`."""
    return _certificate(serialization.BestAvailableEncryption(b"nw-passphrase"))


def _certificate(encryption: serialization.KeySerializationEncryption) -> str:
    key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "nw-connect")])
    now = datetime.now(UTC)
    cert = (
        x509.CertificateBuilder()
        .subject_name(name)
        .issuer_name(name)
        .public_key(key.public_key())
        .serial_number(x509.random_serial_number())
        .not_valid_before(now)
        .not_valid_after(now + timedelta(days=1))
        .sign(key, hashes.SHA256())
    )
    pem = key.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        encryption,
    )
    return (pem + cert.public_bytes(serialization.Encoding.PEM)).decode()


@pytest.fixture
def example_config(example_env: dict[str, str]) -> Config:
    """The repo's example config, as a laptop would load it."""
    return load(EXAMPLE, example_env)


@pytest.fixture
def an_interaction() -> Callable[[int], ConnectInteraction]:
    """Makes the nth of a run's interactions, as mapping.py would hand it over."""

    def make(n: int) -> ConnectInteraction:
        return ConnectInteraction(
            threadRef="nw-thread",
            messageRef=f"nw-message-{n}",
            occurredAt=datetime(2026, 11, 13, 9, tzinfo=UTC),
            agent=COPILOT,
            person=None,
            items=[
                ConnectItem(
                    ref="a" * 64, resourceKey="applicant-files", labelAtRead=None, labelAtCheck=None
                )
            ],
            appClass=None,
        )

    return make


class FakeCredential:
    """Connect's credential, as Graph's tests see it: a token, no sign-in."""

    async def get_token(self, *scopes: str, **kwargs: object) -> AccessToken:
        return AccessToken("nw-token", 4102444800)

    async def close(self) -> None:
        return None

    async def __aenter__(self) -> "FakeCredential":
        return self

    async def __aexit__(self, *args: object) -> None:
        return None


@pytest.fixture
def credential() -> FakeCredential:
    return FakeCredential()


class RefusedCredential(FakeCredential):
    """A credential Entra refuses, with the kind of text AADSTS gives."""

    async def get_token(self, *scopes: str, **kwargs: object) -> AccessToken:
        raise ClientAuthenticationError(
            "AADSTS700016: Application with identifier 'nw-app-id' was not found"
            " in the directory 'nw-tenant-id'."
        )


@pytest.fixture
def refused_credential() -> RefusedCredential:
    return RefusedCredential()
