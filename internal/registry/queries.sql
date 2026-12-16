-- The registry's queries for sign-in and for the principals a decision names
-- (ADR-028). `make generate` turns them into internal/queries, which nothing
-- outside this area can import.

-- name: LockSubject :exec
-- Two callbacks for one subject wait for each other, so the second finds the
-- first's identity instead of adding a second principal.
SELECT pg_advisory_xact_lock(hashtextextended(@issuer::text || ' ' || @subject::text, 0));

-- name: TouchIdentity :one
UPDATE registry.principal_identity i
SET last_seen_at = now()
FROM registry.principal p
WHERE i.issuer = @issuer AND i.subject = @subject AND p.id = i.principal_id
RETURNING i.id AS identity_id, p.id AS principal_id, p.type, p.source, p.status;

-- name: InsertObservedPerson :exec
INSERT INTO registry.principal (id, type, source, status, display_name, first_seen_at, created_at, updated_at)
VALUES (@id, 'person', 'observed', 'active', @display_name, now(), now(), now());

-- name: InsertObservedIdentity :exec
INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at, last_seen_at)
VALUES (@id, @principal_id, @issuer, @subject, 'oidc', 'observed', now(), now());

-- name: PrincipalByIdentity :one
-- Whoever an issuer and subject belong to, whatever their status. A read, where
-- sign-in's TouchIdentity updates, because the Authorizer can't update registry.
SELECT principal_id
FROM registry.principal_identity
WHERE issuer = @issuer AND subject = @subject;

-- name: InsertObservedPrincipal :exec
-- A principal first seen on a decision: its type from the request, no key and no
-- name.
INSERT INTO registry.principal (id, type, source, status, first_seen_at, created_at, updated_at)
VALUES (@id, @type, 'observed', 'active', now(), now(), now());

-- name: InsertObservedIdentityOfKind :exec
-- As InsertObservedIdentity, for a way in that isn't a sign-in.
INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at, last_seen_at)
VALUES (@id, @principal_id, @issuer, @subject, @kind, 'observed', now(), now());

-- name: RenameObservedPerson :exec
UPDATE registry.principal
SET display_name = @display_name, updated_at = now()
WHERE id = @id AND source = 'observed' AND display_name IS DISTINCT FROM @display_name;

-- name: DeleteObservedGroups :exec
DELETE FROM registry.group_member
WHERE principal_id = @principal_id AND source = 'observed' AND issuer = @issuer;

-- name: InsertObservedGroups :exec
-- One row per group, however many of the values map to it. A retired group gains
-- no members, even if a mapping to it is left behind.
INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
SELECT DISTINCT m.group_id, @principal_id::uuid, 'observed'::vocab.object_source, @issuer::text, now()
FROM registry.group_mapping m
JOIN registry."group" g ON g.id = m.group_id AND g.status = 'active'
WHERE m.issuer = @issuer AND m.claim_value = ANY(@claim_values::text[]);

-- name: InsertConnect :exec
-- Connect's app principal, made at start-up when its token is configured. One that
-- already exists is left as it is, whatever its state. AIInUse leaves it out by
-- key, so a new principal Auro makes for itself goes in AIInUse's list too.
INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
VALUES (@id, 'app', 'connect', 'Auro Connect', 'seeded', 'active', now(), now())
ON CONFLICT (key) DO NOTHING;

-- name: GetConnect :one
SELECT id, type, status FROM registry.principal WHERE key = 'connect';

-- name: InsertTeamsBot :exec
-- The Teams bot's app principal, made at start-up when its token is configured
-- (AURO-28). One that already exists is left as it is, whatever its state.
-- AIInUse leaves it out by key.
INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
VALUES (@id, 'app', 'teams-bot', 'Auro Teams bot', 'seeded', 'active', now(), now())
ON CONFLICT (key) DO NOTHING;

-- name: GetTeamsBot :one
SELECT id, type, status FROM registry.principal WHERE key = 'teams-bot';

