-- +goose Up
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
-- +goose StatementBegin
CREATE FUNCTION decisions.refuse_rewrite() RETURNS trigger
  LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'decisions.decision is append-only: % refused', TG_OP
    USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd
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
-- +goose StatementBegin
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
-- +goose StatementEnd
REVOKE ALL ON FUNCTION decisions.ensure_partitions(int) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION decisions.ensure_partitions(int) TO auro_registry;

-- The named months above are fixed dates, so a deployment migrated later still
-- starts with this month and the next three.
SELECT decisions.ensure_partitions(3);

-- +goose Down
-- Dropping the log drops every month attached to it, including the ones
-- ensure_partitions made, with their indexes and triggers. A month detached by
-- hand is its own table by then, so it stays and the schemas Down fails loudly.
DROP TABLE decisions.decision;
DROP FUNCTION decisions.ensure_partitions(int), decisions.refuse_rewrite();
DROP SEQUENCE decisions.decision_seq;
