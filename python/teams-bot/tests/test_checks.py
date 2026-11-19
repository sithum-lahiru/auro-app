"""The checks on an invoke that the SDK doesn't make (design.md, "Taking an answer")."""

from dataclasses import replace
from uuid import UUID

import pytest

from auro_teams_bot.checks import Invoke, Press, Refused, press

# Fictional values: Northwind is the demo client, and none of these is real.
NOTIFICATION = "0193a6f0-29a1-7c00-8000-000000000f10"
INVOKE = Invoke(
    channel="msteams",
    tenants=("northwind-tenant", "northwind-tenant"),
    object_id="jordan-oid",
    verb="approve",
    data={"notificationId": NOTIFICATION},
    activity_id="act-1",
    conversation_id="conv-1",
)


def test_a_press_that_passes_every_check() -> None:
    assert press(INVOKE, "northwind-tenant") == Press(
        verb="approve",
        notification_id=UUID(NOTIFICATION),
        object_id="jordan-oid",
        answer_ref="act-1",
        conversation_ref="conv-1",
    )


def test_who_pressed_never_comes_from_the_cards_data() -> None:
    forged = replace(INVOKE, object_id="priya-oid", data={**INVOKE.data, "approver": "jordan-oid"})

    assert press(forged, "northwind-tenant").object_id == "priya-oid"


def test_the_notification_id_is_read_in_any_case_and_kept_canonical() -> None:
    upper = replace(INVOKE, data={"notificationId": NOTIFICATION.upper()})

    assert str(press(upper, "northwind-tenant").notification_id) == NOTIFICATION


@pytest.mark.parametrize("tenants", [("northwind-tenant", None), (None, "northwind-tenant")])
def test_the_tenant_may_be_named_in_either_place(tenants: tuple[str | None, str | None]) -> None:
    assert press(replace(INVOKE, tenants=tenants), "northwind-tenant").verb == "approve"


@pytest.mark.parametrize(
    ("change", "check"),
    [
        ({"channel": "webchat"}, "channel"),
        ({"channel": "directline"}, "channel"),
        ({"channel": "MSTeams"}, "channel"),
        ({"channel": None}, "channel"),  # an activity that named no channel
        ({"tenants": ("fabrikam-tenant", "fabrikam-tenant")}, "tenant"),
        # One place says the bot's tenant and the other doesn't.
        ({"tenants": ("northwind-tenant", "fabrikam-tenant")}, "tenant"),
        ({"tenants": ("fabrikam-tenant", "northwind-tenant")}, "tenant"),
        ({"tenants": ("Northwind-Tenant", None)}, "tenant"),
        ({"tenants": (None, None)}, "tenant"),
        ({"object_id": None}, "from"),
        ({"object_id": ""}, "from"),
        ({"object_id": "a" * 257}, "from"),
        ({"verb": "delete"}, "verb"),
        ({"verb": "Approve"}, "verb"),
        ({"verb": None}, "verb"),
        ({"data": {"notificationId": "not-a-uuid"}}, "notification"),
        ({"data": {"notificationId": 29}}, "notification"),
        ({"data": {}}, "notification"),
        ({"activity_id": None}, "refs"),
        ({"conversation_id": ""}, "refs"),
        ({"activity_id": "a" * 257}, "refs"),
    ],
)
def test_each_refusal_names_its_check(change: dict[str, object], check: str) -> None:
    with pytest.raises(Refused) as raised:
        press(replace(INVOKE, **change), "northwind-tenant")  # pyright: ignore[reportArgumentType]

    assert raised.value.check == check


def test_the_first_failed_check_is_the_one_named() -> None:
    wrong = replace(INVOKE, channel="webchat", tenants=("fabrikam-tenant", None), verb="delete")

    with pytest.raises(Refused) as raised:
        press(wrong, "northwind-tenant")

    assert raised.value.check == "channel"
