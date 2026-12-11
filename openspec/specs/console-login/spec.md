# console-login Specification

## Purpose
What console sign-in guarantees (AURO-71, ADR-012, ADR-015, ADR-028): the registry refuses to serve without a complete configuration; a person signs in through one OIDC issuer with the code flow, PKCE, state and nonce, and only a valid ID token makes a session; each sign-in resolves to one principal by issuer and subject; sessions live in Postgres as a hash of the cookie, for 8 hours at most and 1 hour idle, and hold no token; the API answers 401 without a session and 403 without a role, except at `/api/v1/me`; and the logs carry principal IDs and fixed reason codes only.

## Requirements

### Requirement: Configuration fails closed

The registry binary SHALL refuse to serve without a complete configuration, naming what is missing, SHALL read the issuer file strictly, and SHALL ask nothing new of its other modes. Scenarios marked "(unit test)" in this spec are the implementer's tests, not locked tests.

#### Scenario: a missing value

- **WHEN** the registry starts to serve with `AURO_PUBLIC_URL`, `AURO_ISSUERS_FILE` or `DATABASE_URL` unset
- **THEN** it exits non-zero and its output names the variable

#### Scenario: other modes need none of it

- **WHEN** `registry -version` runs with no env, or `registry -migrate` runs with only `AURO_MIGRATE_DATABASE_URL` set to a reachable database
- **THEN** each exits 0

#### Scenario: an unknown field

- **WHEN** the issuer file holds a field this design does not define
- **THEN** the registry exits non-zero and its output names the field

#### Scenario: an unset name in the file

- **WHEN** the issuer's `url` or `client_id` holds `${NAME}` and `NAME` is unset or empty
- **THEN** the registry exits non-zero and its output names `NAME`

#### Scenario: a missing secret

- **WHEN** the issuer's credential names an env var that is empty
- **THEN** the registry exits non-zero and its output names that env var, and never a secret value

#### Scenario: an unsupported credential

- **WHEN** an issuer's credential is `{ kind: assertion }` with no `source`, or with a `source` other than `azure_vm`
- **THEN** the registry exits non-zero, and its output names `assertion` and the issuer's `credential.source`

#### Scenario: an assertion with no identity

- **WHEN** the login issuer's credential is `{ kind: assertion, source: azure_vm, env: NAME }` and `NAME` is unset or empty
- **THEN** the registry exits non-zero and its output names `NAME`

#### Scenario: plain HTTP away from this machine

- **WHEN** `AURO_PUBLIC_URL` is `http://auro.northwind.test`
- **THEN** the registry exits non-zero and names `AURO_PUBLIC_URL`, while `http://127.0.0.1:<port>` starts

#### Scenario: plain HTTP to an issuer away from this machine

- **WHEN** the issuer's `url` is `http://keycloak.northwind.test/realms/auro`
- **THEN** the registry exits non-zero and names the issuer's `url`, while an issuer at `http://127.0.0.1:<port>` starts

#### Scenario: the example file stays valid (unit test)

- **WHEN** `config/identity/issuers.example.yaml` is parsed
- **THEN** it parses, with the Entra block's subject claim as `oid` and its credential as an `azure_vm` assertion

#### Scenario: the Entra file in the image stays valid (unit test)

- **WHEN** `config/identity/issuers.entra.yaml` is checked with fictional values for every `${NAME}` it holds
- **THEN** the check passes, `login` is `entra`, and the file holds no tenant ID, client ID or secret

### Requirement: Sign-in starts with PKCE

`GET /auth/login` SHALL redirect to the issuer's authorization endpoint with the code flow, S256 PKCE, a fresh state and a fresh nonce, and the redirect URI SHALL come from `AURO_PUBLIC_URL`.

#### Scenario: starting a sign-in

- **WHEN** a browser requests `/auth/login`
- **THEN** the response is 302 to the issuer with `response_type=code`, `code_challenge_method=S256`, a `code_challenge`, `state`, `nonce` and `redirect_uri` equal to `AURO_PUBLIC_URL` plus `/auth/callback`, and it sets a login cookie that is HttpOnly, SameSite=Lax, Max-Age=600, whose value decodes to JSON with `state`, `nonce`, `verifier` and `return_to`, and whose `state` equals the URL's

