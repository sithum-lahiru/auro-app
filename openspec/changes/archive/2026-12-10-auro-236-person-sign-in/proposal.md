Tier: T2

# AURO-236: console sign-in admits only a person

Plane: AURO-236, "Refuse console sign-in to an identity registered to an agent", with AURO-288 (this plan), AURO-289 (the tests) and AURO-290 (the build). Author: Kishon (`kishon`). Reviewer: the tech lead (`mthahzan`), who also writes the locked tests (ADR-008).

## Problem

ADR-035 makes an agent a registered principal, an `agent` or a `vendor_agent`, whose identity is the client its IdP issues tokens to. Console sign-in doesn't check a principal's type. `auth.Postgres.SignIn` resolves the claims with `registry.EnsurePrincipal`, which refuses only a retired principal. So if the IdP signs an issuer and subject registered to an agent in to the console's client, that agent gets a console session, with whatever roles the token carries.

The same holds for an `app`, such as the Teams bot or Connect. A console session is a person's: it decides approvals, and the approvals pool, `IsApprover` and the audit trail all assume the signed-in principal is a person.

Who has it: every deployment with an agent registered under the issuer the console signs in with. The Northwind seed on `develop` already has two: the intake agent, an `agent` with subject `intake-agent`, and the Applicant helper, a `vendor_agent` with subject `applicant-helper`, both under `auro.seed_issuer`. Why now: ADR-035 names it as a follow-up, and AURO-20 has the intake agent act for people through that issuer. ADR-035 is on AURO-20's branch until #561 merges, so this change's final PR merges after #561, and its spec and archive never cite an ADR `develop` doesn't have. Nothing here depends on AURO-20's code: the seed's agent identities are already on `develop`.

Tier T2: it changes who sign-in refuses, and adds a requirement beside one that AURO-71's locked tests cover. There's no contract or schema change.

## What changes

- **Sign-in refuses a principal that isn't a person.** When the issuer and subject belong to an `agent`, a `vendor_agent` or an `app`, `EnsurePrincipal` returns a new `registry.ErrNotAPerson`. The transaction rolls back, so no session is added and the identity's `last_seen_at` is unchanged.
- **One new refusal reason,** `not_a_person`. The callback answers 400 with the one failure page, as for `retired`, and logs `auth.refused` with that reason.
- **A retired principal stays `retired`,** whatever its type, so AURO-71's scenarios are unchanged.
- **A first sign-in still creates an observed person,** as now.

## Non-goals

- **Sessions that already exist.** A principal's type is set when it's created and nothing updates it, and nothing moves an identity to another principal, so only sign-in can let a non-person in. `Resolve` is unchanged.
- **The gateway, hooks and Connect.** They decide agents' calls, and this doesn't touch them.
- **Telling the person why.** The failure page stays the one page, with no reason on it.
- **Changing a principal's type,** or merging an observed person into a declared agent.

## Blast radius

- **Go:** `internal/registry` (`queries.sql`'s `TouchIdentity` returns `p.type`, then sqlc, and `registry.go`), and `internal/auth` (`auth.go`, `postgres.go`, and `authtest`'s fake store).
- **Specs:** `console-login` gains one requirement.
- **Tables:** none changed. `registry.principal` is read, as now.
- **Endpoints:** `GET /auth/callback` answers 400 for one more case.
- **Jobs, flags, contracts, migrations:** none.
