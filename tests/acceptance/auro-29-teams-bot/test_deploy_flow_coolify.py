"""deploy-flow, Requirement: Coolify's compose file fails loudly.

The requirement as this change leaves it, with teams-bot in both Coolify files. Its
other scenarios are unchanged from AURO-67, AURO-7, AURO-18 and AURO-62, and run
again here because only this change's suite runs on its final PR. Each test is one
scenario, by name.

They reach the two files through `docker compose config`, as AURO-62's do, so they
need Docker with Compose on the path and nothing else. Compose gets only PATH, HOME,
DOCKER_* and XDG_* from the shell, so a value in a developer's environment can't
stand in for one an env example should document. A value given to `compose` here
overrides the env file's.
"""

from __future__ import annotations

import json
import os
import subprocess
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import pytest

ROOT = Path(__file__).resolve().parents[3]

DAE_COMPOSE = "deploy/compose/coolify.yaml"
DAE_ENV = "deploy/compose/coolify.env.example"
UAT_COMPOSE = "deploy/compose/coolify.uat.yaml"
UAT_ENV = "deploy/compose/coolify.uat.env.example"

BOTH_FILES = [
    pytest.param(DAE_ENV, DAE_COMPOSE, id="coolify.yaml"),
    pytest.param(UAT_ENV, UAT_COMPOSE, id="coolify.uat.yaml"),
]

GATEWAY_VALUES = (
    "OPENAI_API_KEY",
    "ANTHROPIC_API_KEY",
    "AZURE_OPENAI_RESOURCE",
    "AZURE_TENANT_ID",
    "AZURE_CLIENT_ID",
    "AZURE_CLIENT_SECRET",
    "AGENTGATEWAY_SESSION_KEY",
)
UAT_IDENTITY_VALUES = (
    "ENTRA_TENANT_ID",
    "ENTRA_CONSOLE_CLIENT_ID",
    "AURO_CONSOLE_IDENTITY_CLIENT_ID",
)
BOT_VALUES = (
    "TEAMS_BOT_CLIENT_ID",
    "TEAMS_BOT_CLIENT_SECRET",
    "AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256",
    "AURO_INTERNAL_API_URL",
    "AURO_TEAMS_BOT_TOKEN",
)


@dataclass(frozen=True)
class Run:
    code: int
    stdout: str
    stderr: str

    @property
    def output(self) -> str:
        return self.stdout + self.stderr


def _docker_env(extra: dict[str, str] | None) -> dict[str, str]:
    env = {
        name: value
        for name, value in os.environ.items()
        if name in ("PATH", "HOME") or name.startswith(("DOCKER_", "XDG_"))
    }
    env.update(extra or {})
    return env


def compose(*args: str, env: dict[str, str] | None = None) -> Run:
    try:
        done = subprocess.run(
            ["docker", "compose", *args],
            cwd=ROOT,
            env=_docker_env(env),
            capture_output=True,
            text=True,
            timeout=120,
            check=False,
        )
    except FileNotFoundError:
        pytest.fail("docker isn't on the path: these tests need Docker with Compose")
    except subprocess.TimeoutExpired:
        pytest.fail(f"docker compose {' '.join(args)} was still running after 120 s")
    return Run(done.returncode, done.stdout, done.stderr)


def compose_config(
    env_file: str, file: str, env: dict[str, str] | None = None
) -> dict[str, Any]:
    run = compose(
        "--env-file", env_file, "-f", file, "config", "--format", "json", env=env
    )
    if run.code != 0:
        pytest.fail(
            f"docker compose config of {file} with {env_file} failed:\n{run.output}"
        )
    return json.loads(run.stdout)


def service(config: dict[str, Any], name: str, file: str) -> dict[str, Any]:
    services = config.get("services") or {}
    if name not in services:
        pytest.fail(f"{file} has no {name} service")
    return services[name]


def environment(definition: dict[str, Any]) -> dict[str, Any]:
    return definition.get("environment") or {}


