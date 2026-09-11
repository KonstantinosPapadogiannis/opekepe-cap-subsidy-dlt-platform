# Bugs & Status — συνεδρία 2026-07-18

Συνοπτικά τα bugs που βρέθηκαν/διορθώθηκαν και τι μένει ανοιχτό. Πλήρες context στο
`../memory.md` (CHECKPOINT 2026-07-18). Suite docs: `README.md`, `unit/README.md`.

---

## ναι Bugs που βρέθηκαν & διορθώθηκαν (όλα verified live, redeployed)

| # | Bug | Πώς βρέθηκε | Fix | Επαλήθευση |
|---|---|---|---|---|
| 1 | **6 backend Dockerfiles `golang:1.21`** ενώ το go.mod ανέβηκε σε `go 1.25` → κάθε `docker build` θα έσπαγε | rebuild μετά το toolchain bump | `golang:1.25-alpine` και στα 6 | image build OK, όλα τα backends 200 |
| 2 | **HTTP 502 (Bad Gateway) αντί 409 (Conflict)** σε chaincode business-rule errors (`httpapi.actionErrStatus`) — λάθος API semantics | live `curl` στο Phase-4 endpoint | πρόσθεσα `terminal status`/`already`/`mismatch`/`not active`/… → 409 | live: 502→409 σε aade **και** ministry |
| 3 | **`listEntitlementRequests` = hardcoded `[]` stub** → οι οθόνες entitlement-verification (aade/regional) **μόνιμα κενές** (0 αιτήσεις) | live demo (η λίστα γύριζε πάντα κενή) | νέα chaincode fn `QueryEntitlementRequests` (CouchDB rich query) + πραγματικό backend handler με map→portal shape | live: λίστα → **7 requests**, aade E2E interaction pass |

**Bonus — δεν ήταν bug αλλά επιβεβαιώθηκε live:** το Phase-4 κουμπί γράφει όντως στο ledger —
`ENT_VERIFY::…::FARMER` άλλαξε **APPROVED → REJECTED → APPROVED** με `_rev` 1→2→3 σε κάθε πάτημα.

### Security findings (Phase 1) — real CVEs, όλα κλεισμένα
- **Go stdlib CVEs** (crypto/tls ECH, net/textproto, x509, html/template, net/mail) → **Go 1.21→1.25 toolchain bump**.
- **pgx v5.7.2 SQL-injection** (GO-2026-5004) → v5.9.2, **grpc v1.64 auth-bypass** (GO-2026-4762) → v1.79.3,
  x/net → v0.55.0, go-jose → v4.1.4, npm **form-data** CRLF → `npm audit fix`.
- **farmer-CA attribute injection** (afm/category unsanitized → `--id.attrs`) → allow-list validation.
- **Slowloris** (no `ReadHeaderTimeout`) → set, **CSRF cookie** missing `Secure` → per-request scheme.

---

## ναι Update 2026-07-18 (β' συνεδρία ίδιας μέρας)

- **Commit επιβεβαιώθηκε:** όλη η δουλειά της §1 (tests, Phase-4, 3 fixes, go.mod/Dockerfile bumps, νέα
  chaincode fn) είναι ήδη μέσα στο commit `e13da82`. Το working tree ήταν clean.
- **`listEntitlementRequests` farmerName = ΑΦΜ → FIXED.** Το on-chain `EntitlementRequest` πράγματι δεν
  κρατά όνομα, ΑΛΛΑ το όνομα υπάρχει ήδη αλλού on-chain: `Farmer.FullName` (state `FARMER::{farmerId}`,
  γραμμένο στο `RegisterFarmer`) μέσω της ήδη υπάρχουσας query `FarmerContract:GetFarmer`. Καμία αλλαγή
  chaincode/schema δεν χρειάστηκε. Νέο helper `Server.farmerFullName(farmerID)` σε
  `backends/internal/httpapi/httpapi.go` κάνει per-request `GetFarmer` lookup (χρησιμοποιεί το ήδη
  υπάρχον `chain.FarmerView` decode struct) και επιστρέφει `FullName`, αν δεν βρεθεί farmer στο ledger
  (π.χ. seeded/test ΑΦΜ χωρίς εγγραφή) γίνεται fallback στο ΑΦΜ ίδιο, όχι error. `go build ./...` +
  `go test ./internal/httpapi/...` πράσινα. **Rebuild+redeploy όλων των 6 backend images** (shared package
  `internal/httpapi`) μέσω `run-stack.sh backend build && run-stack.sh backend` — **live-verified** με
  πραγματικό Keycloak token σε aade (`/api/entitlement-requests` → `"farmerName":"Χριστίνα Παππά"` κ.λπ.
  όχι πια ΑΦΜ) ΚΑΙ regional, ίδιο αποτέλεσμα. **Commit `587dab7`, pushed στο main.**
- **Unit test προστέθηκε** (`backends/internal/httpapi/httpapi_test.go::TestDecodeFarmerName`, 5 cases):
  η decode/fallback λογική βγήκε σε καθαρή `decodeFarmerName(raw, err, farmerID)` ώστε να είναι testable
  χωρίς ζωντανό Fabric Conn (found/chaincode-error/empty/malformed-JSON/no-name → σωστό fallback στο ΑΦΜ
  σε κάθε περίπτωση). `go test ./internal/httpapi/...` 5/5 πράσινα. Working tree, δεν έγινε ακόμα commit.

## ναι Update 2026-07-18 (γ' συνεδρία ίδιας μέρας) — store test coverage + TOCTOU fix

- **Νέο test coverage:** `backends/internal/store/registration_test.go` (11 subtests) +
  `backends/internal/store/taxisnet_test.go` (10 subtests) — colocated κατά το τεκμηριωμένο
  exception του `tests/unit/README.md` (Go `internal/` visibility, δεν μπορεί να γίνει import
  από sibling module `tests/`), επιβεβαιωμένο με τον χρήστη. Καλύπτουν
  `CreateRegistration/ApproveRegistration/RejectRegistration/MarkEnrolled/ListRegistrationsByStatus`
  και `ProvisionTaxisnetAccount/ActivateTaxisnetAccount/VerifyTaxisnetLogin` (bcrypt, lockout,
  concurrency). Κλείνει το item #3 του καταλόγου παρακάτω.
- **Bug #4 βρέθηκε & διορθώθηκε: TOCTOU race στο `ActivateTaxisnetAccount`** — το pre-check
  (`GetTaxisnetAccount`→`HasPassword`) δεν εμπόδιζε δύο ταυτόχρονα self-activation requests για το
  ίδιο νέο ΑΦΜ να περάσουν και τα δύο τον έλεγχο και να γράψουν, με τον τελευταίο να αντικαθιστά
  σιωπηλά τον κωδικό του νικητή, ΧΩΡΙΣ σφάλμα σε κανέναν caller. Reachable μέσω unauthenticated
  public endpoint `/oauth/activate` (`backends/aade/oauth_routes.go`→`backends/internal/oauth/oauth.go`
  `handleActivate`), χωρίς OTP gate — πραγματικό account-takeover vector πάνω στην πρώτη ενεργοποίηση
  ενός πολίτη. **Fix:** το upsert έγινε atomic μέσω `WHERE taxisnet_accounts.password_hash IS NULL` +
  `RETURNING afm`, αν κάποιος άλλος πρόλαβε, `pgx.ErrNoRows`→`ErrTaxisnetExists` αντί για σιωπηλό
  overwrite. **Επαλήθευση:** (α) νέο regression subtest, 8 goroutines σε ίδιο ΑΦΜ, ακριβώς 1
  win/7 losses assert — αποδεδειγμένα αποτυγχάνει pre-fix (`git stash`: 8/8 wins, καμία
  συγχρονισμένη άρνηση) και περνάει reliably post-fix (`go test -race`, 3x επανάληψη), (β) **live
  end-to-end** μετά το rebuild+redeploy και των 6 backend images (shared package `internal/store`):
  πραγματικό CSRF-protected form POST στο ζωντανό `aade-backend-1` (`:8091/oauth/activate`) —
  πρώτη ενεργοποίηση 302 OK, δεύτερη στο ίδιο ΑΦΜ → 400 "υπάρχει ήδη ενεργός", το `full_name` στη
  DB παραμένει του πρώτου νικητή.
- **Προσοχή: Λειτουργικό συμβάν κατά τη διάρκεια (πλήρως ανακτημένο):** το pre-existing integration test
  pattern (`DROP TABLE IF EXISTS` + `Migrate` + reseed) τρέχει by design ενάντια σε ό,τι
  `DATABASE_URL` δοθεί, έτρεξα τα νέα tests (και, ως sanity-check, ένα προϋπάρχον
  `TestLPISRegistryIntegration`) ενάντια στα **ίδια host:port των ζωντανών dev containers**
  (`localhost:5432`/`5433`), κάτι που άδειασε προσωρινά τα bulk-seeded `tax_records`,
  `taxisnet_accounts`, `lpis_holdings` (και registries) του τρέχοντος dev stack. **Ανάκτηση:**
  `cd deploy && ./scripts/seed-all.sh 400` (idempotent, πλήρης επαναφορά policy+400 πολίτες+
  registries) + χειροκίνητο cleanup των test-fixture leftover ΑΦΜ (900111xxx στο
  `registration_requests`, 800111xxx στο aade `tax_records`/`taxisnet_accounts`) μέσω στοχευμένων
  `DELETE ... WHERE afm LIKE ...`. Επαληθεύτηκε με row counts (`tax_records`=600,
  `taxisnet_accounts`=600, `lpis_holdings`=1200, `land_holdings`=1216, `bank_accounts`=608,
  `registration_requests`=0) πανομοιότυπα με πριν. **Μάθημα:** αυτά τα integration tests ΔΕΝ πρέπει
  να ξανατρέξουν ενάντια σε `DATABASE_URL` που δείχνει σε ζωντανό/shared dev stack χωρίς άμεσο
  reseed plan μετά — ιδανικά χρειάζονται δικό τους disposable Postgres container/schema στο μέλλον
  (bonus item, δεν έγινε τώρα).
- **Rebuild + redeploy:** και τα 6 backend images ξαναχτίστηκαν (`run-stack.sh backend build`) αφού
  το `internal/store` είναι shared package, redeployed (`run-stack.sh backend`), όλα υγιή
  (`/health` 200 στα 6 ports, containers `Up`).
- **Deferred (εντοπίστηκε, ΔΕΝ διορθώθηκε):** `backends/opekepe/registration.go` →
  `seedRegistration`/`approveAndNotify` δεν είναι idempotent — δεύτερο κάλεσμα στο ήδη-approved ΑΦΜ
  αποτυγχάνει με 500 ("registration not found or not approvable") ΑΦΟΥ έχει ήδη καλέσει
  `fabric.FarmerCARegister` (σπαταλημένο CA secret). Κανένα live script δεν καλεί σήμερα διπλά αυτό
  το endpoint, οπότε δεν είναι ενεργό ρίσκο, θα χρειαστεί touch σε handler+CA+email layers μαζί
  (μεγαλύτερο blast radius από τα δύο named store αρχεία) — out of scope για αυτό το πέρασμα.

## ναι Update 2026-07-18 (δ' συνεδρία ίδιας μέρας) — registration approval idempotency fix (item #9)

- **Fix:** `backends/opekepe/registration.go::approveAndNotify` δεν ήταν idempotent — δεύτερο κάλεσμα
  (double-click «Έγκριση» στο staff UI, ή ξανά-κάλεσμα seed πάνω σε ήδη-approved ΑΦΜ) ξανακαλούσε
  `fabric.FarmerCARegister`, το οποίο για ήδη-registered ΑΦΜ **δεν σφάλλει** αλλά κάνει σιωπηλά
  `identity modify --secret` στη CA — reset-άροντας το enrollment secret που είχε **ήδη σταλεί με
  email** στον αγρότη, χωρίς νέο email (το επόμενο βήμα, `store.ApproveRegistration`, απέτυχε με
  `WHERE status='pending_review'` δεν ταίριαζε πια → 500 πριν προλάβει να ξαναστείλει email). Πρακτικό
  αποτέλεσμα: ο αγρότης κλειδωνόταν έξω από το δικό του `/enroll` με το secret που είχε στο email του.
  **Δεν ήταν security vulnerability** (χρειάζεται ήδη authenticated staff action/seed, όχι public
  unauthenticated όπως το bug #4) — λειτουργικό self-lockout bug.
- **Διόρθωση:** guard **πριν** αγγιχτεί CA/ledger/DB — αν `reg.Status != pending_review`, επιστροφή
  `ErrNotPending` αμέσως. Οι δύο callers (`handleAdminAction "approve"` → 409 Conflict με το πραγματικό
  status, `seedRegistration` → 200 idempotent-style "not pending, status=…") πλέον δίνουν σαφή
  απάντηση αντί για bare 500. Το κανονικό single-approve flow (όπως ήδη δούλευε από το UI) **δεν
  άλλαξε καθόλου συμπεριφορά**.
- **Test-placement διόρθωση εν κινήσει:** το πρώτο πέρασμα έγραψε το test colocated μέσα στο
  `backends/opekepe/` (package main) — λάθος, γιατί η μοναδική τεκμηριωμένη εξαίρεση στο
  `tests/unit/README.md` καλύπτει ΜΟΝΟ `backends/internal/*_test.go`, όχι `package main`. Λύση: το
  guard εξήχθη σε **νέο exported πακέτο `backends/regapproval/`** (top-level αδελφικό του `internal/`
  και των 6 org φακέλων — ΟΧΙ φωλιασμένο μέσα σε org dir, ίδιο flat pattern με το `internal/`), ώστε
  να είναι κανονικά importable. Το test μετακόμισε στο σωστό μέρος: **νέο module
  `tests/unit/backends/`** (δικό του `go.mod` + `replace opekepe/backends => ../../../backends`,
  ίδιο pattern με το ήδη υπάρχον `tests/unit/chaincodes/`). `tests/Makefile`/`tests/unit/README.md`
  ενημερώθηκαν — αυτό το pattern τεκμηριώνεται τώρα ως το προτεινόμενο για οποιαδήποτε μελλοντική
  λογική μέσα σε `internal/`/`package main` που χρειάζεται test από το `tests/`.
- **Επαλήθευση:** `go build ./...` + `go vet ./...` καθαρά, `make test-unit` πλήρες πράσινο (chaincodes
  + νέο `unit/backends` module + frontend vitest + `backends/internal`). **Rebuild+redeploy μόνο του
  opekepe backend image** (η αλλαγή αφορά αποκλειστικά `backends/opekepe/` + το νέο, μη-shared
  `backends/regapproval/` — τα άλλα 5 backends έμειναν ασυνεχή, uptime αμετάβλητο). `/health` → 200.
  **Commit `06a793e`, pushed στο main.**

## ναι Update 2026-07-18 (ε' συνεδρία ίδιας μέρας) — «Ιστορικό ενεργειών» scrambled timeline fix

- **Πώς βρέθηκε:** live χρήση από τον χρήστη — άνοιξε μια συγκεκριμένη αίτηση στο farmer-portal
  (`/applications/{id}`) και είδε το «Ιστορικό ενεργειών» να δείχνει τα βήματα εκτός σειράς, ενώ
  παλιότερα δούλευε σωστά.
- **Root cause, 3 επίπεδα:**
  1. `chaincodes/subsidy-chaincode/contracts/helpers.go::historyEntries()` έκανε
     `time.Unix(mod.Timestamp.Seconds, 0)` — πετούσε τα nanoseconds του protobuf timestamp που
     επιστρέφει το `GetHistoryForKey`. Σε αυτό το γρήγορο dev-network, ο event-driven orchestrator
     περνάει μια αίτηση από SUBMITTED→UNDER_VALIDATION→VALIDATION_COMPLETE→ELIGIBILITY_ASSESSED→
     APPROVED→PAYMENT_ORDERED μέσα σε <1 δευτερόλεπτο, οπότε πολλά entries κατέληγαν με
     **πανομοιότυπο** timestamp μετά την περικοπή.
  2. `audit_contract.go::GetApplicationHistory()` έκανε `sort.Slice` (όχι stable) πάνω σε αυτά τα ίδια
     timestamps — το `GetHistoryForKey` επιστρέφει ήδη σωστή χρονολογική σειρά, αλλά ένα non-stable
     sort πάνω σε ties την ανακάτευε τυχαία.
  3. Στο frontend, `frontends/farmer-portal/src/lib/format.ts::fmtDateTime` έδειχνε μόνο ώρα:λεπτό
     (όχι δευτερόλεπτα) — ακόμα και σωστά διατεταγμένα events θα έμοιαζαν ταυτόχρονα στην οθόνη.
- **Διόρθωση:** `helpers.go` → `mod.Timestamp.AsTime().UTC().Format(time.RFC3339Nano)` (πλήρης
  ακρίβεια, ίδιο pattern με το ήδη υπάρχον `nowFromCtx`). `audit_contract.go` → `sort.SliceStable`
  αντί `sort.Slice`, ρητό σχόλιο γιατί (defense-in-depth ακόμα κι αν ξαναμπεί tie στο μέλλον).
  `format.ts` → προστέθηκε `second: '2-digit'` στο shared `dateTime` formatter (χρησιμοποιείται σε
  4 σημεία: Verification/ApplicationStatus/Timeline/SystemStatus — όλα ωφελούνται).
- **Read-path-only fix, αναδρομικό:** το `GetHistoryForKey` ξαναδιαβάζει το πλήρες-ακρίβειας
  timestamp από τα block/tx metadata του ledger σε κάθε query — ποτέ δεν χάθηκε στο ledger, μόνο το
  formatting προς τα έξω ήταν lossy. Άρα η διόρθωση ισχύει αμέσως για **όλες** τις υπάρχουσες
  αιτήσεις χωρίς reseed/migration.
- **Επαλήθευση:** unit tests πράσινα (`tests/unit/chaincodes` Go + `tests/unit/frontend` vitest).
  Rebuild+redeploy CCaaS image του subsidy-chaincode και στα 5 org containers (binary-swap, ίδιο
  package-id, `--force-recreate --no-deps`) + rebuild+redeploy του farmer-portal frontend. Live
  verified με **ακριβώς** την αίτηση/τα txIds απ' την οθόνη του χρήστη (`peer chaincode query`
  post-redeploy) — τα ίδια txIds τώρα επιστρέφουν σε σωστή σειρά με πλήρη ακρίβεια, μαζί με 4 ακόμα
  entries που δεν φαίνονταν πριν λόγω του scramble (πλήρης 7-βημάτων κύκλος ζωής: SUBMITTED →
  UNDER_VALIDATION → VALIDATION_COMPLETE → ELIGIBILITY_ASSESSED → APPROVED → PAYMENT_ORDERED →
  PAYMENT_COMPLETE).
- **Broader «όλα live» έλεγχος:** επιβεβαιώθηκε ότι Dashboard/Applications/ApplicationStatus/
  Entitlements/EntitlementRequest/SubsidyForm ήδη χρησιμοποιούν τα υπάρχοντα `useApplications`/
  `useEntitlements`/`useFarmer`/`useApplicationDetail`/`useApplicationHistory` hooks, καθένα με ήδη
  ενσωματωμένο 5s `refetchInterval` polling (σταματάει σε terminal status). Το timeline ήταν το ένα
  πραγματικό κενό, όχι σύμπτωμα λείπουσας αρχιτεκτονικής αλλού.

