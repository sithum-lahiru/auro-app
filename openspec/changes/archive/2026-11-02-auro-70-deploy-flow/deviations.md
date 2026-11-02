# Deviations: AURO-70 deploy flow to DAE

- **Low.** The `ci-gates` spec said CI's SBOM covers "all seven images". Scanning `auro-keycloak` in CI makes eight, which the plan's blast radius missed, so this change carries a delta that corrects the scenario.
- **Low.** `deploy.yml` has one step the design's six don't list: it checks every required value before the build. A rehearsal showed that a missing Coolify URL failed only after the push, leaving the environment tag moved on a run that never reached Coolify.
