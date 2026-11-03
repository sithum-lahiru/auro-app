-- The contract of AURO-67: the exact database this change builds, in order.
-- docs/data-model.md explains it; where the two disagree, this file is right.
-- Each "-- file:" line starts a file. Everything after "bootstrap" is a goose
-- migration, and its Down reverses it. Bootstrap has no Down: it stays.

-- file: internal/db/bootstrap.sql
-- Run once per database by an admin, before any migration. It is idempotent,
-- holds no password, and creates no login: login users are the environment's.
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'auro_migrate') THEN
    CREATE ROLE auro_migrate NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'auro_registry') THEN
    CREATE ROLE auro_registry NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'auro_authorizer') THEN
    CREATE ROLE auro_authorizer NOLOGIN;
  END IF;
  EXECUTE format('GRANT CREATE ON DATABASE %I TO auro_migrate', current_database());
END
$$;
-- Goose's version table lives here, because Postgres 15 closed `public`.
CREATE SCHEMA IF NOT EXISTS goose AUTHORIZATION auro_migrate;

-- file: migration 1, schemas
CREATE SCHEMA vocab;
CREATE SCHEMA registry;
CREATE SCHEMA jobs;
CREATE SCHEMA approvals;
CREATE SCHEMA connect;
CREATE SCHEMA decisions;
CREATE SCHEMA auth;
CREATE SCHEMA evidence;

-- file: migration 2, grants
-- Default privileges cover what is uniform across a schema. The per-table
-- exceptions are granted with their table, in migrations 4, 6 and 8.
GRANT USAGE ON SCHEMA vocab, registry, jobs, approvals, connect, decisions, auth, evidence TO auro_registry;
GRANT USAGE ON SCHEMA vocab, registry, approvals, decisions TO auro_authorizer;

ALTER DEFAULT PRIVILEGES IN SCHEMA registry GRANT SELECT, INSERT, UPDATE ON TABLES TO auro_registry;
ALTER DEFAULT PRIVILEGES IN SCHEMA registry GRANT SELECT ON TABLES TO auro_authorizer;
ALTER DEFAULT PRIVILEGES IN SCHEMA jobs GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO auro_registry;
ALTER DEFAULT PRIVILEGES IN SCHEMA approvals GRANT SELECT, INSERT, UPDATE ON TABLES TO auro_registry;
ALTER DEFAULT PRIVILEGES IN SCHEMA connect GRANT SELECT, INSERT, UPDATE ON TABLES TO auro_registry;
ALTER DEFAULT PRIVILEGES IN SCHEMA decisions GRANT SELECT ON TABLES TO auro_registry;
ALTER DEFAULT PRIVILEGES IN SCHEMA decisions GRANT SELECT, INSERT ON TABLES TO auro_authorizer;
ALTER DEFAULT PRIVILEGES IN SCHEMA decisions GRANT USAGE ON SEQUENCES TO auro_authorizer;
ALTER DEFAULT PRIVILEGES IN SCHEMA auth GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO auro_registry;
ALTER DEFAULT PRIVILEGES IN SCHEMA evidence GRANT SELECT, INSERT, UPDATE ON TABLES TO auro_registry;

-- file: migration 3, vocab
CREATE TYPE vocab.principal_type AS ENUM ('person', 'app', 'agent', 'vendor_agent');
CREATE TYPE vocab.resource_type AS ENUM ('model', 'data_source', 'tool', 'system');
CREATE TYPE vocab.action AS ENUM ('invoke', 'read', 'write', 'call', 'export');
CREATE TYPE vocab.data_class AS ENUM ('phi', 'pii', 'pci', 'internal', 'public');
CREATE TYPE vocab.effect AS ENUM ('allow', 'deny', 'require_approval', 'route', 'redact');
CREATE TYPE vocab.result AS ENUM ('allow', 'deny', 'pending');
CREATE TYPE vocab.entry_point AS ENUM ('gateway', 'hook', 'connect');
CREATE TYPE vocab.identification AS ENUM ('signed', 'asserted', 'observed');
CREATE TYPE vocab.object_source AS ENUM ('declared', 'observed', 'seeded');

-- file: migration 4, registry
CREATE TABLE registry.apply (
  id            uuid PRIMARY KEY,
  ref           text,
  commit_sha    text NOT NULL,
  repo          text,
  applied_by_id uuid,
  started_at    timestamptz NOT NULL,
  finished_at   timestamptz,
  status        text NOT NULL CHECK (status IN ('running', 'applied', 'failed')),
  summary       jsonb,
  error         text
);

