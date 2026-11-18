# Tasks: AURO-117 the fictional case system's MCP server

Two groups, as stacked sub PRs into `AURO-117/sabesan/Case-System`. Group 1 needs nothing from anyone, so it lands first, before Fri 20 Nov's laptop checkpoint. Group 2 follows it. AURO-62's #255, which it builds on, is on `develop` since 16 Nov. Thu 26 Nov is the freeze.

## 1. The server on a laptop (`-Laptop`, about 500 lines)

- [x] 1.1 `demo/northwind/case-system/`: the handler, the three tools and the fictional cases, as design.md, using the standard library only
- [x] 1.2 Unit tests for each `case-system` scenario marked "(unit test)"
- [x] 1.3 `deploy/case-system/Dockerfile`, and `case-system` in `make/images.mk`'s `DAE_IMAGES` with its comment, and `/deploy/case-system` in `.github/dependabot.yml`'s Docker `directories`
- [x] 1.4 `deploy/compose/compose.yaml`: the `case-system` service, built from the checkout, with no `ports`. Check: the laptop stack scenario, and repo-scaffolding's "up on a laptop" lists `case-system` running. The full `make up` is 1.8's
- [x] 1.5 `ci.yml` builds `image-case-system`, and its `images` filter gains `demo/northwind/case-system/**`. `deploy.yml` builds it too, and its check expects 10 images
- [x] 1.6 `deploy/compose/README.md`: a line naming the case system, its address and that it holds fictional data only
- [x] 1.7 `docs/DEPLOYMENT.md`: "All nine images are pushed" becomes ten
- [x] 1.8 On a laptop, `make up`, then from inside the network: `initialize`, `tools/list` and the three calls with `curl`. Put the output on the sub PR
- [x] 1.9 `make check` is green. If the group goes over 600 lines, split 1.3 to 1.7 into their own sub PR

## 2. DAE and UAT (`-Coolify`, about 40 lines)

- [x] 2.1 Merge `develop` into the feature branch, so the group starts from the current Coolify files and their check. Done on 17 Nov, before group 1 (11d2783)
- [x] 2.2 The same `case-system` service in `coolify.yaml` and `coolify.uat.yaml`. Check: the Coolify files scenario
- [x] 2.3 `docs/DEPLOYMENT.md`: UAT pulls eight images, the case system included, and a rollback note that a tag from before AURO-117 has no `auro-case-system`, so a deploy pinned to one fails. Its "A reset drops" table gains the case system's notes, because its container restarts. The rollback scenario's example in deploy-flow is `auro-case-system`
- [x] 2.4 `make check` is green
- [ ] 2.5 After the merge, on DAE: from the `connect` container, `tools/list` straight to `http://case-system:8090/mcp`. Then tell Thahsan, so AURO-114's DAE walkthrough can run

## 3. Close

- [x] 3.1 Record Thahsan's answer on the tier in `proposal.md`
- [x] 3.2 Merge `develop`, then `/self-review`
- [ ] 3.3 The final PR into `develop` archives this change, and says that the UAT beats run under AURO-122 and AURO-114's task 2.5
