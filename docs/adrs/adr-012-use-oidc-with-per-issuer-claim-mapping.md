# ADR-012: Use OIDC with Per-Issuer Claim Mapping

## Status

Accepted

## Date

2026-10-30

## Decision

Auro's own identity is plain OIDC. Entra is one configured issuer, not a dependency.

- **Issuer config** holds the issuer URL, client ID, and which claims carry the subject, roles and groups, such as `oid` for Entra and `sub` for Keycloak. A shared package, `internal/identity`, reads it.
- **Vendor adapters are separate.** The Copilot Studio hook, Connect and the Teams bot must use Entra, and that code stays inside each adapter (ADR-009).
- **A principal has one Auro ID and one or more identities,** each an issuer plus a subject. One person can then be the same principal across providers.

### Where each provider runs

| Where | Provider |
|---|---|
| Laptops, CI and DAE | Keycloak |
| The demo | Entra |

The auth code is tested against Keycloak, Authentik and Entra. Entra sign-in is tested from a laptop against the demo tenant by Fri 13 Nov, so it isn't first exercised on UAT.

On DAE, the hook, Connect and Teams still report Entra IDs. `demo/northwind/` seeds links between those and the Keycloak identities.

## Overrides

- Ticket B-002: Entra is also used for the demo, not only the pilot.
- Sprint plan: the demo uses Entra, not a dev identity realm.
- Architecture section 7: `idp_subject` on a principal becomes a set of issuer-plus-subject identities.

## Rationale

If Entra were the only provider we tested, Microsoft-only details would spread into the core and break at the first Okta client. Running on Keycloak every day keeps that honest. The demo needs Entra because Microsoft reports people by their Entra IDs, and the decision list must show one person across all scenes. Multiple identities per principal is also what a client on Okta using Microsoft 365 Copilot would need.

## Consequences

- Adding a provider is one config block.
- DAE and the demo differ, so Entra needs its own test before the freeze.
- Keycloak is one more container in the dev stack.
- A-005 must add Keycloak, which the ticket doesn't list.

## Alternatives Considered

- Entra everywhere: rejected, because it would hide Microsoft-only assumptions.
- A local token issuer for laptops: rejected, because it has no real login, discovery or key rotation.
- Authentik on DAE: rejected, because its config sits outside the repo and DAE-only problems couldn't be reproduced locally. We still test against it.
