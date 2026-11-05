# ADR-030: HTTP API Conventions

## Status

Accepted

## Date

2026-11-04

## Decision

Every operation in the Auro API follows these rules. They cover the API that ADR-014 puts in TypeSpec: what the console, the CLI and the Python services call. They don't cover `/auth/*`, `/healthz`, the hook, the gateway or anything else a vendor defines.

### Paths and versions

- Every operation is under `/api/v1/`, set once on the `Auro` namespace. An operation's own route is relative, such as `@route("decisions")`.
- `v1` only grows. A field, an operation or an enum value may be added. Nothing is renamed or removed, and no type or status code changes. A breaking change is a new `/api/v2/` path, served beside the old one until the last caller has moved.
- Collections are plural kebab-case nouns, such as `/evidence-packs`. `/me` is the one singleton.
- A change of state that isn't a create is a verb under the item, such as `POST /approvals/{id}/approve`. It answers 200 with the changed item.
- Nothing is deleted over the API. Objects are retired (`docs/data-model.md`).
- A collection's operations sit in one TypeSpec `interface` with an `@tag`. The interface gives them operation IDs such as `Decisions_list`.

### Shapes

| Rule | Example |
|---|---|
| One item is a bare object, with no envelope | `{"id": "…", "key": "…"}` |
| A list is always a page, from `Page<T>` | `model DecisionSummaryPage is Page<DecisionSummary>;` |
| A page is `items` plus `nextCursor`, which is absent on the last page. There is no `total` and no bare array | `{"items": [], "nextCursor": "…"}` |
| An optional field is absent, never `null` | |
| Fields and query parameters are camelCase | `displayName`, `entryPoint` |
| Enum values are lower snake_case, value for value with `vocab.*` | `vendor_agent` |
| An ID is the `uuid` scalar and is named `id`. A slug is `key` | |
| A reference the console shows by name is an object named for its role. Any other reference is `…Id`, a `uuid` | `actor: PrincipalRef`, `applyId` |
| A time is `utcDateTime`, RFC 3339 in UTC, named `…At` | `createdAt` |
| A date is `plainDate`. A duration is `int32` named `…Ms` | `periodStart`, `latencyMs` |

The closed vocabulary lives in `api/typespec/vocab.tsp`. A new value is a migration first, then a line there. Shapes people write by hand, such as policy YAML, are file contracts. They keep their own casing and these rules don't judge them.

### Lists

- **Paging is by cursor.** Every list spreads `...PageParams`, which gives `cursor` and `limit`. `limit` defaults to 50 and runs from 1 to 200. The cursor is opaque base64url, made by `internal/page`, and it encodes the sort position.
- **Order is fixed per list,** and the operation's doc comment says what it is. Logs and inboxes are newest first. Registry objects go by `key`. A `sort` parameter is added only where a screen needs it, as an enum of allowed orders.
- **Filters** are one query parameter per field, matching equal values only. A filter that takes several values repeats the parameter, as `result=allow&result=deny`, declared with `@query(#{ explode: true })`.
- **A time range** is `from`, inclusive, and `to`, exclusive, on the list's main time. The operation states their defaults.
- **Free text** is `q`, on registry lists only, matching `key` and the display name. The decision log has no `q`, because it holds metadata only (ADR-022).

### Errors

Every error from `/api/` is a `Problem`, sent as `application/problem+json`. That includes an unknown path, a wrong method, and a request the contract doesn't allow.

```json
{"type": "no-session", "status": 401, "title": "Sign in to use Auro."}
```

| Field | Holds |
|---|---|
| `type` | A stable name for code to branch on. Never shown to a person. A name, not a URL, because each client hosts Auro on their own domain |
| `status` | The HTTP status, repeated in the body |
| `title` | One plain sentence a person can read |
| `detail` | Optional, more words. Never a value from the request, a prompt, a payload or personal information |

`Problem` is the `default` response of every operation, through `ProblemResponse`, so no operation lists its own error codes.

| Status | When | `type` |
|---|---|---|
| 400 | The request breaks the contract: a parameter out of range, an unknown enum value, a malformed ID or cursor | `invalid-request` |
| 401 | No session | `no-session` |
| 403 | A session with no role for this operation | `no-role` |
| 403 | A cross-origin write | `cross-origin` |
| 404 | Nothing at this path, or no such item | `not-found` |
| 405 | The path exists, the method doesn't. `Allow` lists the methods | `method-not-allowed` |
| 409 | The item's state forbids this, such as approving a decided approval | The operation's own, such as `already-decided` |
| 500 | A failure inside Auro. The error is logged, never sent | `internal` |
| 503 | A dependency is down, such as the database | `unavailable` |

