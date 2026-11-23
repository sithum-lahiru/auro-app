"""The two token sources, and their fixed-word failures (AURO-150)."""

from dataclasses import dataclass
from pathlib import Path
from urllib.parse import parse_qs

import httpx
import pytest

from auro_intake_agent import tokens
from auro_intake_agent.settings import Entra, Keycloak
from auro_intake_agent.tokens import (
    KEYCLOAK_CLIENT_ID,
    Credential,
    EntraToken,
    KeycloakToken,
    TokenError,
    source,
)

TOKEN_URL = "http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token"  # noqa: S105, a URL
KEYCLOAK = Keycloak(token_url=TOKEN_URL, secret="secret-canary-2e8a")  # noqa: S106, a canary
ENTRA = Entra(
    tenant_id="tenant-canary-8a41",
    client_id="client-canary-5b3f",
    certificate=Path("/tmp/cert-canary-9d4e.pem"),  # noqa: S108, never read
    scope="api://gateway-canary/.default",
)
CANARIES = (
    "token-canary-7c1d",
    "secret-canary-2e8a",
    "tenant-canary-8a41",
    "client-canary-5b3f",
    "cert-canary-9d4e",
)


def client(handler: httpx.MockTransport) -> httpx.Client:
    return httpx.Client(transport=handler)


def test_keycloak_sends_client_credentials_for_the_intake_agent() -> None:
    seen: list[httpx.Request] = []

    def handle(request: httpx.Request) -> httpx.Response:
        seen.append(request)
        return httpx.Response(200, json={"access_token": "token-canary-7c1d"})

    assert KeycloakToken(KEYCLOAK, client(httpx.MockTransport(handle))).token() == (
        "token-canary-7c1d"
    )
    [request] = seen
    assert str(request.url) == TOKEN_URL
    assert request.extensions["timeout"] == dict.fromkeys(
        ("connect", "read", "write", "pool"), 30.0
    )
    assert parse_qs(request.content.decode()) == {
        "grant_type": ["client_credentials"],
        "client_id": [KEYCLOAK_CLIENT_ID],
        "client_secret": ["secret-canary-2e8a"],
    }


@pytest.mark.parametrize(
    "reply",
    [
        httpx.Response(401, json={"error": "unauthorized_client", "detail": "secret-canary-2e8a"}),
        httpx.Response(200, json={}),
        httpx.Response(200, json={"access_token": ""}),
        httpx.Response(200, text="not json"),
        httpx.Response(200, json=["token-canary-7c1d"]),
    ],
)
def test_a_keycloak_failure_is_fixed_words(reply: httpx.Response) -> None:
    keycloak = KeycloakToken(KEYCLOAK, client(httpx.MockTransport(lambda _: reply)))
    with pytest.raises(TokenError) as e:
        keycloak.token()
    assert str(e.value) == "Keycloak didn't issue a token."
    assert e.value.__cause__ is None


def refuse(request: httpx.Request) -> httpx.Response:
    raise httpx.ConnectError("secret-canary-2e8a", request=request)


# Unreachable, and a malformed URL: httpx's InvalidURL isn't an HTTPError (#382).
@pytest.mark.parametrize("url", [TOKEN_URL, "http://127.0.0.1:80a/token"])
def test_an_unreachable_or_malformed_keycloak_is_fixed_words(url: str) -> None:
    keycloak = Keycloak(token_url=url, secret="secret-canary-2e8a")  # noqa: S106
    with pytest.raises(TokenError) as e:
        KeycloakToken(keycloak, client(httpx.MockTransport(refuse))).token()
    assert str(e.value) == "Keycloak didn't issue a token."
    assert e.value.__cause__ is None
    assert e.value.__context__ is None


@dataclass
class Issued:
    token: str


class FakeCertificate:
    def __init__(self, fail: Exception | None = None) -> None:
        self.made: list[tuple[str, str, str]] = []
        self.scopes: list[tuple[str, ...]] = []
        self.fail = fail

    def __call__(self, tenant_id: str, client_id: str, certificate_path: str) -> Credential:
        self.made.append((tenant_id, client_id, certificate_path))
        return self

    def get_token(self, *scopes: str) -> Issued:
        self.scopes.append(scopes)
        if self.fail is not None:
            raise self.fail
        return Issued("token-canary-7c1d")


def test_entra_uses_the_certificate_for_the_gateways_scope() -> None:
    fake = FakeCertificate()
    assert EntraToken(ENTRA, fake).token() == "token-canary-7c1d"
    assert fake.made == [
        ("tenant-canary-8a41", "client-canary-5b3f", str(Path("/tmp/cert-canary-9d4e.pem")))  # noqa: S108
    ]
    assert fake.scopes == [("api://gateway-canary/.default",)]


def test_an_entra_failure_is_fixed_words_and_drops_the_cause() -> None:
    # azure-identity's errors can quote the tenant, the app and the path.
    fake = FakeCertificate(fail=RuntimeError(" ".join(CANARIES)))
    with pytest.raises(TokenError) as e:
        EntraToken(ENTRA, fake).token()
    assert str(e.value) == "Entra didn't issue a token."
    assert e.value.__cause__ is None
    assert e.value.__suppress_context__


def test_source_picks_by_settings() -> None:
    with httpx.Client() as c:
        assert isinstance(source(KEYCLOAK, c), KeycloakToken)
        assert isinstance(source(ENTRA, c), EntraToken)


def test_entras_requests_time_out_after_30_seconds(monkeypatch: pytest.MonkeyPatch) -> None:
    made: list[dict[str, object]] = []

    def record(*_: str, **kw: object) -> None:
        made.append(kw)

    monkeypatch.setattr(tokens, "CertificateCredential", record)
    tokens._certificate("t", "c", "p")  # pyright: ignore[reportPrivateUsage]
    assert made == [{"certificate_path": "p", "connection_timeout": 30.0, "read_timeout": 30.0}]
