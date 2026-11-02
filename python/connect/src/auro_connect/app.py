"""The HTTP app. Only /healthz exists until the service's own work lands."""

import os

import uvicorn
from fastapi import FastAPI

from auro_connect import __version__

SERVICE = "connect"

app = FastAPI(title="Auro Connect", version=__version__)


@app.get("/healthz")
def healthz() -> dict[str, str]:
    """Report that the process is up. Readiness comes with the first dependency."""
    return {"status": "ok", "service": SERVICE, "version": __version__}


def main() -> None:
    """Serve the app: `uv run auro-connect` locally, the image's entrypoint in a container."""
    host = os.environ.get("HOST", "127.0.0.1")
    port = int(os.environ.get("PORT", "8000"))
    uvicorn.run(app, host=host, port=port)
