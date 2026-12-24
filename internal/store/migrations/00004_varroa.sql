-- +goose Up
CREATE TABLE varroa_counts (
    id           TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id    TEXT NOT NULL,
    hive_id      TEXT NOT NULL REFERENCES hives (id),
    method       TEXT NOT NULL,
    mites        BIGINT NOT NULL,
    counted_at   BIGINT NOT NULL,
    period_start BIGINT, -- only for mite_drop
    bees         BIGINT, -- only for samples
    notes        TEXT
);
CREATE INDEX varroa_counts_tenant_id ON varroa_counts (tenant_id, counted_at, id);
CREATE INDEX varroa_counts_hive_id ON varroa_counts (hive_id, counted_at, id);

CREATE TABLE treatment_products (
    id                      TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id               TEXT NOT NULL,
    name                    TEXT NOT NULL,
    active_substance        TEXT,
    default_withdrawal_days BIGINT NOT NULL,
    default_effect_days     BIGINT NOT NULL,
    notes                   TEXT
);
CREATE INDEX treatment_products_tenant_id ON treatment_products (tenant_id, name, id);

CREATE TABLE treatments (
    id              TEXT PRIMARY KEY REFERENCES records (id) ON DELETE CASCADE,
    tenant_id       TEXT NOT NULL,
    hive_id         TEXT NOT NULL REFERENCES hives (id),
    product_id      TEXT NOT NULL REFERENCES treatment_products (id),
    type            TEXT NOT NULL,
    method          TEXT NOT NULL,
    started_at      BIGINT NOT NULL, -- the first application
    removed_at      BIGINT,
    effect_until    BIGINT,          -- NULL while a continuous treatment is running
    effect_days     BIGINT NOT NULL,
    withdrawal_days BIGINT NOT NULL,
    veterinarian    TEXT,
    notes           TEXT
);
CREATE INDEX treatments_tenant_id ON treatments (tenant_id, started_at, id);
CREATE INDEX treatments_hive_id ON treatments (hive_id, started_at, id);
CREATE INDEX treatments_product_id ON treatments (product_id);

CREATE TABLE treatment_applications (
    treatment_id     TEXT NOT NULL REFERENCES treatments (id) ON DELETE CASCADE,
    position         BIGINT NOT NULL, -- in order of time
    applied_at       BIGINT NOT NULL,
    amount           DOUBLE PRECISION NOT NULL,
    unit             TEXT NOT NULL,
    batch_number     TEXT,
    supplier_name    TEXT,
    supplier_address TEXT,
    receipt_number   TEXT,
    duration_days    BIGINT,
    treated_by       TEXT,
    notes            TEXT,
    PRIMARY KEY (treatment_id, position)
);

-- +goose Down
DELETE FROM records WHERE type IN ('varroa_count', 'treatment', 'treatment_product');
DROP TABLE treatment_applications;
DROP TABLE treatments;
DROP TABLE treatment_products;
DROP TABLE varroa_counts;