#### Scenario: the login cookie on HTTPS

- **WHEN** `AURO_PUBLIC_URL` is an `https://` URL and a browser requests `/auth/login`
- **THEN** the login cookie is named `__Host-auro_login_` followed by the first 8 characters of the state, and is Secure with Path=/

#### Scenario: a forged Host header

- **WHEN** `/auth/login` is requested with `Host: evil.example`
- **THEN** `redirect_uri` still uses `AURO_PUBLIC_URL`

#### Scenario: two logins at once

- **WHEN** one browser starts two sign-ins and completes both callbacks
- **THEN** each completes and neither overwrites the other's login cookie

#### Scenario: the issuer is down

- **WHEN** no sign-in has reached the issuer yet, the issuer can't be reached, and `/auth/login` is requested
- **THEN** it answers 503, and `GET /healthz` still answers 200

#### Scenario: the issuer stalls

- **WHEN** the issuer accepts connections but never answers, and `/auth/login` is requested
- **THEN** it answers 503 within 10 seconds

#### Scenario: a long return target

- **WHEN** `return_to` is a relative path longer than 2,048 bytes
- **THEN** the login cookie's `return_to` is `/`

### Requirement: Only a valid ID token signs someone in

`GET /auth/callback` SHALL create a session only when the state matches the login cookie, the code exchange succeeds with the PKCE verifier, and the ID token passes every check. Every failure SHALL answer the same page.

#### Scenario: a good token

- **WHEN** the callback has a matching state, and the issuer returns an RS256 token with the right `iss`, `aud`, `nonce`, a future `exp` and a subject
- **THEN** a session cookie is set, the login cookie is cleared, and the response is 302 to the return target

#### Scenario: a bad token

- **WHEN** the issuer returns a token that is signed by another key, or has `alg: none`, or is HS256 signed with the client secret, or has the wrong `iss`, the wrong `aud`, a past `exp`, the wrong `nonce`, or no subject
- **THEN** the callback answers 400, sets no session cookie, and no row is added to `auth.session`

#### Scenario: a bad state

- **WHEN** the callback's `state` has no matching login cookie, or the cookie's state differs
- **THEN** the callback answers 400, and no token request reaches the issuer

#### Scenario: a malformed state

- **WHEN** the callback's `state` is empty, shorter than 43 characters, or not base64url
- **THEN** the callback answers 400, no token request reaches the issuer, and the registry keeps serving

#### Scenario: an altered verifier

- **WHEN** the login cookie's verifier is changed before the callback
- **THEN** the issuer refuses the exchange, and the callback answers 400 with no session

#### Scenario: a replayed callback

- **WHEN** a callback URL that has already succeeded is requested again
- **THEN** it answers 400 and creates no second session, because the login cookie was cleared

#### Scenario: the issuer reports an error

- **WHEN** the callback arrives with `error=access_denied` and no code
- **THEN** it answers 400 with the static page, and the page does not echo the error text

#### Scenario: one page for every failure

- **WHEN** callbacks fail for a bad state, a bad token and an issuer error
- **THEN** the three response bodies are identical, and each links to `/`

#### Scenario: no caching or referrer

- **WHEN** any `/auth/*` route answers
- **THEN** the response has `Cache-Control: no-store` and `Referrer-Policy: no-referrer`

### Requirement: The return target stays on this site

The server SHALL return the person to the URL they asked for, with its query string, and SHALL accept relative paths only, both at `/auth/login` and again at `/auth/callback`.

#### Scenario: a pasted link

- **WHEN** a browser with no session requests `/decisions?status=denied&page=2` and signs in
- **THEN** it lands on `/decisions?status=denied&page=2`

#### Scenario: a crafted target

- **WHEN** `return_to` is `https://evil.example`, `//evil.example`, `/\evil.example`, `/%09/evil.example`, `/%2F%2Fevil.example`, `/%5Cevil.example`, a value holding CR or LF, `javascript:alert(1)`, or anything under `/auth/`
- **THEN** the person lands on `/`

#### Scenario: a target changed in the cookie

- **WHEN** the login cookie's return target is changed to `//evil.example` before the callback
- **THEN** the person lands on `/`

### Requirement: Sign-in resolves one principal

