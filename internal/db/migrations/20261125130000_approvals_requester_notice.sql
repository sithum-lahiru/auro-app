-- +goose Up
-- AURO-163: one notice to the person an approval acted for, written when it's
-- decided. The approvals schema's default grants apply: auro_registry selects,
-- inserts and updates, and auro_authorizer can't read it.
CREATE TABLE approvals.requester_notice (
  id           uuid PRIMARY KEY,
  approval_id  uuid NOT NULL UNIQUE REFERENCES approvals.approval,
  person_id    uuid NOT NULL REFERENCES registry.principal,
  channel      text,
  refs         jsonb NOT NULL DEFAULT '{}',
  sent_at      timestamptz,
  delivered_at timestamptz,
  created_at   timestamptz NOT NULL
);

CREATE INDEX requester_notice_unsent ON approvals.requester_notice (created_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE approvals.requester_notice;
