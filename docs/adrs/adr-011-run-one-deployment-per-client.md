# ADR-011: Run One Deployment per Client

## Status

Accepted

## Date

2026-10-30

## Decision

Each client gets its own deployment, in its own cloud. This answers pack ADR 17.

- There is no shared data plane.
- Clients run Auro themselves, with Type B implementing it and Stewardship as an option.
- Type B sees health metrics only, through a channel the client controls.
- Auro is not multi-tenant, so the schema has no tenant column.

## Rationale

This matches "your data stays yours", and it means Type B never holds client data. It also makes each client's security review simpler, because nothing is shared with anyone else.

## Consequences

- Every client runs a full stack, so installs and upgrades have to be simple.
- Fixes reach clients through upgrades, not through one central deploy.
- A hosted version would need a redesign.

## Alternatives Considered

- A shared multi-tenant service: rejected, because it conflicts with the product's promise.
