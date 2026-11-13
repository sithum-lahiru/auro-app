# Design: AURO-119 console sign-in with a federated client assertion

This is groups 2 and 3 of AURO-62's first draft (#132, `40456a98`), moved here on 10 Nov and brought up to date with `develop`. Steps 1 and 4 of the sign-in below are AURO-71's and don't change.

Sign-in on UAT:

1. `/auth/login` sends the browser to the demo tenant's authorize endpoint, as today.
2. At `/auth/callback`, the registry asks the VM's metadata service for a token for `api://AzureADTokenExchange`, as the console identity.
3. The registry exchanges the code with that token as `client_assertion` (RFC 7523), and sends no secret. Entra checks the token against the console app's federated credential and returns the ID token.
4. Verification, claim mapping and the session are AURO-71's.

## Interfaces

There's no TypeSpec or `.proto` change. This change touches the issuer file's format, `internal/identity`'s Go API, and a new adapter package.

### The issuer file

`config/identity/issuers.example.yaml`:

```diff
-# client_id    Auro's client at that issuer.
+# client_id    Auro's client at that issuer. ${NAME} reads an env var, as in url.
 # scopes       Must include openid.
 # credential   kind: secret reads the client secret from the env var named by env.
-#              kind: assertion is ADR-013's federated credential. It parses, and
-#              the registry refuses to sign in with it until it's built.
+#              kind: assertion is ADR-013's federated credential: a token from
+#              source, sent in place of a secret. The one source is azure_vm,
+#              the VM's user-assigned identity, whose client ID is in env.
 ...
   entra:
     url: https://login.microsoftonline.com/${ENTRA_TENANT_ID}/v2.0
-    client_id: 00000000-0000-4000-8000-00000000a071
+    client_id: ${ENTRA_CONSOLE_CLIENT_ID}
     scopes: [openid, profile]
-    credential: { kind: assertion }
+    credential: { kind: assertion, source: azure_vm, env: AURO_CONSOLE_IDENTITY_CLIENT_ID }
     claims: { subject: oid, name: name, roles: roles, groups: groups }
```

New `config/identity/issuers.entra.yaml`, copied to `/etc/auro/issuers.entra.yaml` in the registry image. `AURO_ISSUERS_FILE`'s default stays `/etc/auro/issuers.yaml`.

```yaml
# The issuer file for a deployment that signs people in with Entra from an Azure
# VM: UAT today (AURO-62). The tenant and both client IDs come from the env, so no
# tenant's values are in the repo or the image.
login: entra
issuers:
  entra:
    url: https://login.microsoftonline.com/${ENTRA_TENANT_ID}/v2.0
    client_id: ${ENTRA_CONSOLE_CLIENT_ID}
    scopes: [openid, profile]
    credential: { kind: assertion, source: azure_vm, env: AURO_CONSOLE_IDENTITY_CLIENT_ID }
    # The console app sends no groups claim, and its role values match the realm's.
    # The Northwind seed maps those values to its groups, as it does on Keycloak.
    claims: { subject: oid, name: name, roles: roles, groups: roles }
```

The rules:

| Where | Rule |
|---|---|
| `Load` | `kind: secret` needs `env`, and refuses `source` |
| `Load` | `kind: assertion` needs `source` and `env`. A bare `{ kind: assertion }` is refused with a message naming `assertion` and `credential.source`, which keeps AURO-71's locked "an unsupported credential" test passing (`tests/acceptance/auro-71-console-login/config_test.go:138-150`) |
| `Check` | A `source` the binary doesn't have is refused, for every issuer, naming `assertion` and `credential.source` |
| `Check` | For the login issuer's assertion, an unset or empty `env` var is refused, naming the var |
| `Check` | `client_id` expands `${NAME}` as `url` does, for every issuer, with the same error. The expanded value is used everywhere the client ID is: the authorize URL, the token request and the ID token's audience check |

### `internal/identity`

```diff
+// An AssertionSource gives the token a client sends in place of a secret, as an
+// RFC 7523 client assertion. It is asked once for each code exchange.
+type AssertionSource interface {
+	Assertion(ctx context.Context) (string, error)
+}
+
+// Sources are the assertion sources a binary has, by the name an issuer file
+// gives in credential.source. Each takes the value of the credential's env var.
+type Sources map[string]func(env string) AssertionSource
+
+// Logged wraps a source so each failure logs identity.assertion_failed at warn,
+// with the source's name and the HTTP status when the error carries one. It
+// never logs the token or a response body.
+func Logged(name string, src AssertionSource, logger *slog.Logger) AssertionSource

-func (c *Config) Check(getenv func(string) string) error
+func (c *Config) Check(getenv func(string) string, sources Sources) error
```

An error carries a status by having an `HTTPStatus() int` method, so `internal/identity` never imports an adapter (ADR-009).

