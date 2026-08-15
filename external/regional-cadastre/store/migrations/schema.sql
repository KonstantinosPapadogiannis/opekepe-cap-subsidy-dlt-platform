-- Regional external registry — the Περιφέρεια's own parcel registry (κτηματολόγιο
-- περιφέρειας), independent of the national ΛΠΙΣ. Two views per farmer: the ΚΑΠ
-- entitlement period and the annual ΕΑΕ (subsidy). This is Regional's sovereign
-- data: no other org's backend connects to this database.

-- One holding summary per (farmer, view).
CREATE TABLE IF NOT EXISTS land_holdings (
    afm            TEXT             NOT NULL,
    view           TEXT             NOT NULL,               -- ENTITLEMENT | SUBSIDY
    status         TEXT             NOT NULL DEFAULT 'VERIFIED',
    rejection_code TEXT             NOT NULL DEFAULT '',
    eligible_ha    DOUBLE PRECISION NOT NULL DEFAULT 0,     -- entitlement view
    declared_ha    DOUBLE PRECISION NOT NULL DEFAULT 0,     -- subsidy view
    validated_ha   DOUBLE PRECISION NOT NULL DEFAULT 0,     -- subsidy view
    diff_pct       DOUBLE PRECISION NOT NULL DEFAULT 0,     -- subsidy view
    parcel_count   INTEGER          NOT NULL DEFAULT 0,
    source         TEXT             NOT NULL DEFAULT 'seed', -- seed | provisioned
    created_at     TIMESTAMPTZ      NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ      NOT NULL DEFAULT now(),
    PRIMARY KEY (afm, view)
);

-- One row per parcel within a (farmer, view).
CREATE TABLE IF NOT EXISTS land_parcels (
    afm              TEXT             NOT NULL,
    view             TEXT             NOT NULL,
    parcel_id        TEXT             NOT NULL,
    eligible_ha      DOUBLE PRECISION NOT NULL DEFAULT 0,   -- entitlement view
    declared_ha      DOUBLE PRECISION NOT NULL DEFAULT 0,   -- subsidy view
    validated_ha     DOUBLE PRECISION NOT NULL DEFAULT 0,   -- subsidy view
    land_category    TEXT             NOT NULL DEFAULT '',
    municipality     TEXT             NOT NULL DEFAULT '', -- δήμος στον οποίο ανήκει το αγροτεμάχιο
    overlap_detected BOOLEAN          NOT NULL DEFAULT false,
    eligible_schemes TEXT[]           NOT NULL DEFAULT '{}', -- subsidy view (BISS, CRISS, …)
    coordinates      JSONB            NOT NULL DEFAULT '[]', -- GeoJSON ring [[lon,lat],…]
    PRIMARY KEY (afm, view, parcel_id)
);

-- Retro-add municipality to registries provisioned before the column existed.
ALTER TABLE land_parcels ADD COLUMN IF NOT EXISTS municipality TEXT NOT NULL DEFAULT '';
