# Design: AURO-134 sign-out that ends the identity provider session

## Context

`auth.Service.End` deletes the session, then asks `identity.Issuer.EndSessionURL` for the issuer's sign-out page, built with `client_id` and `post_logout_redirect_uri` only (`internal/identity/issuer.go`). OpenID Connect RP-Initiated Logout 1.0 lets the issuer ask for confirmation when it can't tell whose session the request is for. Keycloak does, unless `id_token_hint` names the session. Entra shows an account picker, unless `logout_hint` names the account, using the value of the `login_hint` optional claim.

The registry sees the raw ID token once, at the callback, and then drops it. AURO-71's spec says no IdP token is stored anywhere, and `docs/data-model.md` says `data` never holds one. This change keeps two values instead, for the one place that needs them.

## Interfaces

No TypeSpec or `.proto` changes. `POST /auth/logout` has no contract in `api/`, and its response stays a 303.

### `internal/identity`

```diff
 type issuerConfig struct {
 	...
 	Claims     claimNames `yaml:"claims"`
+	// IDTokenHint asks for the ID token to be stored and sent as id_token_hint at
+	// sign-out. Leave it off for an issuer that skips its prompt without one.
+	IDTokenHint bool `yaml:"id_token_hint"`
 	...
 }

 type Claims struct {
 	...
 	HasGroups bool
+	// LogoutHint is the value of the issuer's logout hint claim, or "" when the
+	// issuer names none or the token's claim is missing or not a string.
+	LogoutHint string
 }

 type claimNames struct {
 	Subject string `yaml:"subject"`
 	Name    string `yaml:"name"`
 	Roles   string `yaml:"roles"`
 	Groups  string `yaml:"groups"`
+	LogoutHint string `yaml:"logout_hint"`
 }

+// LogoutHints are what sign-out tells the issuer about the session it ends. Either
+// may be "", and an empty one is not sent.
+type LogoutHints struct {
+	IDToken    string
+	LogoutHint string
+}

+// LogoutHints are the hints to keep for this sign-in: the raw ID token only when
+// the issuer file sets id_token_hint, and the claims' logout hint.
+func (i *Issuer) LogoutHints(rawIDToken string, c Claims) LogoutHints

-func (i *Issuer) EndSessionURL(ctx context.Context, postLogoutURI string) (string, error)
+func (i *Issuer) EndSessionURL(ctx context.Context, postLogoutURI string, h LogoutHints) (string, error)
```

`EndSessionURL` sets `id_token_hint` and `logout_hint` only when they aren't empty, after `client_id` and `post_logout_redirect_uri`.

### `internal/auth`

```diff
 type Store interface {
 	...
-	// Delete removes the session. A session that doesn't exist is no error.
-	Delete(ctx context.Context, id []byte) error
+	// Delete removes the session and returns the hints it held. A session that
+	// doesn't exist is no error, and returns no hints.
+	Delete(ctx context.Context, id []byte) (identity.LogoutHints, error)
 }

 type NewSession struct {
 	ID       []byte
 	Roles    []string
 	Lifetime time.Duration
+	// Hints are stored for sign-out only. Nothing else reads them.
+	Hints identity.LogoutHints
 }

 type Issuer interface {
 	...
+	LogoutHints(rawIDToken string, c identity.Claims) identity.LogoutHints
-	EndSessionURL(ctx context.Context, postLogoutURI string) (string, error)
+	EndSessionURL(ctx context.Context, postLogoutURI string, h identity.LogoutHints) (string, error)
 }

+// Ended is where sign-out sends the browser, and which hints went with it.
+type Ended struct {
+	URL         string
+	IDTokenHint bool
+	LogoutHint  bool
+}

-func (s *Service) End(ctx context.Context, cookie string) (string, error)
+func (s *Service) End(ctx context.Context, cookie string) (Ended, error)
```

`Complete` passes `s.issuer.LogoutHints(raw, claims)` in `NewSession`. `End` passes what `Delete` returned to `EndSessionURL`, and sets each boolean only when that hint is in the URL it returns, so both are false when it returns `/`. `StoredSession`, `Session` and `GetSession` don't change, so no request but sign-out reads the hints.

`authtest` changes in two places: the fake store keeps the hints and returns them from `Delete`, and the fake issuer's `EndSessionURL` (`internal/auth/authtest/authtest.go:179`) takes `identity.LogoutHints` and gains `LogoutHints`, so it still meets `auth.Issuer`. AURO-85's locked harness builds on `authtest` but doesn't call either, so it still compiles.

