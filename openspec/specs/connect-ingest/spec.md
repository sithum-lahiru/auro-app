# connect-ingest Specification

## Purpose
What the registry does with what Connect reads (AURO-76, ADR-009, ADR-022, ADR-027). Connect reads a vendor's record of AI use after the fact, for Microsoft 365 Copilot the interaction export and the Purview audit, and sends the registry labels and interactions under a service token. The registry records each interaction once, on metadata alone, and has the Authorizer decide it as an observation, first from the export and then from the audit.

Scenarios marked "(unit test)" are the implementer's, in Connect's own tests or, for the role table, the registry's Go tests in `internal/api`. Every other scenario is locked.

## Requirements

### Requirement: Only Connect's token reaches Connect's operations

The registry SHALL accept a bearer token on Connect's operations only when its SHA-256 matches `AURO_CONNECT_TOKEN_SHA256` and the `connect` principal is still an active `app`, SHALL accept that token on no other operation, and SHALL never accept a console session on Connect's operations. Scenarios marked "(unit test)" in this spec are the implementer's tests, not locked tests.

#### Scenario: no token

- **WHEN** `POST /api/v1/connect-runs` is called with no `Authorization` header
- **THEN** it answers 401 with a Problem whose `type` is `no-session`

#### Scenario: a wrong token

- **WHEN** `POST /api/v1/connect-runs` is called with a bearer token whose SHA-256 differs from `AURO_CONNECT_TOKEN_SHA256`
- **THEN** it answers 401 with `type` `no-session`

#### Scenario: Connect's token elsewhere

- **WHEN** `GET /api/v1/me` is called with Connect's bearer token and no cookie
- **THEN** it answers 401 with `type` `no-session`

#### Scenario: a console session on a Connect operation

- **WHEN** `POST /api/v1/connect-runs` is called with a valid console session cookie for a person with the `admin` role and no bearer token
- **THEN** it answers 403 with `type` `no-role`

#### Scenario: no hash configured

- **WHEN** the registry serves with `AURO_CONNECT_TOKEN_SHA256` unset and `POST /api/v1/connect-runs` is called with any bearer token
- **THEN** it answers 401, and `GET /healthz` answers 200

#### Scenario: a malformed hash

- **WHEN** the registry starts to serve with `AURO_CONNECT_TOKEN_SHA256` set to a value that isn't 64 hex characters
- **THEN** it exits non-zero and its output names `AURO_CONNECT_TOKEN_SHA256`, and does not contain the value

#### Scenario: the principal is created at start-up

- **WHEN** the registry starts with `AURO_CONNECT_TOKEN_SHA256` set against a database with no principal whose key is `connect`
- **THEN** it serves, `registry.principal` holds one active `app` row with key `connect`, and a Connect operation called with the matching token isn't refused with 401

#### Scenario: a retired Connect principal

- **WHEN** the registry starts with `AURO_CONNECT_TOKEN_SHA256` set and the principal with key `connect` has `status` `retired`
- **THEN** it exits non-zero, its output names the `connect` principal, and the row is still `retired`

#### Scenario: Connect retired while the registry runs

- **WHEN** the registry is serving with `AURO_CONNECT_TOKEN_SHA256` set, the `connect` principal's `status` is then set to `retired`, and Connect calls `POST /api/v1/connect-runs` with the matching token, vendor `microsoft`, kind `interaction_export` and account `northwind-retired`, which no source has
- **THEN** it answers 401 with `type` `no-session`, `connect.sync_run` holds no new row, and `connect.source` holds no row for account `northwind-retired`

#### Scenario: the token is never logged

- **WHEN** any Connect operation is called with a bearer token
- **THEN** no line the registry writes contains the token

### Requirement: Connect's token through the role table

The role table SHALL let Connect's service token, and only that token, through to the five `ConnectRuns` operations. A token entry SHALL never pass a session, and no other entry SHALL pass a token, whether it names roles or lets any session through.

#### Scenario: Connect's token reaches its operation

- **WHEN** a request with Connect's bearer token and no cookie calls `POST /api/v1/connect-runs` with a body the contract accepts
- **THEN** the role table lets it through to the operation, and the response is not 400, 401 or 403

#### Scenario: a token entry never passes a session (unit test)

- **WHEN** the role table is asked about `ConnectRunsCreate` with an `admin` session in the context and no Connect marker
- **THEN** it refuses with 403 and a `Problem` of type `no-role`, titled "Only Auro Connect can use this operation."

