# Design: AURO-85 API conventions

ADR-030 is the rule set. ADR-014 is the toolchain, ADR-028 the package layers, ADR-017 the console. AURO-71's code on `develop` is the starting point: `internal/api/server.go` and `middleware.go`, and `console/src/shared/services/query-client.ts`.

Every TypeSpec block below was compiled with TypeSpec 1.17.0 on 4 Nov 2026, and its output was run through oapi-codegen 2.8.2, Orval 8.46.0 and datamodel-codegen 0.87.0 with the repo's settings. The kin-openapi 0.152.0 calls in `validate` were run against that output.

## Interfaces

### The contract

Three new files, imported from `main.tsp`.

```tsp
// api/typespec/vocab.tsp
namespace Auro;

// The closed vocabulary, value for value with vocab.* in docs/data-model.md
// (ADR-009). A new value is a migration first, then a line here.

/** vocab.principal_type */
enum PrincipalType { person, app, agent, vendor_agent }

/** vocab.resource_type. `model` is a TypeSpec keyword, so it is escaped. */
enum ResourceType { `model`, data_source, tool, system }

/** vocab.action */
enum Action { invoke, read, write, call, export }

/** vocab.data_class */
enum DataClass { phi, pii, pci, internal, public }

/** vocab.effect */
enum Effect { allow, deny, require_approval, route, redact }

/** vocab.result */
enum Result { allow, deny, pending }

/** vocab.entry_point */
enum EntryPoint { gateway, hook, connect }

/** vocab.identification */
enum Identification { signed, asserted, observed }

/** vocab.object_source */
enum ObjectSource { declared, observed, seeded }
```

```tsp
// api/typespec/common.tsp
import "@typespec/http";

using Http;

namespace Auro;

/** An Auro id: a UUIDv7 made in Go (docs/data-model.md). */
@format("uuid")
scalar uuid extends string;

/**
 * Every refusal and failure (ADR-030). It is the default response of every
 * operation, so no operation lists its own error codes. title is one plain
 * sentence a person can read. Nothing in it comes from a request value, a
 * prompt, a payload or personal information.
 */
@error
model Problem {
  /** A stable name for code to branch on, such as no-session. Never shown to a person. */
  type?: string;

  /** The HTTP status, repeated in the body. */
  @minValue(400)
  @maxValue(599)
  status: int32;

  title: string;
  detail?: string;
}

/** One page of a list. items is never null; nextCursor is absent on the last page. */
@friendlyName("{name}Page", T)
model Page<T> {
  items: T[];

  /** Opaque. Pass it back as cursor for the next page. */
  nextCursor?: string;
}
```

```tsp
// api/typespec/http.tsp
import "@typespec/http";
import "./common.tsp";

using Http;

/**
 * Shapes that exist only on the wire (ADR-030). They sit outside Auro because
 * the JSON Schema emitter emits every model in Auro and knows nothing of
 * @header or @query, so these would come out as object schemas that no body
 * ever matches.
 */
namespace AuroHttp;

/** A Problem, as application/problem+json with any status. */
@error
model ProblemResponse {
  @header contentType: "application/problem+json";
  @body body: Auro.Problem;
}

/** Spread into every list operation, as ...PageParams. */
model PageParams {
  /** The previous page's nextCursor. Absent for the first page. */
  @query cursor?: string;

  @query
  @minValue(1)
  @maxValue(200)
  limit?: int32 = 50;
}
```

`AuroHttp` is its own file because a blockless `namespace Auro;` captures the rest of its file: inside `common.tsp` it would become `Auro.AuroHttp`, which the JSON Schema emitter visits.

```diff
 // api/typespec/main.tsp
 import "@typespec/http";
 import "@typespec/openapi";
 import "@typespec/json-schema";
+import "./vocab.tsp";
+import "./common.tsp";
+import "./http.tsp";

 using Http;
 using JsonSchema;
 using OpenAPI;
+using AuroHttp;

 /**
  * The Auro API: the one way in for the console, the CLI and the Python
- * services (ADR-014). Operations and models arrive with their own tickets;
- * this file fixes the namespace and the emitters.
+ * services (ADR-014). Every operation is under /api/v1 and follows ADR-030.
+ * Operations and models arrive with their own tickets.
  */
 @service(#{ title: "Auro API" })
 @info(#{ version: "0.0.0" })
 @jsonSchema
+@route("/api/v1")
 namespace Auro;
@@
-/** Every refusal and failure. title is plain language a person can read; there is no raw code. */
-@error
-model Problem {
-  @statusCode status: 400 | 401 | 403 | 404 | 409 | 500 | 503;
-  title: string;
-  detail?: string;
-}
-
 /** Who is signed in. Answers 401 without a session. */
-@route("/api/me")
+@route("me")
 @get
-op getMe(): Me | Problem;
+op getMe(): Me | ProblemResponse;
```

