"""The bot process. It has nothing to answer until the Teams work lands (ADR-005)."""

import json
import logging
import sys

from auro_teams_bot import __version__

SERVICE = "teams-bot"
log = logging.getLogger(SERVICE)


def health() -> dict[str, str]:
    """What the bot's health endpoint reports once it has one."""
    return {"status": "ok", "service": SERVICE, "version": __version__}


def main() -> None:
    """Entrypoint for `uv run auro-teams-bot` and the image. One JSON line, then exit."""
    logging.basicConfig(level=logging.INFO, format="%(message)s", stream=sys.stdout)
    log.info(json.dumps({"msg": "nothing to serve yet", **health()}))
