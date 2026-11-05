# api-conventions Specification

## Purpose
What every Auro API operation guarantees (AURO-85, ADR-014, ADR-028, ADR-030): it lives under `/api/v1`; every error under `/api/` is an `application/problem+json` Problem with a type, including an unknown path, a wrong method and a parameter the contract refuses, and no Problem repeats a request value; a list pages by an opaque cursor that Auro alone writes; every answer carries Auro's own request ID and is never cached; each request logs one `api.request` line with no query string; the enums match the data model; the console reads every failure one way; and `make check` fails a contract that breaks these rules.

## Requirements

### Requirement: Every operation is under /api/v1

Every operation in the contract SHALL sit under `/api/v1/`, and `getMe` SHALL move there.

Scenarios marked "(unit test)" or "(walkthrough)" in this spec are the implementer's, not locked tests. The others are locked, either by reading the committed contract or over HTTP through `api.NewHandler` on the `authtest` fakes, with the names design.md's test strategy lists. Of the `console-login` delta, only the scenarios design.md names are locked here. The rest stay as AURO-71 locked them.

#### Scenario: the contract's paths

- **WHEN** `api/openapi/openapi.yaml` is read
- **THEN** every key under `paths` starts with `/api/v1/`, and `/api/v1/me` holds only `get`, with `operationId` `getMe`

#### Scenario: the old path

- **WHEN** a browser signed in with role `admin` requests `GET /api/me`
- **THEN** it answers 404 with an `application/problem+json` body whose `type` is `not-found`

### Requirement: Errors are one Problem

The contract SHALL have one error model, `Problem`, as the `default` response of every operation, and no operation SHALL list an error status of its own.

#### Scenario: the Problem schema

- **WHEN** `components.schemas.Problem` in `api/openapi/openapi.yaml` is read
- **THEN** its properties are exactly `type`, `status`, `title` and `detail`; it requires exactly `status` and `title`; `status` is an `int32` integer from 400 to 599; and the other three are strings

#### Scenario: the Problem JSON Schema

- **WHEN** `api/jsonschema/Problem.json` is read
- **THEN** it has the same four properties, requires exactly `status` and `title`, and `status` is an integer

#### Scenario: every operation's responses

- **WHEN** each operation in `api/openapi/openapi.yaml` is read
- **THEN** its responses are one or more `2xx` codes plus `default`; `default` has only `application/problem+json`, whose schema is `#/components/schemas/Problem`; and no `4xx` or `5xx` key appears

#### Scenario: no wire-only schemas

- **WHEN** `api/jsonschema/` is listed
- **THEN** it holds no `ProblemResponse.json` and no `PageParams.json`

### Requirement: Every error under /api/ is a Problem

Every refusal or failure from a path under `/api/` SHALL be a `Problem`, sent as `application/problem+json`, with a `type`, a `status` equal to the response's, a non-empty `title`, and no `Location` header.

#### Scenario: no session

- **WHEN** `GET /api/v1/me` is requested with no cookie
- **THEN** it answers 401, and the Problem's `type` is `no-session`

#### Scenario: no role

- **WHEN** a browser signed in with no roles requests `GET /api/v1/anything`
- **THEN** it answers 403, and the Problem's `type` is `no-role`

#### Scenario: an unknown path

- **WHEN** a browser signed in with role `admin` requests `GET /api/v1/anything`
- **THEN** it answers 404, and the Problem's `type` is `not-found`

#### Scenario: a wrong method

- **WHEN** a browser signed in with role `admin` sends `POST /api/v1/me` with `Sec-Fetch-Site: same-origin`
- **THEN** it answers 405 with `Allow: GET`, and the Problem's `type` is `method-not-allowed`

#### Scenario: a cross-site write

- **WHEN** a browser signed in with role `admin` sends `POST /api/v1/me` with `Sec-Fetch-Site: cross-site`
- **THEN** it answers 403, and the Problem's `type` is `cross-origin`

#### Scenario: the database fails

- **WHEN** the session store fails, through `authtest.Store.Fail`, and a request with a session cookie asks for `GET /api/v1/me`
- **THEN** it answers 503, and the Problem's `type` is `unavailable`

#### Scenario: a handler fails (unit test)

- **WHEN** an operation's handler returns an error
- **THEN** it answers 500 with `type` `internal` and a fixed title, and the error's text is in the log but not in the body

### Requirement: Requests the contract refuses are 400

The API SHALL check every request against the contract before the handler runs. It SHALL answer 400 for a parameter the contract refuses, never clamp a value, and write each missing parameter's default into the query. These scenarios run `validate` on the test contract that design.md describes, because `develop` has no operation with parameters.

#### Scenario: refused values (unit test)

- **WHEN** `GET /api/v1/things` is requested with `limit=1000`, `limit=0`, `limit=abc` or `kind=maybe`, or `GET /api/v1/things/not-a-uuid` is requested
- **THEN** each answers 400 with a Problem whose `type` is `invalid-request` and whose `title` names the parameter, the body doesn't contain the value sent, and the handler isn't called

#### Scenario: a default is filled in (unit test)

- **WHEN** `GET /api/v1/things` is requested with no query
- **THEN** the handler is called once, and sees `limit=50`

#### Scenario: a valid request passes unchanged (unit test)

- **WHEN** `GET /api/v1/things?limit=7&kind=model` is requested
- **THEN** the handler sees `limit=7` and `kind=model`

#### Scenario: an unknown path in the contract (unit test)