#### Scenario: a role entry never passes a token (unit test)

- **WHEN** the role table is asked about `DecisionsList` with Connect's marker in the context and no session
- **THEN** it refuses with 403 and a `Problem` of type `no-role`

#### Scenario: an any-session entry never passes a token (unit test)

- **WHEN** the role table is asked about `GetMe` with Connect's marker in the context
- **THEN** it refuses with 403 and a `Problem` of type `no-role`, titled "Auro Connect can't use this operation."

#### Scenario: Connect's token with a session on a console operation (unit test)

- **WHEN** a request with Connect's bearer token and an `admin` session's cookie calls `GET /api/v1/decisions`
- **THEN** the response is 401 with a `Problem` of type `no-session`, and no data

#### Scenario: every operation has one kind of entry (unit test)

- **WHEN** an operation in the contract has no entry in the role table, or an entry that sets more than one of roles, any session and Connect's token
- **THEN** `TestEveryOperationHasARole` fails and names the operation

### Requirement: Runs open and close one at a time per source

The registry SHALL create a source on its first run, SHALL allow one running run per source, and SHALL move a source's cursor only when a run succeeds.

#### Scenario: the first run of a source

- **WHEN** Connect calls `POST /api/v1/connect-runs` with vendor `microsoft`, kind `interaction_export` and account `northwind-tenant`, and no such source exists
- **THEN** it answers 201 with a run whose `status` is `running` and which has no `cursor`, and `connect.source` holds one row for that vendor, kind and account

#### Scenario: a second run while one is running

- **WHEN** Connect opens a run for a source that already has a running run
- **THEN** it answers 409 with `type` `run-in-progress`, and no second `connect.sync_run` row is written

#### Scenario: two runs opened at once

- **WHEN** ten `POST /api/v1/connect-runs` calls for the same vendor, kind and account are sent at the same time, and no run of that source is running
- **THEN** exactly one answers 201 and the other nine answer 409 with `type` `run-in-progress`, and `connect.sync_run` holds one `running` row for that source

#### Scenario: an abandoned run

- **WHEN** a source's only running run started more than 1 hour ago, and Connect opens a run for that source
- **THEN** it answers 201, the old run's `status` is `failed` with `error` `abandoned` and `finished_at` set, and a later `succeed` on the old run answers 409 with `type` `run-not-running`

#### Scenario: success moves the cursor

- **WHEN** Connect calls `POST /api/v1/connect-runs/{id}/succeed` with `cursorAfter` `2026-11-06T08:05:00Z` and `recordsRead` 3
- **THEN** the run's `status` is `succeeded` with `finishedAt` set, the source's `cursor` is `2026-11-06T08:05:00Z`, and the next run opened for that source carries that `cursor`

#### Scenario: failure keeps the cursor

- **WHEN** a source's cursor is `2026-11-06T08:00:00Z` and Connect calls `POST /api/v1/connect-runs/{id}/fail` with `code` `microsoft_throttled`
- **THEN** the run's `status` is `failed`, `connect.sync_run.error` is `microsoft_throttled`, and the source's `cursor` is still `2026-11-06T08:00:00Z`

#### Scenario: writing to a finished run

- **WHEN** Connect calls `PUT /api/v1/connect-runs/{id}/interactions` or `POST /api/v1/connect-runs/{id}/succeed` on a run that has succeeded or failed
- **THEN** it answers 409 with `type` `run-not-running`

#### Scenario: an unknown run

- **WHEN** Connect calls any operation on a run id that doesn't exist
- **THEN** it answers 404 with `type` `not-found`

### Requirement: The label catalogue is replaced per account

A labels run SHALL upsert `registry.label` by vendor, account and external id, and SHALL retire the account's labels that the batch doesn't hold.

#### Scenario: new and known labels

- **WHEN** a labels run sends `Personal Information` with external id `nw-label-pi` and `General` with external id `nw-label-general`, and `nw-label-general` was already known
- **THEN** it answers 200 with `upserted` 2, and `registry.label` holds one row for each external id under that vendor and account

#### Scenario: a label that went away

- **WHEN** `nw-label-old` was known for the account and the next labels run doesn't send it
- **THEN** its `registry.label` row has `retired_at` set, and `retired` in the answer counts it

#### Scenario: an empty catalogue

- **WHEN** `nw-label-pi` is known for the account and a labels run sends `labels` as an empty list
- **THEN** it answers 400 with `type` `invalid-request`, and the `nw-label-pi` row has no `retired_at`

