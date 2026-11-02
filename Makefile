# Root Makefile. Each concern lives in make/*.mk and this file only wires them.
# CI, git hooks and the Claude skills run these targets, so they are the one
# interface (CLAUDE.md). Run `make` to list them.
SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c
MAKEFLAGS += --no-builtin-rules --no-print-directory
.DEFAULT_GOAL := help

# Each make/*.mk file appends its targets to CHECKS and FMTS.
CHECKS :=
FMTS :=
include make/*.mk

.PHONY: help check fmt check-branch

help: ## List the targets
	@grep -hE '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | sort | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

check: $(CHECKS) ## Lint, types and unit tests for every language, the same as a sub PR's CI

fmt: $(FMTS) ## Format every language

check-branch: ## Check the branch name against ADR-003
	@scripts/check-branch.sh