def words(value: Any) -> str:
    """A command or a healthcheck's test in either shape Compose prints it."""
    if value is None:
        return ""
    if isinstance(value, list):
        return " ".join(str(part) for part in value)
    return str(value)


def exposed(definition: dict[str, Any]) -> set[str]:
    return {str(port).split("/")[0] for port in definition.get("expose") or []}


def image_beside_registry(config: dict[str, Any], file: str, image: str) -> str:
    """The image named `image` on the registry's host at the registry's tag."""
    registry_image = str(service(config, "registry", file).get("image"))
    want = registry_image.replace("/auro-registry:", f"/{image}:", 1)
    if want == registry_image:
        pytest.fail(
            f"the registry's image is {registry_image!r}, not <host>/auro-registry:<tag>, "
            f"so {image}'s can't be checked against it"
        )
    return want


@pytest.mark.acceptance
def test_a_missing_value(tmp_path: Path) -> None:
    # With nothing set, Compose may stop at any required value. Every other value is
    # set here, so KEYCLOAK_DB_PASSWORD is the only one it can name. The env file is
    # a copy without that line, which also keeps out any .env beside the file.
    kept = [
        line
        for line in (ROOT / DAE_ENV).read_text().splitlines(keepends=True)
        if not line.startswith("KEYCLOAK_DB_PASSWORD=")
    ]
    env_file = tmp_path / "coolify.env"
    env_file.write_text("".join(kept))

    run = compose("--env-file", str(env_file), "-f", DAE_COMPOSE, "config", "-q")
    assert run.code != 0, "want a non-zero exit with KEYCLOAK_DB_PASSWORD unset"
    assert "KEYCLOAK_DB_PASSWORD" in run.output, (
        f"want the error to name KEYCLOAK_DB_PASSWORD, got:\n{run.output}"
    )


@pytest.mark.acceptance
def test_a_missing_migrate_value() -> None:
    run = compose(
        "--env-file",
        DAE_ENV,
        "-f",
        DAE_COMPOSE,
        "config",
        "-q",
        env={"AURO_MIGRATE_DATABASE_URL": ""},
    )
    assert run.code != 0, "want a non-zero exit with AURO_MIGRATE_DATABASE_URL empty"
    assert "AURO_MIGRATE_DATABASE_URL" in run.output, (
        f"want the error to name AURO_MIGRATE_DATABASE_URL, got:\n{run.output}"
    )


@pytest.mark.acceptance
@pytest.mark.parametrize("name", GATEWAY_VALUES)
def test_a_missing_gateway_value(name: str) -> None:
    run = compose(
        "--env-file", DAE_ENV, "-f", DAE_COMPOSE, "config", "-q", env={name: ""}
    )
    assert run.code != 0, f"want a non-zero exit with {name} empty"
    assert name in run.output, f"want the error to name {name}, got:\n{run.output}"


@pytest.mark.acceptance
def test_a_missing_authorizer_value() -> None:
    run = compose(
        "--env-file",
        DAE_ENV,
        "-f",
        DAE_COMPOSE,
        "config",
        "-q",
        env={"AURO_AUTHORIZER_DATABASE_URL": ""},
    )
    assert run.code != 0, "want a non-zero exit with AURO_AUTHORIZER_DATABASE_URL empty"
    assert "AURO_AUTHORIZER_DATABASE_URL" in run.output, (
        f"want the error to name AURO_AUTHORIZER_DATABASE_URL, got:\n{run.output}"
    )


@pytest.mark.acceptance
@pytest.mark.parametrize("name", UAT_IDENTITY_VALUES)
def test_a_missing_uat_identity_value(name: str) -> None:
    run = compose(
        "--env-file", UAT_ENV, "-f", UAT_COMPOSE, "config", "-q", env={name: ""}
    )
    assert run.code != 0, f"want a non-zero exit with {name} empty"
    assert name in run.output, f"want the error to name {name}, got:\n{run.output}"


