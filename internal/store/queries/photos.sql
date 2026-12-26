-- name: GetPhoto :one
SELECT sqlc.embed(records), sqlc.embed(photos)
FROM photos JOIN records ON records.id = photos.id
WHERE photos.tenant_id = ? AND photos.id = ?;

-- name: ListPhotos :many
SELECT sqlc.embed(records), sqlc.embed(photos)
FROM photos JOIN records ON records.id = photos.id
WHERE photos.tenant_id = sqlc.arg(tenant_id)
  AND (CAST(sqlc.narg(owner_type) AS TEXT) IS NULL OR photos.owner_type = CAST(sqlc.narg(owner_type) AS TEXT))
  AND (CAST(sqlc.narg(owner_id) AS TEXT) IS NULL OR photos.owner_id = CAST(sqlc.narg(owner_id) AS TEXT))
  AND (records.created_at < sqlc.arg(before_time) OR (records.created_at = sqlc.arg(before_time) AND photos.id < sqlc.arg(before_id)))
ORDER BY records.created_at DESC, photos.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListPhotosByID :many
SELECT sqlc.embed(records), sqlc.embed(photos)
FROM photos JOIN records ON records.id = photos.id
WHERE photos.tenant_id = sqlc.arg(tenant_id) AND photos.id IN (sqlc.slice(ids))
ORDER BY records.change_seq;

-- name: ListPhotoRecordsOf :many
SELECT records.* FROM records JOIN photos ON photos.id = records.id WHERE photos.owner_id = ? ORDER BY records.id;

-- name: SavePhoto :exec
INSERT INTO photos (id, tenant_id, owner_type, owner_id, taken_at, caption)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    owner_type = excluded.owner_type,
    owner_id = excluded.owner_id,
    taken_at = excluded.taken_at,
    caption = excluded.caption;

-- name: SetPhotoContent :exec
UPDATE photos SET content_type = ?, size = ?, sha256 = ? WHERE id = ?;

-- name: DeletePhoto :exec
DELETE FROM photos WHERE id = ?;

-- name: CreateDeletedPhoto :exec
INSERT INTO deleted_photos (id, tenant_id, deleted_at) VALUES (?, ?, ?);

-- name: ListDeletedPhotos :many
SELECT * FROM deleted_photos WHERE deleted_at <= sqlc.arg(until) ORDER BY deleted_at LIMIT 1000;

-- name: DropDeletedPhoto :exec
DELETE FROM deleted_photos WHERE id = ?;
