# tests/

Ένας φάκελος, 10 τύποι tests. **Κανόνας:** όλος ο test κώδικας ζει εδώ μέσα, ΟΧΙ
colocated στα app modules (`backends/`, `chaincodes/`, `frontends/`) — ώστε
κανένα test tooling/dependency να μην μπορεί ποτέ να καταλήξει σε production
κώδικα ή Docker image. Η μοναδική τεκμηριωμένη εξαίρεση (compiler-enforced,
όχι επιλογή) περιγράφεται στο [`unit/README.md`](unit/README.md).

## Δομή

| Φάκελος | Τύπος | Χρειάζεται stack πάνω; |
|---|---|---|
| [`unit/`](unit/README.md) | Unit | Όχι |
| `integration/` | Integration | Ναι |
| `e2e/` | End-to-End | Ναι |
| `regression/` | Regression | Ναι |
| `smoke/` | Smoke | Ναι |
| `security/` | Security | Όχι (static/dependency analysis) |
| `static-analysis/` | Static Analysis | Όχι |
| [`performance/`](performance/README.md) | **Επίδοση** (Μ-1…Μ-6) | Ναι |
| `conformance/` | **Συμμόρφωση αρχιτεκτονικής** (ΕΕ-1/3/4) | Ναι |
| `resilience/` | **Ανθεκτικότητα / χάος** (Μ-4, ΕΕ-5) | Ναι — και τη ΣΠΑΕΙ |
| `harness/` | — | Lifecycle wrapper (`stack.sh`), όχι test suite |

### Τα τρία τελευταία είναι άλλο είδος ελέγχου

Τα επτά πρώτα ελέγχουν αν ο **κώδικας** κάνει ό,τι λέει. Τα τρία τελευταία
ελέγχουν αν η **αρχιτεκτονική** κάνει ό,τι λέει — δηλαδή απαντούν στα ερευνητικά
ερωτήματα ΕΕ-1…ΕΕ-5 του `docs/16 §1`. Ο πλήρης χάρτης «ερώτημα → έλεγχος →
τεκμήριο», μαζί με το τι είναι ασφαλές σε παραγωγή και τι όχι:

📄 **[`docs/29. PRODUCTION TEST PLAN & RESEARCH-QUESTION MAPPING.md`](../docs/29.%20PRODUCTION%20TEST%20PLAN%20%26%20RESEARCH-QUESTION%20MAPPING.md)**

```
make bench-probe        # η ΠΥΛΗ — καθαρές αναγνώσεις, ασφαλές παντού
make test-research      # ΕΕ-1 + ΕΕ-3, χωρίς εγγραφές και χωρίς ζημιά
make test-conformance   # το ίδιο, ρητά
make test-performance   # Μ-1 + Μ-2 + MVCC — ΓΡΑΦΕΙ στο καθολικό
make test-resilience    # Μ-4 — ΣΤΑΜΑΤΑ κόμβους συναίνεσης, ΠΟΤΕ αυτόματα
```

Κανένα από αυτά δεν μπαίνει στο `test-all`: τρέχουν σε ζωντανό δίκτυο, κάποια
γράφουν σε **αμετάβλητο** καθολικό και ένα σταματά τη συναίνεση. Τρέχονται από
άνθρωπο που ξέρει σε ποιο μηχάνημα βρίσκεται.

## Prerequisites

- Go 1.21+
- Node.js 22 (`npm install` μέσα στο `tests/` για τα JS/TS suites — unit/frontend,
  regression, e2e)
- Docker + το ήδη υπάρχον `deploy/` stack (τα integration/e2e/regression/smoke
  suites μιλάνε σε live services, δεν τα mock-άρουν)
- Προαιρετικά για static-analysis/security (το κάθε script δίνει σαφές μήνυμα
  εγκατάστασης αν λείπουν): `golangci-lint`, `shellcheck`, `gosec`,
  `govulncheck`

## Πώς τρέχει το κάθε suite

Όλα τα παρακάτω τρέχουν από μέσα στο `tests/` (`cd tests && make <target>`).