#### Scenario: labels on the wrong kind of run

- **WHEN** Connect calls `PUT /api/v1/connect-runs/{id}/labels` on an `interaction_export` run
- **THEN** it answers 409 with `type` `wrong-kind`

### Requirement: An exported interaction is recorded once and decided once

An export run SHALL upsert `connect.interaction` by vendor, account, thread and message, SHALL call `Decide` only for a `provisional` row with neither a provisional nor a confirmed decision, and SHALL store the decision's id. The registry SHALL commit the interaction row and any principal and identity it inserts before it calls `Decide`.

#### Scenario: a new interaction

- **WHEN** an export run sends thread `nw-thread-1`, message `nw-msg-1`, agent `vendor_agent` `urn:auro:microsoft:copilot`/`microsoft-365-copilot`, person `person` `https://login.microsoftonline.com/northwind-tenant/v2.0`/`nw-oid-maya`, and one item with ref `a1b2`, `resourceKey` `applicant-files` and `labelAtCheck` `nw-label-pi`
- **THEN** it answers 200 with one result whose `status` is `provisional` and which has a `decisionId`, `connect.interaction` holds one row with `match_method` `none` and that id as `provisional_decision_id`, and the fake Authorizer received exactly one request

#### Scenario: what Decide names is committed first

- **WHEN** an export run sends an interaction for a person whose issuer and subject match no `registry.principal_identity` row, and the fake Authorizer, on receiving the request, queries the test database on its own connection with a 1-second statement timeout
- **THEN** that query finds a `connect.interaction` row whose id is the request's `interaction_id` and a `registry.principal_identity` row for the request's `on_behalf_of` issuer and subject, and the operation answers 200

#### Scenario: what Decide is asked

- **WHEN** the interaction above is decided
- **THEN** the request has `entry_point` connect, `kind` observation, `identification` observed, `action` read, actor `vendor_agent` with that issuer and subject, `on_behalf_of` `person` with that issuer and subject, resource `data_source` `applicant-files`, one label with vendor `microsoft`, account `northwind-tenant` and id `nw-label-pi`, `refs.thread` `nw-thread-1`, `refs.message` `nw-msg-1`, `interaction_id` the row's id, and no `supersedes_id`

#### Scenario: repeated labels

- **WHEN** an export run sends an interaction with 32 items, each with `labelAtCheck` `nw-label-pi`, and `appClass` `word`
- **THEN** the request to the fake Authorizer has exactly one label, `refs` has exactly the keys `thread`, `message` and `app_class` with `app_class` `word`, and `findings` holds no label id and no item ref

#### Scenario: the same interaction again

- **WHEN** a later export run sends the same thread and message again
- **THEN** `connect.interaction` still holds one row, its `provisional_decision_id` is unchanged, and the fake Authorizer received no further request

#### Scenario: an unknown person

- **WHEN** an export run sends a person whose issuer and subject match no `registry.principal_identity` row
- **THEN** the registry inserts an observed `person` principal and an `oidc` identity with that issuer and subject, and the interaction's `person_id` is that principal

#### Scenario: a person the Authorizer recorded first

- **WHEN** an observed principal and identity for the person's issuer and subject already exist, as the Authorizer inserts for an unknown actor, and an export run sends that person
- **THEN** the interaction's `person_id` is that existing principal, and `registry.principal` gains no other row for that person

#### Scenario: no mapped resource

- **WHEN** an export run sends an interaction whose items have no `resourceKey`
- **THEN** the request to the fake Authorizer has no `resource`, and the interaction is recorded

#### Scenario: the resource is the first item that has one

- **WHEN** an export run sends an interaction whose first item has no `resourceKey` and whose second has `resourceKey` `applicant-files`
- **THEN** the request to the fake Authorizer has resource `data_source` `applicant-files`

#### Scenario: an export after its audit

- **WHEN** an audit run recorded thread `nw-thread-5` and message `nw-msg-5` as `unmatched` with a `confirmed_decision_id`, and a later export run sends the same thread and message with an item whose `labelAtCheck` is `nw-label-pi`
- **THEN** the fake Authorizer receives no request for it, the row is still `unmatched` with no `provisional_decision_id` and the same `confirmed_decision_id`, and its items hold `label_at_check` `nw-label-pi`

### Requirement: The seed links Northwind's people and labels to the demo tenant