CREATE TABLE registry.principal (
  id            uuid PRIMARY KEY,
  type          vocab.principal_type NOT NULL,
  key           text UNIQUE,
  display_name  text,
  source        vocab.object_source NOT NULL,
  status        text NOT NULL CHECK (status IN ('active', 'retired')),
  owner_id      uuid REFERENCES registry.principal,
  attributes    jsonb NOT NULL DEFAULT '{}',
  first_seen_at timestamptz,
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz,
  CHECK (source <> 'declared' OR key IS NOT NULL)
);

ALTER TABLE registry.apply
  ADD FOREIGN KEY (applied_by_id) REFERENCES registry.principal;

CREATE TABLE registry.principal_identity (
  id           uuid PRIMARY KEY,
  principal_id uuid NOT NULL REFERENCES registry.principal,
  issuer       text NOT NULL,
  subject      text NOT NULL,
  kind         text NOT NULL CHECK (kind IN ('oidc', 'vendor')),
  source       vocab.object_source NOT NULL,
  created_at   timestamptz NOT NULL,
  last_seen_at timestamptz,
  UNIQUE (issuer, subject)
);

CREATE TABLE registry."group" (
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE,
  display_name  text,
  source        vocab.object_source NOT NULL,
  status        text NOT NULL CHECK (status IN ('active', 'retired')),
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz
);

CREATE TABLE registry.group_mapping (
  group_id    uuid REFERENCES registry."group",
  issuer      text,
  claim_value text,
  PRIMARY KEY (group_id, issuer, claim_value)
);

-- One row per source and issuer: apply replaces declared rows, sign-in replaces
-- the observed rows of its issuer, and neither touches the other's. The issuer is
-- on the row so a sign-in still finds a row whose mapping has since been removed.
-- It is '' on rows no issuer asserted. A member is anyone with a row.
CREATE TABLE registry.group_member (
  group_id     uuid REFERENCES registry."group",
  principal_id uuid REFERENCES registry.principal,
  source       vocab.object_source NOT NULL,
  issuer       text NOT NULL DEFAULT '',
  seen_at      timestamptz NOT NULL,
  PRIMARY KEY (group_id, principal_id, source, issuer)
);

CREATE TABLE registry.resource (
  id            uuid PRIMARY KEY,
  type          vocab.resource_type NOT NULL,
  key           text UNIQUE,
  display_name  text,
  source        vocab.object_source NOT NULL,
  status        text NOT NULL CHECK (status IN ('active', 'retired')),
  system_id     uuid REFERENCES registry.resource,
  data_classes  vocab.data_class[] NOT NULL DEFAULT '{}',
  residency     text,
  coverage      text[],
  owner_id      uuid REFERENCES registry.principal,
  attributes    jsonb NOT NULL DEFAULT '{}',
  first_seen_at timestamptz,
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz,
  CHECK (source <> 'declared' OR key IS NOT NULL)
);

CREATE TABLE registry.model (
  resource_id     uuid PRIMARY KEY REFERENCES registry.resource,
  family          text NOT NULL,
  provider        text NOT NULL,
  version         text,
  artifact_hash   text,
  kind            text CHECK (kind IN ('frontier_api', 'open_source')),
  deployment_kind text,
  region          text,
  endpoint        text
);

CREATE TABLE registry.tool (
  resource_id uuid PRIMARY KEY REFERENCES registry.resource,
  connector   text NOT NULL,
  tool_name   text NOT NULL,
  UNIQUE (connector, tool_name)
);

CREATE TABLE registry.model_approval (
  id                   uuid PRIMARY KEY,
  resource_id          uuid NOT NULL REFERENCES registry.resource,
  status               text NOT NULL CHECK (status IN ('proposed', 'approved', 'deprecated', 'retired')),
  allowed_data_classes vocab.data_class[] NOT NULL,
  conditions           jsonb NOT NULL DEFAULT '{}',
  licence_source       text,
  eval_ref             text,
  owner_id             uuid REFERENCES registry.principal,
  review_by            date,
  apply_id             uuid REFERENCES registry.apply,
  effective_from       timestamptz NOT NULL,
  effective_to         timestamptz
);
CREATE UNIQUE INDEX model_approval_current ON registry.model_approval (resource_id) WHERE effective_to IS NULL;

