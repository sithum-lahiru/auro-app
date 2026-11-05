# Console login

## MODIFIED Requirements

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

### Requirement: Sessions live in Postgres and hold no token

The session cookie SHALL be an opaque random value, the database SHALL hold only its hash, and no IdP token SHALL be stored anywhere.

#### Scenario: what is stored

- **WHEN** a sign-in completes
- **THEN** `auth.session.id` is the 32-byte `sha256` of the cookie's ASCII value, `expires_at` is exactly 8 hours after `created_at`, `data` is `{}`, the cookie value appears in no column, and neither the ID token nor any IdP token appears in any column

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
- **THEN** the expired row is deleted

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

`POST /auth/logout` SHALL delete the session and send the browser to the issuer's end-session endpoint when there is one.

#### Scenario: signing out

- **WHEN** a signed-in browser posts to `/auth/logout` from the same origin
- **THEN** the `auth.session` row is gone, the cookie is cleared, and the response is 303 to the issuer's end-session endpoint with `client_id` and `post_logout_redirect_uri`, and the old cookie then gets 401 from `/api/v1/me`

#### Scenario: signing out with no session

- **WHEN** a browser with no session cookie posts to `/auth/logout` from the same origin
- **THEN** the response is 303 to `/`

#### Scenario: an issuer with no end-session endpoint

- **WHEN** the issuer's discovery document has no `end_session_endpoint`, and a signed-in browser signs out
- **THEN** the session row is gone, and the response is 303 to `/`

#### Scenario: logout is not a GET

- **WHEN** `GET /auth/logout` is requested
- **THEN** no session is deleted

### Requirement: The console follows the session

The console SHALL load only with a known user, send the person to sign in when their session ends, and never hold a token. The walkthrough scenarios are Playwright on real Keycloak, because CI has no browser. They run once against the embedded console on port 8080, and once against the Vite server on port 5173, with `AURO_PUBLIC_URL` set to that origin each time.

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

- **WHEN** the person presses sign out and confirms at the issuer
- **THEN** opening the console again asks for credentials

#### Scenario: no token in the browser (walkthrough)

- **WHEN** a signed-in page runs `document.cookie` and reads `localStorage` and `sessionStorage`
- **THEN** no cookie value, ID token or access token is present

#### Scenario: a 401 on a mutation (unit test)

- **WHEN** a mutation answers 401 in a Vitest Section test with MSW
- **THEN** the Section shows "session ended", the typed text remains, and no redirect happens

#### Scenario: no roles (unit test)

- **WHEN** `/api/v1/me` reports `roles: []` in a Vitest test with MSW
- **THEN** the console shows the denied state with its plain reason