The other successes are 200, 201 for a create, which returns the item, and 202 for an accepted job. Auro doesn't use 422.

The contract is checked before any handler runs, so a handler never sees a request the contract refuses. A value outside its range is refused, never clamped.

### Writes

- `POST` to a collection creates an item and answers 201 with it.
- A create may take an `Idempotency-Key` header. Repeating the key returns the first result with 200. Jobs are the first user, through `jobs.job.idempotency_key`.

### Headers and logs

- Every `/api/` response carries `X-Request-Id`, `Cache-Control: no-store` and `Referrer-Policy: no-referrer`. The ID is Auro's own, and a client's is never echoed.
- Every `/api/` request logs one `api.request` line. It holds the request ID, method, path, status, duration and, when there's a session, the principal ID. It never holds the query string (ADR-017).

### The console

- Lists use the generated infinite-query hook for that operation, with `nextCursor` as the next page.
- Filters and sort live in the URL. The cursor doesn't, so a reload starts at the first page.
- Errors are read through `shared/services/api-error.ts`, and a Section shows the Problem's `title`.

### Enforcement

- **A Go test** over the embedded OpenAPI document runs in `make check`. It fails on a path outside `/api/v1/`, an operation without the default `Problem`, a listed 4xx or 5xx, a bare array, a page without `cursor` and `limit`, a `total`, a non-camelCase field or parameter, a non-snake_case enum value, or an ID that isn't the `uuid` scalar.
- **`api/CLAUDE.md`** holds these rules for coding agents, and `docs/REVIEWING.md` holds them for reviewers.
- **CODEOWNERS** gives the tech lead `/api/` and `/internal/api/`.

## Rationale

The first operation is on `develop` and the next few are being planned by different people at once. The first two drafts already disagreed on the error model, the list shape and whether a bad limit is clamped. Coding agents copy whatever exists, so whatever the first list does becomes the pattern. A rule that must hold lives in a check (ADR-001).

- **Version from day one.** Clients build their own agents against the compliance APIs, and a release can't wait for every client's code. `/api/v1` costs nothing now, and adding it after the first client integrates would be a breaking change in itself.
- **Cursors, and no total.** The decision log is partitioned by month and grows without end. Keyset paging stays fast at any depth, and a count over a 30-day window costs more than the page. The console shows "load more", which needs neither.
- **The default `Problem`.** TypeSpec's `@statusCode` on the error model copied every code onto every operation and took `status` out of the body's OpenAPI schema. The JSON Schema still required it, so the server added it back by hand. A `default` response avoids both.
- **A `type` beside the title.** Connect, the CLI and the Teams bot need to tell a decided approval from a missing one without reading prose. The title stays the only thing a person sees.
- **Validation at the edge.** oapi-codegen's binding checks types but not ranges or enum values. kin-openapi, already a dependency, checks both against the same document the client was generated from.

## Consequences

- Every list, filter and error looks the same, so the console needs one list pattern and one error helper.
- `/api/me` moved to `/api/v1/me`. AURO-71's locked tests name the old path, and ADR-008 means they don't run again. The conventions change locks the new path instead.
- This amends ADR-017, which lists "page number" as URL state. With cursors there is no page number. Filters and sort stay in the URL, and a reload starts at the first page.
- `github.com/oapi-codegen/runtime` is a new dependency, because the `uuid` scalar and every bound parameter use it.
- A screen that needs a count or random access to a page needs a new decision.
- Extra kinds of list order each need their own cursor type in `internal/page`.
- The rules add a little TypeSpec to each operation: the interface, `...PageParams` and `| ProblemResponse`.

## Alternatives Considered

- **No version, with an additive-only rule:** rejected, for the client-built agents above.
- **Offset paging with a total:** rejected, for the decision log's size.
- **`@statusCode` per error:** rejected, for the drift above.
- **Spectral over the OpenAPI document:** rejected. It's a new dependency, and the page rule needs a custom JavaScript function. A Go test with kin-openapi reads the same document.
- **Clamping out-of-range values:** rejected. A caller who asks for 1,000 rows and gets 200 can't tell the list was cut short.
- **A body field naming the action, such as `POST /approvals/{id}/decision`:** rejected. One operation per action maps straight onto a role, a button and a hook.