Sign-in SHALL find the principal by issuer and subject, create an observed person when none exists, and refuse a retired one, in one transaction with the session.

#### Scenario: a first sign-in

- **WHEN** a subject with no identity row signs in
- **THEN** `registry.principal` has a row with `type = person`, `source = observed`, `status = active`, `key` null and `first_seen_at` set, `registry.principal_identity` has a row with `kind = oidc` and `source = observed`, and the `auth.session` row's `principal_id` and `identity_id` point at both

#### Scenario: a seeded person

- **WHEN** the Northwind seed is loaded under the issuer's URL, and `maya.chen`'s subject signs in with a `name` claim of "M. Chen"
- **THEN** no principal is created, the session points at the seeded principal and identity, and `display_name` stays "Maya Chen"

#### Scenario: an observed name changes

- **WHEN** an observed person signs in again with a different `name` claim
- **THEN** their `display_name` is the new value

#### Scenario: an observed name goes missing

- **WHEN** an observed person whose `display_name` is "Alex Rivera" signs in again with no `name` claim
- **THEN** their `display_name` stays "Alex Rivera"

#### Scenario: two tabs racing

- **WHEN** two callbacks for the same new subject run at once
- **THEN** both succeed, and exactly one principal and one identity exist for that subject

#### Scenario: the same email, a different subject

- **WHEN** a new subject signs in with an email equal to another principal's
- **THEN** a new principal is created, and the two are not linked

#### Scenario: a retired principal

- **WHEN** a subject whose principal has `status = retired` signs in
- **THEN** the callback answers 400, and no session row is added

#### Scenario: a failure partway

- **WHEN** the session insert fails during a first sign-in
- **THEN** no principal or identity row remains

### Requirement: Group claims update observed memberships

A sign-in carrying the issuer's groups claim SHALL replace the person's observed memberships for that issuer, SHALL leave seeded and declared memberships alone, and a sign-in without the claim SHALL leave memberships unchanged.

#### Scenario: a mapped value

- **WHEN** the groups claim holds a value that `registry.group_mapping` maps for this issuer
- **THEN** `registry.group_member` has a row for that group with `source = observed` and `issuer` equal to this issuer

#### Scenario: groups read from the roles claim

- **WHEN** the issuer file maps `groups` to `roles`, the Northwind seed is loaded under the issuer's URL, and `maya.chen` signs in with roles `["admin"]`
- **THEN** she has an observed `administrators` row for this issuer, and her seeded `administrators` row remains

#### Scenario: two values for one group

- **WHEN** `registry.group_mapping` maps two claim values to the same group for this issuer, and the groups claim holds both
- **THEN** the sign-in succeeds, and `registry.group_member` has exactly one observed row for that group and issuer

#### Scenario: a repeated value

- **WHEN** the groups claim holds the same mapped value twice
- **THEN** the sign-in succeeds, and `registry.group_member` has exactly one observed row for that group and issuer

#### Scenario: an unmapped value

- **WHEN** the groups claim holds a value with no mapping
- **THEN** it is ignored, and the sign-in succeeds

#### Scenario: a removal

- **WHEN** a person signs in without a group they held last time, and the claim is present
- **THEN** that observed row is gone, and their seeded and declared rows remain

#### Scenario: no claim at all

- **WHEN** the token has no groups claim
- **THEN** the person's memberships are unchanged

### Requirement: Roles are a closed set

The session SHALL hold only `admin`, `approver` and `auditor`, read from the issuer's configured roles claim at sign-in.

#### Scenario: an unknown role

- **WHEN** the roles claim holds `admin` and `superuser`
- **THEN** `auth.session.roles` is exactly `{admin}`

#### Scenario: no roles

- **WHEN** the roles claim is absent
- **THEN** the sign-in succeeds with empty roles, and `/api/v1/me` reports `roles: []`

#### Scenario: the claim's name is per issuer

- **WHEN** an issuer maps `subject` to `oid` and the token holds both `sub` and `oid`
- **THEN** the identity's subject is the `oid` value

### Requirement: Sessions live in Postgres and hold only what sign-out needs

The session cookie SHALL be an opaque random value, and the database SHALL hold only its hash. The only IdP values stored SHALL be the sign-in's raw ID token, only when the issuer file sets `id_token_hint: true`, and its logout hint, in `auth.session.id_token` and `auth.session.logout_hint`, which only sign-out reads. No access token or refresh token SHALL be stored anywhere.

