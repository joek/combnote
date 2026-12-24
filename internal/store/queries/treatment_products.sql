-- name: GetTreatmentProduct :one
SELECT sqlc.embed(records), sqlc.embed(treatment_products)
FROM treatment_products JOIN records ON records.id = treatment_products.id
WHERE treatment_products.tenant_id = ? AND treatment_products.id = ?;

-- name: ListTreatmentProducts :many
SELECT sqlc.embed(records), sqlc.embed(treatment_products)
FROM treatment_products JOIN records ON records.id = treatment_products.id
WHERE treatment_products.tenant_id = sqlc.arg(tenant_id)
  AND (treatment_products.name > sqlc.arg(after_name) OR (treatment_products.name = sqlc.arg(after_name) AND treatment_products.id > sqlc.arg(after_id)))
ORDER BY treatment_products.name, treatment_products.id
LIMIT sqlc.arg(max_rows);

-- name: ListTreatmentProductsByID :many
SELECT sqlc.embed(records), sqlc.embed(treatment_products)
FROM treatment_products JOIN records ON records.id = treatment_products.id
WHERE treatment_products.tenant_id = sqlc.arg(tenant_id) AND treatment_products.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveTreatmentProduct :exec
INSERT INTO treatment_products (id, tenant_id, name, active_substance, default_withdrawal_days, default_effect_days, notes)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name,
    active_substance = excluded.active_substance,
    default_withdrawal_days = excluded.default_withdrawal_days,
    default_effect_days = excluded.default_effect_days,
    notes = excluded.notes;

-- name: DeleteTreatmentProduct :exec
DELETE FROM treatment_products WHERE id = ?;

-- name: CountTreatmentsWithProduct :one
SELECT count(*) FROM treatments WHERE product_id = ?;
