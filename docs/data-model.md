# Data model

Draft for team review, 31 October 2026, revised 2 November with the walkthroughs and the fixes they exposed. Owner: Thahsan.

This note describes the Postgres database the Go services own: what is in it, who writes each part, and the rules every migration follows. The decisions behind it were made on 31 October and will be recorded in an ADR; until then this note is the record. AURO-67 turns it into migrations, its `contract.sql` is the exact DDL, and the API contracts in TypeSpec follow these shapes. The tables below are pseudo-DDL for reading: where they differ from the contract, the contract is right.

It does not describe the policy engine's working set, Langfuse's database, or what goes into object storage. See "What is not here".

## Principles

1. **The policy repo is the source of truth for declared objects.** Principals, groups, resources, rules, policies and label mappings are written in the client's policy repo and loaded into the registry by `auro apply`. The registry is a projection of the last apply, plus what Auro learns at runtime. The console never writes policy, and the API has no endpoint that does.
2. **Every registry object has a source.** `declared` came from the repo, `observed` was met at runtime, `seeded` came from a demo or test seed. Apply adds and retires declared objects and never deletes them, because decisions reference them. Apply never touches observed objects.
3. **Unknown actors get a row.** A person signing in for the first time, a vendor's user seen by Connect, or an undeclared vendor agent becomes an observed principal at once. Whether they may do anything is still the policy's call, and the default is deny.
4. **Identifiers are UUIDv7, generated in Go.** Postgres 16 has no native generator. Declared objects also carry a `key`, the slug from the repo, so people and YAML can refer to them. Decisions reference the UUID, so a rename never breaks history.
5. **The apply record is the version.** Each `auro apply` writes one row with the commit it applied, who ran it and when. Every decision carries that row's id. A policy's own version number and its Auro library base version are labels shown in the console, not something the log relies on.
6. **One decision log, append-only, metadata only.** Every entry point writes the same row shape (ADR-009, ADR-021, ADR-022). Nothing updates or deletes a row. A later correction is a new row that names the row it supersedes. The table is partitioned by month from the first migration.
7. **The engine's working set is derived.** Cedar's policies and entities (ADR-029) are generated from the registry at apply and can be rebuilt from it. Nothing treats them as the truth.
8. **Vendors stay in adapters (ADR-009).** No core table has a column named for a vendor. Vendor identifiers live in three places only: identity rows, the label catalogue, and `refs` JSON on decisions, interactions and notifications.
9. **No tenant column (ADR-011).** One deployment per client.
10. **One schema per area, one database role per service.** The ownership rules in the `CLAUDE.md` files become grants the database enforces.

## The picture

![Auro data model: eight schemas, what writes each one, and how decisions point at the rest](images/data-model.svg)

The overview above shows the shape. The full ERD below has every table and every column, in crow's foot notation. Foreign keys to the two hub tables, `registry.principal` and `registry.apply`, are written on the column rather than drawn, because almost every table points at them. Grey italic references are plain uuids pointing at the decision log, which has no constraint.

![Auro data model: the full ERD, every table and column](images/erd.svg)

Regenerate with `python3 docs/images/make_data_model.py`, `make_erd.py` and `make_flows.py` after changing them. Hand-built SVG, never Mermaid. "How the data moves" below walks the tables scene by scene.

## Conventions for every table

- **Ids.** `id uuid primary key`, a UUIDv7 made in Go. No database default, so the id is known before the insert and sorts by time.
- **Names.** Schemas and tables are singular snake_case: `registry.principal`, `approvals.token`. Foreign keys end in `_id`.
- **Time.** `timestamptz` everywhere. Mutable tables have `created_at` and `updated_at`; append-only tables have only the time they describe.
- **Closed vocabulary is an enum.** The ADR-009 vocabulary lives as Postgres enum types in the `vocab` schema. Adding a value is a migration, which matches the rule that a new action or type is a kernel release.
- **Lifecycle status is text with a check.** `status text not null check (status in (...))`, so a new status is a plain migration and sqlc still gets a string.
- **JSON holds structure, never content.** `jsonb` columns carry ids, names of fields, hashes, domains and counts. No prompt text, payloads, tokens or personal information, anywhere (ADR-022).
- **Foreign keys everywhere, except to the decision log.** The log is partitioned and its primary key includes the time, so other tables hold a decision's id as a plain `uuid` with no constraint.
- **Retire, don't delete.** Declared and observed objects get `status = 'retired'` and `retired_at`. Only sessions, jobs and tokens are ever deleted, by their own cleanup, plus the replaceable link rows: `group_mapping`, `group_member`, `label_mapping`, `policy_rule` and `policy_scope`. A foreign key to a table that gets deleted from says `ON DELETE SET NULL`, so cleanup can't be blocked by history.
- **Migrations are goose, timestamp-named, one concern per file.** A bootstrap comes first, run once by an admin: the three roles, `CREATE` on the database for `auro_migrate`, and the `goose` schema for goose's version table. No migration can do this, because a migration runs as the role and needs its table. The migrations then create the schemas, the grants, the vocab types, and one file per schema in foreign-key order: registry, jobs, approvals, connect, decisions, auth, evidence. `make db-reset` rebuilds a laptop from all of it plus the Northwind seed.

