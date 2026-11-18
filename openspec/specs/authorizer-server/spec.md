# authorizer-server Specification

## Purpose
What a way in gets from the running Authorizer (AURO-18, ADR-018, ADR-021, ADR-031): `Decide` over gRPC for the hooks and registry binaries, `ext_authz` for the gateway's model calls, one recorded row for every decision and none for anything else, a deny whenever it can't decide or can't record, rules it keeps fresh, and its own latency on the row and in the log.

Scenarios marked "(unit test)" are the implementer's, because what they call isn't on `develop` when the locked tests are vetted (design.md, "Test strategy"). Every other scenario is locked. Where a locked scenario says the log gains no row, the row of every decision answered before it is already there.

## Requirements

### Requirement: The Authorizer serves Decide over gRPC

`cmd/authorizer` SHALL serve `auro.authorizer.v1.AuthorizerService` and `grpc.health.v1.Health` over plain gRPC on `ADDR`, using `DATABASE_URL`, a login that holds `auro_authorizer`, until it gets SIGINT or SIGTERM. It SHALL stop at start, naming the variable, when `DATABASE_URL` is missing. It SHALL answer a request the contract refuses with `INVALID_ARGUMENT`, and one it can't decide or can't record with `UNAVAILABLE`.

#### Scenario: a missing database URL

- **WHEN** the binary starts with `ADDR` set and `DATABASE_URL` unset
- **THEN** it exits non-zero within 5 seconds, and its stderr names `DATABASE_URL`

#### Scenario: scene 2 through the hook's way in

- **GIVEN** the running Authorizer, which later scenarios reuse: a database migrated and loaded with the seed, the four identities of design.md's test strategy added, and the binary started against it and reporting `SERVING` for `auro.authorizer.v1.AuthorizerService`
- **WHEN** `Decide` is called with the scene 2 request, which later scenarios change one field at a time: entry point `hook`, kind `decision`, identification `asserted`, an actor of type `vendor_agent` with issuer `urn:test:agents` and subject `agent-subject-0005`, on behalf of a `person` with issuer `urn:test:people` and subject `person-subject-0002`, action `export`, a resource of type `data_source` with key `applicant-files`, data classes `[pii]`, refs `{correlation_id: correlation-0001}` and findings `{recipient_domains: [example.com]}`
- **THEN** the status is `OK`, the result is `RESULT_DENY` with reason code `forbidden`, `winning.rule` is `no-pii-export-by-vendor-agents`, and `decision_id` and `apply_id` are UUIDs

#### Scenario: scene 1 through Connect's way in

- **GIVEN** the running Authorizer
- **WHEN** `Decide` is called with entry point `connect`, kind `observation`, identification `observed`, an actor of type `vendor_agent` with issuer `urn:test:agents` and subject `agent-subject-0006`, on behalf of a `person` with issuer `urn:test:people` and subject `person-subject-0001`, action `read`, a resource of type `data_source` with key `applicant-files`, and data classes `[pii]`
- **THEN** the status is `OK`, and the result is `RESULT_DENY` with reason code `forbidden` and `winning.rule` `no-pii-reads-by-vendor-agents`

#### Scenario: a request the contract refuses

- **GIVEN** the running Authorizer
- **WHEN** the scene 2 request is sent with no actor, then with approval token `tok-0001`
- **THEN** each returns `INVALID_ARGUMENT`, neither message contains `tok-0001`, and `decisions.decision` gains no row

#### Scenario: the gateway's way in is refused over gRPC

- **GIVEN** the running Authorizer
- **WHEN** `Decide` is called with entry point `gateway`, kind `decision`, identification `signed`, an actor of type `agent` with issuer `urn:test:agents` and subject `agent-subject-0004`, action `invoke`, and a resource of type `model` with key `model-x`
- **THEN** it returns `INVALID_ARGUMENT`, and neither `decisions.decision` nor `registry.principal` gains a row

#### Scenario: no rules yet

- **GIVEN** a database migrated but not seeded, and the binary started against it 3 seconds ago
- **WHEN** health is checked for `""` and for `auro.authorizer.v1.AuthorizerService`, and the scene 2 request is sent
- **THEN** the first is `SERVING`, the second is `NOT_SERVING`, `Decide` returns `UNAVAILABLE`, and `decisions.decision` gains no row

