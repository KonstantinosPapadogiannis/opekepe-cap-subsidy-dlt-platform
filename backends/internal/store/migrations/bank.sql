-- Bank external registry — the paying bank's Core Banking system. One account
-- per farmer, keyed by ΑΦΜ, plus the execution scenario the mock reproduced
-- (first-attempt success/failure and the retry outcome for the PAYMENT_FAILURE
-- case). This is the Bank's sovereign data: no other org connects to it.
CREATE TABLE IF NOT EXISTS bank_accounts (
    afm                  TEXT        PRIMARY KEY,
    iban                 TEXT        NOT NULL DEFAULT '',
    bank_name            TEXT        NOT NULL DEFAULT '',
    swift                TEXT        NOT NULL DEFAULT '',
    account_holder       TEXT        NOT NULL DEFAULT '',
    -- first execution attempt
    success              BOOLEAN     NOT NULL DEFAULT true,
    bank_reference       TEXT        NOT NULL DEFAULT '',
    error_code           TEXT        NOT NULL DEFAULT '',
    error_message        TEXT        NOT NULL DEFAULT '',
    -- retry (only meaningful for the PAYMENT_FAILURE scenario)
    retry_success        BOOLEAN     NOT NULL DEFAULT false,
    retry_bank_reference TEXT        NOT NULL DEFAULT '',
    -- provenance
    source               TEXT        NOT NULL DEFAULT 'seed', -- seed | provisioned
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