## Schemas

### vocab

The closed vocabulary from ADR-009, as enum types. Nothing else lives here.

```
vocab.principal_type   person | app | agent | vendor_agent
vocab.resource_type    model | data_source | tool | system
vocab.action           invoke | read | write | call | export
vocab.data_class       phi | pii | pci | internal | public
vocab.effect           allow | deny | require_approval | route | redact
vocab.result           allow | deny | pending
vocab.entry_point      gateway | hook | connect
vocab.identification   signed | asserted | observed
vocab.object_source    declared | observed | seeded
```

### registry

The inventory: who and what exists, and the rules as last applied. Declared rows come from `auro apply`. Observed rows come from sign-in, from the Authorizer meeting an unknown actor, and from Connect through the API. The Authorizer reads this schema into memory at each apply.

```
registry.apply                      -- one row per auro apply; the version every decision carries
  id              uuid pk
  ref             text              -- what was asked for: a branch, tag or commit
  commit_sha      text not null
  repo            text              -- which repository, from config
  applied_by_id   uuid -> principal -- the person who ran it
  started_at      timestamptz not null
  finished_at     timestamptz
  status          text check (running | applied | failed)
  summary         jsonb             -- counts of added, changed and retired objects, per kind
  error           text              -- failure message only
```

The current ruleset is the latest row with `status = 'applied'`. The registry holds the current state after that apply; the history of what each rule said is in Git, reachable through `commit_sha`.

Apply is one transaction. A failed apply sets `status = 'failed'` with the message in `error` and changes nothing else. When it commits, every Authorizer replica picks the new ruleset up, by checking the latest applied row or through `LISTEN/NOTIFY` (ADR-027), and reloads the registry into memory.

```
registry.principal                  -- anyone or anything that acts
  id              uuid pk
  type            vocab.principal_type not null
  key             text unique       -- slug from the repo; null for observed rows, required when source = declared
  display_name    text
  source          vocab.object_source not null
  status          text check (active | retired)
  owner_id        uuid -> principal -- the accountable person, for apps and agents
  attributes      jsonb not null default '{}'   -- declared extras such as purpose or team
  first_seen_at   timestamptz       -- observed rows only
  last_apply_id   uuid -> apply     -- declared rows: the apply that last changed this row
  created_at, updated_at, retired_at

registry.principal_identity         -- one principal, many issuer plus subject pairs (ADR-012)
  id              uuid pk
  principal_id    uuid -> principal not null
  issuer          text not null     -- an OIDC issuer URL, or an adapter-defined URI for a vendor's id space
  subject         text not null
  kind            text check (oidc | vendor)
  source          vocab.object_source not null
  created_at, last_seen_at
  unique (issuer, subject)
```

A person's Entra object id is the subject under the tenant's Entra issuer. Microsoft's audit records carry the same object id, so the Finance user Connect observes and the same person signing in to the console meet on one identity and one principal. For actors a vendor identifies without a token, such as a Copilot Studio agent, the adapter defines the issuer URI and the vendor's own id is the subject.

A declared principal whose issuer and subject already exist as an observed identity is claimed, not duplicated. The unique key makes apply find the identity, and the principal row it belongs to gets its `key` and `source = 'declared'`. Decisions written before the claim keep pointing at the same row.

```
registry.group                      -- a named set of principals, mapped from IdP groups
  id              uuid pk
  key             text unique not null
  display_name    text
  source          vocab.object_source not null
  status          text check (active | retired)
  last_apply_id   uuid -> apply
  created_at, updated_at, retired_at

registry.group_mapping              -- declared: which IdP claim values mean this group
  group_id        uuid -> group
  issuer          text
  claim_value     text
  primary key (group_id, issuer, claim_value)

registry.group_member               -- who is in the group, as last known
  group_id        uuid -> group
  principal_id    uuid -> principal
  source          vocab.object_source not null   -- declared from the repo, observed from a token or a directory sync
  issuer          text not null default ''       -- the issuer that asserted an observed row; '' otherwise
  seen_at         timestamptz not null
  primary key (group_id, principal_id, source, issuer)
```

Membership for people is learned from their token claims at sign-in and, where an adapter offers it, from a directory sync. There is one row per source and issuer, so apply and sign-in each replace only their own rows, and a member is anyone with a row. Each sign-in replaces the person's observed memberships for that issuer, so a removal in the IdP, or of a mapping in the repo, takes effect at their next sign-in. On a request that carries a token, the Authorizer trusts the token's claims over this table. For observed events, which carry no token, the table is all we have.

