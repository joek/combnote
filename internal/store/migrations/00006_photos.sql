-- +goose Up
CREATE TABLE photos (
    id           TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id    TEXT NOT NULL,
    owner_type   TEXT NOT NULL,
    owner_id     TEXT NOT NULL REFERENCES records (id),
    taken_at     BIGINT,
    caption      TEXT,
    -- NULL until the image has been uploaded
    content_type TEXT,
    size         BIGINT,
    sha256       TEXT
);
CREATE INDEX photos_tenant_id ON photos (tenant_id);
CREATE INDEX photos_owner_id ON photos (owner_id);

-- Photos whose files are deleted after a grace period.
CREATE TABLE deleted_photos (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL,
    deleted_at BIGINT NOT NULL
);

-- +goose Down
DELETE FROM records WHERE type = 'photo';
DROP TABLE deleted_photos;
DROP TABLE photos;
