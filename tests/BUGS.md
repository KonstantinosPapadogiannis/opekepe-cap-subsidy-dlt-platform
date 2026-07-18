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
  όχι πια ΑΦΜ) ΚΑΙ regional, ίδιο αποτέλεσμα. **Commit `587dab7`, pushed στο main.**
- **Unit test προστέθηκε** (`backends/internal/httpapi/httpapi_test.go::TestDecodeFarmerName`, 5 cases):
  η decode/fallback λογική βγήκε σε καθαρή `decodeFarmerName(raw, err, farmerID)` ώστε να είναι testable
  χωρίς ζωντανό Fabric Conn (found/chaincode-error/empty/malformed-JSON/no-name → σωστό fallback στο ΑΦΜ
  σε κάθε περίπτωση). `go test ./internal/httpapi/...` 5/5 πράσινα. Working tree, δεν έγινε ακόμα commit.

## ⚠ Ανοιχτά

1. **regional happy-path E2E κάνει skip** — το seed **δεν δημιουργεί καθόλου entitlement requests**
   (διόρθωση της παλιάς εσφαλμένης σημείωσης «όλα COMPLETED»· seed-all.sh κάνει μόνο policy+AADE
   citizens+registries, τα entitlement requests τα υποβάλλει σκόπιμα ο ίδιος ο αγρότης — self-custody
   design). Το E2E skip πυροδοτείται στο ΠΡΩΤΟ check («no entitlement requests»), όχι στο actionable
   check. Δεν είναι bug — συνειδητή απόφαση να ΜΗΝ αλλάξει το seed/test προς το παρόν.
2. **Ρητά εκτός scope (τίμια):** load testing, πραγματικό pentest (έγινε μόνο SAST/gosec), chaos/failure
   testing. Coverage chaincode 77.3%. **«Μηδέν bugs» ΔΕΝ δηλώνεται** — βρέθηκαν 3 bugs *μετά* το πρώτο
   «όλα πράσινα», ένα εξ αυτών (farmerName) fixed σε επόμενο πέρασμα.

### Test-coverage κενά εντοπισμένα (2026-07-18, γ' pass — system-wide review)

Σε σειρά προτεραιότητας συμφωνημένη με τον χρήστη:

3. **[ΥΨΗΛΗ] `backends/internal/store/registration.go` + `taxisnet.go` — ΜΗΔΕΝ test coverage.**
   `CreateRegistration/ApproveRegistration/RejectRegistration/MarkEnrolled` +
   `ProvisionTaxisnetAccount/ActivateTaxisnetAccount/VerifyTaxisnetLogin` (bcrypt hashing, status
   transitions, hybrid auto-approve vs staff queue) — δεν εμφανίζονται σε ΚΑΝΕΝΑ test αρχείο (store/
   httpapi/integration/e2e). Μόνο το Taxisnet-mock IdP side (`oauth` package) είναι tested. Αυτή είναι
   ακριβώς η ροή onboarding που το memory λέει «DONE & live-verified» — «live-verified» = χειροκίνητο
   τρέξιμο, όχι automated test.
4. **[ΥΨΗΛΗ] wallet-extension crypto (`der.js`/`protobuf.js`/`lock.js`) — ΜΗΔΕΝ unit tests.** Pure
   functions (low-S DER encoding, custom protobuf encode/decode, session persistence), εύκολα testable
   χωρίς stack. Είναι ακριβώς ο κώδικας που αποφασίζει αν θα υπογραφεί ένα tx («trustless verification»
   που περιγράφει το §7α του memory) — μόνο `wallet-installed.test.ts` υπάρχει (detection, όχι λογική).
5. **[ΧΑΜΗΛΗ] Missing E2E specs.** Το `playwright.config.ts` ορίζει 7 per-portal projects αλλά μόνο
   `aade/farmer/regional` έχουν πραγματικά `specs/<portal>/` — `opekepe/ministry/bank/observer` τρέχουν
   σιωπηλά με 0 tests (όχι failure, γι' αυτό δεν φαινόταν). Επίσης καμία E2E spec για το ίδιο το
   `/register` → hybrid approval → email → `/enroll` onboarding flow (μόνο dashboard/unlock καλύπτεται).
   REST-level ήδη καλύπτεται από integration, οπότε χαμηλότερο ρίσκο.
6. **[BONUS] Καθόλου CI/CD.** Δεν υπάρχει `.github/workflows` ούτε άλλο pipeline — όλα τα suites τρέχουν
   χειροκίνητα (`make test-*`). Χωρίς αυτό, τίποτα δεν εμποδίζει μελλοντικό commit να ξαναφέρει bug που
   ήδη διορθώθηκε (ακριβώς όπως τα 3 bugs που βρέθηκαν *μετά* το πρώτο «όλα πράσινα»).
7. **[BONUS] React component-level unit tests σχεδόν ανύπαρκτα.** Μόνο 2 αρχεία χρησιμοποιούν
   `@testing-library/react` (και τα δύο regression-specific: duplicate-ΕΑΕ, status-normalization) — καμία
   συστηματική κάλυψη forms/conditional-rendering/hooks στα ~274 .ts/.tsx αρχεία των 7 portals. Σήμερα
   επαληθεύεται μόνο μέσω E2E (3/9 portals) ή χειροκίνητου QA.
8. **[BONUS] `backends/internal/fabric/` (offline.go, farmer_ca.go) — 0 tests ακόμα και μετά το #4.**
   Το #4 καλύπτει μόνο client-side (JS) signing· η server-side Go πλευρά που χτίζει το proposal/envelope
   έχει pure-logic τμήματα (π.χ. canonical-bytes εξαγωγή) που θα μπορούσαν να τεσταριστούν χωρίς live
   Gateway, ίδια λογική με το der.js/protobuf.js.

**Ρητά αποδεκτό όριο (όχι κενό που ξεχάστηκε):** load testing / πραγματικό pentest / chaos testing
παραμένουν εκτός scope για την πτυχιακή — βλ. §2 πάνω, να γραφτεί ρητά ως "future work".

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
