"""Where the intake agent's token comes from: Keycloak or Entra (AURO-150, design.md).

The token is fetched once per run and held in memory. It's never printed or
logged. A failure raises TokenError with fixed words, never the cause's text,
because azure-identity's errors can quote the tenant and client IDs, and an
HTTP error can quote the request.

Acting for a person (AURO-20, ADR-035), the token is that person's, from a
sign-in to the intake agent's own client: the device grant on Keycloak, and a
browser sign-in on Entra. The only sign-in values said are the prompt's.
"""

import logging
import time
from collections.abc import Callable
from typing import Protocol, cast

import httpx
from azure.identity import CertificateCredential, InteractiveBrowserCredential

from auro_intake_agent.mcp import TIMEOUT
from auro_intake_agent.settings import Entra, Keycloak, Settings

# The intake agent's Keycloak client (config/keycloak/auro-realm.json).
KEYCLOAK_CLIENT_ID = "intake-agent"

DEVICE_GRANT = "urn:ietf:params:oauth:grant-type:device_code"  # RFC 8628
UNFINISHED = "The sign-in for a person didn't finish."
SIGN_IN_TIMEOUT = 120  # seconds, for Entra's browser sign-in (design.md decision 5)
# The longest the device grant polls with the intake agent's secret, whatever the IdP's
# expires_in says (#561, H2). Keycloak's own lifespan is 600 seconds.
DEVICE_CODE_LIMIT = 900  # seconds

Say = Callable[[str], None]  # writes one line to standard error

# azure-identity logs a refused sign-in at WARNING, naming the app and tenant, which
# reaches the screen with no logging set up, and azure-core logs Entra's URLs at INFO
# (#382, S1). msal logs the client ID and the tenant's token URL at DEBUG (Piyal, #382).
# Copied from connect's quiet_http_loggers, so it isn't a dependency.
_QUIET = {
    "azure.identity": logging.ERROR,
    "azure.identity._internal.get_token_mixin": logging.ERROR,
    "azure.core.pipeline.policies.http_logging_policy": logging.WARNING,
    "msal": logging.WARNING,
}


class _AtLeast(logging.Filter):
    def __init__(self, level: int) -> None:
        super().__init__()
        self.level = level

    def filter(self, record: logging.LogRecord) -> bool:
        return record.levelno >= self.level


def quiet_azure_identity() -> None:
    """Keep azure-identity's sign-in failures, and the IDs in them, out of every log."""
    for name, level in _QUIET.items():
        logger = logging.getLogger(name)
        logger.setLevel(level)
        if not any(isinstance(f, _AtLeast) for f in logger.filters):
            logger.addFilter(_AtLeast(level))


class TokenError(Exception):
    """No token was issued. Its message is fixed words, with no ID or secret."""


class TokenSource(Protocol):
    def token(self) -> str:
        """A bearer token for the gateway."""
        ...


class AccessToken(Protocol):
    @property
    def token(self) -> str: ...


class Credential(Protocol):
    def get_token(self, *scopes: str) -> AccessToken: ...


class KeycloakToken:
    """Client credentials for the intake-agent client."""

    def __init__(self, settings: Keycloak, client: httpx.Client) -> None:
        self._settings = settings
        self._client = client

    def token(self) -> str:
        try:
            r = self._client.post(
                self._settings.token_url,
                data={
                    "grant_type": "client_credentials",
                    "client_id": KEYCLOAK_CLIENT_ID,
                    "client_secret": self._settings.secret,
                },
                timeout=TIMEOUT,
            )
            body: object = r.json() if r.status_code == 200 else None
        except (httpx.HTTPError, httpx.InvalidURL, ValueError):
            # InvalidURL isn't an HTTPError in httpx 0.28: a typo in the URL.
            body = None
        token: object = None
        if isinstance(body, dict):
            token = cast("dict[str, object]", body).get("access_token")
        if not isinstance(token, str) or not token:
            raise TokenError("Keycloak didn't issue a token.")
        return token


def _certificate(tenant_id: str, client_id: str, certificate_path: str) -> Credential:
    # azure-core's defaults are 300 s each, and design.md gives every request 30 s.
    return CertificateCredential(
        tenant_id,
        client_id,
        certificate_path=certificate_path,
        connection_timeout=TIMEOUT,
        read_timeout=TIMEOUT,
    )


class EntraToken:
    """The intake agent app's certificate, for the gateway app's scope."""

    def __init__(
        self,
        settings: Entra,
        credential: Callable[[str, str, str], Credential] = _certificate,
    ) -> None:
        self._settings = settings
        self._credential = credential

    def token(self) -> str:
        quiet_azure_identity()
        s = self._settings
        try:
            token = self._credential(s.tenant_id, s.client_id, str(s.certificate)).get_token(
                s.scope
            )
        except Exception:
            # The cause can name the tenant, the app or the certificate's path.
            raise TokenError("Entra didn't issue a token.") from None
        return token.token


