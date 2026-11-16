"""Connect's config file, read strictly (AURO-76 design.md, "Connect (Python)").

`CONNECT_CONFIG` names a TOML file. A string value may be `${NAME}` to take it
from the environment. Anything unknown, missing or malformed stops Connect at
start-up with a `ConfigError` that names the setting, and never its value, since
values such as `ref_key` are secrets and ids such as the tenant's stay out of
logs.
"""

import base64
import binascii
import os
import re
import tomllib
import uuid
from collections.abc import Mapping
from dataclasses import dataclass, field
from datetime import timedelta
from pathlib import Path
from typing import Literal, cast
from urllib.parse import urlsplit

CONFIG_ENV = "CONNECT_CONFIG"

_ENV_REF = re.compile(r"\$\{([A-Z_][A-Z0-9_]*)\}")
_SCHEDULE = re.compile(r"^([1-9][0-9]*)([smh])$")
_UNITS = {"s": "seconds", "m": "minutes", "h": "hours"}
# The contract's resourceKey pattern (api/typespec/connect.tsp).
_RESOURCE_KEY = re.compile(r"^[a-z0-9][a-z0-9._-]{0,127}$")
_REF_KEY_BYTES = 32
_BASE64URL = re.compile(r"^[A-Za-z0-9_-]+={0,2}$")

type Table = dict[str, object]


class ConfigError(ValueError):
    """The config can't be used. Its message names a setting, never a value."""


@dataclass(frozen=True)
class Credential:
    """How Connect signs in to Entra: a certificate, as a PEM file or as PEM text
    from the environment, or AKS workload identity."""

    kind: Literal["certificate", "workload_identity"]
    path: Path | None = None
    pem: bytes | None = field(default=None, repr=False)


@dataclass(frozen=True)
class Schedules:
    """How often each source runs."""

    labels: timedelta
    interaction_export: timedelta
    audit: timedelta


@dataclass(frozen=True)
class Resource:
    """A SharePoint site, or a host's catch-all, and the registry resource it maps to."""

    site: str
    key: str


@dataclass(frozen=True)
class Config:
    """Connect's settings, all of them checked."""

    vendor: Literal["microsoft"]
    tenant_id: str
    client_id: str
    credential: Credential
    ref_key: bytes = field(repr=False)
    schedules: Schedules
    resources: tuple[Resource, ...]


def load_from_env(environ: Mapping[str, str] | None = None) -> Config:
    """Load the file `CONNECT_CONFIG` names."""
    env = os.environ if environ is None else environ
    path = env.get(CONFIG_ENV, "")
    if not path:
        raise ConfigError(f"{CONFIG_ENV} isn't set, so Connect has no config file")
    return load(Path(path), env)


def load(path: Path, environ: Mapping[str, str] | None = None) -> Config:
    """Read and check the config file at path."""
    env = os.environ if environ is None else environ
    try:
        with path.open("rb") as f:
            raw = tomllib.load(f)
    except OSError as e:
        raise ConfigError(f"{CONFIG_ENV}: can't read the config file ({e.strerror})") from None
    except tomllib.TOMLDecodeError as e:
        raise ConfigError(f"{CONFIG_ENV}: the config file isn't valid TOML: {e}") from None
    return _config(cast(Table, raw), env)


def _config(raw: Table, env: Mapping[str, str]) -> Config:
    top = _Section(raw, "", env)
    top.only("vendor", "tenant_id", "client_id", "credential", "ref_key", "schedules", "resources")
    vendor = top.string("vendor")
    if vendor != "microsoft":
        raise ConfigError("vendor must be microsoft")
    return Config(
        vendor="microsoft",
        tenant_id=top.uuid("tenant_id"),
        client_id=top.uuid("client_id"),
        credential=_credential(top.table("credential")),
        ref_key=_ref_key(top.string("ref_key")),
        schedules=_schedules(top.table("schedules")),
        resources=_resources(top),
    )


def _credential(s: "_Section") -> Credential:
    kind = s.string("kind")
    if kind == "certificate":
        s.only("kind", "path", "pem")
        if s.has("pem"):
            if s.has("path"):
                raise ConfigError("credential has both path and pem, and takes one")
            return Credential(kind="certificate", pem=_pem(s))
        return Credential(kind="certificate", path=Path(s.string("path")))
    if kind == "workload_identity":
        s.only("kind")
        return Credential(kind="workload_identity")
    raise ConfigError("credential.kind must be certificate or workload_identity")


def _pem(s: "_Section") -> bytes:
    """The certificate and its private key, as a deployment's secret store gives
    them: only ever by reference, so the key is never written in the file."""
    if not _ENV_REF.fullmatch(s.raw("pem")):
        raise ConfigError("credential.pem must be one ${NAME}, so the key stays out of the file")
    text = s.string("pem")
    if "PRIVATE KEY-----" not in text or "-----BEGIN CERTIFICATE-----" not in text:
        raise ConfigError("credential.pem must hold a certificate and its private key, as PEM")
    # Both of openssl's encrypted forms. Connect has no passphrase to give, and
    # the credential's own error for one wouldn't name the setting.
    if "ENCRYPTED PRIVATE KEY-----" in text or "Proc-Type: 4,ENCRYPTED" in text:
        raise ConfigError("credential.pem's private key is encrypted, and it must not be")
    return text.encode()


