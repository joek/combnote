-- name: CreateTenant :one
INSERT INTO tenants (id, name, created_at) VALUES (?, ?, ?) RETURNING *;

-- name: GetTenant :one
SELECT * FROM tenants WHERE id = ?;

-- name: ListTenants :many
SELECT * FROM tenants WHERE id > sqlc.arg(after_id) ORDER BY id LIMIT sqlc.arg(max_rows);

-- name: UpdateTenant :one
UPDATE tenants SET name = ?, address = ?, email = ?, phone = ?, registration_number = ? WHERE id = ? RETURNING *;

-- name: GetMemberRole :one
SELECT role FROM memberships WHERE tenant_id = ? AND user_id = ?;

-- name: ListMembers :many
SELECT sqlc.embed(users), memberships.role, memberships.joined_at
FROM memberships JOIN users ON users.id = memberships.user_id
WHERE memberships.tenant_id = ?
ORDER BY users.name, users.id;

-- name: GetMember :one
SELECT sqlc.embed(users), memberships.role, memberships.joined_at
FROM memberships JOIN users ON users.id = memberships.user_id
WHERE memberships.tenant_id = ? AND memberships.user_id = ?;

-- name: CountMembersByEmail :one
SELECT count(*) FROM memberships JOIN users ON users.id = memberships.user_id
WHERE memberships.tenant_id = ? AND users.email_verified AND users.email = ?;

-- name: CountOtherOwners :one
SELECT count(*) FROM memberships WHERE tenant_id = ? AND role = 'owner' AND user_id <> ?;

-- name: SetMembership :exec
INSERT INTO memberships (tenant_id, user_id, role, joined_at) VALUES (?, ?, ?, ?)
ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = excluded.role;

-- name: DeleteMembership :exec
DELETE FROM memberships WHERE tenant_id = ? AND user_id = ?;

-- name: CreateInvitation :one
INSERT INTO invitations (id, tenant_id, email, role, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (tenant_id, email) DO NOTHING
RETURNING *;

-- name: ListInvitations :many
SELECT * FROM invitations WHERE tenant_id = ? ORDER BY id;

-- name: DeleteInvitation :execrows
DELETE FROM invitations WHERE tenant_id = ? AND id = ?;

-- name: TakeInvitations :many
DELETE FROM invitations WHERE email = ? RETURNING *;

-- name: CreateApiToken :one
INSERT INTO api_tokens (id, tenant_id, name, role, access, token_hash, created_by, created_at, expires_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: ListApiTokens :many
SELECT * FROM api_tokens WHERE tenant_id = ? ORDER BY id;

-- name: DeleteApiToken :execrows
DELETE FROM api_tokens WHERE tenant_id = ? AND id = ?;

-- name: DeleteApiTokensOfUser :exec
DELETE FROM api_tokens WHERE tenant_id = ? AND created_by = ?;

-- name: GetApiTokenByHash :one
SELECT sqlc.embed(api_tokens), sqlc.embed(users)
FROM api_tokens JOIN users ON users.id = api_tokens.created_by
WHERE api_tokens.token_hash = sqlc.arg(token_hash)
  AND (api_tokens.expires_at IS NULL OR api_tokens.expires_at > sqlc.arg(now));

-- name: TouchApiToken :exec
UPDATE api_tokens SET last_used_at = sqlc.arg(now) WHERE id = sqlc.arg(id);