#### Scenario: a panic (unit test)

- **WHEN** deciding a request panics
- **THEN** the caller gets `INTERNAL`, and the server answers the next request

#### Scenario: an answer with no result (unit test)

- **WHEN** a decision comes back with a result that isn't `allow`, `deny` or `pending`, and no error
- **THEN** the response's result is `RESULT_UNSPECIFIED`

### Requirement: Every decision is recorded, and nothing else is

The Authorizer SHALL write exactly one row to `decisions.decision` for each request it decides, under the returned `decision_id`, filled as design.md's "Where each decision column comes from" says, and before the answer for the gateway and Connect. Only a hook row MAY go unwritten: one the database refuses, or one queued when the Authorizer stops. It SHALL refuse a request the log couldn't hold before deciding it, and SHALL store no approval token as sent. `approval_id` isn't secret (ADR-032).

#### Scenario: the row for scene 2

- **GIVEN** the running Authorizer
- **WHEN** the scene 2 request is answered
- **THEN** within 5 seconds one row has the returned `decision_id`, with `entry_point` `hook`, `kind` `decision`, `identification` `asserted`, `action` `export`, `result` `deny`, `reason_code` `forbidden`, `data_classes` `{pii}`, `refs` `{"correlation_id": "correlation-0001"}` and `findings` `{"recipient_domains": ["example.com"]}`
- **AND** its `actor_id` is the principal keyed `applicant-helper`, its `on_behalf_of_id` the one keyed `jordan.blake`, its `resource_id` the resource keyed `applicant-files`, its `winning_rule_id` the rule keyed `no-pii-export-by-vendor-agents`, its `winning_policy_id` is set, and its `apply_id` is the returned one
- **AND** `matched` holds an entry whose `rule_id` is that rule's and whose `effect` is `deny`
- **AND** `latency_ms` is zero or more, `failure` is false, and `approval_id`, `usage`, `prev_hash` and `hash` are null

#### Scenario: an observation's row is there when Decide returns

- **GIVEN** the running Authorizer
- **WHEN** the scene 1 request of the first requirement is answered, and the log is read at once
- **THEN** one row has the returned `decision_id`, with `entry_point` `connect`, `kind` `observation`, `identification` `observed` and `result` `deny`

#### Scenario: an actor nobody registered

- **GIVEN** the running Authorizer
- **WHEN** the scene 2 request is sent with actor subject `agent-subject-9999`, which has no identity
- **THEN** the result is `RESULT_DENY` with reason code `unknown_principal` and no `winning`
- **AND** within 5 seconds its row's `actor_id` is a new `registry.principal` of type `vendor_agent`, with `source` `observed` and no key, and `registry.principal_identity` holds issuer `urn:test:agents` and subject `agent-subject-9999` for it, with `source` `observed`
- **WHEN** the same request is sent again
- **THEN** within 5 seconds its row has the same `actor_id`, and `registry.principal` has gained no further row

#### Scenario: a resource nobody registered

- **GIVEN** the running Authorizer
- **WHEN** the scene 2 request is sent with resource key `shadow-db`
- **THEN** the result is `RESULT_DENY` with reason code `unknown_resource`, and within 5 seconds its row's `resource_id` is null

#### Scenario: a request the log couldn't hold

- **GIVEN** the running Authorizer
- **WHEN** the scene 2 request is sent with its ref `correlation_id` set to `correlation-` followed by a NUL character (U+0000), then with a NUL character at the end of its finding `example.com`, then with one at the end of that finding's key `recipient_domains`, then with its resource a `tool` whose connector is `case-system` and whose name is `update_case` followed by a NUL character
- **THEN** each returns `INVALID_ARGUMENT`, and after 5 seconds `decisions.decision` has gained no row

#### Scenario: two first decisions for one identity (unit test)

- **WHEN** two decisions for an actor with no identity are written at the same time
- **THEN** both rows have the same `actor_id`, and `registry.principal` gains one row

### Requirement: A request it can't decide leaves no row

The Authorizer SHALL write no row for a request it doesn't decide, which is one it answers `invalid_request` or `unavailable`, with one exception. A gateway or Connect write MAY commit and still return an error. The answer is then `unavailable`, the row stays, and the write SHALL NOT be tried again.

#### Scenario: a row that can't be written (unit test)