- **WHEN** `GET /api/v1/nothing` is requested
- **THEN** it answers 404 with `type` `not-found`, and the handler isn't called

#### Scenario: a wrong method on a path with a parameter (unit test)

- **WHEN** `DELETE /api/v1/things/0195f3a0-0000-7000-8000-000000000001` is requested
- **THEN** it answers 405 with `Allow: GET` and `type` `method-not-allowed`, and the handler isn't called

### Requirement: Every API response carries the same headers

Every response from a path under `/api/`, success or Problem, SHALL carry `X-Request-Id`, `Cache-Control: no-store` and `Referrer-Policy: no-referrer`.

#### Scenario: the headers

- **WHEN** each locked request in the "Every error under /api/ is a Problem" scenarios is made, and a signed-in `GET /api/v1/me`
- **THEN** every response has a non-empty `X-Request-Id`, `Cache-Control: no-store` and `Referrer-Policy: no-referrer`

#### Scenario: one ID per request

- **WHEN** the same request is made twice
- **THEN** the two `X-Request-Id` values differ

#### Scenario: a client's ID is not echoed

- **WHEN** a request carries `X-Request-Id: northwind-supplied-id`
- **THEN** the response's `X-Request-Id` is not `northwind-supplied-id`, and that value appears nowhere in the log

### Requirement: Each API request logs one line

Each request to a path under `/api/` SHALL log one `api.request` line, and the line SHALL never hold the query string.

#### Scenario: the line

- **WHEN** a browser signed in with role `admin` requests `GET /api/v1/anything?tenant=northwind-housing`
- **THEN** the log holds exactly one line whose `msg` is `api.request`, with `request_id` equal to the response's `X-Request-Id`, `method` `GET`, `path` `/api/v1/anything`, `status` 404, a numeric `duration_ms` and the session's `principal_id`, and the log contains `northwind-housing` nowhere

#### Scenario: no session

- **WHEN** `GET /api/v1/me` is requested with no cookie
- **THEN** the `api.request` line has `status` 401 and no `principal_id`

### Requirement: The vocabulary matches the data model

The contract SHALL hold the nine `vocab.*` enums, value for value with `docs/data-model.md`.

#### Scenario: the enums

- **WHEN** `components.schemas` in `api/openapi/openapi.yaml` is read
- **THEN** it holds string enums with exactly these values, in this order:
  - `PrincipalType`: `person`, `app`, `agent`, `vendor_agent`
  - `ResourceType`: `model`, `data_source`, `tool`, `system`
  - `Action`: `invoke`, `read`, `write`, `call`, `export`
  - `DataClass`: `phi`, `pii`, `pci`, `internal`, `public`
  - `Effect`: `allow`, `deny`, `require_approval`, `route`, `redact`
  - `Result`: `allow`, `deny`, `pending`
  - `EntryPoint`: `gateway`, `hook`, `connect`
  - `Identification`: `signed`, `asserted`, `observed`
  - `ObjectSource`: `declared`, `observed`, `seeded`

#### Scenario: the id scalar

- **WHEN** `components.schemas.uuid` is read
- **THEN** it is a string with format `uuid`

### Requirement: make check enforces the conventions

A Go test over the embedded contract SHALL fail `make check` when an operation breaks ADR-030. Each rule is tested on a small contract written in the test.

#### Scenario: a broken contract (unit test)

- **WHEN** the check runs on a contract with one of these: a path outside `/api/v1/`; an operation with no `default` Problem; an operation listing a `4xx` or `5xx`; a `200` that is an array; a `200` with `items` and `nextCursor` but no `cursor` or `limit` parameter; a property named `total`; a property or query parameter that isn't camelCase; an enum value that isn't lower snake_case; or a property named `id` or ending in `Id` that isn't the `uuid` scalar
- **THEN** it fails, naming the operation or schema and the rule

#### Scenario: the committed contract (unit test)

- **WHEN** the check runs on `generated.GetSpec()`
- **THEN** it passes

#### Scenario: file shapes are not judged (unit test)

- **WHEN** the contract holds a schema that no operation reaches, such as a policy-YAML shape with snake_case fields
- **THEN** the check ignores it

### Requirement: Cursors are opaque and checked

`internal/page` SHALL turn a position in a list ordered by time and id into an opaque cursor and back, and SHALL refuse anything it didn't make.

#### Scenario: a round trip (unit test)

- **WHEN** a `Cursor` with a time in any zone and a UUIDv7 is turned into a string and parsed
- **THEN** the result has the same instant in UTC and the same id, and the string is base64url with no padding

#### Scenario: refused input (unit test)

- **WHEN** `Parse` gets an empty string, text that isn't base64url, or base64url of anything but its own format
- **THEN** it returns `ErrInvalid`

### Requirement: The console reads errors one way

`console/src/shared/services/api-error.ts` SHALL be the one place the console reads a status or a Problem from an error the generated client throws.

#### Scenario: reading a Problem (unit test)

- **WHEN** `problemOf` gets an error the generated client threw for a 403 Problem, an error with no `info`, or a value that isn't an error
- **THEN** it returns the Problem, then `undefined`, then `undefined`; and `statusOf` returns 403, then the error's `status` if it has one, then `undefined`

#### Scenario: the header still knows the person (walkthrough)

- **WHEN** a person signs in through Keycloak on port 8080, and again on the Vite server on 5173
- **THEN** the header shows their name and roles from `/api/v1/me`
