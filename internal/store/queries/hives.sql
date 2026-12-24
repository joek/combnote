-- name: GetHive :one
SELECT sqlc.embed(records), sqlc.embed(hives)
FROM hives JOIN records ON records.id = hives.id
WHERE hives.tenant_id = ? AND hives.id = ?;

-- name: ListHives :many
SELECT sqlc.embed(records), sqlc.embed(hives)
FROM hives JOIN records ON records.id = hives.id
WHERE hives.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(apiary_id) AS TEXT) IS NULL OR hives.apiary_id = CAST(sqlc.narg(apiary_id) AS TEXT))
  AND (CAST(sqlc.narg(status) AS TEXT) IS NULL OR hives.status = CAST(sqlc.narg(status) AS TEXT))
  AND (hives.name > sqlc.arg(after_name) OR (hives.name = sqlc.arg(after_name) AND hives.id > sqlc.arg(after_id)))
ORDER BY hives.name, hives.id
LIMIT sqlc.arg(max_rows);

-- name: ListHivesByID :many
SELECT sqlc.embed(records), sqlc.embed(hives)
FROM hives JOIN records ON records.id = hives.id
WHERE hives.tenant_id = sqlc.arg(tenant_id) AND hives.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveHive :exec
INSERT INTO hives (
    id, tenant_id, name, kind, status, status_changed_at, apiary_id, split_from_hive_id, merged_into_hive_id,
    brood_frames_per_layer, brood_initial_layers, brood_initial_frames,
    honey_frames_per_layer, honey_initial_layers, honey_initial_frames, notes
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name,
    kind = excluded.kind,
    status = excluded.status,
    status_changed_at = excluded.status_changed_at,
    apiary_id = excluded.apiary_id,
    split_from_hive_id = excluded.split_from_hive_id,
    merged_into_hive_id = excluded.merged_into_hive_id,
    brood_frames_per_layer = excluded.brood_frames_per_layer,
    brood_initial_layers = excluded.brood_initial_layers,
    brood_initial_frames = excluded.brood_initial_frames,
    honey_frames_per_layer = excluded.honey_frames_per_layer,
    honey_initial_layers = excluded.honey_initial_layers,
    honey_initial_frames = excluded.honey_initial_frames,
    notes = excluded.notes;

-- name: DeleteHive :exec
DELETE FROM hives WHERE id = ?;

-- name: CountHivesReferringTo :one
SELECT count(*) FROM hives WHERE split_from_hive_id = sqlc.arg(hive_id) OR merged_into_hive_id = sqlc.arg(hive_id);

-- name: ListPlacements :many
SELECT * FROM hive_placements WHERE hive_id IN (sqlc.slice(hive_ids)) ORDER BY hive_id, since;

-- name: CreatePlacement :exec
INSERT INTO hive_placements (hive_id, since, apiary_id) VALUES (?, ?, ?);

-- name: DeletePlacements :exec
DELETE FROM hive_placements WHERE hive_id = ?;
