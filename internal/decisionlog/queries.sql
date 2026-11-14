-- The decision log's writes (ADR-021). The lookup reads registry tables as one
-- read across areas; nothing here writes outside decisions (ADR-028), and the
-- actor and the person come from registry.ObservePrincipal.

-- name: IDsByKey :many
-- Every id a row names by key, in one read: each resource with its type, a
-- tool by connector and name, and each rule and policy. A key the registry
-- holds no row for returns nothing.
SELECT r.type::text AS kind, r.key::text AS key, r.id
FROM registry.resource r
WHERE r.key = ANY(@resource_keys::text[])
UNION ALL
SELECT 'connector_tool', t.tool_name, t.resource_id
FROM registry.tool t
WHERE t.connector = @connector::text AND t.tool_name = @tool_name::text
UNION ALL
SELECT 'rule', ru.key, ru.id
FROM registry.rule ru
WHERE ru.key = ANY(@rule_keys::text[])
UNION ALL
SELECT 'policy', p.key, p.id
FROM registry.policy p
WHERE p.key = ANY(@policy_keys::text[]);

-- name: InsertDecision :exec
-- One row. usage, prev_hash and hash stay null: no caller knows usage when
-- the row is written, and the hash chain arrives with V-001. The vocabulary
-- columns are cast from text, so the caller passes plain strings. They use
-- CAST, because sqlc cannot rewrite a parameter followed by two :: casts.
INSERT INTO decisions.decision (
  id, seq, at, entry_point, kind, actor_id, on_behalf_of_id, identification,
  action, resource_id, routed_to_id, data_classes, result, reason, reason_code,
  winning_rule_id, winning_policy_id, matched, apply_id, failure, approval_id,
  supersedes_id, interaction_id, trace_id, refs, findings, latency_ms
) VALUES (
  @id, nextval('decisions.decision_seq'), @at,
  CAST(@entry_point::text AS vocab.entry_point), @kind, @actor_id,
  sqlc.narg('on_behalf_of_id'), CAST(@identification::text AS vocab.identification),
  CAST(@action::text AS vocab.action), sqlc.narg('resource_id'),
  sqlc.narg('routed_to_id'), CAST(@data_classes::text[] AS vocab.data_class[]),
  CAST(@result::text AS vocab.result), @reason, sqlc.narg('reason_code'),
  sqlc.narg('winning_rule_id'), sqlc.narg('winning_policy_id'), @matched,
  sqlc.narg('apply_id'), false, sqlc.narg('approval_id'),
  sqlc.narg('supersedes_id'), sqlc.narg('interaction_id'),
  sqlc.narg('trace_id'), @refs, @findings, @latency_ms
);
