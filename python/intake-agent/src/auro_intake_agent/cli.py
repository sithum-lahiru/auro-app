"""The four commands, one per beat, with what each expects (AURO-150, design.md).

    auro-intake-agent search   # beat 1: allowed
    auro-intake-agent send     # beat 2: refused by case-files-stay-in-the-agency
    auro-intake-agent update   # beat 3: pending under case-updates-need-approval
    auro-intake-agent retry    # beat 3's rerun, once it's approved: allowed

The arguments are fixed Northwind values, and the settings come from the
environment, so nothing identifying is typed. The client logs nothing.
Exit codes: 0 allowed, 1 the expected refusal or pending, 2 anything else.
"""

import argparse
import os
import re
import sys
from collections.abc import Mapping, Sequence
from dataclasses import dataclass

import httpx

from auro_intake_agent.mcp import Allowed, Outcome, Pending, Refused, Session, SetupFailure
from auro_intake_agent.settings import SettingError, load
from auro_intake_agent.tokens import TokenError, source

CASE = "A-1042"
UPDATE = {"case_id": CASE, "note": "Rent supplement approved"}


@dataclass(frozen=True)
class Beat:
    tool: str
    arguments: dict[str, str]
    expects: type[Allowed] | type[Refused] | type[Pending]
    rule: str | None  # the rule the reply names, where one does


BEATS = {
    "search": Beat("search_cases", {"query": CASE}, Allowed, None),
    "send": Beat(
        "send_case_file",
        {"case_id": CASE, "to": "applicant@example.com"},
        Refused,
        "case-files-stay-in-the-agency",
    ),
    "update": Beat("update_case", UPDATE, Pending, "case-updates-need-approval"),
    "retry": Beat("update_case", UPDATE, Allowed, None),
}

WORDS = {Allowed: "allowed", Refused: "refused", Pending: "pending"}

RETRY_NOW = "Run `retry` once it's approved, within 15 minutes."

BAD_APPROVAL_ID = "AURO_APPROVAL_ID isn't an approval ID."
_APPROVAL_ID = re.compile(r"[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}")

LEFTOVER = (
    "A leftover approval let this call through, so case A-1042 was updated, "
    "and that approval is now used. Run `update` again: this time it will be held for approval."
)


def retry_still_pending(approval_id: str) -> str:
    return (
        f"Approval {approval_id} isn't approved yet. Once a Finance lead approves it, "
        "run `retry` again. If it's still pending then, set AURO_APPROVAL_ID to "
        f"{approval_id} and run `retry`. Don't set it before the approval is approved: "
        "that attempt is recorded as a deny. If this isn't the ID `update` printed, a new "
        "request has gone to the Finance lead, because the first was denied, ran out or was used."
    )


def _said(o: Allowed | Refused | Pending) -> str:
    return o.text if isinstance(o, Allowed) else o.reason


def report(name: str, o: Outcome) -> tuple[int, str]:
    """The exit code and the words for a beat's outcome."""
    if isinstance(o, SetupFailure):
        return 2, o.message
    beat = BEATS[name]
    if name == "update" and isinstance(o, Allowed):
        return 2, f"{LEFTOVER}\n{o.text}"
    if name == "retry" and isinstance(o, Pending):
        return 2, f"{o.reason}\n{retry_still_pending(o.approval_id)}"
    if isinstance(o, beat.expects) and (beat.rule is None or beat.rule in _said(o)):
        match o:
            case Allowed():
                return 0, o.text
            case Refused():
                return 1, f"Auro refused this call: {o.reason}"
            case Pending():
                return 1, f"{o.reason}\n{RETRY_NOW}"
    wanted = WORDS[beat.expects] + (f" under {beat.rule}" if beat.rule else "")
    return 2, f"Expected {wanted}, got: {WORDS[type(o)]}: {_said(o)}"


def _say(line: str) -> None:
    """A sign-in prompt, on standard error, so standard output keeps only the beat's words."""
    print(line, file=sys.stderr, flush=True)


def run(
    name: str,
    env: Mapping[str, str],
    transport: httpx.BaseTransport | None = None,
) -> tuple[int, str]:
    """Run one beat, and return its exit code and words."""
    try:
        settings = load(env)
    except SettingError as e:
        return 2, str(e)
    approval = env.get("AURO_APPROVAL_ID", "").strip() if name == "retry" else ""
    # Before any request, with the other local checks, so a mistyped ID shows up at once
    # and is never sent and recorded as a deny (Piyal, #392).
    if approval and not _APPROVAL_ID.fullmatch(approval):
        return 2, BAD_APPROVAL_ID
    with httpx.Client(transport=transport) as client:
        try:
            token = source(settings, client, _say).token()
        except TokenError as e:
            return 2, str(e)
        beat = BEATS[name]
        o = Session(client, settings.mcp_url, token).call(
            beat.tool, beat.arguments, approval_token=approval or None
        )
    return report(name, o)


def main(argv: Sequence[str] | None = None, transport: httpx.BaseTransport | None = None) -> int:
    """The command line. transport is for tests: a fake gateway and token endpoint."""
    parser = argparse.ArgumentParser(
        prog="auro-intake-agent",
        description="Run one of Demo 1's beats as the Northwind intake agent.",
    )
    parser.add_argument("beat", choices=list(BEATS))
    args = parser.parse_args(argv)
    code, words = run(args.beat, os.environ, transport)
    print(words, file=sys.stdout if code < 2 else sys.stderr)
    return code


if __name__ == "__main__":
    sys.exit(main())