```diff
 # api/typespec/tspconfig.yaml
+linter:
+  extends:
+    - "@typespec/http/all"
```

What the generators make of it, as checked:

| Output | Result |
|---|---|
| OpenAPI | `/api/v1/me` with `200` (`Me`) and `default` (`application/problem+json`, `Problem`) only. `Problem` requires `status` and `title`. The nine enums and `uuid` are in `components.schemas`. A list that spreads `PageParams` gets `#/components/parameters/AuroHttp.PageParams.cursor` and `.limit`; with no list yet, there are none |
| JSON Schema | `Problem.json` requires an integer `status`. No `ProblemResponse.json` or `PageParams.json`. `XPage is Page<X>` gives `XPage.json` |
| Go | `Problem{Type *string; Status int32; Title string; Detail *string}`. `type Uuid = openapi_types.UUID`, which imports `github.com/oapi-codegen/runtime`. A default response is `GetMedefaultApplicationProblemPlusJSONResponse{Body Problem; StatusCode int}`, which sets the media type itself |
| Console | `getMeResponseDefault` replaces seven per-status types. `TError` stays `Error & { info?: Problem; status?: number }`. `useGetMe` keeps its name |
| Python | `Problem` gains `type` and `status: conint(ge=400, le=599)`. `class Uuid(RootModel[UUID])` |

How a later list reads, for AURO-64 and the ADR's examples. This isn't part of this change:

```tsp
model DecisionSummaryPage is Page<DecisionSummary>;

@route("decisions")
@tag("Decisions")
interface Decisions {
  /** Newest first. from defaults to 30 days ago. */
  @get list(
    ...PageParams,
    @query(#{ explode: true }) result?: Result[],
    @query from?: utcDateTime,
    @query to?: utcDateTime,
  ): DecisionSummaryPage | ProblemResponse;

  @get @route("{id}") get(@path id: uuid): DecisionDetail | ProblemResponse;
}
```

### Go: `internal/api`

No exported signature changes. `NewHandler(cfg Config, svc *auth.Service, srv *Server) http.Handler` keeps its shape, so the locked tests compile against `develop` before any of this exists. It panics if the embedded contract doesn't load or route. Only a bad build can cause that, and a unit test loads the contract on every `make check`.

```go
// validate answers what the contract refuses before next runs: 404 for a path it
// doesn't hold, 405 with Allow for a method it doesn't, and 400 for a parameter it
// rejects. It writes each missing parameter's default into the query, and checks
// the uuid format.
func validate(spec *openapi3.T, next http.Handler) (http.Handler, error)
```

The mux, with one chain in front of both API patterns:

```diff
-	api := h.apiHandler(srv)
+	api := h.apiHandler(srv) // validate(generated.GetSpec(), the strict handler), or a panic
@@
-	mux.Handle("/api/me", csrf.Handler(noStore(h.requireSession(api))))
-	mux.Handle("/api/", csrf.Handler(h.requireSession(requireAnyRole(api))))
+	mux.Handle("/api/v1/me", h.apiRequest(csrf.Handler(h.requireSession(api))))
+	mux.Handle("/api/", h.apiRequest(csrf.Handler(h.requireSession(requireAnyRole(api)))))
```

The order is deliberate. The session comes before validation, so a caller with no session gets 401 everywhere and can't map the contract by its 404s and 405s. The no-role 403 also comes before validation, as AURO-71 set.

The unexported pieces:

| Name | Does |
|---|---|
| `writeProblem(w, status int, typ, title string)` | `Content-Type: application/problem+json`, then `generated.Problem{Type, Status, Title}`. Replaces the embedded-struct version |
| `problem(status int, typ, title string) generated.Problem` | The body a handler puts in its own default response |
| `(h *routes) apiRequest(next) http.Handler` | Sets `X-Request-Id` (a fresh UUIDv7), `Cache-Control` and `Referrer-Policy`, then logs `api.request` when `next` returns. `requireSession` fills the principal ID into a holder this put in the context |
| `requestIDFrom(ctx) string` | For `api.failed`, and for `api.session_failed` on an `/api/` request. The shell's gate logs it too, outside `/api/`, with no ID |
| The types | `invalid-request`, `no-session`, `no-role`, `cross-origin`, `not-found`, `method-not-allowed`, `internal`, `unavailable`, as constants |

`noStore` goes, because `apiRequest` covers `/api/v1/me`. `private` stays for `/auth/*`.

