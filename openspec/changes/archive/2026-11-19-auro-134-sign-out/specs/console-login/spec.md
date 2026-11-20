## RENAMED Requirements

- FROM: `### Requirement: Sessions live in Postgres and hold no token`
- TO: `### Requirement: Sessions live in Postgres and hold only what sign-out needs`

## MODIFIED Requirements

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
- **THEN** they land on that exact URL, and the header shows "Maya Chen" and `admin`

#### Scenario: each role (walkthrough)

- **WHEN** `jordan.blake` and `priya.nair` each sign in
- **THEN** the header shows `approver` and `auditor` respectively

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

## ADDED Requirements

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
