"""The four commands, each beat's expectation, and what the presenter sees (AURO-150, 2.1)."""

import base64
import json
from collections.abc import Callable
from functools import partial
from pathlib import Path
from types import SimpleNamespace

import httpx
import pytest
from azure.core.exceptions import ClientAuthenticationError
from azure.identity import CredentialUnavailableError

from auro_intake_agent import tokens
from auro_intake_agent.cli import BAD_APPROVAL_ID, LEFTOVER, RETRY_NOW, main, run
from auro_intake_agent.mcp import APPROVAL_HEADER, TOKEN_REFUSED
from auro_intake_agent.tokens import UNFINISHED

Captured = Callable[[str], httpx.Response]

MCP_URL = "http://127.0.0.1:4002/mcp"
TOKEN_URL = "http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token"  # noqa: S105, a URL
DEVICE_URL = "http://127.0.0.1:8081/realms/auro/protocol/openid-connect/auth/device"
VERIFY_URL = "http://127.0.0.1:8081/realms/auro/device"
PERSON = "person-canary-6e0b"
# Keycloak's defaults. no_waits fakes the sleeps, and test_tokens.py checks the waits.
DEVICE = {
    "device_code": "device-canary-3a7f",
    "user_code": "WDJB-MJHT",
    "verification_uri": VERIFY_URL,
    "interval": 5,
    "expires_in": 600,
}
PROMPT = f"To act for a person, sign in at {VERIFY_URL} with the code WDJB-MJHT."
TOKEN = "token-canary-7c1d"  # noqa: S105, a canary
SECRET = "secret-canary-2e8a"  # noqa: S105, a canary
APPROVAL = "00000000-0000-0000-0000-000000000150"
KEYCLOAK = {
    "AURO_MCP_URL": MCP_URL,
    "AURO_TOKEN_SOURCE": "keycloak",
    "KEYCLOAK_TOKEN_URL": TOKEN_URL,
    "KEYCLOAK_INTAKE_AGENT_SECRET": SECRET,
}
ENTRA = {
    "AURO_MCP_URL": MCP_URL,
    "AURO_TOKEN_SOURCE": "entra",
    "ENTRA_TENANT_ID": "tenant-canary-8a41",
    "INTAKE_AGENT_CLIENT_ID": "client-canary-5b3f",
    "INTAKE_AGENT_CERTIFICATE": "/tmp/cert-canary-9d4e.pem",  # noqa: S108, never there
    "AURO_GATEWAY_SCOPE": "api://gateway-canary/.default",
}
CANARIES = (TOKEN, SECRET, "tenant-canary-8a41", "client-canary-5b3f", "cert-canary-9d4e")
# An approval ID's shape, so retry sends it (approval-canary-3f6a wasn't, #395).
APPROVAL_CANARY = "3f6aca7a-0000-4000-8000-00000ca7a3f6"


@pytest.fixture(autouse=True)
def no_waits(monkeypatch: pytest.MonkeyPatch) -> None:
    """The device grant sleeps between polls. test_tokens.py checks how long, with a fake clock."""
    monkeypatch.setattr(
        tokens, "KeycloakPersonToken", partial(tokens.KeycloakPersonToken, sleep=lambda _: None)
    )


class World:
    """Keycloak's endpoints and the gateway's /mcp, answering the call with one reply.

    The device endpoint answers DEVICE, and a device-grant poll gets person.
    """

    def __init__(
        self,
        captured: Captured,
        call: httpx.Response,
        person: dict[str, str] | None = None,
    ) -> None:
        self.replies = {
            "initialize": captured("01-initialize.http"),
            "notifications/initialized": captured("02-notifications-initialized.http"),
            "tools/call": call,
        }
        self.person = person or {"access_token": PERSON}
        self.seen: list[httpx.Request] = []

    def __call__(self, request: httpx.Request) -> httpx.Response:
        self.seen.append(request)
        if str(request.url) == DEVICE_URL:
            return httpx.Response(200, json=DEVICE)
        if str(request.url) == TOKEN_URL and b"device_code" in request.content:
            return httpx.Response(200 if "access_token" in self.person else 400, json=self.person)
        if str(request.url) == TOKEN_URL:
            return httpx.Response(200, json={"access_token": TOKEN})
        return self.replies[json.loads(request.content)["method"]]

    def gateway(self) -> list[httpx.Request]:
        return [r for r in self.seen if str(r.url) == MCP_URL]

    def calls(self) -> list[httpx.Request]:
        return [r for r in self.seen if str(r.url) != TOKEN_URL and b'"tools/call"' in r.content]

    def transport(self) -> httpx.MockTransport:
        return httpx.MockTransport(self)


