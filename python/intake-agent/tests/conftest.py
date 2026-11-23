"""Fixtures shared by the intake agent's tests. Every value is fictional or a canary."""

from collections.abc import Callable
from pathlib import Path

import httpx
import pytest

FIXTURES = Path(__file__).parent / "fixtures"

type Captured = Callable[[str], httpx.Response]


def _captured(name: str) -> httpx.Response:
    """A reply as task 1.1 captured it: the status line, the headers, then the body."""
    head, _, body = (FIXTURES / name).read_text().replace("\r\n", "\n").partition("\n\n")
    status, *lines = head.splitlines()
    pairs = [line.split(": ", 1) for line in lines]
    # The body is re-encoded, so its old length and chunking don't apply.
    kept = [(k, v) for k, v in pairs if k.lower() not in ("content-length", "transfer-encoding")]
    return httpx.Response(int(status.split()[1]), headers=kept, content=body.encode())


@pytest.fixture
def captured() -> Captured:
    """Loads a reply from tests/fixtures by file name."""
    return _captured
