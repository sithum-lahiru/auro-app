"""The health endpoint answers, so an image healthcheck has something to call."""

from fastapi.testclient import TestClient

from auro_evidence import __version__
from auro_evidence.app import app


def test_healthz_reports_the_service() -> None:
    response = TestClient(app).get("/healthz")

    assert response.status_code == 200
    assert response.json() == {"status": "ok", "service": "evidence", "version": __version__}