### `internal/api`

The logout route logs `auth.signed_out` with `id_token_hint` and `logout_hint`, the two booleans from `Ended`. They say whether a hint was sent, never its value.

### `internal/auth/queries.sql`

```diff
 -- name: InsertSession :exec
-INSERT INTO auth.session (id, principal_id, identity_id, roles, created_at, expires_at, last_seen_at)
-VALUES (@id, @principal_id, @identity_id, @roles::text[], now(),
-  now() + make_interval(secs => @lifetime_seconds::float8), now());
+INSERT INTO auth.session (id, principal_id, identity_id, roles, created_at, expires_at, last_seen_at,
+  id_token, logout_hint)
+VALUES (@id, @principal_id, @identity_id, @roles::text[], now(),
+  now() + make_interval(secs => @lifetime_seconds::float8), now(),
+  nullif(@id_token::text, ''), nullif(@logout_hint::text, ''));

--- name: DeleteSession :exec
-DELETE FROM auth.session WHERE id = @id;
+-- name: DeleteSession :one
+-- Returns the hints in the same statement, so they are read only as the row goes.
+DELETE FROM auth.session WHERE id = @id RETURNING id_token, logout_hint;
```

`Postgres.Delete` maps `pgx.ErrNoRows` to no hints and no error, as `Delete` does today.

### The issuer file

```diff
 # config/identity/issuers.yaml
     claims: { subject: sub, name: name, roles: roles, groups: roles }
+    id_token_hint: true

 # config/identity/issuers.entra.yaml
-    claims: { subject: oid, name: name, roles: roles, groups: roles }
+    claims: { subject: oid, name: name, roles: roles, groups: roles, logout_hint: login_hint }
```

`issuers.example.yaml`'s Entra entry gets the same `logout_hint`, with a comment saying it needs the optional claim, and its Keycloak entry gets `id_token_hint: true`. Its header, which describes every field and is parsed by the identity package's tests, gains lines for `id_token_hint` and `claims.logout_hint`. Entra's file sets no `id_token_hint`: its sign-out docs list only `post_logout_redirect_uri` and `logout_hint`, and `logout_hint` alone skips the picker.

## Decisions

### 1. Keep the ID token, reversing AURO-71's accepted risk

Every way to skip the confirmation needs the issuer to know whose session ends. For Keycloak the ID token is how the protocol says so. The persona switch on stage and shared machines make the second click a real failure, not a cosmetic one. Only an issuer whose file sets `id_token_hint` keeps the token (decision 6), so Entra keeps none. The "no token stored" rule lives only in AURO-71's spec, which this plan's delta amends. ADR-015's rule, that the browser never holds a token, has one exception for such an issuer, in decision 4.

### 2. Two nullable columns, not `data`

`data` is documented as never holding an IdP token, and AURO-71's spec says it's `{}`. Named columns make "only these columns hold IdP values" a check a test can make. They're nullable, so rows from before the migration still work, without the hints. `auth.session` is read and written only by `internal/auth`, so it isn't a shared schema, and the migration stays on the feature branch.

### 3. Stored as is, not encrypted

Only an issuer that sets `id_token_hint` has a token stored, which today is Keycloak on laptops and DAE, whose tokens last 5 minutes. The ID token carries the subject, name, roles and issuer, which `registry.principal` and `principal_identity` already hold in plain columns in the same database. Encrypting it needs a key, its configuration on every deployment, and its rotation, which costs more than it protects here. The token is gone when the row goes: at sign-out, or at the first sign-in after it expires. Its signature lets only the issuer act on it, and the issuer accepts it only as a hint.

### 4. A GET redirect, not a POST form

The end-session endpoint takes both, but a POST needs a page that auto-submits a form, with its own CSP, and the token still passes through the browser. For an issuer that sets `id_token_hint`, the redirect puts the ID token in the browser's address bar, and so into its history and the issuer's access log. That is an exception to ADR-015's "the browser never holds a token", limited to such an issuer. It's recorded here, and in one sentence under ADR-015's Sign-in that names the `id_token_hint` setting and points at AURO-134, as the ADR-008 waivers were (#256, #259, #278, #331). It's accepted because only Keycloak sets it today, its tokens last 5 minutes, so a token is live only for a sign-out inside 5 minutes of sign-in, and it can't be replayed against Auro (Non-functional requirements, Security). Entra sends no token, so on UAT and in the demo nothing passes through the browser. An issuer whose tokens live long should not set `id_token_hint`. It is in "I'm not sure about".