def refused(text: str) -> httpx.Response:
    result = {"content": [{"type": "text", "text": text}], "isError": True}
    return httpx.Response(200, json={"jsonrpc": "2.0", "id": 2, "result": result})


SEARCH = "Case A-1042: Rent supplement application from a Northwind tenant. Status: open."


def test_each_beat_as_the_script_has_it(captured: Captured) -> None:
    assert run(
        "search", KEYCLOAK, World(captured, captured("03-search-allowed.http")).transport()
    ) == (
        0,
        SEARCH,
    )
    code, words = run(
        "send", KEYCLOAK, World(captured, captured("04-send-denied.http")).transport()
    )
    assert code == 1
    assert words.startswith("Auro refused this call: Blocked by case-files-stay-in-the-agency")
    code, words = run(
        "update", KEYCLOAK, World(captured, captured("05-update-pending.http")).transport()
    )
    assert code == 1
    assert words.count("Approval ID:") == 1
    assert "case-updates-need-approval" in words
    assert words.endswith(RETRY_NOW)
    assert "Jordan" not in words
    world = World(captured, captured("03-search-allowed.http"))
    assert run("retry", KEYCLOAK, world.transport())[0] == 0
    assert json.loads(world.calls()[0].content)["params"]["name"] == "update_case"


@pytest.mark.parametrize("beat", ["search", "send", "update", "retry"])
def test_no_rules_is_unexpected_on_every_beat(beat: str, captured: Captured) -> None:
    code, words = run(
        beat, KEYCLOAK, World(captured, captured("06-no-rules-search.http")).transport()
    )
    assert code == 2
    assert words.startswith("Expected ")
    assert words.endswith("got: refused: Auro blocked this call.")
    assert "Auro refused this call" not in words


@pytest.mark.parametrize(
    ("beat", "reply", "expected"),
    [
        (
            "search",
            "Blocked by no-reads in northwind-access: no.",
            "Expected allowed, got: refused",
        ),
        (
            "send",
            "Blocked by another-rule in northwind-access: no.",
            "Expected refused under case-files-stay-in-the-agency, got: refused",
        ),
        ("retry", "The approval token isn't valid.", "Expected allowed, got: refused"),
        (
            "update",
            "Blocked by case-updates-need-approval in northwind-access: no.",
            "Expected pending under case-updates-need-approval, got: refused",
        ),
    ],
)
def test_other_unexpected_outcomes(
    beat: str, reply: str, expected: str, captured: Captured
) -> None:
    code, words = run(beat, KEYCLOAK, World(captured, refused(reply)).transport())
    assert code == 2
    assert words.startswith(expected)


def test_update_let_through_by_a_leftover_approval(captured: Captured) -> None:
    code, words = run(
        "update", KEYCLOAK, World(captured, captured("03-search-allowed.http")).transport()
    )
    assert code == 2
    assert words.startswith(LEFTOVER)
    assert "Run `update` again" in words


def test_retry_that_stays_pending(captured: Captured) -> None:
    code, words = run(
        "retry", KEYCLOAK, World(captured, captured("05-update-pending.http")).transport()
    )
    assert code == 2
    assert words.count("case-updates-need-approval") == 1
    assert f"Approval {APPROVAL} isn't approved yet" in words
    assert f"set AURO_APPROVAL_ID to {APPROVAL}" in words
    assert "Don't set it before the approval is approved" in words
    assert "a new request has gone to the Finance lead" in words


def test_only_retry_sends_the_approval_id(captured: Captured) -> None:
    sent: list[str | None] = []
    for beat, env in [
        ("update", {**KEYCLOAK, "AURO_APPROVAL_ID": APPROVAL}),
        ("retry", KEYCLOAK),
        ("retry", {**KEYCLOAK, "AURO_APPROVAL_ID": APPROVAL}),
        ("retry", {**KEYCLOAK, "AURO_APPROVAL_ID": f" {APPROVAL}\n"}),  # as pasted
        ("retry", {**KEYCLOAK, "AURO_APPROVAL_ID": " "}),  # blank: no header at all
        # Upper case too: the Authorizer's uuid.Parse ignores case (approvals/retries.go:36).
        ("retry", {**KEYCLOAK, "AURO_APPROVAL_ID": APPROVAL_CANARY.upper()}),
    ]:
        world = World(captured, captured("05-update-pending.http"))
        run(beat, env, world.transport())
        sent.append(world.calls()[0].headers.get(APPROVAL_HEADER))
    assert sent == [None, None, APPROVAL, APPROVAL, None, APPROVAL_CANARY.upper()]