#### Scenario: what is stored

- **WHEN** a sign-in completes against an issuer whose file sets `id_token_hint: true`
- **THEN** `auth.session.id` is the 32-byte `sha256` of the cookie's ASCII value, `expires_at` is exactly 8 hours after `created_at`, `data` is `{}`, `id_token` is the ID token the token endpoint returned, the cookie value appears in no column, the ID token appears in no other column, and the access token appears in no column

#### Scenario: no ID token without id_token_hint

- **WHEN** a sign-in completes against an issuer whose file doesn't set `id_token_hint`
- **THEN** `auth.session.id_token` is null, and the ID token and the access token appear in no column

#### Scenario: the logout hint is stored

- **WHEN** a sign-in completes against an issuer whose `claims.logout_hint` is `login_hint`, and the ID token's `login_hint` claim is `northwind-hint-0001`
- **THEN** `auth.session.logout_hint` is `northwind-hint-0001`

#### Scenario: no logout hint

- **WHEN** a sign-in completes against an issuer with no `claims.logout_hint`, or the ID token has no such claim
- **THEN** `auth.session.logout_hint` is null

#### Scenario: cookie attributes

- **WHEN** a session cookie is set under an `http://` public URL
- **THEN** it is named `auro_session`, HttpOnly and SameSite=Lax, with no Max-Age, and its value is 43 base64url characters

#### Scenario: cookie attributes on HTTPS

- **WHEN** a session cookie is set under an `https://` public URL
- **THEN** it is named `__Host-auro_session`, Secure, Path=/, HttpOnly and SameSite=Lax

#### Scenario: absolute expiry

- **WHEN** `expires_at` has passed and the cookie is used
- **THEN** `/api/v1/me` answers 401

#### Scenario: idle expiry

- **WHEN** `last_seen_at` is over one hour old and the cookie is used
- **THEN** `/api/v1/me` answers 401

#### Scenario: a retired principal mid-session

- **WHEN** the principal is retired after sign-in
- **THEN** `/api/v1/me` answers 401 on the next request

#### Scenario: last seen is throttled

- **WHEN** one session makes 20 requests inside a minute
- **THEN** `last_seen_at` changes at most once

#### Scenario: old sessions are cleaned up

- **WHEN** anyone signs in while an expired session row exists
- **THEN** the expired row is deleted, with its ID token and logout hint

#### Scenario: the database fails

- **WHEN** reading the session fails with a database error, such as `SELECT` on `auth.session` revoked from `auro_registry`
- **THEN** `/api/v1/me` answers 503 with no `Location` header and an `application/problem+json` body with `type` `unavailable`, `status` 503 and a `title`, and the response doesn't clear the cookie

### Requirement: Routes refuse what they should

The API SHALL answer 401 without a session and never redirect, a session with no roles SHALL reach nothing under `/api/` except `/api/v1/me`, the shell SHALL need a session, and public routes SHALL stay public.

#### Scenario: the API without a session

- **WHEN** `/api/v1/me` or `/api/v1/anything` is requested with no cookie
- **THEN** the response is 401 with no `Location` header, and an `application/problem+json` body with `type` `no-session`, `status` 401 and a `title`

#### Scenario: an unknown API path with a session

- **WHEN** a browser signed in with a role requests `/api/v1/does-not-exist`
- **THEN** it answers 404 with an `application/problem+json` body with `type` `not-found`, `status` 404 and a `title`, not `index.html`

#### Scenario: the API with no roles

- **WHEN** a browser signed in with empty roles requests `/api/v1/does-not-exist`
- **THEN** it answers 403 with an `application/problem+json` body with `type` `no-role`, `status` 403 and a `title`, not 404

#### Scenario: the shell with no roles

- **WHEN** a browser signed in with empty roles requests `/decisions`
- **THEN** it gets the shell, not a redirect, so the console can show the denied state

#### Scenario: the shell without a session

- **WHEN** a browser with no session requests `/decisions`
- **THEN** it gets 302 to `/auth/login` with `return_to=/decisions`

#### Scenario: built files

