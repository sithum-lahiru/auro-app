# Python (ADR-005): one uv workspace under python/, ruff, pyright and pytest.
# uv runs with --directory so every target works from the repo root.
CHECKS += check-python
FMTS += fmt-python

UV := uv --directory python
# check-python syncs once with the lock, then runs each tool without re-syncing.
UV_RUN := $(UV) run --no-sync

.PHONY: check-python fmt-python teams-app

check-python: ## Python: uv sync, ruff check, ruff format, pyright and pytest for every service
	@echo "==> uv sync"
	@$(UV) sync --locked --all-packages
	@echo "==> ruff check"
	@$(UV_RUN) ruff check .
	@echo "==> ruff format"
	@$(UV_RUN) ruff format --check .
	@echo "==> pyright"
	@$(UV_RUN) pyright
	@echo "==> pytest"
	@$(UV_RUN) pytest

fmt-python:
	@$(UV) run ruff format .
	@$(UV) run ruff check --fix .

# Three values come from the environment, so no tenant's id is in the repo. The zip
# lands in bin/, which git ignores.
teams-app: ## Teams bot: write bin/teams-app.zip from TEAMS_APP_ID, TEAMS_BOT_CLIENT_ID and TEAMS_APP_SITE_URL
	@$(UV_RUN) python teams-bot/teams-app/package.py $(CURDIR)/bin/teams-app.zip