### 5. `logout_hint` as a claim name in the issuer file

Entra wants the `login_hint` claim's value, not a UPN. Naming the claim per issuer (ADR-012) keeps the vendor out of the code (ADR-009): core code sends a standard parameter from a configured claim. An issuer that names no claim sends no `logout_hint`.

### 6. `id_token_hint` as an issuer setting

Keycloak needs the ID token to skip its confirmation, and Entra doesn't document it, so sending it everywhere would put a live Entra token in a URL for no effect. An issuer-level boolean keeps the choice in the issuer file (ADR-012) and out of code (ADR-009). Without it, sign-in stores no ID token and sign-out sends none.

## Data changes

```sql
-- internal/db/migrations/<timestamp>_session_logout_hints.sql
-- +goose Up
ALTER TABLE auth.session ADD COLUMN id_token text, ADD COLUMN logout_hint text;

-- +goose Down
ALTER TABLE auth.session DROP COLUMN logout_hint, DROP COLUMN id_token;
```

- **Migration.** Additive and nullable, so it takes no long lock, and old binaries keep working against it.
- **Backfill.** None. Existing sessions sign out as today, with the confirmation, until they end within 8 hours.
- **Rollback.** Down drops both columns, and with them every stored token. The previous binary doesn't read them, so it can run before or after the down migration.
- **Grants.** None. `auro_registry`'s privileges on `auth` are table-wide (`20261103143201_grants.sql`).
- **Docs.** `docs/data-model.md`'s `auth` section lists both columns, and drops "no IdP token is stored".

## Test strategy

**Locked tests,** written by the tech lead from the spec delta:

- What is stored: with `id_token_hint` set, the ID token is in `id_token` and no other column; without it, `id_token` is null. The access token is in no column, and `logout_hint` follows the claim, its absence, or a non-string value. They run on Postgres, as AURO-71's do.
- Sign-out: the `Location` carries `id_token_hint` and `logout_hint` exactly when the row held them, a row with nulls sends neither, and the issuer with no end-session endpoint still answers `/`.
- Logs: a run with a sign-in, the refusals and a sign-out holds neither the ID token nor the logout hint, and `auth.signed_out` carries the two booleans.
- Config: the issuer file accepts `id_token_hint` and `claims.logout_hint`.

They live in `tests/acceptance/auro-134-sign-out/`, run with `go test -tags acceptance ./tests/acceptance/auro-134-sign-out/...`. This plan supersedes AURO-71's locked "what is stored" subtest (`tests/acceptance/auro-71-console-login/session_test.go:44-59`), which looks for the ID token anywhere in the database. It fails once Keycloak's token is stored, as expected under ADR-008, and CI runs only this change's suite. Nobody should fix it.

**Unit tests** in `make check`: `EndSessionURL` with each mix of hints, `claims()` with the hint claim as a string, a list and missing, `End` with the fake store, and `Postgres.Delete` returning hints and no row.

**Walkthrough, by hand:**

- Local Keycloak: the two sign-out scenarios in the spec delta, including the one after 6 minutes. The first is `console/e2e/sign-in.spec.ts`'s "signing out" test. It clicks Keycloak's confirm button today, so it changes to expect Keycloak's sign-in page straight after Sign out, with no `#kc-logout` step, and `make e2e` runs it. The 6-minute scenario is marked "(walkthrough, by hand)" in the spec, and a person runs it on port 8080 only, so `make e2e` doesn't wait 6 minutes.
- UAT on Entra: step 14 of `demo/northwind/WALKTHROUGH.md`, changed to say Entra shows no account picker, followed by signing in as Jordan Blake without being signed in as Maya. Step 14 is also rehearsed on the demo laptop itself: when a device holds a Primary Refresh Token for the account, Entra can show a picker on the next sign-in whatever Auro sends.

## Non-functional requirements

- **Performance.** Sign-in writes two more columns, and sign-out's delete returns them. No extra round trip. For an issuer that sets `id_token_hint`, the `Location` grows by about 1 to 2 KB, the size of Keycloak's ID token, well under browser URL limits. For Entra it grows by the length of `logout_hint`.
- **Security.** Only an issuer that sets `id_token_hint` has a token stored, and it stays server side except on its way to that issuer at sign-out (decision 4). Only `End` reads it. A stolen database already exposes the same personal information in `registry`. The token can't be used against Auro. The registry accepts an ID token only at its own callback, with that sign-in's nonce. The gateway accepts only tokens whose `aud` is `auro-gateway` (`config/agentgateway/config.yaml:43`, `deploy/compose/coolify.yaml:208`). The registry's bearer tokens are static tokens matched by SHA-256 (`internal/api/bearer.go`).
- **Accessibility.** N/A. No console change.
- **Privacy.** Personal information in the token is kept for the session's life at most, plus until the next sign-in clears expired rows. It never reaches a log (ADR-022), a browser script or an API response.