- **WHEN** a browser with no session requests a file under `/assets/` that is in the build
- **THEN** it gets the file

#### Scenario: a missing asset

- **WHEN** `/assets/missing.js` is requested
- **THEN** it answers 404, not `index.html`

#### Scenario: no framing

- **WHEN** a signed-in browser gets the shell, or a callback fails
- **THEN** the response has `X-Frame-Options: DENY` and `Content-Security-Policy: frame-ancestors 'none'`

#### Scenario: a write to the shell

- **WHEN** a signed-in browser sends `POST /decisions`
- **THEN** it answers 405

#### Scenario: health

- **WHEN** `/healthz` is requested with no cookie
- **THEN** it answers 200

#### Scenario: a cross-site write

- **WHEN** a POST to `/auth/logout` or `/api/v1/me` carries `Sec-Fetch-Site: cross-site` and a valid session cookie
- **THEN** it answers 403 with an `application/problem+json` body with `type` `cross-origin`, `status` 403 and a `title`, and the session row remains

### Requirement: The API says who is signed in

`GET /api/v1/me` SHALL return the session's person and roles, and SHALL never be cached.

#### Scenario: signed in

- **WHEN** a person with display name "Maya Chen" and role `admin` requests `/api/v1/me`
- **THEN** it answers 200 with `{"displayName": "Maya Chen", "roles": ["admin"]}` and `Cache-Control: no-store`

#### Scenario: no name known

- **WHEN** a person who has only ever signed in with no `name` claim requests `/api/v1/me`
- **THEN** `displayName` is their subject, and their `registry.principal.display_name` is null

### Requirement: Sign-out ends both sessions

`POST /auth/logout` SHALL delete the session and send the browser to the issuer's end-session endpoint when there is one, with the session's ID token as `id_token_hint` and its logout hint as `logout_hint` when the session holds them.

#### Scenario: signing out

- **WHEN** a browser signed in with an issuer whose file sets `id_token_hint: true` posts to `/auth/logout` from the same origin
- **THEN** the `auth.session` row is gone, the cookie is cleared, and the response is 303 to the issuer's end-session endpoint with `client_id`, `post_logout_redirect_uri` and `id_token_hint` set to the ID token stored at sign-in, and the old cookie then gets 401 from `/api/v1/me`

#### Scenario: signing out with a logout hint

- **WHEN** a browser whose session holds the logout hint `northwind-hint-0001` signs out
- **THEN** the 303's `Location` also carries `logout_hint=northwind-hint-0001`

#### Scenario: a session with no hints

- **WHEN** a browser whose session row has a null `id_token` and a null `logout_hint`, as a row from before this change has, signs out
- **THEN** the row is gone, and the 303's `Location` carries `client_id` and `post_logout_redirect_uri` and neither `id_token_hint` nor `logout_hint`

#### Scenario: signing out with no session

- **WHEN** a browser with no session cookie posts to `/auth/logout` from the same origin
- **THEN** the response is 303 to `/`

#### Scenario: an issuer with no end-session endpoint

- **WHEN** the issuer's discovery document has no `end_session_endpoint`, and a signed-in browser signs out
- **THEN** the session row is gone, and the response is 303 to `/`

#### Scenario: logout is not a GET

- **WHEN** `GET /auth/logout` is requested
- **THEN** no session is deleted

### Requirement: Logs carry no secrets

Sign-in and sign-out SHALL log only principal IDs, fixed reason codes and whether each sign-out hint was sent, as the three events the design names.

#### Scenario: nothing secret in the output

- **WHEN** one successful sign-in, one of each refused sign-in and one sign-out run, and the registry's output is captured
- **THEN** the output holds none of the authorization code, state, nonce, verifier, cookie value, client secret, ID token, logout hint, display name, email or group values

#### Scenario: the events

- **WHEN** a sign-in succeeds, a callback is refused because no login cookie matches its state, and the session signs out
- **THEN** the output has one JSON line whose `msg` is `auth.signed_in` with `principal_id` the principal's ID, one whose `msg` is `auth.refused` with `reason` `bad_state`, and one whose `msg` is `auth.signed_out` with `id_token_hint` and `logout_hint` booleans, each true exactly when that hint is in the sign-out's `Location`

#### Scenario: the other reasons