-- name: AIInUse :many
-- The console's AI in use (AURO-162): active apps, agents and vendor agents by
-- type, observed ones included, less the principals Auro makes for itself above.
-- Those are seeded like Northwind's agents, so they're left out by key, not by
-- source. An observed principal has no key, and key NOT IN (...) alone would
-- leave it out too, because NULL is neither in the list nor out of it.
SELECT type::text AS type, count(*)::int AS n
FROM registry.principal
WHERE status = 'active' AND type IN ('app', 'agent', 'vendor_agent')
  AND (key IS NULL OR key NOT IN ('connect', 'teams-bot'))
GROUP BY type;

-- name: ConnectIsActive :one
-- Whether id is still Connect's principal, an active app.
SELECT EXISTS (
  SELECT 1 FROM registry.principal
  WHERE id = @id AND key = 'connect' AND type = 'app' AND status = 'active'
);

-- name: ResourceIDsByKey :many
-- The resources a set of keys names. An unknown key has no row.
SELECT id, key::text AS key FROM registry.resource WHERE key = ANY(@keys::text[]);

-- The Authorizer's ruleset (AURO-19). Each query reads one part of
-- policy.Source, and Ruleset runs them all in one REPEATABLE READ transaction.
-- "Registered" is declared or seeded, active, and keyed (AURO-89): observed rows
-- never reach Cedar. Rows come back in key order, so the same registry always
-- builds the same snapshot.

-- name: LatestApply :one
SELECT id FROM registry.apply
WHERE status = 'applied'
ORDER BY started_at DESC, id DESC
LIMIT 1;

-- name: TransactionMode :one
-- Ruleset refuses any other mode, so no ruleset mixes two moments or writes.
SELECT current_setting('transaction_isolation')::text AS isolation, (current_setting('transaction_read_only') = 'on')::boolean AS read_only;

-- name: RulesetPrincipals :many
-- The owner is kept only when it is registered too, so no entity names one
-- Cedar wouldn't hold, and owner_type is empty when it isn't. Purposes are the
-- raw JSON text, empty when absent, checked by the caller.
SELECT p.type::text AS type, p.key::text AS key, coalesce(o.type::text, '')::text AS owner_type, o.key AS owner_key,
  coalesce((p.attributes -> 'purposes')::text, '')::text AS purposes
FROM registry.principal p
LEFT JOIN registry.principal o
  ON o.id = p.owner_id AND o.status = 'active' AND o.source IN ('declared', 'seeded') AND o.key IS NOT NULL
WHERE p.status = 'active' AND p.source IN ('declared', 'seeded') AND p.key IS NOT NULL
ORDER BY p.key;

-- name: RulesetIdentities :many
SELECT i.issuer, i.subject, p.type::text AS principal_type, p.key::text AS principal_key
FROM registry.principal_identity i
JOIN registry.principal p ON p.id = i.principal_id
WHERE p.status = 'active' AND p.source IN ('declared', 'seeded') AND p.key IS NOT NULL
ORDER BY i.issuer, i.subject;

-- name: RulesetGroups :many
SELECT key FROM registry."group"
WHERE status = 'active' AND source IN ('declared', 'seeded')
ORDER BY key;

-- name: RulesetMembers :many
-- Every source counts: a member is anyone with a row (registry.group_member).
SELECT DISTINCT g.key AS group_key, p.type::text AS principal_type, p.key::text AS principal_key
FROM registry.group_member m
JOIN registry."group" g ON g.id = m.group_id
JOIN registry.principal p ON p.id = m.principal_id
WHERE g.status = 'active' AND g.source IN ('declared', 'seeded')
  AND p.status = 'active' AND p.source IN ('declared', 'seeded') AND p.key IS NOT NULL
ORDER BY g.key, p.key;

-- name: RulesetClaimMaps :many
SELECT m.issuer, m.claim_value, g.key AS group_key
FROM registry.group_mapping m
JOIN registry."group" g ON g.id = m.group_id
WHERE g.status = 'active' AND g.source IN ('declared', 'seeded')
ORDER BY m.issuer, m.claim_value, g.key;

