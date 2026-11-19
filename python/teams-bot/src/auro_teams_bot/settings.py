"""The bot's settings, read strictly (AURO-29 design.md, "Configuration" and "The package").

Both readers take a mapping such as `os.environ`, and never the environment
itself, so a test says exactly what the bot sees. An empty value counts as
unset, because the Coolify files pass `${NAME:-}` for a value nobody set. A
value with white space at either end, or a control character anywhere, is
refused and never trimmed: it's a paste mistake, and whoever made it should
hear which setting to fix. A `SettingsError` names a setting and never a value:
three of these are secrets.
"""

import re
from collections.abc import Mapping
from dataclasses import dataclass, field
from urllib.parse import urlsplit

TENANT_ENV = "ENTRA_TENANT_ID"
CLIENT_ID_ENV = "TEAMS_BOT_CLIENT_ID"
CLIENT_SECRET_ENV = "TEAMS_BOT_CLIENT_SECRET"  # noqa: S105, the variable's name, not a secret
NOTIFY_HASH_ENV = "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256"
INTERNAL_API_ENV = "AURO_INTERNAL_API_URL"
BOT_TOKEN_ENV = "AURO_TEAMS_BOT_TOKEN"  # noqa: S105, a name

# The bot's own five. With none of them set it serves /healthz only, whatever
# ENTRA_TENANT_ID holds, because UAT's compose file always sets that one for the
# registry.
OWN = (CLIENT_ID_ENV, CLIENT_SECRET_ENV, NOTIFY_HASH_ENV, INTERNAL_API_ENV, BOT_TOKEN_ENV)

_SHA256_HEX = re.compile(r"^[0-9a-fA-F]{64}$")


class SettingsError(ValueError):
    """A setting is missing or malformed. `setting` and the message name it, never its value."""

    def __init__(self, setting: str, problem: str) -> None:
        self.setting = setting
        super().__init__(f"{setting} {problem}")


@dataclass(frozen=True)
class Settings:
    """The configured bot's six values. The three secrets stay out of its repr."""

    tenant_id: str
    client_id: str
    client_secret: str = field(repr=False)
    notify_token_sha256: str = field(repr=False)  # lower-case hex
    internal_api_url: str  # no trailing slash
    bot_token: str = field(repr=False)

    @classmethod
    def from_env(cls, env: Mapping[str, str]) -> "Settings | None":
        """`None` for the unconfigured bot, the settings when all six are valid, and
        otherwise a `SettingsError` for the first that's missing or malformed."""
        if not any(env.get(name) for name in OWN):
            return None
        # In "Configuration"'s order, so the error is for the first one that's wrong.
        return cls(
            tenant_id=_required(env, TENANT_ENV),
            client_id=_required(env, CLIENT_ID_ENV),
            client_secret=_required(env, CLIENT_SECRET_ENV),
            notify_token_sha256=_sha256_hex(NOTIFY_HASH_ENV, _required(env, NOTIFY_HASH_ENV)),
            internal_api_url=_base_url(INTERNAL_API_ENV, _required(env, INTERNAL_API_ENV)),
            bot_token=_required(env, BOT_TOKEN_ENV),
        )


@dataclass(frozen=True)
class Listen:
    """Where the bot listens. Read apart from `Settings`, because the unconfigured
    bot still serves /healthz on both ports."""

    host: str
    port: int  # public: Teams, through the proxy
    internal_port: int  # private: the registry

    @classmethod
    def from_env(cls, env: Mapping[str, str]) -> "Listen":
        port = _port(env, "PORT", 3978)
        internal_port = _port(env, "INTERNAL_PORT", 8080)
        if internal_port == port:
            raise SettingsError("INTERNAL_PORT", "must differ from PORT")
        host = _clean("HOST", env.get("HOST") or "127.0.0.1")
        return cls(host=host, port=port, internal_port=internal_port)


def _required(env: Mapping[str, str], name: str) -> str:
    value = env.get(name)
    if not value:
        raise SettingsError(name, "is not set")
    return _clean(name, value)


def _clean(name: str, value: str) -> str:
    """Refuse a value a paste mangled. It would pass here and fail every call that uses it.

    Every value is ASCII by nature, so a smart quote or an en dash from rich text is refused too.
    """
    if value != value.strip() or not value.isprintable() or not value.isascii():
        raise SettingsError(
            name, "has white space at an end, a control character, or one that isn't ASCII"
        )
    return value


def _sha256_hex(name: str, value: str) -> str:
    if not _SHA256_HEX.fullmatch(value):
        raise SettingsError(name, "must be a SHA-256 in hex, 64 characters")
    return value.lower()


def _base_url(name: str, value: str) -> str:
    """An http(s) URL with a host and nothing else: no credentials, query or fragment."""
    try:
        parts = urlsplit(value)
        usable = (
            # urlsplit tidies its input before parsing, so these are checked on the
            # string that's kept: no white space, and no `?` or `#` even with nothing after.
            not any(c.isspace() or c in "?#" for c in value)
            and parts.scheme in ("http", "https")
            and bool(parts.hostname)
            and parts.port != 0  # reading .port also refuses one that isn't a number
            and not (parts.username or parts.password or parts.query or parts.fragment)
        )
    except ValueError:
        usable = False
    if not usable:
        raise SettingsError(name, "must be an http or https URL with no credentials or query")
    return value.rstrip("/")


def _port(env: Mapping[str, str], name: str, default: int) -> int:
    value = env.get(name)
    if not value:
        return default
    if not value.isascii() or not value.isdigit() or not 1 <= int(value) <= 65535:
        raise SettingsError(name, "must be a port from 1 to 65535")
    return int(value)
