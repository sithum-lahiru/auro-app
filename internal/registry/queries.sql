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
RETURNING i.id AS identity_id, p.id AS principal_id, p.source, p.status;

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
-- already exists is left as it is, whatever its state.
INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
VALUES (@id, 'app', 'connect', 'Auro Connect', 'seeded', 'active', now(), now())
ON CONFLICT (key) DO NOTHING;

-- name: GetConnect :one
SELECT id, type, status FROM registry.principal WHERE key = 'connect';

-- name: InsertTeamsBot :exec
-- The Teams bot's app principal, made at start-up when its token is configured
-- (AURO-28). One that already exists is left as it is, whatever its state.
INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
VALUES (@id, 'app', 'teams-bot', 'Auro Teams bot', 'seeded', 'active', now(), now())
ON CONFLICT (key) DO NOTHING;

-- name: GetTeamsBot :one
SELECT id, type, status FROM registry.principal WHERE key = 'teams-bot';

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
-- A rule in two policies comes back twice, and Build refuses the repeated @id
-- (AURO-89 decision 3). content_hash isn't read: the condition is the source.
SELECT ru.key AS rule_key, p.key AS policy_key, ru.condition
FROM registry.rule ru
JOIN registry.policy_rule pr ON pr.rule_id = ru.id
JOIN registry.policy p ON p.id = pr.policy_id
WHERE ru.status = 'active' AND p.status = 'active'
ORDER BY p.key, pr.position NULLS LAST, ru.key;
