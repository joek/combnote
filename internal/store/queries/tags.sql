-- name: GetTag :one
SELECT sqlc.embed(records), sqlc.embed(tags)
FROM tags JOIN records ON records.id = tags.id
WHERE tags.tenant_id = ? AND tags.id = ?;

-- name: ListTags :many
SELECT sqlc.embed(records), sqlc.embed(tags)
FROM tags JOIN records ON records.id = tags.id
WHERE tags.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(hive_id) AS TEXT) IS NULL OR tags.hive_id = CAST(sqlc.narg(hive_id) AS TEXT))
  AND (CAST(sqlc.narg(type) AS TEXT) IS NULL OR tags.type = CAST(sqlc.narg(type) AS TEXT))
  AND (CAST(sqlc.narg(value) AS TEXT) IS NULL OR tags.value = CAST(sqlc.narg(value) AS TEXT))
  AND (records.created_at < sqlc.arg(before_time) OR (records.created_at = sqlc.arg(before_time) AND tags.id < sqlc.arg(before_id)))
ORDER BY records.created_at DESC, tags.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListTagsByID :many
SELECT sqlc.embed(records), sqlc.embed(tags)
FROM tags JOIN records ON records.id = tags.id
WHERE tags.tenant_id = sqlc.arg(tenant_id) AND tags.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: SaveTag :exec
INSERT INTO tags (id, tenant_id, type, value, hive_id)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    type = excluded.type,
    value = excluded.value,
    hive_id = excluded.hive_id;

-- name: DeleteTag :exec
DELETE FROM tags WHERE id = ?;

-- name: FindTag :one
SELECT id FROM tags WHERE tenant_id = ? AND type = ? AND value = ?;

-- name: ListTagRecordsOfHive :many
SELECT records.* FROM records JOIN tags ON tags.id = records.id WHERE tags.hive_id = ? ORDER BY records.id;

-- name: ReleaseTags :exec
UPDATE tags SET hive_id = NULL WHERE hive_id = ?;
