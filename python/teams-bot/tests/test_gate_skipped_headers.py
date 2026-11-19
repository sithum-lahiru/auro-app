"""A header the issuer gate skips: the SDK must still refuse it with 401.

The gate reads only a header that starts with exactly `Bearer `, and is safe because
the SDK refuses every other form. If a later SDK took one of these, an Entra token
would reach its Agent 365 path, so this fails then (Thahsan, #377, 19 Nov).
"""

import importlib
import sys
from pathlib import Path
from typing import Any

import pytest

_HARNESS = str(Path(__file__).resolve().parents[3] / "tests/acceptance/auro-29-teams-bot")
if _HARNESS not in sys.path:
    sys.path.insert(0, _HARNESS)

# The locked harness, which signs a real Agent 365 token. It isn't typed for this workspace.
h: Any = importlib.import_module("teamsbot_harness")

FORMS = {
    "lowercase scheme": "bearer {}",
    "upper-case scheme": "BEARER {}",
    "tab after the scheme": "Bearer\t{}",
    "bare token": "{}",
    "two spaces after the scheme": "Bearer  {}",
    "leading space": " Bearer {}",
}


@pytest.mark.parametrize("form", list(FORMS))
def test_a_header_the_gate_skips_never_reaches_the_handler(form: str) -> None:
    card = h.jordans_card()
    with h.running_bot() as bot:
        bot.registry.respond(200, h.approval_summary("approved", card))
        activity = bot.activity(notification_id=card["notificationId"])
        tokens = (
            bot.keys.agent_365_token(),
            bot.keys.token(service_url=activity["serviceUrl"]),
        )
        for token in tokens:
            headers = {"Authorization": FORMS[form].format(token)}
            response = bot.public.post("/api/messages", json=activity, headers=headers)
            assert response.status_code == 401, (form, response.status_code, response.text)
        assert bot.registry.requests == []
        # Control: the same Bot Framework token, sent properly, does reach the registry.
        assert bot.signed_invoke(notification_id=card["notificationId"]).status_code == 200
        assert len(bot.registry.requests) == 1