```
make test-unit          # go test ./... σε ΚΑΘΕ module (chaincodes/external/
                         # backends — τα tests ζουν δίπλα στον κώδικά τους) +
                         # vitest (frontend) — ΔΕΝ χρειάζεται stack
make test-static         # golangci-lint + eslint (ανά frontend) + shellcheck
make test-security        # govulncheck + npm audit + gosec
make test-smoke           # ./harness/stack.sh up (reuse-if-running) → health checks
make test-integration     # ./harness/stack.sh up → REST↔ledger cross-check
make test-e2e              # ./harness/stack.sh up → Playwright (farmer-portal)
make test-regression       # ./harness/stack.sh up → vitest (regression specs)
make test-all               # όλα τα παραπάνω, με τη σειρά
make test-pentest            # ζωντανά probes ασφαλείας (read-only)
make test-farmer-session      # η ΝΟΜΙΜΗ διαδρομή του αγρότη, άκρη σε άκρη
make test-full-down            # ΡΗΤΟ teardown (./deploy/ctl reset) — ΠΟΤΕ
                                # δεν καλείται αυτόματα από κανένα άλλο target
```

`./harness/stack.sh up` είναι idempotent: αν το stack ήδη τρέχει (π.χ. dev
session του χρήστη στο :8181), το ξαναχρησιμοποιεί χωρίς teardown/rebuild.

## Κάλυψη (τρέχον στιγμιότυπο)

- **Unit — chaincodes:** 3/3 chaincodes, **34/34 exported functions**, ~77%
  statements, με **adversarial** σενάρια σε κάθε state-mutating function
  (impersonation/λάθος MSP, replay/διπλή υποβολή, μη-εξουσιοδοτημένες μεταβάσεις,
  tampering, παράκαμψη escalation/dual-endorsement, no-double-payment). Το
  `chaincodes/contracts_test/mocks/` shim υλοποιεί πλήρη Fabric επιφάνεια (real
  composite keys, GetHistoryForKey, PDC, InvokeChaincode, SBE parameter). Ζουν
  πλέον ΜΕΣΑ στο module: `cd chaincodes && go test ./...` τα τρέχει (πριν έτρεχε
  μηδέν και ανέφερε επιτυχία). Βλ. [`unit/README.md`](unit/README.md).
- **Unit — connectors (`backends/`):** 9 πακέτα· ξεχωρίζει το `regclient`, που
  κατοχυρώνει τη διάκριση `ErrNotFound` (γεγονός → γράψε στο ledger) vs
  `ErrUnavailable` (αποτυχία → μην υπογράψεις τίποτα), και ότι μια γραφή ΧΩΡΙΣ
  idempotency key δεν επαναλαμβάνεται ποτέ. `mail` μέσω ΠΡΑΓΜΑΤΙΚΟΥ local fake
  SMTP. `fabric` (πέρα από τις καθαρές του συναρτήσεις) + `svc.Bootstrap/Listen`
  ρητά εκτός scope (χρειάζονται live Gateway).
- **Unit — μητρώα (`external/`):** 5 πακέτα `store` + ο idempotency guard της
  έγκρισης εγγραφής. Ο OAuth/Taxisnet IdP μετακόμισε εδώ μαζί με τα δεδομένα που
  αυθεντικοποιεί, και το πλήρες PKCE/CSRF/replay flow τεστάρεται στη θέση του.
- **Unit + regression — frontend:** format/oauth-state/wallet-installed helpers +
  regression guards για το duplicate-ΕΑΕ μήνυμα (commit d4aad59) και το
  status-name-mismatch/white-screen adapter (portal↔backend, 2026-07-13).
- **Static/security:** golangci-lint (backends+chaincodes) + eslint (7 portals) +
  shellcheck· gosec· govulncheck + npm audit — όλα πράσινα (πραγματικά ευρήματα
  διορθωμένα: pgx SQLi bump, Go 1.25 toolchain για stdlib CVEs, farmer-CA
  attribute-injection guard, Slowloris/CSRF-cookie fixes· false positives με inline
  `#nosec`/`# shellcheck disable` + λόγο).
- **Integration + E2E:** επεκταμένα σε 6 backends / per-portal Playwright projects·
  απαιτούν live stack για εκτέλεση (βλ. targets παρακάτω).

### Phase 4 — πραγματικό AADE/Regional ledger wiring

Τα κουμπιά Επαλήθευση/Απόρριψη (aade-portal) και «Καταγραφή Μέτρησης Γης»
(regional-portal) — που πρώτα ήταν mocked toasts χωρίς API call — γράφουν πλέον
στο **πραγματικό ledger** μέσω νέου `httpapi.On*` hook pattern:

| Portal button | Endpoint | Chaincode function (MSP) |
|---|---|---|
| aade **Επαλήθευση** | `POST /api/entitlement-requests/{id}/tax-verification/approve` | `RecordFarmerVerification` APPROVED (AAADEMSP) |
| aade **Απόρριψη** | `.../tax-verification/reject` `{reason}` | `RecordFarmerVerification` REJECTED (AAADEMSP) |
| regional **Καταγραφή Μέτρησης Γης** | `.../land-verification` | `RecordRegionalLandData` (RegionalMSP) |

