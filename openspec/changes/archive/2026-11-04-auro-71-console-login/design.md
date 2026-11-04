# Design: AURO-71 console sign-in

ADR-015 is the flow, ADR-012 the identity model, ADR-028 the package layout. The tables are AURO-67's, on `develop`: [docs/data-model.md](../../../docs/data-model.md), with the exact DDL in `openspec/changes/archive/2026-11-03-auro-67-data-model/contract.sql`. This file says what those leave open, and the exact surfaces tests are written against.

## Interfaces

### Contract

```diff
 model Health {
   status: "ok";
   service: string;
   version: string;
 }
+
+/** What a signed-in person may do in Auro. A closed set: anything else an issuer sends is dropped. */
+enum Role {
+  admin,
+  approver,
+  auditor,
+}
+
+/** The signed-in person, for the console's header and role checks. */
+model Me {
+  displayName: string;
+  roles: Role[];
+}
+
+/** Every refusal and failure. title is plain language a person can read; there is no raw code. */
+@error
+model Problem {
+  @statusCode status: 400 | 401 | 403 | 404 | 409 | 500 | 503;
+  title: string;
+  detail?: string;
+}
+
+/** Who is signed in. Answers 401 without a session. */
+@route("/api/me")
+@get
+op getMe(): Me | Problem;
```

`Problem` is AURO-64's draft plus 503, which a database error answers, so AURO-64 reuses it rather than defining its own. Every `Problem` body the middleware writes, for a 401, 403 or 503, is `{"status": <code>, "title": "..."}`. OpenAPI takes `status` from the response line, but the emitted JSON Schema requires it in the body, so the body carries it too. `/auth/*` stays out of TypeSpec: those are browser redirects, not API, and no client generates against them.

### HTTP surface

| Route | Session | Behaviour |
|---|---|---|
| `GET /healthz` | No | As today |
| `GET /auth/login?return_to=` | No | 302 to the issuer with `state`, `nonce` and an S256 `code_challenge`. Sets the login cookie. 503 if the issuer can't be reached |
| `GET /auth/callback` | No | Exchanges the code, verifies the ID token, signs the person in, 302 to the return target. Any failure answers 400 with one static page, the same whatever the reason, linking to `/` |
| `POST /auth/logout` | Yes | Deletes the session row, clears the cookie, 303 to the issuer's end-session endpoint with `client_id` and `post_logout_redirect_uri`. 303 to `/` without a session, or when the issuer has no known end-session endpoint |
| `GET /api/me` | Yes | 401 `Problem` with no redirect when there is no valid session. A session with no roles gets its answer, with `roles: []` |
| All other `/api/` paths | Yes, with a role | 401 as above, 403 `Problem` for a session with no roles, then the generated handler, so an unknown path is 404 |
| `/` | Shell only | GET and HEAD only, otherwise 405. A file in the build is served, and a missing file under `assets/` is 404. Anything else needs a session, or 302 to `/auth/login?return_to=<path and query>` |

Every `/auth/*` response sends `Cache-Control: no-store` and `Referrer-Policy: no-referrer`, and so does `/api/me`. `http.CrossOriginProtection` answers 403 to a non-safe cross-origin request to `/api/` or `/auth/logout`. A database error while reading a session answers 503 with no redirect and leaves the cookie alone, so a blip signs nobody out.

The shell and the failure page send `X-Frame-Options: DENY` and `Content-Security-Policy: frame-ancestors 'none'`. Other apps under the same registrable domain, such as DAE's `*.typeb-lab.online`, count as the same site, so the session cookie would reach the console inside their frame, and `CrossOriginProtection` doesn't stop a real click. That is the only CSP directive in this change; a full policy stays out of scope.

Routes register as `/`, not `GET /`, because `GET /` beside `/api/` panics at startup. `/api/me` and `/api/` are separate mux patterns on the same generated handler. `/api/` adds `RequireAnyRole` after `RequireSession`, and `/api/me` doesn't, so the one exemption is visible where routes are registered. Which role an operation needs is AURO-64's role table, on the strict handler. This change sets the floor: a session with no roles reaches only `/api/me`.

