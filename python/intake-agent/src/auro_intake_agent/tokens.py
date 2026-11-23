"""Where the intake agent's token comes from: Keycloak or Entra (AURO-150, design.md).

The token is fetched once per run and held in memory. It's never printed or
logged. A failure raises TokenError with fixed words, never the cause's text,
because azure-identity's errors can quote the tenant and client IDs, and an
HTTP error can quote the request.
"""

import logging
from collections.abc import Callable
from typing import Protocol, cast

import httpx
from azure.identity import CertificateCredential

from auro_intake_agent.mcp import TIMEOUT
from auro_intake_agent.settings import Entra, Keycloak

# The intake agent's Keycloak client (config/keycloak/auro-realm.json).
KEYCLOAK_CLIENT_ID = "intake-agent"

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


def source(settings: Keycloak | Entra, client: httpx.Client) -> TokenSource:
    """The token source settings name."""
    if isinstance(settings, Keycloak):
        return KeycloakToken(settings, client)
    return EntraToken(settings)
