-- name: GetTask :one
SELECT sqlc.embed(records), sqlc.embed(tasks)
FROM tasks JOIN records ON records.id = tasks.id
WHERE tasks.tenant_id = ? AND tasks.id = ?;

-- name: ListTasks :many
SELECT sqlc.embed(records), sqlc.embed(tasks)
FROM tasks JOIN records ON records.id = tasks.id
WHERE tasks.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(hive_id) AS TEXT) IS NULL OR tasks.hive_id = CAST(sqlc.narg(hive_id) AS TEXT))
  AND (CAST(sqlc.narg(open) AS BOOLEAN) IS NULL OR (tasks.completed_at IS NULL) = CAST(sqlc.narg(open) AS BOOLEAN))
  AND (tasks.due_on > sqlc.arg(after_due) OR (tasks.due_on = sqlc.arg(after_due) AND tasks.id > sqlc.arg(after_id)))
ORDER BY tasks.due_on, tasks.id
LIMIT sqlc.arg(max_rows);

-- name: ListTasksByID :many
SELECT sqlc.embed(records), sqlc.embed(tasks)
FROM tasks JOIN records ON records.id = tasks.id
WHERE tasks.tenant_id = sqlc.arg(tenant_id) AND tasks.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveTask :exec
INSERT INTO tasks (id, tenant_id, title, hive_id, apiary_id, due_on, completed_at, notes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    title = excluded.title,
    hive_id = excluded.hive_id,
    apiary_id = excluded.apiary_id,
    due_on = excluded.due_on,
    completed_at = excluded.completed_at,
    notes = excluded.notes;

-- name: DeleteTask :exec
DELETE FROM tasks WHERE id = ?;

-- name: ListTaskRecordsOfApiary :many
SELECT records.* FROM records JOIN tasks ON tasks.id = records.id WHERE tasks.apiary_id = ? ORDER BY records.id;