When `auro.seed_microsoft_tenant` and `auro.seed_microsoft_people` are set, the Northwind seed SHALL give each named seeded person an `oidc` identity under that tenant's Entra issuer, so an interaction for that person resolves to the seeded principal. When `auro.seed_microsoft_tenant` and `auro.seed_microsoft_labels` are set, it SHALL map each named label to its data class under that tenant.

#### Scenario: a mapped label

- **WHEN** the database is seeded with `auro.seed_microsoft_tenant` set to `northwind-tenant-2` and `auro.seed_microsoft_labels` set to `nw-label-pi=pii,nw-label-general=internal`
- **THEN** `registry.label_mapping` holds a row with vendor `microsoft`, account `northwind-tenant-2`, external id `nw-label-pi` and data class `pii`, and one for `nw-label-general` with `internal`

#### Scenario: an unknown data class

- **WHEN** the database is seeded with `auro.seed_microsoft_tenant` set and `auro.seed_microsoft_labels` set to `nw-label-x=secret`
- **THEN** the seed fails, and no `registry.label_mapping` row has external id `nw-label-x`

#### Scenario: a linked person

- **WHEN** the database is seeded with `auro.seed_microsoft_tenant` set to `northwind-tenant` and `auro.seed_microsoft_people` set to `maya.chen=nw-oid-maya`, and an export run sends a person with issuer `https://login.microsoftonline.com/northwind-tenant/v2.0` and subject `nw-oid-maya`
- **THEN** the interaction's `person_id` is the seeded principal with key `maya.chen`, and `registry.principal` gains no row

#### Scenario: an unknown person key

- **WHEN** the database is seeded with `auro.seed_microsoft_tenant` set and `auro.seed_microsoft_people` set to `nobody.here=nw-oid-x`
- **THEN** the seed fails, and no `registry.principal_identity` row has subject `nw-oid-x`

#### Scenario: the settings unset

- **WHEN** the database is seeded with neither `auro.seed_microsoft_tenant` nor `auro.seed_microsoft_people` set
- **THEN** the seed succeeds, and no `registry.principal_identity` row has an issuer starting `https://login.microsoftonline.com/`

### Requirement: The seed holds the Microsoft resources

Whatever the `auro.seed_microsoft_*` settings, the Northwind seed SHALL hold the `northwind-m365` system and its three data sources, two of them catch-alls with no declared data classes, and every identity and resource row it adds SHALL be `seeded`.

#### Scenario: the Microsoft resources

- **WHEN** the database is seeded with no `auro.seed_microsoft_*` setting
- **THEN** `registry.resource` holds the `system` `northwind-m365`, and the `data_source` rows `policy-library` with data classes `{internal}`, and `northwind-sharepoint` and `northwind-onedrive` with none, each with `system_id` the `northwind-m365` row and source `seeded`, and `m365-copilot`'s identity has source `seeded`

### Requirement: The audit confirms, matches or stands alone

An audit run SHALL find the export's row by the same four keys and supersede its decision. Failing that, it SHALL fall back to the one provisional row for the same person closest in time within 2 minutes, and otherwise, including on a tie or with no person, record the interaction as unmatched. Every audit interaction SHALL end with a row under its own keys, so that sending it again changes nothing.

#### Scenario: confirmed by ids

- **WHEN** an audit run sends thread `nw-thread-1` and message `nw-msg-1` with an item whose `labelAtRead` is `nw-label-pi`, and the export recorded that pair
- **THEN** the result's `status` is `confirmed`, the row has `match_method` `ids`, `confirmed_at` set and `confirmed_decision_id` set, and the fake Authorizer's request carries `supersedes_id` equal to `provisional_decision_id` and the label `nw-label-pi`

#### Scenario: an audit item's own lookup reaches the decision (unit test)

- **WHEN** an audit run sends thread `nw-thread-1` and message `nw-msg-1` with one item whose `labelAtRead` is `nw-label-general` and whose `labelAtCheck` is `nw-label-pi`, and the export recorded that pair
- **THEN** the fake Authorizer's request carries both `nw-label-general` and `nw-label-pi`, and the row's item for that ref holds `nw-label-general` in `labels_at_read` and `nw-label-pi` as `label_at_check`

#### Scenario: matched by person and time