```
registry.resource                   -- anything a principal acts on
  id              uuid pk
  type            vocab.resource_type not null
  key             text unique       -- null for observed rows, required when source = declared
  display_name    text
  source          vocab.object_source not null
  status          text check (active | retired)
  system_id       uuid -> resource  -- the system a tool or data source belongs to
  data_classes    vocab.data_class[] not null default '{}'   -- a set; the strictest class wins
  residency       text              -- where data is processed or kept, as a country code
  coverage        text[]            -- named contractual requirements the resource meets (the ADR-009 coverage condition)
  owner_id        uuid -> principal
  attributes      jsonb not null default '{}'
  first_seen_at   timestamptz
  last_apply_id   uuid -> apply
  created_at, updated_at, retired_at

registry.model                      -- extension of a resource of type model: one row per pinned deployment
  resource_id     uuid pk -> resource
  family          text not null     -- the name people recognise, such as gpt-4.1-mini
  provider        text not null     -- adapter key, such as azure-openai, anthropic or ollama
  version         text              -- pinned version date or tag
  artifact_hash   text              -- hash of the weights, for open-source models
  kind            text check (frontier_api | open_source)
  deployment_kind text              -- the provider's deployment type; on Azure this decides where a prompt is processed (ADR-020)
  region          text
  endpoint        text              -- base URL the gateway routes to; never a key

registry.tool                       -- extension of a resource of type tool
  resource_id     uuid pk -> resource
  connector       text not null     -- which connector exposes it
  tool_name       text not null     -- the name as the connector declares it
  unique (connector, tool_name)

registry.model_approval             -- the approval attached to one pinned model; a new row per change, so the history is kept
  id              uuid pk
  resource_id     uuid -> resource not null
  status          text check (proposed | approved | deprecated | retired)
  allowed_data_classes  vocab.data_class[] not null
  conditions      jsonb not null default '{}'   -- residency, no_training, redact_first, coverage requirements
  licence_source  text
  eval_ref        text              -- test harness results, post-MVP
  owner_id        uuid -> principal
  review_by       date
  apply_id        uuid -> apply     -- the apply that brought this state
  effective_from  timestamptz not null
  effective_to    timestamptz       -- null for the current row
  unique (resource_id) where effective_to is null
```

The gateway routes to a `model` row and never to a bare name. A provider's silent update is a new version, which is a new resource row with no approval until someone approves it.

```
registry.label                      -- observed catalogue of a vendor's sensitivity labels
  id              uuid pk
  vendor          text not null     -- adapter key
  account_ref     text not null     -- the vendor account the label belongs to
  external_id     text not null     -- the vendor's stable id; never match on the name
  name            text
  priority        int
  parent_id       uuid -> label
  attributes      jsonb not null default '{}'
  first_seen_at, last_seen_at, retired_at
  unique (vendor, account_ref, external_id)

registry.label_mapping              -- declared: which label means which data class
  id              uuid pk
  vendor          text not null
  account_ref     text not null
  external_id     text not null
  data_class      vocab.data_class not null
  last_apply_id   uuid -> apply
  unique (vendor, account_ref, external_id)
```

The catalogue is observed, because the client renames and adds labels. The mapping is declared, because deciding that a label means `pii` is a policy decision. They join on the natural key, so a mapping can exist before the catalogue has been read.

```
registry.rule                       -- one rule, as last applied
  id              uuid pk
  key             text unique not null
  origin          text check (auro_default | custom)   -- Auro's library or the client's own; not an object_source
  action          vocab.action
  effect          vocab.effect
  condition       text              -- the rule's Cedar source, annotations included (ADR-031)
  description     text              -- the plain-language line used in reasons and evidence
  content_hash    text not null     -- tells changed from unchanged between applies
  status          text check (active | retired)
  last_apply_id   uuid -> apply
  created_at, updated_at, retired_at

registry.policy                     -- a named, versioned set of rules with a scope
  id              uuid pk
  key             text unique not null
  name            text
  origin          text check (auro_default | custom)
  base_version    text              -- the Auro library version a copy came from
  version         text              -- the number in the YAML, shown as a label
  maps_to         text[]            -- regulations, such as Privacy Act or PIPEDA
  status          text check (active | not_applied | retired)
  content_hash    text not null
  last_apply_id   uuid -> apply
  created_at, updated_at, retired_at

registry.policy_rule
  policy_id       uuid -> policy
  rule_id         uuid -> rule
  position        int
  primary key (policy_id, rule_id)

registry.policy_scope               -- what a policy applies to
  id              uuid pk
  policy_id       uuid -> policy not null
  target_kind     text check (group | principal | resource | data_class | principal_type)
  target_id       uuid              -- for group, principal and resource
  target_value    text              -- for data_class and principal_type
```

Apply also projects the Auro default library, so a default the client has not adopted appears with `status = 'not_applied'` and the console can list it. There is no `draft` status: a change that is not yet applied exists only in Git.

### decisions

The decision log. One table, every entry point, insert only. The Authorizer writes gateway decisions synchronously and hook decisions through its bounded queue (ADR-021). Observed events from Connect arrive through the API, and the registry binary hands each one to the Authorizer over gRPC, which evaluates it and writes the row. One engine evaluates everything, and `internal/decisionlog` in the Authorizer stays the one writer. The registry binary only reads this table. Nothing ever updates or deletes.

