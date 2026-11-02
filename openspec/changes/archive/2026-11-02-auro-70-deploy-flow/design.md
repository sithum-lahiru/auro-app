# Design: AURO-70 deploy flow to DAE

ADR-003 sets the rules and Type B OS's `deploy.yml` is the model. Where this design differs from OS, it says why.

## Interfaces

No TypeSpec or `.proto` change. `/healthz` stays outside the contract. The operator-facing surfaces are:

```
registry -healthcheck          GET http://127.0.0.1:<ADDR port>/healthz, exit 0 on 200, else 1

deploy.yml  workflow_dispatch  environment: dae   deploy: true | false

scripts/ci/deploy-meta.sh <environment> <ref> <sha>      prints sha12= and version=, or refuses
scripts/ci/deploy-verify.sh <public-url> <issuer-url> <version>
```

## Shape

**The workflow.** `workflow_dispatch` only, `[self-hosted, Linux]`, `environment: ${{ inputs.environment }}`, one run per environment with no cancel, `permissions: contents: read`, 45-minute timeout. It uses only the checkout, mise and upload-artifact actions `ci.yml` already pins by SHA, so nothing new is trusted.

1. `deploy-meta.sh` refuses the run unless the ref fits the environment: `dae` needs `develop`, and any other environment needs `release-X.Y.Z` or `hotfix-X.Y.Z`. The version comes from the ref, as ADR-003 says: `0.0.0-develop.<sha12>` or `X.Y.Z`. So there is no version input.
2. `make images image-keycloak` with `IMAGE_TAG=<sha12>`, the version and commit, and `DOCKER_DEFAULT_PLATFORM=linux/amd64`. Exactly eight images must exist, or the run fails.
3. Syft writes one SPDX file per image, uploaded as `sbom-deploy-<sha12>` for 90 days. Trivy then gates each image on CRITICAL with `--ignore-unfixed`, the same flags as `ci.yml`, and nothing has been pushed yet.
4. `docker login --password-stdin` into a temporary `DOCKER_CONFIG`. Each image is pushed as `:<sha12>` and `:<version>`, then all are pushed as `:<environment>`, so a failed push leaves the moving tag alone.
5. With `deploy: true`, POST to Coolify with `curl --fail-with-body`. A missing URL fails the run rather than skipping, unlike OS, because a green run must mean DAE was asked. `deploy-verify.sh` then polls until `/healthz` reports this version and the discovery document reports the issuer, or fails after ten minutes.
6. An `always()` step removes this run's image tags and the temporary config.

Differences from OS: it builds with `make images` and pushes afterwards, because `build-push-action` cannot scan before it pushes. There is no `docker system prune`, because the hosts are persistent and shared, and AURO-69 hit the same issue. There is no GitHub Release: ADR-003 tags versions after they have run on Nexus, not on every DAE build.

**Keycloak.** `deploy/keycloak/Dockerfile` adds `config/keycloak/auro-realm.dae.json` to the upstream image by digest and sets `start --import-realm`. It is one more image, `auro-keycloak`, built by its own `image-keycloak` target. `make images` stays the seven shipped services, because clients bring their own provider (ADR-012). `ci.yml` builds and scans it too, so a broken realm file fails a PR, not a deploy.

The realm goes in an image because Coolify's way of mounting a repo file needs its Preserve Repository option, and its tracker reports failures in exactly this case: a compose file in a subfolder and a non-root container. An image also rolls back with `IMAGE_TAG` like everything else. The realm file holds placeholders only, so no secret enters the registry.

Keycloak gets its own `keycloak` database and login in the Coolify Postgres, with `KC_DB=postgres`, `KC_HOSTNAME` fixed to the auth domain, `KC_HTTP_ENABLED=true` and `KC_PROXY_HEADERS=xforwarded` behind Traefik.

The DAE realm differs from the local one in these ways only: `sslRequired: external`, its display name, `${AURO_PUBLIC_URL}` for the client's URLs, and `${KEYCLOAK_DAE_USER_PASSWORD}` for the users' credentials. It keeps the roles, the `auro-registry` client and the users' fixed UUIDs.

A throwaway Postgres and Keycloak on the pinned digests proved this setup: the realm imported in 16 seconds, the issuer came back as HTTPS, each placeholder resolved, the secret value signed in, and the literal placeholder did not. Trivy's gate passes on the upstream image.