`validate` uses `routers/legacy` and `openapi3filter.ValidateRequest`, with these options:
- **`ExcludeRequestBody: true`.** Bodies are out of scope here. The strict handler decodes them, and its decode failure is the 400 "Auro couldn't read this request."
- **`AuthenticationFunc: openapi3filter.NoopAuthenticationFunc`.** The contract declares no security scheme, because the session is checked by middleware. If one is ever declared, validation doesn't turn it into a 400 on every request.
- **A uuid format validator.** It calls `uuid.Parse` from `github.com/google/uuid` and returns the fixed error "not a uuid", never `Parse`'s own. `Parse` quotes up to nine characters of the input, and kin-openapi puts the validator's error into `SchemaError.Reason`.

It then answers like this:
- **404 or 405.** The router returns a new `RouteError` value, so `errors.Is` can't tell its two errors apart. On a wrong method under a path with a parameter, it says "not found". So on any routing error, `validate` tries the request again with GET, POST, PUT, PATCH and DELETE on the same path. If any match, the answer is 405 with those methods in `Allow`. Otherwise it's 404.
- **400.** The title is "The `<name>` parameter isn't valid." It takes `<name>` from `RequestError.Parameter.Name`. `detail` is the `SchemaError.Reason`, which kin-openapi documents as never holding the value. The error's own text is never used, because it does hold the value, such as `Value: 1000` or `value abc`.
- **Defaults.** `ValidateRequest` writes defaults into `r.URL.RawQuery`, so the generated binding sees `limit=50`.

The fixed titles: 401 "Sign in to use Auro.", 403 no role "You have no role in Auro yet. An administrator can give you one.", 403 cross-origin "This request came from another site, so Auro refused it.", 404 "Auro has nothing at this path.", 405 "This path doesn't take this method.", 400 on binding "Auro couldn't read this request.", 500 "Something went wrong in Auro. Try again in a minute.", 503 "Auro can't reach its database. Try again in a minute." The first three and the last three are AURO-71's, unchanged.

`cmd/registry` doesn't change.

### Go: `internal/page`

The cursor is a value that crosses the layers, not a transport type. The handler, in transport, parses the query's string into a `page.Cursor`, and an area takes and returns that value. Only the handler calls `Parse` and `String`. So decoding stays in transport, as ADR-028 says, and the areas share one type rather than one each.

```go
package page // internal/page: no net/http, no internal/api, so both depguard rules pass

// ErrInvalid is any cursor this package didn't make. The API answers it with 400.
var ErrInvalid = errors.New("page: invalid cursor")

// Cursor is the position after the last item of a page ordered by (at, id),
// newest first. A list ordered by something else adds its own type here.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// String is base64url without padding of the instant in UTC, RFC 3339 with
// nanoseconds, then "_", then the id.
func (c Cursor) String() string

func Parse(s string) (Cursor, error)
```

### The conventions check

`internal/api/contract_test.go` walks `generated.GetSpec()` from `paths`, so it judges only what an operation reaches. Each rule has a table test on a small contract written in the test, and a test that the committed contract passes. The rules are the list in the `api-conventions` spec.

### Console

```diff
 // console/orval.config.ts
       mock: {
         generators: [{ type: "msw" }],
+        // Beside model/ and client/, as ADR-017 lays out shared/api.
+        path: "src/shared/api/mocks",
       },
       override: {
         fetch: { forceSuccessResponse: true },
+        // Every list takes cursor (ADR-030), so each also gets use<Op>Infinite.
+        // GETs keep their query hooks and other methods their mutations.
+        query: { useInfinite: true, useInfiniteQueryParam: "cursor" },
       },
```

`useQuery: true` was tried and left out: it turns a POST into a query hook.

```ts
// console/src/shared/services/api-error.ts
import type { Problem } from "../api/model";

/** The HTTP status the generated client puts on what it throws, if any. */
export function statusOf(error: unknown): number | undefined;

/** Whether a value has a Problem's shape: a numeric status and a string title. */
export function isProblem(value: unknown): value is Problem;

/** The Problem the generated client threw with, if it threw one. */
export function problemOf(error: unknown): Problem | undefined;
```

`query-client.ts` imports `statusOf` instead of declaring it, and `isSessionEnded` stays where Sections already import it. The MSW handler in `query-client.test.tsx` and the route in `e2e/smoke.spec.ts` move to `/api/v1/me`. Vite's proxy matches `/api`, so it doesn't change.

## Data changes

None.

## Test strategy

