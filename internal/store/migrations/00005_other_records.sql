-- +goose Up
CREATE TABLE tags (
    id        TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id TEXT NOT NULL,
    type      TEXT NOT NULL,
    value     TEXT NOT NULL,
    hive_id   TEXT REFERENCES hives (id),
    UNIQUE (tenant_id, type, value)
);
CREATE INDEX tags_hive_id ON tags (hive_id);

CREATE TABLE queens (
    id              TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id       TEXT NOT NULL,
    hive_id         TEXT REFERENCES hives (id),
    year            BIGINT,
    mark_color      TEXT,
    mark_number     TEXT,
    studbook_number TEXT,
    origin          TEXT,
    introduced_at   BIGINT,
    ended_at        BIGINT,
    notes           TEXT
);
CREATE INDEX queens_tenant_id ON queens (tenant_id);
CREATE INDEX queens_hive_id ON queens (hive_id);

CREATE TABLE feedings (
    id        TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id TEXT NOT NULL,
    hive_id   TEXT NOT NULL REFERENCES hives (id),
    fed_at    BIGINT NOT NULL,
    type      TEXT NOT NULL,
    amount    DOUBLE PRECISION NOT NULL,
    unit      TEXT NOT NULL,
    notes     TEXT
);
CREATE INDEX feedings_tenant_id ON feedings (tenant_id, fed_at, id);
CREATE INDEX feedings_hive_id ON feedings (hive_id, fed_at, id);

CREATE TABLE harvests (
    id                    TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id             TEXT NOT NULL,
    hive_id               TEXT NOT NULL REFERENCES hives (id),
    harvested_at          BIGINT NOT NULL,
    weight_kg             DOUBLE PRECISION NOT NULL,
    honey_type            TEXT,
    water_content_percent DOUBLE PRECISION,
    notes                 TEXT
);
CREATE INDEX harvests_tenant_id ON harvests (tenant_id, harvested_at, id);
CREATE INDEX harvests_hive_id ON harvests (hive_id, harvested_at, id);

CREATE TABLE tasks (
    id           TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id    TEXT NOT NULL,
    title        TEXT NOT NULL,
    hive_id      TEXT REFERENCES hives (id),
    apiary_id    TEXT REFERENCES apiaries (id),
    due_on       TEXT NOT NULL, -- YYYY-MM-DD, or 'none', which sorts after all dates
    completed_at BIGINT,
    notes        TEXT
);
CREATE INDEX tasks_tenant_id ON tasks (tenant_id, due_on, id);
CREATE INDEX tasks_hive_id ON tasks (hive_id);
CREATE INDEX tasks_apiary_id ON tasks (apiary_id);

-- +goose Down
DELETE FROM records WHERE type IN ('tag', 'queen', 'feeding', 'harvest', 'task');
DROP TABLE tasks;
DROP TABLE harvests;
DROP TABLE feedings;
DROP TABLE queens;
DROP TABLE tags;
