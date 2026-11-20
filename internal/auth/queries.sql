-- The session queries (ADR-028). `make generate` turns them into
-- internal/queries, which nothing outside this area can import.

-- name: DeleteExpiredSessions :exec
DELETE FROM auth.session WHERE expires_at <= now();

-- name: InsertSession :exec
-- created_at and last_seen_at are the transaction's now(), and expires_at is
-- that plus the lifetime, so the two differ by exactly the lifetime.
-- An empty hint is stored as null.
INSERT INTO auth.session (id, principal_id, identity_id, roles, created_at, expires_at, last_seen_at,
  id_token, logout_hint)
VALUES (@id, @principal_id, @identity_id, @roles::text[], now(),
  now() + make_interval(secs => @lifetime_seconds::float8), now(),
  nullif(@id_token::text, ''), nullif(@logout_hint::text, ''));

-- name: GetSession :one
-- A read across two areas, on primary keys, because it runs on every API
-- request (design.md). now() comes back with the row, so the session rules use
-- the database's clock.
SELECT s.principal_id, p.display_name, i.subject, p.status = 'retired' AS retired, s.roles,
  s.expires_at, coalesce(s.last_seen_at, s.created_at)::timestamptz AS last_seen_at,
  now()::timestamptz AS now
FROM auth.session s
JOIN registry.principal p ON p.id = s.principal_id
JOIN registry.principal_identity i ON i.id = s.identity_id
WHERE s.id = @id;

-- name: TouchSession :exec
UPDATE auth.session SET last_seen_at = now() WHERE id = @id;

-- name: DeleteSession :one
-- Returns the hints in the same statement, so they are read only as the row goes.
DELETE FROM auth.session WHERE id = @id RETURNING id_token, logout_hint;
