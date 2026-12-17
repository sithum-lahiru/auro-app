# Deploy: the two Coolify files, which must stay in step, and the OpenTofu under
# deploy/tofu, which a person applies and CI only formats, validates and scans.
CHECKS += check-deploy
FMTS += fmt-deploy

TOFU_DIR := deploy/tofu
# Each folder with a .tf file is a root module, such as deploy/tofu/uat.
TOFU_MODULES = $(sort $(dir $(wildcard $(TOFU_DIR)/*/*.tf)))

.PHONY: check-deploy fmt-deploy

check-deploy: ## Deploy: the Coolify files in step and Connect's config file, then tofu fmt, tofu validate and trivy config on deploy/tofu
	@echo "==> coolify files"
	@scripts/check-coolify-files.sh
	@echo "==> connect's config file"
	@scripts/check-connect-config.sh
	@echo "==> tofu fmt"
	@if ! tofu fmt -check -recursive $(TOFU_DIR); then echo "Not tofu fmt-ed. Run: make fmt"; exit 1; fi
	@for dir in $(TOFU_MODULES); do \
		echo "==> tofu validate $$dir"; \
		tofu -chdir="$$dir" init -backend=false -input=false -lockfile=readonly >/dev/null; \
		tofu -chdir="$$dir" validate; \
	done
	@echo "==> trivy config"
	@trivy config --quiet --exit-code 1 --severity HIGH,CRITICAL $(TOFU_DIR)

fmt-deploy:
	@tofu fmt -recursive $(TOFU_DIR)
