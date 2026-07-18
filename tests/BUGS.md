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

## ✅ Update 2026-07-18 (γ' συνεδρία ίδιας μέρας) — store test coverage + TOCTOU fix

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
  `RETURNING afm`· αν κάποιος άλλος πρόλαβε, `pgx.ErrNoRows`→`ErrTaxisnetExists` αντί για σιωπηλό
  overwrite. **Επαλήθευση:** (α) νέο regression subtest, 8 goroutines σε ίδιο ΑΦΜ, ακριβώς 1
  win/7 losses assert — αποδεδειγμένα αποτυγχάνει pre-fix (`git stash`: 8/8 wins, καμία
  συγχρονισμένη άρνηση) και περνάει reliably post-fix (`go test -race`, 3x επανάληψη)· (β) **live
  end-to-end** μετά το rebuild+redeploy και των 6 backend images (shared package `internal/store`):
  πραγματικό CSRF-protected form POST στο ζωντανό `aade-backend-1` (`:8091/oauth/activate`) —
  πρώτη ενεργοποίηση 302 OK, δεύτερη στο ίδιο ΑΦΜ → 400 "υπάρχει ήδη ενεργός", το `full_name` στη
  DB παραμένει του πρώτου νικητή.
- **⚠ Λειτουργικό συμβάν κατά τη διάρκεια (πλήρως ανακτημένο):** το pre-existing integration test
  pattern (`DROP TABLE IF EXISTS` + `Migrate` + reseed) τρέχει by design ενάντια σε ό,τι
  `DATABASE_URL` δοθεί· έτρεξα τα νέα tests (και, ως sanity-check, ένα προϋπάρχον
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
  το endpoint, οπότε δεν είναι ενεργό ρίσκο· θα χρειαστεί touch σε handler+CA+email layers μαζί
  (μεγαλύτερο blast radius από τα δύο named store αρχεία) — out of scope για αυτό το πέρασμα.

## ✅ Update 2026-07-18 (δ' συνεδρία ίδιας μέρας) — registration approval idempotency fix (item #9)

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
  status· `seedRegistration` → 200 idempotent-style "not pending, status=…") πλέον δίνουν σαφή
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

## ✅ Update 2026-07-18 (ε' συνεδρία ίδιας μέρας) — «Ιστορικό ενεργειών» scrambled timeline fix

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

3. ~~**[ΥΨΗΛΗ] `backends/internal/store/registration.go` + `taxisnet.go` — ΜΗΔΕΝ test coverage.**~~
   **ΚΛΕΙΣΤΟ 2026-07-18 (γ' συνεδρία)** — 21 subtests προστέθηκαν, βρέθηκε+διορθώθηκε+live-verified
   bug #4 (TOCTOU race). Βλ. update section παραπάνω.
9. ~~**[ΜΕΣΑΙΑ] `backends/opekepe/registration.go::seedRegistration/approveAndNotify` όχι idempotent.**~~
   **ΚΛΕΙΣΤΟ 2026-07-18 (δ' συνεδρία)** — guard σε νέο `backends/regapproval/` πριν αγγιχτεί CA/ledger,
   admin approve→409 / seed→200 idempotent αντί για bare 500, commit `06a793e`. Βλ. update section πάνω.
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