### Cookies

| Cookie | Name on HTTPS / HTTP | Value | Attributes |
|---|---|---|---|
| Session | `__Host-auro_session` / `auro_session` | 32 random bytes, base64url without padding: 43 characters | HttpOnly, SameSite=Lax, Path=/, Secure on HTTPS. No Max-Age: it dies with the row |
| Login | `__Host-auro_login_<first 8 characters of state>` / `auro_login_<first 8 characters of state>` | base64url without padding of the JSON object `{"state", "nonce", "verifier", "return_to"}`, all strings | HttpOnly, SameSite=Lax, Path=/, Max-Age=600, Secure on HTTPS. The callback clears it, on success or failure |

`state` and `nonce` are 32 random bytes as base64url without padding, 43 characters each. A callback whose `state` isn't 43 base64url characters is refused before any cookie is looked up. `auth.session.id` is the `sha256` of the session cookie's 43-character ASCII value, stored as its 32 bytes. A return target over 2,048 bytes becomes `/`, so the login cookie stays under the browser's 4 KB limit. HTTPS or HTTP is read from `AURO_PUBLIC_URL`, never from the request.

### Configuration

| Env | Holds | Required |
|---|---|---|
| `AURO_PUBLIC_URL` | The console's origin, such as `http://127.0.0.1:8080`. The redirect URI is this plus `/auth/callback`, never built from the Host header. `http://` is accepted only for `127.0.0.1` and `localhost` | Yes |
| `AURO_ISSUERS_FILE` | Path to the issuer file. The image sets `/etc/auro/issuers.yaml` | Yes |
| `DATABASE_URL` | Postgres URL for `auro_registry_login`, which holds `auro_registry`. `make db-reset` creates it on a laptop, and `docs/DEPLOYMENT.md` on DAE | Yes |
| `ADDR` | `host:port`. The default is `127.0.0.1:8080`, and the image sets `:8080` | No |

These are read only when the binary serves. `-version`, `-migrate` and `-healthcheck` read nothing new, because the migrate service holds only `AURO_MIGRATE_DATABASE_URL`.

A missing value, an unknown field in the file, an unset name in it, an empty secret env, or a plain-HTTP issuer URL away from this machine stops the binary at startup, naming the variable or field. Loading is two steps: the file is parsed strictly, then the env it names is checked, so a parser test needs no env.

```yaml
login: keycloak                     # the one issuer this deployment signs people in with
issuers:
  keycloak:
    url: ${KEYCLOAK_PUBLIC_URL}/realms/auro
    client_id: auro-registry
    scopes: [openid, profile]
    credential: { kind: secret, env: KEYCLOAK_AURO_CLIENT_SECRET }
    claims: { subject: sub, name: name, roles: roles, groups: roles }
```

`${NAME}` in `url` is the only expansion. After it, `url` must be `https://`, or `http://` on `127.0.0.1` or `localhost`, the same rule as `AURO_PUBLIC_URL`. Discovery, signing keys and tokens all travel on it, so plain HTTP across a network would let anyone on the path swap the keys and forge ID tokens. `config/identity/issuers.yaml` serves laptops and DAE alike, because the URL comes from `KEYCLOAK_PUBLIC_URL`, which also sets Keycloak's `KC_HOSTNAME` in both places. Keycloak's groups are read from the `roles` claim: the realm has no groups, and AURO-67's seed maps the role values `admin`, `approver` and `auditor` to its three groups, so a seeded person who signs in meets their own groups.

`config/identity/issuers.example.yaml` also holds an Entra block with `subject: oid`, `groups: groups` and `kind: assertion`. It parses, so it can't rot. If `login:` points at an `assertion` issuer, the binary stops with a clear message until that credential exists. `identity` reports a missing `name` claim as missing, with `HasName` false, and fills in nothing. The one fallback is at `/api/me`, under Data changes.