**Locked tests (T2).** The reviewer runs `/tests-from-plan` from both specs. They go in `tests/acceptance/auro-85-api-conventions/`.
- **The contract scenarios.** They read `api/openapi/openapi.yaml` and `api/jsonschema/` with kin-openapi and `encoding/json`.
- **The HTTP scenarios.** They build `api.NewHandler` on the `authtest` fakes, with the logger writing to a buffer, and send requests through `httptest`. They assert only on status, headers, body and log lines. Every name they use is on `develop` now, with the signature in the table below, and this change doesn't alter any of them. So the tests compile against the plan-only feature branch, as step 6 of `/tests-from-plan` checks, and can't pass until group 3.

None of them needs a database, Docker or a built binary.

| Name on `develop` | Signature, as used |
|---|---|
| `api.NewHandler` | `func NewHandler(cfg api.Config, svc *auth.Service, srv *api.Server) http.Handler` |
| `api.Config` | `struct{ PublicURL, IssuerURL string; Logger *slog.Logger }`. Use `PublicURL: "http://127.0.0.1:8080"`, so the session cookie is named `auro_session` |
| `api.Server` | `struct{}`. Pass `&api.Server{}` |
| `auth.New` | `func New(store auth.Store, issuer auth.Issuer, publicURL string) *auth.Service`. `*authtest.Store` and `*authtest.Issuer` meet both interfaces |
| `(*auth.Service).Begin` | `func (s *Service) Begin(ctx context.Context, returnTo string) (auth.Login, string, error)` |
| `(*auth.Service).Complete` | `func (s *Service) Complete(ctx context.Context, login, gotState, code string) (auth.SignedIn, error)` |
| `auth.Login` | `struct{ State, Nonce, Verifier, ReturnTo string }`, with `func (l Login) Value() string` |
| `auth.SignedIn` | `struct{ Cookie, ReturnTo string; PrincipalID uuid.UUID }` |
| `authtest.NewStore` | `func NewStore() *authtest.Store` |
| `(*authtest.Store)` | `Advance(d time.Duration)` moves its clock. `Fail(err error)` makes every call fail, and `nil` mends it. `Retire(subject string)` retires that subject's principal |
| `authtest.Issuer` | `struct{ Claims identity.Claims; EndSession string; ... }`, used by pointer. `Verify` returns `Claims` |
| `(*authtest.Issuer).Approve` | `func (i *Issuer) Approve(state string) string` returns the code for a started sign-in |
| `identity.Claims` | `struct{ Issuer, Subject, Name string; HasName bool; Roles, Groups []string; HasGroups bool }` |

A sign-in, as `internal/api/api_test.go` already does it:
1. Set `issuer.Claims`, with `Roles` empty for no role.
2. Call `l, _, err := svc.Begin(ctx, "/")`, then `in, err := svc.Complete(ctx, l.Value(), l.State, issuer.Approve(l.State))`.
3. Send `in.Cookie` as the `auro_session` cookie.

**Which scenarios are locked:**
- **`api-conventions`:** every scenario not marked "(unit test)" or "(walkthrough)".
- **`console-login` delta:** only the scenarios whose text this change alters and that run on the fakes. They are "no roles", "absolute expiry", "idle expiry", "a retired principal mid-session", "the database fails", "the API without a session", "an unknown API path with a session", "the API with no roles", "a cross-site write" (for `/api/v1/me`) and "signed in".
- **Left to AURO-71's suite:** the rest of the delta restates AURO-71's requirements and needs its database and binary harness. That covers "what is stored", "no name known", "signing out" and the shell's scenarios.

**AURO-71's suite.** It is archived. About a dozen of its subtests, across five files, name `/api/me`. They aren't run again (ADR-008), and this suite covers the same behaviour at `/api/v1/me` for every scenario above.

**`validate`.** Its five scenarios are unit tests, because `develop` has no list operation to reach it through. They run it on a contract written in the test:
- `GET /api/v1/things` takes `cursor`, `limit` (1 to 200, default 50) and `kind` (`ResourceType`).
- `GET /api/v1/things/{id}` takes a `uuid`.
- Behind it is a handler that records the query it receives.

AURO-64's first list locks the same behaviour over HTTP: a `limit` of 1,000 answers 400.

**Unit tests** in `make check`:
- The conventions check and its rule tables.
- `validate`'s method probe, the titles, and the details that never echo a value.
- `apiRequest`'s holder and log line, and `internal/page`.
- `api-error.ts` and `query-client.test.tsx` in Vitest.
- The existing `internal/api` tests, moved to `/api/v1/me`. `api_test.go`'s `wantProblem` also checks the media type and `type`.

