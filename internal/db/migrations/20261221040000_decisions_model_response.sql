-- +goose Up
-- AURO-336: what a provider's response said about the model behind an allowed
-- gateway call. The gateway reports it after the response, so it can't go on
-- the decision's own row, which is written before the call goes on and is
-- never updated. One row per decision, ids only (ADR-022). The decisions
-- schema's default privileges give auro_authorizer insert and select, and
-- auro_registry select.
--
-- decision_id is no foreign key: nothing may reference the log (AURO-67), and
-- a month of it must stay droppable. The Authorizer's insert checks the
-- decision instead.
CREATE TABLE decisions.model_response (
  decision_id     uuid PRIMARY KEY,
  decision_at     timestamptz NOT NULL,                        -- the decision's at: half its key, and the read's order
  model_id        uuid NOT NULL REFERENCES registry.resource,  -- the model the call was sent to
  requested_model text CHECK (length(requested_model) <= 256),
  resolved_model  text CHECK (length(resolved_model) <= 256),  -- null when the response named none
  at              timestamptz NOT NULL DEFAULT now()           -- when the report arrived
);

-- Each model key's latest decision with a resolved model reads one index
-- entry per key, in the read's own order: by decision, never by arrival.
CREATE INDEX model_response_latest
  ON decisions.model_response (model_id, decision_at DESC, decision_id DESC)
  WHERE resolved_model IS NOT NULL;

-- As on decisions.decision: grants already stop the service roles, and this
-- stops a mistake in a migration, the owner's included. refuse_rewrite()
-- names decisions.decision in its message, so this table has its own.
-- +goose StatementBegin
CREATE FUNCTION decisions.refuse_model_response_rewrite() RETURNS trigger
  LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'decisions.model_response is append-only: % refused', TG_OP
    USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd
CREATE TRIGGER refuse_rewrite BEFORE UPDATE OR DELETE ON decisions.model_response
  FOR EACH ROW EXECUTE FUNCTION decisions.refuse_model_response_rewrite();
CREATE TRIGGER refuse_truncate BEFORE TRUNCATE ON decisions.model_response
  FOR EACH STATEMENT EXECUTE FUNCTION decisions.refuse_model_response_rewrite();

-- +goose Down
DROP TABLE decisions.model_response;
DROP FUNCTION decisions.refuse_model_response_rewrite();
