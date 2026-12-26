-- name: GetHarvest :one
SELECT sqlc.embed(records), sqlc.embed(harvests)
FROM harvests JOIN records ON records.id = harvests.id
WHERE harvests.tenant_id = ? AND harvests.id = ?;

-- name: ListHarvests :many
SELECT sqlc.embed(records), sqlc.embed(harvests)
FROM harvests JOIN records ON records.id = harvests.id
WHERE harvests.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(hive_id) AS TEXT) IS NULL OR harvests.hive_id = CAST(sqlc.narg(hive_id) AS TEXT))
  AND harvests.harvested_at >= sqlc.arg(from_time)
  AND harvests.harvested_at < sqlc.arg(to_time)
  AND (harvests.harvested_at < sqlc.arg(before_time) OR (harvests.harvested_at = sqlc.arg(before_time) AND harvests.id < sqlc.arg(before_id)))
ORDER BY harvests.harvested_at DESC, harvests.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListHarvestsByID :many
SELECT sqlc.embed(records), sqlc.embed(harvests)
FROM harvests JOIN records ON records.id = harvests.id
WHERE harvests.tenant_id = sqlc.arg(tenant_id) AND harvests.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveHarvest :exec
INSERT INTO harvests (id, tenant_id, hive_id, harvested_at, weight_kg, honey_type, water_content_percent, notes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    hive_id = excluded.hive_id,
    harvested_at = excluded.harvested_at,
    weight_kg = excluded.weight_kg,
    honey_type = excluded.honey_type,
    water_content_percent = excluded.water_content_percent,
    notes = excluded.notes;

-- name: DeleteHarvest :exec
DELETE FROM harvests WHERE id = ?;