```
decisions.decision                  -- partitioned by range (at), one partition per month
  id              uuid not null
  seq             bigint not null   -- from one sequence; the order of the hash chain
  at              timestamptz not null
  entry_point     vocab.entry_point not null
  kind            text check (decision | observation)   -- decided before the act, or read afterwards
  actor_id        uuid -> registry.principal not null   -- who acted: the agent, app, vendor agent or person
  on_behalf_of_id uuid -> registry.principal            -- the person an agent acted for
  identification  vocab.identification not null         -- signed: we verified a token; asserted: a vendor told us; observed: read from logs
  action          vocab.action not null
  resource_id     uuid -> registry.resource             -- null when an observation names nothing we know
  routed_to_id    uuid -> registry.resource             -- the model actually used when a route rule redirected
  data_classes    vocab.data_class[] not null default '{}'
  result          vocab.result not null
  reason          text not null     -- plain language, names the rule and policy; no content
  reason_code     text              -- stable code for vendor replies
  winning_rule_id   uuid -> registry.rule
  winning_policy_id uuid -> registry.policy
  matched         jsonb not null default '[]'   -- every rule that decided, once per in-scope policy holding it, so count distinct rule_ids: [{rule_id, policy_id, effect, on_behalf_of}] (ADR-031, ADR-037)
  apply_id        uuid -> registry.apply        -- the ruleset in force
  failure         boolean not null default false -- true when a named failure rule decided because Auro was slow or down
  approval_id     uuid -> approvals.approval    -- the approval this decision opened, or the one its retry consumed
  supersedes_id   uuid              -- an earlier row this one amends; no constraint
  interaction_id  uuid -> connect.interaction
  trace_id        text
  refs            jsonb not null default '{}'   -- the vendor's join keys: correlation, conversation, plan, thread and message ids
  findings        jsonb not null default '{}'   -- what was found: field names, hashes, recipient domains; never the text
  usage           jsonb             -- tokens in and out, only where a path knows them when it writes; null on gateway rows
  latency_ms      int
  prev_hash       bytea             -- null until V-001
  hash            bytea
  primary key (at, id)
```

- **Partitions.** `decision_2026_11` and so on, plus a default partition as a safety net. The migration creates the first three months and calls `decisions.ensure_partitions(3)`, so a deployment migrated later still starts with the current month. A job then keeps three months ahead with the same function. It is `SECURITY DEFINER`, owned by `auro_migrate`, because only the parent's owner may add a partition and the registry binary is not it. It returns each month as `created`, `exists` or `blocked`. A month is blocked when its rows are already in the default partition, when something else holds its name or range, or when a lock took more than two seconds. Rows in the default are safe and still found by queries; moving them is a deliberate one-off migration, because the trigger refuses it otherwise. Dropping or archiving a month is one statement.
- **Indexes.** `(id)`, because the primary key starts with `at` and decisions are looked up by id, `(at desc)`, `(actor_id, at)`, `(resource_id, at)`, `(result, at)`, `(approval_id)`, `(interaction_id)`, `(supersedes_id)`, and a GIN index on `matched` for "every decision rule 4 touched".
- **No rewrites.** The service roles get `INSERT` and `SELECT` only, so Postgres refuses them before any trigger runs. A trigger refuses `UPDATE` and `DELETE` for the owner as well, and `TRUNCATE` of the log as a whole, so a mistake in a migration cannot rewrite history. Dropping or truncating one month stays possible for the owner, because that is how a month is archived.
- **The chain.** `seq` comes from one sequence, so the order is total even across partitions. V-001 defines the canonical form that `hash` covers and adds the nightly archive.
- **Delegation.** An agent acting for a person is `actor_id` plus `on_behalf_of_id`. In scene 2 the actor is the Copilot Studio agent and the person is the Finance user, identified as `asserted` because Microsoft named them in the payload and we saw no token.
- **Observations.** For `kind = 'observation'` the vocabulary keeps its meaning: `result = 'deny'` means the rules say what happened should not have, which the console shows as "flagged"; `allow` means no rule was broken. Auro decided nothing, and `identification` is `observed`.
- **Corrections.** Connect's first look at an interaction writes an observation from the fast source, with `findings` saying the label is provisional. When the audit record arrives, it writes a second row with `supersedes_id` pointing at the first, confirming or retracting the flag. The console shows the latest row of a chain; the evidence pack shows both.
- **Usage.** A gateway row is written before the model answers, and nothing updates it, so tokens in and out cannot land on it. Langfuse holds them, reached through `trace_id`. The column stays for a path that knows usage when it writes, and for spend tracking if it comes. The model the provider says answered can't land on it either, so it goes in `decisions.model_response`, below.
- **Unknown actors.** A row needs its actor row first. The Authorizer meets unknown apps on the gateway and unknown agents and people on the hook, so it inserts observed principals and identities itself; see "Who writes what". On the hook path that insert happens in the queued write after the reply, because ADR-023 keeps the database off the answering path.