-- name: RulesetResources :many
-- The system's key comes back whatever its state, so Build can refuse a data
-- source or tool whose system isn't registered, naming the row. A null residency or
-- coverage stays null for the same reason. The approval is the current one, if
-- any.
SELECT r.type::text AS type, r.key::text AS key, s.key AS system_key,
  r.data_classes::text[] AS data_classes, r.residency,
  (r.coverage IS NOT NULL)::boolean AS has_coverage, coalesce(r.coverage, '{}')::text[] AS coverage,
  coalesce((r.attributes -> 'purposes')::text, '')::text AS purposes,
  a.status AS approval, coalesce(a.allowed_data_classes, '{}')::text[] AS allowed_data_classes
FROM registry.resource r
LEFT JOIN registry.resource s ON s.id = r.system_id
LEFT JOIN registry.model_approval a ON a.resource_id = r.id AND a.effective_to IS NULL
WHERE r.status = 'active' AND r.source IN ('declared', 'seeded') AND r.key IS NOT NULL
ORDER BY r.key;

-- name: RulesetTools :many
SELECT t.connector, t.tool_name, r.key::text AS tool_key
FROM registry.tool t
JOIN registry.resource r ON r.id = t.resource_id
WHERE r.type = 'tool' AND r.status = 'active' AND r.source IN ('declared', 'seeded') AND r.key IS NOT NULL
ORDER BY t.connector, t.tool_name;

-- name: RulesetLabels :many
SELECT vendor, account_ref, external_id, data_class::text AS data_class
FROM registry.label_mapping
ORDER BY vendor, account_ref, external_id;

-- name: RulesetRules :many
-- Active rules in active policies, so a not_applied policy's rules never load.
-- A rule in two policies comes back once per policy, and Build merges them.
-- content_hash isn't read: the condition is the source.
SELECT ru.key AS rule_key, p.key AS policy_key, p.version AS policy_version, ru.condition
FROM registry.rule ru
JOIN registry.policy_rule pr ON pr.rule_id = ru.id
JOIN registry.policy p ON p.id = pr.policy_id
WHERE ru.status = 'active' AND p.status = 'active'
ORDER BY p.key, pr.position NULLS LAST, ru.key;

-- name: PolicyCounts :one
-- The console's policy counts (AURO-162). held is the active rules in active
-- policies, as RulesetRules loads them, so a retired rule left in an active
-- policy is neither in use nor shared.
WITH held AS (
  SELECT pr.rule_id, count(*) AS holders
  FROM registry.policy_rule pr
  JOIN registry.policy p ON p.id = pr.policy_id AND p.status = 'active'
  JOIN registry.rule ru ON ru.id = pr.rule_id AND ru.status = 'active'
  GROUP BY pr.rule_id
)
SELECT (SELECT count(*) FROM registry.policy WHERE status = 'active' AND origin = 'auro_default')::int AS active_auro_default,
       (SELECT count(*) FROM registry.policy WHERE status = 'active' AND origin = 'custom')::int AS active_custom,
       (SELECT count(*) FROM registry.policy WHERE status = 'not_applied' AND origin = 'auro_default')::int AS not_applied,
       (SELECT count(*) FROM held)::int AS rules_in_use,
       (SELECT count(*) FROM held WHERE holders >= 2)::int AS rules_shared;

-- The console's policies (AURO-162). Read-only, for admin and auditor, and only
-- registry columns: a rule's Cedar source is policy, not decision content
-- (AURO-161, decision 7).

-- name: ListPolicies :many
-- In key order, after after_key when paged. An empty statuses lists every
-- status. maps_to is NULL for a policy that names no regulation, and is read as
-- empty. The apply's columns are NULL when no apply has written the policy.
SELECT p.id, p.key, p.name, p.origin, p.version, p.base_version,
       coalesce(p.maps_to, '{}')::text[] AS maps_to, p.status,
       (SELECT count(*) FROM registry.policy_rule pr WHERE pr.policy_id = p.id)::int AS rule_count,
       a.id AS apply_id, a.repo AS apply_repo, a.ref AS apply_ref, a.commit_sha AS apply_commit_sha,
       a.finished_at AS apply_finished_at
FROM registry.policy p
LEFT JOIN registry.apply a ON a.id = p.last_apply_id
WHERE (cardinality(@statuses::text[]) = 0 OR p.status = ANY(@statuses::text[]))
  AND (NOT @paged::boolean OR p.key > @after_key::text)
ORDER BY p.key
LIMIT @row_limit;