CREATE TABLE registry.label (
  id            uuid PRIMARY KEY,
  vendor        text NOT NULL,
  account_ref   text NOT NULL,
  external_id   text NOT NULL,
  name          text,
  priority      int,
  parent_id     uuid REFERENCES registry.label,
  attributes    jsonb NOT NULL DEFAULT '{}',
  first_seen_at timestamptz,
  last_seen_at  timestamptz,
  retired_at    timestamptz,
  UNIQUE (vendor, account_ref, external_id)
);

CREATE TABLE registry.label_mapping (
  id            uuid PRIMARY KEY,
  vendor        text NOT NULL,
  account_ref   text NOT NULL,
  external_id   text NOT NULL,
  data_class    vocab.data_class NOT NULL,
  last_apply_id uuid REFERENCES registry.apply,
  UNIQUE (vendor, account_ref, external_id)
);

CREATE TABLE registry.rule (
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE,
  origin        text NOT NULL CHECK (origin IN ('auro_default', 'custom')),
  action        vocab.action,
  effect        vocab.effect,
  condition     text,
  description   text,
  content_hash  text NOT NULL,
  status        text NOT NULL CHECK (status IN ('active', 'retired')),
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz
);

CREATE TABLE registry.policy (
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE,
  name          text,
  origin        text NOT NULL CHECK (origin IN ('auro_default', 'custom')),
  base_version  text,
  version       text,
  maps_to       text[],
  status        text NOT NULL CHECK (status IN ('active', 'not_applied', 'retired')),
  content_hash  text NOT NULL,
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz
);

CREATE TABLE registry.policy_rule (
  policy_id uuid REFERENCES registry.policy,
  rule_id   uuid REFERENCES registry.rule,
  position  int,
  PRIMARY KEY (policy_id, rule_id)
);

CREATE TABLE registry.policy_scope (
  id           uuid PRIMARY KEY,
  policy_id    uuid NOT NULL REFERENCES registry.policy,
  target_kind  text NOT NULL CHECK (target_kind IN ('group', 'principal', 'resource', 'data_class', 'principal_type')),
  target_id    uuid,
  target_value text
);

-- Apply and sign-in replace these rows, so the registry role may delete them.
-- Everything else in this schema is retired, never deleted.
GRANT DELETE ON registry.group_mapping, registry.group_member, registry.label_mapping,
  registry.policy_rule, registry.policy_scope TO auro_registry;

-- Row-level security keeps the rule that only apply writes declared rows. The
-- Authorizer may add the actor a decision needs, but only as observed, with no
-- key, and an identity only on an observed principal, so it can't give a declared
-- principal a new way in. A role with no policy sees no rows, so each reader needs
-- one. The owner bypasses all of this, which is how migrations and the seed write.
GRANT INSERT ON registry.principal, registry.principal_identity TO auro_authorizer;

ALTER TABLE registry.principal ENABLE ROW LEVEL SECURITY;
CREATE POLICY registry_all ON registry.principal TO auro_registry USING (true) WITH CHECK (true);
CREATE POLICY authorizer_read ON registry.principal FOR SELECT TO auro_authorizer USING (true);
CREATE POLICY authorizer_insert_observed ON registry.principal FOR INSERT TO auro_authorizer
  WITH CHECK (source = 'observed' AND key IS NULL);

ALTER TABLE registry.principal_identity ENABLE ROW LEVEL SECURITY;
CREATE POLICY registry_all ON registry.principal_identity TO auro_registry USING (true) WITH CHECK (true);
CREATE POLICY authorizer_read ON registry.principal_identity FOR SELECT TO auro_authorizer USING (true);
CREATE POLICY authorizer_insert_observed ON registry.principal_identity FOR INSERT TO auro_authorizer
  WITH CHECK (
    source = 'observed'
    AND EXISTS (SELECT FROM registry.principal p WHERE p.id = principal_id AND p.source = 'observed')
  );

-- file: migration 5, jobs
CREATE TABLE jobs.job (
  id              uuid PRIMARY KEY,
  kind            text NOT NULL,
  payload         jsonb NOT NULL DEFAULT '{}',
  idempotency_key text UNIQUE,
  run_at          timestamptz NOT NULL DEFAULT now(),
  status          text NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'dead')),
  attempts        int NOT NULL DEFAULT 0,
  max_attempts    int NOT NULL DEFAULT 5,
  locked_by       text,
  locked_until    timestamptz,
  last_error      text,
  created_at      timestamptz NOT NULL,
  started_at      timestamptz,
  finished_at     timestamptz
);
CREATE INDEX job_status_run_at ON jobs.job (status, run_at);