**`deploy/compose/coolify.yaml`** is a Coolify Docker Compose resource on `develop`. It has `registry`, `keycloak`, `connect`, `evidence` and `redact`, each `registry.typeb-lab.online/auro-<svc>:${IMAGE_TAG:?}` with `pull_policy: always` and `restart: unless-stopped`. Required values use `${VAR:?message}` and `expose` replaces `ports`. Only `registry` and `keycloak` get domains, `auro-dae.typeb-lab.online` and `auro-dae-auth.typeb-lab.online`. Postgres is a native Coolify resource, reached with Connect To Predefined Network, and only Keycloak uses it today.

**Health.** Distroless has no shell, so the registry checks itself with `-healthcheck`. The Python services use `python -c` with `urllib`, and Keycloak uses the local bash check on port 9000.

**`docs/DEPLOYMENT.md`** is the short runbook: first-time setup in order, releasing, rollback, verification, and every value and where it lives.

## Data changes

None in Auro's schemas. Keycloak creates its own tables in its own database. DAE is disposable until Sprint 2.

## Test strategy

No locked tests (T1). Each scenario in `specs/` is a command or a scripted walkthrough, run locally with `/self-review`. On each sub PR, CI also runs the Go test, builds and scans the images, and runs actionlint over `deploy.yml`.

A `workflow_dispatch` workflow can only run once it is on the default branch, so the dispatch scenarios run after the final PR merges. Their results go on AURO-2 before it closes.

## Non-functional requirements

- **Performance.** N/A. No request-path code.
- **Security.** DAE is public, so no known password goes there: every secret is a Coolify secret variable, the realm file holds placeholders, and TLS is required for external clients. Nothing new is trusted in CI. Registry login does not outlive the run. Database credentials never reach the runner.
- **Accessibility.** N/A.
- **Privacy.** N/A. The realm holds fictional Northwind users only.

## Rollout and rollback

Order, in `docs/DEPLOYMENT.md`: set the GitHub values, merge, dispatch with `deploy: false` so the images exist, create the Postgres `keycloak` database, create the Compose resource and its domains, then dispatch with `deploy: true`.

Rollback is setting `IMAGE_TAG` in Coolify to an earlier `:<sha12>`, redeploying, and setting it back once a fix is pushed. Code rollback is reverting the final PR; nothing else depends on DAE yet.

## Observability

The workflow log and its step summary show the version, the three tags and the verify result. Every binary reports its version at `/healthz`. Coolify holds the container logs.

## Risks

- Keycloak's import runs after its "started" log line, and in one probe `/health/ready` passed while realm requests still answered 503. Low; `deploy-verify.sh` waits on the realm itself.
- `--import-realm` skips a realm that exists. So a later edit to the DAE realm file does not reach a running DAE, which was tested. Medium; the runbook says to change it in the admin console too, or drop the `keycloak` database while DAE is disposable.
- Two realm files can drift. Low; the design limits the DAE file to the differences above, and a spec scenario compares the identities in both files.
- Changing the auth domain later orphans every identity under the old issuer (AURO-71). Medium; `KC_HOSTNAME` is fixed from the first deploy.
- Dependabot bumps the Keycloak Dockerfile digest but not the one in `compose.yaml`. Low; the local stack moves by hand until Dependabot covers Compose files.
- The dispatch path can't run before merge. Medium; a bug there is fixed by a follow-up PR, and nothing else depends on it.

**If this is wrong, and how we would know.** Within an hour: the dispatch fails at a named step, or `deploy-verify.sh` times out because DAE didn't reach the new version. Either way Coolify keeps serving the previous tag or the run stays red. AURO-2 stays open until a dispatch passes.

## Stop and amend, specific to this plan

- Any secret, password or real domain credential in a repository file.
- Any new third-party action, or any trigger other than `workflow_dispatch`.
- Any service in `coolify.yaml` beyond the five listed.
- Any change to a contract, a schema or Auro's request path.

## I'm not sure about

Answers from Thahsan, 2 November 2026:

- **Registry disk space.** Assumed to be enough for eight images with three tags per deploy. Nothing prunes old tags, and nobody has measured it.
- **Architecture.** Thahsan assumed the runner and the Contabo server match. CI logs show the runner is x86_64, and Type B's Coolify on Contabo already runs OS's amd64-only image.
- **Keycloak.** The first-suggested design stands: a DAE realm file, production mode, its own database, and passwords from a Coolify secret. Baking the realm into an image was not discussed and is open to challenge; the alternative is Coolify's Preserve Repository option.

- **Keycloak's admin console.** It is reachable on the public auth domain, protected only by the admin password. Accepted for DAE, which holds fictional users.
- **Northwind passwords.** One shared Coolify secret sets all three users' passwords. Accepted for DAE.