@pytest.mark.parametrize(
    "pasted",
    [
        f"{APPROVAL}\u200b",  # a zero-width space, from a chat message
        f"“{APPROVAL}”",  # curly quotes, from a document
        f"{APPROVAL[:8]}\n{APPROVAL[8:]}",
        APPROVAL[:-1],
        APPROVAL[:8] + APPROVAL[13:],  # a middle group missing (Piyal, #395)
        "approval-canary-3f6a",
    ],
)
def test_a_malformed_approval_id_never_reaches_the_gateway(pasted: str, captured: Captured) -> None:
    world = World(captured, captured("03-search-allowed.http"))
    code, words = run("retry", {**KEYCLOAK, "AURO_APPROVAL_ID": pasted}, world.transport())
    assert (code, words) == (2, BAD_APPROVAL_ID)
    assert world.seen == []  # no token request either: every local check comes first


@pytest.mark.parametrize("beat", ["update", "retry"])
def test_an_approval_id_on_the_command_line_is_refused(beat: str, captured: Captured) -> None:
    world = World(captured, captured("03-search-allowed.http"))
    with pytest.raises(SystemExit) as e:
        main([beat, APPROVAL], world.transport())
    assert e.value.code == 2
    assert world.seen == []


def test_update_ignores_the_approval_id(captured: Captured) -> None:
    world = World(captured, captured("05-update-pending.http"))
    assert run("update", {**KEYCLOAK, "AURO_APPROVAL_ID": "x"}, world.transport())[0] == 1


def test_a_missing_setting_sends_nothing(captured: Captured) -> None:
    world = World(captured, captured("03-search-allowed.http"))
    code, words = run("search", {**ENTRA, "INTAKE_AGENT_CLIENT_ID": ""}, world.transport())
    assert (code, words) == (2, "INTAKE_AGENT_CLIENT_ID isn't set.")
    assert world.seen == []


@pytest.mark.parametrize(
    ("env", "named"),
    [
        (
            {**KEYCLOAK, "AURO_ACT_FOR": "person", "KEYCLOAK_DEVICE_URL": ""},
            "KEYCLOAK_DEVICE_URL isn't set.",
        ),
        (
            {**ENTRA, "AURO_ACT_FOR": "person", "AURO_GATEWAY_PERSON_SCOPE": ""},
            "AURO_GATEWAY_PERSON_SCOPE isn't set.",
        ),
        ({**KEYCLOAK, "AURO_ACT_FOR": "maya.chen"}, "AURO_ACT_FOR must be unset or person."),
    ],
)
def test_a_missing_setting_for_a_person_sends_nothing(
    env: dict[str, str], named: str, captured: Captured
) -> None:
    world = World(captured, captured("03-search-allowed.http"))
    assert run("search", env, world.transport()) == (2, named)
    assert world.seen == []


