# Bugs & Status — συνεδρία 2026-07-18

Συνοπτικά τα bugs που βρέθηκαν/διορθώθηκαν και τι μένει ανοιχτό. Πλήρες context στο
`../memory.md` (CHECKPOINT 2026-07-18). Suite docs: `README.md`, `unit/README.md`.

---

## ✅ Bugs που βρέθηκαν & διορθώθηκαν (όλα verified live, redeployed)

| # | Bug | Πώς βρέθηκε | Fix | Επαλήθευση |
|---|---|---|---|---|
| 1 | **6 backend Dockerfiles `golang:1.21`** ενώ το go.mod ανέβηκε σε `go 1.25` → κάθε `docker build` θα έσπαγε | rebuild μετά το toolchain bump | `golang:1.25-alpine` και στα 6 | image build OK, όλα τα backends 200 |
| 2 | **HTTP 502 (Bad Gateway) αντί 409 (Conflict)** σε chaincode business-rule errors (`httpapi.actionErrStatus`) — λάθος API semantics | live `curl` στο Phase-4 endpoint | πρόσθεσα `terminal status`/`already`/`mismatch`/`not active`/… → 409 | live: 502→409 σε aade **και** ministry |
| 3 | **`listEntitlementRequests` = hardcoded `[]` stub** → οι οθόνες entitlement-verification (aade/regional) **μόνιμα κενές** (0 αιτήσεις) | live demo (η λίστα γύριζε πάντα κενή) | νέα chaincode fn `QueryEntitlementRequests` (CouchDB rich query) + πραγματικό backend handler με map→portal shape | live: λίστα → **7 requests**· aade E2E interaction pass |

**Bonus — δεν ήταν bug αλλά επιβεβαιώθηκε live:** το Phase-4 κουμπί γράφει όντως στο ledger —
`ENT_VERIFY::…::FARMER` άλλαξε **APPROVED → REJECTED → APPROVED** με `_rev` 1→2→3 σε κάθε πάτημα.

### Security findings (Phase 1) — real CVEs, όλα κλεισμένα
- **Go stdlib CVEs** (crypto/tls ECH, net/textproto, x509, html/template, net/mail) → **Go 1.21→1.25 toolchain bump**.
- **pgx v5.7.2 SQL-injection** (GO-2026-5004) → v5.9.2 · **grpc v1.64 auth-bypass** (GO-2026-4762) → v1.79.3 ·
  x/net → v0.55.0 · go-jose → v4.1.4 · npm **form-data** CRLF → `npm audit fix`.
- **farmer-CA attribute injection** (afm/category unsanitized → `--id.attrs`) → allow-list validation.
- **Slowloris** (no `ReadHeaderTimeout`) → set · **CSRF cookie** missing `Secure` → per-request scheme.

---

## ✅ Update 2026-07-18 (β' συνεδρία ίδιας μέρας)

- **Commit επιβεβαιώθηκε:** όλη η δουλειά της §1 (tests, Phase-4, 3 fixes, go.mod/Dockerfile bumps, νέα
  chaincode fn) είναι ήδη μέσα στο commit `e13da82`. Το working tree ήταν clean.
- **`listEntitlementRequests` farmerName = ΑΦΜ → FIXED.** Το on-chain `EntitlementRequest` πράγματι δεν
  κρατά όνομα, ΑΛΛΑ το όνομα υπάρχει ήδη αλλού on-chain: `Farmer.FullName` (state `FARMER::{farmerId}`,
  γραμμένο στο `RegisterFarmer`) μέσω της ήδη υπάρχουσας query `FarmerContract:GetFarmer`. Καμία αλλαγή
  chaincode/schema δεν χρειάστηκε. Νέο helper `Server.farmerFullName(farmerID)` σε
  `backends/internal/httpapi/httpapi.go` κάνει per-request `GetFarmer` lookup (χρησιμοποιεί το ήδη
  υπάρχον `chain.FarmerView` decode struct) και επιστρέφει `FullName`· αν δεν βρεθεί farmer στο ledger
  (π.χ. seeded/test ΑΦΜ χωρίς εγγραφή) γίνεται fallback στο ΑΦΜ ίδιο, όχι error. `go build ./...` +
  `go test ./internal/httpapi/...` πράσινα. **Rebuild+redeploy όλων των 6 backend images** (shared package
  `internal/httpapi`) μέσω `run-stack.sh backend build && run-stack.sh backend` — **live-verified** με
  πραγματικό Keycloak token σε aade (`/api/entitlement-requests` → `"farmerName":"Χριστίνα Παππά"` κ.λπ.,
  όχι πια ΑΦΜ) ΚΑΙ regional, ίδιο αποτέλεσμα. Ακόμα working tree, δεν έγινε commit.

## ⚠ Ανοιχτά

1. **regional happy-path E2E κάνει skip** — το seed **δεν δημιουργεί καθόλου entitlement requests**
   (διόρθωση της παλιάς εσφαλμένης σημείωσης «όλα COMPLETED»· seed-all.sh κάνει μόνο policy+AADE
   citizens+registries, τα entitlement requests τα υποβάλλει σκόπιμα ο ίδιος ο αγρότης — self-custody
   design). Το E2E skip πυροδοτείται στο ΠΡΩΤΟ check («no entitlement requests»), όχι στο actionable
   check. Δεν είναι bug — συνειδητή απόφαση να ΜΗΝ αλλάξει το seed/test προς το παρόν.
2. **Ρητά εκτός scope (τίμια):** load testing, πραγματικό pentest (έγινε μόνο SAST/gosec), chaos/failure
   testing. Coverage chaincode 77.3%. **«Μηδέν bugs» ΔΕΝ δηλώνεται** — βρέθηκαν 3 bugs *μετά* το πρώτο
   «όλα πράσινα», ένα εξ αυτών (farmerName) fixed σε επόμενο πέρασμα.

---

## Πώς τρέχεις τι (θύμηση)

```
cd tests
make test-unit          # chaincode + backend + frontend — ΔΕΝ θέλει stack
make test-static         # golangci-lint + eslint + shellcheck
make test-security        # govulncheck + npm audit + gosec
make test-smoke / test-integration / test-e2e / test-regression   # ΘΕΛΟΥΝ stack πάνω
```
Integration/E2E authed write-paths: mint per-org Keycloak token (`<user>/<org>2026`, client `<org>-portal`,
realm `<org>`) — τα integration tests το κάνουν μόνα τους· τα E2E creds είναι στο `e2e/specs/support/keycloak.ts`.