-- file: migration 6, approvals
CREATE TABLE approvals.approval (
  id                  uuid PRIMARY KEY,
  status              text NOT NULL CHECK (status IN ('pending', 'approved', 'denied', 'expired', 'cancelled')),
  requested_at        timestamptz NOT NULL,
  expires_at          timestamptz NOT NULL,
  decided_at          timestamptz,
  decided_by_id       uuid REFERENCES registry.principal,
  note                text,
  actor_id            uuid NOT NULL REFERENCES registry.principal,
  on_behalf_of_id     uuid REFERENCES registry.principal,
  action              vocab.action NOT NULL,
  resource_id         uuid REFERENCES registry.resource,
  rule_id             uuid REFERENCES registry.rule,
  policy_id           uuid REFERENCES registry.policy,
  apply_id            uuid REFERENCES registry.apply,
  context             jsonb NOT NULL DEFAULT '{}',
  pending_decision_id uuid,
  created_at          timestamptz NOT NULL,
  updated_at          timestamptz NOT NULL
);

CREATE TABLE approvals.approver (
  approval_id  uuid REFERENCES approvals.approval,
  principal_id uuid REFERENCES registry.principal,
  added_at     timestamptz NOT NULL,
  PRIMARY KEY (approval_id, principal_id)
);

CREATE TABLE approvals.token (
  id                  uuid PRIMARY KEY,
  approval_id         uuid NOT NULL REFERENCES approvals.approval,
  token_hash          bytea NOT NULL UNIQUE,
  issued_at           timestamptz NOT NULL,
  expires_at          timestamptz NOT NULL,
  used_at             timestamptz,
  used_by_decision_id uuid
);
CREATE UNIQUE INDEX token_live ON approvals.token (approval_id) WHERE used_at IS NULL;

-- A token works once. The Authorizer can write `used_at`, so without this it could
-- also clear it. Once a token is used, nothing changes that row.
CREATE FUNCTION approvals.refuse_token_reuse() RETURNS trigger
  LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'approvals.token % is already used', OLD.id
    USING ERRCODE = 'restrict_violation';
END
$$;
CREATE TRIGGER refuse_reuse BEFORE UPDATE ON approvals.token
  FOR EACH ROW WHEN (OLD.used_at IS NOT NULL) EXECUTE FUNCTION approvals.refuse_token_reuse();

CREATE TABLE approvals.notification (
  id           uuid PRIMARY KEY,
  approval_id  uuid NOT NULL REFERENCES approvals.approval,
  approver_id  uuid NOT NULL REFERENCES registry.principal,
  channel      text NOT NULL,
  refs         jsonb NOT NULL DEFAULT '{}',
  sent_at      timestamptz,
  delivered_at timestamptz,
  responded_at timestamptz,
  response     jsonb,
  created_at   timestamptz NOT NULL
);

GRANT DELETE ON approvals.token TO auro_registry;
GRANT SELECT ON approvals.approval, approvals.token TO auro_authorizer;
GRANT UPDATE (used_at, used_by_decision_id) ON approvals.token TO auro_authorizer;

-- file: migration 7, connect
CREATE TABLE connect.source (
  id                uuid PRIMARY KEY,
  vendor            text NOT NULL,
  kind              text NOT NULL CHECK (kind IN ('interaction_export', 'audit', 'labels', 'inventory')),
  account_ref       text NOT NULL,
  enabled           boolean NOT NULL DEFAULT true,
  schedule          text,
  cursor            text,
  cursor_updated_at timestamptz,
  config            jsonb NOT NULL DEFAULT '{}',
  created_at        timestamptz NOT NULL,
  updated_at        timestamptz NOT NULL,
  UNIQUE (vendor, kind, account_ref)
);

CREATE TABLE connect.sync_run (
  id                uuid PRIMARY KEY,
  source_id         uuid NOT NULL REFERENCES connect.source,
  job_id            uuid REFERENCES jobs.job ON DELETE SET NULL,
  started_at        timestamptz NOT NULL,
  finished_at       timestamptz,
  status            text NOT NULL CHECK (status IN ('running', 'succeeded', 'failed')),
  cursor_before     text,
  cursor_after      text,
  records_read      int,
  records_written   int,
  decisions_written int,
  error             text
);

