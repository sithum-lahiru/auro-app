"""Auro models: Pydantic types generated from the API contract (ADR-014).

Everything under `generated/` comes from `make generate`; the four services
import from there and never redeclare a type.
"""

from importlib.metadata import version

__version__ = version("auro-models")
