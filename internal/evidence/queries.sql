-- Evidence packs for the console (ADR-028). `make generate` turns them into
-- internal/queries, which nothing outside this area can import. Both queries
-- select the same columns, so a GetPack row converts to a ListPacks row.

-- name: ListPacks :many
-- Newest first. paged is false on the first page, and the after values are then
-- ignored.
SELECT id, pack_key, period_start, period_end, status, storage_key, sha256, created_at, finished_at
FROM evidence.pack
WHERE NOT @paged::boolean OR (created_at, id) < (@after_at::timestamptz, @after_id::uuid)
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: GetPack :one
SELECT id, pack_key, period_start, period_end, status, storage_key, sha256, created_at, finished_at
FROM evidence.pack
WHERE id = @id;