-- name: GetPolicy :one
-- One policy by key, whatever its status.
SELECT p.id, p.key, p.name, p.origin, p.version, p.base_version,
       coalesce(p.maps_to, '{}')::text[] AS maps_to, p.status,
       (SELECT count(*) FROM registry.policy_rule pr WHERE pr.policy_id = p.id)::int AS rule_count,
       a.id AS apply_id, a.repo AS apply_repo, a.ref AS apply_ref, a.commit_sha AS apply_commit_sha,
       a.finished_at AS apply_finished_at
FROM registry.policy p
LEFT JOIN registry.apply a ON a.id = p.last_apply_id
WHERE p.key = @key;

-- name: PolicyRules :many
-- Every rule a policy holds, whatever the rule's status, in the policy's order:
-- by position, then key, with a rule that has no position last. An effect or
-- action the rule doesn't name is empty. active_policy_count counts the active
-- policies that hold the rule, this one included when it's active.
SELECT ru.id, ru.key, pr.position, ru.description, coalesce(ru.effect::text, '')::text AS effect,
       coalesce(ru.action::text, '')::text AS action, ru.condition,
       (SELECT count(*) FROM registry.policy_rule held
        JOIN registry.policy holder ON holder.id = held.policy_id AND holder.status = 'active'
        WHERE held.rule_id = ru.id)::int AS active_policy_count
FROM registry.policy_rule pr
JOIN registry.rule ru ON ru.id = pr.rule_id
WHERE pr.policy_id = @policy_id
ORDER BY pr.position NULLS LAST, ru.key;

-- name: RulesetPolicies :many
-- Active policies, with or without active rules, so the snapshot lists each.
SELECT key, version, origin::text AS origin
FROM registry.policy
WHERE status = 'active'
ORDER BY key;

-- name: RulesetScopes :many
-- Active policies' scope rows. principal_type and data_class carry target_value;
-- group, principal and resource carry the key of the row target_id names, whatever
-- its state, as "<type>:<key>" for a principal or a resource. A row with the wrong
-- column filled, or a target_id that names nothing, comes back with an empty value,
-- so Build refuses it rather than drop it.
SELECT p.key AS policy_key, s.target_kind::text AS kind,
  coalesce(CASE
    WHEN s.target_kind IN ('principal_type', 'data_class') AND s.target_id IS NULL THEN s.target_value
    WHEN s.target_value IS NOT NULL THEN NULL
    WHEN s.target_kind = 'group' THEN g.key
    WHEN s.target_kind = 'principal' AND pr.key IS NOT NULL THEN pr.type::text || ':' || pr.key
    WHEN s.target_kind = 'resource' AND r.key IS NOT NULL THEN r.type::text || ':' || r.key
  END, '')::text AS value
FROM registry.policy_scope s
JOIN registry.policy p ON p.id = s.policy_id
LEFT JOIN registry."group" g ON s.target_kind = 'group' AND g.id = s.target_id
LEFT JOIN registry.principal pr ON s.target_kind = 'principal' AND pr.id = s.target_id
LEFT JOIN registry.resource r ON s.target_kind = 'resource' AND r.id = s.target_id
WHERE p.status = 'active'
ORDER BY p.key, s.target_kind, value;

-- Apply (AURO-44): one policy repo's rules and policies, written as one
-- registry.apply (design.md, decisions 4 to 7). Nothing else writes rule,
-- policy, policy_rule or policy_scope.

-- name: StartApply :exec
-- started_at is the server's clock, never the CLI's, which can be minutes off
-- another person's (decision 6).
INSERT INTO registry.apply (id, ref, commit_sha, repo, applied_by_id, started_at, status)
VALUES (@id, nullif(@ref::text, ''), @commit_sha, nullif(@repo::text, ''), sqlc.narg(applied_by_id), now(), 'running');

-- name: FinishApply :exec
UPDATE registry.apply SET status = 'applied', finished_at = clock_timestamp(), summary = @summary WHERE id = @id;

-- name: FailApply :exec
UPDATE registry.apply SET status = 'failed', finished_at = clock_timestamp(), error = @error
WHERE id = @id AND status = 'running';

