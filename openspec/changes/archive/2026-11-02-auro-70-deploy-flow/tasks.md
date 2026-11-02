# Tasks: AURO-70 deploy flow to DAE

Foundations first. Each group is one sub PR into `AURO-70/mthahzan/DeployFlow`, under 600 changed lines excluding lockfiles and generated paths. Branch suffixes follow ADR-003.

## 1. Images (`-Images`)

- [x] `-healthcheck` on `cmd/registry` with a test for 200, non-200 and connection refused; note it in `cmd/registry/README.md`
- [x] `config/keycloak/auro-realm.dae.json`, differing from the local realm only in the ways the design lists
- [x] `deploy/keycloak/Dockerfile` on the upstream digest; `image-keycloak` in `make/images.mk`, outside `images`
- [x] `ci.yml` builds `image-keycloak` in the `images` job, and its filter gains `config/keycloak/**`; Dependabot's docker directories gain `/deploy/keycloak`
- [x] The health-flag and DAE-realm scenarios pass

## 2. Workflow (`-Workflow`)

- [x] `scripts/ci/deploy-meta.sh` and `scripts/ci/deploy-verify.sh`
- [x] `.github/workflows/deploy.yml`: the six steps in the design, with no action beyond those in `ci.yml`
- [x] The dispatch-only, pinned-action and `deploy-meta.sh` scenarios pass, actionlint is green, and `deploy-verify.sh` passes against a local registry and fails on a wrong version

## 3. Coolify (`-Coolify`)

- [x] `deploy/compose/coolify.yaml` and `deploy/compose/coolify.env.example` with placeholders only
- [x] `docs/DEPLOYMENT.md`: first-time setup in order, releasing, rollback, verification, and every value and where it lives
- [x] `README.md` links the runbook
- [x] The compose-file scenarios pass

## 4. Close

- [x] `/self-review`; the final PR into `develop` archives this change

## 5. After merge, by hand

These can only run with `deploy.yml` on `develop`. Results go on AURO-2.

- [ ] Thahsan: repo secrets `REGISTRY_USERNAME` and `REGISTRY_PASSWORD`
- [ ] Dispatch with `deploy: false`; the clean-build and wrong-branch scenarios pass
- [ ] Thahsan: Coolify Postgres 16 with the `keycloak` database and login, the Compose resource, its environment, both domains and DNS
- [ ] Thahsan: `dae` environment with `COOLIFY_API_TOKEN`, `COOLIFY_WEBHOOK_URL`, `AURO_PUBLIC_URL` and `KEYCLOAK_PUBLIC_URL`, because the webhook needs the resource's UUID
- [ ] Dispatch with `deploy: true`; the DAE and rollback scenarios pass
- [ ] AURO-2's description and sub-items updated in Plane, then closed