## ναι Update 2026-07-18 (στ' συνεδρία ίδιας μέρας) — wallet-extension crypto unit tests (item #4)

- **Κλείνει το item #4 του καταλόγου παρακάτω.** 5 νέα αρχεία κάτω από
  `tests/unit/frontend/wallet-extension/`: `der.test.ts` (10), `protobuf.test.ts` (18),
  `lock.test.ts` (16), `storage.test.ts` (10), `crypto.test.ts` (10) — 64 νέα tests, όλα πράσινα
  (`npx vitest run unit/frontend` → 9 αρχεία/84 tests συνολικά).
- **Adversarial στυλ, ίδιο με τα υπάρχοντα chaincode tests:** cross-implementation verification
  (`der.test.ts`/`crypto.test.ts` υπογράφουν με το wallet's δικό του κώδικα αλλά επαληθεύουν με
  Node's `node:crypto` πάνω σε ανεξάρτητα, χειρόγραφα DER/TLV readers — όχι reuse της λογικής υπό
  δοκιμή), tampered-input/wrong-field-number/unknown-field σενάρια στο `protobuf.test.ts` (αυτό
  είναι η "never sign what you can't verify" λογική — η πιο κρίσιμη επιφάνεια των πέντε αρχείων),
  wrong-PIN/no-PIN-yet/session-expiry στο `lock.test.ts`, functional (όχι μόνο shape) round-trip
  ενός πραγματικού `CryptoKey` μέσα από `fake-indexeddb` στο `storage.test.ts` (sign με το key ΠΟΥ
  βγήκε από το store, verify με το αρχικό public key).
- **Νέο τεχνικό εύρημα:** το jsdom `window.crypto` **δεν έχει** `.subtle` (επιβεβαιωμένο απευθείας) —
  κάθε αρχείο που αγγίζει `crypto.subtle` τρέχει με per-file `// @vitest-environment node` override
  αντί για το προεπιλεγμένο jsdom του suite, `protobuf.test.ts` δεν το χρειάζεται (καθαρή
  byte/TextDecoder λογική, τρέχει κανονικά σε jsdom).
- **Νέα devDependencies:** `fake-indexeddb@6.2.5` (IndexedDB polyfill για το `storage.test.ts` —
  battle-tested αντί για χειρόγραφο, ίδια κατηγορία ρίσκου με το ήδη υπάρχον `jsdom`), `@types/node@22.19.3`
  (μόνο IDE-experience — δεν υπάρχει `tsconfig.json` πουθενά στο `tests/`, άρα δεν επηρεάζει το πραγματικό
  `vitest run`, το οποίο περνάει από esbuild χωρίς typecheck).
- **Δεν χρειάστηκε καμία αλλαγή στον source κώδικα** — καθαρό test-coverage πέρασμα, το
  non-extractable assertion του `crypto.test.ts` τεκμηριώνεται ρητά ως regression-pin που θα
  ενημερωθεί όταν (Phase 2) το private key γίνει `extractable:true` για το νέο backup/export feature.

## ναι Update 2026-07-18 (ζ' συνεδρία ίδιας μέρας) — wallet recovery + encrypted backup (Phase 2)

- **Feature, όχι bug-fix** — υλοποιήθηκε το πλάνο `frolicking-gliding-oasis.md` Phase 2: τι κάνει ο
  αγρότης όταν χάσει τη συσκευή/επέκταση με το wallet του. Πλήρες context στο `../memory.md` §7α´.
- **2a — encrypted full-wallet backup/export/import:** `crypto.js::generateKeyPair` →
  `extractable:true` (ήταν pin-tested `false` στο στ' πέρασμα — η ίδια assertion ενημερώθηκε στο
  `crypto.test.ts` όπως προβλεπόταν ρητά τότε). Νέο `keystore.js` + `keystore.test.ts` (14 νέα tests,
  ίδιο adversarial στυλ). `lock.js` (PIN) **δεν άλλαξε καθόλου** — ρητή απαίτηση χρήστη.
- **2b — bundled fix, βρέθηκε κατά την υλοποίηση:** το προϋπάρχον `FarmerContract.DeactivateFarmer`
  δεν εμπόδιζε στην πράξη τίποτα — κανένα self-custody submission path δεν έλεγχε ποτέ `Farmer.Active`.
  Ένα deactivated (π.χ. θάνατος/ανάκληση) farmer key μπορούσε να συνεχίσει να υποβάλει ΕΑΕ κανονικά.
  Νέο `ReactivateFarmer` (συμμετρικό) + νέο `getFarmerActiveStatus` cross-chaincode helper
  (subsidy→entitlement, **fail-closed** σε αντίθεση με το fail-open `getEntitlementSummary` — ρητή,
  τεκμηριωμένη επιλογή λόγω security sensitivity) γκειτάρουν πλέον το `RegisterApplication`
  self-custody path. 6 νέα chaincode tests (`TestReactivateFarmer` + 3 gate tests), `go test ./...`
  πράσινα.
- **2c/2d — recovery-request endpoint + UI:** `POST /api/farmer/recovery-request`
  (`backends/opekepe/recovery.go`, νέο) + `onEnrolled` recovery branch (`api.go`) + farmer-portal
  `/recover → /recover/confirm → /recover/approved`. Ανακαλύφθηκε ότι το Taxisnet-mock IdP
  server-side whitelist (`backends/internal/oauth/oauth.go`) δέχεται **ΕΝΑ** μόνο registered
  `redirect_uri` ανά environment — λύθηκε μοιράζοντας το ίδιο `/register/callback` και μεταφέροντας
  intent μέσω sessionStorage flag αντί να προστεθεί δεύτερο redirect_uri στο IdP config (μικρότερο
  blast radius, καμία αλλαγή backend allowlist). `go build`/`go vet`/`tsc`/`eslint`/`vite build`
  όλα καθαρά, δεν γράφτηκαν νέα backend unit tests γι' αυτό το κομμάτι (κανένα προϋπάρχον test file
  να επεκταθεί σε αυτό το package — verification μέσω live dev-stack E2E, βλ. πλάνο).
