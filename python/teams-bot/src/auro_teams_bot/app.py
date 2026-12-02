"""The bot's two listeners, and the one way to build them (AURO-29 design.md, "The package").

The public listener is for Teams, through the proxy. The private one is for the
registry and is never published, so `/api/notify` can't be reached from the
internet. The bot does nothing until it's configured: with none of its own five
values set, both serve `/healthz` and answer 404 to everything else.
"""

import asyncio
import logging
import os
import sys
from dataclasses import dataclass
from typing import TYPE_CHECKING

import uvicorn
from fastapi import FastAPI

from auro_teams_bot import __version__, notify, requester, update
from auro_teams_bot.chat import Chat
from auro_teams_bot.registry import Registry
from auro_teams_bot.settings import Listen, Settings

if TYPE_CHECKING:
    # For type checking only: at run time teams.py is the one module that imports the SDK.
    from microsoft_teams.api.auth.cloud_environment import CloudEnvironment

SERVICE = "teams-bot"


@dataclass(frozen=True)
class Listeners:
    """The bot's two apps, which `main` serves in one process."""

    public: FastAPI  # /healthz, and POST /api/messages
    private: FastAPI  # /healthz, POST /api/notify, /api/notify-requester and /api/update-card


def health() -> dict[str, str]:
    """The health shape every Auro service reports."""
    return {"status": "ok", "service": SERVICE, "version": __version__}


def build(
    settings: Settings | None,
    *,
    chat: Chat | None = None,
    cloud: "CloudEnvironment | None" = None,
) -> Listeners:
    """Make the two apps, without binding a port or calling the network.

    `settings=None` is the unconfigured bot. `chat` and `cloud` are for tests: a
    fake Teams, and the cloud whose key set signs their invokes (decision 7).
    Without a `chat`, the real one in `teams.py` talks to Teams.
    """
    public, private = (
        # No docs, ReDoc or route list: FastAPI serves all three by default, and the
        # public app is on the internet. Anything but the routes added here answers 404.
        FastAPI(title=title, version=__version__, docs_url=None, redoc_url=None, openapi_url=None)
        for title in ("Auro Teams bot", "Auro Teams bot, internal")
    )
    for app in (public, private):
        app.get("/healthz")(health)
    if settings is not None:
        # Imported here, so the unconfigured bot never loads the SDK.
        from auro_teams_bot.teams import Teams

        teams = Teams(settings, public, Registry(settings), cloud)
        notify.add_routes(private, settings, chat or teams)
        requester.add_routes(private, settings, chat or teams)
        update.add_routes(private, settings, chat or teams)
    return Listeners(public=public, private=private)


async def serve(listeners: Listeners, listen: Listen) -> None:
    """Serve both apps until one stops, then stop the other, so the process never
    runs with half its listeners. A listener that crashed takes the process down
    with its error, so the crash is in the log and not an exit with no reason."""
    servers = [
        uvicorn.Server(uvicorn.Config(app, host=listen.host, port=port))
        for app, port in (
            (listeners.public, listen.port),
            (listeners.private, listen.internal_port),
        )
    ]
    tasks = [asyncio.create_task(server.serve()) for server in servers]
    try:
        await asyncio.wait(tasks, return_when=asyncio.FIRST_COMPLETED)
    finally:
        for server in servers:
            server.should_exit = True
        results = await asyncio.gather(*tasks, return_exceptions=True)
    for result in results:
        if isinstance(result, Exception):
            raise result


def main() -> None:
    """Serve the bot: `uv run auro-teams-bot` locally, the image's entrypoint in a container."""
    # The bot's own lines are JSON, one per event, at INFO. Libraries log from WARNING.
    logging.basicConfig(level=logging.WARNING, format="%(message)s", stream=sys.stdout)
    logging.getLogger("auro_teams_bot").setLevel(logging.INFO)
    # Both are read before build, which loads the SDK. Importing the SDK reads a
    # .env file into os.environ, and a file must never supply the bot's values.
    settings, listen = Settings.from_env(os.environ), Listen.from_env(os.environ)
    asyncio.run(serve(build(settings), listen))