Beside the log, `decisions.model_response` holds what the gateway reported after an allowed call: the model id it asked the provider for, and the one the provider's response names (AURO-336). AURO-332's quality gate compares the newest of those with the model an agent was approved on.

```
decisions.model_response            -- one row per reported decision, insert only, not partitioned
  decision_id     uuid primary key  -- the decision's id; no foreign key, as nothing may reference the log
  decision_at     timestamptz not null               -- the decision's at; the read's order
  model_id        uuid -> registry.resource not null -- the model the call went to: routed_to_id, else resource_id
  requested_model text check (length <= 256)         -- what the gateway asked the provider for
  resolved_model  text check (length <= 256)         -- what the provider's response names; null when it named none
  at              timestamptz not null default now() -- when the report arrived
  index (model_id, decision_at desc, decision_id desc) where resolved_model is not null
```

- **A table of its own.** The decision row is written before the model answers, and nothing updates it. A second decision row per call would double every count the console shows.
- **What it takes.** The gateway sends each allowed call's report to the Authorizer over OTLP, after the response. The insert reads the decision, and writes only for a gateway decision on a model, allowed in the last day. The first report for a decision wins, and a resend writes nothing. Ids and model ids only, never content (ADR-022).
- **No rewrites.** As on the log, a trigger refuses `UPDATE`, `DELETE` and `TRUNCATE`, for the owner too. Archiving waits for V-001.
- **The read.** `decisionlog.Reader.LatestResolved` gives each model key's latest decision that named a resolved model. It orders by `decision_at`, then `decision_id`, a UUIDv7, so a tie breaks in time order. It never orders by `at`: a long streamed call's report can land after a later call's, and one export writes all its rows at one time.
- **The hour's check.** For each model, the hour's allowed gateway calls, the reports behind them, and the reports that named no resolved model. Far fewer reports than calls means reports aren't arriving. A key whose reports never name a model has a provider that doesn't say. The hour ends a minute ago, so calls still waiting on their report don't count.

  ```sql
  SELECT m.key, count(*) AS allowed, count(r.decision_id) AS reported,
         count(r.decision_id) FILTER (WHERE r.resolved_model IS NULL) AS no_resolved
  FROM decisions.decision d
  JOIN registry.resource m ON m.id = coalesce(d.routed_to_id, d.resource_id) AND m.type = 'model'
  LEFT JOIN decisions.model_response r ON r.decision_id = d.id
  WHERE d.entry_point = 'gateway' AND d.result = 'allow'
    AND d.at > now() - interval '61 minutes' AND d.at <= now() - interval '1 minute'
  GROUP BY m.key
  ORDER BY m.key;
  ```

### approvals

Pending decisions waiting for a person. The Authorizer opens an approval and its pool in the pending decision's transaction, through `internal/approvals` (ADR-032). It mints the approval and decision ids, writes the approval with the decision's id as `pending_decision_id`, then writes the pending decision, so both commit or neither does. This is the one place where generating ids in Go before the insert does real work. Deciding, expiring, issuing the token and notifying stay in the registry binary. When the agent retries, the Authorizer checks and consumes the token itself, in the same transaction as the allow decision.

```
approvals.approval
  id              uuid pk
  status          text check (pending | approved | denied | expired | cancelled)
  requested_at    timestamptz not null
  expires_at      timestamptz not null
  decided_at      timestamptz
  decided_by_id   uuid -> registry.principal
  note            text              -- the approver's own words, optional
  actor_id        uuid -> registry.principal not null
  on_behalf_of_id uuid -> registry.principal
  action          vocab.action not null
  resource_id     uuid -> registry.resource
  rule_id         uuid -> registry.rule
  policy_id       uuid -> registry.policy
  apply_id        uuid -> registry.apply
  context         jsonb not null default '{}'   -- what the card shows: the reason and a summary of the change; no content
  pending_decision_id uuid          -- the decision that opened it; no constraint
  approver_group_id uuid -> registry."group"   -- the gate's @approvers group the pool came from; null before AURO-238
  created_at, updated_at
  index (requested_at desc, id desc) where status = 'pending'   -- the Pending tab's order (AURO-262)

approvals.approver                  -- the pool: everyone allowed to decide this approval
  approval_id     uuid -> approval
  principal_id    uuid -> registry.principal
  added_at        timestamptz not null
  primary key (approval_id, principal_id)

approvals.token                     -- single use, for 15 minutes; a retry names its approval (ADR-032)
  id              uuid pk
  approval_id     uuid -> approval not null
  token_hash      bytea not null unique   -- sha256 of the approval id's lower-case text
  issued_at       timestamptz not null
  expires_at      timestamptz not null
  used_at         timestamptz
  used_by_decision_id uuid          -- the allow decision that consumed it; no constraint
  unique (approval_id) where used_at is null

approvals.notification              -- one per approver per channel
  id              uuid pk
  approval_id     uuid -> approval not null
  approver_id     uuid -> registry.principal not null
  channel         text not null     -- teams, console, and later others
  refs            jsonb not null default '{}'   -- the channel's identifiers: conversation, activity, card
  sent_at, delivered_at, responded_at
  update_sent_at  timestamptz       -- when the channel took the card's update, once its approval closed (AURO-193); null before
  response        jsonb             -- the verb and the channel's own refs to the answer: for Teams, the invoke and its conversation (ADR-032)
  created_at

approvals.requester_notice          -- one per decided approval that acted for a person, so they know to ask again (AURO-163)
  id              uuid pk
  approval_id     uuid -> approval not null unique
  person_id       uuid -> registry.principal not null   -- the person acted for
  channel         text              -- null until a channel takes it
  refs            jsonb not null default '{}'   -- the channel's identifiers: conversation, activity
  sent_at, delivered_at
  created_at                        -- the decision's time; the notice is due for 15 minutes from it
  index (created_at) where sent_at is null
```