- **WHEN** a gateway or Connect decision's row can't be written
- **THEN** the answer is a deny with reason code `unavailable` and an error, nothing is written, and over gRPC the status is `UNAVAILABLE`

#### Scenario: the caller gives up (unit test)

- **WHEN** the caller's context ends before the row is written
- **THEN** the answer is a deny with `unavailable` and an error, and nothing is written

#### Scenario: a write that commits and still fails (unit test)

- **GIVEN** a log that writes a gateway decision's row, then returns an error
- **WHEN** an allowed gateway request is decided
- **THEN** the answer is a deny with `unavailable` and an error, the log was asked to write once, and it still holds the row

### Requirement: The gateway's check decides every model call

`envoy.service.auth.v3.Authorization/Check` SHALL build one gateway request from each call, as design.md's "The gateway's check" maps it, ask `Decide`, and let the call through only on `allow`. It SHALL take the actor and the person acted for only from `auro_issuer`, `auro_subject`, `auro_obo_issuer` and `auro_obo_subject` in `metadata_context.filter_metadata["auro"]`, and SHALL block a call that lacks any of the four. It SHALL decode nothing from the body but its top-level `model`.

#### Scenario: an allowed call (unit test)

- **GIVEN** a `Decide` that allows
- **WHEN** `Check` gets a model call, which later scenarios add to: a `CheckRequest` for `POST /v1/chat/completions` whose body is `{"model": "model-x", "messages": [{"role": "user", "content": "canary-7f3a"}]}`, with `auro_issuer` `http://127.0.0.1:8081/realms/auro`, `auro_subject` `agent-subject-0004`, and `auro_obo_issuer` and `auro_obo_subject` both empty strings
- **THEN** `Decide` was asked once, with entry point `gateway`, kind `decision`, identification `signed`, an actor of type `agent` with that issuer and subject, no person, action `invoke` and a resource of type `model` with key `model-x`
- **AND** the response's status is `OK`, and its dynamic metadata is `{"route": "model-x"}`

#### Scenario: a routed call (unit test)

- **GIVEN** a `Decide` that allows with `RoutedTo` `model-y`
- **WHEN** `Check` gets a model call
- **THEN** the response's dynamic metadata is `{"route": "model-y"}`

#### Scenario: declared data classes and purpose (unit test)

- **WHEN** `Check` gets a model call with headers `x-auro-data-classes: pii, internal` and `x-auro-purpose: tenancy_management`
- **THEN** `Decide` was asked with data classes `[pii, internal]` and purpose `tenancy_management`
- **AND** an allow's response names `x-auro-data-classes`, `x-auro-purpose` and `x-auro-approval-token` in `headers_to_remove`

#### Scenario: a denied call (unit test)

- **GIVEN** a `Decide` that denies with reason code `forbidden`, a reason and an id
- **WHEN** `Check` gets a model call
- **THEN** the response's status is `PERMISSION_DENIED`, its HTTP status is 403, its headers hold `content-type: application/json`, `x-auro-decision: deny` and `x-auro-reason-code: forbidden`, and its body is JSON whose `error` holds that reason as `message`, `auro_denied` as `type`, `forbidden` as `code`, and the id as `decision_id`

#### Scenario: a pending call (unit test)

- **GIVEN** a `Decide` that answers `pending` with an approval id
- **WHEN** `Check` gets a model call
- **THEN** the response is a 403 with `x-auro-decision: pending`, the approval id as header `x-auro-approval-id`, and `error.type` `auro_pending` with the id as `error.approval_id`

#### Scenario: an answer that isn't allow (unit test)

- **GIVEN** a `Decide` that returns a decision with an empty result and no error
- **WHEN** `Check` gets a model call
- **THEN** the response is a 403 with `x-auro-decision: deny`

#### Scenario: acting for a person (unit test)

- **WHEN** `Check` gets a model call with `auro_obo_issuer` `http://127.0.0.1:8081/realms/auro` and `auro_obo_subject` `a0000000-0000-4000-8000-000000000002`
- **THEN** `Decide` was asked with a person of that issuer and subject
- **WHEN** `Check` gets a model call with that `auro_obo_subject` and an empty `auro_obo_issuer`
- **THEN** the response is a 403 with `error.code` `invalid_request`

#### Scenario: a value the gateway dropped (unit test)

