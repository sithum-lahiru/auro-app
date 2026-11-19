"""The bot's one call to Auro: an approver's press, to the registry's internal listener.

AURO-29 design.md, "Taking an answer". The bot reports who pressed, as Teams
verified them, and the registry decides whether that person is the approver.
The bot's own token goes out as `Authorization: Bearer`. Whatever goes wrong
becomes `Failed` with one fixed word, so a press always gets an answer, and
nothing of the registry's body or the error's text reaches a log.
"""

import asyncio
from dataclasses import dataclass
from typing import Literal, cast

import httpx

from auro_models.generated import ApprovalStatus, ApprovalSummary, CardResponse, IdentityRef
from auro_teams_bot.checks import Press
from auro_teams_bot.settings import Settings

# The whole call, connecting included. The person is waiting on the card.
TIMEOUT_SECONDS = 5.0

type Refusal = Literal["not-an-approver", "already-decided", "expired"]
# The Problem types the registry refuses a press with, by status.
_REFUSALS: dict[tuple[int, str], Refusal] = {
    (403, "not-an-approver"): "not-an-approver",
    (409, "already-decided"): "already-decided",
    (409, "expired"): "expired",
}


@dataclass(frozen=True)
class Decided:
    """The registry recorded the press. `summary` is the approval as it now stands."""

    summary: ApprovalSummary


@dataclass(frozen=True)
class Refused:
    """The registry answered, and didn't record the press."""

    kind: Refusal
    status: int


@dataclass(frozen=True)
class Failed:
    """No usable answer. `status` is the registry's, or 0 when it gave none."""

    error_kind: str
    status: int = 0


type Outcome = Decided | Refused | Failed


class Registry:
    """The registry's internal listener, as the bot calls it."""

    def __init__(self, settings: Settings) -> None:
        self._url = f"{settings.internal_api_url}/api/v1/approval-notifications"
        self._token = settings.bot_token
        self._issuer = f"https://login.microsoftonline.com/{settings.tenant_id}/v2.0"

    async def answer(self, press: Press) -> Outcome:
        """Tell the registry who pressed what, and say what came of it."""
        body = CardResponse(
            approver=IdentityRef(issuer=self._issuer, subject=press.object_id),
            answerRef=press.answer_ref,
            conversationRef=press.conversation_ref,
            note=None,
        )
        try:
            async with asyncio.timeout(TIMEOUT_SECONDS):
                async with httpx.AsyncClient(timeout=TIMEOUT_SECONDS) as client:
                    response = await client.post(
                        f"{self._url}/{press.notification_id}/{press.verb}",
                        json=body.model_dump(exclude_none=True),
                        headers={"Authorization": f"Bearer {self._token}"},
                    )
        except (TimeoutError, httpx.TimeoutException):
            return Failed("timeout")
        except Exception:
            # Broader than httpx.HTTPError on purpose: httpx.InvalidURL isn't one, and a
            # press must get an answer whatever went wrong. The error's text can hold
            # the token, so it's dropped.
            return Failed("network")
        return _outcome(response)


def _outcome(response: httpx.Response) -> Outcome:
    status = response.status_code
    try:
        body = cast(object, response.json())
    except ValueError:
        return Failed("bad-answer", status)
    if status == 200:
        try:
            summary = ApprovalSummary.model_validate(body)
        except ValueError:
            return Failed("bad-answer", status)
        if summary.status in (ApprovalStatus.approved, ApprovalStatus.denied):
            return Decided(summary)
        return Failed("bad-answer", status)
    kind = cast(dict[str, object], body).get("type") if isinstance(body, dict) else None
    refusal = _REFUSALS.get((status, kind)) if isinstance(kind, str) else None
    if refusal:
        return Refused(refusal, status)
    return Failed("refused" if status < 500 else "failed", status)