The pool is resolved from the rule's `@approvers` group to concrete people when the approval is created, so the evidence shows who was asked, and `expires_at` comes from its `@expires` (ADR-031). It's the group's active people, less the actor and the person acted for, and with nobody left the gate answers `unavailable` (ADR-032). The first to act decides, and the binding check is membership of the pool. Approving issues one token row, valid for 15 minutes. Expiry and notifications aren't jobs saved with the approval, because the Authorizer has no grant on `jobs` (ADR-032). A notifier in the registry binary, on one replica at a time, polls every few seconds: it expires pending approvals past `expires_at`, then sends each approver a card and records it in `notification`. Once an approval closes, it also updates each card it delivered, for up to an hour, and records that in `update_sent_at` (AURO-193). The Authorizer also checks the token's `expires_at` when it's used.

### connect

State for the adapters that read vendor compliance APIs after the fact. Go owns these tables and Python reaches them only through the API (ADR-005). The one endpoint Connect cannot do without is an upsert of `interaction` by its vendor keys that returns the Auro id.

```
connect.source                      -- one feed from one vendor account
  id              uuid pk
  vendor          text not null     -- adapter key
  kind            text check (interaction_export | audit | labels | inventory)
  account_ref     text not null
  enabled         boolean not null default true
  schedule        text              -- from config
  cursor          text              -- where the last successful run got to
  cursor_updated_at timestamptz
  config          jsonb not null default '{}'   -- non-secret settings
  created_at, updated_at
  unique (vendor, kind, account_ref)

connect.sync_run
  id              uuid pk
  source_id       uuid -> source not null
  job_id          uuid -> jobs.job  -- null once the job is cleaned up
  started_at      timestamptz not null
  finished_at     timestamptz
  status          text check (running | succeeded | failed)
  cursor_before   text
  cursor_after    text
  records_read    int
  records_written int
  decisions_written int
  error           text              -- message only

connect.interaction                 -- one vendor interaction, joined across the vendor's sources over time
  id              uuid pk
  vendor          text not null
  account_ref     text not null
  thread_ref      text not null     -- the vendor's conversation id
  message_ref     text not null     -- the vendor's message id
  agent_id        uuid -> registry.principal   -- the vendor agent that acted
  person_id       uuid -> registry.principal   -- the person it acted for
  occurred_at     timestamptz
  status          text check (provisional | confirmed | unmatched | unverified)
  match_method    text check (ids | user_time | none)
  items           jsonb not null default '[]'  -- [{ref, resource_id, labels_at_read[], label_at_check}]; refs and label ids only
  provisional_decision_id uuid      -- no constraint
  confirmed_decision_id   uuid
  first_seen_at, confirmed_at, updated_at
  unique (vendor, account_ref, thread_ref, message_ref)
```

For Microsoft the thread and message refs are the export's session and message ids, which line up with the audit record's thread and message ids. Microsoft does not promise that, though they did line up in a rehearsal on the test tenant on 15 Nov (AURO-76) and on the demo tenant's two Word rows on 16 Dec (AURO-124). Where they don't, the join is `unverified`, and a match by the same person within about two minutes is marked `user_time` and never shown as confirmed. The unique key makes a record read twice harmless. `labels_at_read` is what the vendor's audit says the file carried when its AI read it; `label_at_check` is what Auro saw when it looked. They can differ, and both matter.

### jobs

The queue from ADR-027, behind `internal/jobs`. Workers claim with `FOR UPDATE SKIP LOCKED`.

```
jobs.job
  id              uuid pk
  kind            text not null
  payload         jsonb not null default '{}'   -- ids and parameters, never content
  idempotency_key text unique
  run_at          timestamptz not null default now()
  status          text check (queued | running | succeeded | failed | dead)
  attempts        int not null default 0
  max_attempts    int not null default 5
  locked_by       text
  locked_until    timestamptz
  last_error      text
  created_at, started_at, finished_at
  index (status, run_at)
```

### auth

Console sessions. Login happens in Go (ADR-015), the browser holds only an opaque cookie, and the only IdP values stored are sign-out's two hints, which only sign-out reads (AURO-134). Issuer configuration is a file, not a table (ADR-012).