@pytest.mark.acceptance
@pytest.mark.parametrize(("env_file", "file"), BOTH_FILES)
def test_every_value_is_documented(env_file: str, file: str) -> None:
    run = compose("--env-file", env_file, "-f", file, "config", "-q")
    assert run.code == 0, f"{file} with {env_file}: want exit 0, got:\n{run.output}"


@pytest.mark.acceptance
@pytest.mark.parametrize(("env_file", "file"), BOTH_FILES)
def test_the_registry_waits_for_the_migrations(env_file: str, file: str) -> None:
    config = compose_config(env_file, file)
    migrate = service(config, "migrate", file)
    registry = service(config, "registry", file)

    assert "auro-registry" in str(migrate.get("image")) and migrate.get(
        "image"
    ) == registry.get("image"), (
        f"want migrate on the registry's image, got {migrate.get('image')!r} and {registry.get('image')!r}"
    )
    assert words(migrate.get("command")) == "-migrate", (
        f"migrate's command is {migrate.get('command')!r}"
    )
    assert migrate.get("entrypoint") is None, (
        f"migrate has an entrypoint of its own, {migrate.get('entrypoint')!r}, so /registry doesn't run -migrate"
    )
    assert migrate.get("pull_policy") == "always", (
        f"migrate's pull_policy is {migrate.get('pull_policy')!r}"
    )
    assert migrate.get("restart") == "no", (
        f"migrate's restart is {migrate.get('restart')!r}"
    )
    condition = ((registry.get("depends_on") or {}).get("migrate") or {}).get(
        "condition"
    )
    assert condition == "service_completed_successfully", (
        f"registry waits on migrate with {condition!r}"
    )
    for name, definition in (config.get("services") or {}).items():
        carries = "AURO_MIGRATE_DATABASE_URL" in environment(definition)
        assert carries == (name == "migrate"), (
            f"service {name}: carries AURO_MIGRATE_DATABASE_URL is {carries}"
        )


@pytest.mark.acceptance
def test_the_authorizers_service() -> None:
    probe = "postgres://auro_authorizer:probe-29@postgres.northwind.test:5432/auro?sslmode=require"
    config = compose_config(
        DAE_ENV, DAE_COMPOSE, env={"AURO_AUTHORIZER_DATABASE_URL": probe}
    )
    authorizer = service(config, "authorizer", DAE_COMPOSE)

    want = image_beside_registry(config, DAE_COMPOSE, "auro-authorizer")
    assert authorizer.get("image") == want, (
        f"authorizer's image is {authorizer.get('image')!r}, want {want!r}"
    )
    assert authorizer.get("pull_policy") == "always", (
        f"pull_policy is {authorizer.get('pull_policy')!r}"
    )
    assert authorizer.get("restart") == "unless-stopped", (
        f"restart is {authorizer.get('restart')!r}"
    )
    assert environment(authorizer).get("DATABASE_URL") == probe, (
        "authorizer's DATABASE_URL isn't the value of AURO_AUTHORIZER_DATABASE_URL"
    )
    check = words((authorizer.get("healthcheck") or {}).get("test"))
    assert "/authorizer -readycheck" in check, f"authorizer's healthcheck is {check!r}"
    assert authorizer.get("stop_grace_period") == "30s", (
        f"stop_grace_period is {authorizer.get('stop_grace_period')!r}"
    )
    assert not authorizer.get("ports"), (
        f"authorizer publishes {authorizer.get('ports')}"
    )
    assert "9090" in exposed(authorizer), (
        f"authorizer exposes {sorted(exposed(authorizer))}, want 9090"
    )


