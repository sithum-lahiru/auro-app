-- Connect's runs and the label catalogue it sends (ADR-028). `make generate` turns
-- them into internal/queries, which nothing outside this area can import.

-- name: UpsertSource :one
-- The update changes nothing, but it locks the source row until commit, whether
-- the row is new or not, so two opens of one source queue here.
INSERT INTO connect.source (id, vendor, kind, account_ref, created_at, updated_at)
VALUES (@id, @vendor, @kind, @account_ref, now(), now())
ON CONFLICT (vendor, kind, account_ref) DO UPDATE SET vendor = connect.source.vendor
RETURNING id, cursor;

-- name: AbandonRuns :exec
-- A run still open after an hour belongs to a Connect that died mid-run.
UPDATE connect.sync_run
SET status = 'failed', error = 'abandoned', finished_at = now()
WHERE source_id = @source_id AND status = 'running' AND started_at < now() - interval '1 hour';

-- name: HasRunningRun :one
SELECT EXISTS (SELECT 1 FROM connect.sync_run WHERE source_id = @source_id AND status = 'running');

-- name: InsertRun :one
INSERT INTO connect.sync_run (id, source_id, started_at, status, cursor_before)
VALUES (@id, @source_id, now(), 'running', @cursor_before)
RETURNING started_at;

-- name: LockSourceOfRun :exec
-- Closing a run locks its source before the run, the order Open takes them in,
-- so a close and an open of one source can't deadlock.
SELECT s.id
FROM connect.source s
JOIN connect.sync_run r ON r.source_id = s.id
WHERE r.id = @id
FOR UPDATE OF s;

-- name: LockRun :one
SELECT r.id, r.source_id, r.status, r.cursor_before, r.started_at, r.finished_at,
       s.kind, s.vendor, s.account_ref
FROM connect.sync_run r
JOIN connect.source s ON s.id = r.source_id
WHERE r.id = @id
FOR UPDATE OF r;

-- name: CloseRun :one
UPDATE connect.sync_run
SET status = @status, finished_at = now(), cursor_after = @cursor_after,
    records_read = @records_read, error = @error
WHERE id = @id
RETURNING finished_at;

-- name: MoveCursor :exec
UPDATE connect.source
SET cursor = @cursor, cursor_updated_at = now(), updated_at = now()
WHERE id = @id;

-- name: UpsertLabels :execrows
-- A label that comes back after it was retired is current again.
INSERT INTO registry.label (id, vendor, account_ref, external_id, name, priority, first_seen_at, last_seen_at)
SELECT l.id, @vendor, @account_ref, l.external_id, l.name, l.priority, now(), now()
FROM jsonb_to_recordset(@labels::jsonb) AS l(id uuid, external_id text, name text, priority int)
ON CONFLICT (vendor, account_ref, external_id) DO UPDATE
SET name = EXCLUDED.name, priority = EXCLUDED.priority, last_seen_at = now(), retired_at = NULL;

-- name: SetLabelParents :exec
-- After the upsert, so a parent sent in the same batch is found. A parent the
-- account doesn't hold leaves no parent.
UPDATE registry.label c
SET parent_id = p.id
FROM jsonb_to_recordset(@labels::jsonb) AS l(external_id text, parent_external_id text)
LEFT JOIN registry.label p
  ON p.vendor = @vendor AND p.account_ref = @account_ref AND p.external_id = l.parent_external_id
WHERE c.vendor = @vendor AND c.account_ref = @account_ref AND c.external_id = l.external_id
  AND c.parent_id IS DISTINCT FROM p.id;

-- name: RetireLabels :execrows
UPDATE registry.label
SET retired_at = now()
WHERE vendor = @vendor AND account_ref = @account_ref AND retired_at IS NULL
  AND NOT (external_id = ANY(@external_ids::text[]));

-- name: InsertInteraction :one
-- A new interaction, with no decision yet: an export's as provisional, and an
-- audit's as unmatched until the matching rules run. One that's already
-- recorded, by its four keys, adds nothing here and returns no row, so the
-- caller merges into it instead.
INSERT INTO connect.interaction (id, vendor, account_ref, thread_ref, message_ref, agent_id, person_id,
                                 occurred_at, status, match_method, items, first_seen_at, updated_at)
VALUES (@id, @vendor, @account_ref, @thread_ref, @message_ref, @agent_id, @person_id,
        @occurred_at, @status, 'none', @items, now(), now())
ON CONFLICT (vendor, account_ref, thread_ref, message_ref) DO NOTHING
RETURNING id;

-- name: LockInteraction :one
-- NO KEY UPDATE, so a decision's foreign key, which takes KEY SHARE, never waits
-- on it.
SELECT id, status, items, provisional_decision_id, confirmed_decision_id
FROM connect.interaction
WHERE vendor = @vendor AND account_ref = @account_ref AND thread_ref = @thread_ref AND message_ref = @message_ref
FOR NO KEY UPDATE;

-- name: SetInteractionItems :exec
UPDATE connect.interaction SET items = @items, updated_at = now() WHERE id = @id;

-- name: LockForMatching :many
-- The interaction, and for an audit with a person, every row the person-and-time
-- rule could match: the same account and person, provisional, with a
-- provisional decision and no confirmed one, between from_at and to_at. Locked in id
-- order, so two batches can't deadlock, and NO KEY UPDATE, so a decision's
-- foreign key, which takes KEY SHARE, never waits on them.
SELECT id, status, person_id, occurred_at, provisional_decision_id, confirmed_decision_id
FROM connect.interaction
WHERE id = @id
   OR (@match_person::bool
       AND vendor = @vendor AND account_ref = @account_ref AND person_id = @person_id
       AND status = 'provisional' AND provisional_decision_id IS NOT NULL AND confirmed_decision_id IS NULL
       AND occurred_at BETWEEN @from_at AND @to_at)
ORDER BY id
FOR NO KEY UPDATE;

-- name: SetProvisionalDecision :exec
UPDATE connect.interaction
SET provisional_decision_id = @decision_id, updated_at = now()
WHERE id = @id;

-- name: SetConfirmedDecision :exec
-- The audit's decision, on its own row and on a row it matched by person and
-- time. confirmed_at is set only for a match by ids.
UPDATE connect.interaction
SET status = @status, match_method = @match_method, confirmed_decision_id = @decision_id,
    confirmed_at = CASE WHEN @match_method = 'ids' THEN now() ELSE confirmed_at END, updated_at = now()
WHERE id = ANY(@ids::uuid[]);
