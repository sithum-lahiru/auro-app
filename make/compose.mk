# Local stack (ADR-006): Postgres 16, Keycloak, Ollama and agentgateway through
# Docker Compose, plus the OTel collector and Langfuse with OBSERVE=1.
# Values come from .env at the repo root, copied from deploy/.env.example.
COMPOSE := docker compose --env-file .env -f deploy/compose/compose.yaml
PROFILES := $(if $(OBSERVE),--profile observe)

.PHONY: up down logs

up: .env ## Start the local stack and wait until every service is healthy; OBSERVE=1 adds Langfuse
	@$(COMPOSE) $(PROFILES) up -d --wait

# down always names the observe profile, so it stops Langfuse too.
down: .env ## Stop the local stack, Langfuse included; VOLUMES=1 drops the data too
	@$(COMPOSE) --profile observe down $(if $(VOLUMES),--volumes)

logs: .env ## Follow the local stack's logs; OBSERVE=1 includes Langfuse
	@$(COMPOSE) $(PROFILES) logs -f

.env:
	@echo "No .env at the repo root. Copy deploy/.env.example to .env and set the values." >&2
	@exit 1
