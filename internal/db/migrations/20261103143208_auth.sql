-- +goose Up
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

-- +goose Down
DROP TABLE auth.session;
