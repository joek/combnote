-- name: GetInspection :one
SELECT sqlc.embed(records), sqlc.embed(inspections)
FROM inspections JOIN records ON records.id = inspections.id
WHERE inspections.tenant_id = ? AND inspections.id = ?;

-- name: ListInspections :many
SELECT sqlc.embed(records), sqlc.embed(inspections)
FROM inspections JOIN records ON records.id = inspections.id
WHERE inspections.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(hive_id) AS TEXT) IS NULL OR inspections.hive_id = CAST(sqlc.narg(hive_id) AS TEXT))
  AND inspections.inspected_at >= sqlc.arg(from_time)
  AND inspections.inspected_at < sqlc.arg(to_time)
  AND (inspections.inspected_at < sqlc.arg(before_time) OR (inspections.inspected_at = sqlc.arg(before_time) AND inspections.id < sqlc.arg(before_id)))
ORDER BY inspections.inspected_at DESC, inspections.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListInspectionsByID :many
SELECT sqlc.embed(records), sqlc.embed(inspections)
FROM inspections JOIN records ON records.id = inspections.id
WHERE inspections.tenant_id = sqlc.arg(tenant_id) AND inspections.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: ListSectionEntries :many
SELECT * FROM inspections
WHERE hive_id IN (sqlc.slice(hive_ids)) AND (has_brood_section OR has_honey_section)
ORDER BY hive_id, inspected_at, id;

-- name: SaveInspection :exec
INSERT INTO inspections (
    id, tenant_id, hive_id, inspected_at, queen_seen, eggs, open_brood, capped_brood,
    has_brood_section, brood_layers_added, brood_foundation_added, brood_drawn_added, brood_brood_added, brood_food_added, brood_deviation_reason,
    has_honey_section, honey_layers_added, honey_foundation_added, honey_drawn_added, honey_honey_added, honey_deviation_reason,
    swarm_cells, swarm_cells_removed, strength, comb_calmness, gentleness,
    weather, temperature_c, drone_brood_cut, hive_weight_kg, notes
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    hive_id = excluded.hive_id, inspected_at = excluded.inspected_at, queen_seen = excluded.queen_seen,
    eggs = excluded.eggs, open_brood = excluded.open_brood, capped_brood = excluded.capped_brood,
    has_brood_section = excluded.has_brood_section, brood_layers_added = excluded.brood_layers_added,
    brood_foundation_added = excluded.brood_foundation_added, brood_drawn_added = excluded.brood_drawn_added,
    brood_brood_added = excluded.brood_brood_added, brood_food_added = excluded.brood_food_added,
    brood_deviation_reason = excluded.brood_deviation_reason,
    has_honey_section = excluded.has_honey_section, honey_layers_added = excluded.honey_layers_added,
    honey_foundation_added = excluded.honey_foundation_added, honey_drawn_added = excluded.honey_drawn_added,
    honey_honey_added = excluded.honey_honey_added, honey_deviation_reason = excluded.honey_deviation_reason,
    swarm_cells = excluded.swarm_cells, swarm_cells_removed = excluded.swarm_cells_removed,
    strength = excluded.strength, comb_calmness = excluded.comb_calmness, gentleness = excluded.gentleness,
    weather = excluded.weather, temperature_c = excluded.temperature_c, drone_brood_cut = excluded.drone_brood_cut,
    hive_weight_kg = excluded.hive_weight_kg, notes = excluded.notes;

-- name: DeleteInspection :exec
DELETE FROM inspections WHERE id = ?;

-- name: ListInspectionRecordsOfHive :many
SELECT records.* FROM records JOIN inspections ON inspections.id = records.id WHERE inspections.hive_id = ? ORDER BY records.id;
