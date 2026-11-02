"""The bot reports the same health shape as the HTTP services."""

from auro_teams_bot import __version__
from auro_teams_bot.app import health


def test_health_reports_the_service() -> None:
    assert health() == {"status": "ok", "service": "teams-bot", "version": __version__}