`credential` gains `Source`, read from `source`. `Check` builds the login issuer's source from `sources[name](getenv(env))`, and `Issuer` gains an unexported `assertion AssertionSource`. When it's set, `Exchange` asks it for a token inside the issuer's 5-second timeout (`issuerTimeout`), then adds `client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer` and `client_assertion` with `oauth2.SetAuthURLParam`. `ClientSecret` stays empty. `AuthStyleInParams` already sends `client_id` in the body and omits an empty secret (`x/oauth2` v0.37.0, `internal/token.go:186-195`), so `x/oauth2` needs no change.

A source error fails the exchange as `ErrExchange` before the token endpoint is called. `internal/auth` then refuses with `exchange_failed`, and the callback gives AURO-71's one failure page.

Nothing is cached in `internal/identity`. Each exchange asks the source, and the metadata service caches its own tokens.

Only `cmd/registry` and `internal/identity`'s own tests call `Check`. AURO-71's locked tests run the binary, so the signature change doesn't touch them.

### `internal/azurevm` (new)

```go
// Package azurevm gets tokens from an Azure VM's instance metadata service, for a
// user-assigned managed identity. It is the only package that knows that service
// (ADR-009), and it uses net/http alone, with no Azure SDK.
package azurevm

// Endpoint is the metadata service's token address on every Azure VM.
const Endpoint = "http://169.254.169.254/metadata/identity/oauth2/token"

// Identity is one user-assigned identity on this VM, by its client ID.
type Identity struct{ /* endpoint, client ID, HTTP client */ }

// New is that identity on this VM. NewAt asks another endpoint, for tests.
func New(clientID string) *Identity
func NewAt(endpoint, clientID string) *Identity

// Assertion is a token for api://AzureADTokenExchange, the audience a federated
// credential on an Entra app trusts.
func (i *Identity) Assertion(ctx context.Context) (string, error)

// StatusError is an answer other than 200, by status only, never by body.
type StatusError struct{ Status int }

// HTTPStatus is the status, for identity.Logged.
func (e StatusError) HTTPStatus() int
```

The request is one `GET` with `Metadata: true` and the query `api-version=2018-02-01`, `resource=api://AzureADTokenExchange` and `client_id=<id>`. The HTTP client's transport sets `Proxy: nil`, it follows no redirects, and it reads at most 64 KiB. `.golangci.yml` adds `"!**/internal/azurevm/**"` to `no-http-in-domain`'s exceptions, so a reviewer sees it, and ADR-028's list of those exceptions names it as a client of the VM's metadata service, so the ADR and the lint config agree.

### `cmd/registry`

```diff
-	if err := issuers.Check(getenv); err != nil {
+	sources := identity.Sources{
+		"azure_vm": func(id string) identity.AssertionSource {
+			return identity.Logged("azure_vm", azurevm.New(id), logger)
+		},
+	}
+	if err := issuers.Check(getenv, sources); err != nil {
```

The binary only wires (ADR-028), and it has no override for the metadata address.

## Data changes

None. No schema, migration, seed or grant.

## Test strategy

**Locked tests** (`/tests-from-plan`, in Go under `tests/acceptance/auro-119-console-assertion/`):

- **Config**, through the registry binary as AURO-71's harness runs it: the assertion with no source, with an unknown source, and with an empty identity env var, and `${NAME}` in `client_id`. The refusals need no network.
- **The exchange**, at package level: `auth.New(auth.NewPostgres(pool), issuer, publicURL)` against the test database, as AURO-71's harness sets it up, with a real `identity.Issuer` holding a fake source, and a fake issuer whose token endpoint records the request body. It covers a fresh assertion for each exchange, none at start-up or `/auth/login`, and no `client_secret`. When the source fails, the token endpoint sees no call, the callback refuses, and the `auth.session` row count is unchanged. `authtest`'s fake store isn't used, because it can't show `auth.session`. The binary can't run these, because `azure_vm` always asks `169.254.169.254`, which answers or not depending on the machine running the test.
- **The failure log**, at package level: a fake source that fails with an error carrying `HTTPStatus() 404`, wrapped in `identity.Logged` with a `slog` handler that records every line. Exactly one `identity.assertion_failed` line at warn, with `source` and `status=404`, and no line holds the fake assertion's string or the error's body text. That the registry wraps `azure_vm` in `Logged` is the implementer's unit test.
- **The metadata request**, at package level: `azurevm.NewAt` against a fake metadata server, covering the query, the header, the refusals and the body never appearing in an error.
- **The proxy rule.** It can't be tested against the fake, because the fake is on loopback and Go never proxies loopback, so a client that honoured `HTTP_PROXY` would still pass. Instead, `NewAt` points at `http://192.0.2.1/metadata/identity/oauth2/token`, TEST-NET-1, which answers nothing. `HTTP_PROXY` and `HTTPS_PROXY` point at a recording server on loopback. The proxy must see no request, and the call must fail within a short context deadline. `TestMain` also clears `NO_PROXY` and `no_proxy`, because a runner's value that matched `192.0.2.1` or `*` would let a proxy-honouring client skip the recording proxy and pass for the wrong reason. Go reads the proxy env once per process, so the test package sets all four in `TestMain`, before any request.

