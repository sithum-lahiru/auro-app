Tier: T1

# AURO-117: the fictional case system's MCP server

Plane: AURO-117. Author: Sabesan (`sabesan`).

## Problem

AURO-114's MCP route sends the gateway's tool calls to one upstream server, the Northwind Housing Agency's case system. AURO-114 doesn't build it (Thahsan, 13 Nov). Its design.md, "What AURO-117 builds to", fixes the contract, and its locked tests run against a stub. Until the real server is in `compose.yaml`, AURO-114's laptop walkthrough can't run: a `tools/list` fails because the target can't be reached. AURO-107's three demo beats also need `send_case_file` to exist.

Who has it: AURO-114 (Thahsan), AURO-107 (Sabesan), and Demo 1's three beats. Why now: the Fri 20 Nov checkpoint is the three beats on a laptop, and the freeze is Thu 26 Nov.

Tier T1 (the ticket's tier): a fictional upstream server, with no contract, schema or Auro request-path change. It does change two locked requirements, because the image count goes up by one: deploy-flow's "Images are gated before they are pushed" (nine becomes ten) and ci-gates' "Images are built, inventoried and scanned". It also changes repo-scaffolding's "The local stack starts with one command", because `make up` now starts the case system, built from the checkout like the Authorizer, and the example in deploy-flow's rollback scenario. Both came up in `/plan-review` after Thahsan's answer. **Thahsan confirmed T1 on 16 Nov:** the locked image lists only rule out T0 and need deltas, which this plan has, and the server isn't on Auro's request path and doesn't change AURO-114's contract.

## Non-goals

- **The gateway's route, its config and the Authorizer's checks.** AURO-114, AURO-25 and AURO-107.
- **The seed's tools and rules.** AURO-107 seeds the three tools under connector `case-system`: planned in #233, and seeded by #303 on AURO-107's feature branch.
- **The UAT beats.** They need the demo tenant, so they run under AURO-122 and AURO-114's task 2.5, not here (Thahsan's plan, 16 Nov).
- **Authentication, sessions, prompts, resources or server-initiated requests.** The contract rules them out.
- **Persistence.** State lives in memory, and a restart returns the server to the demo's starting state. A UAT reset clears the notes only because `scripts/uat-reset.sh` stops and starts every container in the Compose project (steps 4 and 8), this one included. design.md says so, and group 2 adds it to `docs/DEPLOYMENT.md`'s "A reset drops" table.
- **Shipping it to clients.** It's a Type B demo image, built beside `keycloak` and `agentgateway`, not one of the seven shipped images.

## Blast radius

| Kind | Touched |
|---|---|
| Code | New `demo/northwind/case-system/` (Go `main` package, standard library only) |
| Image | New `auro-case-system`, from `deploy/case-system/Dockerfile`, a `DAE_IMAGES` entry in `make/images.mk` |
| Workflows | `.github/workflows/ci.yml` and `deploy.yml` build `image-case-system`; `deploy.yml`'s count goes from 9 to 10. `.github/dependabot.yml` watches `/deploy/case-system` |
| Compose | `case-system` in `deploy/compose/compose.yaml`, then in `coolify.yaml` and `coolify.uat.yaml` |
| Docs | `deploy/compose/README.md`; `docs/DEPLOYMENT.md`'s image counts (ten pushed, and eight pulled by UAT), its rollback notes and its "A reset drops" table |
| Specs | New `case-system`; MODIFIED `deploy-flow` (the image count, and the rollback example), `ci-gates` and `repo-scaffolding` (`make up`) |
| Tables, endpoints, jobs, flags | None in Auro |

## Clashes with other plans

- **AURO-62 (Kasun, #255)** added `coolify.uat.yaml` and the "two Coolify files stay in step" check. It's on `develop` since 16 Nov, so group 2 only needs a `develop` merge. Its plan is archived, so its design.md's "nine images" (line 48) stays as history, and `docs/DEPLOYMENT.md`'s counts are the live ones this change updates. Thahsan told Kasun on 16 Nov, with the rollback note.
- **AURO-114** needs `case-system` in `compose.yaml` for its task 1.3 and its laptop walkthrough. Group 1 gives it that. Its #305 also adds a section to `deploy/compose/README.md`, which task 1.6 edits, and its tasks 1.4 and 2.3 edit `docs/DEPLOYMENT.md` and `coolify.uat.yaml`.
- **AURO-122** (no plan yet) puts the gateway on UAT. That changes the same "UAT pulls …" sentence, eight to nine, and drops `agentgateway` from `scripts/check-coolify-files.sh`'s DAE-only list. Whoever lands second recounts.
- **AURO-123 (Kasun, #316)** may fix the UAT sections of `docs/DEPLOYMENT.md`, and already names this plan, with the rollback note.
- **AURO-28**'s task 5.5 adds the Teams bot's values to both Coolify files.

All of these are merge conflicts only, but the image counts are the one place a clean merge can still be wrong, so whoever merges second checks them. AURO-8, AURO-64 and AURO-76 are on `develop` now (#293, #300, #286).