def _form(client: httpx.Client, url: str, data: dict[str, str]) -> dict[str, object]:
    """POST a form, and return the JSON object that answers it, or {} if there isn't one."""
    try:
        body: object = client.post(url, data=data, timeout=TIMEOUT).json()
    except (httpx.HTTPError, httpx.InvalidURL, ValueError):
        return {}
    return cast("dict[str, object]", body) if isinstance(body, dict) else {}


def _seconds(value: object) -> int | None:
    # bool is an int in Python, and never a number of seconds.
    return value if isinstance(value, int) and not isinstance(value, bool) and value >= 0 else None


class KeycloakPersonToken:
    """The device grant as the intake-agent client, for whoever signs in (RFC 8628)."""

    def __init__(
        self,
        settings: Keycloak,
        client: httpx.Client,
        say: Say,
        sleep: Callable[[float], None] = time.sleep,
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        self._settings = settings
        self._client = client
        self._say = say
        self._sleep = sleep
        self._clock = clock

    def token(self) -> str:
        s = self._settings
        if not s.device_url:
            raise TokenError(UNFINISHED)
        auth = {"client_id": KEYCLOAK_CLIENT_ID, "client_secret": s.secret}
        device = _form(self._client, s.device_url, auth)
        code, user_code, url = (
            device.get(k) for k in ("device_code", "user_code", "verification_uri")
        )
        expires_in = _seconds(device.get("expires_in"))
        interval = _seconds(device.get("interval", 5))  # RFC 8628's default
        if not (
            isinstance(code, str)
            and isinstance(user_code, str)
            and isinstance(url, str)
            and code
            and user_code
            and url
            and expires_in
            and interval is not None
        ):
            raise TokenError(UNFINISHED)
        # Not verification_uri_complete, which holds the code too, so it would be said twice.
        self._say(f"To act for a person, sign in at {url} with the code {user_code}.")
        deadline = self._clock() + min(expires_in, DEVICE_CODE_LIMIT)
        # At least a second between polls, whatever the IdP says, so the secret is never
        # sent back to back. And never a wait past the deadline, which also bounds any
        # interval, however long.
        interval = max(interval, 1)
        while True:
            self._sleep(min(interval, max(deadline - self._clock(), 0)))
            if self._clock() >= deadline:
                raise TokenError(UNFINISHED)
            body = _form(
                self._client, s.token_url, {**auth, "grant_type": DEVICE_GRANT, "device_code": code}
            )
            token = body.get("access_token")
            if isinstance(token, str) and token:
                return token
            match body.get("error"):
                case "authorization_pending":
                    pass
                case "slow_down":
                    interval += 5  # RFC 8628 section 3.5
                case _:  # access_denied, expired_token, or anything else
                    raise TokenError(UNFINISHED)


def _browser(tenant_id: str, client_id: str) -> Credential:
    # azure-identity can't see a closed window, so it waits for the redirect until the
    # timeout, 300 s by default, which looks like a freeze on stage. Its redirect is
    # http://localhost on a free port, as the app registers it (deploy/entra/README.md).
    # timeout bounds only that wait. Its requests to Entra get the 30 s every other
    # request has, and no retries, which would each wait that long again (#546, S1).
    return InteractiveBrowserCredential(
        tenant_id=tenant_id,
        client_id=client_id,
        timeout=SIGN_IN_TIMEOUT,
        connection_timeout=TIMEOUT,
        read_timeout=TIMEOUT,
        retry_total=0,
    )


class EntraPersonToken:
    """A browser sign-in to the intake agent app, with PKCE and a http://localhost redirect."""

    def __init__(
        self,
        settings: Entra,
        say: Say,
        credential: Callable[[str, str], Credential] = _browser,
    ) -> None:
        self._settings = settings
        self._say = say
        self._credential = credential

    def token(self) -> str:
        quiet_azure_identity()
        s = self._settings
        self._say(
            "To act for a person, sign in in the browser window that just opened. "
            "This waits up to 2 minutes."
        )
        try:
            return self._credential(s.tenant_id, s.client_id).get_token(s.scope).token
        except Exception:
            # No browser to open, no sign-in in time, or a refusal, whose text names the app.
            raise TokenError(UNFINISHED) from None


def source(settings: Settings, client: httpx.Client, say: Say) -> TokenSource:
    """The token source settings name: the agent's own, or a person's sign-in."""
    s = settings.source
    if isinstance(s, Keycloak):
        return (
            KeycloakPersonToken(s, client, say) if settings.for_person else KeycloakToken(s, client)
        )
    return EntraPersonToken(s, say) if settings.for_person else EntraToken(s)