**Walkthrough.** Run `make e2e` and `make e2e-sign-in` on both origins. The header shows the person from `/api/v1/me`. Then curl the five errors on a laptop and read their `api.request` lines.

## Non-functional requirements

- **Performance.** `validate` adds a route lookup and a parameter check to each API request. The `legacy` router scans paths in a list, which costs microseconds at the dozens of operations planned. The method probe runs only on a request that already failed. It is off the decision path: the hook and the Authorizer don't go through `internal/api`.
- **Security.** The session is checked before the contract, so a caller with no session learns nothing from the difference between 404 and 405. Error bodies never carry a request value. A client's `X-Request-Id` is ignored, so an ID in the log always means one request Auro served. The log records the path, as ADR-017 allows, JSON-encoded, so a crafted path can't break a line. `no-store` now covers every API answer, errors included.
- **Accessibility.** N/A. Nothing visible changes.
- **Privacy.** The log line holds no query string, which is where a filter's value would sit. Titles and details hold no request value. The scenarios use Northwind values.

## Rollout and rollback

The change ships in the registry image. The console is embedded in the same binary (ADR-015), so the client and server can't disagree on `/api/v1/me`. No Python service and no external caller uses the API yet. DAE needs no new value. After deploy, `curl -i $AURO_PUBLIC_URL/api/v1/me` answers 401 with `application/problem+json`.

Rollback is the previous `IMAGE_TAG`. Nothing is migrated, so nothing has to be undone.

## Observability

- **Per API request:** one `api.request` line, with request ID, method, path, status, duration and the principal ID when there's a session.
- **Finding a failure:** a person can read `X-Request-Id` from the browser's network tab, and find the matching line on DAE.
- **Within an hour of a fault:** a broken chain shows as "Auro couldn't load" in the console, and as `api.request` lines with status 404 or 500 on `/api/v1/me`.

## Risks

- **The open plans need amending.** Medium. AURO-64 and AURO-73 change shape, listed in `proposal.md`. Both are unreviewed, so the amendment is a review comment and a `-Plan` commit, not rework.
- **The `legacy` router misreads a path.** Low. A wrong method on a templated path reads as "not found", which the method probe handles, and a locked scenario covers it.
- **`HEAD` on an API path becomes 405.** Low. The console never sends it. Go's mux used to answer it as a GET.
- **A new dependency.** Low. `github.com/oapi-codegen/runtime` is oapi-codegen's own runtime, forced by the generated code.
- **The validator refuses something the console sends.** Low. The only operation has no parameters, and the walkthrough signs in on both origins.

**If this is wrong, and how we would know.** Before merge, a wrong shape, header or type fails a locked test. After merge to DAE, a broken chain shows as the console's error page and as 404 or 500 lines on `/api/v1/me` in the registry log. Rolling back takes one deploy.

## Stop and amend, specific to this plan

- Any new operation, or any change to `/auth/*` or `/healthz`.
- Any change to who gets a 401 or 403.
- Any dependency besides `github.com/oapi-codegen/runtime`.
- Validation of request or response bodies. Only parameters and routes are checked here.
- Any change to `me.go`'s answer.
- Any change to a name in the locked tests' table above.

## I'm not sure about

These are from planning with Thahsan on 4 November 2026.

- **AURO-71's stale subtests.** Should they be left as they are, which is ADR-008's letter? Or should the tech lead, as CODEOWNER of `tests/acceptance/`, approve a path edit across its five files so the suite can still be run by hand? This plan leaves them.
- **In-process locked tests.** These tests reach `api.NewHandler` and the `authtest` fakes, which exist on `develop`. AURO-71's suite built the binary and ran it against Postgres and a fake issuer instead. The test author's brief says not to reach into internals "because the code doesn't exist yet". Here it does, and the tests still only speak HTTP. If the reviewer wants the binary instead, the tests need their own copy of that harness.
- **The `AuroHttp` namespace.** Will the reviewer accept a sibling namespace as the way to keep `@query` and `@header` shapes out of JSON Schema? The fallback is plain `application/json` for `Problem` with no envelope.
- **Whether `type` should be required.** The shared writer always sets one, but a handler's own Problem might not. Optional now can become required later without breaking anyone.
- **Where `internal/page` belongs.** It could go with AURO-64, its first user. Putting it here makes the cursor format a convention rather than one ticket's choice.
- **Who reviews.** Thahsan is the author and the tech lead. `/tests-from-plan` stops at its first step when those match. If no one else reviews the plan, that's a deviation, as it was on AURO-71.
- **The log's path.** `api.request` records the raw path. AURO-64 planned the route template, which can't carry text a caller chose. The template is known only once `validate` matches a route, so an unmatched path would log none.
