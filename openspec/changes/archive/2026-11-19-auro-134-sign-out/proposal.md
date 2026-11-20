Tier: T2

# AURO-134: sign-out that ends the identity provider session

Plane: AURO-134, with AURO-140 (this plan) and AURO-141 (the build). Author: Kishon (`kishon`). Reviewer: the tech lead, who also writes the locked tests.

## Problem

Sign-out ends Auro's session, then sends the browser to the issuer's end-session page with only `client_id` and `post_logout_redirect_uri`. Without `id_token_hint`, Keycloak asks "Do you want to log out?". If nobody confirms, the Keycloak session stays, and the next visit signs the same person straight back in. The registry log shows `auth.signed_out` and then `auth.signed_in` for the same principal. Chamika found it on `develop` at 05f50ff on 17 Nov.

Entra has the same gap in another form. Without `logout_hint`, it shows an account picker, and closing that leaves the person signed in.

Who has it: the demo, and anyone on a shared machine. Scene 4 switches from Maya Chen to Jordan Blake on stage, and without a second click it silently stays as Maya. Why now: Demo 1's persona switch depends on it, and the freeze is Thu 26 Nov.

AURO-71 accepted this risk because the fix means storing an IdP token (its design, Risks). This plan reverses that, only for an issuer whose file asks for `id_token_hint`, which today is Keycloak on laptops and DAE. The registry keeps that ID token, and the logout hint, with the session, and only sign-out reads them. For such an issuer the browser does carry the ID token once, in the sign-out redirect to the issuer, so it lands in browser history and the issuer's access log (design.md, decision 4). Entra, on UAT and in the demo, stores and sends no token: `logout_hint` alone skips its account picker.

Tier T2: it adds two columns to `auth.session`, changes what AURO-71's locked spec says a session holds, and changes how personal information is stored.

## What changes

- **A migration adds two nullable columns to `auth.session`:** `id_token` and `logout_hint`.
- **Sign-in stores the raw ID token only when the issuer file sets `id_token_hint: true`**, and the logout hint when the issuer file names a claim for it.
- **Sign-out deletes the row and reads both values in one statement.** It sends them to the end-session endpoint as `id_token_hint` and `logout_hint`, which are both standard OpenID Connect RP-Initiated Logout parameters.
- **The issuer file gains an optional `id_token_hint` and an optional `claims.logout_hint`.** Keycloak's file sets `id_token_hint: true`. UAT's Entra file names `logout_hint: login_hint` and no `id_token_hint`, and the Entra console app gains the `login_hint` optional claim on ID tokens.
- **`auth.signed_out` gains two booleans,** `id_token_hint` and `logout_hint`, saying which hints went into the redirect, so a missing hint shows in the logs.
- **`docs/data-model.md`, `deploy/entra/README.md` and the Northwind walkthrough** say what's stored and how to check sign-out.

## Non-goals

- **Encrypting the stored token.** It holds what `registry.principal` already holds (design.md, decision 3).
- **Back-channel or front-channel logout.** Signing out of Keycloak or Entra elsewhere doesn't end Auro's session, as today.
- **Sending the hint by POST.** The end-session request stays a GET redirect (design.md, decision 4).
- **A job that clears expired sessions.** Sign-in still clears them until `internal/jobs` exists, as AURO-71 decided.
- **Vendor-named code.** No core package names Keycloak or Entra (ADR-009). Only the issuer file and the Entra deploy notes do.

## Blast radius

- **Tables:** `auth.session` gains `id_token text` and `logout_hint text`, both nullable. No grant changes, because `auro_registry`'s grants on `auth` are table-wide.
- **Modules:** `internal/identity` (`issuerConfig`, `Claims`, `claimNames`, `LogoutHints`, `EndSessionURL`), `internal/auth` (`Store`, `Issuer`, `NewSession`, `Complete`, `End`, `queries.sql`, `postgres.go`, `authtest`'s fake store and fake issuer), `internal/api` (`auth_routes.go`'s `auth.signed_out` line).
- **Endpoints:** `POST /auth/logout`'s `Location` gains the two parameters. `GET /auth/callback` is unchanged on the wire. No API operation, TypeSpec or `.proto` changes.
- **Config:** `config/identity/issuers.yaml`, `issuers.entra.yaml` and `issuers.example.yaml`. The Entra console app's token configuration on UAT.
- **Console:** only its Playwright test `console/e2e/sign-in.spec.ts`, whose "signing out" test clicks Keycloak's confirm button (`#kc-logout`). That page no longer appears, so the test changes to expect the sign-in page straight away. It isn't a locked test. No console source changes.
- **Docs:** `docs/adrs/` (ADR-015's Sign-in gains the `id_token_hint` exception), `docs/data-model.md` (`auth`), `deploy/entra/README.md`, `demo/northwind/WALKTHROUGH.md` (step 14).
- **Jobs and flags:** none.

## Clashes with other plans

None found. No plan in flight changes `internal/auth`, `internal/identity`, `internal/api/auth_routes.go` or `auth.session`. AURO-28's migration (`20261116200913`) is on `develop`, so this one is named after it. Two plans in flight edit `demo/northwind/WALKTHROUGH.md` next to step 14, which this change rewrites. AURO-123 (`kasun/UatBringUp`) rewrites step 15, and AURO-132 (`kishon/ApproveAndDeny-Checks`) adds lines to steps 11 and 12. Neither changes step 14, so the risk is a merge conflict, not a clash in behaviour, and the step 14 change is flagged on AURO-123's ticket. AURO-62 wrote step 14 (#255), but it's archived, and its branches are stale.