CREATE TABLE connect.interaction (
  id                      uuid PRIMARY KEY,
  vendor                  text NOT NULL,
  account_ref             text NOT NULL,
  thread_ref              text NOT NULL,
  message_ref             text NOT NULL,
  agent_id                uuid REFERENCES registry.principal,
  person_id               uuid REFERENCES registry.principal,
  occurred_at             timestamptz,
  status                  text NOT NULL CHECK (status IN ('provisional', 'confirmed', 'unmatched', 'unverified')),
  match_method            text CHECK (match_method IN ('ids', 'user_time', 'none')),
  items                   jsonb NOT NULL DEFAULT '[]',
  provisional_decision_id uuid,
  confirmed_decision_id   uuid,
  first_seen_at           timestamptz NOT NULL,
  confirmed_at            timestamptz,
  updated_at              timestamptz NOT NULL,
  UNIQUE (vendor, account_ref, thread_ref, message_ref)
);

-- file: migration 8, decisions
CREATE SEQUENCE decisions.decision_seq;

CREATE TABLE decisions.decision (
  id                uuid NOT NULL,
  seq               bigint NOT NULL,
  at                timestamptz NOT NULL,
  entry_point       vocab.entry_point NOT NULL,
  kind              text NOT NULL CHECK (kind IN ('decision', 'observation')),
  actor_id          uuid NOT NULL REFERENCES registry.principal,
  on_behalf_of_id   uuid REFERENCES registry.principal,
  identification    vocab.identification NOT NULL,
  action            vocab.action NOT NULL,
  resource_id       uuid REFERENCES registry.resource,
  routed_to_id      uuid REFERENCES registry.resource,
  data_classes      vocab.data_class[] NOT NULL DEFAULT '{}',
  result            vocab.result NOT NULL,
  reason            text NOT NULL,
  reason_code       text,
  winning_rule_id   uuid REFERENCES registry.rule,
  winning_policy_id uuid REFERENCES registry.policy,
  matched           jsonb NOT NULL DEFAULT '[]',
  apply_id          uuid REFERENCES registry.apply,
  failure           boolean NOT NULL DEFAULT false,
  approval_id       uuid REFERENCES approvals.approval,
  supersedes_id     uuid,
  interaction_id    uuid REFERENCES connect.interaction,
  trace_id          text,
  refs              jsonb NOT NULL DEFAULT '{}',
  findings          jsonb NOT NULL DEFAULT '{}',
  usage             jsonb,
  latency_ms        int,
  prev_hash         bytea,
  hash              bytea,
  PRIMARY KEY (at, id)
) PARTITION BY RANGE (at);

CREATE TABLE decisions.decision_2026_11 PARTITION OF decisions.decision FOR VALUES FROM ('2026-11-01 00:00:00+00') TO ('2026-12-01 00:00:00+00');
CREATE TABLE decisions.decision_2026_12 PARTITION OF decisions.decision FOR VALUES FROM ('2026-12-01 00:00:00+00') TO ('2027-01-01 00:00:00+00');
CREATE TABLE decisions.decision_2027_01 PARTITION OF decisions.decision FOR VALUES FROM ('2027-01-01 00:00:00+00') TO ('2027-02-01 00:00:00+00');
CREATE TABLE decisions.decision_default PARTITION OF decisions.decision DEFAULT;

-- The primary key starts with `at`, so looking a row up by id needs its own index.
CREATE INDEX decision_id ON decisions.decision (id);
CREATE INDEX decision_at ON decisions.decision (at DESC);
CREATE INDEX decision_actor ON decisions.decision (actor_id, at);
CREATE INDEX decision_resource ON decisions.decision (resource_id, at);
CREATE INDEX decision_result ON decisions.decision (result, at);
CREATE INDEX decision_approval ON decisions.decision (approval_id);
CREATE INDEX decision_interaction ON decisions.decision (interaction_id);
CREATE INDEX decision_supersedes ON decisions.decision (supersedes_id);
CREATE INDEX decision_matched ON decisions.decision USING gin (matched);

-- Grants already stop the service roles. This stops a mistake in a migration.
-- Dropping a month stays possible on purpose, so TRUNCATE is refused on the
-- parent only, and a month is archived and dropped as one deliberate act.
CREATE FUNCTION decisions.refuse_rewrite() RETURNS trigger
  LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'decisions.decision is append-only: % refused', TG_OP
    USING ERRCODE = 'restrict_violation';
END
$$;
CREATE TRIGGER refuse_rewrite BEFORE UPDATE OR DELETE ON decisions.decision
  FOR EACH ROW EXECUTE FUNCTION decisions.refuse_rewrite();
CREATE TRIGGER refuse_truncate BEFORE TRUNCATE ON decisions.decision
  FOR EACH STATEMENT EXECUTE FUNCTION decisions.refuse_rewrite();

