"""Requirement: The bot does nothing until it's configured.

With none of its five own values set, the bot serves /healthz on both listeners and
nothing else, whether or not ENTRA_TENANT_ID is set.

"The bot starts" is what main does with its environment (design.md, "The
builder"): Settings.from_env over it, then build with what that returns. "Half set"
is marked "(unit test)", so it isn't locked here.
"""

from __future__ import annotations

import sys
from pathlib import Path

import pytest

_HERE = str(Path(__file__).resolve().parent)
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import teamsbot_harness as h  # noqa: E402


@pytest.mark.acceptance
def test_nothing_set() -> None:
    problems = []
    for label, environ in (
        ("none of the six values", {}),
        ("only ENTRA_TENANT_ID", {"ENTRA_TENANT_ID": h.TENANT}),
    ):
        with h.unconfigured_bot(environ) as (public, private):
            versions = {}
            for name, client in (("public", public), ("private", private)):
                health = client.get("/healthz")
                body = health.json() if health.status_code == 200 else None
                if (
                    not isinstance(body, dict)
                    or set(body) != {"status", "service", "version"}
                    or body["status"] != "ok"
                    or body["service"] != "teams-bot"
                    or not isinstance(body["version"], str)
                    or not body["version"]
                ):
                    problems.append(
                        f"{label}, {name} listener: GET /healthz answered {health.status_code} {health.text}, "
                        'want 200 {"status": "ok", "service": "teams-bot", "version": "<its version>"}'
                    )
                else:
                    versions[name] = body["version"]
                for path in ("/api/notify", "/api/messages"):
                    answered = client.post(path, json={})
                    if answered.status_code != 404:
                        problems.append(
                            f"{label}, {name} listener: POST {path} answered {answered.status_code}, want 404"
                        )
            if len(set(versions.values())) > 1:
                problems.append(
                    f"{label}: the two listeners report different versions, {versions}"
                )

    assert not problems, "\n".join(problems)
