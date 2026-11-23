"""The client's settings, read from the environment only (AURO-150, design.md).

Nothing is typed on the command line, so no ID or secret lands in shell
history. A missing or empty setting, a URL that isn't one or a certificate that
isn't a file stops the client before any request, and the error names the
setting, never a value.
"""

import os
from collections.abc import Mapping
from dataclasses import dataclass, field
from pathlib import Path

import httpx


class SettingError(Exception):
    """A setting is missing or can't be used. Its message names the setting only."""


@dataclass(frozen=True)
class Keycloak:
    """Client credentials for the intake-agent client, on DAE and laptops."""

    token_url: str
    secret: str = field(repr=False)


@dataclass(frozen=True)
class Entra:
    """The intake agent app's certificate, on UAT (AURO-122 task 1.6)."""

    tenant_id: str = field(repr=False)
    client_id: str = field(repr=False)
    certificate: Path = field(repr=False)
    scope: str = field(repr=False)


@dataclass(frozen=True)
class Settings:
    mcp_url: str
    source: Keycloak | Entra


def _required(env: Mapping[str, str], name: str) -> str:
    value = env.get(name, "").strip()
    if not value:
        raise SettingError(f"{name} isn't set.")
    return value


def _url(env: Mapping[str, str], name: str) -> str:
    """A required http or https URL, checked here so a typo never reaches the network code."""
    value = _required(env, name)
    try:
        url = httpx.URL(value)
    except httpx.InvalidURL:
        url = None
    if url is None or url.scheme not in ("http", "https") or not url.host:
        raise SettingError(f"{name} isn't an http or https URL.")
    return value


def load(env: Mapping[str, str] | None = None) -> Settings:
    """The settings in env, os.environ by default."""
    env = os.environ if env is None else env
    mcp_url = _url(env, "AURO_MCP_URL")
    match _required(env, "AURO_TOKEN_SOURCE"):
        case "keycloak":
            source: Keycloak | Entra = Keycloak(
                token_url=_url(env, "KEYCLOAK_TOKEN_URL"),
                secret=_required(env, "KEYCLOAK_INTAKE_AGENT_SECRET"),
            )
        case "entra":
            source = Entra(
                tenant_id=_required(env, "ENTRA_TENANT_ID"),
                client_id=_required(env, "INTAKE_AGENT_CLIENT_ID"),
                certificate=Path(_required(env, "INTAKE_AGENT_CERTIFICATE")).expanduser(),
                scope=_required(env, "AURO_GATEWAY_SCOPE"),
            )
            # Else azure-identity fails to read it, and that's blamed on Entra (Piyal, #382).
            if not source.certificate.is_file():
                raise SettingError("INTAKE_AGENT_CERTIFICATE isn't a file.")
        case _:
            raise SettingError("AURO_TOKEN_SOURCE must be keycloak or entra.")
    return Settings(mcp_url=mcp_url, source=source)