## Rollout and rollback

Local first: `make db-migrate`, then the Keycloak walkthrough. On UAT, the Entra console app gains the `login_hint` optional claim before the registry with the new issuer file deploys, or Entra sends no hint and only the account picker stays. Both orders are safe. `deploy/entra/README.md`'s steps are manual, so Kishon has an Application Administrator in the demo tenant add the claim by Mon 23 Nov, before the freeze on Thu 26 Nov. Rollback is the previous image, then the down migration if wanted. Sessions created by the new binary keep working on the old one. `identity.Load` refuses unknown fields (`internal/identity/config.go:79`). UAT's issuer files are in the image and roll back with it, but a deployment that mounts its own file with `id_token_hint` or `logout_hint` must remove them before going back to an older image, or the registry won't start.

## Observability

No new events. `auth.signed_out` gains `id_token_hint` and `logout_hint`, each true when that hint went into the `Location`. They're metadata, not values, so ADR-022 and "Logs carry no secrets" still hold. A run of `logout_hint=false` on Entra after a deploy means the optional claim is missing. A run of `id_token_hint=false` on Keycloak means the column isn't written. Either shows within an hour of sign-outs, not from a user. A sign-out the issuer refuses, such as an `id_token_hint` it can't verify, still shows only as the issuer's error page.

## Risks

- **Keycloak rejecting an expired hint.** Keycloak's default ID token lifespan is 5 minutes, so almost every hint has expired by sign-out. The OIDC spec says the issuer should accept expired hints it issued, and the 6-minute walkthrough scenario checks it.
- **Signing key rotation.** If Keycloak's realm key rotates and the old key is removed during a session, the hint won't verify, and Keycloak shows an error page instead of the confirmation. The person is still signed out of Auro.
- **Entra's optional claim.** If the console app doesn't send `login_hint`, the hint is null and the account picker stays. `auth.signed_out` shows `logout_hint=false`, and the UAT walkthrough catches it.
- **Issuer change mid-session.** If `AURO_ISSUERS_FILE` points at another issuer while sessions are live, their hints go to the wrong issuer, which refuses them. Changing the issuer already orphans identities (AURO-71 Risks), so it isn't done on a live deployment.

## Stop and amend, specific to this plan

- Storing any other IdP value, such as the access or refresh token.
- Reading `id_token` or `logout_hint` anywhere but `End`.
- Any change to the console's source or an API contract. The Playwright test `console/e2e/sign-in.spec.ts` is in scope (task 2.5).

## Alternatives considered

- **Keycloak's admin API to end the user's session.** Rejected: vendor-specific (ADR-009), and it needs an admin credential in the registry.
- **Back-channel logout.** Rejected for now: it solves the reverse direction, the issuer ending Auro's session.
- **Skipping the issuer's end-session page altogether.** Rejected: the issuer session stays, which is this bug.
- **The ID token in an httpOnly cookie.** Rejected: scripts can't read it, but the browser would hold the token for the whole session and send it on every request, where the redirect carries it once, only for an issuer that asks (decision 4).
- **Sending `id_token_hint` to every issuer.** Rejected: on Entra it puts an hour-long token in a URL for a parameter its docs don't list (decision 6).
- **A POST form to the end-session endpoint.** Rejected for now: it keeps the token out of the URL, but adds a page with its own CSP, and the token still passes through the browser (decision 4).

## I'm not sure about

- **Expired hints.** Whether Keycloak 26.8 accepts an `id_token_hint` past its `exp` without asking for confirmation. The spec says it should, and the 6-minute walkthrough scenario will tell. If it doesn't, the plan needs an amendment, perhaps a longer ID token lifespan in the realm.
- **The token in a URL.** Whether a client deployment on an issuer that needs `id_token_hint` accepts the ID token in the redirect's query string, or whether it should be a POST form there. Entra deployments send none.
- **Storing it as is.** Whether an unencrypted ID token in `auth.session` is acceptable for a client deployment on such an issuer, given it duplicates `registry`'s personal information, or whether a client's security review will ask for encryption at rest beyond the database's own. Entra deployments store none.