- **WHEN** callbacks are refused for an issuer `error=`, an altered verifier, a token with the wrong `aud`, and a retired principal
- **THEN** the `auth.refused` lines carry `reason` `issuer_error`, `exchange_failed`, `invalid_token` and `retired` respectively

### Requirement: The console follows the session

The console SHALL load only with a known user, send the person to sign in when their session ends, and never hold a token. The walkthrough scenarios are Playwright on real Keycloak, because CI has no browser. They run once against the embedded console on port 8080, and once against the Vite server on port 5173, with `AURO_PUBLIC_URL` set to that origin each time. A scenario marked "(walkthrough, by hand)" is run by a person against the embedded console on port 8080 only.

#### Scenario: a pasted link survives sign-in (walkthrough)

- **WHEN** a signed-out person opens a deep link with a query string and signs in as `maya.chen`
- **THEN** they land on that exact URL, and the sidebar's footer shows "Maya Chen" and `admin`

#### Scenario: each role (walkthrough)

- **WHEN** `jordan.blake` and `priya.nair` each sign in
- **THEN** the sidebar's footer shows `approver` and `auditor` respectively

#### Scenario: a session ending mid-use (walkthrough)

- **WHEN** the session row is deleted and the person navigates in the console
- **THEN** they go through sign-in and return to the same URL, with one redirect and no loop

#### Scenario: signing out (walkthrough)

- **WHEN** the person presses sign out
- **THEN** the issuer asks for no confirmation, the browser comes back to the console's address, and opening the console again asks for credentials

#### Scenario: signing out after the ID token has expired (walkthrough, by hand)

- **WHEN** `maya.chen` signs in, waits 6 minutes, past the realm's token lifespan, which is Keycloak's default of 5 minutes, and presses sign out
- **THEN** the issuer asks for no confirmation, and opening the console again asks for credentials

#### Scenario: no token in the browser (walkthrough)

- **WHEN** a signed-in page runs `document.cookie` and reads `localStorage` and `sessionStorage`
- **THEN** no cookie value, ID token or access token is present

#### Scenario: a 401 on a mutation (unit test)

- **WHEN** a mutation answers 401 in a Vitest Section test with MSW
- **THEN** the Section shows "session ended", the typed text remains, and no redirect happens

#### Scenario: no roles (unit test)

- **WHEN** `/api/v1/me` reports `roles: []` in a Vitest test with MSW
- **THEN** the console shows the denied state with its plain reason

### Requirement: A deployed console signs in with an assertion, not a secret

When the login issuer's credential is an assertion, the code exchange SHALL authenticate the client with a fresh token from the named source, sent as an RFC 7523 client assertion, and SHALL send no client secret.

#### Scenario: the token request

- **WHEN** a callback with a matching state exchanges its code, and the login issuer's credential is an assertion whose source returns `northwind-assertion-0001`
- **THEN** the token request's body holds `client_id`, `code`, `code_verifier`, `client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer` and `client_assertion=northwind-assertion-0001`, and no `client_secret`

#### Scenario: a fresh assertion each time

- **WHEN** two sign-ins complete one after the other
- **THEN** the source was asked for an assertion once for each code exchange, and never at start-up or at `/auth/login`

#### Scenario: the source fails

- **WHEN** the source returns an error, or doesn't answer within the issuer timeout
- **THEN** the callback answers the same failure page as any other, no session cookie is set, no row is added to `auth.session`, and the token endpoint is never called

#### Scenario: the failure is logged without the token

- **WHEN** the source fails
- **THEN** the registry logs one `identity.assertion_failed` line at warn with the source's name and the metadata service's HTTP status when there is one, and no log line holds an assertion, a token or a response body

### Requirement: The VM's identity gives the assertion

The `azure_vm` source SHALL get each assertion from the VM's instance metadata service, for the user-assigned identity whose client ID the credential's env var holds, with the audience a federated credential on an Entra app trusts.

#### Scenario: the metadata request

- **WHEN** the source is asked for an assertion with the client ID `00000000-0000-4000-8000-0000000000c1`
- **THEN** it sends one `GET` to `/metadata/identity/oauth2/token` with the header `Metadata: true` and the query `api-version=2018-02-01`, `resource=api://AzureADTokenExchange` and `client_id=00000000-0000-4000-8000-0000000000c1`, and returns the answer's `access_token`