### Keycloak

Both realm files change the same way. One protocol mapper on `auro-registry` puts realm roles in a top-level, multivalued `roles` claim in the ID token. Redirect URIs become exactly `http://127.0.0.1:8080/auth/callback` and `http://127.0.0.1:5173/auth/callback` locally, and `${AURO_PUBLIC_URL}/auth/callback` on DAE. Post-logout URIs become exactly those origins plus `/`, and `webOrigins` is empty.

Compose sets `KC_HOSTNAME` from `KEYCLOAK_PUBLIC_URL`, which is `http://127.0.0.1:8081` on a laptop. In dev mode the issuer otherwise follows the Host header, go-oidc compares it exactly, and the issuer keys `principal_identity` and the seed's rows.

### DAE

DAE runs the registry already, so this change carries its configuration.

- **`deploy/compose/coolify.yaml`:** the `registry` service gets `AURO_PUBLIC_URL`, `KEYCLOAK_PUBLIC_URL` and `KEYCLOAK_AURO_CLIENT_SECRET`, which the resource already holds for Keycloak, and a new secret, `DATABASE_URL`, for `auro_registry_login`. It goes into `coolify.env.example` too.
- **`cmd/registry/Dockerfile`:** copies `config/identity/issuers.yaml` to `/etc/auro/issuers.yaml` and sets `AURO_ISSUERS_FILE`. The file holds a placeholder and no secret, like the Keycloak image's realm. A client's deployment mounts its own file there.
- **`docs/DEPLOYMENT.md`:** gains two steps before the first deploy that carries this change. One creates `auro_registry_login` in role `auro_registry`, with `\password` like the migrate login. The other makes the realm edits above in the admin console, because DAE imports its realm only on first start. Its post-deploy check changes too: `/` now answers 302 to `/auth/login`, not 200 with `text/html`.

The registry reaches Keycloak at its public URL, as a browser does.

### Go packages (ADR-028)

| Package | Exports the rest of the code uses |
|---|---|
| `internal/identity` | `Load(path) (Config, error)` parses. `Config.Check(getenv) error` checks env and expands `url`. `Issuer.AuthCodeURL(ctx, state, nonce, verifier) (string, error)`, `Issuer.Exchange(ctx, code, verifier) (rawIDToken string, err error)`, `Issuer.Verify(ctx, rawIDToken, nonce) (Claims, error)`, `Issuer.EndSessionURL(ctx, postLogoutURI) (string, error)`. `Claims{Issuer, Subject, Name, HasName, Roles, Groups, HasGroups}`. The only reader of `sub`, `oid` and `roles`. Discovery is lazy and retried, so an issuer outage never fails `/healthz`, and every call to the issuer has a 5 s deadline. An IdP client, so the named `net/http` exception |
| `internal/auth` | `Service.Begin(ctx, returnTo) (Login, redirectURL, error)`; `Service.Complete(ctx, login, gotState, code) (cookieValue, returnTo, error)`; `Service.Resolve(ctx, cookieValue) (Session, error)`, where `Session{PrincipalID uuid.UUID, DisplayName string, Roles []string}`, which returns `ErrNoSession` for a missing, expired, idle or retired session, so any other error is the database's; `Service.End(ctx, cookieValue) (logoutURL, error)`; `SafeReturnTo(string) string`. Plain values only. Declares two small interfaces: `Store`, met by Postgres, and `Issuer`, met by `identity.Issuer`. Fakes of both are in `internal/auth/authtest`, which only tests import |
| `internal/registry` | `EnsurePrincipal(ctx, tx, identity.Claims) (principalID, identityID uuid.UUID, err error)` and `ReplaceObservedGroups(ctx, tx, principalID, issuer, values) error`, both in the caller's transaction |
| `internal/api` | `NewHandler(Config, *auth.Service, *Server) http.Handler`: the whole mux. `Server` implements the generated strict interface, starting with `GetMe`. `type Caller func(r *http.Request) (principalID uuid.UUID, roles []string, ok bool)` and `SessionCaller`, which reads the session that `RequireSession` put in the request's context. Files: `auth_routes.go`, `middleware.go`, `me.go`, `server.go` |

