-- The registry's queries for sign-in (ADR-028). `make generate` turns them into
-- internal/queries, which nothing outside this area can import.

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
