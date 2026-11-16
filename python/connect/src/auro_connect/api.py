"""Connect's calls to the Auro API: its five run operations, with the service token.

AURO-76 design.md, "Contract" and "The service token". Bodies are built from
the generated models, so Connect sends what the contract says. The token goes
out as `Authorization: Bearer`, so `AURO_API_URL` must be `https://`, except on
loopback, where a laptop's registry is plain HTTP. A failed call raises
`ApiError` with the status and the Problem's `type`. For a refused batch it
also has the interaction's index and the field's name, and never the rest of
Auro's sentence. A body the contract refuses, such as an empty catalogue or a
fail code outside its pattern, is never sent: pydantic's `ValidationError`
raises before any call, and the loop gives such a run a code of its own.
"""

import email.utils
import ipaddress
import os
import re
import time
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import cast
from urllib.parse import urlsplit

import httpx

from auro_models.generated import (
    ConnectInteraction,
    ConnectInteractionBatch,
    ConnectLabel,
    ConnectLabelBatch,
    ConnectRun,
    ConnectRunCreate,
    ConnectRunFail,
    ConnectRunSucceed,
    ConnectSourceKind,
)

URL_ENV = "AURO_API_URL"
TOKEN_ENV = "AURO_API_TOKEN"  # noqa: S105, the variable's name, not a token
PREFIX = "/api/v1"
# A batch is up to 100 Decide calls. They take 5 s together on a laptop (the
# plan's limit), so a minute means Auro has stopped answering.
TIMEOUT = httpx.Timeout(60.0, connect=10.0)
type _Body = (
    ConnectRunCreate
    | ConnectLabelBatch
    | ConnectInteractionBatch
    | ConnectRunSucceed
    | ConnectRunFail
)
_TYPE = re.compile(r"^[a-z][a-z0-9-]{0,63}$")
# Auro's detail for a batch Decide would refuse, "Interaction 3: <field> <rule>.",
# written by putInteractions in internal/api/connect.go. Change the two together:
# if the wording moves, index and field quietly become None.
_DETAIL = re.compile(r"^Interaction (\d{1,3}): ([A-Za-z0-9_.\[\]]{1,128})(?:\s|$)")


class ApiConfigError(ValueError):
    """Connect can't call Auro as it's set up. Its message names a variable, never a value."""


class ApiError(Exception):
    """A call to Auro that failed: which operation, the status, and the Problem's
    type. Status 0 is a call that got no answer."""

    def __init__(
        self,
        operation: str,
        status: int,
        problem: str,
        *,
        index: int | None = None,
        field: str | None = None,
        retry_after: float | None = None,
    ) -> None:
        self.operation, self.status, self.problem = operation, status, problem
        self.index, self.field, self.retry_after = index, field, retry_after
        super().__init__(f"Auro answered {status} {problem} to {operation}")


@dataclass(frozen=True)
class Run:
    """An open run: its id, and where the source's last successful run got to."""

    id: str
    cursor: str | None


def check_url(url: str) -> str:
    """url without a trailing slash, if the token may be sent to it."""
    if not _plain(url):  # urlsplit drops some of these, and httpx would encode the rest
        raise ApiConfigError(f"{URL_ENV} has a space or a character that isn't plain ASCII")
    try:
        parts = urlsplit(url)
        host, _port = parts.hostname, parts.port
    except ValueError:  # reading a port that isn't a number raises
        raise ApiConfigError(f"{URL_ENV} isn't a URL") from None
    if not host or parts.username or parts.password or parts.query or parts.fragment:
        raise ApiConfigError(f"{URL_ENV} must be a URL with a host and no login or query")
    if parts.scheme == "https" or (parts.scheme == "http" and _loopback(host)):
        return url.rstrip("/")
    raise ApiConfigError(f"{URL_ENV} must be https://, or http:// on loopback only")


def _plain(text: str) -> bool:
    """Whether text is printable ASCII with no space, as a URL or a token must be."""
    return text.isascii() and text.isprintable() and " " not in text


def _loopback(host: str) -> bool:
    if host == "localhost":
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False


