## MODIFIED Requirements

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
