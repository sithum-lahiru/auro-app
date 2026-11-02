# Console (ADR-015, ADR-016): a Yarn 4 workspace at the repo root, Biome, tsc,
# Vitest and Vite. The build lands in internal/console/dist for the registry
# binary to embed; Vite empties that folder, so the .gitkeep is put back.
CHECKS += check-console
FMTS += fmt-console

CONSOLE_DIST := internal/console/dist

.PHONY: check-console fmt-console build-console e2e

check-console: ## Console: yarn install --immutable, biome ci, tsc --noEmit, vitest run and vite build
	@echo "==> yarn install"
	@yarn install --immutable
	@echo "==> biome ci"
	@yarn biome ci console
	@echo "==> tsc"
	@yarn workspace auro-console run typecheck
	@echo "==> vitest"
	@yarn workspace auro-console run test
	@echo "==> vite build"
	@$(MAKE) build-console

fmt-console:
	@yarn biome check --write console

build-console: ## Console: build into internal/console/dist
	@yarn workspace auro-console run build
	@touch $(CONSOLE_DIST)/.gitkeep

e2e: ## Console: Playwright smoke tests against the Vite dev server (local only; installs Chromium once)
	@yarn workspace auro-console exec playwright install chromium
	@yarn workspace auro-console run e2e
