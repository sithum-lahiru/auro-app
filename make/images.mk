# Images (ADR-006): one Dockerfile beside each shipped service, built from the
# repo root and tagged for Type B's registry. Nothing here pushes; the deploy
# workflow does (AURO-70). The CLI ships through GoReleaser, not as an image.
REGISTRY := registry.typeb-lab.online
IMAGE_TAG ?= dev
GO_IMAGES := authorizer registry hooks
PY_IMAGES := connect evidence redact teams-bot
IMAGES := $(GO_IMAGES) $(PY_IMAGES)
# Images only Type B's own environments run, DAE and UAT, so `images` leaves them
# out, and CI and the deploy workflow name them. Keycloak, because clients bring
# their own identity provider (ADR-012). agentgateway, the pinned upstream image
# plus this repo's config (ADR-018), because how a client deployment gets its
# gateway config isn't decided yet. case-system, the Northwind Housing Agency's
# fictional case system that AURO-114's route reaches (AURO-117), because it's the
# demo client's system, not Auro's.
DAE_IMAGES := keycloak agentgateway case-system

.PHONY: images $(addprefix image-,$(IMAGES) $(DAE_IMAGES))

images: $(addprefix image-,$(IMAGES)) ## Build the seven images as registry.typeb-lab.online/auro-<svc>:dev

# image-<svc> builds one image, such as image-registry. A static pattern rule,
# because make never applies an implicit rule to a .PHONY target.
$(addprefix image-,$(IMAGES) $(DAE_IMAGES)): image-%:
	@echo "==> $(REGISTRY)/auro-$*:$(IMAGE_TAG)"
	@docker build \
		--file $(if $(filter $*,$(GO_IMAGES)),cmd/$*,$(if $(filter $*,$(PY_IMAGES)),python/$*,deploy/$*))/Dockerfile \
		--build-arg VERSION=$(GO_VERSION) --build-arg COMMIT=$(GO_COMMIT) \
		--tag $(REGISTRY)/auro-$*:$(IMAGE_TAG) .
