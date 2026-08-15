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

-- Taxisnet identity accounts — the citizen credential store the ΑΑΔΕ IdP checks
-- at login. This is the REAL user table (username = ΑΦΜ, bcrypt password hash),
-- kept separate from the tax data in tax_records: one is auth, the other is the
-- fiscal record. A row exists once AADE provisions the citizen; password_hash is
-- NULL until the citizen activates (sets their own password). Account lockout
-- (failed_attempts / locked_until) throttles brute-force attempts.
CREATE TABLE IF NOT EXISTS taxisnet_accounts (
    afm                  TEXT PRIMARY KEY,                     -- username
    full_name            TEXT        NOT NULL DEFAULT '',
    email                TEXT        NOT NULL DEFAULT '',
    password_hash        TEXT,                                  -- bcrypt; NULL = not activated
    status               TEXT        NOT NULL DEFAULT 'provisioned', -- provisioned|active|disabled
    must_change_password BOOLEAN     NOT NULL DEFAULT false,
    failed_attempts      INT         NOT NULL DEFAULT 0,
    locked_until         TIMESTAMPTZ,
    last_login_at        TIMESTAMPTZ,
    source               TEXT        NOT NULL DEFAULT 'provisioned', -- seed | provisioned | self
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_taxisnet_status ON taxisnet_accounts(status);