`internal/console.Handler` takes a gate for the shell branch, answers 404 for a missing file under `assets/` and 405 for a method other than GET or HEAD. Group 4 updates its one caller in `cmd/registry` with an open gate, which group 7 replaces.

`Resolve` reads `auth.session` joined to `registry.principal`, for its status and display name, and to `registry.principal_identity` through `identity_id`, for the subject. That's a read across two areas, raised here as ADR-028 asks: it runs on every API request, and one query on primary keys beats three round trips. Group membership lives in `internal/registry`, because those are its tables.

Ids are UUIDv7 from `github.com/google/uuid`. It's the type oapi-codegen generates and AURO-64 uses, so there is one UUID type at the API boundary.

### What AURO-64 builds on

AURO-64 (auro#52) plans its API on this change.

- **`api.Caller` and `api.SessionCaller`:** the signature AURO-64 wrote.
- **One `Server` and one strict handler:** AURO-64's operations are methods on `Server`, and its role table wraps the strict handler inside `NewHandler`. Its draft mounts a second `Handler()` from `cmd/registry` instead.
- **`Problem`:** defined in this contract, with 503 added to AURO-64's draft.
- **`sqlc`:** set up by whichever change lands first.

AURO-64's role table should refuse an operation it doesn't list, so a new operation is closed until someone names its roles. Otherwise an `auditor` reaches any operation that forgets its row.

## Data changes

None. No migration, no backfill, no rollback of data. Sign-in is one transaction as `auro_registry`:

1. `pg_advisory_xact_lock(hashtextextended(issuer || ' ' || subject, 0))`, so two callbacks for one subject run one after the other. `ON CONFLICT` alone would leave the loser's principal behind, and principals are never deleted.
2. Look up `principal_identity` by issuer and subject, and set its `last_seen_at`.
3. On a miss, insert into two tables. Never link by email.
   - `principal`: `type = person`, `source = observed`, `status = active`, `key = null`, `display_name` from the claim or null without one, and `first_seen_at`, `created_at` and `updated_at` set to now.
   - `principal_identity`: `kind = oidc`, `source = observed`, and `created_at` and `last_seen_at` set to now.
4. Refuse the sign-in if the principal is `retired`. For an observed principal, refresh `display_name` from the claim when `HasName`, and leave it when the claim is missing. Seeded and declared names belong to the seed and apply, so they stay.
5. If `HasGroups`: delete the person's `group_member` rows with `source = observed` and this issuer, then insert one row per distinct group that the claim's values map to in `group_mapping` for this issuer. Two values can map to one group, and a claim can repeat a value, so the insert selects `DISTINCT group_id`; one row per value would break `group_member`'s key and refuse the sign-in. Unmapped values are ignored. Seeded and declared rows have their own keys and stay. If the claim is absent, leave everything, because Entra omits it on overage.
6. Delete expired sessions, then insert `auth.session`. `id` is as above, with `principal_id`, `identity_id`, and `roles` from the allow-list. `created_at` and `last_seen_at` are the transaction's `now()`, `expires_at` is that plus 8 h, so the two differ by exactly 8 h, and `data` is `{}`.

`Resolve` fails with `ErrNoSession` if `expires_at` has passed, `last_seen_at` is over 1 h old, or the principal is retired. It writes `last_seen_at` at most once a minute. `Session.DisplayName`, and so `/api/me`'s `displayName`, is the principal's `display_name`, or the subject of the session's identity when that is null. `auth.session.data` stays `{}`: no IdP token, and CSRF needs no per-session value.

## Test strategy

**Locked tests are black-box**, in `tests/acceptance/auro-71-console-login/`, because the test author's checkout holds only `.claude/agents`, `api`, `openspec`, `proto`, `scripts` and `tests`. They rely on what this file states, plus:

- **Tables:** `openspec/changes/archive/2026-11-03-auro-67-data-model/contract.sql`, the DDL on `develop`.
- **The database:**
  - `dbtest.New(t)` from `github.com/Type-B-Digital/auro/internal/db/dbtest` returns a `*dbtest.DB` already bootstrapped and migrated. Its `URL` is the container's superuser, and its `Pool`, a `*pgxpool.Pool`, uses that login.
  - `d.Seed(t)` loads the Northwind seed as `auro_migrate`. Run `ALTER DATABASE auro SET auro.seed_issuer = '<fake issuer URL>'` through `Pool` first, so the seeded people sit under the fake issuer. AURO-67's locked tests use the same helper.
  - Seeded people are named by `registry.principal.key`, such as `maya.chen`. A test reads a seeded person's subject from `registry.principal_identity` by SQL.
- **The registry's login:** create it through `Pool` with `CREATE ROLE auro_registry_login LOGIN PASSWORD '<random>' IN ROLE auro_registry`. Then give the binary a `DATABASE_URL` with that user and password, on `URL`'s host, port and database.
- **The binary:** run `go build -o <temp dir>/registry ./cmd/registry` from the folder holding `go.mod`. Run it with `ADDR=127.0.0.1:<free port>` and the env above, and read its JSON log lines from stdout.
- **The shell:** CI builds no console, so `internal/console/dist` holds only `.gitkeep`, which git ignores beside a build. If `dist/index.html` is missing, the test writes `index.html` and `assets/acceptance.js` there before building and removes only those two afterwards. If a console build is there, it uses the first file under `dist/assets/`.
- **The issuer:** their own fake, an `httptest` server signing RS256 with its own key through `crypto/rsa`. It serves discovery, JWKS, an authorize redirect, an end-session endpoint, and a token endpoint that checks the PKCE verifier and the client secret. The token endpoint answers `id_token`, an `access_token` and `token_type: Bearer`, because x/oauth2 refuses a token response with no `access_token`. The tests choose each token's claims and defects, and write an issuer file with a literal `url` pointing at it.
- **Imports:** only the standard library, `pgx` and `dbtest`. Those are direct requirements on `develop`, so the tests compile from the day they're locked and leave `go mod tidy` alone.
- **Arranging state,** such as ageing a session or breaking a read, is direct SQL through `Pool`.

They need no browser. CI runs them on this change's final PR only (ADR-008, AURO-82).

**Implementer's tests.** Unit tests with each group, in the package, on `authtest`. They include:
- table tests for claim mapping with Keycloak, Authentik and Entra fixtures, all fictional, and the example file's parse
- `dbtest` tests of `internal/registry` and the Postgres store through `auro_registry`
- Vitest with Orval's MSW handlers for Sections and the 401 path, because CI has no browser

Scenarios marked "(unit test)" in `specs/` are these.

**Scripted walkthrough, local.** Playwright on real Keycloak runs the scenarios marked as walkthroughs in `specs/`. Real tokens are checked here, including that the mapper does what this file says. A registry has one `AURO_PUBLIC_URL`, so it runs twice with a restart between:
- Against 8080 (Go's gate), with `AURO_PUBLIC_URL=http://127.0.0.1:8080`.
- Against 5173 (the console's 401 path), with `AURO_PUBLIC_URL=http://127.0.0.1:5173`, while Vite proxies `/auth/` and `/api` to 8080.

**Human walkthrough.** Sign in against Type B's Authentik with a second issuer block, on a laptop, as a test account made for it, not anyone's own account, so no real person's data reaches Auro. Authentik signs with HS256 unless an RSA key is selected, and the verifier pins RS256, so the client needs that key.

## Non-functional requirements

- **Performance.** Not on the hook or gateway path. `/api/*` adds one primary-key join per request, plus an update at most once a minute per session. Sign-in itself makes three network calls and is not budgeted.
- **Security.**
  - **Tokens.** The browser never holds an IdP token, and none is stored. The flow is the authorization code flow with PKCE S256, state and nonce. The code compares the nonce itself, because go-oidc doesn't check it, and the verifier pins RS256. The client authenticates to the token endpoint in the POST body (`AuthStyleInParams`).
  - **Return target.** `return_to` accepts relative paths only, and is checked again at use, not just at `/auth/login`, since the cookie isn't signed.
  - **Login cookie.** It's unencrypted on purpose. Its contents are one-time values bound to that browser, and `__Host-` stops another subdomain planting one. Encrypting it adds a key to every client install and protects nothing we can name.
  - **Session storage.** Sessions are stored as a hash, so a database read yields no usable cookie. A session with no roles reaches only `/api/me`, so a new route stays closed to someone who can merely sign in.
  - **Failures.** Failed sign-ins answer the same page whatever the reason. Issuer calls time out after 5 s. A non-loopback `http://` public URL stops the binary, so Secure and `__Host-` can't be turned off by accident, and so does a non-loopback `http://` issuer URL, so keys and tokens never cross a network in the clear.
  - **Framing.** The shell and the failure page can't be framed, so a sibling app on the same domain can't trick an approver into clicking.
- **Accessibility.** The sign-out control is a real form button, and the name and roles are plain text in the header. The denied state follows ADR-017.
- **Privacy.** Sign-in stores a display name and the subject, as the data model already says. Logs carry principal IDs and reason codes, never a name, claim, code, state, cookie or token. Demo identities are fictional Northwind staff.

## Rollout and rollback

DAE runs the registry today, and group 7 makes it refuse to serve without its configuration. So DAE needs its values and the two by-hand steps in `docs/DEPLOYMENT.md` before the first deploy that carries this change, the same pattern AURO-67 used for the migrate login. Deploys are manual dispatches, so nothing reaches DAE by accident. Sign-in on DAE also needs Keycloak there to answer, which is AURO-2's fix.

On laptops, each developer's `.env` gains the new values from `deploy/.env.example`, and `make db-reset` has already made the login. Rollback is redeploying the previous image tag. The session rows it leaves are harmless and expire. No schema or data goes with it.

## Observability

`slog` events are `auth.signed_in`, `auth.signed_out` and `auth.refused`. Each is one JSON line whose `msg` is the event name, with `principal_id` as a key where it's known. `auth.refused` also carries `reason`, from this fixed list. Each refusal has exactly one reason, checked in this order:

| `reason` | When |
|---|---|
| `bad_state` | Anything wrong with the state: it's malformed, no login cookie matches it, the cookie can't be decoded, or the cookie's state differs |
| `issuer_error` | The callback carries `error=` from the issuer instead of a code |
| `issuer_unreachable` | The issuer doesn't answer within 5 s, at `/auth/login` or during the exchange |
| `exchange_failed` | The token endpoint refuses the code, the verifier or the client secret, or answers with no ID token |
| `invalid_token` | The ID token fails any check: signature, algorithm, `iss`, `aud`, `exp`, `nonce`, or a missing subject |
| `retired` | The principal is retired |
| `database` | The sign-in transaction fails |

A 503 at `/auth/login` is an `issuer_unreachable` refusal, and its line also carries the issuer URL and the error. `/healthz` does not reflect issuer or database health. Nothing logs `/auth/*` requests. AURO-64's per-request line covers `/api/` only, and whatever logs `/auth/*` later must drop query strings (ADR-017), because `code` is in a URL.

## Risks

- **Keycloak on DAE.** It answers 503 today (AURO-2). DAE sign-in waits for it; everything else runs on a laptop.
- **The registry calling Keycloak on DAE.** It goes out through the public domain from inside Coolify, which nobody has tried. If that path fails, `/auth/login` answers 503 on DAE, and the fix is a plan amendment. The first DAE sign-in checks it.
- **The issuer URL.** Changing it orphans every identity under it, because the URL is part of the key. That's why `KC_HOSTNAME` is set, and why `KEYCLOAK_PUBLIC_URL` must not change on DAE (`docs/DEPLOYMENT.md` already says so).
- **Groups from roles.** Keycloak's groups come from its roles because the seed maps them that way. If the realm gains real groups, the issuer file and the seed's mappings change together.
- **AURO-64's dependency.** AURO-64 builds on `Caller`, `Server` and `Problem`, so a change to any of them changes its plan too.
- **Keycloak's logout page.** Keycloak shows a confirmation page, because we store no `id_token_hint`. Someone who closes it instead of confirming keeps their Keycloak session, and their next sign-in needs no password. Accepted for the demo: the alternative is storing an IdP token.
- **Roles at sign-in.** Roles are read at sign-in, so a removed role lasts until the session ends, 8 h at most, and a newly granted role needs a fresh sign-in.
- **The Vite case.** It differs from production: Vite serves the shell, so Go's gate never fires there and only the console's 401 path runs. The walkthrough covers both for this reason.
- **Machine callers.** `/api/` assumes a session. Connect, the CLI and the Teams bot will need another way in, and whoever adds it must not weaken this chain.
- **Orval's shape change.** `forceSuccessResponse` changes every generated function's return shape. It lands in group 1, while `/api/me` is the only operation, and AURO-64's console code is written against it.

**If this is wrong, and how we would know.**
- **A broken gate** shows at once: the walkthrough signs in on both ports, and an unauthenticated `/api/me` must answer 401.
- **A subtler verification mistake** wouldn't show in normal use, which is why the token and `return_to` tables are locked tests.
- **A wrong claim mapping** shows on the first real sign-in as a person with no roles, within minutes of `make up`.
- **A missing DAE value** stops the registry at startup, so the deploy's version check fails rather than serving an open console.

## Stop and amend, specific to this plan

- Any table, column or grant not in AURO-67's `contract.sql`.
- Storing an IdP token anywhere, or putting one in the browser.
- A new cookie, or any change to the attributes in the table above.
- A second sign-in path, including a shortcut for tests or a local bypass in the binary.
- Any path under `/api/` that answers without a session.
- Any path under `/api/` other than `/api/me` that answers a session with no roles.
- Anything in `internal/` reading `sub`, `oid` or `roles` outside `internal/identity`.
- A change to `Caller`, `Server` or `Problem` that AURO-64's plan doesn't follow.

## I'm not sure about

Thahsan's section. The six prompts from drafting, answered on 2 Nov 2026.

- **Who reviews this plan and writes the locked tests?** Thahsan, for now, to move faster. The exception and what it costs are in `deviations.md`. Sub PRs keep a second reader.
- **How do we test Entra from a laptop by 13 November, when ADR-013 says no secret?** A time-boxed secret on the demo tenant's console app, for that test only, removed afterwards. It uses `kind: secret`, so it needs no code beyond this change. The deployed demo stays on the federated assertion, and ADR-013 now names the exception.
- **Is 8 h absolute and 1 h idle right, given a presenter leaving the console open on stage?** Yes. The presenter signs in before going on, and the numbers don't move for the demo.
- **Is an unencrypted login cookie acceptable, knowing a security reviewer may ask?** Yes, for the reasons under Security.
- **Should a person with no roles get a session?** Yes, so a first sign-in leaves a principal to grant roles to. That session reaches only `/api/me` and the shell. This changed the draft, which left every other `/api/` route to remember its own role check.
- **YAML for the issuer file?** Yes. It's a file people edit and comment by hand, and the module already resolves it indirectly.

Still open:
- Nobody has read a real Keycloak ID token yet, so the `roles` mapper is unconfirmed until the check in group 1.
- DAE sign-in can't be tried until Keycloak answers there.
