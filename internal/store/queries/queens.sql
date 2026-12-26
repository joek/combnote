-- name: GetQueen :one
SELECT sqlc.embed(records), sqlc.embed(queens)
FROM queens JOIN records ON records.id = queens.id
WHERE queens.tenant_id = ? AND queens.id = ?;

-- name: ListQueens :many
SELECT sqlc.embed(records), sqlc.embed(queens)
FROM queens JOIN records ON records.id = queens.id
WHERE queens.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(hive_id) AS TEXT) IS NULL OR queens.hive_id = CAST(sqlc.narg(hive_id) AS TEXT))
  AND (records.created_at < sqlc.arg(before_time) OR (records.created_at = sqlc.arg(before_time) AND queens.id < sqlc.arg(before_id)))
ORDER BY records.created_at DESC, queens.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListQueensByID :many
SELECT sqlc.embed(records), sqlc.embed(queens)
FROM queens JOIN records ON records.id = queens.id
WHERE queens.tenant_id = sqlc.arg(tenant_id) AND queens.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveQueen :exec
INSERT INTO queens (id, tenant_id, hive_id, year, mark_color, mark_number, studbook_number, origin, introduced_at, ended_at, notes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    hive_id = excluded.hive_id,
    year = excluded.year,
    mark_color = excluded.mark_color,
    mark_number = excluded.mark_number,
    studbook_number = excluded.studbook_number,
    origin = excluded.origin,
    introduced_at = excluded.introduced_at,
    ended_at = excluded.ended_at,
    notes = excluded.notes;

-- name: DeleteQueen :exec
DELETE FROM queens WHERE id = ?;
