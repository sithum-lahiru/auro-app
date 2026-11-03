# Database (ADR-004, AURO-67): the bootstrap, goose migrations and the Northwind
# seed, against the local stack's Postgres. Values come from .env at the repo
# root, read by Compose rather than sourced, so .env is never run as shell code.

.PHONY: db-migrate db-reset migration-renumber

db-migrate: .env ## Run pending migrations against the local database
	@AURO_MIGRATE_DATABASE_URL="$$($(COMPOSE) config --environment | sed -n 's/^AURO_MIGRATE_DATABASE_URL=//p' | tail -n 1)" \
		go run ./cmd/registry -migrate

db-reset: .env ## Rebuild the local database from migrations and seed data
	@scripts/db-reset.sh

migration-renumber: ## Move this branch's migrations to the current time
	@scripts/migration-renumber.sh