```
auth.session
  id              bytea pk          -- hash of the cookie value
  principal_id    uuid -> registry.principal not null
  identity_id     uuid -> registry.principal_identity not null
  roles           text[] not null default '{}'   -- app roles from the token at sign-in
  created_at      timestamptz not null
  expires_at      timestamptz not null
  last_seen_at    timestamptz
  data            jsonb not null default '{}'   -- CSRF token and the like; never an IdP token
  id_token        text              -- the raw ID token, only when the issuer file sets id_token_hint; sent as id_token_hint
  logout_hint     text              -- the issuer's logout hint claim, sent as logout_hint
```

### evidence

Thin on purpose. What an evidence pack and an access review contain are open questions for the product owner (C6 and C7), so Sprint 3 shapes these properly.

```
evidence.pack
  id              uuid pk
  pack_key        text not null     -- such as privacy-act-starter
  period_start    date not null
  period_end      date not null
  requested_by_id uuid -> registry.principal
  apply_id        uuid -> registry.apply
  job_id          uuid -> jobs.job  -- null once the job is cleaned up
  status          text check (queued | generating | ready | failed)
  storage_key     text              -- where the files are in object storage
  sha256          bytea
  manifest        jsonb not null default '{}'   -- sections and counts
  created_at, finished_at

evidence.access_review
  id              uuid pk
  period_start    date not null
  period_end      date not null
  status          text check (open | signed_off)
  reviewer_id     uuid -> registry.principal
  signed_off_at   timestamptz
  snapshot_key    text              -- the reviewed snapshot in object storage
  pack_id         uuid -> pack
  created_at
```

## Who writes what

Three database roles, all `NOLOGIN`, created by the bootstrap. `auro_migrate` owns every schema and is used only by goose. Each environment creates login users that hold one role. The two service roles get exactly what the table below says, with default privileges set per schema so a new table inherits the rule. Neither has `TRUNCATE`. Python services have no database role at all.

| Schema | `auro_registry` (registry binary: API, console, approvals, jobs; and `auro apply`) | `auro_authorizer` |
|---|---|---|
| `vocab` | use | use |
| `registry` | select, insert, update; delete on `group_mapping`, `group_member`, `label_mapping`, `policy_rule` and `policy_scope` | select; insert of observed rows on `principal` and `principal_identity`, limited by a row-level policy |
| `decisions` | select; execute `ensure_partitions` | insert, select; usage on the sequence |
| `approvals` | select, insert, update; delete on `token` | select on `approval` and `token`; insert on `approval` and `approver`; update of `used_at` and `used_by_decision_id` on `token`, until a trigger freezes it once used |
| `connect` | select, insert, update | none |
| `jobs` | select, insert, update, delete | none |
| `auth` | select, insert, update, delete | none |
| `evidence` | select, insert, update | none |

The hooks binary has no database role: it calls the Authorizer over gRPC. Connect, Evidence, Redact and the Teams bot reach the database only through the Auro API.

The Authorizer's insert on the two principal tables is the one place a second writer touches `registry`. It exists because a decision row needs its actor row first and the Authorizer must keep logging when the registry binary is down. The row-level policy keeps the rule that only apply writes declared rows enforced by the database, not by convention: the Authorizer can add an observed principal with no key, and an observed identity only on an observed principal. Row-level security denies every row to a role with no policy, so those two tables carry three: the registry role sees and writes every row, the Authorizer reads every row, and the Authorizer inserts observed rows only.

Its insert on `approvals.approval` and `approvals.approver` lets it open an approval in the pending decision's transaction (ADR-032). It can't read the pool, the notifications or the requester notices, or change an approval once it's written.

Its insert on `decisions.model_response` needs no grant of its own. The schema's default privileges give it insert and select there, and the registry binary select, as on the log.

## How the data moves

Seven walks through the tables: the five demo scenes and the two setup flows every scene depends on. Each diagram is a swimlane. The lanes are the actors, every database write is a box in the Postgres lane naming the table and the columns that matter, dashed arrows are returns and reads, and the notes under each one carry what is still open. Read them in this order.

### Apply

![Apply: the policy repo becomes the registry](images/flow-apply.svg)

`auro apply` reads the commit with `git`, not the working tree, and writes Postgres itself, as a login holding `auro_registry` (AURO-44). It takes the apply lock, so applies run one at a time, and one `registry.apply` row opens as running. It builds the ruleset as the Authorizer would before it writes. Then, in one transaction, declared objects are upserted by key, read back and built again, and the row closes as applied with the counts. `auro_apply` is notified on commit, and every Authorizer replica reloads. Observed rows are never touched. F1 (AURO-246) moves apply into the registry binary, behind an endpoint.

For now, apply writes rules and policies only: `rule`, `policy`, `policy_rule` and `policy_scope`, beside its own row. Declared principals, groups, resources, models and label mappings have no repo layout yet, so they come from the seed, and a scope or a route can only name a row that's already there. Until AURO-144 listens on `auro_apply`, each replica picks an apply up at its five-minute rebuild.

### Sign-in

