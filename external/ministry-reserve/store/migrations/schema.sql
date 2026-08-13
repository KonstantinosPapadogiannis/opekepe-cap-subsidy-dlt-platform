-- Ministry external registry — the Εθνικό Απόθεμα Δικαιωμάτων (National Reserve).
-- Unlike the other registries this is not keyed by ΑΦΜ: it is a single global
-- budget per ΚΑΠ period (capacity + how many entitlements have been committed)
-- plus the entitlement value / young-farmer bonus parameters. This is the
-- Ministry's sovereign data — only backend.ministry connects to it.
CREATE TABLE IF NOT EXISTS national_reserve (
    kap_period        TEXT             PRIMARY KEY,
    capacity          INTEGER          NOT NULL,
    consumed          INTEGER          NOT NULL DEFAULT 0,
    entitlement_value DOUBLE PRECISION NOT NULL DEFAULT 0,
    bonus_rate        DOUBLE PRECISION NOT NULL DEFAULT 0,
    updated_at        TIMESTAMPTZ      NOT NULL DEFAULT now()
);
