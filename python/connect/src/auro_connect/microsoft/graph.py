"""Connect's calls to Microsoft Graph: the token, retries, and errors with no message.

AURO-76 design.md, "Observability". A Graph URL can hold a file's URL in
base64url, as a share id, and Graph's error messages can quote it, so nothing
here logs a request, and a failed call raises `MicrosoftError` with Graph's
status and error code only. httpx logs every request's URL at INFO, so
`quiet_http_loggers` drops everything below WARNING from it, whatever level it's
set to later. azure-identity logs a failed sign-in at WARNING with Microsoft's
AADSTS text, which can name the tenant and the app, so its lines below ERROR go
too; the run's fail code already says the sign-in failed.
"""

import asyncio
import email.utils
import logging
import time
from collections.abc import AsyncIterator, Awaitable, Callable, Mapping
from typing import cast
from urllib.parse import urlsplit

import httpx
from azure.core.credentials_async import AsyncTokenCredential
from azure.core.exceptions import AzureError, ClientAuthenticationError

GRAPH = "https://graph.microsoft.com/v1.0"
SCOPE = "https://graph.microsoft.com/.default"
MANAGEMENT = "https://manage.office.com/api/v1.0/{tenant}/activity/feed"
MANAGEMENT_SCOPE = "https://manage.office.com/.default"
MAX_ATTEMPTS = 4  # one call and up to three retries
MAX_WAIT = 60.0  # seconds, whatever Retry-After asks for
_RETRY = frozenset({429, 500, 502, 503, 504})
# Each logger, and the lowest level it may log at. azure-identity's two
# get_token_mixin modules are named because a parent's filter doesn't reach them.
_QUIET = {
    "httpx": logging.WARNING,
    "httpcore": logging.WARNING,
    "azure.core.pipeline.policies.http_logging_policy": logging.WARNING,
    "azure.identity": logging.ERROR,
    "azure.identity._internal.get_token_mixin": logging.ERROR,
    "azure.identity.aio._internal.get_token_mixin": logging.ERROR,
}

type Json = dict[str, object]


class _AtLeast(logging.Filter):
    def __init__(self, level: int) -> None:
        super().__init__()
        self.level = level

    def filter(self, record: logging.LogRecord) -> bool:
        return record.levelno >= self.level


def quiet_http_loggers() -> None:
    """Keep request URLs and sign-in details out of the log, even if someone
    later sets these loggers to DEBUG."""
    for name, level in _QUIET.items():
        logger = logging.getLogger(name)
        logger.setLevel(level)
        if not any(isinstance(f, _AtLeast) for f in logger.filters):
            logger.addFilter(_AtLeast(level))


_CODES = {
    401: "microsoft_unauthorized",
    403: "microsoft_forbidden",
    404: "microsoft_not_found",
    429: "microsoft_throttled",
}


def fail_code(status: int) -> str:
    """The run's fail code for a Graph status. 401 has its own, so repeated 401s
    stand out from a one-off; 0 is a call that never got an answer."""
    if status in _CODES:
        return _CODES[status]
    return "microsoft_unavailable" if status == 0 or status >= 500 else "microsoft_error"


class MicrosoftError(Exception):
    """A Graph call that failed, by its status and Graph's error code. It never
    holds Graph's message or the request's URL."""

    def __init__(self, status: int, graph_code: str) -> None:
        self.status, self.graph_code, self.code = status, graph_code, fail_code(status)
        super().__init__(f"{self.code}: Graph answered {status} {graph_code}")