![Console sign-in: a person becomes a principal and a session](images/flow-signin.svg)

The identity is looked up by issuer and subject, and a first sign-in inserts an observed person. Group claims become observed `group_member` rows through the declared mappings. The session is keyed by the hash of the cookie and holds no IdP token.

### Scene 3: the gateway

![Scene 3: the intake agent through the gateway](images/flow-scene3-gateway.svg)

The Authorizer verifies the token, resolves the actor in memory, evaluates every rule and writes one row before anything is called. The deny ending is MA-001. The allow ending shows `routed_to_id` carrying the model a route rule chose, and `usage` staying null.

### Scene 4: approval

![Scene 4: a case decision waits for approval in Teams](images/flow-scene4-approval.svg)

The Authorizer mints the ids, opens the approval and its pool, and writes the pending row, all in one transaction. The registry binary's notifier expires due approvals and sends each approver a card through the Teams bot. The registry binary records who decided, from the bot or the console, and issues the token. The retry names its approval, or matches the only approved one that fits, and consumes its token in the same transaction as the allow row.

### Scene 2: the hook

![Scene 2: a Copilot Studio agent is stopped from emailing an applicant file](images/flow-scene2-hook.svg)

The hooks binary maps Microsoft's payload to the Auro shape, the Authorizer decides from memory, and the reply goes back inside the deadline. Only then does the queued write create the observed agent and person, if they are new, and the decision row with Microsoft's join keys in `refs`.

### Scene 1: Connect

![Scene 1: Copilot activity read from Microsoft's compliance APIs](images/flow-scene1-connect.svg)

A job opens a sync run and calls Connect. Labels are upserted into the catalogue. The export upserts `connect.interaction` by the vendor's keys, the Authorizer evaluates the observation, and the provisional row lands. The audit run finds the same interaction an hour or more later, confirms it and writes the superseding row. That is Copilot in an open document, such as Word. Microsoft's export lists no file for a Copilot Chat prompt, so a Chat prompt's row first appears with the audit run, with that run's decision as its only one (AURO-76).

### Scene 5: proving it

![Scene 5: the decision list and the evidence pack](images/flow-scene5-evidence.svg)

The list is a select on the log that shows the last row of each chain. A pack is a row plus a job. Evidence reads the period through the API, writes the files to object storage, and the row closes with the storage key and hash.

## What is not here

- **The engine's working set.** Cedar's compiled policies and entities live in each Authorizer's memory (ADR-029), rebuilt from `registry` at apply.
- **Langfuse.** Traces live in Langfuse's own database and are linked by `trace_id`.
- **Object storage.** Evidence files, access review snapshots and the nightly log archive. Only their keys and hashes are in Postgres.
- **The policy YAML and its tests.** They live in the client's repo. The registry holds the result of applying them, not the files.
- **Issuer and gateway configuration.** Files shipped with the deployment.
- **Spend tracking, retention rules and drift findings.** No ticket or no decision yet. `usage` on the decision row keeps the door open for spend.

## Open points

- **The projection into Cedar.** ADR-029 chose the engine. How `registry` becomes Cedar policies and entities is left to the planned ADR on writing policies in YAML.
- **The Connect join.** In a rehearsal on the test tenant, on 15 Nov, the export's session and message ids lined up with the audit's on every row (AURO-76). On the demo tenant, on 16 Dec, they lined up on both Word rows, the only ones that the export and the audit both gave (AURO-124). Microsoft still doesn't promise it, so the match by person and time stays as the fallback.
- **A Chat prompt beside a Word prompt.** With no export row of its own, a Chat prompt's audit record can match a Word prompt's provisional row by person and time, when the two are within two minutes. Both rows are then `user_time`, and never shown as confirmed. But the console shows the latest row of a chain, so a Word prompt's flag can show as the Chat prompt's allow. Left as it is for Demo 1, with its own ticket before the pilot (AURO-76).
- **Hook fixtures** captured in Sprint 0 settle what goes into `refs` and `findings` for hook rows.
- **Behaviour when Auro is down** (planned ADR) settles when `failure` is true and what `reason` says.
- **Group membership for observed events** relies on the last sign-in or a directory sync. Whether Connect should sync memberships is a Sprint 1 question.
- **Scene 1's rule.** The flag on a labelled file needs the Privacy Act starter to hold a rule about a vendor agent reading `pii` data sources, and needs the SharePoint site declared as a `data_source`. Otherwise `resource_id` is null and the rule has nothing to bind to.

## Next steps

1. AURO-67, done: the bootstrap and migrations from `contract.sql` in `internal/db`, and the SQL Northwind seed in `demo/northwind/seed.sql` until `auro apply` exists.
2. sqlc queries per owning package: `internal/registry`, `internal/decisionlog`, `internal/approvals`, `internal/jobs`.
3. TypeSpec models for the API shaped on these tables, with the Connect endpoints first.
4. An ADR recording principles 1 to 10 and the three calls this revision made: the Authorizer inserts observed principals, one engine evaluates observations, and usage lives in Langfuse.