#### Scenario: no proxy

- **WHEN** `HTTP_PROXY` and `HTTPS_PROXY` point at a recording proxy, and the source asks a metadata address that isn't loopback and answers nothing
- **THEN** the proxy receives no request, and the source returns a connection error within its context's deadline

#### Scenario: a refusal from the metadata service

- **WHEN** the metadata service answers 400, 404 or 500, or answers 200 with no `access_token`
- **THEN** the source returns an error naming the status, and the error holds no part of the response body

### Requirement: An issuer may ask for the ID token at sign-out

The issuer file SHALL accept an optional boolean `id_token_hint` per issuer. Only when it is true SHALL sign-in store the ID token, and sign-out send it as `id_token_hint`.

#### Scenario: the issuer asks for it

- **WHEN** the issuer's entry sets `id_token_hint: true`, and a signed-in browser signs out
- **THEN** the registry starts, and the 303's `Location` carries `id_token_hint` set to the ID token stored at sign-in

#### Scenario: the issuer doesn't ask for it

- **WHEN** the issuer's entry has no `id_token_hint`, and a signed-in browser signs out
- **THEN** the 303's `Location` carries no `id_token_hint`, and `auth.signed_out` has `id_token_hint` false

### Requirement: An issuer may name a logout hint claim

The issuer file's `claims` SHALL accept an optional `logout_hint`, the name of the ID token claim whose value sign-out sends as `logout_hint`. Without it, no logout hint is read or sent.

#### Scenario: the claim is named

- **WHEN** the issuer file's claims are `{ subject: oid, name: name, roles: roles, groups: roles, logout_hint: login_hint }`
- **THEN** the registry starts, and a sign-in whose ID token carries `login_hint` stores that value as the session's logout hint

#### Scenario: a logout hint that isn't a string

- **WHEN** the named claim is present but isn't a string, such as a list
- **THEN** the sign-in succeeds, and the session's `logout_hint` is null

### Requirement: Sign-in admits only a person

Sign-in SHALL refuse an issuer and subject whose principal is active and isn't a `person`, before any session is written. The callback SHALL answer 400 with the one failure page, set no session cookie, leave the identity's `last_seen_at` unchanged, and log `auth.refused` with reason `not_a_person`. A retired principal of any type SHALL still be refused as `retired`.

#### Scenario: an agent

- **WHEN** the Northwind seed is loaded under the issuer's URL, and the intake agent's subject, `intake-agent`, whose seeded identity under that issuer belongs to an active `agent`, signs in
- **THEN** the callback answers 400 with the one failure page, sets no session cookie, adds no `auth.session` row, leaves that identity's `last_seen_at` unchanged, and logs `auth.refused` with `reason` `not_a_person`

#### Scenario: a vendor agent

- **WHEN** the Northwind seed is loaded under the issuer's URL, and the Applicant helper's subject, `applicant-helper`, whose seeded identity under that issuer belongs to an active `vendor_agent`, signs in
- **THEN** the callback is refused the same way, with `reason` `not_a_person`

#### Scenario: an app

- **WHEN** the test adds an active `app` principal with an `oidc` identity under the issuer, and that subject signs in
- **THEN** the callback is refused the same way, with `reason` `not_a_person`

#### Scenario: a retired agent

- **WHEN** the intake agent is retired, and a subject whose identity belongs to it signs in
- **THEN** the callback answers 400, adds no `auth.session` row, and logs `auth.refused` with `reason` `retired`

#### Scenario: no groups written

- **WHEN** a subject whose identity belongs to the intake agent signs in with a groups claim holding a value `registry.group_mapping` maps
- **THEN** `registry.group_member` has no row for the intake agent that it didn't have before

#### Scenario: a person is unchanged

- **WHEN** `maya.chen`'s subject signs in after the intake agent's subject was refused
- **THEN** the sign-in succeeds, and the session points at Maya Chen's seeded principal

#### Scenario: the registry's error (unit test)

- **WHEN** `EnsurePrincipal` is called for an identity whose principal is an active `agent`, `vendor_agent` or `app`
- **THEN** it returns `ErrNotAPerson`, and no row in `registry.principal` or `registry.principal_identity` changes