- **WHEN** `Check` gets a model call with no `auro_obo_issuer` entry at all, then one with no `auro_subject` entry, then one with no `auro` entry in its metadata
- **THEN** each response is a 403 with `error.type` `auro_unavailable`, `error.code` `invalid_request` and no `decision_id`, and `Decide` wasn't asked
- **AND** each is logged as `authorizer.refused`, in a line that says an identity value is missing and holds neither the issuer nor the subject that arrived

#### Scenario: identity never comes from the request (unit test)

- **WHEN** `Check` gets a model call with headers `x-auro-subject: someone-else` and `x-auro-on-behalf-of: a0000000-0000-4000-8000-000000000001`, and a body that also holds `"user": "a0000000-0000-4000-8000-000000000001"`
- **THEN** `Decide` was asked with the actor from the metadata, and no person

#### Scenario: no model (unit test)

- **WHEN** `Check` gets a call whose body isn't JSON, then one with no `model`, then the JSON-RPC body `{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "update_case"}}`
- **THEN** each response is a 403 with `error.code` `invalid_request`

#### Scenario: an approval token (unit test)

- **WHEN** `Check` gets a model call with header `x-auro-approval-token: tok-0001`
- **THEN** `Decide` was asked with that token, and neither the response nor anything logged contains `tok-0001`

#### Scenario: it can't decide (unit test)

- **GIVEN** a `Decide` that fails
- **WHEN** `Check` gets a model call
- **THEN** the response is a 403 with `error.type` `auro_unavailable`, `error.code` `unavailable` and no `decision_id`, and `Check` returns no gRPC error

#### Scenario: a decision slower than the gateway waits (unit test)

- **GIVEN** a `Decide` that returns only when its context ends
- **WHEN** `Check` gets a model call from a caller that set no deadline
- **THEN** `Decide`'s context ends after 450 ms, and the response is that same 403, within 500 ms

#### Scenario: the body is never kept (unit test)

- **WHEN** `Check` gets a model call
- **THEN** nothing logged contains `canary-7f3a`, and no field of the request `Decide` was asked with contains it

#### Scenario: a trace id (unit test)

- **WHEN** `Check` gets a model call with header `traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01`
- **THEN** `Decide` was asked with trace id `4bf92f3577b34da6a3ce929d0e0e4736`

### Requirement: The rules are built at start and kept fresh

The Authorizer SHALL build its rules from the registry when it starts and every 5 minutes after, and SHALL try every 5 seconds while it holds none. A registry with no applied apply SHALL count as no rules. A build that fails SHALL leave the last good rules deciding. With no rules, or with rules over 24 hours old, it SHALL answer `unavailable`.

#### Scenario: rules that arrive after it starts

- **GIVEN** a database migrated but not seeded, and the binary started against it
- **WHEN** the seed and the four identities of design.md's test strategy are loaded
- **THEN** within 30 seconds `auro.authorizer.v1.AuthorizerService` reports `SERVING`, and the scene 2 request is answered with `OK`

#### Scenario: a rebuild (unit test)

- **GIVEN** rules built from one apply
- **WHEN** a later apply is in the registry, and 5 minutes pass
- **THEN** the next decision's `apply_id` is the later apply's

#### Scenario: a build that fails (unit test)

- **GIVEN** rules built from one apply
- **WHEN** the next build fails
- **THEN** `authorizer.rules_failed` is logged, and decisions still answer under the first apply

#### Scenario: rules a day old (unit test)

- **WHEN** the rules in force were built over 24 hours ago
- **THEN** a decision is a deny with `unavailable` and an error, and nothing is written

### Requirement: A hook decision answers before its row is written

For the `hook` entry point, the Authorizer SHALL answer once the decision's record is queued, and SHALL write queued records in order. It SHALL retry a failed write for as long as it fails, unless the database refuses the row for its data (SQLSTATE class 22 or 23), and SHALL then drop that row and log it. It SHALL answer `unavailable` when the queue is full. It SHALL NOT touch the database before answering a hook request (ADR-023).

#### Scenario: queued (unit test)

- **GIVEN** a log that takes 200 ms to write a row
- **WHEN** a hook request is decided
- **THEN** `Decide` returns in under 50 ms, and the row is written afterwards

#### Scenario: a full queue (unit test)