-- name: NotifyApply :exec
SELECT pg_notify(@channel::text, @payload::text);

-- name: ApplyRules :many
SELECT id, key, origin, content_hash, status FROM registry.rule;

-- name: UpsertRule :one
-- A new rule, a changed one, or a retired one the repo holds again. A rule
-- that's there keeps its id.
INSERT INTO registry.rule (id, key, origin, action, effect, condition, description, content_hash, status,
                           last_apply_id, created_at, updated_at)
VALUES (@id, @key, @origin, nullif(@action::text, '')::vocab.action, (@effect::text)::vocab.effect, @condition,
        @description, @content_hash, 'active', @apply_id, now(), now())
ON CONFLICT (key) DO UPDATE
SET origin = excluded.origin, action = excluded.action, effect = excluded.effect, condition = excluded.condition,
    description = excluded.description, content_hash = excluded.content_hash, status = 'active', retired_at = NULL,
    updated_at = now(), last_apply_id = excluded.last_apply_id
RETURNING id;

-- name: RetireRules :execrows
UPDATE registry.rule SET status = 'retired', retired_at = now(), updated_at = now(), last_apply_id = @apply_id
WHERE status = 'active' AND NOT (key = ANY(@keep::text[]));

-- name: ApplyPolicies :many
SELECT id, key, content_hash, status FROM registry.policy;

-- name: UpsertPolicy :one
-- As UpsertRule, for a policy.
INSERT INTO registry.policy (id, key, name, origin, base_version, version, maps_to, status, content_hash,
                             last_apply_id, created_at, updated_at)
VALUES (@id, @key, @name, @origin, nullif(@base_version::text, ''), nullif(@version::text, ''), @maps_to::text[],
        @status, @content_hash, @apply_id, now(), now())
ON CONFLICT (key) DO UPDATE
SET name = excluded.name, origin = excluded.origin, base_version = excluded.base_version, version = excluded.version,
    maps_to = excluded.maps_to, status = excluded.status, content_hash = excluded.content_hash, retired_at = NULL,
    updated_at = now(), last_apply_id = excluded.last_apply_id
RETURNING id;

-- name: RetirePolicies :execrows
UPDATE registry.policy SET status = 'retired', retired_at = now(), updated_at = now(), last_apply_id = @apply_id
WHERE status <> 'retired' AND NOT (key = ANY(@keep::text[]));

-- name: DeletePolicyRules :exec
-- Every policy is now held by the repo or retired, so every link row goes, and
-- the held policies' come back.
DELETE FROM registry.policy_rule;

-- name: DeletePolicyScopes :exec
DELETE FROM registry.policy_scope;

-- name: InsertPolicyRule :exec
INSERT INTO registry.policy_rule (policy_id, rule_id, position) VALUES (@policy_id, @rule_id, @position);

-- name: InsertScopeValue :exec
INSERT INTO registry.policy_scope (id, policy_id, target_kind, target_value)
VALUES (@id, @policy_id, @target_kind::text, @target_value::text);

-- name: InsertScopeTarget :execrows
-- A group, principal or resource scope, by the active row that holds its key.
-- No row means the key names nothing active, and nothing is inserted.
INSERT INTO registry.policy_scope (id, policy_id, target_kind, target_id)
SELECT v.id, v.policy_id, v.kind, coalesce(g.id, p.id, r.id)
FROM (VALUES (@id::uuid, @policy_id::uuid, @target_kind::text, @target_type::text, @target_key::text))
  AS v (id, policy_id, kind, type, key)
LEFT JOIN registry."group" g ON v.kind = 'group' AND g.key = v.key AND g.status = 'active'
LEFT JOIN registry.principal p ON v.kind = 'principal' AND p.type::text = v.type AND p.key = v.key AND p.status = 'active'
LEFT JOIN registry.resource r ON v.kind = 'resource' AND r.type::text = v.type AND r.key = v.key AND r.status = 'active'
WHERE coalesce(g.id, p.id, r.id) IS NOT NULL;

-- Who applied, the version that last applied, and the lock that makes applies
-- write one at a time (decision 1, Interfaces and decision 6).

