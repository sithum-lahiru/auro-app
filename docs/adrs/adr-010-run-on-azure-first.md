# ADR-010: Run on Azure First

## Status

Accepted

## Date

2026-10-30

## Decision

Auro's first cloud is Azure, with AWS second. This answers pack ADR 08, which supersedes pack ADR 02.

| Piece | Client production | Demo |
|---|---|---|
| Compute | AKS in Canada Central | One VM in Canada Central, on Coolify |
| Database | PostgreSQL Flexible Server 16 | Postgres 16 on the VM, as a Coolify resource |
| Evidence | Blob storage with version-level write-once | Local storage |
| Secrets | Key Vault | Coolify secret variables, with managed identity where possible |
| Models | Standard deployments in Canada East | The same |
| Recovery | Canada East, the paired region | None |

The kernel stays cloud-neutral: cloud-specific work lives in `deploy/tofu/` and configuration.

## Rationale

The first buyers are Microsoft shops, and the Copilot Studio hook and Connect need Entra anyway. Azure has Canadian regions for the Privacy Act starter. Canada Central has availability zones, and only Canada East offers pay-per-token models that stay in Canada.

## Consequences

- We need Canadian regions for compute and models, which are two different regions.
- Client production costs more than the demo, with a small footprint at about US$600 to 950 a month, paid in the client's own cloud. The demo uses no managed database.
- Canada East has no availability zones, so recovery there is reduced.
- AWS means writing new infrastructure modules, not changing the kernel.
