-- name: GetFeeding :one
SELECT sqlc.embed(records), sqlc.embed(feedings)
FROM feedings JOIN records ON records.id = feedings.id
WHERE feedings.tenant_id = ? AND feedings.id = ?;

-- name: ListFeedings :many
SELECT sqlc.embed(records), sqlc.embed(feedings)
FROM feedings JOIN records ON records.id = feedings.id
WHERE feedings.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(hive_id) AS TEXT) IS NULL OR feedings.hive_id = CAST(sqlc.narg(hive_id) AS TEXT))
  AND feedings.fed_at >= sqlc.arg(from_time)
  AND feedings.fed_at < sqlc.arg(to_time)
  AND (feedings.fed_at < sqlc.arg(before_time) OR (feedings.fed_at = sqlc.arg(before_time) AND feedings.id < sqlc.arg(before_id)))
ORDER BY feedings.fed_at DESC, feedings.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListFeedingsByID :many
SELECT sqlc.embed(records), sqlc.embed(feedings)
FROM feedings JOIN records ON records.id = feedings.id
WHERE feedings.tenant_id = sqlc.arg(tenant_id) AND feedings.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveFeeding :exec
INSERT INTO feedings (id, tenant_id, hive_id, fed_at, type, amount, unit, notes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    hive_id = excluded.hive_id,
    fed_at = excluded.fed_at,
    type = excluded.type,
    amount = excluded.amount,
    unit = excluded.unit,
    notes = excluded.notes;

-- name: DeleteFeeding :exec
DELETE FROM feedings WHERE id = ?;