**The implementer's unit tests:** the issuer file rules, the example and Entra files (the two "(unit test)" scenarios), and the registry's wiring, including the `Logged` wrap.

**A human check**, in AURO-62's task 7.2, not here: the first UAT deploy signs Maya Chen in through Entra and lands her in the console, and the console app has no secret. Nothing in this change can reach Entra or a real metadata service.

## Non-functional requirements

- **Performance.** A UAT sign-in gains one call to the VM's link-local metadata address, which caches tokens, inside the issuer's 5-second timeout. Laptops and DAE are unchanged.
- **Security.** The console app holds no secret or certificate. The metadata client ignores proxies, so a proxy env var can't send the identity's token off the VM, follows no redirects, reads a bounded body and puts no body in an error. The assertion is never logged. Known gap, accepted in AURO-62 and recorded for AURO-4: any container on the VM can reach the metadata service and get the console identity's token.
- **Accessibility.** N/A. Nothing in the console changes.
- **Privacy.** No personal data is added. The tenant ID and client IDs live in Coolify, never in the repo or the image. The decision log is untouched (ADR-022).

## Rollout and rollback

| By | What |
|---|---|
| Mon 16 Nov | Plan self-reviewed (`/plan-review`) and merged into `AURO-119/mthahzan/ConsoleAssertion`. Thahsan writes and merges the locked tests (`/tests-from-plan`) |
| Tue 17 Nov | Group 1 (`-Assertion`) and group 2 (`-AzureVM`) merged into the feature branch |
| Wed 18 Nov, morning | Final PR into `develop`, before the tech lead cuts the frozen branch |
| Wed 18 Nov | AURO-62 task 7.2: UAT's first deploy and sign-in |

Laptops and DAE never take the new path, because `issuers.yaml` and the default `AURO_ISSUERS_FILE` don't change. Rollback is reverting the squash commit. UAT then can't sign in until it's restored, which is today's state.

## Observability

- The registry logs `identity.assertion_failed` at warn, with `source` and `status` when there is one, beside AURO-71's `exchange_failed` refusal.
- Entra's sign-in logs show the console app's federated credential use, and refusals such as AADSTS70021 (no matching federated credential) and AADSTS700016 (unknown client).

**If this is wrong, and how we would know.** At UAT's first sign-in on Wed 18 Nov: the failure page, with `identity.assertion_failed` (the metadata service) or `exchange_failed` alone (Entra refused the assertion) in the registry's log.

## Risks

- **High: the date.** It has to be on `develop` by Wed 18 Nov, three working days from this plan. The design is the one already reviewed in #132, and each group is small, so the risk is review time, not build time. If the final PR isn't open by Wed morning, the tech lead decides that day whether the frozen branch waits.
- **Medium: the code flow with a federated credential first runs on UAT.** Microsoft documents a managed identity as a federated credential mainly for client credentials. AURO-62's group 1 proves the trust from the VM with a client credentials call. The authorization code flow is first exercised at UAT's first sign-in on Wed 18 Nov, eight days before the freeze.
- **Medium: containers reaching the metadata service.** Docker's bridge network normally routes `169.254.169.254` through the host. AURO-62's group 1 checks it from a container on the VM.

## Stop and amend, specific to this plan

- Any client secret or certificate on the console app, even for a day.
- Any Go dependency, including the Azure SDK.
- A metadata address override in the registry binary.
- Any change to `config/identity/issuers.yaml`, or to the image's default `AURO_ISSUERS_FILE`.
- Any change to claim mapping, sessions or the callback's failure handling.

## I'm not sure about

Thahsan, on 13 Nov 2026, from the pre-review's prompts:

1. **Has AURO-62's group 1 proved the trust from the VM?** That is, a container on Docker's bridge network reaches the metadata service, and a client credentials call with the console identity's token succeeds against the console app. If neither has run, UAT's first sign-in on Wed 18 Nov is the first proof of both, with eight days to the freeze.
2. **Unknown sources on issuers nobody signs in with.** This design refuses an unknown `source` on every issuer in the file, as `url` already fails for every issuer. Refusing it only on the login issuer would let a file carry an issuer this binary can't use. Which is right?
3. **A cold metadata service.** Microsoft advises retrying the metadata service on 410, 429 and 5xx, and it can answer 410 for about 70 seconds after a VM starts. This design doesn't retry, so a sign-in just after a deploy may get the failure page and work on the next try. Is that acceptable for the demo, given the 5-second budget a retry would share with the token request?