- **GIVEN** a log that can't be reached, and a queue already holding 1,024 records
- **WHEN** a hook request is decided
- **THEN** the answer is a deny with `unavailable` and an error

#### Scenario: order and retry (unit test)

- **GIVEN** a log that fails on its connection twice, then recovers
- **WHEN** three hook decisions are queued
- **THEN** all three rows are written, in the order they were decided

#### Scenario: a failure that isn't the connection (unit test)

- **GIVEN** a log whose insert fails twice with SQLSTATE 57014, a statement timeout, then recovers
- **WHEN** three hook decisions are queued
- **THEN** all three rows are written, in the order they were decided, `decisionlog.write_failed` is logged twice with that SQLSTATE, and no record is dropped

#### Scenario: a failure that never clears (unit test)

- **GIVEN** a log whose every insert fails with SQLSTATE 42501, a refused grant
- **WHEN** hook requests are decided until one isn't answered with a decision
- **THEN** that one is a deny with `unavailable` and an error, every earlier record is still queued, and no record is dropped

#### Scenario: a row the database refuses (unit test)

- **WHEN** a queued record's insert fails with SQLSTATE class 23
- **THEN** `decisionlog.record_dropped` is logged with its `decision_id`, and the next record is written

#### Scenario: a retry that meets its own row (unit test)

- **GIVEN** a log that writes a record's row, then fails on its connection before it answers
- **WHEN** the record is retried, and its insert fails with SQLSTATE 23505 on the decision's own key
- **THEN** the record counts as written, `decisionlog.record_dropped` isn't logged, and the next record is written

#### Scenario: shutdown (unit test)

- **GIVEN** five records queued
- **WHEN** the Authorizer gets SIGTERM
- **THEN** all five rows are written before it exits

#### Scenario: shutdown with records it can't write (unit test)

- **GIVEN** three records queued, and a log that can't be reached
- **WHEN** the Authorizer gets SIGTERM
- **THEN** once the drain's time is up, `decisionlog.records_lost` is logged with a count of 3

### Requirement: Latency is measured and logged

The Authorizer SHALL record its own time for each decision in `latency_ms`, log it with the decision, and log a summary with the 95th percentile for each entry point every minute and at shutdown.

#### Scenario: with the decision

- **GIVEN** the running Authorizer
- **WHEN** the scene 2 request is answered
- **THEN** its stdout holds a JSON line whose `msg` is `authorizer.decided`, whose `decision_id` is the returned one, and whose `latency_ms` is a number

#### Scenario: the summary at shutdown

- **GIVEN** an Authorizer started for this scenario alone, as the running Authorizer is, that has answered exactly 20 scene 2 requests and nothing else
- **WHEN** it gets SIGTERM
- **THEN** it exits 0 within 15 seconds, and its stdout holds a JSON line whose `msg` is `authorizer.latency`, with `entry_point` `hook`, `count` 20, and numbers `p50_ms`, `p95_ms` and `max_ms` in that order of size

#### Scenario: the percentiles (unit test)

- **WHEN** 100 decisions took 1 ms to 100 ms, one of each
- **THEN** the summary's `p50_ms` is 50, its `p95_ms` is 95 and its `max_ms` is 100

### Requirement: The Authorizer's logs carry no content

No log line SHALL hold a principal's subject, a ref's value, a finding's value, a header's value, a request body or an approval token as sent (ADR-022). A line MAY name an approval's id, even when a retry sent that id as its token, because the id isn't secret (ADR-032).

#### Scenario: after decisions and refusals

- **GIVEN** the running Authorizer
- **WHEN** the scene 2 request is answered, then sent again with approval token `tok-0001`, and the Authorizer is stopped
- **THEN** its stdout and stderr contain none of `agent-subject-0005`, `person-subject-0002`, `correlation-0001`, `example.com` and `tok-0001`

#### Scenario: a token that names no approval, at the gateway

- **GIVEN** a `Service` on `dbtest`, as design.md's fixtures say, logging to a buffer
- **WHEN** scene 4's request is decided with token `apt-canary-3f9a`
- **THEN** the answer is a recorded deny with `approval_invalid`, no line in the buffer holds `apt-canary-3f9a`, and no column of its row holds it

### Requirement: The binary reports its own health