- **WHEN** an audit run sends thread `nw-thread-9` and message `nw-msg-9`, which the export didn't record, for the same person, 90 seconds after a provisional row's `occurred_at`
- **THEN** the request carries `supersedes_id` equal to that row's `provisional_decision_id`; a new row for `nw-thread-9` and `nw-msg-9` has `status` `unverified`, `match_method` `user_time`, and the new decision as `confirmed_decision_id`, and its id is the request's `interaction_id`; and the provisional row is `unverified` with `match_method` `user_time` and the same `confirmed_decision_id`

#### Scenario: two candidates

- **WHEN** the same person has two provisional rows with provisional decisions, one 30 seconds and one 90 seconds before an audit interaction's `occurredAt`, and the audit's thread and message match neither
- **THEN** the request carries `supersedes_id` equal to the 30-second row's `provisional_decision_id`, that row becomes `unverified`, and the 90-second row is still `provisional` with no `confirmed_decision_id`

#### Scenario: a tie

- **WHEN** the same person has two provisional rows with provisional decisions, one 60 seconds before and one 60 seconds after an audit interaction's `occurredAt`, and the audit's thread and message match neither
- **THEN** the audit's row is `unmatched` with `match_method` `none`, the request has no `supersedes_id`, and both provisional rows are unchanged

#### Scenario: an audit with no person

- **WHEN** an audit run sends an interaction with no `person`, whose thread and message match no row, 30 seconds after a provisional row's `occurred_at`
- **THEN** the audit's row is `unmatched`, the request has no `supersedes_id`, and the provisional row is unchanged

#### Scenario: person and time, the audit again

- **WHEN** a later audit run sends `nw-thread-9` and `nw-msg-9` again, after the match above
- **THEN** the fake Authorizer receives no request, no row is added, and neither row changes

#### Scenario: person and time after a failed decision

- **WHEN** the fake Authorizer answers `UNAVAILABLE` to the person-and-time match above, and a later audit run sends the same interaction while it answers OK
- **THEN** `connect.interaction` holds one row for `nw-thread-9` and `nw-msg-9`, the request carries `supersedes_id` equal to the provisional row's `provisional_decision_id`, and both rows end `unverified` with the same `confirmed_decision_id`

#### Scenario: no match

- **WHEN** an audit run sends an interaction with no row by keys and no provisional row for the same person within 2 minutes
- **THEN** a new row is recorded with `status` `unmatched` and `match_method` `none`, and the request has no `supersedes_id`

#### Scenario: the audit again

- **WHEN** an audit run sends an interaction that already has a `confirmed_decision_id`
- **THEN** the fake Authorizer receives no request, and the row is unchanged

### Requirement: A batch Decide would refuse is refused before anything is written

The registry SHALL check every interaction in a batch against AURO-89's `Validate` before writing anything, and SHALL answer 400 `invalid-request` naming the index and field, never the value.

#### Scenario: the person isn't a person

- **WHEN** an export run sends three interactions, and the second one's `person` has `type` `app`
- **THEN** it answers 400 with `type` `invalid-request`, the Problem's `detail` names the index 1 and the field `person`, no `connect.interaction` row is written for any of the three, and the fake Authorizer receives no request

### Requirement: A failed decision stops the batch

When `Decide` doesn't answer OK, the registry SHALL stop the batch and keep what came before in it. It SHALL answer 503 `unavailable` when the Authorizer is briefly unavailable, so the next attempt decides the rest, and 500 `internal` for any other gRPC code.

#### Scenario: the Authorizer refuses a request

- **WHEN** an export run sends one interaction and the fake Authorizer answers `INVALID_ARGUMENT`
- **THEN** the operation answers 500 with `type` `internal`, the interaction has a row and no decision, and the registry's log names the gRPC code and not the request

#### Scenario: the Authorizer is down

- **WHEN** an export run sends three interactions and the fake Authorizer answers `UNAVAILABLE` to the second
- **THEN** the operation answers 503 with `type` `unavailable`, the first interaction has a `provisional_decision_id`, the second has a row and no decision, and the third has no row

#### Scenario: the retry

- **WHEN** the fake Authorizer answers OK again and a new export run sends the same three interactions
- **THEN** all three have a `provisional_decision_id`, and the fake Authorizer received exactly one request for the first interaction across both runs

### Requirement: No content reaches the registry

The contract SHALL hold no field for prompt or response text, file names or email subjects, and Connect SHALL drop them before anything leaves its parser.

#### Scenario: an unknown field

