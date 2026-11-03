-- +goose Up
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

-- +goose Down
-- The index goes with its table.
DROP TABLE jobs.job;
