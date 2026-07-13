-- AADE external registry — the Φορολογικό Μητρώο (tax register) as the ΑΑΔΕ
-- backend sees it. One row per taxpayer, keyed by ΑΦΜ. This is AADE's sovereign
-- data: no other org's backend has a connection to this database.
CREATE TABLE IF NOT EXISTS tax_records (
    afm                TEXT PRIMARY KEY,
    tax_compliant      BOOLEAN          NOT NULL DEFAULT false,
    confirmed_category TEXT             NOT NULL DEFAULT '',
    insurance_active   BOOLEAN          NOT NULL DEFAULT false,
    rejection_code     TEXT             NOT NULL DEFAULT '',
    -- private (→ OPEKEPE↔AADE PDC, never public world state)
    tax_id             TEXT             NOT NULL DEFAULT '',
    amka               TEXT             NOT NULL DEFAULT '',
    annual_income      DOUBLE PRECISION NOT NULL DEFAULT 0,
    debt_amount        DOUBLE PRECISION NOT NULL DEFAULT 0,
    clearance_date     TEXT             NOT NULL DEFAULT '',
    farmer_since_year  INTEGER          NOT NULL DEFAULT 0,
    insurance_class    TEXT             NOT NULL DEFAULT '',
    tax_office         TEXT             NOT NULL DEFAULT '',
    -- provenance
    source             TEXT             NOT NULL DEFAULT 'seed',  -- seed | provisioned
    created_at         TIMESTAMPTZ      NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ      NOT NULL DEFAULT now()
);