Το Regional chaincode write δεν έχει approve/reject (καταγράφει μετρημένα εκτάρια),
οπότε είναι **μία** ενέργεια — το παλιό ψεύτικο «Απόρριψη Γης» αφαιρέθηκε. Κάθε
helper (`recordFarmerVerification`/`recordRegionalLandData`) καλείται ΚΑΙ από τον
αυτόματο event listener ΚΑΙ από το manual hook — ένα code path, πραγματικό registry
lookup. Integration (`entitlement_verification_test.go`) + E2E (`aade/`, `regional/`)
επαληθεύουν το write στο CouchDB + το adversarial terminal-status error.

## Port map (dev mode)

Ίδιο port map με το `deploy/` (RUNBOOK.md §Φάση 2-3), επαναδηλωμένο στο
[`harness/stack.sh`](harness/stack.sh) και στο [`smoke/smoke_test.sh`](smoke/smoke_test.sh)
ώστε τα scripts να μένουν ανεξάρτητα εκτελέσιμα:

| Org | Backend | Frontend | CouchDB |
|---|---|---|---|
| opekepe | 8090 | 8175 | 5984 |
| aade | 8091 | 8176 | 5985 |
| regional | 8092 | 8177 | 5986 |
| ministry | 8093 | 8178 | 5987 |
| bank | 8094 | 8179 | 5988 |
| euobserver | 8095 | 8180 | 5989 |
| farmer-portal | — | 8181 | — |
| taxisnet-mock-portal | — | 8182 (bearer-token gated, ΟΧΙ static SPA) | — |
| Keycloak | — | 8080 | — |

CouchDB βασικό auth: `admin`/`adminpw` (override: `COUCHDB_USER`/`COUCHDB_PASSWORD`).

## Suite-specific σημειώσεις

- **`unit/`** — δύο υποφάκελοι (`chaincodes/` Go με mocked shim, `frontend/`
  Vitest). Βλ. [`unit/README.md`](unit/README.md) για την πλήρη τεκμηρίωση της
  `backends/internal/*_test.go` εξαίρεσης.
- **`integration/`** — READ-path REST↔CouchDB world-state cross-check πάνω
  στο ήδη-seeded `ΑΦΜ 207450327`. Σκόπιμα ΔΕΝ αναπαράγει το πλήρες self-custody
  signed submit flow (το private key ζει μόνο στην browser επέκταση) — αυτό
  το καλύπτει το `e2e/` σαν UI-level flow. Βλ. σχόλιο στην κορυφή του
  `entitlement_flow_test.go`.
- **`e2e/`** — Playwright πάνω στο πραγματικό farmer-portal (:8181) με
  πραγματικό backend/ledger data. Mock-άρεται ΜΟΝΟ το `window.postMessage`
  bridge προς την wallet επέκταση (`window.opekepeWallet` + όλο το
  request/response πρωτόκολλο), όχι η ίδια η επέκταση.
- **`regression/`** — κλειδώνει συγκεκριμένα, ήδη διορθωμένα bugs (π.χ. commit
  `d4aad59`, φιλικό μήνυμα σε διπλή ΕΑΕ ίδιου έτους) ώστε να μην ξαναεμφανιστούν.
- **`smoke/`** — ελαφρύ health check, ΟΧΙ business logic. Το
  `taxisnet-mock-portal` ελέγχεται για HTTP 401 (όχι 200) γιατί είναι
  auth-gated reverse-proxy, δεν σερβίρει static σελίδα.
- **`security/`** και **`static-analysis/`** — read-only ανάλυση πάνω στον
  υπάρχοντα κώδικα (backends/chaincodes/frontends), δεν προσθέτουν test code
  εκεί μέσα, απλά τρέχουν existing/external tooling.

## Verification

Μετά από οποιαδήποτε αλλαγή στο `tests/`, επιβεβαίωσε:

```
cd tests
make test-unit
make test-integration
make test-regression
make test-e2e
make test-smoke
git status --short   # (από το repo root) — ΜΗΔΕΝ αρχεία εκτός tests/, εκτός
                      # από την ήδη τεκμηριωμένη backends/internal/* εξαίρεση
                      # που ΔΕΝ πρέπει να εμφανίζεται καν ως modified.
```
