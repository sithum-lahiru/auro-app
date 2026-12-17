Tier: T1

# AURO-126: Connect's config file on DAE and UAT

Plane: AURO-126. Author: Kasun (`kasun`). Reviewer: Thahsan. It merges before Friday 18 Dec's 0.8.0 cut. If it misses that, it goes in 0.8.1 on 4 or 5 Jan.

## Problem

Connect (AURO-76) runs on DAE and UAT but reads nothing. Its config file names the tenant's sites, so it isn't in the repo or the image, and nothing puts it in the container. So `CONNECT_CONFIG` stays empty. A Coolify file mount would need a `content:` key on the volume, and `docker compose config` refuses that. The locked deploy tests run that command and want exit 0.

Why now: the 8 Jan demo shows Copilot activity read live as Maya, and Thahsan chose on 16 Dec to run it from UAT, not a laptop. So Connect must read the demo tenant there. He widened AURO-126 to UAT the same day, so the ticket is done when Connect reads the tenant on UAT too (task 3.3, after the merge).

Tier T1: two deploy files, an env example, a check script and the docs. There's no contract, schema, endpoint or request-path change, and Connect's code doesn't change. One requirement is added to `deploy-flow`. The locked "Coolify's compose file fails loudly" and "The two Coolify files stay in step" don't change. Their suites must pass, or fail only as they already do on the merge base: AURO-67's fails on `develop` at 0fe9aaf7 before this change (task 3.1).

## Non-goals

- Changing Connect's code or its config format. `pem = "${CONNECT_CERTIFICATE}"` stays as AURO-76 built it.
- Making the certificates and setting the tenant's values. Thahsan makes DAE's and UAT's certificates, uploads them, and sets them in Coolify (16 Dec).
- Holding the merge for UAT. Turning Connect on there is configuration once a release carries this, by the same steps (task 3.3).

## Blast radius

| Kind | Touched |
|---|---|
| Deploy | `deploy/compose/coolify.yaml` and `coolify.uat.yaml`: a top-level `configs.connect_config`, which `connect` mounts at `/etc/auro/connect.toml`. `coolify.env.example`: `CONNECT_CONFIG_TOML`, and `CONNECT_CONFIG`'s comment names the path |
| Scripts | New `scripts/check-connect-config.sh`, run by `make check-deploy` (`make/deploy.mk`), so CI's `deploy` job runs it |
| Docs | `docs/DEPLOYMENT.md`, "Connect on DAE": the open step 3 becomes the steps, for DAE and UAT |
| Specs | `deploy-flow`: one requirement added |
| Code, contracts, tables, endpoints, jobs | None |

Clashes: AURO-212's `ClaudeActivity` (Piyal, no final PR yet) adds two variables to `connect`'s environment in both files and in `coolify.env.example`. It also changes "all eight Connect values" in "Connect on DAE". Those are different lines, apart from that count, which whichever lands second updates. No other plan in flight touches the Coolify files.