def _ref_key(text: str) -> bytes:
    # urlsafe_b64decode drops characters outside the alphabet, so check first.
    if not _BASE64URL.match(text):
        raise ConfigError("ref_key isn't base64url")
    try:
        key = base64.urlsafe_b64decode(text + "=" * (-len(text) % 4))
    except (binascii.Error, ValueError):
        raise ConfigError("ref_key isn't base64url") from None
    if len(key) != _REF_KEY_BYTES:
        raise ConfigError(f"ref_key must be {_REF_KEY_BYTES} bytes, base64url")
    return key


def _schedules(s: "_Section") -> Schedules:
    s.only("labels", "interaction_export", "audit")
    return Schedules(
        labels=s.duration("labels"),
        interaction_export=s.duration("interaction_export"),
        audit=s.duration("audit"),
    )


def _resources(top: "_Section") -> tuple[Resource, ...]:
    out: list[Resource] = []
    sites: set[str] = set()
    for s in top.tables("resources"):
        s.only("site", "key")
        site, key = s.string("site"), s.string("key")
        parts = urlsplit(site)
        if parts.scheme != "https" or not parts.hostname or parts.query or parts.fragment:
            raise ConfigError(f"{s.name('site')} must be an https URL with no query")
        if not _RESOURCE_KEY.match(key):
            raise ConfigError(f"{s.name('key')} must be a resource key, such as applicant-files")
        if site.lower().rstrip("/") in sites:
            raise ConfigError(f"{s.name('site')} repeats an earlier site")
        sites.add(site.lower().rstrip("/"))
        out.append(Resource(site=site, key=key))
    return tuple(out)


class _Section:
    """One table of the file, read strictly. Errors name the key's dotted path."""

    def __init__(self, raw: Table, prefix: str, env: Mapping[str, str]) -> None:
        self._raw, self._prefix, self._env = raw, prefix, env

    def name(self, key: str) -> str:
        return f"{self._prefix}{key}"

    def only(self, *keys: str) -> None:
        for key in self._raw:
            if key not in keys:
                raise ConfigError(f"{self.name(key)} isn't a setting Connect knows")

    def has(self, key: str) -> bool:
        return key in self._raw

    def raw(self, key: str) -> str:
        """The value as the file has it, before any ${NAME} is filled in."""
        value = self._get(key)
        return value if isinstance(value, str) else ""

    def _get(self, key: str) -> object:
        if key not in self._raw:
            raise ConfigError(f"{self.name(key)} is missing")
        return self._raw[key]

    def string(self, key: str) -> str:
        value = self._get(key)
        if not isinstance(value, str):
            raise ConfigError(f"{self.name(key)} must be a string")
        value = _ENV_REF.sub(lambda m: self._from_env(key, m.group(1)), value)
        if "${" in value:  # such as ${connect_cert_path}, which would load as text
            raise ConfigError(f"{self.name(key)} has a ${{...}} that isn't a NAME in capitals")
        if not value.strip():
            raise ConfigError(f"{self.name(key)} is empty")
        return value

    def _from_env(self, key: str, var: str) -> str:
        value = self._env.get(var, "")
        if not value:
            raise ConfigError(f"{self.name(key)} names ${{{var}}}, which isn't set")
        return value

    def uuid(self, key: str) -> str:
        text = self.string(key)  # its own errors say more than "must be a GUID"
        try:
            return str(uuid.UUID(text))
        except ValueError:
            raise ConfigError(f"{self.name(key)} must be a GUID") from None

    def duration(self, key: str) -> timedelta:
        m = _SCHEDULE.match(self.string(key))
        if not m:
            raise ConfigError(f"{self.name(key)} must be a whole number of s, m or h, such as 5m")
        try:
            return timedelta(**{_UNITS[m.group(2)]: int(m.group(1))})
        except OverflowError:  # such as 99999999999h, too long for a timedelta
            raise ConfigError(
                f"{self.name(key)} must be a whole number of s, m or h, such as 5m"
            ) from None

    def table(self, key: str) -> "_Section":
        value = self._get(key)
        if not isinstance(value, dict):
            raise ConfigError(f"{self.name(key)} must be a table")
        return _Section(cast(Table, value), f"{self.name(key)}.", self._env)

    def tables(self, key: str) -> list["_Section"]:
        value = self._get(key)
        if not isinstance(value, list) or not value:
            raise ConfigError(f"{self.name(key)} must be one or more [[{self.name(key)}]] tables")
        out: list[_Section] = []
        for i, item in enumerate(cast(list[object], value)):
            if not isinstance(item, dict):
                raise ConfigError(f"{self.name(key)}[{i}] must be a table")
            out.append(_Section(cast(Table, item), f"{self.name(key)}[{i}].", self._env))
        return out
