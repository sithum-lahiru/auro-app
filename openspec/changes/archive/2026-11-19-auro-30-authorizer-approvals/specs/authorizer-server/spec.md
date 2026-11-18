## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: Approvals wait for the approvals tickets

**Reason**: AURO-30 fills `Approvals` in `cmd/authorizer`, so a gate opens an approval and a token is checked.

**Migration**: "A gateway gate opens its approval with its pending row" and "A retry that names its approval is allowed once" replace it. Its scenarios go as follows:
- "a gate" and "a token", both with nil `Approvals`, are dropped. Production always wires `Retries` now, and unit tests keep step 4.3 of `Decide`'s order in design.md without a spec line.
- "a token and no rules" moves into "A retry that names its approval is allowed once", because rules are still checked before the token.
- "the three calls, with a fake behind them" is covered by the new requirements.

## ADDED Requirements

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