- **WHEN** an interactions batch includes a field `body` with the value `Summarise NW-2026-0042` on an interaction
- **THEN** either it answers 400 with `type` `invalid-request` and nothing is recorded, or it answers 200, and in both cases neither `connect.interaction`, `connect.sync_run`, the request to the fake Authorizer nor any registry log line contains `Summarise NW-2026-0042`

#### Scenario: nothing in Connect's logs (unit test)

- **WHEN** Connect maps the fictional fixtures for an export page and an audit blob, whose accessed resources include a labelled email with the subject `Re: NW-2026-0042 income check` and whose `Contexts` lists a file, with log capture on, and again with the Graph fixture answering that file's lookup with 404, and then with 429 on every retry
- **THEN** no record, as the log handler formats it with any traceback, contains any fixture's message body, file name, email subject or file URL, or any file URL's Graph share id, and every mapped item's `ref` is a 64-character hex hash

#### Scenario: refs are keyed (unit test)

- **WHEN** Connect maps a file with no id at the same URL with two different `ref_key` values, and again with the first
- **THEN** the two keys give different refs, the first key gives the same ref both times, and neither ref equals the URL's plain SHA-256

#### Scenario: one file, one ref (unit test)

- **WHEN** Connect maps an export record whose file's drive item has `sharepointIds.listItemUniqueId` `5eed0a00-0000-4000-8000-0000000000a1` and `webUrl` `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000A1%7D&action=default`, and an audit record whose accessed resource has `SiteUrl` `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/Shared%20Documents/NW-2026-0042%20Applicant%20intake.docx?web=1` and `ListItemUniqueId` `5EED0A00-0000-4000-8000-0000000000A1`
- **THEN** both items have the same `ref`

#### Scenario: a file with no id (unit test)

- **WHEN** Connect maps two audit records whose accessed resources have no GUID `ListItemUniqueId`, one with `SiteUrl` `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/Shared%20Documents/NW-2026-0042%20Applicant%20intake.docx?web=1` and the other with `https://northwind.sharepoint.com/sites/northwindapplicantfiles/Shared Documents/NW-2026-0042 Applicant intake.docx`
- **THEN** both items have the same `ref`

### Requirement: Connect sends only what the contract accepts

Connect SHALL turn what Microsoft sends into interactions the contract accepts, so that a value Microsoft chooses never stops a source. These are the implementer's unit tests.

#### Scenario: the app class (unit test)

- **WHEN** Connect maps an export record with `appClass` `IPM.SkypeTeams.Message.Copilot.Word`, another with `IPM.SkypeTeams.Message.Copilot.BizChat`, and a third with `IPM.SkypeTeams.Message.Copilot.Unheard`
- **THEN** the first interaction's `appClass` is `word`, the second's is `chat`, and the third has no `appClass`

#### Scenario: the audit's app hosts (unit test)

- **WHEN** Connect maps three audit records with a file each, whose `AppHost` values are `Office`, `SharePoint` and `Unheard`, and an export record with `appClass` `IPM.SkypeTeams.Message.Copilot.SharePoint`
- **THEN** the first interaction's `appClass` is `chat`, the second's is `sharepoint`, the third has no `appClass`, and the export's is `sharepoint`

#### Scenario: a Chat prompt's export record (unit test)

- **WHEN** Connect maps an export record for a Copilot Chat prompt whose `contexts` and `links` are empty, and whose response's only attachment is an adaptive card with `https://northwind-my.sharepoint.com/personal/maya_northwind/Documents/NW-2026-0042%20Applicant%20intake.docx` in its text
- **THEN** no interaction is sent, Graph is asked for no file, and the mapping reports 1 `unmapped`

#### Scenario: too many items (unit test)

- **WHEN** Connect maps a prompt and its response that between them name 36 distinct files, 4 of them in both, of which 3 are labelled and come last
- **THEN** the interaction has 32 items with distinct refs, the 3 labelled items are among them, and the mapping reports 4 items dropped, for the loop to count in the run's `connect.run` line

#### Scenario: a shared ref keeps its label (unit test)

- **WHEN** Connect maps an audit record with two accessed resources with no `ListItemUniqueId` whose `SiteUrl` is only the site `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles`, the first unlabelled and the second with `SensitivityLabelId` `nw-label-pi`, and another record with two such resources, labelled `nw-label-general` and then `nw-label-pi`
- **THEN** the first interaction has one item, with `labelAtRead` `nw-label-pi`; the second has two items with different refs, labelled `nw-label-general` and `nw-label-pi`; and the mapping reports 1 ref conflict, for the loop to count in the run's `connect.run` line

