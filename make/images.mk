# Images (ADR-006): one Dockerfile beside each shipped service, built from the
# repo root and tagged for Type B's registry. Nothing here pushes; the deploy
# workflow does (AURO-70). The CLI ships through GoReleaser, not as an image.
REGISTRY := registry.typeb-lab.online
IMAGE_TAG ?= dev
GO_IMAGES := authorizer registry hooks
PY_IMAGES := connect evidence redact teams-bot
IMAGES := $(GO_IMAGES) $(PY_IMAGES)

.PHONY: images $(addprefix image-,$(IMAGES))

images: $(addprefix image-,$(IMAGES)) ## Build the seven images as registry.typeb-lab.online/auro-<svc>:dev

# image-<svc> builds one image, such as image-registry. A static pattern rule,
# because make never applies an implicit rule to a .PHONY target.
$(addprefix image-,$(IMAGES)): image-%:
	@echo "==> $(REGISTRY)/auro-$*:$(IMAGE_TAG)"
	@docker build \
		--file $(if $(filter $*,$(GO_IMAGES)),cmd/$*/Dockerfile,python/$*/Dockerfile) \
		--build-arg VERSION=$(GO_VERSION) --build-arg COMMIT=$(GO_COMMIT) \
		--tag $(REGISTRY)/auro-$*:$(IMAGE_TAG) .
