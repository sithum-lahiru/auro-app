# console-api Specification

## Purpose
What the console reads from the Auro API (AURO-64, ADR-017, ADR-022, ADR-030): five read operations behind a role table that refuses any operation without an entry; the decision log, the latest row of each chain with filters, keyset paging and one decision with its history and approval; the approvals inbox by status; and evidence packs, with a ready pack's file served only when it matches its SHA-256. Every response is metadata, never a prompt, a payload or personal information.

## Requirements

### Requirement: Signed-in access by role

Every operation under `/api/v1/decisions`, `/api/v1/approvals` and `/api/v1/evidence-packs` SHALL require a console session. Decisions and evidence packs SHALL be readable by the `admin` and `auditor` roles, and approvals by the `admin`, `approver` and `auditor` roles. An operation with no entry in the role table SHALL be refused. Every refusal SHALL be a `Problem`, sent as `application/problem+json`, with a `type` and a plain-language `title` (ADR-030).

#### Scenario: no session

- **WHEN** any of the five operations is called without a session cookie
- **THEN** the response is 401 with a `Problem` of type `no-session`, and no data

#### Scenario: wrong role

- **WHEN** a session whose only role is `approver` calls `GET /api/v1/decisions`
- **THEN** the response is 403 with a `Problem` of type `no-role`, whose title says the decision list needs the admin or auditor role

#### Scenario: right role

- **WHEN** a session with the `auditor` role calls `GET /api/v1/decisions` on the seeded database
- **THEN** the response is 200

### Requirement: List decisions

`GET /api/v1/decisions` SHALL return a page of `DecisionSummary` items, newest first by `at` then `id`. It SHALL include rows from every entry point, and only the latest row of each correction chain: a row is left out when another row's `supersedes_id` points at it. It SHALL filter by `entryPoint`, `result`, `kind`, `from` and `to`. When `from` is absent, it SHALL be 30 days before now, and when `to` is absent, now. It SHALL page by `cursor` and `limit`, as every list does (ADR-030).

#### Scenario: all three entry points

- **WHEN** an auditor lists decisions on the seeded database with no filters
- **THEN** the items include at least one row each with `entryPoint` `gateway`, `hook` and `connect`, ordered by `at` descending

#### Scenario: names, not just ids

- **WHEN** a seeded gateway decision with a winning rule is listed
- **THEN** its item carries `actor.displayName`, `rule.key`, `rule.description`, `policy.key` and the stored `reason`

#### Scenario: a superseded observation is hidden

- **WHEN** a Connect observation row exists, and a later row has `supersedes_id` set to it
- **THEN** only the later row is listed

#### Scenario: filter by entry point and result

- **WHEN** an auditor lists with `entryPoint=hook&result=deny`
- **THEN** every item has `entryPoint` `hook` and `result` `deny`

#### Scenario: an unknown filter value

- **WHEN** an auditor lists with `result=maybe`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`

### Requirement: Paging

Every list in this change SHALL take `cursor` and `limit` from `PageParams`. `limit` SHALL default to 50 and run from 1 to 200, and a value outside that range SHALL be refused, never clamped. `nextCursor` SHALL be absent on the last page. A `cursor` Auro didn't write SHALL be refused.

#### Scenario: following the cursor

- **WHEN** the test inserts 120 decisions in a time window that holds no seeded row and has a partition, such as next month, and an auditor lists with `from` and `to` set to that window and `limit=50`, then follows `nextCursor` twice
- **THEN** the three pages hold 50, 50 and 20 items with no repeats, and the third has no `nextCursor`

#### Scenario: a limit of zero

- **WHEN** an auditor lists decisions with `limit=0`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`

#### Scenario: a limit above the cap

- **WHEN** an auditor lists decisions with `limit=201`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`, and no items

#### Scenario: a cursor Auro didn't write

- **WHEN** an auditor lists decisions with `cursor=not-a-cursor`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`

