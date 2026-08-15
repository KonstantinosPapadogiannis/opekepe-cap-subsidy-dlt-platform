-- OPEKEPE registration_requests — farmer onboarding applications (Taxisnet → OTP).
CREATE TABLE IF NOT EXISTS registration_requests (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    afm             TEXT NOT NULL,
    full_name       TEXT NOT NULL DEFAULT '',
    email           TEXT NOT NULL DEFAULT '',
    phone           TEXT NOT NULL DEFAULT '',
    category        TEXT NOT NULL DEFAULT 'PROFESSIONAL',
    birth_year      INT  NOT NULL DEFAULT 0,
    taxisnet_sub    TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'pending_review',
    ca_secret_hash  TEXT,
    secret_sent_at  TIMESTAMPTZ,
    rejection_reason TEXT,
    approved_by     TEXT,
    approved_at     TIMESTAMPTZ,
    enrolled_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_reg_status ON registration_requests(status);
CREATE INDEX IF NOT EXISTS idx_reg_created ON registration_requests(created_at DESC);

-- Young-farmer diploma: the IPFS/Kubo CID of the uploaded degree PDF, held here
-- while the request is pending_review and copied on-chain (Farmer.DegreeIPFS) at
-- approval. NULL for PROFESSIONAL and for any pre-feature row. Idempotent ALTER so
-- it applies to an already-created table too (CREATE TABLE above won't re-run).
ALTER TABLE registration_requests ADD COLUMN IF NOT EXISTS degree_ipfs_cid TEXT;

-- «Ένας αγρότης, μία εγγραφή» — αλλά μια απορριπτική απόφαση δεν αποκλείει νέα αίτηση.
-- Το παλιό UNIQUE(afm) απαγόρευε κάθε δεύτερη γραμμή, οπότε ένα θολό δικαιολογητικό
-- κλείδωνε τον αγρότη έξω από το μητρώο για πάντα. Το μερικό ευρετήριο κρατά ακέραιο τον
-- κανόνα εκεί που πρέπει — το πολύ μία ΕΝΕΡΓΗ αίτηση/εγγραφή ανά ΑΦΜ (pending_review,
-- approved, enrolled) — και αφήνει όσες απορριφθείσες γραμμές χρειαστεί να συσσωρευτούν
-- ως μόνιμο ιστορικό ελέγχου. Idempotent, ώστε να εφαρμόζεται και σε ήδη στημένη βάση.
ALTER TABLE registration_requests DROP CONSTRAINT IF EXISTS registration_requests_afm_key;
CREATE UNIQUE INDEX IF NOT EXISTS registration_requests_afm_active
    ON registration_requests(afm) WHERE status <> 'rejected';
