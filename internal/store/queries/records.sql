-- name: NextChange :one
UPDATE tenants SET change_seq = change_seq + 1 WHERE id = ? RETURNING change_seq;

-- name: GetLatestChange :one
SELECT change_seq FROM tenants WHERE id = ?;

-- name: GetRecord :one
SELECT * FROM records WHERE id = ?;

-- name: CreateRecord :exec
INSERT INTO records (id, tenant_id, type, version, change_seq, deleted, created_at, created_by, updated_at, updated_by)
VALUES (sqlc.arg(id), sqlc.arg(tenant_id), sqlc.arg(type), 1, sqlc.arg(change_seq), FALSE, sqlc.arg(now), sqlc.arg(user_id), sqlc.arg(now), sqlc.arg(user_id));

-- name: TouchRecord :exec
UPDATE records
SET version = version + 1, change_seq = sqlc.arg(change_seq), deleted = sqlc.arg(deleted), updated_at = sqlc.arg(now), updated_by = sqlc.arg(user_id)
WHERE id = sqlc.arg(id);

-- name: ListChangedRecords :many
SELECT * FROM records
WHERE tenant_id = sqlc.arg(tenant_id) AND change_seq > sqlc.arg(after_seq)
ORDER BY change_seq LIMIT sqlc.arg(max_rows);

-- name: RenumberRecord :exec
UPDATE records SET change_seq = sqlc.arg(change_seq) WHERE id = sqlc.arg(id);

-- name: ListRecordsOfHive :many
-- Everything that is deleted together with a hive.
SELECT records.* FROM records WHERE records.id IN (
    SELECT inspections.id FROM inspections WHERE inspections.hive_id = sqlc.arg(hive_id)
    UNION ALL SELECT varroa_counts.id FROM varroa_counts WHERE varroa_counts.hive_id = sqlc.arg(hive_id)
    UNION ALL SELECT queens.id FROM queens WHERE queens.hive_id = sqlc.arg(hive_id)
    UNION ALL SELECT feedings.id FROM feedings WHERE feedings.hive_id = sqlc.arg(hive_id)
    UNION ALL SELECT harvests.id FROM harvests WHERE harvests.hive_id = sqlc.arg(hive_id)
    UNION ALL SELECT tasks.id FROM tasks WHERE tasks.hive_id = sqlc.arg(hive_id)
) ORDER BY records.id;
