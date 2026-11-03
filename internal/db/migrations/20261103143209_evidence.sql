-- +goose Up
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

-- +goose Down
DROP TABLE evidence.access_review, evidence.pack;
