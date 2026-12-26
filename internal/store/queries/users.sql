-- name: UpsertUser :one
INSERT INTO users (id, issuer, subject, name, email, email_verified, created_at, last_login_at)
VALUES (sqlc.arg(id), sqlc.arg(issuer), sqlc.arg(subject), sqlc.arg(name), sqlc.arg(email), sqlc.arg(email_verified), sqlc.arg(now), sqlc.arg(now))
ON CONFLICT (issuer, subject) DO UPDATE
SET name = excluded.name, email = excluded.email, email_verified = excluded.email_verified, last_login_at = excluded.last_login_at
RETURNING *;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?);

-- name: GetSessionUser :one
SELECT users.* FROM sessions JOIN users ON users.id = sessions.user_id
WHERE sessions.token_hash = sqlc.arg(token_hash) AND sessions.expires_at > sqlc.arg(now);

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= sqlc.arg(now);

-- name: ListUserMemberships :many
SELECT sqlc.embed(tenants), memberships.role
FROM memberships JOIN tenants ON tenants.id = memberships.tenant_id
WHERE memberships.user_id = ?
ORDER BY tenants.name, tenants.id;

-- name: SetDisplayName :one
UPDATE users SET display_name = sqlc.arg(display_name) WHERE id = sqlc.arg(id) RETURNING *;

-- name: SetAvatar :one
UPDATE users SET avatar = sqlc.arg(avatar) WHERE id = sqlc.arg(id) RETURNING *;
