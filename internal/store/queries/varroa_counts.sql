-- name: GetVarroaCount :one
SELECT sqlc.embed(records), sqlc.embed(varroa_counts)
FROM varroa_counts JOIN records ON records.id = varroa_counts.id
WHERE varroa_counts.tenant_id = ? AND varroa_counts.id = ?;

-- name: ListVarroaCounts :many
SELECT sqlc.embed(records), sqlc.embed(varroa_counts)
FROM varroa_counts JOIN records ON records.id = varroa_counts.id
WHERE varroa_counts.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(hive_id) AS TEXT) IS NULL OR varroa_counts.hive_id = CAST(sqlc.narg(hive_id) AS TEXT))
  AND varroa_counts.counted_at >= sqlc.arg(from_time)
  AND varroa_counts.counted_at < sqlc.arg(to_time)
  AND (varroa_counts.counted_at < sqlc.arg(before_time) OR (varroa_counts.counted_at = sqlc.arg(before_time) AND varroa_counts.id < sqlc.arg(before_id)))
ORDER BY varroa_counts.counted_at DESC, varroa_counts.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListVarroaCountsByID :many
SELECT sqlc.embed(records), sqlc.embed(varroa_counts)
FROM varroa_counts JOIN records ON records.id = varroa_counts.id
WHERE varroa_counts.tenant_id = sqlc.arg(tenant_id) AND varroa_counts.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveVarroaCount :exec
INSERT INTO varroa_counts (id, tenant_id, hive_id, method, mites, counted_at, period_start, bees, notes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    hive_id = excluded.hive_id,
    method = excluded.method,
    mites = excluded.mites,
    counted_at = excluded.counted_at,
    period_start = excluded.period_start,
    bees = excluded.bees,
    notes = excluded.notes;

-- name: DeleteVarroaCount :exec
DELETE FROM varroa_counts WHERE id = ?;

-- name: ListVarroaCountsOfHive :many
SELECT sqlc.embed(records), sqlc.embed(varroa_counts)
FROM varroa_counts JOIN records ON records.id = varroa_counts.id
WHERE varroa_counts.hive_id = ?
ORDER BY varroa_counts.counted_at, varroa_counts.id;

-- name: ListVarroaCountRecordsOfHive :many
SELECT records.* FROM records JOIN varroa_counts ON varroa_counts.id = records.id WHERE varroa_counts.hive_id = ? ORDER BY records.id;