#### Scenario: Doc.aspx links (unit test)

- **WHEN** Connect maps an audit record whose accessed resources are `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000B1%7D&web=1` and the same link with `5EED0A00-0000-4000-8000-0000000000B2`, neither with a `ListItemUniqueId`
- **THEN** the interaction has two items with different refs

#### Scenario: an empty label id (unit test)

- **WHEN** Connect maps an audit record whose accessed resource has `SensitivityLabelId` as an empty string
- **THEN** that item has no `labelAtRead`

#### Scenario: nothing mapped (unit test)

- **WHEN** Connect maps a prompt that named no file, another whose only accessed resource is an email with an `Id`, no `SiteUrl` and no label, a third whose only accessed resource is such an email labelled `nw-label-pi`, and a fourth whose record shows only `BingWebSearch` in `AISystemPlugin`
- **THEN** none is sent, and the mapping reports 4 `unmapped`, for the loop to count in the run's `connect.run` line

#### Scenario: a labelled email with a file (unit test)

- **WHEN** Connect maps, with the example config, an audit record whose accessed resources are an email with an `Id`, no `SiteUrl` and `SensitivityLabelId` `nw-label-pi`, and then an unlabelled file in the policy library site
- **THEN** the interaction is sent with two items: the file first, with `resourceKey` `policy-library`, and then the email, with no `resourceKey` and `labelAtRead` `nw-label-pi`

#### Scenario: the named site comes first (unit test)

- **WHEN** Connect maps, with the example config, an audit record whose accessed resources are a file in Maya's OneDrive labelled `nw-label-general`, and then an unlabelled file in the applicant files site
- **THEN** the interaction's first item has `resourceKey` `applicant-files`, and the OneDrive item follows it

#### Scenario: either spelling (unit test)

- **WHEN** Connect maps two audit records for the same file id, one whose accessed resource uses the keys `ListItemUniqueId`, `ID` and `SiteUrl`, and one that uses the spelling in Microsoft's sample records, `listItemUniqueId`, `Id` and `SiteUrl`
- **THEN** both items have the same `ref`

#### Scenario: a OneDrive file reaches its catch-all (unit test)

- **WHEN** Connect maps, with the example config, an audit record whose accessed resource is a file under `https://northwind-my.sharepoint.com/personal/` with `SensitivityLabelId` `nw-label-pi`
- **THEN** the interaction is sent, and its item has `resourceKey` `northwind-onedrive` and `labelAtRead` `nw-label-pi`

#### Scenario: sites match on whole segments (unit test)

- **WHEN** Connect maps, with the example config, files under `https://northwind.sharepoint.com/sites/NorthwindPolicyLibrary/`, `https://NORTHWIND.sharepoint.com/sites/northwindpolicylibrary/` and `https://northwind.sharepoint.com/sites/NorthwindPolicyLibraryOld/`
- **THEN** the first two have `resourceKey` `policy-library`, and the third has `northwind-sharepoint`

#### Scenario: the export's first run (unit test)

- **WHEN** the export source runs with no cursor on 20 Nov at 10:00 UTC
- **THEN** it asks Graph for interactions created after 13 Nov at 10:00 UTC and before 20 Nov at 10:00 UTC

#### Scenario: links on other hosts (unit test)

- **WHEN** Connect maps, with the example config, an audit record whose accessed resources are an unlabelled `HyperLink` entry with `SiteUrl` `https://www.office.com/search?q=Northwind`, an unlabelled `HyperLink` entry for `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000A1%7D&file=x.docx`, and a file with `listItemUniqueId` `5EED0A00-0000-4000-8000-0000000000A1` and `SensitivityLabelId` `nw-label-pi`
- **THEN** the interaction is sent with one item, with `resourceKey` `applicant-files` and `labelAtRead` `nw-label-pi`

#### Scenario: the open document (unit test)

- **WHEN** Connect maps, with the example config, a Word audit record with `AccessedResources` empty and two `Contexts` entries for one file, `https://northwind-my.sharepoint.com/personal/maya_northwind/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000C1%7D&action=default` and `https://northwind-my.sharepoint.com/personal/maya_northwind/Documents/NW-2026-0042%20Applicant%20intake.docx`, and the Graph fixture resolves both to a drive item with `listItemUniqueId` `5eed0a00-0000-4000-8000-0000000000c1` labelled `nw-label-pi`
- **THEN** the interaction is sent with `appClass` `word` and one item, with the same ref an export of that drive item gives, `resourceKey` `northwind-onedrive`, `labelAtCheck` `nw-label-pi` and no `labelAtRead`

