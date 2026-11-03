-- +goose Up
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

-- +goose Down
DROP TABLE connect.interaction, connect.sync_run, connect.source;
