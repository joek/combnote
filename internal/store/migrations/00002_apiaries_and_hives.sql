-- +goose Up

-- Number of the latest change to the beekeeping records of the tenant.
ALTER TABLE tenants ADD COLUMN change_seq BIGINT NOT NULL DEFAULT 0;

-- One row for every beekeeping record of any type. The type's own table holds the
-- content under the same ID. Deleted records keep their row here, without content,
-- so that offline clients learn about the deletion.
CREATE TABLE records (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    type       TEXT NOT NULL,
    version    BIGINT NOT NULL,
    change_seq BIGINT NOT NULL,
    deleted    BOOLEAN NOT NULL,
    created_at BIGINT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id),
    updated_at BIGINT NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users (id),
    UNIQUE (tenant_id, change_seq)
);

CREATE TABLE apiaries (
    id        TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id TEXT NOT NULL,
    name      TEXT NOT NULL,
    address   TEXT,
    latitude  DOUBLE PRECISION,
    longitude DOUBLE PRECISION,
    notes     TEXT
);
CREATE INDEX apiaries_tenant_id ON apiaries (tenant_id, name, id);

CREATE TABLE hives (
    id                     TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id              TEXT NOT NULL,
    name                   TEXT NOT NULL,
    kind                   TEXT,
    status                 TEXT NOT NULL,
    status_changed_at      BIGINT,
    apiary_id              TEXT NOT NULL REFERENCES apiaries (id), -- the latest placement
    split_from_hive_id     TEXT REFERENCES hives (id),
    merged_into_hive_id    TEXT REFERENCES hives (id),
    -- The setup of both sections is NULL if layers and frames are not tracked.
    brood_frames_per_layer BIGINT,
    brood_initial_layers   BIGINT,
    brood_initial_frames   BIGINT,
    honey_frames_per_layer BIGINT,
    honey_initial_layers   BIGINT,
    honey_initial_frames   BIGINT,
    notes                  TEXT
);
CREATE INDEX hives_tenant_id ON hives (tenant_id, name, id);
CREATE INDEX hives_apiary_id ON hives (apiary_id);
CREATE INDEX hives_split_from_hive_id ON hives (split_from_hive_id);
CREATE INDEX hives_merged_into_hive_id ON hives (merged_into_hive_id);

CREATE TABLE hive_placements (
    hive_id   TEXT NOT NULL REFERENCES hives (id) ON DELETE CASCADE,
    since     BIGINT NOT NULL,
    apiary_id TEXT NOT NULL REFERENCES apiaries (id),
    PRIMARY KEY (hive_id, since)
);
CREATE INDEX hive_placements_apiary_id ON hive_placements (apiary_id);

-- +goose Down
DROP TABLE hive_placements;
DROP TABLE hives;
DROP TABLE apiaries;
DROP TABLE records;
ALTER TABLE tenants DROP COLUMN change_seq;
