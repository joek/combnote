-- +goose Up
CREATE TABLE inspections (
    id                       TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id                TEXT NOT NULL,
    hive_id                  TEXT NOT NULL REFERENCES hives (id),
    inspected_at             BIGINT NOT NULL,
    queen_seen               BOOLEAN,
    eggs                     DOUBLE PRECISION,
    open_brood               DOUBLE PRECISION,
    capped_brood             DOUBLE PRECISION,
    -- Whether the inspection has an entry for the section. If not, its columns are NULL.
    has_brood_section        BOOLEAN NOT NULL,
    brood_layers_added       BIGINT,
    brood_foundation_added   BIGINT,
    brood_drawn_added        BIGINT,
    brood_brood_added        BIGINT,
    brood_food_added         BIGINT,
    brood_deviation_reason   TEXT,
    has_honey_section        BOOLEAN NOT NULL,
    honey_layers_added       BIGINT,
    honey_foundation_added   BIGINT,
    honey_drawn_added        BIGINT,
    honey_honey_added        BIGINT,
    honey_deviation_reason   TEXT,
    swarm_cells              TEXT,
    swarm_cells_removed      BOOLEAN,
    strength                 DOUBLE PRECISION,
    comb_calmness            DOUBLE PRECISION,
    gentleness               DOUBLE PRECISION,
    weather                  TEXT,
    temperature_c            DOUBLE PRECISION,
    drone_brood_cut          BOOLEAN,
    hive_weight_kg           DOUBLE PRECISION,
    notes                    TEXT
);
CREATE INDEX inspections_tenant_id ON inspections (tenant_id, inspected_at, id);
CREATE INDEX inspections_hive_id ON inspections (hive_id, inspected_at, id);

-- +goose Down
DELETE FROM records WHERE type = 'inspection';
DROP TABLE inspections;