@pytest.mark.acceptance
def test_uat_has_no_keycloak_and_no_secret_for_sign_in() -> None:
    config = compose_config(UAT_ENV, UAT_COMPOSE)
    services = config.get("services") or {}
    assert "keycloak" not in services, "coolify.uat.yaml has a keycloak service"
    for name, definition in services.items():
        held = [v for v in environment(definition) if v.startswith("KEYCLOAK_")]
        assert not held, f"service {name} has {held}"
    registry = service(config, "registry", UAT_COMPOSE)
    secrets = [v for v in environment(registry) if v.endswith("_SECRET")]
    assert not secrets, f"registry has {secrets}"
    issuers = environment(registry).get("AURO_ISSUERS_FILE")
    assert issuers == "/etc/auro/issuers.entra.yaml", (
        f"registry's AURO_ISSUERS_FILE is {issuers!r}"
    )


@pytest.mark.acceptance
@pytest.mark.parametrize(("env_file", "file"), BOTH_FILES)
def test_the_bots_service(env_file: str, file: str) -> None:
    config = compose_config(env_file, file)
    bot = service(config, "teams-bot", file)

    want = image_beside_registry(config, file, "auro-teams-bot")
    assert bot.get("image") == want, (
        f"teams-bot's image is {bot.get('image')!r}, want {want!r}"
    )
    assert bot.get("pull_policy") == "always", (
        f"teams-bot's pull_policy is {bot.get('pull_policy')!r}"
    )
    assert bot.get("restart") == "unless-stopped", (
        f"teams-bot's restart is {bot.get('restart')!r}"
    )
    assert not bot.get("ports"), f"teams-bot publishes {bot.get('ports')}"
    assert exposed(bot) == {"3978", "8080"}, (
        f"teams-bot exposes {sorted(exposed(bot))}, want 3978 and 8080"
    )
    healthcheck = bot.get("healthcheck") or {}
    assert not healthcheck.get("disable"), "teams-bot's healthcheck is disabled"
    assert "/healthz" in words(healthcheck.get("test")), (
        f"teams-bot's healthcheck is {healthcheck.get('test')!r}"
    )
    for name, definition in (config.get("services") or {}).items():
        holds = "TEAMS_BOT_CLIENT_SECRET" in environment(definition)
        assert holds == (name == "teams-bot"), (
            f"service {name}: holds TEAMS_BOT_CLIENT_SECRET is {holds}"
        )


@pytest.mark.acceptance
@pytest.mark.parametrize(("env_file", "file"), BOTH_FILES)
def test_the_bots_values_are_optional(env_file: str, file: str) -> None:
    run = compose(
        "--env-file",
        env_file,
        "-f",
        file,
        "config",
        "-q",
        env={name: "" for name in BOT_VALUES},
    )
    assert run.code == 0, (
        f"{file} with the bot's five values empty: want exit 0, got:\n{run.output}"
    )


@pytest.mark.acceptance
@pytest.mark.parametrize(
    ("env_file", "file", "names"),
    [
        pytest.param(
            DAE_ENV,
            DAE_COMPOSE,
            (
                "migrate",
                "registry",
                "authorizer",
                "keycloak",
                "connect",
                "evidence",
                "redact",
                "agentgateway",
                "teams-bot",
            ),
            id="coolify.yaml",
        ),
        pytest.param(
            UAT_ENV,
            UAT_COMPOSE,
            (
                "migrate",
                "registry",
                "authorizer",
                "connect",
                "evidence",
                "redact",
                "teams-bot",
            ),
            id="coolify.uat.yaml",
        ),
    ],
)
def test_every_named_service_pulls_on_every_deploy(
    env_file: str, file: str, names: tuple[str, ...]
) -> None:
    """Not a scenario: the requirement's "SHALL each pull on every deploy", over the
    services it says each file runs. It refuses no others, because services join
    both files as their tickets land."""
    config = compose_config(env_file, file)
    services = config.get("services") or {}
    missing = [name for name in names if name not in services]
    assert not missing, f"{file} doesn't run {missing}"
    lax = {
        name: services[name].get("pull_policy")
        for name in names
        if services[name].get("pull_policy") != "always"
    }
    assert not lax, f"{file}: these don't pull on every deploy: {lax}"
