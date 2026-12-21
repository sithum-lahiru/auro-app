-- The decision log, read for the console (ADR-028). `make generate` turns these
-- into internal/queries, which nothing outside this area can import. The three
-- queries that return summaries select the same columns, so their rows convert to
-- a ListDecisions row. They read only the registry columns a reference needs:
-- ids, types, names, keys, descriptions and versions (AURO-64's design.md).

-- name: ListDecisions :many
-- The latest row of each correction chain in [from, to), newest first. The window
-- comes first, so Postgres prunes partitions. A nil filter matches every row.
-- paged is false on the first page, and the after values are then ignored.
SELECT d.id, d.at, d.entry_point::text AS entry_point, d.kind, d.action::text AS action,
       d.data_classes::text[] AS data_classes, d.result::text AS result, d.reason, d.approval_id,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, rule.key AS rule_key, rule.description AS rule_description,
       pol.id AS policy_id, pol.key AS policy_key, pol.name AS policy_name, pol.version AS policy_version
FROM decisions.decision d
JOIN registry.principal actor ON actor.id = d.actor_id
LEFT JOIN registry.principal obo ON obo.id = d.on_behalf_of_id
LEFT JOIN registry.resource res ON res.id = d.resource_id
LEFT JOIN registry.rule rule ON rule.id = d.winning_rule_id
LEFT JOIN registry.policy pol ON pol.id = d.winning_policy_id
WHERE d.at >= @from_at AND d.at < @to_at
  AND (sqlc.narg(entry_point)::text IS NULL OR d.entry_point = sqlc.narg(entry_point)::text::vocab.entry_point)
  AND (sqlc.narg(result)::text IS NULL OR d.result = sqlc.narg(result)::text::vocab.result)
  AND (sqlc.narg(kind)::text IS NULL OR d.kind = sqlc.narg(kind)::text)
  AND (NOT @paged::boolean OR (d.at, d.id) < (@after_at::timestamptz, @after_id::uuid))
  AND NOT EXISTS (SELECT 1 FROM decisions.decision s WHERE s.supersedes_id = d.id)
ORDER BY d.at DESC, d.id DESC
LIMIT @row_limit;

-- name: CountDecisions :one
-- The console's decision counts over [from, to) (AURO-162), counting the latest row
-- of each correction chain, as ListDecisions does, with none of its filters. The
-- window comes first, so Postgres prunes partitions.
SELECT count(*)::int AS all_rows,
       count(*) FILTER (WHERE d.kind = 'decision' AND d.result = 'deny')::int AS blocked,
       count(*) FILTER (WHERE d.kind = 'decision' AND d.routed_to_id IS NOT NULL)::int AS rerouted,
       count(*) FILTER (WHERE d.kind = 'observation' AND d.result = 'deny')::int AS flagged,
       count(*) FILTER (WHERE d.kind = 'decision' AND d.result = 'pending')::int AS pending
FROM decisions.decision d
WHERE d.at >= @from_at AND d.at < @to_at
  AND NOT EXISTS (SELECT 1 FROM decisions.decision s WHERE s.supersedes_id = d.id);

-- name: GetDecision :one
SELECT d.id, d.at, d.entry_point::text AS entry_point, d.kind, d.action::text AS action,
       d.data_classes::text[] AS data_classes, d.result::text AS result, d.reason, d.approval_id,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, rule.key AS rule_key, rule.description AS rule_description,
       pol.id AS policy_id, pol.key AS policy_key, pol.name AS policy_name, pol.version AS policy_version
FROM decisions.decision d
JOIN registry.principal actor ON actor.id = d.actor_id
LEFT JOIN registry.principal obo ON obo.id = d.on_behalf_of_id
LEFT JOIN registry.resource res ON res.id = d.resource_id
LEFT JOIN registry.rule rule ON rule.id = d.winning_rule_id
LEFT JOIN registry.policy pol ON pol.id = d.winning_policy_id
WHERE d.id = @id
ORDER BY d.at DESC
LIMIT 1;

-- name: GetDecisionDetail :one
-- What a detail adds to the summary, by the primary key GetDecision found.
SELECT d.identification::text AS identification, d.apply_id, d.latency_ms, d.failure, d.hash, d.prev_hash,
       d.supersedes_id, routed.id AS routed_to_id, coalesce(routed.type::text, '')::text AS routed_to_type,
       routed.display_name AS routed_to_name
FROM decisions.decision d
LEFT JOIN registry.resource routed ON routed.id = d.routed_to_id
WHERE d.at = @at AND d.id = @id;

-- name: DecisionHistory :many
-- The rows before one, oldest first: up to 20 steps back along supersedes_id from
-- the row it supersedes, and the earlier rows that carry its approval_id. A nil
-- supersedes_id or approval_id adds nothing.
WITH RECURSIVE chain AS (
  SELECT c.id, c.at, c.supersedes_id, 1 AS depth
  FROM decisions.decision c
  WHERE c.id = sqlc.narg(supersedes_id)::uuid
  UNION ALL
  SELECT c.id, c.at, c.supersedes_id, chain.depth + 1
  FROM decisions.decision c
  JOIN chain ON c.id = chain.supersedes_id
  WHERE chain.depth < 20
), earlier AS (
  -- The keys first, each arm on its own index, then one join on the primary key.
  -- An OR of the two arms would read every row of every month. UNION keeps a row
  -- that is in both arms once.
  SELECT chain.at, chain.id FROM chain
  UNION
  SELECT e.at, e.id FROM decisions.decision e
  WHERE e.approval_id = sqlc.narg(approval_id)::uuid
    AND (e.at, e.id) < (@at::timestamptz, @id::uuid)
)
SELECT d.id, d.at, d.entry_point::text AS entry_point, d.kind, d.action::text AS action,
       d.data_classes::text[] AS data_classes, d.result::text AS result, d.reason, d.approval_id,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, rule.key AS rule_key, rule.description AS rule_description,
       pol.id AS policy_id, pol.key AS policy_key, pol.name AS policy_name, pol.version AS policy_version
FROM earlier
JOIN decisions.decision d ON d.at = earlier.at AND d.id = earlier.id
JOIN registry.principal actor ON actor.id = d.actor_id
LEFT JOIN registry.principal obo ON obo.id = d.on_behalf_of_id
LEFT JOIN registry.resource res ON res.id = d.resource_id
LEFT JOIN registry.rule rule ON rule.id = d.winning_rule_id
LEFT JOIN registry.policy pol ON pol.id = d.winning_policy_id
ORDER BY d.at, d.id;

-- name: LatestResolvedModels :many
-- For each model the gateway has reported on (AURO-336), the row of its latest
-- decision that names a resolved model. Latest by when the call was decided,
-- then by id, never by when its report arrived: reports arrive as calls end, a
-- batch at a time. Each model is one probe of model_response_latest, and a
-- model with no such row is left out.
SELECT m.key::text AS model_key, r.resolved_model::text AS resolved_model,
       r.requested_model, r.decision_id, r.decision_at
FROM registry.resource m
CROSS JOIN LATERAL (
  SELECT x.resolved_model, x.requested_model, x.decision_id, x.decision_at
  FROM decisions.model_response x
  WHERE x.model_id = m.id AND x.resolved_model IS NOT NULL
  ORDER BY x.decision_at DESC, x.decision_id DESC
  LIMIT 1
) r
WHERE m.type = 'model' AND m.key IS NOT NULL
ORDER BY m.key;

-- The writes (ADR-021). The lookup reads registry tables as one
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

-- name: InsertModelResponse :execrows
-- What the gateway reported about one call (AURO-336): one row, and only for a
-- decision the gateway's entry point allowed in the last day, which also keeps
-- the lookup to the newest partitions. The model is the one the call was sent
-- to, read from the decision and never from the report: the routed one when a
-- rule moved the call, otherwise the one asked for. A second report for the
-- same decision adds nothing, so 0 rows means the report wasn't kept.
INSERT INTO decisions.model_response (decision_id, decision_at, model_id, requested_model, resolved_model)
SELECT d.id, d.at, m.id,
       sqlc.narg('requested_model')::text, sqlc.narg('resolved_model')::text
FROM decisions.decision d
-- Tool calls are gateway decisions too (internal/toolaccess), so the join
-- keeps model_id to a model.
JOIN registry.resource m ON m.id = coalesce(d.routed_to_id, d.resource_id) AND m.type = 'model'
WHERE d.id = @decision_id
  AND d.at > now() - interval '1 day'
  AND d.entry_point = 'gateway' AND d.result = 'allow'
ON CONFLICT (decision_id) DO NOTHING;
