"""Build the Teams app package: `make teams-app` (AURO-29 design.md, "The Teams app").

The manifest in the repo holds placeholders, so no tenant's id is committed.
This fills them from the environment and writes the zip an admin uploads. It
prints the path and no id.

    TEAMS_APP_ID=... TEAMS_BOT_CLIENT_ID=... TEAMS_APP_SITE_URL=https://... make teams-app
"""

import json
import os
import re
import sys
import uuid
import zipfile
from collections.abc import Mapping
from pathlib import Path

HERE = Path(__file__).resolve().parent
ICONS = ("color.png", "outline.png")
GUIDS = ("TEAMS_APP_ID", "TEAMS_BOT_CLIENT_ID")
SITE = "TEAMS_APP_SITE_URL"
_PLACEHOLDER = re.compile(r"\$\{([A-Z_]+)\}")


class PackageError(ValueError):
    """A value the package needs is missing or malformed. The message names it, never its value."""


def manifest(env: Mapping[str, str]) -> str:
    """The manifest with its placeholders filled, checked to still be JSON."""
    for name in GUIDS:
        try:
            uuid.UUID(env.get(name, ""))
        except ValueError:
            raise PackageError(f"{name} must be set to a GUID") from None
    # Teams shows these three links to an admin, and refuses any that isn't https.
    if not re.fullmatch(r"https://[^\s\"\\]+", env.get(SITE, "")):
        raise PackageError(f"{SITE} must be set to an https URL")
    template = (HERE / "manifest.json").read_text()
    unknown = set(_PLACEHOLDER.findall(template)) - {*GUIDS, SITE}
    if unknown:
        raise PackageError(f"manifest.json has placeholders nothing fills: {sorted(unknown)}")
    filled = _PLACEHOLDER.sub(lambda found: env[found.group(1)], template)
    json.loads(filled)
    return filled


def build(env: Mapping[str, str], out: Path) -> None:
    """Write the zip: the filled manifest and the two icons, at its top level."""
    filled = manifest(env)
    out.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as package:
        package.writestr("manifest.json", filled)
        for icon in ICONS:
            package.write(HERE / icon, icon)


def main() -> int:
    out = Path(sys.argv[1]).resolve()
    try:
        build(os.environ, out)
    except PackageError as error:
        print(f"teams-app: {error}", file=sys.stderr)
        return 1
    print(f"wrote {out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
