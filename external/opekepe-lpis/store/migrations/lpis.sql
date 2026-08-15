-- OPEKEPE external registry — the national ΛΠΙΣ (Land Parcel Identification
-- System), owned exclusively by OPEKEPE (Decision #9). After the Regional
-- authority records its parcel data, OPEKEPE cross-checks it against this
-- authoritative national registry to produce the final LAND hectares. One
-- holding summary per (farmer, view); the on-chain cross-check needs only the
-- aggregate official area, parcel count and (for the ΕΑΕ) the hectare diff.
CREATE TABLE IF NOT EXISTS lpis_holdings (
    afm            TEXT             NOT NULL,
    view           TEXT             NOT NULL,               -- ENTITLEMENT | SUBSIDY
    status         TEXT             NOT NULL DEFAULT 'VERIFIED',
    rejection_code TEXT             NOT NULL DEFAULT '',
    official_ha    DOUBLE PRECISION NOT NULL DEFAULT 0,     -- national authoritative hectares
    parcel_count   INTEGER          NOT NULL DEFAULT 0,
    diff_pct       DOUBLE PRECISION NOT NULL DEFAULT 0,     -- subsidy view
    source         TEXT             NOT NULL DEFAULT 'seed', -- seed | provisioned
    created_at     TIMESTAMPTZ      NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ      NOT NULL DEFAULT now(),
    PRIMARY KEY (afm, view)
);