class Auro:
    """The Auro API's Connect operations, as Connect's principal."""

    def __init__(
        self, url: str, token: str, *, transport: httpx.AsyncBaseTransport | None = None
    ) -> None:
        if not token:
            raise ApiConfigError(f"{TOKEN_ENV} isn't set, so Auro would refuse Connect")
        if not _plain(token):  # such as a newline read from a file, which no header can carry
            raise ApiConfigError(f"{TOKEN_ENV} has a space or a character that isn't plain ASCII")
        base = check_url(url)
        # httpx follows no redirect, so the token goes only to the URL checked here.
        # It reads proxy settings from the environment, and a proxy would be sent
        # a loopback call whole, in plain HTTP, token included. So only an
        # https:// URL, which a proxy can only tunnel, reads the environment.
        self._http = httpx.AsyncClient(
            base_url=base + PREFIX,
            headers={"Authorization": f"Bearer {token}"},
            transport=transport,
            timeout=TIMEOUT,
            trust_env=urlsplit(base).scheme == "https",
        )

    @classmethod
    def from_env(cls, environ: Mapping[str, str] | None = None) -> "Auro":
        env = os.environ if environ is None else environ
        if not env.get(URL_ENV):
            raise ApiConfigError(f"{URL_ENV} isn't set, so Connect has no Auro to send to")
        return cls(env[URL_ENV], env.get(TOKEN_ENV, ""))

    async def aclose(self) -> None:
        await self._http.aclose()

    async def open_run(self, vendor: str, kind: ConnectSourceKind, account_ref: str) -> Run:
        """Open a run. A 409 `run-in-progress` raises, as any other refusal does."""
        body = ConnectRunCreate(vendor=vendor, kind=kind, accountRef=account_ref)
        resp = await self._call("create", "POST", "/connect-runs", body)
        try:
            run = ConnectRun.model_validate_json(resp.content).model_dump(mode="json")
        except ValueError:  # pydantic's, whose text quotes what Auro sent
            run = None
        if run is None:
            raise ApiError("create", resp.status_code, "not-a-run")
        return Run(id=str(run["id"]), cursor=cast(str | None, run.get("cursor")))

    async def put_labels(self, run_id: str, labels: Sequence[ConnectLabel]) -> None:
        body = ConnectLabelBatch(labels=list(labels))
        await self._call("labels", "PUT", f"/connect-runs/{run_id}/labels", body)

    async def put_interactions(
        self, run_id: str, interactions: Sequence[ConnectInteraction]
    ) -> None:
        body = ConnectInteractionBatch(interactions=list(interactions))
        await self._call("interactions", "PUT", f"/connect-runs/{run_id}/interactions", body)

    async def succeed(self, run_id: str, cursor: str | None, records_read: int) -> None:
        """Close the run. No cursor leaves the source's cursor as it was."""
        body = ConnectRunSucceed(cursorAfter=cursor, recordsRead=records_read)
        await self._call("succeed", "POST", f"/connect-runs/{run_id}/succeed", body)

    async def fail(self, run_id: str, code: str, records_read: int) -> None:
        body = ConnectRunFail(code=code, recordsRead=records_read)
        await self._call("fail", "POST", f"/connect-runs/{run_id}/fail", body)

    async def _call(self, operation: str, method: str, path: str, body: _Body) -> httpx.Response:
        """The 2xx answer. A field that's None is left out, since the contract has
        no nulls. Errors are raised outside the except block, so none carries
        httpx's own."""
        sent = body.model_dump(mode="json", exclude_none=True)
        try:
            resp = await self._http.request(method, path, json=sent)
        except httpx.RequestError:
            resp = None
        if resp is None:
            raise ApiError(operation, 0, "no-answer")
        if 200 <= resp.status_code < 300:
            return resp
        raise _error(operation, resp)


def _error(operation: str, resp: httpx.Response) -> ApiError:
    """The answer's Problem as an ApiError, keeping only what's safe to log."""
    try:
        value = resp.json()
    except ValueError:
        value = None
    problem = cast(dict[str, object], value) if isinstance(value, dict) else {}
    kind, detail = problem.get("type"), problem.get("detail")
    found = _DETAIL.match(detail) if isinstance(detail, str) else None
    return ApiError(
        operation,
        resp.status_code,
        kind if isinstance(kind, str) and _TYPE.match(kind) else "no-type",
        index=int(found.group(1)) if found else None,
        field=found.group(2) if found else None,
        retry_after=_retry_after(resp),
    )


def _retry_after(resp: httpx.Response) -> float | None:
    """Retry-After in seconds, given as a number or a date, or None without one.
    The registry never sets it, so it's a proxy's, on a 502 or 503 of its own.
    Its value has no bound, and the loop caps it."""
    header = resp.headers.get("Retry-After", "").strip()
    if header.isdigit():
        return float(header)
    try:
        return max(0.0, email.utils.parsedate_to_datetime(header).timestamp() - time.time())
    except (TypeError, ValueError):
        return None