`authorizer -healthcheck` SHALL exit 0 only when the server at `ADDR` is serving. `authorizer -readycheck` SHALL exit 0 only when that server also holds rules built under 15 minutes ago, whatever built them, and no hook record has waited over 60 seconds to be written.

#### Scenario: serving, with rules

- **GIVEN** the running Authorizer
- **WHEN** the binary runs with `-healthcheck`, then with `-readycheck`, each with the same `ADDR`
- **THEN** each exits 0

#### Scenario: serving, without rules

- **GIVEN** a database migrated but not seeded, and the binary started against it 3 seconds ago
- **WHEN** the binary runs with `-healthcheck`, then with `-readycheck`
- **THEN** the first exits 0, and the second exits non-zero

#### Scenario: nothing listening

- **WHEN** the binary runs with `-healthcheck` and an `ADDR` nothing listens on
- **THEN** it exits non-zero within 5 seconds

#### Scenario: stale rules (unit test)

- **WHEN** the rules were last built 16 minutes ago
- **THEN** `auro.authorizer.v1.AuthorizerService` reports `NOT_SERVING`, and `Decide` still answers from them

#### Scenario: rules the Authorizer's own rebuild didn't build (unit test)

- **GIVEN** no rebuild of the Authorizer's own has run
- **WHEN** something else puts rules in force that were built a minute ago
- **THEN** `auro.authorizer.v1.AuthorizerService` reports `SERVING`

#### Scenario: a hook record that waits (unit test)

- **GIVEN** rules built a minute ago, and a log that can't be reached
- **WHEN** a hook decision's record has been queued for 61 seconds
- **THEN** `auro.authorizer.v1.AuthorizerService` reports `NOT_SERVING`, and `Decide` still answers
- **WHEN** the log recovers and the record is written
- **THEN** it reports `SERVING`

### Requirement: A gateway gate opens its approval with its pending row

When a gateway request's answer is `pending` under a gate, the Authorizer SHALL open the approval in the transaction that writes the pending row, so both commit or neither does. The answer and the row SHALL carry the approval's id. A gate with nobody left to decide SHALL answer `unavailable` and write nothing.

#### Scenario: scene 4 waits

- **GIVEN** rules that answer scene 4's request `pending` under `case-updates-need-approval`, with approvers `finance-leads` and expiry 24 hours
- **WHEN** the request is decided
- **THEN** the answer is `pending` with an approval id. The row with the answer's decision id has that `approval_id`, its `actor_id` is the principal keyed `applicant-helper`, and its `resource_id` is the resource keyed `case-system.update-case`
- **AND** the approval has status `pending`, `pending_decision_id` equal to the row's id, the same actor, person, action and resource as the row, and `expires_at` T plus 24 hours. Its pool is exactly Jordan Blake

#### Scenario: the row's write fails (unit test)

- **GIVEN** the same rules, and a fake log that runs `before`, then fails the write
- **WHEN** scene 4's request is decided
- **THEN** `Open` was called only inside `before`, with the approval id the decision carries, and the answer is a deny with `unavailable`

#### Scenario: Open rolls back with its row

- **WHEN** `Retries.Open` runs with scene 4's opening, inside a transaction that the test then rolls back
- **THEN** no `approvals.approval` row holds its id

#### Scenario: nobody left to decide

- **GIVEN** rules that answer `pending` with approvers `no-such-group`
- **WHEN** scene 4's request is decided
- **THEN** the answer is a deny with `unavailable` and an error, `authorizer.unavailable` names cause `no_approvers`, and neither a decision row nor an approval was written

#### Scenario: a pending rule that isn't a gate (unit test)

- **GIVEN** a ruleset whose `Approval` reports no gate for the winning rule of a `pending` answer
- **WHEN** scene 4's request is decided
- **THEN** the answer is a deny with `unavailable`, cause `no_gate`, `Open` wasn't called, and nothing is written

### Requirement: A retry that names its approval is allowed once

A gateway request whose approval token is an approval's id SHALL be evaluated with `approved` true when that approval is `approved`, its token is unused and unexpired at T, and its actor, person, action and resource match the request. The actor matches by issuer and subject, whatever type the way in sends. An allow SHALL use the token up in its row's transaction. Any other token SHALL be a recorded deny with `approval_invalid`, not evaluated.

#### Scenario: the retry

