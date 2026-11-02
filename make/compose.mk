# Local stack (ADR-006): Postgres 16 and Keycloak through Docker Compose.
# Values come from .env at the repo root, copied from deploy/.env.example.
COMPOSE := docker compose --env-file .env -f deploy/compose/compose.yaml

.PHONY: up down logs

up: .env ## Start the local stack and wait until every service is healthy
	@$(COMPOSE) up -d --wait

down: .env ## Stop the local stack; VOLUMES=1 drops the database too
	@$(COMPOSE) down $(if $(VOLUMES),--volumes)

logs: .env ## Follow the local stack's logs
	@$(COMPOSE) logs -f

.env:
	@echo "No .env at the repo root. Copy deploy/.env.example to .env and set the values." >&2
	@exit 1