### Requirement: One decision in detail

`GET /api/v1/decisions/{id}` SHALL return a `DecisionDetail`: the summary fields, plus identification, routed-to resource, apply id, latency, failure flag, `hash` and `prevHash` as lower-case hex, the linked approval if any, and `history`. `history` holds the earlier rows of the same correction chain, oldest first, and the earlier pending row when the decision closes an approval.

#### Scenario: a pending decision and its approval

- **WHEN** an auditor gets the seeded pending decision
- **THEN** `result` is `pending`, and `approval` carries the approval's `status`, `expiresAt` and `actor`

#### Scenario: a corrected observation

- **WHEN** an auditor gets the later row of a correction chain
- **THEN** `history` holds the earlier row

#### Scenario: an unknown id

- **WHEN** an auditor gets a random UUID
- **THEN** the response is 404 with a `Problem` of type `not-found`

### Requirement: Metadata only

No operation in this change SHALL return the `refs`, `findings`, `usage` or `matched` columns of `decisions.decision`, or the `context` or `note` columns of `approvals.approval`, under any field name (ADR-022).

#### Scenario: the response shape

- **WHEN** the generated OpenAPI document is read
- **THEN** `DecisionSummary`, `DecisionDetail` and `ApprovalSummary` have no property named `refs`, `findings`, `usage`, `matched`, `context` or `note`

### Requirement: List approvals

`GET /api/v1/approvals` SHALL return a page of `ApprovalSummary` items, newest first by `requestedAt` then `id`, filtered by `status`, defaulting to `pending`.

#### Scenario: the pending inbox

- **WHEN** an approver lists approvals on the seeded database
- **THEN** the seeded pending approval is listed with its actor, action, resource, rule and `expiresAt`

#### Scenario: decided approvals

- **WHEN** the test inserts an approved approval with an on-behalf-of person and a second pending one, and an approver lists with `status=approved`
- **THEN** the approved approval is listed with a `decidedAt`, `decidedBy` and `onBehalfOf`, and no pending approval is listed

#### Scenario: an auditor reads approvals

- **WHEN** an auditor lists approvals on the seeded database
- **THEN** the response is 200

### Requirement: Evidence packs

`GET /api/v1/evidence-packs` SHALL return a page of packs, newest first by `createdAt` then `id`. `GET /api/v1/evidence-packs/{id}/file` SHALL send a `ready` pack's file from `AURO_EVIDENCE_DIR`, as an attachment. It SHALL check the file's SHA-256 against the row before sending any of it.

#### Scenario: the seeded pack

- **WHEN** an auditor lists evidence packs on the seeded database
- **THEN** the page holds one pack with `status` `ready`, its period and its `sha256`

#### Scenario: download

- **WHEN** an auditor downloads the seeded pack
- **THEN** the response is 200, with `Content-Disposition: attachment` and a body whose SHA-256 matches the row

#### Scenario: a pack that isn't ready

- **WHEN** an auditor downloads a pack whose `status` is `queued`
- **THEN** the response is 409 with a `Problem` of type `not-ready`

#### Scenario: a file that doesn't match its hash

- **WHEN** the file under `AURO_EVIDENCE_DIR` differs from the row's `sha256`
- **THEN** the response is 500 with a `Problem` of type `internal`, no file bytes are sent, and an error is logged with the request ID and pack ID

#### Scenario: a ready pack with no file

- **WHEN** a pack row is `ready` and no file is at its `storage_key` under `AURO_EVIDENCE_DIR`
- **THEN** the response is 500 with a `Problem` of type `internal`, and an error is logged with the request ID and pack ID

#### Scenario: a storage key that leaves the directory

- **WHEN** a pack row's `storage_key` is `../../etc/passwd`
- **THEN** the response is 500 with a `Problem` of type `internal`, and nothing outside `AURO_EVIDENCE_DIR` is read
