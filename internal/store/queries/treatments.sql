-- name: GetTreatment :one
SELECT sqlc.embed(records), sqlc.embed(treatments)
FROM treatments JOIN records ON records.id = treatments.id
WHERE treatments.tenant_id = ? AND treatments.id = ?;

-- name: ListTreatments :many
SELECT sqlc.embed(records), sqlc.embed(treatments)
FROM treatments JOIN records ON records.id = treatments.id
WHERE treatments.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(hive_id) AS TEXT) IS NULL OR treatments.hive_id = CAST(sqlc.narg(hive_id) AS TEXT))
  AND treatments.started_at >= sqlc.arg(from_time)
  AND treatments.started_at < sqlc.arg(to_time)
  AND (treatments.started_at < sqlc.arg(before_time) OR (treatments.started_at = sqlc.arg(before_time) AND treatments.id < sqlc.arg(before_id)))
ORDER BY treatments.started_at DESC, treatments.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListTreatmentsByID :many
SELECT sqlc.embed(records), sqlc.embed(treatments)
FROM treatments JOIN records ON records.id = treatments.id
WHERE treatments.tenant_id = sqlc.arg(tenant_id) AND treatments.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveTreatment :exec
INSERT INTO treatments (id, tenant_id, hive_id, product_id, type, method, started_at, removed_at, effect_until, effect_days, withdrawal_days, veterinarian, notes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    hive_id = excluded.hive_id,
    product_id = excluded.product_id,
    type = excluded.type,
    method = excluded.method,
    started_at = excluded.started_at,
    removed_at = excluded.removed_at,
    effect_until = excluded.effect_until,
    effect_days = excluded.effect_days,
    withdrawal_days = excluded.withdrawal_days,
    veterinarian = excluded.veterinarian,
    notes = excluded.notes;

-- name: DeleteTreatment :exec
DELETE FROM treatments WHERE id = ?;

-- name: ListTreatmentsOfHive :many
SELECT * FROM treatments WHERE hive_id = ? ORDER BY started_at, id;

-- name: CountTreatmentsOfHive :one
SELECT count(*) FROM treatments WHERE hive_id = ?;

-- name: ListApplications :many
SELECT * FROM treatment_applications WHERE treatment_id IN (sqlc.slice(treatment_ids)) ORDER BY treatment_id, position;

-- name: CreateApplication :exec
INSERT INTO treatment_applications (
    treatment_id, position, applied_at, amount, unit, batch_number, supplier_name, supplier_address,
    receipt_number, duration_days, treated_by, notes
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: DeleteApplications :exec
DELETE FROM treatment_applications WHERE treatment_id = ?;