@pytest.mark.parametrize("act_for", [None, ""])
def test_acting_alone_is_unchanged(
    act_for: str | None,
    captured: Captured,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    monkeypatch.delenv("AURO_ACT_FOR", raising=False)
    env = {**KEYCLOAK, "KEYCLOAK_DEVICE_URL": DEVICE_URL}
    if act_for is not None:
        env["AURO_ACT_FOR"] = act_for
    for name, value in env.items():
        monkeypatch.setenv(name, value)
    world = World(captured, captured("03-search-allowed.http"))
    assert main(["search"], world.transport()) == 0
    tokens = [r for r in world.seen if str(r.url) == TOKEN_URL]
    assert len(tokens) == 1
    assert b"grant_type=client_credentials" in tokens[0].content
    assert not [r for r in world.seen if str(r.url) == DEVICE_URL]
    out, err = capsys.readouterr()
    assert (out, err) == (f"{SEARCH}\n", "")  # no sign-in prompt


def test_a_refused_token_and_a_failing_token_endpoint(captured: Captured) -> None:
    world = World(captured, httpx.Response(401))
    assert run("search", KEYCLOAK, world.transport()) == (2, TOKEN_REFUSED)

    def no_token(request: httpx.Request) -> httpx.Response:
        return httpx.Response(401, json={"error": "unauthorized_client", "detail": SECRET})

    assert run("search", KEYCLOAK, httpx.MockTransport(no_token)) == (
        2,
        "Keycloak didn't issue a token.",
    )


@pytest.mark.parametrize(
    ("beat", "reply", "code"),
    [
        ("search", "03-search-allowed.http", 0),
        ("send", "04-send-denied.http", 1),
        ("update", "05-update-pending.http", 1),
        ("retry", "03-search-allowed.http", 0),
        ("retry", "05-update-pending.http", 2),
    ],
)
def test_nothing_identifying_reaches_the_screen_or_logs(
    beat: str,
    reply: str,
    code: int,
    captured: Captured,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    caplog: pytest.LogCaptureFixture,
    tmp_path: Path,
) -> None:
    caplog.set_level("DEBUG")
    for name, value in {**KEYCLOAK, "AURO_APPROVAL_ID": APPROVAL_CANARY}.items():
        monkeypatch.setenv(name, value)
    world = World(captured, captured(reply))
    assert main([beat], world.transport()) == code
    if beat == "retry":  # sent, so this covers the header and not the shape check
        assert world.calls()[0].headers[APPROVAL_HEADER] == APPROVAL_CANARY
    # Entra, failing inside azure-identity: the certificate is there but isn't one.
    certificate = tmp_path / "cert-canary-9d4e.pem"
    certificate.write_text("not a certificate")
    for name, value in {**ENTRA, "INTAKE_AGENT_CERTIFICATE": str(certificate)}.items():
        monkeypatch.setenv(name, value)
    assert main([beat], World(captured, captured(reply)).transport()) == 2
    out, err = capsys.readouterr()
    shown = out + err + caplog.text
    assert not [c for c in (*CANARIES, APPROVAL_CANARY) if c in shown]
    assert "Entra didn't issue a token." in err


def test_words_go_to_stdout_and_failures_to_stderr(
    captured: Captured, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    for name, value in KEYCLOAK.items():
        monkeypatch.setenv(name, value)
    main(["send"], World(captured, captured("04-send-denied.http")).transport())
    out, err = capsys.readouterr()
    assert out.startswith("Auro refused this call:") and err == ""
    main(["search"], World(captured, captured("06-no-rules-search.http")).transport())
    out, err = capsys.readouterr()
    assert out == "" and err.startswith("Expected allowed")


# Acting for a person (AURO-20): each scenario runs search through the whole client.
KEYCLOAK_PERSON = {**KEYCLOAK, "AURO_ACT_FOR": "person", "KEYCLOAK_DEVICE_URL": DEVICE_URL}
PERSON_SCOPE = "api://gateway-canary/Gateway.CallForUser"
# No AURO_GATEWAY_SCOPE, and a certificate path that isn't there: neither is read.
ENTRA_PERSON = {
    **{k: v for k, v in ENTRA.items() if k != "AURO_GATEWAY_SCOPE"},
    "AURO_ACT_FOR": "person",
    "AURO_GATEWAY_PERSON_SCOPE": PERSON_SCOPE,
}
BROWSER = (
    "To act for a person, sign in in the browser window that just opened. "
    "This waits up to 2 minutes."
)


class Issued:
    token = PERSON


class Browser:
    """Stands in for InteractiveBrowserCredential, and records what was on stderr when asked."""

    def __init__(self, capsys: pytest.CaptureFixture[str], fail: Exception | None = None) -> None:
        self.capsys = capsys
        self.fail = fail
        self.made: list[dict[str, object]] = []
        self.asked: list[tuple[tuple[str, ...], str]] = []

    def __call__(self, **kw: object) -> "Browser":
        self.made.append(kw)
        return self

    def get_token(self, *scopes: str) -> Issued:
        self.asked.append((scopes, self.capsys.readouterr().err))
        if self.fail is not None:
            raise self.fail
        return Issued()


def never(*_: object, **__: object) -> None:
    raise AssertionError("the certificate was used")


def test_search_for_a_person_on_keycloak(
    captured: Captured, capsys: pytest.CaptureFixture[str]
) -> None:
    world = World(captured, captured("03-search-allowed.http"))
    assert run("search", KEYCLOAK_PERSON, world.transport()) == (0, SEARCH)
    assert [r.headers["authorization"] for r in world.gateway()] == [f"Bearer {PERSON}"] * 3
    assert b"client_credentials" not in b"".join(r.content for r in world.seen)
    assert capsys.readouterr().err == (f"{PROMPT}\n")


def test_search_for_a_person_on_entra(
    captured: Captured, capsys: pytest.CaptureFixture[str], monkeypatch: pytest.MonkeyPatch
) -> None:
    browser = Browser(capsys)
    monkeypatch.setattr(tokens, "InteractiveBrowserCredential", browser)
    monkeypatch.setattr(tokens, "CertificateCredential", never)
    world = World(captured, captured("03-search-allowed.http"))
    assert run("search", ENTRA_PERSON, world.transport()) == (0, SEARCH)
    assert browser.made == [
        {
            "tenant_id": "tenant-canary-8a41",
            "client_id": "client-canary-5b3f",
            "timeout": 120,
            "connection_timeout": 30.0,
            "read_timeout": 30.0,
            "retry_total": 0,
        }
    ]
    assert browser.asked == [((PERSON_SCOPE,), f"{BROWSER}\n")]
    assert world.calls()[0].headers["authorization"] == f"Bearer {PERSON}"


@pytest.mark.parametrize("error", ["expired_token", "access_denied"])
def test_no_one_finishes_the_keycloak_sign_in(error: str, captured: Captured) -> None:
    world = World(captured, captured("03-search-allowed.http"), {"error": error})
    assert run("search", KEYCLOAK_PERSON, world.transport()) == (2, UNFINISHED)
    assert world.gateway() == []


@pytest.mark.parametrize(
    "fail",
    [
        CredentialUnavailableError(message="Failed to open a browser"),
        ClientAuthenticationError(
            message="Timed out after waiting 120 seconds for the user to authenticate"
        ),
    ],
)
def test_no_browser_to_sign_in_with(
    fail: Exception,
    captured: Captured,
    capsys: pytest.CaptureFixture[str],
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(tokens, "InteractiveBrowserCredential", Browser(capsys, fail))
    world = World(captured, captured("03-search-allowed.http"))
    assert run("search", ENTRA_PERSON, world.transport()) == (2, UNFINISHED)
    assert world.gateway() == []


# What a person's token carries, so a leak of the token or of its decoded claims shows up.
CLAIMS = {"sub": "subject-canary-1f9a", "oid": "subject-canary-1f9a", "name": "Name Canary"}
PERSON_JWT = ".".join(
    (PERSON, base64.urlsafe_b64encode(json.dumps(CLAIMS).encode()).decode(), "signature")
)
PERSON_CANARIES = (
    *CANARIES,
    "device-canary-3a7f",
    PERSON,
    "subject-canary-1f9a",
    "Name Canary",
)


class SignedIn:
    """InteractiveBrowserCredential, once the person has signed in."""

    def __call__(self, **_: object) -> "SignedIn":
        return self

    def get_token(self, *_: str) -> SimpleNamespace:
        return SimpleNamespace(token=PERSON_JWT)


@pytest.mark.parametrize("idp", ["keycloak", "entra"])
@pytest.mark.parametrize(
    ("beat", "reply", "code"),
    [
        ("search", "03-search-allowed.http", 0),
        ("send", "04-send-denied.http", 1),
        ("update", "05-update-pending.http", 1),
        ("retry", "03-search-allowed.http", 0),
    ],
)
def test_canaries_when_acting_for_a_person(
    idp: str,
    beat: str,
    reply: str,
    code: int,
    captured: Captured,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    caplog: pytest.LogCaptureFixture,
) -> None:
    caplog.set_level("DEBUG")
    monkeypatch.delenv("AURO_APPROVAL_ID", raising=False)
    for name, value in (KEYCLOAK_PERSON if idp == "keycloak" else ENTRA_PERSON).items():
        monkeypatch.setenv(name, value)
    monkeypatch.setattr(tokens, "InteractiveBrowserCredential", SignedIn())
    world = World(captured, captured(reply), {"access_token": PERSON_JWT})
    assert main([beat], world.transport()) == code
    assert world.calls()[0].headers["authorization"] == f"Bearer {PERSON_JWT}"
    out, err = capsys.readouterr()
    # The prompt alone, once, on standard error, and the sign-in values nowhere else.
    assert err == f"{PROMPT if idp == 'keycloak' else BROWSER}\n"
    assert not [v for v in (VERIFY_URL, "WDJB-MJHT") if v in out + caplog.text]
    assert not [c for c in PERSON_CANARIES if c in out + err + caplog.text]