-- name: AppliedByCheck :one
-- Whether the registry holds a registered person, and whether person_id is one.
SELECT count(*) > 0 AS any_registered, coalesce(bool_or(p.id = sqlc.narg(person_id)::uuid), false)::boolean AS registered
FROM registry.principal p
WHERE p.type = 'person' AND p.status = 'active' AND p.source IN ('declared', 'seeded') AND p.key IS NOT NULL;

-- name: RegisteredPerson :one
SELECT id FROM registry.principal
WHERE type = 'person' AND status = 'active' AND source IN ('declared', 'seeded') AND key = @key::text;

-- name: TryLockApply :one
SELECT pg_try_advisory_lock(hashtextextended('registry.apply', 0));

-- name: LockApply :exec
SELECT pg_advisory_lock(hashtextextended('registry.apply', 0));

-- name: UnlockApply :one
SELECT pg_advisory_unlock(hashtextextended('registry.apply', 0));

-- name: RunningApply :one
SELECT id FROM registry.apply WHERE status = 'running' ORDER BY started_at DESC, id DESC LIMIT 1;

-- name: PreviousVersion :one
-- The auro_version the latest applied apply recorded, "" when it recorded none.
SELECT coalesce(summary ->> 'auro_version', '')::text AS auro_version
FROM registry.apply WHERE status = 'applied'
ORDER BY started_at DESC, id DESC LIMIT 1;

-- name: ListAgents :many
-- The console's agents (AURO-16): active agents and vendor agents, observed ones
-- included, by key, then id, with the keyless ones last. An empty sources lists
-- every source. When paged, after_key is NULL once the last page ended in the
-- keyless rows. external_id is the subject of the earliest identity, by
-- created_at, then id, and NULL for an agent with none.
SELECT p.id, p.type::text AS type, p.key, p.display_name, p.source::text AS source, p.first_seen_at,
       i.subject AS external_id, o.id AS owner_id, coalesce(o.type::text, '')::text AS owner_type, o.display_name AS owner_display_name
FROM registry.principal p
LEFT JOIN registry.principal_identity i ON i.id = (
  SELECT pi.id FROM registry.principal_identity pi
  WHERE pi.principal_id = p.id ORDER BY pi.created_at, pi.id LIMIT 1
)
LEFT JOIN registry.principal o ON o.id = p.owner_id
WHERE p.type IN ('agent', 'vendor_agent') AND p.status = 'active'
  AND (cardinality(@sources::text[]) = 0 OR p.source::text = ANY(@sources::text[]))
  AND (NOT @paged::boolean
       OR (sqlc.narg(after_key)::text IS NOT NULL
           AND (p.key > sqlc.narg(after_key)::text OR (p.key = sqlc.narg(after_key)::text AND p.id > @after_id) OR p.key IS NULL))
       OR (sqlc.narg(after_key)::text IS NULL AND p.key IS NULL AND p.id > @after_id))
ORDER BY p.key NULLS LAST, p.id
LIMIT @row_limit;

-- name: ListMcpServers :many
-- The console's MCP servers (AURO-16): active systems with at least one active
-- tool that has a registry.tool row, which is a tool Auro can route, and the
-- count of those tools. Paged as ListAgents.
SELECT s.id, s.key, s.display_name, s.source::text AS source, count(*)::int AS tool_count,
       o.id AS owner_id, coalesce(o.type::text, '')::text AS owner_type, o.display_name AS owner_display_name
FROM registry.resource s
JOIN registry.resource tr ON tr.system_id = s.id AND tr.type = 'tool' AND tr.status = 'active'
JOIN registry.tool t ON t.resource_id = tr.id
LEFT JOIN registry.principal o ON o.id = s.owner_id
WHERE s.type = 'system' AND s.status = 'active'
  AND (NOT @paged::boolean
       OR (sqlc.narg(after_key)::text IS NOT NULL
           AND (s.key > sqlc.narg(after_key)::text OR (s.key = sqlc.narg(after_key)::text AND s.id > @after_id) OR s.key IS NULL))
       OR (sqlc.narg(after_key)::text IS NULL AND s.key IS NULL AND s.id > @after_id))
GROUP BY s.id, o.id
ORDER BY s.key NULLS LAST, s.id
LIMIT @row_limit;
