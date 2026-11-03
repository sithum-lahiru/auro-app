-- +goose Up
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
-- +goose StatementBegin
CREATE FUNCTION approvals.refuse_token_reuse() RETURNS trigger
  LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'approvals.token % is already used', OLD.id
    USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd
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

-- +goose Down
-- The index, trigger and grants go with their tables. The function goes after the
-- trigger that uses it.
DROP TABLE approvals.notification, approvals.token, approvals.approver, approvals.approval;
DROP FUNCTION approvals.refuse_token_reuse();