- **GIVEN** an approved approval, and rules that allow scene 4's request when `approved` is true
- **WHEN** scene 4's request, whose actor has type `agent` while the Applicant helper's principal is a `vendor_agent`, is decided with the approval's id as its token
- **THEN** the answer is an allow carrying the approval id. The token's `used_at` is T, and its `used_by_decision_id` is the allow row's id

#### Scenario: the approval's id in upper case

- **GIVEN** an approved approval, and rules that allow scene 4's request when `approved` is true
- **WHEN** scene 4's request is decided with the approval's id, upper-cased, as its token
- **THEN** the answer is an allow carrying the approval id, and the token is used

#### Scenario: the same token again

- **WHEN** the retry above is decided a second time
- **THEN** the answer is a recorded deny with `approval_invalid`, and the token still names the first allow

#### Scenario: tokens that aren't valid

- **GIVEN** an approved approval
- **WHEN** scene 4's request is decided with each of these as its token:
  - `tok-0001`
  - `urn:uuid:` followed by the approval's id
  - the approval's id in braces
  - a random UUID
  - the approval's id after its token's `expires_at` is set to T minus one second
  - the approval's id when its status is `pending`
  - the approval's id when its status is `denied`
- **AND WHEN** it's decided with the approval's id after changing, one at a time:
  - the actor to the intake agent
  - the person to Jordan Blake
  - the person to none
  - the action to `read`
  - the resource to the tool with connector `case-system` and name `search_cases`
  - the person to someone nobody has seen, whose issuer and subject no identity holds
- **AND WHEN** it's decided with the person changed to someone nobody has seen, against an approved approval opened with no person
- **THEN** each is a recorded deny with `approval_invalid`, the token is unused, and `authorizer.approval_raced` isn't logged

#### Scenario: an approved request that's still denied (unit test)

- **GIVEN** a token the fake accepts, and rules that deny the request even when `approved` is true
- **WHEN** it is decided
- **THEN** the answer is that deny, and `Consume` wasn't called

#### Scenario: a token and no rules (unit test)

- **GIVEN** no rules, and a fake that refuses every token
- **WHEN** a gateway request with an approval token is decided
- **THEN** the answer is a deny with `unavailable` and an error, the token wasn't checked, and nothing is written

### Requirement: A retry with no header uses the one approval that fits

When a gate answers a gateway request with no token `pending`, the Authorizer SHALL look for approved approvals with a live token that match the request's actor, person, action and resource. With exactly one, it SHALL decide the request as if it had named that approval, whatever the approved evaluation answers. With none, or two or more, the answer SHALL be `pending`, as "A call held again reuses the approval still waiting" says.

#### Scenario: exactly one fits

- **GIVEN** an approved approval, and rules that answer scene 4's request `pending`, and allow it when `approved` is true
- **WHEN** scene 4's request is decided with no token
- **THEN** the answer is an allow carrying the approval id, the token is used by the allow row, and no new approval was opened

#### Scenario: none fits

- **GIVEN** the same rules, and an approved approval for Jordan Blake rather than Maya Chen
- **WHEN** scene 4's request is decided with no token
- **THEN** the answer is `pending` with a new approval id, and the other approval's token is unused

#### Scenario: a person nobody has seen

- **GIVEN** the same rules, and an approved approval for the Applicant helper with no person
- **WHEN** scene 4's request is decided with no token, and the person changed to someone whose issuer and subject no identity holds
- **THEN** the answer is `pending` with a new approval id, the other approval's token is unused, and `authorizer.approval_raced` isn't logged

#### Scenario: two fit

- **GIVEN** the same rules, and two approved approvals for scene 4's request
- **WHEN** scene 4's request is decided with no token
- **THEN** the answer is `pending` with a third approval's id, both tokens are unused, and `authorizer.approval_ambiguous` names `fits` 2

#### Scenario: one fits, and the approved evaluation denies (unit test)

- **GIVEN** a fake `Find` that returns one approval, and rules that answer `pending`, then deny with `no_permit` when `approved` is true
- **WHEN** scene 4's request is decided with no token
- **THEN** the answer is that recorded deny, `Consume` and `Open` weren't called, and `authorizer.decided` names `approved` `matched`

#### Scenario: one fits, and a second gate still holds it (unit test)