class Graph:
    """Microsoft Graph v1.0, signed in with Connect's credential."""

    def __init__(
        self,
        credential: AsyncTokenCredential,
        *,
        transport: httpx.AsyncBaseTransport | None = None,
        sleep: Callable[[float], Awaitable[None]] = asyncio.sleep,
        base: str = GRAPH,
        scope: str = SCOPE,
    ) -> None:
        quiet_http_loggers()
        self._credential, self._sleep, self._base, self._scope = credential, sleep, base, scope
        self._http = httpx.AsyncClient(base_url=base, transport=transport, timeout=30.0)

    async def aclose(self) -> None:
        await self._http.aclose()

    async def get(self, path: str, params: Mapping[str, str] | None = None) -> Json:
        return await self._send("GET", path, params=params)

    async def post(self, path: str, body: Json | None = None) -> Json:
        return await self._send("POST", path, body=body)

    async def pages(
        self, path: str, params: Mapping[str, str] | None = None
    ) -> AsyncIterator[Json]:
        """Each item of a collection, following @odata.nextLink."""
        page = await self.get(path, params)
        while True:
            for item in cast(list[object], page.get("value") or []):
                if isinstance(item, dict):
                    yield cast(Json, item)
            link = page.get("@odata.nextLink")
            if not isinstance(link, str) or not link:
                return
            if not _under(link, self._base):
                # The token goes with every request, so only to Graph.
                raise MicrosoftError(200, "foreign_next_link")
            page = await self.get(link)

    async def _send(
        self,
        method: str,
        url: str,
        *,
        params: Mapping[str, str] | None = None,
        body: Json | None = None,
    ) -> Json:
        resp = await self._response(method, url, params=params, body=body)
        answer = _json(resp)
        if answer is None:
            raise MicrosoftError(resp.status_code, "not_json")
        return answer

    async def _response(
        self,
        method: str,
        url: str,
        *,
        params: Mapping[str, str] | None = None,
        body: Json | None = None,
    ) -> httpx.Response:
        """The 2xx answer, after retries. Every failure is raised outside an except
        block, so the MicrosoftError carries no exception that could quote a URL, a
        tenant or an app."""
        for attempt in range(1, MAX_ATTEMPTS + 1):
            retry = attempt < MAX_ATTEMPTS
            failed: MicrosoftError | None = None
            resp: httpx.Response | None = None
            try:
                token = (await self._credential.get_token(self._scope)).token
                auth = {"Authorization": f"Bearer {token}"}
                resp = await self._http.request(method, url, params=params, json=body, headers=auth)
            except ClientAuthenticationError:  # its AADSTS text can name the tenant and app
                failed = MicrosoftError(401, "sign_in_failed")
            except (AzureError, httpx.RequestError):  # no answer; its text can name the URL
                failed = None if retry else MicrosoftError(0, "no_answer")
            if failed:
                raise failed
            if resp is None:
                await self._sleep(_backoff(attempt))
                continue
            if 200 <= resp.status_code < 300:  # httpx follows no redirect, so a 3xx fails
                return resp
            if resp.status_code in _RETRY and retry:
                await self._sleep(_wait(resp, attempt))
                continue
            raise MicrosoftError(resp.status_code, _graph_code(resp))
        raise AssertionError("unreachable")  # the loop always returns or raises


class Management(Graph):
    """The Office 365 Management Activity API, for the audit, signed in the same way."""

    def __init__(
        self,
        credential: AsyncTokenCredential,
        tenant_id: str,
        *,
        transport: httpx.AsyncBaseTransport | None = None,
        sleep: Callable[[float], Awaitable[None]] = asyncio.sleep,
    ) -> None:
        base = MANAGEMENT.format(tenant=tenant_id)
        super().__init__(
            credential, transport=transport, sleep=sleep, base=base, scope=MANAGEMENT_SCOPE
        )

    async def listing(
        self, url: str, params: Mapping[str, str] | None = None
    ) -> AsyncIterator[Json]:
        """Each object of a JSON array answer, following the NextPageUri header.
        A full URL must be https on this API's host, on any path: Microsoft's
        reference shows NextPageUri under /api/v1/, not the base's /api/v1.0/."""
        host = urlsplit(self._base.lower())[:2]  # the scheme and the host
        while True:
            if "://" in url and urlsplit(url.lower())[:2] != host:  # http:// too
                raise MicrosoftError(200, "foreign_next_link")  # the token goes with it
            resp = await self._response("GET", url, params=params)
            try:
                value: object = resp.json() if resp.content else []
            except ValueError:
                value = None
            if not isinstance(value, list):
                raise MicrosoftError(resp.status_code, "not_json")
            for item in cast(list[object], value):
                if isinstance(item, dict):
                    yield cast(Json, item)
            url, params = resp.headers.get("NextPageUri", ""), None
            if not url:
                return


def _under(url: str, base: str) -> bool:
    """Whether url is under base, ignoring case: Microsoft may spell the tenant id
    in the path differently from the config, which Connect lowercases."""
    return url.lower().startswith(f"{base.lower()}/")


def _json(resp: httpx.Response) -> Json | None:
    """The answer's JSON object, {} for an empty one, or None if it isn't JSON."""
    if not resp.content:
        return {}
    try:
        value = resp.json()
    except ValueError:
        return None
    return cast(Json, value) if isinstance(value, dict) else None


def _backoff(attempt: int) -> float:
    return min(MAX_WAIT, 2.0**attempt)


def _wait(resp: httpx.Response, attempt: int) -> float:
    """Retry-After, in seconds or as a date, capped at MAX_WAIT, or a backoff."""
    header = resp.headers.get("Retry-After", "").strip()
    if header.isdigit():
        return min(MAX_WAIT, float(header))
    if header:
        try:
            return min(
                MAX_WAIT,
                max(0.0, email.utils.parsedate_to_datetime(header).timestamp() - time.time()),
            )
        except (TypeError, ValueError):
            pass
    return _backoff(attempt)


def _graph_code(resp: httpx.Response) -> str:
    """Graph's error code, such as accessDenied. Never its message."""
    body = _json(resp)  # None for a body that isn't a JSON object, as a proxy's may be
    error = body.get("error") if body else None
    code = cast(Json, error).get("code") if isinstance(error, dict) else None
    return (
        code
        if isinstance(code, str) and code.isascii() and code.isidentifier()
        else "no_error_code"
    )
