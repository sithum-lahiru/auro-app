# Go (ADR-004): one module at the root, go mod tidy, gofmt, go vet,
# golangci-lint, go test.
CHECKS += check-go
FMTS += fmt-go

GO_DIRS := cmd internal packs
GO_MODULE := github.com/Type-B-Digital/auro
# develop builds are 0.0.0-develop.<sha12> (ADR-003); the images set these too.
GO_VERSION ?= 0.0.0-develop.$(shell git rev-parse --short=12 HEAD)
GO_COMMIT ?= $(shell git rev-parse HEAD)
GO_LDFLAGS := -s -w -X $(GO_MODULE)/internal/buildinfo.Version=$(GO_VERSION) -X $(GO_MODULE)/internal/buildinfo.Commit=$(GO_COMMIT)

.PHONY: check-go fmt-go build-go generate-sql run-registry

check-go: ## Go: go mod tidy, gofmt, go vet, golangci-lint and go test
	@echo "==> go mod tidy"
	@if ! go mod tidy -diff; then echo "go.mod or go.sum is not tidy. Run: go mod tidy"; exit 1; fi
	@echo "==> gofmt"
	@unformatted=$$(gofmt -l $(GO_DIRS)); if [ -n "$$unformatted" ]; then echo "$$unformatted"; echo "Not gofmt-ed. Run: make fmt"; exit 1; fi
	@echo "==> go vet"
	@go vet ./...
	@echo "==> golangci-lint"
	@golangci-lint run ./...
	@echo "==> go test"
	@go test ./...

fmt-go:
	@gofmt -w $(GO_DIRS)

run-registry: .env ## Go: run the registry on 127.0.0.1:8080 with the values in .env
	@scripts/run-registry.sh

# Each area's queries.sql becomes its internal/queries package (ADR-028).
generate-sql:
	@echo "==> sqlc"
	@go tool sqlc generate

build-go: ## Go: build every binary into bin/ with version and commit set
	@mkdir -p bin
	@for cmd in $(notdir $(patsubst %/,%,$(dir $(wildcard cmd/*/main.go)))); do echo "==> bin/$$cmd"; go build -trimpath -ldflags '$(GO_LDFLAGS)' -o "bin/$$cmd" "./cmd/$$cmd"; done