- **GIVEN** a fake `Find` that returns one approval, and rules that answer `pending` under gate A, then `pending` under gate B when `approved` is true
- **WHEN** scene 4's request is decided with no token
- **THEN** the answer is `pending`, `Open` was called once, with gate B's approvers and expiry, `Find` was called once, and `Consume` wasn't called

### Requirement: A call held again reuses the approval still waiting

When a gate holds a gateway request with no token, and no single approved approval fits it, the Authorizer SHALL answer with the newest approval that is still `pending`, unexpired at T, and binds the same actor, person, action and resource. The pending row SHALL carry that approval's id, and no approval SHALL be opened. With none waiting, it SHALL open a new approval.

#### Scenario: asked again before anyone answers

- **GIVEN** rules that answer scene 4's request `pending` under `case-updates-need-approval`
- **WHEN** scene 4's request is decided twice with no token
- **THEN** both answers are `pending` with the same approval id, exactly one approval binds the request, and both pending rows carry its id
- **AND** `authorizer.approval_reused` is logged once, naming the second row's decision id

#### Scenario: a waiting approval that has expired

- **GIVEN** the same rules, and a `pending` approval for scene 4's request whose `expires_at` is T minus one second
- **WHEN** scene 4's request is decided with no token
- **THEN** the answer is `pending` with a new approval id

#### Scenario: a waiting approval for someone else

- **GIVEN** the same rules, and a `pending` approval for the Applicant helper acting for Jordan Blake
- **WHEN** scene 4's request is decided with no token
- **THEN** the answer is `pending` with a new approval id

#### Scenario: two approved fits and one waiting (unit test)

- **GIVEN** a fake `Find` that reports two approved fits and a waiting approval
- **WHEN** scene 4's request is decided with no token
- **THEN** the answer is `pending` with the waiting approval's id, `Open` wasn't called, and `authorizer.approval_ambiguous` and `authorizer.approval_reused` are both logged

### Requirement: A token is used once, even by two retries at once

Two retries that race for one approval's token SHALL produce exactly one allow. The retry that loses SHALL be a recorded deny with `approval_invalid` if it named the token, and `pending` with a new approval under the gate that first held it if it didn't. Each loss SHALL log `authorizer.approval_raced`.

#### Scenario: two named retries at once

- **GIVEN** an approved approval, rules that allow scene 4's request when `approved` is true, and a log that wraps the real writer and holds each round's first two `before` calls until both have arrived, so both have passed `Check` before either uses the token
- **WHEN** scene 4's request is decided twice at once, both with the approval's id as the token, ten times over with a fresh approval each time
- **THEN** each round has exactly one allow and one recorded deny with `approval_invalid`, the token's `used_by_decision_id` is the allow's id, and `authorizer.approval_raced` is logged once, with `named` true

#### Scenario: two retries with no header at once

- **GIVEN** an approved approval, rules that answer scene 4's request `pending` under `case-updates-need-approval`, and allow it when `approved` is true, and the same holding log
- **WHEN** scene 4's request is decided twice at once, with no token, ten times over with a fresh approval each time
- **THEN** each round has exactly one allow carrying the approval id, and one `pending` carrying a new approval id, opened with `finance-leads` and 24 hours. `authorizer.approval_raced` is logged once, with `named` false

#### Scenario: the caller gives up before the second write (unit test)

- **GIVEN** a fake log whose `before` returns an error wrapping `ErrTokenInvalid`, and a context that ends while that first write fails
- **WHEN** a named retry is decided
- **THEN** the answer is a deny with `unavailable`, cause `cancelled`, and the log was asked to write once

### Requirement: Pending on the hook and Connect opens nothing

A `pending` answer for the `hook` or `connect` entry point SHALL be recorded as `pending` with no approval id, and SHALL NOT open an approval. A hook decision SHALL still answer once its row is queued.

#### Scenario: the hook

- **GIVEN** rules that answer a hook request `pending` under `case-writes-need-approval`
- **WHEN** it is decided, and the queue has drained
- **THEN** the answer is `pending` with no approval id, its row is `pending` with a null `approval_id`, and no approval was opened

#### Scenario: Connect

- **GIVEN** the same for a Connect observation
- **WHEN** it is decided
- **THEN** the answer is `pending` with no approval id, its row has a null `approval_id`, and no approval was opened