#### Scenario: an open document's site comes from the drive item (unit test)

- **WHEN** Connect maps, with the example config, a Word audit record whose one `Contexts` entry is `https://northwind.sharepoint.com/:w:/r/sites/NorthwindApplicantFiles/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000D1%7D`, and the Graph fixture resolves it to a drive item whose `webUrl` is `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000D1%7D&file=x.docx`, the form `design.md` says an Office file's `webUrl` often takes
- **THEN** the interaction's one item has `resourceKey` `applicant-files`, not the SharePoint catch-all

#### Scenario: a file in both lists (unit test)

- **WHEN** Connect maps, with the example config, a Copilot Chat audit record whose `AccessedResources` lists a file with `listItemUniqueId` `5eed0a00-0000-4000-8000-0000000000e1`, `SiteUrl` `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/Shared%20Documents/NW-2026-0042%20Applicant%20intake.docx` and `SensitivityLabelId` `nw-label-general`, and whose `Contexts` lists the same file, which the Graph fixture resolves to a drive item labelled `nw-label-pi` whose `webUrl` is `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000E1%7D&file=x.docx`
- **THEN** the interaction is sent with one item for that ref, with `labelAtRead` `nw-label-general`, `labelAtCheck` `nw-label-pi` and `resourceKey` `applicant-files`, and the mapping reports no ref conflict

#### Scenario: a sharing link's path (unit test)

- **WHEN** Connect maps, with the example config, an audit record whose `AccessedResources` lists one unlabelled file with `SiteUrl` `https://northwind.sharepoint.com/:w:/r/sites/NorthwindApplicantFiles/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000F1%7D`
- **THEN** its item has `resourceKey` `applicant-files`, not the SharePoint catch-all

#### Scenario: an open document Connect can't resolve (unit test)

- **WHEN** Connect maps a Word audit record whose `AccessedResources` holds an unlabelled file in the policy library site, and whose one `Contexts` entry the Graph fixture answers with 404
- **THEN** the interaction isn't sent, and the mapping reports 1 `unresolved`, for the loop to count in the run's `connect.run` line

#### Scenario: a site file's Doc.aspx link (unit test)

- **WHEN** Connect resolves `https://northwind.sharepoint.com/sites/NorthwindApplicantFiles/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000D1%7D&action=default`, and the Graph fixture answers the site by its path, lists two document libraries, answers 404 for the item in the first and returns the drive item in the second, with `listItemUniqueId` `5eed0a00-0000-4000-8000-0000000000d1` and the label `nw-label-pi`
- **THEN** no request goes to `/shares`, and the item has the ref an export of that drive item gives, `resourceKey` `applicant-files` and `labelAtCheck` `nw-label-pi`

#### Scenario: a Doc.aspx link no library holds (unit test)

- **WHEN** Connect resolves a OneDrive `Doc.aspx` link whose site the Graph fixture answers, every library answers 404 for its `sourcedoc`, and the fixture resolves the link's share id to a drive item
- **THEN** the item is sent as that drive item gives it, as it is today

#### Scenario: a library answers with another file (unit test)

- **WHEN** Connect resolves a `Doc.aspx` link whose site the Graph fixture answers, the only library returns a drive item whose `listItemUniqueId` isn't the link's `sourcedoc`, and the fixture answers the link's share id with 403
- **THEN** the other file's label is never sent: the interaction isn't sent, and the mapping reports 1 `unresolved`

#### Scenario: a site Connect can't look up (unit test)

- **WHEN** Connect resolves two OneDrive `Doc.aspx` links on one site in one run, the Graph fixture answers the site lookup with 403, and resolves each link's share id to a drive item
- **THEN** each item is sent as its drive item gives it, as it is today, and the site lookup is made once

#### Scenario: a Doc.aspx link with no site path (unit test)

- **WHEN** Connect resolves `https://northwind.sharepoint.com/_layouts/15/Doc.aspx?sourcedoc=%7B5EED0A00-0000-4000-8000-0000000000D2%7D`
- **THEN** no site lookup is made, and the link goes to `/shares`

#### Scenario: Graph throttles a lookup (unit test)

- **WHEN** the audit source resolves a `Contexts` entry and the Graph fixture answers 429 on every retry
- **THEN** the run fails with a `microsoft_` code, and the cursor doesn't move
