Tier: T1

# AURO-150: The intake agent's demo client

Plane: AURO-150. Author: Sabesan (`sabesan`). The fallback that AURO-122's decision 5 leaves to "a ticket of its own".

## Problem

Demo 1's gate is Mon 23 Nov. If the Applicant helper (AURO-133) can't call the case system's tools through UAT's gateway by then, the demo switches to the Northwind intake agent (Thahsan, 17 Nov). Today the intake agent is an identity with nothing behind it: a Keycloak client, an Entra app with a certificate (AURO-122 task 1.6), a seed row and rules. Every call so far has been a hand-written `curl` (`deploy/compose/README.md:89-130`). Without a client, there's no fallback to switch to.

Tier T1: a new command-line client in the uv workspace. It calls the gateway's MCP route like any other agent, so it adds nothing to the request path. It changes no contract, schema, rule, seed, gateway config or case system. Its two pins, `httpx==0.28.1` and `azure-identity==1.27.0`, are already exact pins in `connect`, so `uv.lock` gains no new package.

## Non-goals

- A model call or a chat loop. The beats are scripted tool calls.
- Any change to the rules, the seed, the gateway's config or the case system. If the fallback needs one, stop and raise it on AURO-122, whose plan names that as a reason to amend.
- Any credential beyond AURO-122 task 1.6's certificate on UAT, and the Keycloak client secret on DAE and laptops.
- Changing `demo/northwind/WALKTHROUGH.md`'s script. The fallback's lines are DM-004's (Chamika).
- The arguments fingerprint on the MCP route (AURO-149), and enforcing a match (AURO-130).

## Blast radius

| Kind | Touched |
|---|---|
| Python | New member `python/intake-agent/` (`auro_intake_agent`), with a `README.md` for the presenter |
| Python | `python/pyproject.toml`: the workspace's `members`, ruff's `known-first-party`, pyright's `include`, pytest's `testpaths`, and the comments that say the members are "services" and that "four services" have `tests/test_health.py` |
| Python | `python/uv.lock`: the new member only |
| Images | `python/connect/Dockerfile`, `python/evidence/Dockerfile`, `python/redact/Dockerfile` and `python/teams-bot/Dockerfile`: one `COPY python/intake-agent/pyproject.toml intake-agent/` line each, beside the other members'. Each copies every member's `pyproject.toml` by name, then runs `uv sync --locked`, which fails on a workspace with a member missing (Thahsan, #376, S1). The client ships no image, so `make/images.mk`'s `PY_IMAGES` doesn't change |
| Docs | `python/CLAUDE.md:3`, the root `CLAUDE.md`'s repo map (`:14`) and `README.md:42`, which list the workspace's members |
| Specs | New capability `intake-agent-client` |
| Modules, tables, endpoints, jobs, flags | None |

CI and Dependabot pick Python up by path (`python/**`, `/python`), so they need no change. ADR-002's tree of `python/` is a record of the decision, so it stays as it is.

Clashes:
- **AURO-29** changes `python/uv.lock` on every layer of its stack. Whichever merges second runs `uv lock` again. Its `-Deploy` also edits `python/teams-bot/Dockerfile`'s runtime stage, a different hunk from the `COPY` lines, so it should merge cleanly. Its final PR (#377) changes `README.md`'s ports table, not the repo map at `:42`.
- **Dependabot:** #349 bumps the four Python Dockerfiles' `FROM` lines, a different hunk from the `COPY` lines, and #351 changes `python/uv.lock`, so whichever merges second runs `uv lock` again, as with AURO-29.
- **AURO-122** owns the UAT steps this change waits on: tasks 5.1, 5.2 and 5.3. Nothing here changes its files.
- **AURO-123, AURO-132 and AURO-29** edit `demo/northwind/WALKTHROUGH.md`. This change doesn't.

## Depends on

AURO-114, AURO-107, AURO-30 and AURO-117, all done, and AURO-122's task 1.6, done. On UAT, AURO-122's tasks 5.1, 5.2 and 5.3: 5.1 seeds the intake agent's client ID, so its Entra token isn't `unknown_principal`, and 5.3 makes `/mcp` reachable from a laptop. Beat 3 also needs a way for Jordan to approve on UAT: AURO-132's console inbox (#362), which Thahsan adds to task 5.1's cherry-picks for `release-0.2.0`. Friday's check runs on a laptop stack, so it needs nothing on DAE.