- **Deferred, ρητά καταγεγραμμένο (βλ. item #10 παρακάτω):** network-wide CA CRL / MSP config-update
  revocation enforcement δεν υλοποιήθηκε — το per-transaction `Active` gate (2b) καλύπτει το πρακτικό
  ρίσκο με πολύ μικρότερο, reversible blast radius.
- **Redeploy: real bug βρέθηκε+διορθώθηκε στο `deploy/lib/chaincode.sh`.** Το `./network.sh deployCC`
  δεν ήταν idempotent — υπέθετε πάντα "πρώτο deploy σε άδειο κανάλι" (`CC_SEQUENCE="1"` global σταθερά
  για και τα 3 chaincodes). Σε redeploy πάνω σε ήδη-committed κανάλι (ακριβώς η περίπτωση εδώ: μόνο
  entitlement/subsidy άλλαξαν, το policy-chaincode όχι) το `peer lifecycle chaincode install` σκάει με
  "already successfully installed" και το `approveformyorg`/`commit` με "attempted to redefine the
  current committed sequence" — και τα δύο σκότωναν όλο το script λόγω `set -euo pipefail`. Fix: `_install`
  ανέχεται πλέον ρητά το "already installed" (skip, όχι σφάλμα), νέα `_nextSeq(cc_name)` κάνει
  `querycommitted` live στο κανάλι και επιστρέφει `committed+1` (ή `1` αν δεν υπάρχει ακόμα committed
  definition) — **per chaincode namespace**, όχι global. Δοκιμάστηκε live: όλα τα 3 chaincodes πήγαν
  σωστά σε sequence 2 σε 5 orgs χωρίς χειροκίνητη παρέμβαση. Η παλιά global σταθερά `CC_SEQUENCE`
  αφαιρέθηκε εντελώς (νεκρός κώδικας μετά το fix).

## ναι Update 2026-07-18 (η' συνεδρία ίδιας μέρας) — private key κρυπτογραφημένο at rest με passphrase (security hardening)

- **Security hardening, όχι bug-fix σε ρητά καταγεγραμμένο bug** — το wallet-extension αποθήκευε το
  ECDSA private key ως raw, plaintext-equivalent `CryptoKey` απευθείας στο IndexedDB
  (`storage.js::storeKeyPair`). Το PIN (`lock.js`) δεν προστάτευε ποτέ αυτό το key υλικό — μόνο
  gated πότε το `background.js` απαντάει σε sign request (`requireUnlocked()`, 30-min session
  window). Οποιοσδήποτε με πρόσβαση στο filesystem/προφίλ browser (malware, φυσική πρόσβαση,
  forensic copy) μπορούσε να διαβάσει το κλειδί κατευθείαν — απόφαση χρήστη μετά από Socratic
  συζήτηση: "να κρυπτογραφείται το κλειδί με passphrase και στο filesystem και στο export/import,
  και το PIN να είναι για την άνεση για εύκολο re-auth". Πλήρες πλάνο:
  `frolicking-gliding-oasis.md`.
- **Design: δύο ανεξάρτητοι κύκλοι ζωής.** (1) PIN window (`wallet_unlocked_until`, 30 λεπτά,
  αμετάβλητο) — gate αν προχωράει η λειτουργία. (2) Νέο decrypted-key session cache
  (`wallet_cached_pkcs8` σε `chrome.storage.session`, base64 raw PKCS8) — ζει μέχρι το κλείσιμο του
  browser ή ρητό `CLEAR_WALLET`. Ο passphrase ζητείται μόνο όταν το cache (2) είναι άδειο — μία φορά
  ανά επανεκκίνηση browser, όσο το cache είναι γεμάτο, unlock παραμένει PIN-only όπως σήμερα.
  Manifest V3 constraint: το background service worker εκδιώκεται μετά από ~30s idle, σβήνοντας
  module-level μεταβλητές — γι' αυτό το cache ζει σε `chrome.storage.session`, όχι σε JS μεταβλητή
  (ίδιο pattern με το PIN window).
- **`keystore.js` αποσυζεύχθηκε πλήρως από το `storage.js`** — έγινε καθαρό crypto module (μηδέν
  `chrome.*`/storage.js εξάρτηση): `exportEncryptedKeystore({privateKey, publicKey, certData}, pass)`
  δέχεται πλέον key υλικό ως παράμετρος αντί να το διαβάζει μόνο του, `importEncryptedKeystore`
  επιστρέφει αποκρυπτογραφημένο key υλικό αντί να γράφει στο storage. Design refinement πέρα από το
  literal κείμενο του πλάνου αλλά μέσα στο πνεύμα του — αναγκαίο γιατί το private-key API του
  storage.js άλλαξε ριζικά (τρία επίπεδα: μόνιμο public key, προσωρινό plaintext pending key κατά τη
  σύντομη περίοδο ανάμεσα σε CSR generation και πρώτο passphrase setup, μόνιμο encrypted envelope).
  Νέα shared `encryptBytes`/`decryptBytes` helpers (PBKDF2-SHA256 600k iterations → AES-GCM 256) τις
  χρησιμοποιούν τόσο το at-rest envelope όσο και το προϋπάρχον full-backup file format — καμία
  duplicate crypto λογική.
- **`background.js`**: νέα `SET_PASSPHRASE`/`UNLOCK_WITH_PASSPHRASE` messages, `getStatus()` νέο
  `needsPassphrase` field, `handleSignFabric`/`handleExportFullBackup` διαβάζουν το private key από το
  session cache αντί για storage απευθείας, `handleImportFullBackup` ξαναφτιάχνει αμέσως το at-rest
  envelope με το ίδιο passphrase (καμία επιπλέον προτροπή), `handleClearWallet` καθαρίζει και το
  cache. Defensive backstop: `handleUnlock` πετάει ρητό `'needs-passphrase'` error αν το cache είναι
  άδειο ακόμα και μετά από επιτυχές PIN — popup.js το πιάνει και re-route-άρει σιωπηλά αντί να δείξει
  παραπλανητικό "λάθος PIN".
- **`popup.html`/`popup.js`**: νέα οθόνη "needs-passphrase" (μπαίνει στο `route()` precedence ΠΡΙΝ το
  απλό PIN-only "locked", ώστε να μη δείχνεται ποτέ όταν το cache είναι άδειο), setup screen απέκτησε
  δύο νέα πεδία (passphrase + confirm) πλάι στο PIN.
- **Tests**: `storage.test.ts` ξαναγράφτηκε πλήρως (public/pending/envelope/cert/isWalletReady, 6 cases
  για isWalletReady), `keystore.test.ts` ξαναγράφτηκε πλήρως (νέα function signatures, adversarial
  cases wrong-passphrase/corrupted-ciphertext/wrong-type/missing-passphrase), `lock.test.ts` πήρε νέο
  `describe` block για το session-key-cache — **ρητά pin-άρει ότι `lockSession()` (και η 30-min
  λήξη) ΔΕΝ καθαρίζει το cache**, μόνο `clearCachedKey()`/`CLEAR_WALLET`. `cd tests && npx vitest run
  unit/frontend` → 119/119 πράσινα σε 10 αρχεία.
- **Ρητά αποδεκτό trade-off**: κανένα migration path για wallets που ήδη εγγράφηκαν με το παλιό
  plaintext format (π.χ. ο test farmer AFM 900000005 από προηγούμενες συνεδρίες) — χρειάζονται
  `CLEAR_WALLET` + re-enroll/re-import μετά από αυτό. Επίσης δεν αλλάζει το threat model για ήδη
  ξεκλειδωμένο session (compromised tab) — μόνο at-rest confidentiality σκληραίνει.
- **Live dev-stack verification εκκρεμεί** (item παρακάτω) — μόνο unit tests έτρεξαν μέχρι στιγμής.

## ναι Update 2026-07-19 (θ' συνεδρία) — wallet-extension security pass: e2e-στυλ gate tests + πραγματικό (live) pentest

**Στόχος χρήστη:** «όλα τα απαραίτητα tests (και end-to-end και penetration) να βεβαιωθούμε ότι δουλεύει
με την πιο ασφαλή κρυπτογραφία, ότι δεν μπορεί να γίνει εκμετάλλευση». Έγινε ολόκληρος κύκλος
security review + adversarial testing + **live penetration test ενάντια στο ζωντανό stack**.

### Α. Το μεγαλύτερο κενό που κλείστηκε — ο πυρήνας «never sign what you cannot verify»
- **Εύρημα (coverage gap):** η πιο κρίσιμη απόφαση όλης της επέκτασης — το `handleSignFabric` gate στο
  `background.js` (απόρριψη foreign MSP / cert που δεν είναι αυτό το wallet / λάθος chaincode fn /
  ΑΦΜ που δεν είναι του αγρότη) — **δεν είχε ΚΑΝΕΝΑ direct adversarial test**. Τα der/protobuf tests
  κάλυπταν τα primitives, το e2e lock-flow τάιζε το SIGN_FABRIC μόνο *garbage bytes* (έλεγχε το lock
  gate, όχι το verification gate).
- **Fix (νέο test, ΜΗΔΕΝ source change):** `tests/unit/frontend/wallet-extension/sign-gate.test.ts`
  (13 tests) — φορτώνει το **ΠΡΑΓΜΑΤΙΚΟ `background.js` service worker** κάτω από ένα `chrome.*` shim +
  `fake-indexeddb`, κάνει πλήρες enrollment (BUILD_CSR→SET_PASSWORD→STORE_CERT) και μετά τρέχει
  ρεαλιστικά, καλοσχηματισμένα Fabric proposals μέσα από το `chrome.runtime.onMessage` όπως ακριβώς
  το popup/content bridge. Καλύπτει: happy-path (+ **end-to-end επαλήθευση**: το low-S DER signature
  που γυρίζει το wallet **όντως verify-άρει** με το public key του πάνω στα ακριβή signBytes, μέσω
  Node `node:crypto` — όχι shape check), foreign-MSP απόρριψη, cert-mismatch, λάθος fn,
  foreign-ΑΦΜ (ο πυρήνας του anti-impersonation), expected.afm/expected.txId binding, invalid-JSON
  payload, missing signBytes, και το lock gate (locked → «κλειδωμένο», fresh wallet → «κλειδωμένο»).

### Β. Parser-differential hardening (protobuf.js) — fail-closed
- **Εύρημα (defense-in-depth):** οι singular-field accessors (`firstBytes/firstStr/firstNum`) διάβαζαν
  την **ΠΡΩΤΗ** εμφάνιση ενός field, ενώ protobuf/Fabric κρατούν την **ΤΕΛΕΥΤΑΙΑ** (scalars) ή κάνουν
  merge (messages). Επιβεβαιώθηκε live (scratch script): proposal με διπλό `channel_id` (field 4)
  → το wallet έβλεπε `"mychannel"` ενώ το Fabric θα commit-άρε `"EVIL-CHANNEL"`. **Parser differential**
  ακριβώς στο component που η δουλειά του είναι η επαλήθευση.
- **Ρητή εκτίμηση σοβαρότητας: ΧΑΜΗΛΗ, όχι live-exploitable** — το on-chain afm-binding (§Γ) + το ότι το
  Fabric δένει το signature στο creator identity ουδετεροποιούν την πρακτική εκμετάλλευση. Παρ' όλα αυτά
  «never sign what you can't verify» απαιτεί να μην υπάρχει ασάφεια.
- **Fix:** `frontends/wallet-extension/src/protobuf.js` — νέος `singular(m,f)` helper **πετάει** αν ένα
  singular field εμφανιστεί >1 φορές (ένα well-formed Fabric proposal ΠΟΤΕ δεν το κάνει), άρα το
  `handleSignFabric` το μετατρέπει σε καθαρό «refusing to sign». Το ΜΟΝΟ νόμιμα-repeated field
  (`ChaincodeInput.args`) περνάει από direct `.get(1)`, δεν αγγίζεται. Νέο test
  `protobuf-adversarial.test.ts` (10 tests): duplicated channel_id/tx_id/creator/mspid → όλα rejected,
  happy-path + repeated-args regression, + resource-exhaustion robustness (huge declared length clamps
  χωρίς allocation, maximally-padded varint τερματίζει, 200-deep nesting δεν κάνει stack overflow,
  truncated nested varint → throw). **Καμία υπάρχουσα assertion δεν έσπασε** (frontend 111→134).

### Γ. Live penetration test ενάντια στο ζωντανό stack (opekepe-backend :8090, self-custody surface)
Οι `/api/farmer/*` routes είναι **σκόπιμα Keycloak-exempt** (ο αγρότης δεν έχει staff SSO — η εξουσία
του είναι η self-custody υπογραφή). Άρα το πραγματικό trust boundary είναι **peer MSP validation +
on-chain afm ACL**, όχι το backend. Επαληθεύτηκε ζωντανά:
- **[ΚΡΙΣΙΜΟ — ΠΕΡΑΣΕ] Self-signed impersonation μπλοκάρεται από το peer.** Έφτιαξα self-signed P-256
  cert `CN=farmer_225610901`, πέρασα `prepare` (200 — απλώς χτίζει unsigned bytes, καμία επικύρωση εκεί),
  **υπέγραψα με το δικό μου κλειδί έγκυρα** και έκανα `endorse` → το peer απάντησε
  `access denied: channel [subsidychannel] creator org [FarmersMSP]`. **Συμπέρασμα: χωρίς cert
  εκδομένο από τη FarmersMSP CA + το matching private key, κανείς δεν μπορεί να υποβάλει.** Το permissive
  `prepare` είναι ακίνδυνο — το peer είναι το gate.
- **[ΠΕΡΑΣΕ] Forged/garbage endorse & submit → HTTP 400.** Method enforcement (GET σε POST-only → 405),
  input validation (missing fields → 400, malformed JSON → 400).
- **[ΠΕΡΑΣΕ] Enroll proxy fails-closed:** enroll χωρίς το pre-registered CA secret → κανένα cert
  (HTTP 502). *(Minor bug — δες Ανοιχτά #13: 502 αντί για καθαρό 401 λόγω λάθος χειρισμού του
  CA auth-failure response shape, fails-closed, όχι security hole.)*
- **[RESIDUAL RISK — δες Ανοιχτά #14] Unauthenticated read enumeration.** Οι tokenless read routes
  (`/api/farmer/profile|entitlements|my-applications`) επιστρέφουν `fullName`, `birthYear` και σύνολα
  δικαιωμάτων για **οποιοδήποτε ΑΦΜ** χωρίς auth. **Κανένα PDC private data (tax/land/IBAN) δεν
  διαρρέει** (επιβεβαιωμένο — μένουν στα private collections). Είναι εγγενές στο self-custody tokenless
  read model, αλλά εκθέτει όνομα/έτος γέννησης/σύνολα σε enumeration.

### Δ. Crypto & scanner επαλήθευση
- **Κρυπτογραφία (επιβεβαιωμένη μέσω tests):** ECDSA **P-256**, **low-S DER** (cross-verified με Node
  crypto στα boundary cases s=N/2), υπογραφή = ECDSA/SHA-256 πάνω στα ακριβή gateway bytes (χωρίς
  double-hash), at-rest **AES-GCM-256** envelope με **PBKDF2-SHA256 600k iterations** + fresh salt/IV
  ανά κλήση, το sign key φορτώνεται **non-extractable** από το session cache. Το νέο sign-gate e2e
  επιβεβαιώνει ΟΛΗ την αλυσίδα decode→gate→sign→valid-signature ζωντανά.
- **Scanners:** `govulncheck` **No vulnerabilities found** (chaincodes ΚΑΙ backends — 0 reachable, τα
  4 imported/30 required είναι μη-καλούμενα, ίδιο με πριν), `npm audit` **0 vulnerabilities** και στα 7
  portals, `gosec` **μόνο 5×G104 (unhandled `.Close()`, Severity LOW)** στο offline-signing surface —
  κανένα HIGH/MEDIUM. *(golangci-lint/shellcheck δεν ήταν εγκατεστημένα αυτή τη συνεδρία — δεν έτρεξαν,
  όπως και σε προηγούμενες.)*

### Ε. Τι ΔΕΝ καλύφθηκε (τίμια)
- **Live browser E2E της πραγματικής επέκτασης** ΔΕΝ έγινε: τα Playwright browsers δεν είναι
  εγκατεστημένα (`~/.cache/ms-playwright` άδειο, το `lock-flow.e2e.ts` και ένα μελλοντικό sign-flow e2e
  χρειάζονται headed Chromium). Το νέο `sign-gate.test.ts` οδηγεί το **πραγματικό `background.js`
  headless** — καλύπτει τη gate λογική + το πραγματικό crypto, ΟΧΙ όμως το πραγματικό Chrome
  content-script injection/popup UI. Items 11/12 (recovery + at-rest live browser verify) **παραμένουν
  ανοιχτά**.

## ναι Update 2026-07-19 (ι' συνεδρία) — full-stack RUNBOOK bring-up + verification pass, doc sync

**Στόχος χρήστη:** σήκωσε ολόκληρη τη στοίβα από το μηδέν με βάση το `RUNBOOK.md`, μετά επιβεβαίωσε
ότι όλα τα καταγεγραμμένα bugs/test-gaps είναι ακόμα ακριβή — έλεγχος απευθείας πάνω στον τρέχοντα
κώδικα/αρχεία, όχι μόνο ανάγνωση παλιάς τεκμηρίωσης.

- **Bring-up:** το stack ήταν πλήρως κατεβασμένο (0 containers/volumes) με ορφανά root-owned crypto
  artifacts στο δίσκο. Sudo-free cleanup (`docker run --rm busybox rm -rf` για τα root-owned dirs +
  pre-create `organizations/ exchange/ channel-artifacts/` ως `papadooo` πριν το `network.sh up`,
  ώστε το Docker bind-mount να μην τα ξαναφτιάξει root → «Permission denied» στο enroll). 4 φάσεις
  RUNBOOK verified: δίκτυο (44 containers, ledger height 18 ίδιο σε 6/6 peers, 3/3 chaincodes
  committed VALID) → backends (6/6 healthy) → frontends (7/7 portals + taxisnet mock IdP + mailpit) →
  seed (`seed-all.sh`, default N=100). **59/59 containers Up, κανένα unhealthy/restarting.**
- **seed-all.sh «100 vs 300» διευκρινίστηκε:** `COUNT="${1:-100}"` (seed-all.sh:42) = 100 αγρότες. Τα
  logs "provisioned 300/300" = 100 αγρότες × 3 εξωτερικά μητρώα (Regional+LPIS+Bank), ΟΧΙ bug.
- **Colleague sync επιβεβαιώθηκε:** 3 commits της Anastasia (`af9d34e`/`9d18ea5`/`9631f5d`) ήταν ήδη
  πλήρως merged στο main πριν ξεκινήσει η συνεδρία (`origin/nasty` δεν έχει τίποτα unmerged, local
  main == origin/main). `af9d34e` προσθέτει νέο `backends/internal/httpapi/ledgerviews.go` (real
  `GET /api/transactions` για EU Observer + `GET /api/parcels` για Regional, derived από
  `GetHistoryForKey`/`DeclaredParcels` — αντικαθιστά παλιά hardcoded λίστα, δεν έχει tests ακόμα).
  `9d18ea5` = πραγματικό bug fix (`LC_NUMERIC=C` σε `gen-citizens.sh`/`gen-external.sh` — Ελληνικό
  locale host έσπαγε δεκαδικά σε κόμμα → invalid JSON στο seeding).
- **Πλήρης απογραφή `tests/` (63 αρχεία, χωρίς node_modules) + colocated `backends/internal/*_test.go`
  (16 αρχεία), διασταυρωμένη με τον πραγματικό κώδικα (`authn.go`, `farmer_gateway.go`,
  `vitest.config.ts`, `tests/package.json`, `tests/Makefile`):** Bugs #13/#14 ακόμα ισχύουν
  αναλλοίωτα (κώδικας ταυτόσημος με τότε). Coverage gaps #5/#6/#7/#8 ακόμα ισχύουν αναλλοίωτα (E2E
  specs μόνο 3/7 portals, καμία register/enroll E2E, 0 CI/CD, 2 μόνο αρχεία React component tests, 0
  tests στο `backends/internal/fabric/` — το τελευταίο ήδη ρητά "εκτός scope" στο `unit/README.md`,
  όχι ξεχασμένο κενό).
- **Νέο εύρημα, item #15 (βλ. Ανοιχτά κάτω):** τα wallet browser-e2e δεν είναι wired σε κανένα `make
  test-*` target.

Καμία αλλαγή κώδικα σε αυτή τη συνεδρία — αμιγώς operational verification + doc sync (αυτό το
αρχείο + `../memory.md`).

## ναι Update 2026-07-19 (ια' συνεδρία) — bug #13 fix, #14 επανεξετάστηκε

- **#13 ΚΛΕΙΣΤΟ.** `backends/opekepe/farmer_gateway.go::enroll` — η ρίζα ήταν ότι το `result` της CA
  έρχεται ως bare string (`""`) σε auth-failure αντί για object, οπότε το `json.Decode` απευθείας σε
  struct με `Result struct{Cert string}` έσκαγε πριν προλάβει να ελεγχθεί το `success`. Fix: decode
  πρώτα σε `Result json.RawMessage`, έλεγχος `success` **πριν** την απόπειρα unmarshal του `Result` σε
  `{Cert string}` (μόνο στο happy path). Live-verified: rebuild+redeploy μόνο του opekepe backend,
  `POST /api/farmer/enroll` με λάθος secret → **401 `{"error":"Authentication failure"}`** (πριν: 502).
  `go build`/`go vet` καθαρά. Το happy-path shape του response είναι αναλλοίωτο (ίδιο `Cert` πεδίο),
  όχι re-tested live με πραγματικό CSR (θα απαιτούσε νέα test-farmer CA registration σε live demo data
  — κρίθηκε δυσανάλογο ρίσκο/όφελος για ένα καθαρά μηχανικό refactor του success path).
- **#14 επανεξετάστηκε, ΠΑΡΑΜΕΝΕΙ ανοιχτό ως συνειδητό trade-off.** Πριν από οποιαδήποτε αλλαγή,
  εντοπίστηκε ότι και οι 3 τεκμηριωμένες mitigations έχουν κρυφό ρίσκο σε αυτή τη συγκεκριμένη
  τοπολογία:
  - **Rate-limiting ανά IP** δεν είναι αξιόπιστο εδώ: το backend port (π.χ. :8090) είναι δημοσιευμένο
    απευθείας στο host (`BACKEND_PUBLISH` σε κάθε `deploy/env/{dev,prod}/*.env`) — αν εμπιστευτούμε
    `X-Forwarded-For`/`X-Real-IP` είναι spoofable με απευθείας κλήση στο port (bypass nginx). Αν
    βασιστούμε στο πραγματικό `RemoteAddr`, όλη η νόμιμη κίνηση μέσω nginx (το πραγματικό flow του
    farmer-portal, same-origin `/api/...` — βλ. `frontends/farmer-portal/src/api/client.ts`) εμφανίζεται
    με **ένα** shared IP (του nginx container), οπότε ένα generic per-IP distinct-AFM όριο θα γέμιζε
    από αμιγώς νόμιμη κίνηση (~100-300 seeded αγρότες) και θα μπλόκαρε ΟΛΟΥΣ.
  - **Κλείσιμο δημόσιου backend port** θα έσπαγε seed/smoke/integration scripts που χτυπάνε τα
    :8090-:8095 απευθείας by design (εκτός nginx) — χρειάζεται πλήρης απογραφή consumers πριν γίνει.
  - **Signature-gated reads** είναι η κρυπτογραφικά σωστή λύση αλλά ανοίγει νέο signing surface στο
    wallet-extension + αγγίζει όλα τα read hooks του farmer-portal — μεγάλο scope, όχι "μικρό fix".
  - **Απόφαση χρήστη:** άφησέ το όπως έχει. Επιβεβαιώνεται ρητά (ξανά) ότι είναι συνειδητό trade-off,
    όχι bug — καμία αλλαγή κώδικα. Οι 3 mitigation επιλογές + το γιατί καμία δεν είναι «απλή, ασφαλής
    αλλαγή» σε αυτή την αρχιτεκτονική μένουν καταγεγραμμένες εδώ για μελλοντική αναφορά, αν ποτέ
    αποφασιστεί να ξαναανοίξει το θέμα (π.χ. αν το backend port ποτέ κλείσει, το per-IP rate-limiting
    ξαναγίνεται βιώσιμο).

## ναι Update 2026-07-19 (ιβ' συνεδρία) — stale «εξετάζεται» ghost banner fix

**Σύμπτωμα:** στο Dashboard/Entitlements/EntitlementRequest/SubsidyForm ενός φρέσκου (μόλις seeded) αγρότη
εμφανιζόταν μόνιμα «Η αίτηση δικαιωμάτων σας εξετάζεται» — φάντασμα, αφού καμία αίτηση δεν υπήρχε καν στο
τρέχον chain state.

**Root cause:** το chaincode δεν εκθέτει (ακόμη) query για το status μιας εκκρεμούς αίτησης δικαιωμάτων
(`ENT_REQ`) — μόνο για το τελικό `ENT_SUMMARY` μετά την έκδοση. Το `hasPendingEntitlementRequest`/
`markEntitlementRequestPending` (`frontends/farmer-portal/src/api/farmer.ts`) γεμίζουν αυτό το κενό με ένα
καθαρά τοπικό `localStorage` marker (bare `'1'`) στο submit. Πρόβλημα: το marker **ποτέ δεν έληγε και ποτέ
δεν καθαριζόταν** — ούτε σε επιτυχή έκδοση δικαιωμάτων, ούτε (κυρίως) σε dev/demo `network down --clean` →
`seed-all.sh` ledger reset, που γεννάει νέο genesis block και ξαναγράφει το ίδιο ΑΦΜ με νέο `registeredAt`.
Το browser `localStorage` επιζεί του reset, οπότε ο παλιός marker έμενε για πάντα — γι' αυτό μαζεύτηκαν
~25 τέτοια «φαντάσματα» σε επαναλαμβανόμενους dev κύκλους.

**Fix (μόνιμος, όχι σημείωση):** ο marker είναι πλέον scoped στο τρέχον `registeredAt` του αγρότη αντί για
bare `'1'`:
- `markEntitlementRequestPending(afm, registeredAt)` αποθηκεύει το `registeredAt` (fallback σε `'1'` αν
  άγνωστο τη στιγμή του submit).
- `hasPendingEntitlementRequest(afm, registeredAt)` επιστρέφει `true` μόνο αν το αποθηκευμένο ταιριάζει με
  το ΤΡΕΧΟΝ `registeredAt` — αλλιώς αυτο-ακυρώνεται σιωπηλά (καμία χειροκίνητη εκκαθάριση `localStorage`
  ποτέ ξανά). Όταν το `registeredAt` δεν είναι ακόμη γνωστό στον caller (προφίλ σε φόρτωση) πέφτει πίσω
  στην παλιά συμπεριφορά (flag υπάρχει → `true`) — σκόπιμα συντηρητικό, ώστε να μη επιτραπεί ποτέ διπλή
  υποβολή λόγω race στο loading.
- Τα 2 σημεία που γράφουν το marker (`useSubmitEntitlementRequest`, on-success + duplicate-catch) παίρνουν
  το `registeredAt` από το ήδη cached `['farmer', afm]` query (`qc.getQueryData`), όχι νέο fetch.
- Τα 4 σημεία που διαβάζουν το marker για rendering (`Dashboard.tsx`, `Entitlements.tsx`,
  `EntitlementRequest.tsx`, `SubsidyForm.tsx`) περνούν το ήδη-φορτωμένο `farmer?.registrationDate` από το
  υπάρχον `useFarmer()` hook του κάθε page — καμία επιπλέον κλήση δικτύου.
- Το εσωτερικό `refetchInterval` polling guard μέσα στο `useEntitlements` (μόνο ελέγχει αν να συνεχίσει το
  polling, δεν render-άρει τίποτα ψευδές) έμεινε στην παλιά 1-arg μορφή σκόπιμα — χαμηλό ρίσκο (χειρότερο
  σενάριο: λίγα extra harmless GET requests), το wiring ενός δεύτερου query θα απαιτούσε reorder hooks σε
  4 αρχεία για οριακό όφελος.

Verified: `tsc --noEmit -p .`, `eslint` στα 5 αγγιγμένα αρχεία, και `npm run build` όλα καθαρά. Όχι ακόμη
live-browser-verified (θα χρειαζόταν πραγματικό `network down --clean && seed-all.sh` reset κύκλο για να
αναπαραχθεί το πριν/μετά σενάριο ζωντανά).

## ναι Update 2026-07-19 (ιγ' συνεδρία) — E2E για ΟΛΑ τα org portals + real UI data + observer mock→real

**Στόχος χρήστη:** «φτιάξε όλα τα tests (E2E και ό,τι έχει μείνει) στα portals των οργανισμών, να
τεσταριστεί και από το UI.» Αποτέλεσμα: item #5 (missing E2E specs) **ΚΛΕΙΣΤΟ**, ένα πραγματικό bug
(observer mock transaction log) βρέθηκε+διορθώθηκε, και όλα τα org portals δείχνουν πλέον **πραγματικά
on-chain δεδομένα** από ένα driven lifecycle.

### Α. Driven farmer lifecycle → real data σε ΟΛΑ τα portals (νέο `tests/harness/drive-showcase.sh`)
- **Πρόβλημα:** σε φρέσκο seed τα org portals ήταν ΑΔΕΙΑ — το `seed-all.sh` φορτώνει μόνο policy+AADE
  citizens+registries, ΚΑΝΕΝΑΝ farmer on-chain (αυτό είναι το self-custody wallet flow, δεν τρέχει
  headless). Άρα οι E2E write-paths έκαναν πάντα skip και δεν υπήρχε τίποτα να δει κανείς στα portals.
- **Λύση (χωρίς να ξαναγραφτεί το wallet signing):** νέο idempotent `drive-showcase.sh` που **ξαναχρησιμοποιεί
  την ΙΔΙΑ αυτοματοποίηση των backends.** Ρίχνει 3 writes μέσω των demo-seed endpoints του OPEKEPE
  (`/api/admin/seed/{farmer,entitlement-request,application}`) και μετά ΟΛΑ γίνονται μόνα τους:
  aade auto-tax-screen → RecordFarmerVerification → ministry auto-ApproveNationalAllocation → OPEKEPE
  IssueEntitlements → aade/regional auto-validate την ΕΑΕ → orchestrator AssessEligibility → Finalize →
  IssuePaymentOrder → bank execute. Επιλέχθηκε ο seeded compliant PROFESSIONAL πολίτης **449470347**
  (Ιωάννης Κωνσταντίνου) — 3 LPIS αγροτεμάχια = **54.12 ha → 54 δικαιώματα** (declared == official,
  0% diff, περνάει κάθε tolerance), scheme **BISS** (210 €/ha) → **ΕΑΕ €11.340**.
- **Wired στο `tests/harness/stack.sh up`** μετά το seed (idempotent no-op αν ο farmer υπάρχει ήδη), ώστε
  integration + E2E + τα portals να έχουν πάντα ντετερμινιστικά real δεδομένα. Live-verified end-to-end:
  entitlements activeCount=54, application → **PAYMENT_ORDERED → PAYMENT_COMPLETE** (το bank E2E εκτέλεσε
  την πραγματική πληρωμή), ministry national reserve → 54 allocated (0.54% utilization).

### Β. Bug: observer «Blockchain Transaction Log» = mock δεδομένα (βρέθηκε+διορθώθηκε)
- **Εύρημα:** ο `af9d34e` πρόσθεσε τους real handlers `listTransactions`/`listParcels`
  (`backends/internal/httpapi/ledgerviews.go`) αλλά **ΠΟΤΕ δεν τους wire-άρισε στο `Register()`** — dead
  code, 404 live — και το observer frontend (`Transactions.tsx` + `index.tsx`) render-αρε hardcoded
  `MOCK_TIMELINE` με ψεύτικα txIds. Σε ένα audit portal της ΕΕ αυτό είναι πραγματικό bug.
- **Fix:** (1) wire `/api/transactions` + `/api/parcels` στο shared `Register()`. (2) νέο `useTransactions()`
  hook (`observer-portal/src/api/admin.ts`) που διαβάζει το live endpoint, με `refetchInterval` 5s. (3)
  rewire και τις 2 observer σελίδες να δείχνουν real data + honest empty-state, χωρίς fabricated block
  numbers. `go build`/`go vet`/`tsc`/`eslint` καθαρά. **Rebuild+redeploy euobserver backend + observer
  frontend.** Live-verified: `/api/transactions` → **6-7 πραγματικές συναλλαγές** με real txIds
  (APPLICATION_SUBMITTED→TAX_VALIDATED→…→PAYMENT_ORDER_ISSUED→PAYMENT_COMPLETED), screenshot επιβεβαιωμένο.

### Γ. E2E specs για τα 4 org portals που έλειπαν (item #5) + fix του farmer spec
- **Νέα specs:** `specs/{opekepe/dashboard,ministry/decisions,bank/payments,observer/audit}.spec.ts` — ίδιο
  pattern με τα υπάρχοντα aade/regional (authenticated real-backend render + conditional real-write που
  κάνει skip όταν δεν υπάρχει actionable row). Ο observer spec έχει και **regression guard** ότι το
  mock-only event `TAX_VALIDATION_PASSED` ΕΞΑΦΑΝΙΣΤΗΚΕ ενώ το real `TAX_VALIDATED`/`PAYMENT_ORDER_ISSUED`
  εμφανίζεται — pin-άρει το mock→real switch.
- **farmer spec (ήταν ΚΟΚΚΙΝΟΣ):** (1) hardcoded farmer 207450327 → 449470347 (ο driven farmer). (2)
  βρέθηκε ότι ο mock wallet ήταν **stale**: το `WalletSync` (App.tsx) πλέον `await`-άρει `wallet.getCert()`
  (νέο, από το wallet-recovery/at-rest work) πριν flip-άρει το `walletChecked` — ο mock απαντούσε μόνο
  `OPEKEPE_GET_STATUS`, οπότε η εφαρμογή κολλούσε 30s στο global spinner (`RequireSession`). Fix: ο mock
  απαντάει τώρα και `OPEKEPE_GET_CERT` με placeholder public cert.
- **Verified:** **playwright 11 passed / 3 skipped** (τα 3 skips είναι τα conditional writes που νόμιμα
  κάνουν skip: regional request auto-completed, η ΕΑΕ ήταν κάτω από το escalation threshold, το bank
  order εκτελέστηκε ήδη). Integration `go test ./...` πράσινο (τώρα με farmer 449470347). Frontend vitest
  **139 passed**, backend `internal/...` πράσινο.

### Δ. Onboarding E2E (2ο μισό item #5) — ΕΓΙΝΕ (ίδια συνεδρία, δεύτερο πέρασμα)
- Νέο `tests/e2e/specs/farmer/onboarding.spec.ts` (8 tests) που οδηγεί το **ΠΡΑΓΜΑΤΙΚΟ Taxisnet PKCE
  OAuth login** και καλύπτει auto-approve (compliant) + hybrid staff-approve (non-compliant) + adversarial
  (401/403 + enroll wrong-secret 401 = bug #13 regression) + /enroll render. Idempotent (reset του
  `registration_requests` row μέσω docker exec, best-effort). Βλ. item #5 παρακάτω για λεπτομέρειες.
  **Full E2E suite: 19 passed / 3 skipped.** Επιλεγμένοι citizens: 209874906 (compliant) / 427896102
  (AFM_INACTIVE → pending).

### Ε. Τι ΔΕΝ έγινε (τίμια)
- Τα conditional write-path E2E (ministry escalated approve, regional land record) δεν ασκήθηκαν ζωντανά
  γιατί ο συγκεκριμένος driven lifecycle δεν παρήγαγε escalated/non-terminal κατάσταση — το happy path
  (bank execute) ασκήθηκε πλήρως. Για escalated coverage θα χρειαζόταν δεύτερος driven farmer πάνω από το
  escalation threshold (bonus, δεν έγινε).

## ναι Update 2026-07-20 (ιδ' συνεδρία) — popup.test.ts ολοκληρώθηκε (διακεκομμένη συνεδρία) + item #15 ΚΛΕΙΣΤΟ + item #12 superseded

**Πλαίσιο:** η προηγούμενη συνεδρία (commit `c5eaa10` "nai nai nai") σταμάτησε στη μέση επειδή
τελείωσε το usage — το `popup.test.ts` (4ο νέο αρχείο του commit, μαζί με `backup-restore.test.ts`/
`content.test.ts`/`inject.test.ts` που ήταν ήδη πράσινα) έμεινε στα 0/23 tests.

### Α. `popup.test.ts` — από 0/23 σε 23/23, δύο ξεχωριστά jsdom bugs
- **Bug 1 (root cause των 23/23 αρχικών failures):** το `loadPopup()` helper έκανε `new JSDOM(rawHtml,
  { url, pretendToBeVisual: true })` **χωρίς** `runScripts` — το επακόλουθο `win.eval(popupJsSource)`
  εκτελούνταν σε realm αποσυνδεδεμένο από το `dom.window.document`, άρα κάθε
  `document.getElementById(...)`/`document.addEventListener('DOMContentLoaded', ...)` μέσα στο
  πραγματικό `popup.js` έβλεπε ένα "ξένο" document και σιωπηλά δεν έκανε τίποτα (`init()` ποτέ δεν
  έτρεχε). **Fix:** πρόσθεσα `runScripts: 'dangerously'` στο constructor. → 18/23 πράσινα.
- **Bug 2 (νέο, αποκαλύφθηκε ΑΠΟ το fix του Bug 1):** το `runScripts: 'dangerously'` ενεργοποιεί και
  το δικό του jsdom document-lifecycle, το οποίο σιωπηλά πυροδοτεί ένα **πραγματικό** δεύτερο
  `DOMContentLoaded` πέρα από το χειροκίνητο `doc.dispatchEvent(...)` που έκανε ήδη το test — άρα το
  wire-up callback του `popup.js` (και το `init()` μέσα του) έτρεχε **δύο φορές**, σπάγοντας ακριβώς
  τα tests που ελέγχουν re-routing μετά από SET_PASSWORD/UNLOCK/LOCK_WALLET (5 failures). **Fix:**
  αντί για χειροκίνητο dispatch, το test περιμένει το πραγματικό event μία φορά
  (`doc.addEventListener('DOMContentLoaded', resolve, { once: true })` όταν `readyState==='loading'`).
- **Bug 3 (τελευταίο, μετά τα 2 παραπάνω):** ακόμα 4 tests απέτυχαν με λάθος τελική οθόνη παρόλο που η
  σωστή σειρά κλήσεων (`GET_STATUS→SET_PASSWORD→GET_STATUS→route→show`) αποδεδειγμένα γινόταν
  (επιβεβαιώθηκε με προσωρινό monkey-patch tracing) — καθαρό timing: το `flush()` helper (3
  `await Promise.resolve()` ticks) δεν επαρκούσε για δύο διαδοχικά mocked `sendMessage` round-trips.
  **Fix:** το default του `flush()` ανέβηκε 3→10 ticks (ένα σημείο, όλα τα call sites ωφελούνται).
- **Αποτέλεσμα:** `popup.test.ts` 23/23, όλο το wallet-extension suite 12 αρχεία/**182 tests** πράσινα,
  καμία παλινδρόμηση.

### Β. Item #15 ΚΛΕΙΣΤΟ — wallet browser-e2e wired
- `tests/package.json`: `test:e2e:wallet:lock` (το παλιό script, μετονομάστηκε) +
  **νέο** `test:e2e:wallet:sign` + `test:e2e:wallet` (τρέχει και τα δύο διαδοχικά).
- **Νέο** `make test-e2e-wallet` στο `tests/Makefile` — σκόπιμα **εκτός** `test-e2e`/`test-all` γιατί
  browser extensions δεν τρέχουν headless (Playwright/Chrome constraint) άρα δεν είναι CI-friendly,
  τρέχεται ρητά/χειροκίνητα.
- **Live-verified και τα δύο** (headed Chromium, πραγματικό unpacked extension, real display):
  `lock-flow.e2e.ts` **15/15 passed**, `sign-flow.e2e.ts` **8/8 passed**.

### Γ. Item #12 superseded (η περιγραφή του ήταν stale) — η ουσία του τώρα καλυμμένη
Το item #12 περιέγραφε live-browser verification ενός two-tier PIN+passphrase UI (ξεχωριστό
"needs-passphrase" screen, `SET_PASSPHRASE`/`UNLOCK_WITH_PASSPHRASE` messages) από το η' πέρασμα
(2026-07-18). **Ο τρέχων κώδικας δεν έχει πια αυτό το σχήμα** — επιβεβαιωμένο απευθείας στον κώδικα
σήμερα: `background.js` έχει μόνο `SET_PASSWORD`/`UNLOCK` (ενιαίος κωδικός για unlock ΚΑΙ
encryption-at-rest), `popup.html` έχει μόνο 5 screens (loading/not-enrolled/setup/locked/unlocked,
ΚΑΝΕΝΑ "needs-passphrase"). Η ίδια η ανησυχία πίσω από το #12 — ζωντανή, browser-based επιβεβαίωση
ότι setup→unlock→lock→restart-persistence→export/import δουλεύουν σωστά με το encrypted-at-rest
key — είναι πλέον καλυμμένη από το μόλις τρέξιμο `lock-flow.e2e.ts` (§Β πάνω): πραγματικό
setup+password, lock/unlock, λάθος password rejected, auto-lock alarm, **κλείσιμο+ξανά-άνοιγμα
profile (πραγματικό browser restart) → σωστό unlock**, EXPORT_FULL_BACKUP/CLEAR_WALLET/
IMPORT_FULL_BACKUP round-trip. Κλείνει σαν superseded, όχι σαν literal completion του παλιού κειμένου.

## ναι Update 2026-07-20 (ιε' συνεδρία) — fabric Go unit tests (item #8) + React component-level tests (item #7) + #11 χειροκίνητα επιβεβαιωμένο

**Στόχος χρήστη:** «κάνε πλήρες όλων των ειδών τα απαραίτητα tests #8 και #7, το #11 το έχουμε κάνει εμείς
οι ίδιοι από browser και δουλεύει μια χαρά».

### Α. Item #8 ΚΛΕΙΣΤΟ — `backends/internal/fabric/` unit tests
3 νέα colocated αρχεία (ίδιο τεκμηριωμένο exception του `tests/unit/README.md`), 26 tests συνολικά,
**όλα πράσινα, καμία παλινδρόμηση στο υπόλοιπο backends module** (`go test ./internal/...`):
- `offline_test.go` (11 tests) — `innerProposalBytes`/`innerEnvelopePayload` (canonical proto-bytes
  εξαγωγή πριν την υπογραφή): σωστή εξαγωγή, missing nested message, empty nested bytes, garbage
  top-level bytes, empty input, wrong-message-type.
- `farmer_ca_test.go` — `isDigits` (table-driven, injection-attempt case
  `"900000005,hf.Revoker=true"`), `newEnrollmentSecret`/uniqueness, `FarmerCARegister` invalid-AFM/
  invalid-category fail **πριν** από οποιοδήποτε config/CA/network call (επιβεβαιωμένο με ανάγνωση
  κώδικα ότι το early-return validate-πρώτα pattern το επιτρέπει, χωρίς live CA).
- `fabric_test.go` — `CleanError` (nil/plain-error/gRPC-χωρίς-details/gRPC-με-1-detail/gRPC-με-πολλαπλά-
  details) + `isMVCC` table-driven.
- Ό,τι μένει στο πακέτο (`Connect`/`Evaluate`/`Submit`/`newGRPCConnection`/κλπ.) είναι live-gRPC by
  design — ήδη ρητά τεκμηριωμένο ως εκτός scope στο `unit/README.md`, δεν άλλαξε.

### Β. Item #7 ΚΛΕΙΣΤΟ (τίμια — δεν σημαίνει 100% κάλυψη 274 αρχείων) — React component-level tests
7 νέα αρχεία, `tests/unit/frontend/farmer-portal/`, 44 νέα tests, όλα πράσινα (`unit/frontend` +
`regression` σύνολο: **25 αρχεία / 251 tests**, καμία παλινδρόμηση):
- `Badge.test.tsx`, `Modal.test.tsx`, `Table.test.tsx` — reusable UI primitives (`components/ui/`).
- `StatusBadge.test.tsx`, `Timeline.test.tsx` — shared business-logic display components (Greek label
  mapping + fallback-σε-raw-string για άγνωστες τιμές, ποτέ crash).
- `useWallet.test.tsx` — κρίσιμο hook: extension-not-installed, backend-error-humanization (password
  mismatch / undecoded-JSON), success path (buildCSR→POST→storeCert→auth-store update), clearError.
- `EntitlementRequest.test.tsx` — πλήρες page-level flow (gate states/validate()/review step) μέσα από
  `MemoryRouter` + mocked `api/farmer`/react-query, κάλυψε 3 gate οθόνες + form validation + successful
  advance στο review step.
- Επιλέχθηκε αντιπροσωπευτικό δείγμα ανά **είδος** component (primitive/interactive/shared-display/
  hook/full-page) αντί για εξαντλητική κάλυψη και των 7 portals — η ίδια αρχιτεκτονική
  (`react-query` + `@testing-library/react` + mocked `api/*.ts` module) επαναλαμβάνεται πανομοιότυπα
  στα υπόλοιπα ~13 candidate components (regional Input/Select, opekepe RegistrationRequests, bank
  maskIBAN, ministry Approvals κλπ) — δεν έγιναν, θα ήταν επανάληψη του ίδιου pattern χωρίς νέο ρίσκο
  να καλυφθεί.
- **Νέο test-infra fix, θεμελιώδες:** `tests/vitest.setup.ts` δεν είχε ποτέ `afterEach(cleanup)` από
  `@testing-library/react` — `render()` από διαδοχικά `it()` blocks στοιβαζόταν στο jsdom document
  χωρίς unmount, `getByText` έβρισκε πολλαπλά matches από ΠΡΟΗΓΟΥΜΕΝΑ tests. Δεν είχε φανεί ποτέ πριν
  γιατί όλα τα προϋπάρχοντα component-adjacent tests χρησιμοποιούσαν `renderHook` (όχι `render`), το
  οποίο δεν κάνει query πάνω στο DOM. Fix μονής γραμμής, ωφελεί ΚΑΘΕ μελλοντικό component-render test
  στο project, όχι μόνο τα καινούρια.
- **Νέο test-infra fix #2:** jsdom δεν υλοποιεί `Element.prototype.scrollIntoView` — πολλές σελίδες
  (π.χ. `EntitlementRequest.goToReview()`) το καλούν unconditionally. Προστέθηκε global no-op stub στο
  `vitest.setup.ts`, guarded με `typeof Element !== 'undefined'` ώστε να μη σπάσει τα per-file
  `@vitest-environment node` tests του wallet-extension (crypto/der κλπ. — χρειάζονται πραγματικό
  `crypto.subtle`, δεν έχουν καν `Element`).
- **`react-router-dom` προστέθηκε στο shared test harness** (`tests/package.json` +
  `vitest.config.ts` alias), ίδιο pinned-local-copy pattern με το ήδη υπάρχον react/react-dom/
  @tanstack/react-query (@7.17.0, ίδια έκδοση με `frontends/farmer-portal`) — μια πρώτη προσπάθεια να
  γίνει alias απευθείας πάνω στο copy του `frontends/farmer-portal/node_modules` προκάλεσε dual React
  instance / "Invalid hook call" (esbuild pre-bundling issue), εγκαταλείφθηκε υπέρ του pinned-local
  pattern.

### Γ. Item #11 ΚΛΕΙΣΤΟ (χειροκίνητα επιβεβαιωμένο από τον χρήστη, όχι automated E2E)
Ο χρήστης δοκίμασε ο ίδιος ολόκληρο το wallet-recovery user journey από πραγματικό browser με την
πραγματική επέκταση και επιβεβαίωσε ρητά ότι δουλεύει σωστά — καμία headless/Playwright αυτοματοποίηση
δεν προστέθηκε γι' αυτό (δεν ήταν διαθέσιμο εργαλείο browser-automation σε προηγούμενη συνεδρία, και
πλέον κρίνεται περιττό μετά τη χειροκίνητη επιβεβαίωση).

## ναι Update 2026-07-20 (ιστ' συνεδρία) — gosec G115 + eslint set-state-in-effect διορθώθηκαν (production-grade static-analysis pass) + νέο edit-mode prefill test

**Πλαίσιο:** μετά το κλείσιμο #7/#8/#11 (ιε' συνεδρία) δόθηκε ουσιαστική απάντηση για άλλα απαραίτητα
production-grade tests, `./static-analysis/run.sh` έτρεξε και βρήκε 2 πραγματικά ευρήματα. Ο χρήστης
ζήτησε άμεση διόρθωση («διόρθωσε τα τώρα»).

### Α. gosec G115 ×4 — `backends/internal/store/parcelgen.go`
4× integer-overflow-conversion warnings (`uint64→int`/`int→uint64`) μέσα στον synthetic
parcel-generator: το `seed` είναι deterministic FNV hash του ΑΦΜ (demo-data, όχι attacker input) και
το `idxMod` ήδη wrap-άρει οποιοδήποτε sign flip πίσω σε valid εύρος — gosec δεν κάνει value-range
inference, βλέπει απλώς τον τύπο. **Fix:** 4 inline `#nosec G115 -- <λόγος>` σχόλια (γραμμές
111/114/208/211), ίδιο idiom με τα ήδη υπάρχοντα 12+ σημεία στο backend (`farmer_ca.go`,
`config.go`, `oauth.go`, `httpapi.go`, `fabric.go`, `farmer_gateway.go`, `api.go`) — καμία αναδόμηση
κώδικα, το flagged pattern είναι γνήσια ακίνδυνο. `gofmt -w` για ευθυγράμμιση σχολίων.
**Verified:** `golangci-lint` (gosec) → **0 issues** σε backends+chaincodes, `go build ./...` +
`go vet ./...` + `go test ./internal/...` όλα καθαρά, καμία παλινδρόμηση.

### Β. eslint `react-hooks/set-state-in-effect` — `EntitlementRequest.tsx:104`
Το prefill-σε-edit-mode pattern καλούσε `setState` synchronously μέσα σε `useEffect`
(`if (!prefilled && isEditing …) { setParcels(...); setPrefilled(true) }`) → επιπλέον
commit+re-render pass. **Fix:** αντικαταστάθηκε με το React-recommended "adjust state during
render" pattern (react.dev) — conditional `setParcels`/`setPrefilledFor` απευθείας στο render body,
φρουρούμενο συγκρίνοντας ένα νέο `prefilledFor: string | null` state με το `effectiveFarmerId` (αντί
για boolean flag). Το `useEffect` import αφαιρέθηκε (πλέον αχρησιμοποίητο). Αυτό ΔΕΝ είναι
suppression comment — πραγματική αλλαγή στο πώς γίνεται sync το state, γιατί δεν υπήρχε προηγούμενο
precedent στο codebase για suppress πάνω σε hook-pattern lint rules (το μοναδικό υπάρχον
`eslint-disable-next-line` precedent καλύπτει μόνο `@typescript-eslint/no-explicit-any`).
**Verified:** eslint καθαρό σε 7/7 portals, πλήρες frontend suite 25/25 αρχεία, 251/251 tests πριν
το §Γ (καμία παλινδρόμηση από το refactor).

### Γ. Νέο test — έκλεισε το coverage gap που άφηνε το refactor
Κανένα από τα 6 υπάρχοντα tests του `EntitlementRequest.test.tsx` δεν ασκούσε το edit-mode prefill
path με γεμάτο `existingReq.parcels` — το §Β refactor δεν είχε άμεση επαλήθευση συμπεριφοράς. Νέο
`describe` block "edit mode: prefill από existingReq" γράφτηκε ως πραγματικό αρχείο (όχι ad-hoc
terminal script): ανοιχτό παράθυρο (`status: 'OPEN'`) + υπάρχουσα αίτηση
(`existingReq.parcels` μη-κενό) + καμία `entitlements` ακόμα → επιβεβαιώνει τίτλο "Επεξεργασία
αίτησης δικαιωμάτων" ΚΑΙ ότι τα input values (`parcelId`, `hectares`) είναι σωστά προγεμισμένα
(`getByDisplayValue`). **Πέρασε με την πρώτη** (7/7 στο αρχείο, χωρίς καμία διόρθωση στο ίδιο το
component) — το refactor ήταν ήδη σωστό, το test απλώς κλείνει το κενό κάλυψης. Frontend suite μετά:
**25 αρχεία / 252 tests, όλα πράσινα**.

### Δ. Πλήρες static-analysis πέρασμα καθαρό
`./static-analysis/run.sh` → `golangci-lint`: 0 issues (backends + chaincodes), `eslint`: καθαρό σε
7/7 portals, `shellcheck`: καθαρό → **`static-analysis: OK.`**

Καμία αλλαγή δεν έγινε commit (working tree μόνο), σύμφωνα με την πάγια οδηγία «καμία commit χωρίς
ρητό αίτημα».

## ναι Update 2026-07-20 (ιζ' συνεδρία) — container scanning (Trivy) + secrets scanning (gitleaks), production-grade

**Στόχος χρήστη:** «κάντα τώρα πολύ προσεκτικά, και αν βρεις bugs διόρθωσέ τα επιτόπου» — image-level
vulnerability scan + full git-history secrets scan, δύο επιφάνειες που το `dependency-scan.sh`
(go.mod/package.json μόνο) ΔΕΝ βλέπει καθόλου (OS packages ψημένα μέσα στο image, ή vendored binaries
σαν το fabric-ca-client).

### Α. Bug βρέθηκε+διορθώθηκε: CRITICAL grpc-go auth-bypass στο vendored `fabric-ca-client`
- **Εύρημα:** `opekepe-hlf-backend-opekepe:latest` έτρεχε `hyperledger/fabric-ca:1.5.12` ως πηγή του
  `fabric-ca-client` binary (`backends/opekepe/Dockerfile:27`) — ένα ξεχωριστό, ξεχασμένο instance του
  **ίδιου** CVE-2026-33186 (grpc-go HTTP/2 path-validation auth bypass, CRITICAL) που είχε ήδη διορθωθεί
  νωρίτερα στο δικό μας `backends/go.mod`. Το binary ήταν χτισμένο πάνω σε grpc v1.61.0, συνολικά **35
  HIGH/CRITICAL CVEs** (x/crypto/ssh, x/net, stdlib, grpc). Root cause: stale upstream image tag, ποτέ
  δεν bump-αρίστηκε παράλληλα με το υπόλοιπο toolchain/dependency work.
- **Fix:** `hyperledger/fabric-ca:1.5.12` → `1.5.21` (τελευταία upstream release, build go1.26.4).
  Rebuild `opekepe-hlf-backend-opekepe` + redeploy. **Live-verified**: `docker exec opekepe-backend-1
  fabric-ca-client version` → `v1.5.21, go1.26.4`. Trivy: 35→**1** εναπομείναν CVE (βλ. §Γ).

### Β. musl/apk CVE-2026-40200 — 13 Dockerfiles, `apk upgrade --no-cache`
Όλα τα alpine-based images (5 backends: aade/bank/euobserver/ministry/regional, 7 nginx-portals:
aade/bank/farmer/ministry/observer/opekepe/regional-portal, + taxisnet-mock-portal) πρόσθεσαν
`RUN apk upgrade --no-cache` πριν από/μαζί με το `apk add`, ώστε το OS layer του image να μην κολλάει
σε παλιά μεταγλωττισμένη έκδοση του musl libc κατά το build time. Rebuild ΟΛΩΝ (`run-stack.sh backend`
+ `run-stack.sh frontend`), health checks πράσινα.

### Γ. Πλήρες Trivy inventory scan — 16 project images
15/16 images **0 HIGH/CRITICAL** (5 alpine backends, 8 nginx portals — base resolves σε alpine 3.21.3,
3 distroless chaincode images). 1 residual, **opekepe backend**, ρητά αποδεκτό:
- **21 Debian 12.15 OS-package CVEs** (bsdutils/gzip/libacl1/libblkid1/libmount1/libsmartcols1/
  libtinfo6/libuuid1/mount/ncurses/perl-base ×7 incl. CRITICAL CVE-2026-13221/util-linux/zlib1g CRITICAL
  CVE-2023-45853 `will_not_fix`) — **επιβεβαιώθηκε ενεργά, όχι απλά αγνοήθηκε**: `apt-get upgrade -s`
  simulation μέσα σε φρέσκο `debian:bookworm-slim` έδειξε **μηδέν** πακέτα με διαθέσιμο upgrade. Κανένα
  Debian patch δεν υπάρχει ακόμα για αυτά. Δεν είναι κενό — είναι το ίδιο πάτωμα με τα ρητά αποδεκτά
  #10/#14 παρακάτω.
- **1 HIGH `stdlib CVE-2026-39822`** (os.Root symlink-following) μέσα στο ίδιο το fabric-ca-client
  binary — installed go1.26.4, fix σε 1.25.12/1.26.5/1.27.0-rc.2. Το upstream Hyperledger fabric-ca:1.5.21
  build είναι ένα Go patch release πίσω, δεν διορθώνεται χωρίς να χτίσουμε το fabric-ca-client από source
  εμείς οι ίδιοι (εκτός scope σήμερα).

### Δ. gitleaks — πλήρες git history scan, 1 finding, false positive
Μοναδικό finding: `generic-api-key` rule, `memory.md:964`, commit `ab4bc1f` (2026-07-04) —
επιβεβαιώθηκε (`git show`) ότι είναι ένα **WireGuard PUBLIC key** μέσα σε τεκμηρίωση ("15.4 AADE MacBook
Keys"), όχι private/secret υλικό (public keys προορίζονται να μοιράζονται). Απόν από το τρέχον HEAD.
**Καμία git-history rewrite δεν έγινε** (θα ήταν αδικαιολόγητη destructive ενέργεια για false positive).

### Ε. Δύο νέα permanent scripts, wired στο `make test-security`
`tests/security/container-scan.sh` (Trivy πάνω σε ΟΛΑ τα τοπικά `opekepe-hlf-*` images, exit 1 σε
HIGH/CRITICAL) και `tests/security/secrets-scan.sh` (gitleaks πάνω σε όλο το git history) — και τα δύο
μέσω Docker (δεν χρειάζονται τοπικό binary install). `tests/Makefile::test-security` πλέον τρέχει
4 σκριπτ αντί για 2. Και τα δύο **actually τρέχτηκαν end-to-end** πάνω στο πραγματικό repo/images, όχι
μόνο γράφτηκαν.

Καμία αλλαγή δεν έγινε commit (working tree μόνο), σύμφωνα με την πάγια οδηγία.

## ναι Update 2026-07-21 (ιη' συνεδρία) — ζωντανό `pentest.sh` (36 OK/20 findings, 0 HIGH/CRITICAL) + production mesh test-plan

**Πλαίσιο:** ρητό αίτημα χρήστη «με απόλυτη προσοχή, πολλά σοβαρά penetration tests, χωρίς να σπάσει
τίποτα, πρώτα report μετά fixes» — ΚΑΙ ρητή διόρθωση mid-task: «μην τα τρέξεις από τερματικό, φτιάξε
πρώτα αρχεία κώδικα στο tests folder». Άρα το pentest γράφτηκε ΠΡΩΤΑ σαν μόνιμο αρχείο, μετά τρέχτηκε.

### Α. Νέο permanent script — `tests/security/pentest.sh`
37 ζωντανοί, ΜΗ-καταστροφικοί έλεγχοι πάνω στο τρέχον stack (μόνο GET + POST σε ανύπαρκτα IDs που
μπλοκάρονται από το auth middleware πριν φτάσουν σε business logic — μηδενικό ρίσκο state mutation).
Wired σε νέο `make test-pentest` target (ΔΕΝ μπαίνει στο `test-all` — audit ενέργεια, ρητά χειροκίνητη,
ίδιο pattern με `test-e2e-wallet`). Καλύπτει: auth enforcement σε read/write routes (6 orgs × πολλαπλά
routes, χωρίς/με garbage token), `/api/internal/tax-screen` unauthenticated host-reachability, OAuth2/PKCE
hardening (redirect_uri whitelist, S256-only, unknown client), SQLi/XSS/path-traversal injection payloads,
security headers στα portals, CouchDB/Postgres port-reachability (χωρίς credential-guessing).

**Αποτέλεσμα (live run, 2026-07-21): 36 OK / 20 findings, 0 HIGH/CRITICAL.** Λεπτομέρειες:
- Auth enforcement (401) σωστό σε ΟΛΑ τα read/write routes, 6/6 orgs, με/χωρίς garbage token.
- OAuth/PKCE: open-redirect μπλοκαρισμένο, PKCE-downgrade (`plain`) μπλοκαρισμένο, unknown client
  μπλοκαρισμένο, νόμιμο flow ΔΕΝ σπάει (control test).
- Καμία injection payload δεν πέρασε (καθαρό JSON, καμία 500/reflection).
- 1 MEDIUM-ουσίας finding (καταγράφηκε ως INFO γιατί δοκιμάστηκε με fake ΑΦΜ): `/api/internal/tax-screen`
  είναι σκόπιμα Keycloak-exempt (server-to-server design) αλλά η θύρα AADE :8091 είναι δημοσιευμένη σε
  `0.0.0.0` → οποιοσδήποτε φτάσει τη θύρα μπορεί να ρωτήσει tax-compliance status για ΟΠΟΙΟΔΗΠΟΤΕ ΑΦΜ
  χωρίς token. Σε dev/localhost χαμηλό ρίσκο, θα γίνει ουσιαστικό μόλις υπάρχουν πραγματικά μηχανήματα
  σε home LANs (βλ. §Β παρακάτω + item #17).
- 7 LOW: λείπουν `X-Frame-Options`/`X-Content-Type-Options` στα portal nginx configs (8175-8181).
- Reconfirm, όχι νέο: item #14 (self-custody read enumeration) συμπεριφέρεται όπως τεκμηριωμένο.

Bug βρέθηκε ΣΤΟ ΙΔΙΟ ΤΟ SCRIPT (όχι στο σύστημα) και διορθώθηκε πριν το τελικό run: λάθος
double-URL-encoding στο injection-payload helper έδειχνε ψευδή 400 αντί για το πραγματικό 404 — fix:
`curl -G --data-urlencode` σωστά, re-run επιβεβαίωσε το πραγματικό (ασφαλές) 404 behavior.

**Καμία διόρθωση δεν εφαρμόστηκε στο ίδιο το σύστημα** — ρητά «πρώτα report, μετά συζήτηση fixes» ανά
την οδηγία του χρήστη.

### Β. Γιατί το network-exposure finding περιμένει το production deployment (v3 mesh)
Ανακαλύφθηκε στο ίδιο πέρασμα ότι κάθε compose file ήδη χρησιμοποιεί parametrized `_PUBLISH` env vars
(`BACKEND_PUBLISH=8090:8090`, `DB_PUBLISH=5432:5432`, κ.ο.κ. `deploy/env/dev/*.env` +
`deploy/scripts/gen-env.sh`) — άρα το σωστό fix για το tax-screen/CouchDB/Postgres exposure είναι να
δεθούν αυτά σε `10.10.0.x` (overlay IP ανά org, από `deploy/infra/wg/nodes.conf`) αντί για bare
`port:port` (=0.0.0.0), μόλις υπάρξει `deploy/env/prod/`. Δεν υπάρχει ακόμα prod env profile. Το fix
περνάει από το networking layer που χτίζει η συνεργάτιδα (v3, `deploy/infra/wg/`), ΟΧΙ από αλλαγή στο
Go authn.go — σκόπιμα deferred μέχρι να κλειδώσει το mesh, βλ. πλήρη λίστα production/mesh tests στο
νέο item #17 παρακάτω.

Καμία αλλαγή δεν έγινε commit (working tree μόνο).

## ναι Update 2026-07-23 (ιθ' συνεδρία) — entitlement-allocation «118 δικαιώματα ανεξαρτήτως δήλωσης» bug: βρέθηκε, διορθώθηκε, live-verified

**Δεν είχε καταγραφεί ποτέ σε αυτό το αρχείο πριν** — το bug βρέθηκε αρχικά σε ξεχωριστή, εκτός-σειράς
συνεδρία (2026-07-19) που δεν ακολούθησε την α'/β'/γ'... αρίθμηση παραπάνω. Η αναφορά εδώ γίνεται τώρα,
αναδρομικά, μαζί με το οριστικό fix — για να μείνει το documentation συγχρονισμένο.

### Bug
`chaincodes/entitlement-chaincode/contracts/entitlement_allocation_contract.go:95`
(`ApproveNationalAllocation`) υπολόγιζε `baseCount := int(landVerif.EligibleHa)` — αγνοώντας πλήρως το
`req.TotalDeclaredHa`, παρότι το `req` ήταν ήδη φορτωμένο. Αποτέλεσμα: ο αριθμός δικαιωμάτων βασιζόταν
αποκλειστικά στα επίσημα ΛΠΙΣ εκτάρια, όχι σε αυτά που δήλωσε ο αγρότης — ένας αγρότης που δήλωνε π.χ. 1
από 3 αγροτεμάχια έπαιρνε δικαιώματα σαν να είχε δηλώσει και τα τρία.

### Ιστορικό — γιατί επανεμφανίστηκε
Fix γράφτηκε + live-verified 2026-07-19 σε εκτός-σειράς συνεδρία, αλλά ΔΕΝ έγινε ποτέ commit, μπήκε σε
`git stash` μαζί με deadline-gating δουλειά που είχε μπει στην άκρη «για τη Νατάσα» και ξεχάστηκε εκεί.
Επιβεβαιώθηκε ξανά ζωντανό στο HEAD 2026-07-23 (πρωί). Ο χρήστης ζήτησε ρητά να διορθωθεί **μόνο** αυτό,
χωρίς καμία άλλη μεταβολή στο σύστημα.

### Fix (2026-07-23, φρέσκια υλοποίηση στο working tree — ΟΧΙ `git stash pop`, ώστε να μη σύρει μέσα την
ξεπερασμένη deadline-gating διαφορά)
Ίδιος μηχανισμός με το ήδη υπάρχον `subsidy-chaincode` (Καν. (ΕΕ) 640/2014 άρ. 19, ασύμμετρη ποινή):
`eligibleHa = min(δηλωμένα, επίσημα)`, νέο directional `hectareDiffPct` (μόνο η υπερδήλωση τιμωρείται,
η υποδήλωση ποτέ), `applyPenaltyRules` κατά της ενεργής policy. Νέα audit πεδία στο `NationalAllocation`:
`DeclaredHa`, `OfficialHa`, `HectareDiffPct`, `PenaltyFraction`, `Excluded`. 4 αρχεία συνολικά:
`entitlement_allocation_contract.go`, `helpers.go`, `models/allocation.go`, +1 test-assertion διόρθωση
(`entitlement_allocation_contract_test.go`: `n != 5` → `n != 2` — η παλιά τιμή pin-άριζε το ίδιο το bug).

### Redeploy — μηδενικό on-chain αποτύπωμα
Rebuild Docker image + restart μόνο του `entitlement-cc` container σε 5 orgs (opekepe/aade/regional/
ministry/bank) — καμία install/approve/commit lifecycle ενέργεια, το CCaaS package ID εξαρτάται μόνο
από name/address/version, όχι το binary. `querycommitted` πριν/μετά: ίδιο sequence και στα 3 chaincodes.

### Επαλήθευση
- `tests/unit/chaincodes`: 77/87 πράσινα (10 αποτυχίες pre-existing στο policy-chaincode, επιβεβαιωμένο
  άσχετες με `git stash`/`stash pop` bisection ενάντια σε καθαρό `main`).
- `unit/backends` + `backends/internal/...` (10 πακέτα): 100% πράσινα.
- `unit/frontend` vitest: 240/247 (7 αποτυχίες pre-existing σε `EntitlementRequest.test.tsx`, ίδια
  bisection μέθοδος).
- **Live E2E** (πραγματική αλυσίδα ΑΑΔΕ→Περιφέρεια→ΟΠΕΚΕΠΕ-ΛΠΙΣ→Υπουργείο→έκδοση, όχι mock), δύο φρέσκοι
  test-αγρότες από το `.taxisnet-citizens` cohort:
  - ΑΦΜ 900000134: δήλωσε 25,00ha, επίσημα 25,00ha (ακριβές match) → 0% ποινή → **25 δικαιώματα**.
  - ΑΦΜ 900000785: δήλωσε 23,00ha, επίσημα 20,00ha (+15% υπερδήλωση) → 50% ποινή → **10 δικαιώματα**
    (όχι 20).

  Και τα δύο `ENT_ALLOC::*` docs στο CouchDB ταίριαξαν 1:1 με τον χειροκίνητο υπολογισμό σε κάθε πεδίο.
  Καμπάνια επανήλθε στην αρχική `CLOSED` κατάσταση μετά το test.

**Working tree only, όχι ακόμα commit** — περιμένει το OK του χρήστη μετά το δικό του UI test.

## ναι Update 2026-07-23 (κα' συνεδρία) — live E2E verification, 11 αντιπροσωπευτικά σενάρια ΕΑΕ (μετά το ιθ'/κ')

**Στόχος:** μετά το fix του ιθ' (penalty στο entitlement allocation) και την καταγραφή του κενού του κ'
(item 18, `policy.Eligibility` unenforced), ο χρήστης ρώτησε αν όλα τα σενάρια αγροτών έχουν πραγματικά
δοκιμαστεί end-to-end. Απάντηση πριν το test: όχι πλήρως. Έγινε live E2E πέρασμα πάνω στο πραγματικό
τρέχον stack (πραγματικά Fabric tx, πραγματικός backend orchestration, πραγματικό CouchDB — όχι mock)
για 11 σενάρια που καλύπτουν όλα τα κύρια μονοπάτια κώδικα και των δύο chaincodes.

### Α. Πρώτη απόπειρα απέτυχε — δικό μου λάθος στο test harness, ΟΧΙ bug συστήματος
Το πρώτο script έστελνε εικονικά `parcelId` (`GR_TEST_{afm}_001`). Το `backends/regional/main.go`
(`recordRegionalLandData`/`subsidyHandler`) περιορίζει την επαλήθευση γης αυστηρά σε parcelId που
ταιριάζουν ΑΚΡΙΒΩΣ με το ήδη σπαρμένο registry (`regional-db-1`, πίνακας `land_parcels`) — κανένα από τα
εικονικά δεν ταίριαξε, άρα validated area = 0 για όλους, σωστά. Αποτέλεσμα: 0 δικαιώματα, όλες οι
αιτήσεις `Excluded=true/FinalAmount=0`, ακόμα και σε σενάρια που έπρεπε ολοφάνερα να περάσουν.
Επιβεβαιώθηκε η αιτία μέσω `docker logs regional-backend-1` (ρητό WARN
`"none of the declared parcels ... exist in the registry"`), όχι με υπόθεση — αποκλείστηκε race
condition (έλεγχος `_rev`) και λάθος seed data (Postgres/AADE όλα σωστά) πριν καταλήξω στο harness bug.
Οι 11 αρχικοί ΑΦΜ (900000146/343/460/540/700/797/945/1040/1143/1284/1942) έμειναν με μόνιμη λανθασμένη
on-chain κατάσταση (0 entitlements) — δεν ξαναχρησιμοποιήθηκαν.

### Β. Διορθωμένο harness — πραγματικά parcelId από το registry, 11 φρέσκοι ΑΦΜ
Νέο script (`/tmp/.../scratchpad/drive-eae-scenarios.py`, ad-hoc, δεν είναι μόνιμο test asset)
χρησιμοποίησε πραγματικά parcelId+εκτάρια από το `regional-db-1` (και τις δύο όψεις ENTITLEMENT/SUBSIDY)
για 11 νέους ΑΦΜ από το `.showcase-scenarios` pool. Πλήρης ροή ανά αγρότη: seed farmer → campaign
open/close → entitlement request (πραγματικά parcels) → poll `ENT_SUMMARY` → subsidy application
(πραγματικά parcels, σεναριακά declaredHa) → poll `ELIGIBILITY::{applicationId}`.

### Γ. Αποτέλεσμα — 11/11 σενάρια ταίριαξαν ΑΚΡΙΒΩΣ με τον χειροκίνητο υπολογισμό από τον κώδικα

| Σενάριο | ΑΦΜ | Δικαιώματα (count/€) | EligibleHa | Diff% | Excluded | Ποσό επιδότησης |
|---|---|---|---|---|---|---|
| NORMAL_MEDIUM | 900000158 | 32 / 6.720 | 32 | 0% | Όχι | 6.720 |
| YOUNG_UNDER_CAP | 900000355 | 13 / 2.730 | 11,36 | 0% | Όχι | 2.982 (bonus) |
| YOUNG_OVER_CAP | 900000484 | 137 / 28.770 | 110,71 | 0% | Όχι | 27.974,10 (bonus capped 90ha) |
| TAX_NONCOMPLIANT | 900000552 | καμία (ορθό) | 0 | — | Ναι | 0 |
| PENALTY_CLEAN | 900000712 | 25 / 5.250 | 25 | ≈1,01% | Όχι | 5.250 (κάτω 3% threshold) |
| PENALTY_50 | 900000804 | 28 / 5.880 | 28 | 6,0% | Όχι | 2.940 (ακριβώς 50%) |
| PENALTY_100 | 900000957 | 26 / 5.460 | 26 | ≈25,01% | Όχι (100% ποινή) | 0 |
| EXCLUDED_DIFF | 900001051 | 26 / 5.460 | 26 | ≈59,02% | Ναι | 0 |
| ESCALATION_CLEAR | 900001155 | 482 / 101.220 | 482 | 0% | Όχι | 101.220 |
| ESCALATION_ENT_CAP | 900001296 | 500 (capped) / 105.000 | 500 | 0% | Όχι | 105.000 |
| MULTI_COMBO | 900001954 | 28 / 5.880 | 28 | 0% | Όχι | 5.880 (4 καθεστώτα) |

Καλύφθηκαν: κλιμακωτές ποινές (0%→50%→100%→αποκλεισμός στο ~59%), ο διπλός ανεξάρτητος μηχανισμός
25% bonus νέου γεωργού (entitlement-count bonus χωρίς cap + subsidy young-farmer supplement με cap
90ha — και τα δύο σωστά, δεν είναι το ίδιο πράγμα), το ανώτατο όριο 500 δικαιωμάτων/αγρότη
(`maxEntitlementsPerFarmer`), αποκλεισμός λόγω φορολογικής μη συμμόρφωσης, συνδυασμός 4 καθεστώτων.

### Δ. Τι ΔΕΝ καλύφθηκε (τίμια)
- Επαληθεύει chaincode + backend ενορχήστρωση + ledger, ΔΕΝ επαληθεύει το literal DOM rendering του
  UI (καμία Playwright κάλυψη δεν υπήρχε ακόμα για τις φόρμες «Αίτηση δικαιωμάτων»/ΕΑΕ — βλ. αμέσως
  παρακάτω, κλείνεται στην ίδια συνεδρία).
- Δεν ελέγχθηκε αν τα δύο escalation σενάρια έφτασαν σε payment-order — αναμενόμενο να ΟΧΙ, αφού
  `OPEKEPE_AUTO_APPROVE_ESCALATED` είναι off by default (χρειάζεται χειροκίνητη έγκριση Υπουργείου).
  Δεν είναι bug.
- Το κενό `policy.Eligibility` (item 18) ΔΕΝ διορθώθηκε — ρητή επιλογή χρήστη, μόνο καταγραφή.
- Σύνολο 22 ΑΦΜ άγγιξαν το dev σήμερα (11 poisoned από την αποτυχημένη 1η απόπειρα + 11 φρέσκοι στην
  επιτυχημένη 2η) — καμία επίδραση σε production data, αμιγώς dev/CouchDB.

## ναι Update 2026-07-23 (κβ' συνεδρία) — Playwright specs ΟΛΟΚΛΗΡΩΘΗΚΑΝ + audit παράλληλης συνεδρίας + regression βρέθηκε/διορθώθηκε + commit στο main

Ο χρήστης είχε ανοιχτή δεύτερη, ανεξάρτητη συνεδρία την ίδια μέρα. Ζητήθηκε: έλεγχος όλης της
σημερινής δουλειάς (και οι δύο συνεδρίες), επιβεβαίωση ότι η άλλη συνεδρία ολοκλήρωσε σωστά, πλήρης
ενημέρωση memory.md/BUGS.md, και commit+push στο main.

### Α. Playwright specs (entitlement-request/subsidy-application) — ΟΛΟΚΛΗΡΩΘΗΚΑΝ
Δύο νέα specs, `tests/e2e/specs/farmer/entitlement-request.spec.ts` και
`tests/e2e/specs/farmer/subsidy-application.spec.ts`, με shared helper
`tests/e2e/specs/support/selfCustody.ts` (πραγματικό P-256 wallet mock, πραγματικό Taxisnet OAuth,
πραγματικό Mailpit-polled enrollment secret, πραγματικά campaign-admin API calls). Οδηγούν το literal
UI (ποτέ `page.goto` μετά το wallet-mock install) μέσα από register→approve→enroll→submit→
force-close→issuance-poll, με πραγματικό offline-signed transaction στο τέλος. Περνάνε επαναλήψιμα σε
απομόνωση, επαληθευμένα ανεξάρτητα μέσω API/CouchDB (όχι μόνο το πράσινο Playwright tick).

**Idempotency pattern** (σημαντικό για κάθε μελλοντικό E2E spec που φτάνει σε issuance/submission): το
Fabric ledger state δεν μηδενίζεται όπως το off-chain `registration_requests` Postgres row. Μόλις ένα
spec εκδώσει δικαιώματα ή υποβάλει ΕΑΕ για έναν ΑΦΜ, ένα rerun θα χτυπήσει πραγματικά UI gates («Έχετε
ήδη δικαιώματα ενίσχυσης», «το αγροτεμάχιο έχει ήδη δηλωθεί φέτος») αντί το φρέσκο-αγρότη μονοπάτι — και
τα δύο specs τώρα κάνουν pre-check μέσω `GET /api/farmer/entitlements`/`GET
/api/farmer/my-applications` και προσπερνούν το UI-submission block αν η κατάσταση υπάρχει ήδη,
πέφτοντας σε ανεξάρτητη επαλήθευση του υπάρχοντος on-chain δεδομένου. Το `/api/farmer/my-applications`
επιστρέφει rich-query `{key,value}` envelopes — χρειάζεται unwrap `.value` πριν την ανάγνωση πεδίων
(mirroring το ήδη υπάρχον `mapApplication` unwrap pattern).

Test AFMs με πλέον μόνιμο on-chain state: 287278327 (19 ενεργά δικαιώματα, 19.46ha, zero-penalty),
403852528 (14 ενεργά δικαιώματα 14.63ha + υποβεβλημένη+πληρωμένη ΕΑΕ 2026, eligibleAmount 2940). Καμία
αλλαγή production κώδικα — μόνο τα test αρχεία. Δεν πρέπει να τρέξουν τα δύο specs στο ίδιο Playwright
invocation (shared singleton campaign, `KAP_PERIOD` hardcoded) — πάντα `npx playwright test <file>` ένα
τη φορά.

### Β. Audit της παράλληλης συνεδρίας — 2 καθαρές αλλαγές + 1 regression βρέθηκε/διορθώθηκε

**Καθαρές, σωστές αλλαγές (καμία επέμβαση χρειάστηκε):**
- **Αφαίρεση MOCK_MODE/mockData.ts από 6 org-staff portals** (`admin.ts`+`farmer.ts` σε aade/bank/
  ministry/observer/opekepe/regional-portal) — αφαιρέθηκαν οι `if (MOCK_MODE) return MOCK_XXX` κλάδοι +
  διαγράφηκε το `mockData.ts` (407 γραμμές/portal). Επαληθεύτηκε με `grep -rl mockData frontends/*/src`
  ότι δεν έμεινε κανένα import πουθενά.
- **Realism βελτιώσεις στους seed generators** (`deploy/scripts/gen-citizens.sh`,
  `deploy/scripts/gen-external.sh`): πραγματικές προσωπικές email domains (gmail.com/yahoo.gr/
  hotmail.com/outlook.com/in.gr/otenet.gr) αντί για fake `@citizen.gov.gr`, πραγματικός αλγόριθμος
  ISO 7064 MOD-97-10 IBAN check-digit (bash, digit-by-digit ώστε να αποφευχθεί bignum), realistic bank
  reference format αντί για placeholder `PROV-{AFM}`, ποικιλία AMKA ημέρας/μήνα/επιθέματος +
  εισοδήματος (κλιμακούμενο με τα εκτάρια) + ΔΟΥ + ασφαλιστικής κλάσης ανά showcase-αγρότη (πριν ήταν
  fixed values για όλους τους 200 showcase αγρότες) — όλα decorative πεδία, ποτέ δεν διαβάζονται από
  chaincode business logic (επιβεβαιωμένο με grep). Και τα δύο script περάσαν `bash -n` syntax check.

**Regression βρέθηκε+διορθώθηκε:** στο `frontends/opekepe-portal/src/api/farmer.ts`, μαζί με τη σωστή
αφαίρεση του MOCK_MODE, αφαιρέθηκε ΚΑΤΑ ΛΑΘΟΣ και το adapter mapping (import
`mapFarmer`/`mapApplication`/`mapApplications`/`mapEntitlements`/`mapHistory` από `./adapters`) — όλα τα
query hooks (`useFarmer`/`useApplications`/`useEntitlements`/`useApplicationDetail`/
`useApplicationHistory`) επέστρεφαν raw, unmapped ledger JSON αντί για τα mapped portal shapes. Θα
προκαλούσε πραγματικό crash σε κάθε προβολή `FarmerDetail.tsx` (γραμμή 135:
`` farmer.iban.slice(0, 8) `` — το ledger farmer object δεν έχει πεδίο `iban`).

**Σημαντική διευκρίνιση από αρχική εσφαλμένη υπόθεση:** αρχικά φάνηκε ότι το ίδιο θα ίσχυε και στα
άλλα 5 org-staff portals, αλλά επαληθεύτηκε (μέσω `ls src/api/` + `git log --all --diff-filter=A`) ότι
τα aade/bank/ministry/observer/regional-portal **δεν είχαν ΠΟΤΕ** `adapters.ts`/mapper functions — ούτε
πριν τη σημερινή αλλαγή. Το `return data` raw ήταν ήδη η προϋπάρχουσα συμπεριφορά τους σε ολόκληρο το
git history, όχι κάτι που έσπασε σήμερα. Το `adapters.ts` αρχείο (με `mapFarmer`/`mapApplications`/
`mapPaymentOrders`/`toLedgerStatus` κλπ) υπήρχε πάντα ΜΟΝΟ στο opekepe-portal. Επιβεβαιώθηκε πριν
αποδοθεί οπουδήποτε ρίσκο, μέσω `git diff` σύγκρισης του κάθε αρχείου ξεχωριστά ενάντια στο `git show
HEAD:...`.

**Fix:** επαναφέρθηκε το adapter import + τα 5 mapper calls στο `opekepe-portal/farmer.ts`. Επαλήθευση:
`diff` ενάντια στο `git show HEAD:frontends/opekepe-portal/src/api/farmer.ts` επιβεβαίωσε ότι η μόνη
υπόλοιπη διαφορά είναι το σωστά-αφαιρεμένο MOCK_MODE/mockData block. Και τα 7 touched frontends
(aade/bank/ministry/observer/opekepe/regional-portal + farmer-portal) πέρασαν `npx tsc --noEmit -p .`
καθαρά μετά το fix — μηδέν type errors.

`docs/Architecture_Diagrams/` (untracked directory) αναγνωρίστηκε ως WIP διαγραμμάτων της συνεργάτιδας
(ίδιο πρότυπο με τα προηγούμενα commits «diagrams» της, `docs/Diagrams/*.jpg` ήδη committed) — **δεν
αγγίχτηκε, δεν μπήκε στο commit.**

### Γ. Commit + push στο main
Sequence: `git add` με ρητά ονόματα αρχείων (ποτέ `-A`/`.`), νέο commit (όχι amend), καμία `--no-verify`,
καμία force-push. Πλήρες μήνυμα commit + τελικό SHA στο `git log`.



1. **regional happy-path E2E κάνει skip** — το seed **δεν δημιουργεί καθόλου entitlement requests**
   (διόρθωση της παλιάς εσφαλμένης σημείωσης «όλα COMPLETED», seed-all.sh κάνει μόνο policy+AADE
   citizens+registries, τα entitlement requests τα υποβάλλει σκόπιμα ο ίδιος ο αγρότης — self-custody
   design). Το E2E skip πυροδοτείται στο ΠΡΩΤΟ check («no entitlement requests»), όχι στο actionable
   check. Δεν είναι bug — συνειδητή απόφαση να ΜΗΝ αλλάξει το seed/test προς το παρόν.
2. **Ρητά εκτός scope (τίμια):** load testing, πραγματικό pentest (έγινε μόνο SAST/gosec), chaos/failure
   testing. Coverage chaincode 77.3%. **«Μηδέν bugs» ΔΕΝ δηλώνεται** — βρέθηκαν 3 bugs *μετά* το πρώτο
   «όλα πράσινα», ένα εξ αυτών (farmerName) fixed σε επόμενο πέρασμα.
11. ~~**[ΕΚΚΡΕΜΕΙ, ζ' συνεδρία 2026-07-18] Wallet recovery — δεν υπάρχει live browser E2E ακόμα.**~~
    **ΚΛΕΙΣΤΟ 2026-07-20 (ιε' συνεδρία)** — ο χρήστης δοκίμασε ο ίδιος το πλήρες user journey από
    πραγματικό browser με την πραγματική επέκταση και επιβεβαίωσε ρητά ότι δουλεύει σωστά. Χειροκίνητη
    επιβεβαίωση, όχι automated E2E. Βλ. update section παραπάνω.
12. ~~**[ΕΚΚΡΕΜΕΙ, η' συνεδρία 2026-07-18] Encrypted-at-rest private key — δεν υπάρχει live browser
    verification ακόμα.**~~ **SUPERSEDED 2026-07-20 (ιδ' συνεδρία)** — το παλιό two-tier
    PIN+passphrase UI που περιέγραφε (needs-passphrase screen ξεχωριστό) δεν υπάρχει πια στον κώδικα
    (ενιαίο `SET_PASSWORD`/`UNLOCK` σήμερα). Η ουσία (ζωντανή browser επιβεβαίωση encrypted-at-rest
    key σε setup/unlock/lock/restart/export-import) καλύπτεται τώρα από το live-verified
    `lock-flow.e2e.ts` (15/15, βλ. update section παραπάνω).
13. ~~**[MINOR, θ' συνεδρία 2026-07-19] Enroll proxy: 502 αντί 401 σε λάθος CA secret.**~~
    **ΚΛΕΙΣΤΟ 2026-07-19 (ια' συνεδρία)** — decode σε `Result json.RawMessage` + έλεγχος `success` πριν
    το unmarshal σε `{Cert string}`, live-verified 502→401. Βλ. update section παραπάνω.
14. **[RESIDUAL RISK, θ' συνεδρία 2026-07-19 — επιβεβαιώθηκε ια' συνεδρία 2026-07-19] Unauthenticated
    read enumeration στο self-custody surface.**
    Οι tokenless `/api/farmer/profile|entitlements|my-applications` επιστρέφουν `fullName`, `birthYear`,
    σύνολα δικαιωμάτων για ΟΠΟΙΟΔΗΠΟΤΕ ΑΦΜ χωρίς auth (εγγενές: ο self-custody αγρότης δεν έχει Keycloak
    token). **Κανένα PDC private data δεν διαρρέει** (tax/land/IBAN μένουν στα private collections —
    επαληθευμένο live). Residual GDPR-style exposure: enumeration ονόματος/έτους γέννησης/συνόλων.
    Mitigation options εξετάστηκαν ξανά ια' συνεδρία (signature-gated reads / rate-limiting / μη-δημόσιο
    backend port) — και οι 3 έχουν μη-προφανές ρίσκο σε αυτή την τοπολογία (βλ. update section
    παραπάνω για ανάλυση). **Ρητά επιβεβαιωμένο συνειδητό trade-off από τον χρήστη, όχι bug.**
15. ~~**[ΝΕΟ, ι' συνεδρία 2026-07-19] Wallet browser-e2e δεν είναι wired σε κανένα test target.**~~
    **ΚΛΕΙΣΤΟ 2026-07-20 (ιδ' συνεδρία)** — `test:e2e:wallet:sign` npm script προστέθηκε (μαζί με
    `test:e2e:wallet:lock`/`test:e2e:wallet` combined) + νέο `make test-e2e-wallet` target. Και τα δύο
    live-verified: `lock-flow.e2e.ts` 15/15, `sign-flow.e2e.ts` 8/8. Βλ. update section παραπάνω.
16. **[RESIDUAL RISK, ιζ' συνεδρία 2026-07-20, ρητά επιβεβαιωμένο και όχι κενό]** `opekepe-hlf-backend-opekepe`
    image: 21 Debian 12.15 OS-package CVEs χωρίς διαθέσιμο patch (`apt-get upgrade -s` simulation =
    μηδέν upgrades) + 1 HIGH `stdlib CVE-2026-39822` μέσα στο vendored fabric-ca-client binary (upstream
    Hyperledger fabric-ca:1.5.21 ένα Go patch release πίσω). Ίδια κατηγορία ρίσκου με το #10/#14 —
    no-action-available σήμερα, εκτός αν χτιστεί fabric-ca-client από source. Βλ. update section παραπάνω.
17. **[DEFERRED, ιη' συνεδρία 2026-07-21 — περιμένει την ολοκλήρωση του v3 `deploy/infra/wg/` mesh]**
    Production/multi-host δίκτυο tests — ΚΑΝΕΝΑ από αυτά δεν καλύπτεται από το σημερινό test suite, γιατί
    ΟΛΑ τα υπάρχοντα suites (unit/integration/e2e/smoke/security/pentest) τρέχουν πάνω σε ΕΝΑ μηχάνημα με
    Docker bridge network — το v3 mesh (πραγματικά ξεχωριστά σπίτια, roaming IPv6, WireGuard) είναι
    εντελώς νέο, μη-δοκιμασμένο layer. Λίστα (do this ΜΟΛΙΣ ολοκληρωθεί το `deploy/infra/wg/`, δηλ. μόλις
    υπάρξει το αντίστοιχο του `gen-mesh.sh` για IPv6 και το mesh είναι end-to-end λειτουργικό):
    1. **Mesh connectivity test** — tunnel ανάμεσα σε ≥2 πραγματικά/προσομοιωμένα ξεχωριστά hosts (π.χ. 2
       VMs σε δικά τους network namespaces), ping πάνω από overlay `10.10.0.x`, Fabric FQDN resolution.
    2. **IPv6 roaming / prefix-rotation resilience** — η ίδια η ουσία του v3 design. Ζόρισε αλλαγή
       IPv6 `/64` prefix (ή router restart) και μέτρα πόσο χρόνο παίρνει να ξαναβρεθεί ο κόμβος (ο
       netprep systemd timer ξαναγράφει κάθε 5' — αυτό το παράθυρο είναι σήμερα ανεξερεύνητο).
    3. **Fabric πάνω από πραγματικό WAN** — SmartBFT consensus/gossip/endorsement με πραγματική
       latency/jitter/πιθανό packet loss (όχι localhost 0ms) + έλεγχος MTU fragmentation (WireGuard
       μειώνει effective MTU σε ~1420, τα gRPC/gossip payloads του Fabric πρέπει να αντέξουν).
    4. **Soak test για το wifi-power-save/no-sleep fix** — το v3 setup-node.sh προσθέτει ρητά τη
       διόρθωση για το Orderer Consensus Stall Incident (2026-07-17, βλ. `../memory.md`) — WiFi power
       management σκότωνε το BFT.
       Χρειάζεται πολυήμερο soak test στα πραγματικά μηχανήματα για να επιβεβαιωθεί ότι δουλεύει.
    5. **Host-level firewall / network segmentation audit** — άμεση επέκταση του §Β στο update section
       ιη': `BACKEND_PUBLISH`/`DB_PUBLISH` δένουν σήμερα σε `0.0.0.0`, σε πραγματικό laptop πάνω σε home
       WiFi (με άλλες συσκευές γύρω) αυτό σημαίνει έκθεση στο τοπικό δίκτυο του σπιτιού. Χρειάζεται
       δέσιμο στο `10.10.0.x` (overlay-only) ή ufw rules ανά μηχάνημα + ρητό τεστ επιβεβαίωσης.
    6. **Segmentation farmer-portal (Oracle, δημόσιο internet) ↔ εσωτερικό mesh** — το `nodes.conf` λέει
       ρητά «ORACLE... ΟΧΙ org-traffic» αλλά είναι μόνο σχόλιο σήμερα, όχι επιβεβαιωμένος κανόνας. Τεστ:
       από το δημόσιο Oracle IP δεν πρέπει να φτάνεις backends άλλων orgs μέσω του mesh.
    7. **Cross-distro validation** — το `setup-node.sh` ισχυρίζεται "Debian/Ubuntu/Mint/Arch agnostic"
       αλλά δεν έχει δοκιμαστεί στα πραγματικά 5-6 μηχανήματα με τις πραγματικές τους διανομές/init.
    8. **Failure/partition & self-healing** — reboot/σύντομη απώλεια σύνδεσης ενός κόμβου, επιβεβαίωση
       ότι το SmartBFT n/f της παραγωγικής τοπολογίας πραγματικά αντέχει, όχι μόνο θεωρητικά.
    9. **DNS/FQDN provisioning** — το `topology.conf` βασίζεται σε FQDN disambiguation, χρειάζεται να
       υπάρχει/δοκιμαστεί το βήμα που γεμίζει `/etc/hosts` (ή εσωτερικό DNS) σε κάθε node με τα σωστά
       FQDN→`10.10.0.x` mappings — δεν έχει βρεθεί ακόμα τέτοιο script στον κώδικα.
    Τα #5/#6 είναι φυσική επέκταση του `tests/security/pentest.sh` μόλις υπάρξει πραγματικό mesh IP να
    δοκιμαστεί πάνω του. Τα υπόλοιπα είναι νέο είδος test (infra/mesh, όχι application) — πιθανός νέος
    φάκελος `tests/infra/` όταν έρθει η ώρα.
18. **[ΝΕΟ, κ' συνεδρία 2026-07-23] `policy.Eligibility` όρια + `debtAmount` δεν επιβάλλονται (πλήρως)
    στο chaincode — μερικά πεδία του `cap-2026-v1.json` είναι decorative.**
    Επιβεβαιώθηκε με άμεση ανάγνωση κώδικα (`eligibility_contract.go`, `policy_contract.go`,
    `farmer_contract.go`) + grep σε όλο το repo — όχι μόνο σε ένα αρχείο:
    - `Eligibility.MinHectares` / `MaxHectares` — **εντελώς unenforced**. Επικυρώνονται δομικά μόνο κατά
      τη δημιουργία policy (non-negative, max>min), αλλά ποτέ δεν διαβάζονται στο `AssessEligibility`.
      Μια αίτηση 0.01ha ή 2000ha περνάει κανονικά αν tax/land validation είναι compliant.
    - `Eligibility.ExclusionCriteria` — **εντελώς dead**. Δεν διαβάζεται πουθενά, ούτε καν στο δικό του
      policy-creation validation, απλά αποθηκεύεται ως αδιαφανές `[]string`.
    - `TaxValidationPrivate.DebtAmount` (PDC) — **εντελώς unenforced**. Αποθηκεύεται αλλά ποτέ δεν
      διαβάζεται για απόφαση, μόνο το boolean `TaxValidation.Status`/`taxCompliant` μπλοκάρει.
    - `Eligibility.AllowedFarmerCategories` — **στην πράξη moot, όχι επικίνδυνο κενό**: το
      `farmer_contract.go:validateFarmer` περιορίζει ήδη ρητά την κατηγορία σε ακριβώς
      `{PROFESSIONAL, YOUNG}` κατά την εγγραφή του αγρότη (πριν καν φτάσει σε οποιαδήποτε αίτηση) — δεν
      μπορεί σήμερα να υπάρξει άλλη τιμή στο σύστημα, άρα το policy-level allowlist δεν έχει πρακτικά
      τίποτα να απορρίψει.
    - `Eligibility.MinAge` — **enforced, αλλά ΟΧΙ από την policy τιμή**: το `validateFarmer` απορρίπτει
      ήδη εγγραφή αγρότη με `birthYear > currentYear-18` — ένα **hardcoded 18**, ανεξάρτητο από
      `policy.Eligibility.MinAge`. Αν μια μελλοντική policy version άλλαζε το `minAge` σε π.χ. 21, ο
      πραγματικός έλεγχος θα συνέχιζε σιωπηλά να επιτρέπει 18χρονους.
    Πρακτικό ρίσκο περιορίζεται ουσιαστικά στα `MinHectares`/`MaxHectares`/`ExclusionCriteria`/
    `debtAmount` (τα δύο πρώτα ίσως το πιο ορατό: καμία πάνω/κάτω ορίου ελέγχου έκτασης σήμερα).
    Εκτιμάται ως ημιτελής υλοποίηση (validate-without-enforce στο policy-creation side), όχι σκόπιμος
    σχεδιασμός, δεδομένης της αυστηρότητας του input-side validation στο `policy_contract.go`.
    **Ο χρήστης επέλεξε ρητά (via AskUserQuestion) να καταγραφεί το κενό τώρα, ΟΧΙ να διορθωθεί** — καμία
    αλλαγή κώδικα/λογικής δεν έγινε. Fix (αν/όταν ζητηθεί): προσθήκη ελέγχων hectares/exclusionCriteria/
    debtAmount στο `AssessEligibility` πριν το `buildSchemeAmounts`, mirroring το ήδη υπάρχον πρότυπο
    του `TaxValidation.Status` gate, MinAge θα χρειαζόταν είτε να διαβάζει `policy.Eligibility.MinAge`
    στο `farmer_contract.go` αντί για hardcoded 18, είτε επαναληπτικό re-check σε eligibility-time.

---

## ναι Update 2026-07-24 (κγ' συνεδρία) — full RUNBOOK bring-up από wiped state + campaign open/close live-timed verification + edit-request confirmation + real-time sync architecture finding

Ο χρήστης βρήκε ένα παλιό Mailpit screenshot με stale seed-data formats (`PROV-{AFM}` bank ref) και
ζήτησε πλήρες ground-up bring-up του stack από μηδενική κατάσταση για να επιβεβαιωθεί ότι ο νέος
seed κώδικας (realism improvements, βλ. κβ' συνεδρία §Β) είναι αυτός που πραγματικά τρέχει. Μετά,
δύο ρητά, στοχευμένα ερωτήματα: (Α) δούλεψαν σωστά τα κουμπιά Άνοιγμα/Κλείσιμο περιόδου που ο
χρήστης δοκίμασε χειροκίνητα («σιγουρέψου εσύ, με ακρίβεια, όχι αντιστροφή»), (Β) υπάρχει ήδη
λογική επεξεργασίας/προσθήκης αγροτεμαχίων σε ήδη-υποβεβλημένη αίτηση δικαιωμάτων, όσο η προθεσμία
είναι ανοιχτή («μην το φτιάξεις ακόμα, απλά έλεγξε»).

### Α. Full RUNBOOK bring-up από wiped state — καμία αναντιστοιχία βρέθηκε
`network.sh up` → `run-stack.sh backend` → `run-stack.sh frontend` → `seed-all.sh` (4η φάση, default
100). Επαληθεύτηκε ρητά σε κάθε φάση (containers Up, block height 18 ίδιο σε όλα τα 6 peers,
`/health` 200 σε όλα τα backends) πριν προχωρήσει στην επόμενη. Spot-check στο ΑΚΡΙΒΩΣ τον ΑΦΜ του
αρχικού screenshot (`900000005`): bank reference `ETHN0900000005` (όχι πια `PROV-900000005`),
IBAN με σωστό ISO 7064 checksum, διαφορετική ΔΟΥ/εισόδημα ανά αγρότη — επιβεβαιώνεται ότι ο νέος
realism-κώδικας της κβ' συνεδρίας είναι live στο dev. Καμία αναντιστοιχία, κανένα bug. Παράγωγο:
φρέσκος πίνακας 24 showcase-σεναρίων (AFM/κωδικός/όνομα/κατηγορία/ha/tax-status/schemes) από το νέο
`.showcase-scenarios`, δόθηκε στον χρήστη.

**Λειτουργικό pitfall (δικό μου, διορθώθηκε, δεν αφορά τον χρήστη):** `nohup cmd &` μέσα σε
`Bash run_in_background: true` ανέφερε ψευδές "completed" σχεδόν ακαριαία, γιατί το tracked shell
έκλεινε αμέσως μετά το backgrounding ενώ η πραγματική διεργασία συνέχιζε detached. Fix:
`setsid nohup … & disown` για πλήρες detachment + ξεχωριστό `pgrep`-based polling loop για το
πραγματικό τέλος. Καθαρά infra/tooling, όχι κάτι που άγγιξε production κώδικα.

### Β. Επεξεργασία αίτησης δικαιωμάτων (ερώτημα Β) — επιβεβαιώθηκε ότι υπάρχει ήδη, ΔΕΝ φτιάχτηκε τίποτα
Πλήρες read-only διάβασμα chaincode→backend→frontend, καμία γραμμή δεν άλλαξε (ρητή απαίτηση χρήστη):
- **Chaincode** (`entitlement_request_contract.go:147-228`, `UpdateEntitlementRequest`) — ήδη
  υπάρχει, αντικαθιστά ολόκληρη τη λίστα `DeclaredParcels`, ίδιο MSP/afm-binding με το Submit, μόνο
  όσο `Status == RequestSubmitted` ΚΑΙ το campaign window είναι ανοιχτό (`requireOpenCampaign`).
- **Backend** (`backends/opekepe/farmer_gateway.go`) — `UpdateEntitlementRequest` ήδη wired στο
  offline-signing dance (prepare/endorse/submit), 3 endpoints.
- **Frontend** (`frontends/farmer-portal/src/pages/Entitlements.tsx:190-193`) — ορατό κουμπί
  **«Επεξεργασία αίτησης»** (μολύβι icon) εμφανίζεται ακριβώς όταν `editable = hasRequest &&
  windowOpen`, πηγαίνει στο `/entitlements/request`, όπου το `EntitlementRequest.tsx` μπαίνει σε
  edit-mode (`isEditing`), προγεμίζει τα υπάρχοντα αγροτεμάχια, δείχνει κουμπί «Προσθήκη» για νέο
  τεμάχιο, «Αφαίρεση» ανά τεμάχιο, και καλεί το `UpdateEntitlementRequest` mutation στο submit.
  Επιβεβαιωμένο ΚΑΙ ότι εξαφανίζεται σωστά (state «η αίτηση εξετάζεται», όχι edit UI) όταν κλείσει
  η προθεσμία ενώ υπάρχει pending αίτηση.
**Συμπέρασμα: η λογική που περιέγραψε ο χρήστης υπάρχει ήδη πλήρη και σωστά gated και στα δύο άκρα.
Καμία υλοποίηση δεν χρειάστηκε ή έγινε.**

### Γ. Campaign open/close κουμπιά (ερώτημα Α) — live-timed browser test, 4/4 σωστά, καμία αντιστροφή
Playwright script (προσωρινό, git-untracked, διαγράφηκε μετά τη χρήση — `tests/campaign_timing.mjs`,
γράφτηκε μόνο επειδή εκεί υπάρχουν ήδη τα `@playwright/test` node_modules, καμία επιρροή σε production
κώδικα): login ως ΟΠΕΚΕΠΕ admin (`m.papadaki`/`opekepe2026`), `:8175/admin/campaigns`, πάτημα των ήδη
υπαρχόντων κουμπιών Άνοιγμα/Κλείσιμο και για τα δύο παράθυρα (Αίτηση Δικαιωμάτων ΚΑΠ 2023-2027, ΕΑΕ
2026), polling κάθε 50ms στο badge ΑΝΟΙΧΤΗ/ΚΛΕΙΣΤΗ για μέτρηση ακριβούς χρόνου μετάβασης:

| Ενέργεια | Πριν | Μετά | Χρόνος |
|---|---|---|---|
| Δικαιωμάτων: Άνοιγμα | ΚΛΕΙΣΤΗ | ΑΝΟΙΧΤΗ | 142ms |
| Δικαιωμάτων: Κλείσιμο | ΑΝΟΙΧΤΗ | ΚΛΕΙΣΤΗ | 148ms |
| ΕΑΕ: Κλείσιμο | ΑΝΟΙΧΤΗ | ΚΛΕΙΣΤΗ | 89ms |
| ΕΑΕ: Άνοιγμα | ΚΛΕΙΣΤΗ | ΑΝΟΙΧΤΗ | 146ms |

Καμία αντιστροφή, καμία καθυστέρηση πέρα τα ~150ms του mutation+refetch round-trip. Επιπλέον
cross-check **απευθείας πάνω στο raw chaincode state** (`GET /api/farmer/entitlement-campaign`,
`/subsidy-campaign` — bypass οποιουδήποτε UI/React-Query cache): το τελικό state που επέστρεψε το
ledger ταίριαξε 1:1 με ό,τι έδειχνε η οθόνη (`entitlement=CLOSED`, `subsidy=OPEN`). Η αιτία που
δουλεύει σωστά: η ένδειξη ΑΝΟΙΧΤΗ/ΚΛΕΙΣΤΗ είναι πάντα server-derived (`campaign?.status`), όχι local
UI state — μετά το `invalidateQueries` στο `onSuccess` του κάθε mutation δεν υπάρχει περιθώριο
ασυνέπειας. **Καμία αλλαγή κώδικα.** Net effect στο live campaign state: ένας πλήρης κύκλος
open+close δοκιμάστηκε και στα δύο παράθυρα (η κατάσταση μετά είναι ίδια με πριν το test).

### Δ. Real-time cross-portal sync — αρχιτεκτονικό εύρημα, ΟΧΙ bug, νέο item #19 παρακάτω
Ο χρήστης ζήτησε επιβεβαίωση ότι «όποιο κουμπί σε όποιο dashboard πατηθεί, όλα ενημερώνονται
δυναμικά/συγχρονισμένα σε πραγματικό χρόνο ακαριαία». Code-level εύρημα (grep σε όλο το repo): **δεν
υπάρχει πουθενά WebSocket/SSE/socket.io** — ο συγχρονισμός είναι 100% React Query polling/refetch.
Λεπτομέρειες → item #19 αμέσως παρακάτω.

19. ~~**[ΝΕΟ, κγ' συνεδρία 2026-07-24] Cross-portal/cross-tab sync είναι polling-based, ΟΧΙ push/
    real-time — δεν υπάρχει WebSocket/SSE/socket.io πουθενά στο repo.**~~
    **ΚΛΕΙΣΤΟ 2026-07-25 (κστ' συνεδρία)** — πραγματικό push μηχανισμός (Server-Sent Events) υλοποιήθηκε
    και live-verified στα 6 staff portals, λεπτομέρειες → update section παρακάτω.
    Επιβεβαιώθηκε με repo-wide grep (μηδέν matches) + ανάγνωση κάθε `main.tsx`/`api/*.ts` και στα 7
    frontends. Global `QueryClient` defaults ίδια παντού: `staleTime: 30_000, retry: 1` (χωρίς ρητό
    `refetchOnWindowFocus` override, άρα ισχύει το default `true` του React Query v5 — refocus κάνει
    refetch). Per-query polling υπάρχει αλλά είναι ΑΡΑΙΟ και ασύμμετρο:
    - `observer-portal/src/api/admin.ts` — `refetchInterval: 5000` σε 1 query.
    - `farmer-portal/src/api/farmer.ts` — `LIVE_POLL_INTERVAL_MS = 5000`, αλλά μόνο ΟΣΟ ένα request
      είναι "pending" (σταματά μόλις resolved/issued) — καλή στόχευση, όχι global.
    - `opekepe-portal/src/api/admin.ts` — `refetchInterval: 30_000` ΜΟΝΟ στο
      `useRegistrationRequests`. Τα υπόλοιπα (`useAdminOverview`/`useAllApplications`/
      `useEscalations`/`usePaymentOrders`/`useEntitlementRequests`) **καθόλου polling interval** —
      refresh μόνο σε mount/window-refocus/same-tab `invalidateQueries` μετά από δικό τους mutation.
    - `aade-portal/src/api/admin.ts` — ίδιο μοτίβο, κανένα admin-dashboard query δεν έχει
      `refetchInterval`.
    Κάθε mutation hook (approve/reject/execute-payment/verify-tax/…) κάνει σωστά
    `qc.invalidateQueries()` στο `onSuccess` — άρα το ΙΔΙΟ tab/portal βλέπει το αποτέλεσμα της δικής
    του ενέργειας ακαριαία. Αυτό που **δεν** συμβαίνει ακαριαία: αν ο υπάλληλος της ΑΑΔΕ κάνει
    Verify σε μια αίτηση, ο υπάλληλος του ΟΠΕΚΕΠΕ σε ήδη-ανοιχτό tab στο δικό του dashboard ΔΕΝ θα το
    δει μέχρι να κάνει refocus/reload ή μέχρι να χτυπήσει τυχόν polling interval του συγκεκριμένου
    query (τα περισσότερα admin queries δεν έχουν καθόλου). Live-verified το ίδιο μοτίβο μέσω του
    campaign open/close test (§Γ πάνω) — το ΙΔΙΟ tab που πάτησε το κουμπί ενημερώνεται σε ~100-150ms
    (invalidateQueries), αλλά ένα υποθετικό δεύτερο tab/portal δεν θα το έβλεπε χωρίς δικό του
    refetch trigger.
    **Δεν είναι bug σε σχέση με ό,τι έχει ήδη σχεδιαστεί/υλοποιηθεί** — είναι συνειδητή (ή τουλάχιστον
    de-facto) αρχιτεκτονική επιλογή: polling+invalidation αντί για push. Καταγράφεται επειδή ο
    χρήστης ρητά ρώτησε αν όλα ενημερώνονται «σε πραγματικό χρόνο ακαριαία» παντού, και η τίμια
    απάντηση είναι: μόνο εντός του ΙΔΙΟΥ tab/portal που έκανε την ενέργεια, cross-tab/cross-portal
    είναι polling-interval-dependent (5s/30s όπου υπάρχει) ή refocus/reload-dependent (όπου δεν
    υπάρχει interval). **Καμία αλλαγή κώδικα δεν έγινε** — ο χρήστης ζήτησε ρητά «μην αλλάξεις κάτι,
    απλά παρατήρησε». Fix (αν/όταν ζητηθεί): είτε ομοιόμορφο `refetchInterval` σε όλα τα admin
    dashboard queries (απλό αλλά αυξάνει load), είτε πραγματικός push μηχανισμός (SSE/WebSocket από
    το backend σε ledger-event, μεγαλύτερο lift).

---

### Test-coverage κενά εντοπισμένα (2026-07-18, γ' pass — system-wide review)

Σε σειρά προτεραιότητας συμφωνημένη με τον χρήστη:

3. ~~**[ΥΨΗΛΗ] `backends/internal/store/registration.go` + `taxisnet.go` — ΜΗΔΕΝ test coverage.**~~
   **ΚΛΕΙΣΤΟ 2026-07-18 (γ' συνεδρία)** — 21 subtests προστέθηκαν, βρέθηκε+διορθώθηκε+live-verified
   bug #4 (TOCTOU race). Βλ. update section παραπάνω.
9. ~~**[ΜΕΣΑΙΑ] `backends/opekepe/registration.go::seedRegistration/approveAndNotify` όχι idempotent.**~~
   **ΚΛΕΙΣΤΟ 2026-07-18 (δ' συνεδρία)** — guard σε νέο `backends/regapproval/` πριν αγγιχτεί CA/ledger,
   admin approve→409 / seed→200 idempotent αντί για bare 500, commit `06a793e`. Βλ. update section πάνω.
4. ~~**[ΥΨΗΛΗ] wallet-extension crypto (`der.js`/`protobuf.js`/`lock.js`) — ΜΗΔΕΝ unit tests.**~~
   **ΚΛΕΙΣΤΟ 2026-07-18 (στ' συνεδρία)** — 64 νέα tests σε 5 αρχεία (der/protobuf/lock/storage/crypto),
   adversarial coverage. Βλ. update section παραπάνω.
5. ~~**[ΧΑΜΗΛΗ] Missing E2E specs.**~~ **ΠΛΗΡΩΣ ΚΛΕΙΣΤΟ 2026-07-19 (ιγ' συνεδρία).**
   - ~~`opekepe/ministry/bank/observer` τρέχουν σιωπηλά με 0 tests~~ **ΚΛΕΙΣΤΟ** — και τα 4 έχουν τώρα
     πραγματικά `specs/<portal>/`, όλα τα 7 per-portal projects τρέχουν με tests, + `drive-showcase.sh`
     για real data.
   - ~~καμία E2E spec για το `/register` → hybrid approval → email → `/enroll` onboarding flow~~
     **ΚΛΕΙΣΤΟ** — νέο `specs/farmer/onboarding.spec.ts` (8 tests, όλα πράσινα, idempotent με reset του
     `registration_requests` row). Οδηγεί το **ΠΡΑΓΜΑΤΙΚΟ Taxisnet PKCE OAuth login** (:8182,
     authorize→login→callback→token) με seeded citizen credentials, και καλύπτει: (1) `/register` →
     Taxisnet redirect, (2) login → identity resolved στη register φόρμα, (3) **compliant citizen →
     auto-approved** (`/register/approved`, farmer on-chain), (4) **non-compliant citizen → pending →
     OPEKEPE staff approve** (hybrid approval, admin API), (5) no-token → 401, (6) AFM-mismatch → 403,
     (7) enroll wrong-secret → 401 (bug #13 regression), (8) `/enroll` render. Ολόκληρη η E2E suite:
     **19 passed / 3 skipped** (τα 3 skips = conditional writes).
6. **[BONUS] Καθόλου CI/CD.** Δεν υπάρχει `.github/workflows` ούτε άλλο pipeline — όλα τα suites τρέχουν
   χειροκίνητα (`make test-*`). Χωρίς αυτό, τίποτα δεν εμποδίζει μελλοντικό commit να ξαναφέρει bug που
   ήδη διορθώθηκε (ακριβώς όπως τα 3 bugs που βρέθηκαν *μετά* το πρώτο «όλα πράσινα»).
7. ~~**[BONUS] React component-level unit tests σχεδόν ανύπαρκτα.**~~ **ΚΛΕΙΣΤΟ 2026-07-20 (ιε' συνεδρία)**
   — 7 νέα αρχεία/44 tests, αντιπροσωπευτικό δείγμα ανά είδος component (primitive/interactive/
   shared-display/hook/full-page). Δεν καλύφθηκαν όλα τα ~274 αρχεία των 7 portals (θα ήταν επανάληψη
   του ίδιου pattern) — βλ. update section παραπάνω για ρητή αιτιολόγηση scope.
8. ~~**[BONUS] `backends/internal/fabric/` (offline.go, farmer_ca.go) — 0 tests ακόμα και μετά το #4.**~~
   **ΚΛΕΙΣΤΟ 2026-07-20 (ιε' συνεδρία)** — 26 νέα tests σε 3 αρχεία (offline/farmer_ca/fabric), καλύπτει
   όλη την pure-logic επιφάνεια (canonical-bytes εξαγωγή, validation-πριν-network, CleanError/isMVCC).
   Βλ. update section παραπάνω.
10. **[DEFERRED, συνειδητή απόφαση — ζ' συνεδρία 2026-07-18]** Network-wide CA CRL / MSP config-update
    revocation enforcement. Το `fabric-ca-client revoke` δεν επιβάλλεται από τα peers παρά μόνο αν το
    resulting CRL μπει στο MSP config του καναλιού μέσω config-update transaction — **καμία τέτοια
    μηχανή δεν υπάρχει πουθενά στο `deploy/`**. Μεγάλο, network-wide, governance-touching lift για
    αβέβαιο πρόσθετο όφελος πάνω από το ήδη υλοποιημένο per-transaction `Farmer.Active` gate (§7α´ στο
    `../memory.md`) — ένα χαμένο/κλεμμένο key δεν μπορεί πλέον να κάνει τίποτα ουσιαστικό στο μοναδικό
    self-custody write path, χωρίς να χρειαστεί CRL.

**Ρητά αποδεκτό όριο (όχι κενό που ξεχάστηκε):** load testing / πραγματικό pentest / chaos testing
παραμένουν εκτός scope για την πτυχιακή — βλ. §2 πάνω, να γραφτεί ρητά ως "future work".

---

## ναι Update 2026-07-25 (κστ' συνεδρία) — real-time cross-portal sync via SSE (item #19 ΚΛΕΙΣΤΟ)

Ο χρήστης ζήτησε να κλειστεί το item #19 (καμία push/real-time sync μεταξύ staff portals, βλ. πάνω)
με πραγματικό push μηχανισμό — **Option B: Server-Sent Events** — υπό τους όρους: (1) καμία υπάρχουσα
λειτουργικότητα να μη σπάσει, (2) πλήρες test πέρασμα μετά την υλοποίηση, (3) rebuild/redeploy όπου
χρειάζεται, (4) ενημέρωση χρήστη στο τέλος. **Hard constraint:** καμία νέα notification UI (καμπανάκι/
toast/badge) σε κανένα staff portal — όλες οι ειδοποιήσεις προς τον αγρότη παραμένουν αποκλειστικά
μέσω email.

**Υλοποίηση** (πλήρης λεπτομέρεια → `../memory.md` κστ' συνεδρία): νέο `backends/internal/sse.Hub`
(non-blocking in-memory pub/sub, stdlib μόνο) καλωδιωμένο στο `svc.Service.listenLoop` (broadcast
**μετά** τον υπάρχοντα business-logic handler) και εκτεθειμένο ως νέο `GET /api/events` route στο
`httpapi.go` (κληρονομεί το ίδιο per-org OIDC auth). `euobserver` πήρε δύο no-op `Listen()` calls ώστε
να έχει events προς broadcast. nginx (`deploy/compose/nginx.dev.conf` + 6 per-portal `nginx.conf`)
πήρε νέο exact-match `location = /api/events` block με `proxy_buffering off`. Κάθε ένα από τα 6 staff
portals (opekepe/aade/regional/ministry/bank/observer) πήρε νέο `useLiveUpdates()` hook
(`fetch`+`ReadableStream`, ΟΧΙ `EventSource` — χρειάζεται Bearer header) που κάνει debounced (300ms)
silent `queryClient.invalidateQueries()` σε κάθε event, με reconnect/exponential-backoff. Το υπάρχον
polling (`refetchInterval`) παραμένει αμετάβλητο ως fallback. **farmer-portal εντελώς άθικτο** (μηδέν
αρχεία στο diff — εκτός scope, ήδη έχει επαρκές δικό του polling).

**Testing:** πλήρες regression πέρασμα (build/vet/static/unit/smoke/integration/e2e/regression) μετά
από rebuild+redeploy και των 6 backends + 6 frontends. Ζωντανή επαλήθευση μέσω πραγματικών Keycloak
staff tokens: 401 χωρίς token / 200 με token σε `/api/events` σε όλα τα 6 portals μέσω nginx, stream
ζωντανό αρκετά ώστε να φτάσει keepalive comment χωρίς να μπλοκαριστεί από proxy buffering. Τα 6 e2e
failures σε farmer specs (onboarding/subsidy/entitlement) επιβεβαιώθηκαν **προϋπάρχοντα** (hardcoded
Taxisnet AFMs που δεν υπάρχουν πια στο τρέχον bulk-seed, βλ. `deploy/.taxisnet-citizens`) — καμία
σχέση με αυτό το diff (grep επιβεβαίωσε μηδέν seed/taxisnet αρχεία στο changeset), αναφέρθηκε
διαφανώς στον χρήστη, ΔΕΝ διορθώθηκε (εκτός scope αυτής της συνεδρίας).

**Commit:** `4ea8812` (32 αρχεία, +1415/-1), pushed στο `main`.

**Item #19 → ΚΛΕΙΣΤΟ.** Fix εφαρμόστηκε: πραγματικός push μηχανισμός αντί για polling-only, χωρίς
καμία νέα notification UI.

---

## ναι Update 2026-07-28 (κζ' συνεδρία) — η επεξεργασία ΕΑΕ ήταν σπασμένη εξαρχής: το πορτοφόλι αρνιόταν να υπογράψει

**Σύμπτωμα:** ο χρήστης πατούσε «Υπογραφή και αποθήκευση αλλαγών» σε υποβεβλημένη ΕΑΕ και έπαιρνε
σφάλμα. Είχε αναφερθεί δύο φορές, την πρώτη είχε αποδοθεί λανθασμένα στον υποχρεωτικό δήμο του
`validate()`. **Λάθος διάγνωση** — ο χρήστης την κατέρριψε αναπαράγοντας την αποτυχία με τους δήμους
κανονικά συμπληρωμένους.

**Πραγματική αιτία:** η `updateApplicationSelfCustody` (`frontends/farmer-portal/src/api/farmer.ts`)
δεν έβαζε `farmerId` στο ωφέλιμο φορτίο της πρότασης, ενώ περνούσε `expected.afm` στο
`wallet.signFabric`. Η επέκταση (`background.js`) αποκωδικοποιεί την πρόταση και **αρνείται να
υπογράψει** αν το φορτίο δεν φέρει τον ΑΦΜ της ταυτότητάς της: «application AFM does not match this
wallet». Άρα **κανένα αίτημα δεν έφτανε ποτέ στον διακομιστή** — μηδέν γραμμές
`farmer-updated application committed` στα logs. Κάθε επεξεργασία ΕΑΕ ήταν σπασμένη από την πρώτη
μέρα. Το chaincode αγνοεί το πεδίο (δένει στον `farmerId` του φορτωμένου ρεκόρ), οπότε η προσθήκη
δεν ανοίγει καμία δίοδο πλαστογράφησης.

**Γιατί δεν το έπιασε καμία δοκιμή:** ο ψεύτικος wallet στο `e2e/specs/support/selfCustody.ts`
υπέγραφε **τυφλά**, αγνοώντας εντελώς το `expected`. Προστέθηκε ισοδύναμος έλεγχος AFM. Αποδείχθηκε
ότι πιάνει το bug: με τη διόρθωση προσωρινά αφαιρεμένη και το portal ξαναχτισμένο, το spec **έπεσε**
(900000761), με τη διόρθωση, **πέρασε** (900000748).

**Δεύτερη παγίδα δοκιμών — σιωπηλή ιδιοτροπία:** τα subsidy specs διακλαδίζονται στο «υπάρχει ήδη
αίτηση». Μόλις ένας πολίτης περάσει τη ροή, κάθε επόμενο τρέξιμο πέφτει σε αυτόν τον κλάδο και
περνάει **χωρίς να εκτελέσει τίποτα** (1,8 δευτερόλεπτα = δεν έτρεξε). Πλέον παραμετρικά μέσω
`OPEKEPE_AMEND_CITIZEN_INDEX` / `OPEKEPE_SUBSIDY_CITIZEN_INDEX`. Επίσης το `TOTAL_HA` του amend spec
άθροιζε **όλα** τα τεμάχια του πολίτη ενώ η ροή δηλώνει μόνο δύο — έσπαγε σε πολίτες με 3+.

**Συνοδευτικές διορθώσεις (δήμος + κατηγορία γης):**
- Νέο πεδίο `Municipality` στο `DeclaredSubsidyParcel` (chaincode) — το `LandUseType` υπήρχε αλλά
  δεν γεμιζόταν ποτέ. Και τα δύο στέλνονται πλέον **και από τις δύο** διαδρομές (υποβολή +
  επεξεργασία) και ξαναδιαβάζονται στο prefill: ο βοσκότοπος δεν γυρίζει πια σε αρόσιμη γη.
- Δήμος και κατηγορία γης **έρχονται αυτόματα από το επίσημο μητρώο** μόλις αναγνωριστεί ο ΑΤΑΚ
  (`useFarmerParcels`) και κλειδώνουν. Υλοποίηση ως **παράγωγη τιμή** (`effectiveParcels` useMemo),
  ΟΧΙ setState μέσα σε effect — το eslint plugin απορρίπτει το δεύτερο.
- `municipality` προστέθηκε και στα views των πυλών (`ledgerviews.go`).
- Προϋπάρχουσα αποτυχία 7/7 στο `EntitlementRequest.test.tsx` (έλειπε το `useActivePolicy` export
  από το mock) — επιβεβαιώθηκε προϋπάρχουσα με `git stash` και διορθώθηκε.

**Επαλήθευση:** 900000748 / 900000773 / 900000160 μέσω spec, και **πλήρης χειροκίνητη ροή από τον
χρήστη** με τον 174505470 (Απόστολος Βλάχος): 4 τεμάχια σε 4 δήμους και 3 κατηγορίες γης →
δικαιώματα 48 × 210 € → ΕΑΕ με 3 τεμάχια → **τροποποίηση με 4ο** → `PAYMENT_COMPLETE` 10.080,00 €.
On-chain `landUseType` PG/PG/AC/PC και `municipality` σωστά γεμάτα σε κάθε τεμάχιο. 46/46 farmer
E2E, 253/253 unit, 5/5 regression, `go build`/`go vet`/`tsc`/eslint καθαρά. Το stale
`policy_contract_test` παραμένει προϋπάρχον.

**Δύο ευρήματα που καταγράφηκαν ως λογικά κενά, ΟΧΙ bugs** → `docs/14. LOGIC ISSUES REGISTER.md`:
**ΛΠ-06** (κανένα καθεστώς πέρα από τη βασική ενίσχυση δεν προσθέτει χρήματα — επαληθεύτηκε σε 20/20
αξιολογήσεις on-chain) και **ΛΠ-07** (η τροποποίηση εμφανίζεται ως δεύτερη «Υποβολή αίτησης» στο
ιστορικό ενεργειών).

**Παρενέργεια που πρέπει να είναι γνωστή:** τα E2E specs **κλείνουν την κοινή καμπάνια** ΕΑΕ του
έτους. Το sweep-on-close προχωράει και αιτήσεις **άσχετων** αγροτών σε PAYMENT_ORDERED — μέσα στη
συνεδρία προχώρησε η αίτηση της 134107670 (2.505,30 €) και έπαψε να είναι επεξεργάσιμη.

---

## Πώς τρέχεις τι (θύμηση)

```
cd tests
make test-unit          # chaincode + backend + frontend — ΔΕΝ θέλει stack
make test-static         # golangci-lint + eslint + shellcheck
make test-security        # govulncheck + npm audit + gosec
make test-smoke / test-integration / test-e2e / test-regression   # ΘΕΛΟΥΝ stack πάνω
make test-e2e-wallet    # headed-Chromium, ΔΕΝ θέλει stack, ΔΕΝ είναι στο test-all (όχι CI-friendly)
```
Integration/E2E authed write-paths: mint per-org Keycloak token (`<user>/<org>2026`, client `<org>-portal`,
realm `<org>`) — τα integration tests το κάνουν μόνα τους, τα E2E creds είναι στο `e2e/specs/support/keycloak.ts`.