-- Only the parent's owner may add a partition, and the registry binary is not
-- it. This is the one piece of migrate-owned code a service role may run. Each
-- month is created beside the log and attached, because ATTACH lets inserts carry
-- on where CREATE ... PARTITION OF would stop them. A month that can't be added is
-- reported as blocked and the others still go ahead: its rows may already be in
-- the default partition, the log may be too busy to lock within two seconds, or
-- something else may hold its name or range. A second run at the same time
-- returns no rows, and the next run tries again.
CREATE FUNCTION decisions.ensure_partitions(months_ahead int)
  RETURNS TABLE (month date, state text)
  LANGUAGE plpgsql
  SECURITY DEFINER
  SET search_path = pg_catalog, pg_temp
  SET lock_timeout = '2s'
AS $$
DECLARE
  first_month date := date_trunc('month', now() AT TIME ZONE 'UTC')::date;
  this_month  date;
  next_month  date;
  part        text;
BEGIN
  IF months_ahead IS NULL OR months_ahead NOT BETWEEN 0 AND 24 THEN
    RAISE EXCEPTION 'months_ahead must be between 0 and 24, got %', months_ahead;
  END IF;
  IF NOT pg_try_advisory_xact_lock(hashtext('decisions.ensure_partitions')) THEN
    RETURN;
  END IF;
  FOR i IN 0..months_ahead LOOP
    this_month := first_month + make_interval(months => i);
    next_month := this_month + interval '1 month';
    part := 'decision_' || to_char(this_month, 'YYYY_MM');
    month := this_month;
    IF EXISTS (
      SELECT FROM pg_inherits
      WHERE inhparent = 'decisions.decision'::regclass
        AND inhrelid = to_regclass('decisions.' || part)
    ) THEN
      state := 'exists';
    ELSE
      BEGIN
        EXECUTE format('CREATE TABLE decisions.%I (LIKE decisions.decision INCLUDING ALL)', part);
        EXECUTE format(
          'ALTER TABLE decisions.decision ATTACH PARTITION decisions.%I FOR VALUES FROM (%L) TO (%L)',
          part, this_month::text || ' 00:00:00+00', next_month::text || ' 00:00:00+00');
        state := 'created';
      EXCEPTION
        WHEN check_violation OR lock_not_available OR deadlock_detected
          OR duplicate_table OR invalid_object_definition THEN
          state := 'blocked';
      END;
    END IF;
    RETURN NEXT;
  END LOOP;
END
$$;
REVOKE ALL ON FUNCTION decisions.ensure_partitions(int) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION decisions.ensure_partitions(int) TO auro_registry;

-- The named months above are fixed dates, so a deployment migrated later still
-- starts with this month and the next three.
SELECT decisions.ensure_partitions(3);

-- file: migration 9, auth
CREATE TABLE auth.session (
  id           bytea PRIMARY KEY,
  principal_id uuid NOT NULL REFERENCES registry.principal,
  identity_id  uuid NOT NULL REFERENCES registry.principal_identity,
  roles        text[] NOT NULL DEFAULT '{}',
  created_at   timestamptz NOT NULL,
  expires_at   timestamptz NOT NULL,
  last_seen_at timestamptz,
  data         jsonb NOT NULL DEFAULT '{}'
);

-- file: migration 10, evidence
CREATE TABLE evidence.pack (
  id              uuid PRIMARY KEY,
  pack_key        text NOT NULL,
  period_start    date NOT NULL,
  period_end      date NOT NULL,
  requested_by_id uuid REFERENCES registry.principal,
  apply_id        uuid REFERENCES registry.apply,
  job_id          uuid REFERENCES jobs.job ON DELETE SET NULL,
  status          text NOT NULL CHECK (status IN ('queued', 'generating', 'ready', 'failed')),
  storage_key     text,
  sha256          bytea,
  manifest        jsonb NOT NULL DEFAULT '{}',
  created_at      timestamptz NOT NULL,
  finished_at     timestamptz
);

CREATE TABLE evidence.access_review (
  id            uuid PRIMARY KEY,
  period_start  date NOT NULL,
  period_end    date NOT NULL,
  status        text NOT NULL CHECK (status IN ('open', 'signed_off')),
  reviewer_id   uuid REFERENCES registry.principal,
  signed_off_at timestamptz,
  snapshot_key  text,
  pack_id       uuid REFERENCES evidence.pack,
  created_at    timestamptz NOT NULL
);
