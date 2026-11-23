# Python

One uv workspace with four services, `connect`, `evidence`, `redact` and `teams-bot`, plus `models`, the Pydantic types generated from the API contract that all four import, and `intake-agent`, the Northwind intake agent's demo client (AURO-150), which no service imports. See ADR-005, ADR-009, ADR-014, ADR-022 and ADR-025.

## Rules

- **Python never touches Go-owned tables.** Read and write through the Auro API.
- **Shared models are generated.** Don't redeclare one, and don't edit generated code.
- **Vendor code stays in its service.** `connect` holds one adapter per vendor, mapping vendor fields onto Auro's vocabulary (ADR-009).
- **No content in logs.** No prompts, payloads, tokens or personal information. azure-identity logs a failed sign-in at WARNING with Entra's text, which names the app and the tenant, so hold `azure.identity` and its `get_token_mixin` below ERROR, as `connect` and `intake-agent` do.
- **Connect handles limits.** Expect throttling, and expect audit records 60 to 90 minutes after an interaction.
- **The Teams bot checks every invoke:** issuer, audience, signing keys and `serviceUrl`. Each approval is bound to its intended approver, because cards can be forwarded.

## Tools

Use uv, ruff, pyright and pytest. Run `make check` from the repo root; `make check-python` and `make fmt-python` run only this workspace. A bare `uv` command runs from `python/`, or from the root with `--directory python`.
