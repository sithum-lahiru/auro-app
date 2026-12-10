"""The two token sources, and their fixed-word failures (AURO-150)."""

from dataclasses import dataclass
from itertools import pairwise
from pathlib import Path
from urllib.parse import parse_qs

import httpx
import pytest
from azure.core.exceptions import ClientAuthenticationError
from azure.identity import CredentialUnavailableError

from auro_intake_agent import tokens
from auro_intake_agent.settings import Entra, Keycloak, Settings
from auro_intake_agent.tokens import (
    DEVICE_GRANT,
    KEYCLOAK_CLIENT_ID,
    UNFINISHED,
    Credential,
    EntraPersonToken,
    EntraToken,
    KeycloakPersonToken,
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


@pytest.mark.parametrize(
    ("idp", "alone", "person"),
    [(KEYCLOAK, KeycloakToken, KeycloakPersonToken), (ENTRA, EntraToken, EntraPersonToken)],
)
def test_source_picks_by_settings(idp: Keycloak | Entra, alone: type, person: type) -> None:
    said: list[str] = []
    with httpx.Client() as c:
        assert isinstance(source(Settings("http://gateway.test/mcp", idp), c, said.append), alone)
        settings = Settings("http://gateway.test/mcp", idp, for_person=True)
        assert isinstance(source(settings, c, said.append), person)
    assert said == []


def test_entras_requests_time_out_after_30_seconds(monkeypatch: pytest.MonkeyPatch) -> None:
    made: list[dict[str, object]] = []

    def record(*_: str, **kw: object) -> None:
        made.append(kw)

    monkeypatch.setattr(tokens, "CertificateCredential", record)
    tokens._certificate("t", "c", "p")  # pyright: ignore[reportPrivateUsage]
    assert made == [{"certificate_path": "p", "connection_timeout": 30.0, "read_timeout": 30.0}]


# Acting for a person (AURO-20): Keycloak's device grant, with a clock that only sleeping
# moves, so the waits are checked as asked for and take no real time.

DEVICE_URL = "http://127.0.0.1:8081/realms/auro/protocol/openid-connect/auth/device"
VERIFY_URL = "http://127.0.0.1:8081/realms/auro/device"
PERSON = "person-canary-6e0b"
KEYCLOAK_PERSON = Keycloak(token_url=TOKEN_URL, secret="secret-canary-2e8a", device_url=DEVICE_URL)  # noqa: S106
DEVICE = {
    "device_code": "device-canary-3a7f",
    "user_code": "WDJB-MJHT",
    "verification_uri": VERIFY_URL,
    "interval": 1,
    "expires_in": 600,
}
PENDING: dict[str, object] = {"error": "authorization_pending"}
PROMPT = f"To act for a person, sign in at {VERIFY_URL} with the code WDJB-MJHT."


class Clock:
    def __init__(self) -> None:
        self.now = 0.0

    def sleep(self, seconds: float) -> None:
        self.now += seconds

    def __call__(self) -> float:
        return self.now


class DeviceKeycloak:
    """Keycloak's device and token endpoints. Polls get the answers in turn, the last repeating."""

    def __init__(
        self, clock: Clock, polls: list[dict[str, object]], device: object = DEVICE
    ) -> None:
        self.clock = clock
        self.polls = polls
        self.device = device
        self.seen: list[tuple[float, str, dict[str, list[str]]]] = []

    def __call__(self, request: httpx.Request) -> httpx.Response:
        self.seen.append((self.clock(), str(request.url), parse_qs(request.content.decode())))
        if str(request.url) == DEVICE_URL:
            return httpx.Response(200, json=self.device)
        answer = self.polls.pop(0) if len(self.polls) > 1 else self.polls[0]
        return httpx.Response(200 if "access_token" in answer else 400, json=answer)

    def sign_in(self) -> tuple[str, list[str]]:
        said: list[str] = []
        c = client(httpx.MockTransport(self))
        token = KeycloakPersonToken(KEYCLOAK_PERSON, c, said.append, self.clock.sleep, self.clock)
        try:
            return token.token(), said
        except TokenError as e:
            assert e.__cause__ is None
            return str(e), said


AUTH = {"client_id": [KEYCLOAK_CLIENT_ID], "client_secret": ["secret-canary-2e8a"]}
POLL = {**AUTH, "grant_type": [DEVICE_GRANT], "device_code": ["device-canary-3a7f"]}


def test_keycloaks_device_grant() -> None:
    keycloak = DeviceKeycloak(Clock(), [PENDING, {"access_token": PERSON}])
    assert keycloak.sign_in() == (PERSON, [PROMPT])
    assert [(url, form) for _, url, form in keycloak.seen] == [
        (DEVICE_URL, AUTH),
        (TOKEN_URL, POLL),  # never client credentials
        (TOKEN_URL, POLL),
    ]
    times = [at for at, _, _ in keycloak.seen]
    assert all(later - earlier >= 1 for earlier, later in pairwise(times))


def test_the_idp_asks_the_client_to_slow_down() -> None:
    keycloak = DeviceKeycloak(Clock(), [{"error": "slow_down"}, {"access_token": PERSON}])
    assert keycloak.sign_in()[0] == PERSON
    first, second = (at for at, url, _ in keycloak.seen if url == TOKEN_URL)
    assert second - first >= 6  # the interval plus 5 (RFC 8628 section 3.5)


def test_no_interval_means_5_seconds() -> None:
    device = {k: v for k, v in DEVICE.items() if k != "interval"}
    keycloak = DeviceKeycloak(Clock(), [{"access_token": PERSON}], device)
    assert keycloak.sign_in()[0] == PERSON
    assert keycloak.seen[1][0] == 5


@pytest.mark.parametrize(
    "answer",
    [{"error": "expired_token"}, {"error": "access_denied"}, {"error": "invalid_client"}, {}],
)
def test_no_one_finishes_the_sign_in(answer: dict[str, object]) -> None:
    keycloak = DeviceKeycloak(Clock(), [answer])
    assert keycloak.sign_in() == (UNFINISHED, [PROMPT])
    assert len(keycloak.seen) == 2  # the device request and one poll


def test_polling_stops_once_the_code_expires() -> None:
    keycloak = DeviceKeycloak(Clock(), [PENDING], {**DEVICE, "expires_in": 3})
    assert keycloak.sign_in() == (UNFINISHED, [PROMPT])
    polls = [at for at, url, _ in keycloak.seen if url == TOKEN_URL]
    assert polls == [1, 2]
    assert keycloak.clock.now == 3


def test_an_interval_of_0_still_waits_a_second() -> None:
    keycloak = DeviceKeycloak(
        Clock(), [PENDING, {"access_token": PERSON}], {**DEVICE, "interval": 0}
    )
    assert keycloak.sign_in()[0] == PERSON
    assert [at for at, url, _ in keycloak.seen if url == TOKEN_URL] == [1, 2]


def test_no_wait_runs_past_the_codes_expiry() -> None:
    # Slowed down to 10 and then 15 seconds, with 5 left: it waits 5, not 15, and stops.
    device = {**DEVICE, "interval": 5, "expires_in": 20}
    keycloak = DeviceKeycloak(Clock(), [{"error": "slow_down"}], device)
    assert keycloak.sign_in() == (UNFINISHED, [PROMPT])
    assert [at for at, url, _ in keycloak.seen if url == TOKEN_URL] == [5, 15]
    assert keycloak.clock.now == 20


@pytest.mark.parametrize(("interval", "polls"), [(300, [300, 600]), (86_400, [])])
def test_polling_stops_after_15_minutes_whatever_the_idp_says(
    interval: int, polls: list[int]
) -> None:
    # A day to sign in, polled every 5 minutes or once a day: either way it stops at 15.
    device = {**DEVICE, "interval": interval, "expires_in": 86_400}
    keycloak = DeviceKeycloak(Clock(), [PENDING], device)
    assert keycloak.sign_in() == (UNFINISHED, [PROMPT])
    assert [at for at, url, _ in keycloak.seen if url == TOKEN_URL] == polls
    assert keycloak.clock.now == 900


@pytest.mark.parametrize(
    "device",
    [
        {"error": "unauthorized_client"},
        {k: v for k, v in DEVICE.items() if k != "verification_uri"},
        {**DEVICE, "user_code": ""},
        {**DEVICE, "device_code": 42},
        {**DEVICE, "expires_in": 0},
        {**DEVICE, "expires_in": "600"},
        {**DEVICE, "interval": True},
        {**DEVICE, "interval": -1},
        ["not", "an", "object"],
    ],
)
def test_a_device_answer_that_cant_be_used_says_nothing(device: object) -> None:
    keycloak = DeviceKeycloak(Clock(), [{"access_token": PERSON}], device)
    assert keycloak.sign_in() == (UNFINISHED, [])
    assert len(keycloak.seen) == 1


def test_an_unreachable_device_endpoint_is_fixed_words() -> None:
    said: list[str] = []
    token = KeycloakPersonToken(KEYCLOAK_PERSON, client(httpx.MockTransport(refuse)), said.append)
    with pytest.raises(TokenError) as e:
        token.token()
    assert (str(e.value), said) == (UNFINISHED, [])
    assert e.value.__context__ is None


# Entra's browser sign-in, with a fake in place of InteractiveBrowserCredential.

PERSON_SCOPE = "api://gateway-canary/Gateway.CallForUser"
ENTRA_PERSON = Entra(
    tenant_id="tenant-canary-8a41",
    client_id="client-canary-5b3f",
    certificate=None,
    scope=PERSON_SCOPE,
)
BROWSER = (
    "To act for a person, sign in in the browser window that just opened. "
    "This waits up to 2 minutes."
)


class FakeBrowser:
    def __init__(self, said: list[str], fail: Exception | None = None) -> None:
        self.said = said
        self.fail = fail
        self.made: list[tuple[str, str]] = []
        self.asked: list[
            tuple[tuple[str, ...], list[str]]
        ] = []  # the scopes, and what was said by then

    def __call__(self, tenant_id: str, client_id: str) -> Credential:
        self.made.append((tenant_id, client_id))
        return self

    def get_token(self, *scopes: str) -> Issued:
        self.asked.append((scopes, list(self.said)))
        if self.fail is not None:
            raise self.fail
        return Issued(PERSON)


def test_entras_browser_sign_in() -> None:
    said: list[str] = []
    browser = FakeBrowser(said)
    assert EntraPersonToken(ENTRA_PERSON, said.append, browser).token() == PERSON
    assert browser.made == [("tenant-canary-8a41", "client-canary-5b3f")]
    assert browser.asked == [((PERSON_SCOPE,), [BROWSER])]  # the line comes first
    assert said == [BROWSER]


def test_the_browser_waits_2_minutes(monkeypatch: pytest.MonkeyPatch) -> None:
    made: list[dict[str, object]] = []

    def record(**kw: object) -> None:
        made.append(kw)

    monkeypatch.setattr(tokens, "InteractiveBrowserCredential", record)
    tokens._browser("t", "c")  # pyright: ignore[reportPrivateUsage]
    assert made == [
        {
            "tenant_id": "t",
            "client_id": "c",
            "timeout": 120,
            "connection_timeout": 30.0,
            "read_timeout": 30.0,
            "retry_total": 0,
        }
    ]


# The real credential, so a setting azure-identity ignored would show (#546, S1).
def test_the_browsers_requests_to_entra_time_out_after_30_seconds() -> None:
    credential = tokens._browser("tenant", "client")  # pyright: ignore[reportPrivateUsage]
    pipeline = credential._client._pipeline  # type: ignore[attr-defined]  # pyright: ignore
    config = pipeline._transport.connection_config  # pyright: ignore
    assert (config.timeout, config.read_timeout) == (30.0, 30.0)  # pyright: ignore
    retries = [p for p in pipeline._impl_policies if type(p).__name__ == "RetryPolicy"]  # pyright: ignore
    assert [p.total_retries for p in retries] == [0]  # pyright: ignore


# azure-identity's own words for both, with canaries standing in for what Entra might add.
@pytest.mark.parametrize(
    "fail",
    [
        CredentialUnavailableError(message="Failed to open a browser"),
        ClientAuthenticationError(
            message="Timed out after waiting 120 seconds for the user to authenticate"
        ),
        ClientAuthenticationError(message=" ".join(CANARIES)),
    ],
)
def test_no_browser_to_sign_in_with(fail: Exception) -> None:
    said: list[str] = []
    with pytest.raises(TokenError) as e:
        EntraPersonToken(ENTRA_PERSON, said.append, FakeBrowser(said, fail)).token()
    assert str(e.value) == UNFINISHED
    assert e.value.__cause__ is None
    assert e.value.__suppress_context__
