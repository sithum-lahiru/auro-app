# Contracts (ADR-014, ADR-004): TypeSpec is the source for the Auro API and
# buf builds the Authorizer's decision contract, agentgateway's vendored
# ExtMCP contract and OpenTelemetry's vendored OTLP logs contract. `generate`
# runs the generators in dependency order;
# `check-generated` runs them again and fails on any difference.
# `check-breaking` holds the .proto to growing only.
CHECKS += check-generated check-breaking

OPENAPI := api/openapi/openapi.yaml
# The branch is compared with where it left develop, so only its own diff
# counts, and a field it added can still change before it reaches develop.
BREAKING_BASE ?= origin/develop

.PHONY: generate generate-api generate-go generate-console generate-python generate-proto check-generated check-breaking

generate: generate-api generate-go generate-sql generate-console generate-python generate-proto ## Regenerate everything from TypeSpec, .proto and each area's queries.sql

generate-api:
	@echo "==> tsp compile"
	@test -d node_modules || yarn install --immutable
	@yarn workspace auro-api run build

generate-go:
	@echo "==> oapi-codegen"
	@go tool oapi-codegen -config api/oapi-codegen.yaml $(OPENAPI)

generate-console:
	@echo "==> orval"
	@yarn workspace auro-console run generate
	@echo "==> route tree (vite build)"
	@$(MAKE) build-console

generate-python:
	@echo "==> datamodel-codegen"
	@$(UV) run datamodel-codegen \
		--input ../$(OPENAPI) --input-file-type openapi \
		--output models/src/auro_models/generated/__init__.py \
		--output-model-type pydantic_v2.BaseModel \
		--target-python-version 3.13 \
		--use-standard-collections --use-union-operator \
		--formatters ruff-format --disable-timestamp

generate-proto:
	@echo "==> buf"
	@buf lint proto
	@buf generate proto --template proto/buf.gen.yaml
	@buf generate third_party/agentgateway --template third_party/agentgateway/buf.gen.yaml
	@buf generate third_party/opentelemetry-proto --template third_party/opentelemetry-proto/buf.gen.yaml

check-generated: ## Contracts: regenerate and fail if a generated path differs
	@scripts/check-generated.sh

# buf's FILE rules come from proto/buf.yaml. A file or package the base doesn't
# have yet has nothing to break, so it passes.
check-breaking: ## Contracts: fail if proto/ breaks what develop already has
	@echo "==> buf breaking"
	@base=$$(git merge-base $(BREAKING_BASE) HEAD) && buf breaking proto --against ".git#ref=$$base,subdir=proto"
