"""The HTTP app: /healthz, and the loop that reads Microsoft while the app is up.

Connect does nothing until it's configured (AURO-76 design.md, "Rollout"):
without `CONNECT_CONFIG` it serves /healthz and starts no loop. With it, a
config or an Auro URL it can't use stops Connect at start-up.
"""

import asyncio
import contextlib
import logging
import os
import sys
from collections.abc import AsyncGenerator

import uvicorn
from fastapi import FastAPI

from auro_connect import __version__
from auro_connect.api import Auro
from auro_connect.config import CONFIG_ENV, load_from_env
from auro_connect.loop import Loop
from auro_connect.microsoft.credential import credential
from auro_connect.microsoft.graph import Graph, Management

SERVICE = "connect"


@contextlib.asynccontextmanager
async def lifespan(_: FastAPI) -> AsyncGenerator[None]:
    """Run the loop for as long as the app serves, then stop it and close its clients."""
    if not os.environ.get(CONFIG_ENV):
        yield
        return
    config = load_from_env()
    auro = Auro.from_env()
    signed_in = credential(config)
    graph, management = Graph(signed_in), Management(signed_in, config.tenant_id)
    task = asyncio.create_task(Loop(config, auro, graph, management).run())
    try:
        yield
    finally:
        task.cancel()  # each source closes its open run as failed on the way out
        with contextlib.suppress(asyncio.CancelledError):
            await task
        await auro.aclose()
        await graph.aclose()
        await management.aclose()
        await signed_in.close()


app = FastAPI(title="Auro Connect", version=__version__, lifespan=lifespan)


@app.get("/healthz")
def healthz() -> dict[str, str]:
    """Report that the process is up. It says nothing about the sources: their
    runs are in `connect.sync_run` and on the connect.run log lines."""
    return {"status": "ok", "service": SERVICE, "version": __version__}


def main() -> None:
    """Serve the app: `uv run auro-connect` locally, the image's entrypoint in a container."""
    # Connect's own lines are JSON, one per run, at INFO. Libraries log from WARNING.
    logging.basicConfig(level=logging.WARNING, format="%(message)s", stream=sys.stdout)
    logging.getLogger("auro_connect").setLevel(logging.INFO)
    host = os.environ.get("HOST", "127.0.0.1")
    port = int(os.environ.get("PORT", "8000"))
    uvicorn.run(app, host=host, port=port)
