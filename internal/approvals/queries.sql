-- The approvals inbox (ADR-028). `make generate` turns these into internal/queries,
-- which nothing outside this area can import. Both queries select the same
-- columns, so a GetApproval row converts to a ListApprovals row. They read only
-- the registry columns a reference needs: ids, types, names, keys, descriptions
-- and versions (AURO-64's design.md).

-- name: ListApprovals :many
-- Newest first. paged is false on the first page, and the after values are then
-- ignored.
SELECT a.id, a.status, a.requested_at, a.expires_at, a.decided_at, a.action::text AS action, a.pending_decision_id,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       decider.id AS decided_by_id, coalesce(decider.type::text, '')::text AS decided_by_type, decider.display_name AS decided_by_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, rule.key AS rule_key, rule.description AS rule_description,
       pol.id AS policy_id, pol.key AS policy_key, pol.name AS policy_name, pol.version AS policy_version
FROM approvals.approval a
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.principal obo ON obo.id = a.on_behalf_of_id
LEFT JOIN registry.principal decider ON decider.id = a.decided_by_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN registry.rule rule ON rule.id = a.rule_id
LEFT JOIN registry.policy pol ON pol.id = a.policy_id
WHERE a.status = @status AND (NOT @paged::boolean OR (a.requested_at, a.id) < (@after_at::timestamptz, @after_id::uuid))
ORDER BY a.requested_at DESC, a.id DESC
LIMIT @row_limit;

-- name: GetApproval :one
SELECT a.id, a.status, a.requested_at, a.expires_at, a.decided_at, a.action::text AS action, a.pending_decision_id,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       decider.id AS decided_by_id, coalesce(decider.type::text, '')::text AS decided_by_type, decider.display_name AS decided_by_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, rule.key AS rule_key, rule.description AS rule_description,
       pol.id AS policy_id, pol.key AS policy_key, pol.name AS policy_name, pol.version AS policy_version
FROM approvals.approval a
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.principal obo ON obo.id = a.on_behalf_of_id
LEFT JOIN registry.principal decider ON decider.id = a.decided_by_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN registry.rule rule ON rule.id = a.rule_id
LEFT JOIN registry.policy pol ON pol.id = a.policy_id
WHERE a.id = @id;
