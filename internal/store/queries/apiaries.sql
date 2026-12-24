-- name: GetApiary :one
SELECT sqlc.embed(records), sqlc.embed(apiaries)
FROM apiaries JOIN records ON records.id = apiaries.id
WHERE apiaries.tenant_id = ? AND apiaries.id = ?;

-- name: ListApiaries :many
SELECT sqlc.embed(records), sqlc.embed(apiaries)
FROM apiaries JOIN records ON records.id = apiaries.id
WHERE apiaries.tenant_id = sqlc.arg(tenant_id)
  AND (apiaries.name > sqlc.arg(after_name) OR (apiaries.name = sqlc.arg(after_name) AND apiaries.id > sqlc.arg(after_id)))
ORDER BY apiaries.name, apiaries.id
LIMIT sqlc.arg(max_rows);

-- name: ListApiariesByID :many
SELECT sqlc.embed(records), sqlc.embed(apiaries)
FROM apiaries JOIN records ON records.id = apiaries.id
WHERE apiaries.tenant_id = sqlc.arg(tenant_id) AND apiaries.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveApiary :exec
INSERT INTO apiaries (id, tenant_id, name, address, latitude, longitude, notes) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name, address = excluded.address, latitude = excluded.latitude, longitude = excluded.longitude, notes = excluded.notes;

-- name: DeleteApiary :exec
DELETE FROM apiaries WHERE id = ?;

-- name: CountPlacementsInApiary :one
SELECT count(*) FROM hive_placements WHERE apiary_id = ?;
