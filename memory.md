# OPEKEPE-HLF — Master Reference

> **Πτυχιακή:** «Σχεδιασμός & Υλοποίηση Ιδιωτικού Δικτύου Blockchain για την Αποκεντρωμένη
> Διαχείριση Δημόσιων Επιδοτήσεων». Production-grade, όχι demo. Δύο φοιτητές: Kostas + συνεργάτιδα.
>
> **Τελευταία ενημέρωση:** 2026-07-20 (δ' συνεδρία ίδιας μέρας) — container scanning (Trivy) +
> secrets scanning (gitleaks): βρέθηκε+διορθώθηκε CRITICAL grpc-go auth-bypass CVE-2026-33186 στο
> vendored `fabric-ca-client` binary (fabric-ca 1.5.12→1.5.21), musl CVE fix σε 13 Dockerfiles,
> 15/16 images πλέον 0 HIGH/CRITICAL. Δες **CHECKPOINT 2026-07-20 (δ')** αμέσως κάτω· πλήρες
> bug-status → **`tests/BUGS.md`** (ιζ' συνεδρία). Προηγ. checkpoints (2026-07-20 γ'/β'/α',
> 2026-07-19, 2026-07-18, 2026-07-15) πιο κάτω.

---

## ✅ CHECKPOINT — πού μείναμε (2026-07-20, δ' συνεδρία)

**Πλαίσιο:** «κάντα τώρα πολύ προσεκτικά, και αν βρεις bugs διόρθωσέ τα επιτόπου» — container
scanning + secrets scanning, δύο επιφάνειες που το source-level `dependency-scan.sh` δεν βλέπει
καθόλου (OS packages ψημένα μέσα στο image, vendored binaries).

### Α. Bug βρέθηκε+διορθώθηκε — CRITICAL grpc-go auth-bypass σε vendored `fabric-ca-client`
`opekepe-hlf-backend-opekepe` έτρεχε `hyperledger/fabric-ca:1.5.12` → binary χτισμένο πάνω σε grpc
v1.61.0, 35 HIGH/CRITICAL CVEs incl. CVE-2026-33186 (το ίδιο auth-bypass που είχε ήδη διορθωθεί στο
δικό μας `go.mod` νωρίτερα σήμερα, αλλά ξεχασμένο σε αυτό το ξεχωριστό vendored binary). Fix:
`1.5.12→1.5.21` (go1.26.4). Live-verified: `docker exec opekepe-backend-1 fabric-ca-client version`
→ `v1.5.21, go1.26.4`. Trivy 35→1 εναπομείναν CVE.

### Β. musl CVE-2026-40200 — 13 Dockerfiles
`RUN apk upgrade --no-cache` σε 5 alpine backends + 7 nginx-portals + taxisnet-mock-portal. Rebuild
όλων, health checks πράσινα.

### Γ. Πλήρες Trivy scan, 16 images — 15/16 καθαρά
1 residual (`opekepe-hlf-backend-opekepe`): 21 Debian OS-CVEs χωρίς διαθέσιμο patch (επιβεβαιώθηκε
ενεργά με `apt-get upgrade -s` simulation = μηδέν upgrades) + 1 HIGH stdlib CVE στο fabric-ca-client
binary (upstream ένα Go patch release πίσω). Ρητά αποδεκτό, ίδιο πάτωμα με #10/#14 στο BUGS.md.

### Δ. gitleaks — πλήρες git history, 1 false positive
`memory.md:964` WireGuard PUBLIC key (documentation section) — όχι secret, καμία git-history rewrite.

### Ε. Νέα permanent scripts
`tests/security/container-scan.sh` + `tests/security/secrets-scan.sh` (Docker-based, δεν χρειάζονται
τοπικό binary), wired στο `make test-security` (τώρα 4 σκριπτ). Actually τρέχτηκαν end-to-end.

**➡ ΕΠΟΜΕΝΟ:** καμία εντολή εκκρεμεί. Καμία commit (working tree μόνο). Πλήρεις λεπτομέρειες →
`tests/BUGS.md` ιζ' συνεδρία.

---

## ✅ PREVIOUS CHECKPOINT (2026-07-20, γ' συνεδρία)

**Πλαίσιο:** συνέχεια της β' συνεδρίας (item #7/#8/#11 κλειστά) — δόθηκε ουσιαστική απάντηση στο
ερώτημα «άλλα απαραίτητα production-grade tests;» και ένα πέρασμα `./static-analysis/run.sh` βρήκε
2 πραγματικά ευρήματα. Ο χρήστης ζήτησε άμεση διόρθωση, μετά ρώτησε αν υπάρχουν ανοιχτά bugs
(απάντηση: όχι — μόνο ρητά αποδεκτά trade-offs/deferred items, #6/#10/#14), μετά ζήτησε πλήρη
ενημέρωση τεκμηρίωσης.

### Α. gosec G115 ×4 ΚΛΕΙΣΤΟ — `backends/internal/store/parcelgen.go`
4× integer-overflow-conversion (`uint64→int`/`int→uint64`) μέσα στον synthetic parcel-generator·
`seed` = deterministic FNV hash του ΑΦΜ (όχι attacker input), `idxMod` ήδη wrap-άρει sign flips —
gosec δεν κάνει value-range inference. Fix: 4× inline `#nosec G115 -- <λόγος>` (ίδιο idiom με τα
ήδη 12+ σημεία στο backend), `gofmt -w`. Verified: `golangci-lint` 0 issues, `go build/vet/test`
όλα καθαρά.

### Β. eslint `react-hooks/set-state-in-effect` ΚΛΕΙΣΤΟ — `EntitlementRequest.tsx`
Το edit-mode prefill καλούσε `setState` μέσα σε `useEffect` (επιπλέον commit+re-render). Fix:
React-recommended "adjust state during render" pattern — conditional `setParcels`/`setPrefilledFor`
απευθείας στο render body, φρουρούμενο με νέο `prefilledFor: string | null` state αντί για boolean
flag. `useEffect` import αφαιρέθηκε. Πραγματική αλλαγή, όχι suppression comment (δεν υπήρχε
precedent για suppress πάνω σε hook-pattern rules σε αυτό το codebase). Verified: eslint καθαρό σε
7/7 portals, frontend suite 25/25 αρχεία καμία παλινδρόμηση.

### Γ. Νέο test — έκλεισε το coverage gap του §Β refactor
Κανένα υπάρχον test δεν ασκούσε το edit-mode prefill path με γεμάτο `existingReq.parcels`. Νέο
`describe` block στο `EntitlementRequest.test.tsx` (ανοιχτό παράθυρο + υπάρχουσα αίτηση) επιβεβαιώνει
τίτλο "Επεξεργασία αίτησης δικαιωμάτων" + σωστά προγεμισμένα input values. Πέρασε με την πρώτη (το
refactor ήταν ήδη σωστό). Frontend suite τελικό: **25 αρχεία / 252 tests, όλα πράσινα**.

### Δ. Static-analysis πλήρως καθαρό
`./static-analysis/run.sh` → golangci-lint 0 issues, eslint καθαρό 7/7 portals, shellcheck καθαρό →
`static-analysis: OK.` Καμία commit (working tree μόνο, όπως πάντα χωρίς ρητό αίτημα).

**➡ ΕΠΟΜΕΝΟ:** καμία εντολή εκκρεμεί. Ανοιχτά συνολικά (§Ανοιχτά `tests/BUGS.md`): #6 CI/CD
(deferred, αύριο 2026-07-21 με καθηγητή), #10 CA CRL (συνειδητή απόφαση, όχι bug), #14 read
enumeration (ρητά αποδεκτό trade-off, όχι bug). **Κανένα πραγματικό ανοιχτό bug.**

---

## ✅ PREVIOUS CHECKPOINT (2026-07-20, β' συνεδρία)

**Στόχος χρήστη:** «κάνε πλήρες όλων των ειδών τα απαραίτητα tests #8 και #7· το #11 το έχουμε κάνει
εμείς οι ίδιοι από browser και δουλεύει μια χαρά· πες μου αν υπάρχουν άλλα απαραίτητα tests (π.χ.
ασφάλεια) για production-grade· CI/CD (#6) ρητά ΕΚΤΟΣ — θα αποφασιστεί αύριο με καθηγητή».

### Α. Item #8 ΚΛΕΙΣΤΟ — `backends/internal/fabric/` unit tests
3 νέα colocated αρχεία (`offline_test.go`/`farmer_ca_test.go`/`fabric_test.go`), **26 tests, όλα
πράσινα**, καμία παλινδρόμηση στο υπόλοιπο backends module. Καλύπτει την πλήρη pure-logic επιφάνεια:
canonical proto-bytes εξαγωγή πριν την υπογραφή (`innerProposalBytes`/`innerEnvelopePayload`), CA
attribute-injection validation πριν από οποιοδήποτε network call (`isDigits`/category allow-list),
`CleanError`/`isMVCC`. Ό,τι μένει (live-gRPC) παραμένει ρητά εκτός scope, όπως ήδη τεκμηριωμένο.

### Β. Item #7 ΚΛΕΙΣΤΟ (τίμια — δείγμα ανά είδος, όχι 100% κάλυψη 274 αρχείων) — React component tests
7 νέα αρχεία, `tests/unit/frontend/farmer-portal/`, 44 νέα tests: `Badge`/`Modal`/`Table` (UI
primitives), `StatusBadge`/`Timeline` (shared display + Greek-label fallback), `useWallet` (κρίσιμο
hook: extension-not-installed, error-humanization, success path, clearError), `EntitlementRequest`
(πλήρες page-level flow: 3 gate states + form validation + review step, μέσα από `MemoryRouter` +
mocked `api/farmer`). Σύνολο frontend suite μετά: **25 αρχεία / 251 tests, όλα πράσινα**.
- **Δύο θεμελιώδη test-infra fixes βρέθηκαν κατά τη διαδικασία** (ωφελούν ΚΑΘΕ μελλοντικό test, όχι
  μόνο τα καινούρια): (1) `tests/vitest.setup.ts` δεν είχε ποτέ `afterEach(cleanup)` από
  `@testing-library/react` — DOM στοιβαζόταν μεταξύ `it()` blocks, δεν είχε φανεί ποτέ πριν γιατί όλα
  τα προϋπάρχοντα tests χρησιμοποιούσαν `renderHook` όχι `render`. (2) jsdom δεν υλοποιεί
  `Element.prototype.scrollIntoView` — προστέθηκε global no-op stub, guarded με `typeof Element` ώστε
  να μη σπάσει τα `@vitest-environment node` tests του wallet-extension.
- `react-router-dom` προστέθηκε στο shared test harness (pinned-local copy @7.17.0, ίδιο pattern με
  react/react-dom/@tanstack/react-query) — μια πρώτη προσπάθεια να γίνει alias απευθείας πάνω στο
  copy του `frontends/farmer-portal` προκάλεσε dual-React-instance "Invalid hook call", εγκαταλείφθηκε.
- **Συνειδητή απόφαση scope:** δεν καλύφθηκαν όλα τα ~13 υπόλοιπα candidate components (regional
  Input/Select, opekepe RegistrationRequests, bank maskIBAN κλπ) — το ίδιο pattern θα επαναλαμβανόταν
  χωρίς νέο ρίσκο να καλυφθεί.

### Γ. Item #11 ΚΛΕΙΣΤΟ — χειροκίνητα επιβεβαιωμένο από τον χρήστη
Το wallet-recovery user journey (πραγματικό Taxisnet login → self-custody signing → deactivate/
reject/re-enroll κύκλος) δοκιμάστηκε από τον χρήστη ο ίδιος σε πραγματικό browser με την πραγματική
επέκταση — δουλεύει σωστά. Καμία automated E2E δεν προστέθηκε (κρίθηκε περιττό μετά τη χειροκίνητη
επιβεβαίωση).

**➡ ΕΠΟΜΕΝΟ:** CI/CD (#6) ρητά αναβλήθηκε — συζήτηση με καθηγητή αύριο (2026-07-21), Jenkins μόνο αν
εγκριθεί, «στο τέλος». Ό,τι μένει ανοιχτό συνολικά → §Ανοιχτά στο `tests/BUGS.md`: #6 (CI/CD, bonus),
#10 (deferred CA CRL, συνειδητή απόφαση), #1/#2/#14 (ρητά αποδεκτά trade-offs, όχι bugs).

---

## ✅ PREVIOUS CHECKPOINT (2026-07-20, α' συνεδρία)

**Πλαίσιο:** η προηγούμενη συνεδρία (commit `c5eaa10` "nai nai nai") σταμάτησε στη μέση επειδή
τελείωσε το usage — το `popup.test.ts` έμεινε στα 0/23. Ο χρήστης ζήτησε να ολοκληρωθεί, μετά να
κλείσει το test-infra gap (item #15) που είχε καταγραφεί την προηγούμενη μέρα.

### Α. `popup.test.ts` ολοκληρώθηκε — 0/23 → 23/23
Τρία διαδοχικά jsdom bugs στο test harness (`loadPopup()`), ΟΧΙ στον πραγματικό `popup.js`:
1. `new JSDOM(...)` χωρίς `runScripts` → `win.eval(popupJsSource)` έτρεχε σε αποσυνδεδεμένο document
   realm, `init()` ποτέ δεν έτρεχε. Fix: `runScripts: 'dangerously'`.
2. Αυτό το ίδιο `runScripts` ενεργοποιεί το δικό του jsdom lifecycle, που πυροδοτεί ΚΑΙ ΜΟΝΟ ΤΟΥ ένα
   δεύτερο `DOMContentLoaded` πέρα από το χειροκίνητο dispatch του test → το wire-up του `popup.js`
   έτρεχε διπλά. Fix: περίμενε το πραγματικό event μία φορά αντί για χειροκίνητο dispatch.
3. Το `flush()` helper (3 microtask ticks) δεν επαρκούσε για δύο διαδοχικά mocked `sendMessage`
   round-trips (SET_PASSWORD/UNLOCK/LOCK_WALLET → GET_STATUS → route). Fix: default 3→10.
Αποτέλεσμα: όλο το wallet-extension suite **12 αρχεία/182 tests πράσινα**, καμία παλινδρόμηση. Πλήρες
detail → `tests/BUGS.md` (Update 2026-07-20, ιδ' συνεδρία).

### Β. Item #15 ΚΛΕΙΣΤΟ — wallet browser-e2e wired + live-verified
Νέα npm scripts (`test:e2e:wallet:lock`/`:sign`/combined) + νέο `make test-e2e-wallet` (σκόπιμα εκτός
`test-all` — headed-only, όχι CI-friendly). **Live-verified με πραγματικό display:** `lock-flow.e2e.ts`
15/15, `sign-flow.e2e.ts` 8/8.

### Γ. Item #12 superseded
Η παλιά περιγραφή (two-tier PIN+passphrase UI, "needs-passphrase" screen) είναι stale — ο τρέχων
κώδικας έχει ενιαίο `SET_PASSWORD`/`UNLOCK`. Η ουσιαστική ανησυχία (ζωντανή browser επιβεβαίωση
encrypted-at-rest key σε setup/unlock/lock/restart/export-import) καλύπτεται τώρα από το §Β. Βλ.
`tests/BUGS.md` για την πλήρη ανάλυση.

**➡ ΕΠΟΜΕΝΟ:** κανένα ρητό roadmap-αίτημα σε αυτή τη συνεδρία πέρα από «ολοκλήρωσε τα tests» (έγινε).
Ό,τι μένει πραγματικά ανοιχτό συνολικά στο project (test coverage και μη) → §Ανοιχτά στο
`tests/BUGS.md`: item #11 (wallet recovery flow, χρειάζεται πραγματικό Taxisnet login + deactivate/
reject/re-enroll κύκλο, ΔΕΝ καλύπτεται από τα δύο e2e του §Β), #6/#7/#8 bonus (CI/CD, React
component tests, `backends/internal/fabric/` 0 tests), #10 deferred CA CRL (συνειδητή απόφαση).

---

## ✅ PREVIOUS CHECKPOINT (2026-07-19)

**Τι έγινε:** συνέχεια δουλειάς από τη συνάδελφο (Anastasia — 3 commits ήδη merged στο main πριν
ξεκινήσει αυτή η συνεδρία) + δικό μου feature (per-farmer parcels, προηγούμενη συνεδρία ίδιας μέρας)
+ πλήρες bring-up/verification όλου του stack με βάση το `RUNBOOK.md`. **Καμία σύγκρουση, καμία
εκκρεμότητα git** (local `main` == `origin/main`, branch `nasty` πλήρως merged, `git status` καθαρό).

### Α. Anastasia — θ' συνεδρία: wallet security hardening (commit `9631f5d`)
Πλήρες κύκλος security review πάνω στο wallet-extension («να βεβαιωθούμε ότι δεν μπορεί να γίνει
εκμετάλλευση»):
- **Νέο adversarial e2e** `tests/unit/frontend/wallet-extension/sign-gate.test.ts` (13 tests) —
  φορτώνει το ΠΡΑΓΜΑΤΙΚΟ `background.js` κάτω από `chrome.*` shim + `fake-indexeddb`, καλύπτει το
  `handleSignFabric` gate (foreign MSP / cert-mismatch / λάθος fn / foreign-ΑΦΜ) — το πιο κρίσιμο
  σημείο της επέκτασης που ΔΕΝ είχε κανένα direct test πριν.
- **Parser-differential fix, fail-closed** (`protobuf.js`): οι singular-field accessors διάβαζαν την
  ΠΡΩΤΗ εμφάνιση ενός field αντί την ΤΕΛΕΥΤΑΙΑ (όπως το Fabric) — νέος `singular()` helper πετάει σε
  duplicate singular fields. Χαμηλή σοβαρότητα (το on-chain afm-binding ήδη ουδετεροποιεί την πρακτική
  εκμετάλλευση) αλλά κλείνει ασάφεια στο "never sign what you can't verify". Νέο
  `protobuf-adversarial.test.ts` (10 tests).
- **Live penetration test ενάντια στο ζωντανό `opekepe-backend:8090`:** self-signed impersonation
  μπλοκάρεται από το peer (`access denied: creator org FarmersMSP`) — ΠΕΡΑΣΕ. Forged/garbage
  endorse/submit → 400 — ΠΕΡΑΣΕ. Βρέθηκαν 2 μη-κρίσιμα residual items (#13 enroll 502 vs 401, #14
  unauthenticated read enumeration) — βλ. `tests/BUGS.md`.
- **Νέο πραγματικό headed-Chromium e2e** `sign-flow.e2e.ts` — τρέχει το πραγματικό background service
  worker σε browser, verify-άρει το signature με Node crypto. **⚠ βρέθηκε σήμερα (§Ε κάτω): δεν είναι
  wired σε κανένα `make test-*` target ούτε καν σε npm script.**

### Β. Kostas — per-farmer αγροτεμάχια από on-chain PDC (commit `55ba39a`)
Το «Αγροτεμάχια» στο farmer-portal ήταν 3 hardcoded δήμοι για ΟΛΟΥΣ τους >100 showcase αγρότες. Νέο
`EntitlementQueryContract:GetFarmerParcels(farmerID, kapPeriod)` διαβάζει το Regional PDC
(`entitlement-opekepe-regional-collection`) → `GET /api/farmer/parcels?afm=` (public exempt route) →
`useFarmerParcels` hook. `ProvisionLand`/`parcelgen.go` σπάνε το land holding σε N πραγματικά parcels
(δήμος/κατηγορία/εκτάρια/GeoJSON) deterministic στο ΑΦΜ. Live-verified: regional DB 1-5 parcels/αγρότη,
πραγματικοί δήμοι, άθροισμα εκταρίων ακριβές. Πλήρες detail (incl. 2 gotchas: sudo-free crypto cleanup,
negative-index panic fix) → auto-memory `farmer_parcels_real_fetch.md`.

### Γ. Anastasia — 2 ακόμα commits (ήδη merged, verified live σήμερα)
- **`af9d34e` "fixakia"** — νέο `backends/internal/httpapi/ledgerviews.go`: δύο real derived-ledger
  endpoints, `GET /api/transactions` (EU Observer — blockchain tx log χτισμένο από `GetHistoryForKey`
  κάθε αίτησης) και `GET /api/parcels` (Regional — όλα τα δηλωμένα parcels σε όλες τις αιτήσεις,
  αντικαθιστά παλιά hardcoded λίστα). **Διαφορετικό** από το §Β (εκείνο = per-farmer PDC entitlement
  parcels στο farmer-portal, αυτό = aggregate declared-parcels στο Regional/EU Observer) — δεν
  συγκρούονται.
- **`9d18ea5` "fix(deploy): LC_NUMERIC=C"** — πραγματικό bug: σε Ελληνικό locale host το `awk`/`printf`
  έβγαζε δεκαδικό με κόμμα (`"26,09"`) στο `gen-citizens.sh`/`gen-external.sh`, σπάγοντας το JSON
  parsing στο seeding. Fixed, scoped στο `LC_NUMERIC` ώστε το ελληνικό UTF-8 κείμενο να μην πειραχτεί.

### Δ. Πλήρες RUNBOOK-guided bring-up + verification (σημερινή συνεδρία)
Το δίκτυο ήταν πλήρως κατεβασμένο (0 containers/volumes) με ορφανά root-owned crypto artifacts στο
δίσκο. **Sudo-free cleanup** (δεν υπάρχει passwordless sudo σε αυτό το session): `docker run --rm
busybox rm -rf` για τα root-owned dirs, μετά pre-create `organizations/ exchange/ channel-artifacts/`
ως `papadooo` ΠΡΙΝ το `network.sh up` (αλλιώς Docker bind-mount τα φτιάχνει root → «Permission denied»
στο enroll). 4 φάσεις RUNBOOK, όλες verified: δίκτυο (44 containers, ledger height 18 ίδιο σε 6/6
peers) → backends (6/6 healthy) → frontends (7/7 portals + taxisnet + mailpit) → seed (`seed-all.sh`
default N=100 — τα "provisioned 300" logs = 100 αγρότες × 3 εξωτερικά μητρώα, ΟΧΙ bug). **59/59
containers Up, κανένα unhealthy.**

### Ε. Νέο εύρημα — test-infra gap (όχι στο BUGS.md πριν σήμερα)
Τα δύο wallet browser-e2e (`lock-flow.e2e.ts`, `sign-flow.e2e.ts`) δεν τρέχουν από ΚΑΝΕΝΑ `make
test-*` target — το `vitest.config.ts` include pattern (`*.test.{ts,tsx}`) τα αγνοεί, και μόνο το
`lock-flow.e2e.ts` έχει npm script (`test:e2e:wallet`)· το `sign-flow.e2e.ts` δεν έχει ΚΑΝΕΝΑ wired
τρόπο εκτέλεσης πέρα από το σχόλιο μέσα στο ίδιο το αρχείο. Καταγράφηκε ως νέο item **#15** στο
`tests/BUGS.md`.

**➡ ΕΠΟΜΕΝΟ:** κανένα ρητό αίτημα χρήστη πέρα από «σηκωσέ τα όλα σωστά» (έγινε) + «ενημέρωσε τα docs»
(αυτή η ενημέρωση). Δεν ξεκίνησε κάτι από το roadmap §8 σε αυτή τη συνεδρία.

---

## ✅ PREVIOUS CHECKPOINT (2026-07-18)

**Μεγάλη συνεδρία:** system-wide test coverage + security tooling + Phase-4 πραγματικό ledger wiring +
live τρέξιμο/rebuild/redeploy με bug-hunting. **Plan file:** `~/.claude/plans/cuddly-sparking-hammock.md`.
**Συνοπτικό bug-status:** `tests/BUGS.md`. **Suite docs:** `tests/README.md` + `tests/unit/README.md`.

### Τι ολοκληρώθηκε
1. **Test coverage system-wide (όλα πράσινα· stack χρειάζεται μόνο integration/e2e):**
   - **Chaincodes 34/34 exported functions + νέα `QueryEntitlementRequests` → ~77.3% statements**, με
     **adversarial** σενάρια σε κάθε state-mutating fn (impersonation/λάθος MSP, replay/διπλή υποβολή,
     μη-εξουσιοδοτημένες μεταβάσεις, tampering, escalation/dual-endorsement bypass, no-double-payment).
     Επεκτάθηκε το mock Fabric shim (real `\x00` composite keys, GetHistoryForKey, PDC, InvokeChaincode,
     SetStateValidationParameter, naive GetQueryResult). → `tests/unit/chaincodes/` (13 test αρχεία + mocks/).
   - **Backends: 9 πακέτα** (mock/config/logx/chain/mail/svc/oauth + προϋπάρχοντα httpapi/store)· mail=**real
     local fake SMTP**, oauth=**full PKCE/CSRF/replay** (httptest). fabric + svc.Bootstrap/Listen ρητά εκτός
     scope (χρειάζονται live Gateway). → colocated `backends/internal/*_test.go`.
   - **Frontend: 25 vitest** (format/oauth-state/wallet-installed unit + 2 regression: duplicate-ΕΑΕ commit
     d4aad59, status-normalization/white-screen adapter). → `tests/unit/frontend/`, `tests/regression/`.
   - **Integration 6/6 backends + Phase-4 endpoints (LIVE, self-minting per-org Keycloak tokens)** ·
     **E2E per-portal Playwright projects** (πραγματικό Keycloak login· seeded creds στο `tests/e2e/specs/support/keycloak.ts`).
2. **Security/static ΕΓΚΑΤΑΣΤΑΘΗΚΑΝ & ΕΤΡΕΞΑΝ ΑΛΗΘΙΝΑ:** golangci-lint v2 (migrate v1→v2), gosec, govulncheck,
   shellcheck. **Πραγματικά CVEs διορθώθηκαν → Go 1.21→1.25 toolchain bump** (go.mod + `toolchain go1.25.12` σε
   backends/chaincodes/tests-unit-chaincodes, ΚΑΙ 6 backend Dockerfiles golang:1.21→**1.25-alpine**) + dep bumps
   (pgx v5.9.2 SQLi GO-2026-5004, grpc v1.79.3 auth-bypass, x/net v0.55.0, go-jose v4.1.4, npm form-data).
   false positives → inline `#nosec Gxxx`/`# shellcheck disable` + λόγο (τιμημένα ΚΑΙ από τα δύο tools). Όλα καθαρά.
3. **Phase-4 — πραγματικό AADE/Regional ledger wiring** (τα mocked toast-κουμπιά → real ledger writes):
   - aade **Επαλήθευση/Απόρριψη** → `RecordFarmerVerification` (AAADEMSP). regional **«Καταγραφή Μέτρησης Γης»**
     → `RecordRegionalLandData` (RegionalMSP, **ΜΙΑ** ενέργεια — το ψεύτικο «Απόρριψη Γης» αφαιρέθηκε: το
     regional chaincode write δεν έχει approve/reject).
   - Νέο `httpapi` **On*** hook pattern + subtree route `/api/entitlement-requests/{id}/…`· shared helpers
     `recordFarmerVerification`/`recordRegionalLandData` (auto event listener ΚΑΙ manual button = ΕΝΑ code path).
   - **ΑΠΟΔΕΙΧΘΗΚΕ LIVE:** το κουμπί γράφει στο CouchDB world state (APPROVED→REJECTED→APPROVED, `_rev` 1→2→3).

### 🐛 3 ΠΡΑΓΜΑΤΙΚΑ BUGS — βρέθηκαν με LIVE τρέξιμο, όλα fixed+deployed (πλήρη → `tests/BUGS.md`)
1. **6 backend Dockerfiles `golang:1.21`** ενώ το go.mod ανέβηκε 1.25 → **κάθε rebuild θα έσπαγε**. → `1.25-alpine`.
2. **HTTP 502 (Bad Gateway) αντί 409 (Conflict)** σε chaincode business-rule errors (`actionErrStatus`) →
   πρόσθεσα `terminal status`/`already`/`mismatch`/`not active`/κ.λπ. Επαληθεύτηκε live: 502→409.
3. **`listEntitlementRequests` ήταν hardcoded `[]` stub** → οι entitlement-verification οθόνες aade/regional
   **ΜΟΝΙΜΑ κενές**. Fix: νέα chaincode fn `QueryEntitlementRequests` (CouchDB rich query) + πραγματικό backend
   handler (map chaincode→portal shape αλλιώς white-screen). Live: η λίστα γυρίζει 7 requests· aade E2E interaction pass.

### Deploy state — ΟΛΟ το stack ταιριάζει με τον κώδικα ΤΩΡΑ
- **Και τα 6 backends + 7 portals ξαναχτίστηκαν/redeployed.** **entitlement + subsidy chaincodes redeployed**
  (CCaaS **binary-swap** μέσω `docker compose … up -d --force-recreate --no-deps <cc>` με τα env-files του
  `_envArgs`· **ίδιο package-id** → ΧΩΡΙΣ Fabric lifecycle upgrade/seq-bump → **αναστρέψιμο**). policy αμετάβλητο.
- **59 containers healthy**, smoke 21/21, integration LIVE pass, unit/static/security όλα πράσινα.

### ✅ Update 2026-07-18 (β' συνεδρία ίδιας μέρας)
- **Commit επιβεβαιώθηκε γεγονός, όχι εκκρεμότητα:** όλη η δουλειά της §CHECKPOINT είναι ήδη στο commit
  `e13da82` (working tree ήταν clean) — το παλιό "τίποτα δεν έγινε commit" ήταν stale σημείωση.
- **`listEntitlementRequests` farmerName = ΑΦΜ → FIXED.** Το όνομα υπήρχε ήδη on-chain (`Farmer.FullName`,
  state `FARMER::{farmerId}`) αλλά δεν γινόταν join. Νέο helper `Server.farmerFullName()` σε
  `backends/internal/httpapi/httpapi.go` κάνει per-request `FarmerContract:GetFarmer` lookup (fallback σε
  ΑΦΜ αν δεν βρεθεί). Καμία αλλαγή chaincode. Build+test πράσινα. **Rebuild+redeploy και των 6 backends**
  (shared package) live-verified με πραγματικό Keycloak token: aade και regional `/api/entitlement-requests`
  τώρα γυρίζουν πραγματικά ονόματα (π.χ. "Χριστίνα Παππά") αντί ΑΦΜ. **Δεν έγινε ακόμα commit αυτού του fix.**
  Πλήρες detail → `tests/BUGS.md`.
- **regional E2E skip:** διορθώθηκε ανακριβής παλιά σημείωση — το seed δεν δημιουργεί ΚΑΘΟΛΟΥ entitlement
  requests (όχι "όλα COMPLETED"), το skip είναι σωστό by-design (self-custody: ο αγρότης υποβάλλει, όχι το
  seed). Συνειδητή απόφαση να ΜΗΝ αλλάξει προς το παρόν.

**➡ ΕΠΟΜΕΝΟ:** commit το farmerName fix → μετά συνέχεια roadmap §8 (UI/UX → Keycloak prod → Oracle VM).

### ✅ Update 2026-07-18 (γ' συνεδρία ίδιας μέρας) — store test coverage + TOCTOU race fix
- **21 νέα integration subtests** για `backends/internal/store/registration.go` (11) + `taxisnet.go` (10),
  colocated (`registration_test.go`/`taxisnet_test.go`) κατά το τεκμηριωμένο exception του
  `tests/unit/README.md` — επιβεβαιώθηκε ρητά με τον χρήστη πριν γραφτούν (Go `internal/` visibility δεν
  επιτρέπει import από sibling module `tests/`). Κλείνει το item #3 του coverage-gap list.
- **Bug #4 βρέθηκε & fixed: TOCTOU race στο `ActivateTaxisnetAccount`** (self-service Taxisnet activation).
  Το pre-check δεν εμπόδιζε 2 ταυτόχρονα requests στο ίδιο νέο ΑΦΜ να περάσουν και τα δύο και να γράψουν —
  ο τελευταίος writer κέρδιζε σιωπηλά, χωρίς σφάλμα. Reachable μέσω **unauthenticated** `/oauth/activate`
  (χωρίς OTP) → πραγματικό account-takeover vector στην πρώτη ενεργοποίηση πολίτη. **Fix:** atomic upsert
  με `WHERE taxisnet_accounts.password_hash IS NULL` + `RETURNING afm`· χαμένος → `ErrTaxisnetExists` αντί
  για overwrite. **Verified 2 επίπεδα:** (α) `go test -race`, 8 goroutines/ίδιο ΑΦΜ, αποδεδειγμένα 8/8 wins
  pre-fix (`git stash`) → 1 win/7 losses post-fix· (β) **live** CSRF-protected form POST στο redeployed
  `aade-backend-1`: 1η ενεργοποίηση 302, 2η στο ίδιο ΑΦΜ → 400 χωρίς αλλοίωση του πρώτου. Πλήρες detail
  (query, comment, deferred idempotency item σε `registration.go::seedRegistration`) → `tests/BUGS.md`.
- **⚠ Λειτουργικό συμβάν, πλήρως ανακτημένο:** τρέχοντας integration tests (νέα + το προϋπάρχον LPIS) με
  `DATABASE_URL` κατά λάθος στραμμένο στα **ζωντανά dev containers** (`localhost:5432`/`5433` αντί για
  disposable DB) άδειασε προσωρινά bulk-seeded δεδομένα (`DROP TABLE`+reseed pattern, by-design destructive
  για test isolation). Ανακτήθηκε πλήρως: `deploy/scripts/seed-all.sh 400` + στοχευμένο cleanup των
  test-fixture ΑΦΜ leftovers. Row counts ταυτίζονται με πριν (tax_records/taxisnet_accounts=600,
  lpis=1200, land=1216, bank=608, registration_requests=0). **Μάθημα για επόμενες φορές:** ΠΟΤΕ integration
  tests με `DATABASE_URL` σε ζωντανό/shared dev stack χωρίς άμεσο reseed plan — bonus todo: δικό τους
  disposable Postgres.
- **Rebuild+redeploy και των 6 backend images** (shared package `internal/store`) → `run-stack.sh backend
  build && run-stack.sh backend` → όλα υγιή (`/health` 200 στα 6 ports).

### ✅ Update 2026-07-18 (δ' συνεδρία ίδιας μέρας) — registration approval idempotency fix + νέο test-placement pattern
- **Fix του item #9 (deferred στη γ' συνεδρία):** `backends/opekepe/registration.go::approveAndNotify`
  δεν ήταν idempotent — δεύτερο κάλεσμα (double-click «Έγκριση», ή ξανά-seed πάνω σε ήδη-approved ΑΦΜ)
  ξανακαλούσε `fabric.FarmerCARegister`, το οποίο για ήδη-registered ΑΦΜ **δεν σφάλλει** αλλά κάνει
  σιωπηλά `identity modify --secret` στη CA — invalidating το enrollment secret που είχε **ήδη σταλεί
  με email** στον αγρότη, χωρίς νέο email (το επόμενο βήμα `store.ApproveRegistration` απέτυχε με 500
  πριν προλάβει να ξαναστείλει). Πρακτικό ρίσκο: self-lockout του αγρότη από το δικό του `/enroll` —
  ΟΧΙ security vulnerability (χρειάζεται ήδη authenticated staff/seed action, όχι public unauthenticated
  σαν το bug #4).
- **Διόρθωση:** guard **πριν** αγγιχτεί CA/ledger/DB — reject αν `reg.Status != pending_review`. Οι δύο
  callers δίνουν πλέον σαφή 409/200 απάντηση αντί για bare 500. Το κανονικό single-approve flow
  (ήδη δούλευε σωστά από το UI) **παραμένει ανέγγιχτο**.
- **Νέο τεκμηριωμένο test-placement pattern:** το πρώτο πέρασμα έγραψε το test colocated μέσα στο
  `backends/opekepe/` (package main) — λάθος τοποθεσία, η υπάρχουσα εξαίρεση καλύπτει ΜΟΝΟ
  `backends/internal/*_test.go`. Λύση: το guard εξήχθη σε **νέο top-level exported πακέτο
  `backends/regapproval/`** (αδελφικό του `internal/` και των 6 org φακέλων — flat, ΟΧΙ φωλιασμένο σε
  org dir), και το test μετακόμισε σε **νέο module `tests/unit/backends/`** (δικό του `go.mod` +
  `replace opekepe/backends => ../../../backends`, ίδιο pattern με `tests/unit/chaincodes/`).
  `tests/Makefile`/`tests/unit/README.md` ενημερώθηκαν· αυτό το pattern είναι τώρα το προτεινόμενο για
  οποιαδήποτε μελλοντική λογική μέσα σε `internal/`/`package main` που χρειάζεται test από `tests/`.
- **Επαλήθευση:** `go build`/`go vet` καθαρά, `make test-unit` πλήρες πράσινο. **Rebuild+redeploy μόνο
  του opekepe backend image** (η αλλαγή είναι org-specific + νέο μη-shared πακέτο — τα άλλα 5 backends
  ασυνεχή). `/health` → 200. **Commit `06a793e`, pushed στο main.**

### ✅ Update 2026-07-18 (η' συνεδρία ίδιας μέρας) — wallet private key κρυπτογραφημένο at rest με passphrase

- **Security hardening, απόφαση χρήστη μετά από Socratic συζήτηση** (όχι fix σε ήδη καταγεγραμμένο bug):
  το wallet-extension αποθήκευε το ECDSA private key ως plaintext-equivalent `CryptoKey` απευθείας στο
  IndexedDB — το PIN (`lock.js`) δεν προστάτευε ποτέ στην πράξη αυτό το key υλικό, μόνο gated πότε
  απαντάει το `background.js` σε sign request. Filesystem/profile access (malware, φυσική πρόσβαση,
  forensic copy) = key readable. Νέο μοντέλο: **ένα ισχυρό passphrase γίνεται η πραγματική
  κρυπτογραφική ρίζα** και για το at-rest storage ΚΑΙ για το export/import (ζ' session backup) — **το
  PIN μένει μόνο ως γρήγορο, low-friction re-auth gate** για το ήδη υπάρχον 30-min session window, όχι
  προσποιητό security boundary. Πλάνο: `~/.claude/plans/frolicking-gliding-oasis.md`.
- **Design — δύο ανεξάρτητοι κύκλοι ζωής:** (1) PIN window (`wallet_unlocked_until`, 30 λεπτά,
  αμετάβλητο). (2) Νέο decrypted-key session cache (`wallet_cached_pkcs8` σε `chrome.storage.session`,
  ζει μέχρι κλείσιμο browser ή ρητό `CLEAR_WALLET`). Ο passphrase ζητείται μόνο όταν το cache (2) είναι
  άδειο — μία φορά ανά επανεκκίνηση browser· PIN-only unlock όσο το cache είναι γεμάτο. Λεπτομέρειες +
  file-by-file breakdown → **§7α''** παρακάτω.
- **`keystore.js` αποσυζεύχθηκε πλήρως από `storage.js`** (καθαρό crypto module, μηδέν
  `chrome.*`/storage εξάρτηση) — design refinement πέρα από το literal πλάνο, αναγκαίο επειδή το
  private-key API του storage.js άλλαξε ριζικά (τρία επίπεδα: public/pending-plaintext/encrypted-envelope).
- **Tests**: `storage.test.ts`/`keystore.test.ts` ξαναγράφτηκαν πλήρως, `lock.test.ts` πήρε νέο block
  για το session-key-cache (**ρητά pin-άρει ότι `lockSession()`/30-min λήξη ΔΕΝ καθαρίζει το cache**).
  `npx vitest run unit/frontend` → **119/119 πράσινα σε 10 αρχεία**.
- **`tests/BUGS.md`**: νέο entry «η' συνεδρία» + ανοιχτό item **#12** (live browser verification εκκρεμεί).
- **⚠ ΕΚΚΡΕΜΕΙ ΤΩΡΑ: καμία live browser verification ακόμα** — μόνο unit tests έτρεξαν. Χρειάζεται
  χειροκίνητο τρέξιμο στο πραγματικό Chrome (το wallet-extension είναι **unpacked, χωρίς build step** —
  `chrome://extensions` → Reload αρκεί, ΔΕΝ χρειάζεται `run-stack.sh`/docker rebuild). Βήματα: reset
  test wallet AFM 900000005 (**παλιό plaintext format** → χρειάζεται `CLEAR_WALLET` πριν re-enroll) →
  re-enroll → confirm setup screen ζητάει PIN+passphrase → sign δουλεύει → κλείσιμο/άνοιγμα browser →
  confirm popup ζητάει passphrase (όχι μόνο PIN) → unlock → sign δουλεύει ακόμα → re-run full-backup
  export/import round trip.
- **Κανένα άλλο rebuild/redeploy δεν χρειάστηκε** — η αλλαγή είναι αποκλειστικά μέσα στο
  `frontends/wallet-extension/` (χωρίς build step, βλ. πάνω)· το farmer-portal (:8181) και το backend
  stack ΔΕΝ άλλαξαν.

**➡ ΕΠΟΜΕΝΟ:** live browser verification (βήματα πάνω) → μετά συνέχεια roadmap §8 (UI/UX → Keycloak prod → Oracle VM).

---

## ✅ PREVIOUS CHECKPOINT (2026-07-15)

**Ολοκληρώθηκε σε αυτή τη συνεδρία (scripts + docs consolidation):**
1. **Οι 7 curated αγρότες ΑΦΑΙΡΕΘΗΚΑΝ τελείως** — από scripts ΚΑΙ από το compiled-in `backends/internal/mock/data.go`
   (`Dataset` άδειασε → κανένα boot auto-seed). Πλέον ΟΛΑ τα test data = bulk πολίτες με τυχαία ΑΦΜ.
2. **Ενιαίο seeding → `deploy/scripts/seed-all.sh`** (policy → πολίτες AADE/Taxisnet → registries). Καταργήθηκαν:
   `seed-backends.sh` · `seed-external.sh` · `seed-policy.sh` · `seed-citizens.sh` · `seed-registries.sh`.
3. **Ενιαίο run → `deploy/scripts/run-stack.sh`** (backend→frontend, teardown αντίστροφα). Καταργήθηκαν
   `run-backends.sh` · `run-frontends.sh`. CLI: `run-stack.sh [up|stop] · backend <cmd> · frontend <cmd>`.
4. **Οι γεννήτριες ΜΕΤΑΓΡΑΦΗΚΑΝ Python→shell:** `gen-citizens.sh` + `gen-external.sh` (pure bash+curl, δικό μας
   LCG για determinism, `gen-external.sh` κάνει `source` το `gen-citizens.sh`). Σβήστηκαν τα `.py` + `__pycache__`.
   **Bug που πιάστηκε & διορθώθηκε live:** ο TAB delimiter συμπτυσσόταν (κενό rejectionCode) → US `0x1f`.
5. **END-TO-END LIVE-VERIFIED** (`seed-all.sh 10`, δίκτυο ήδη πάνω): policy idempotent · πολίτες 10/10 ·
   regional/ΛΠΙΣ/bank 10/10 · reserve OK · `show-farmer.sh` consistent (Regional eligibleHa == ΛΠΙΣ officialHa,
   diff=0· IBAN 27 chars). **1ος bulk πολίτης default seed: `449470347 / Ioannis!1966`.**
6. **RUNBOOK + ΟΛΟΙ οι οδηγοί επικαιροποιήθηκαν:** canonical σειρά από το μηδέν (gen-env→network→run-stack→
   seed-all), teardown flow, και αφαίρεση ΟΛΩΝ των stale curated ΑΦΜ/σεναρίων (→ emergent scenarios + `<AFM>` placeholders).

**⚠ ΕΚΚΡΕΜΕΙ ΤΩΡΑ:**
- **Τίποτα δεν έγινε commit** — όλα στο working tree (νέα: seed-all/run-stack/gen-*.sh· deleted: 7 old scripts + .py).
- **Τα running containers είναι ΠΑΛΙΑ builds** (opekepe-backend up ~10h, με το ΓΕΜΑΤΟ `mock.Dataset`). Για να ισχύσει
  το άδειασμα του Dataset χρειάζεται **rebuild**: `./scripts/run-stack.sh backend build && ./scripts/run-stack.sh backend`.

**➡ ΕΠΟΜΕΝΟ (roadmap §8):** commit → μετά **UI/UX** (VITE_MOCK_MODE=false default στα 6 org-portals, αφαίρεση
`mockData.ts`/`auth.ts` dead code, αληθινά logos) → Keycloak prod → Oracle VM.

---

## 0. REPO STRUCTURE (τρέχουσα — unified deploy tree)

```
backends/       6 Go services (opekepe, aade, regional, ministry, bank, euobserver) — ONE Go module
chaincodes/     3 chaincodes (policy / entitlement / subsidy) — module OPEKEPE-HLF/chaincode
deploy/         ΕΝΟΠΟΙΗΜΕΝΟ tree — dev (single-host) & prod (multi-VM) ως MODES των ίδιων αρχείων
                ├── topology.conf      SSOT: 7 orgs (6 + farmers/FarmersMSP)
                ├── lib/               utils/crypto/channel/chaincode/farmer/observability/keycloak.sh
                ├── scripts/           network.sh · run-stack.sh (backends→frontends) · gen-env.sh
                │                      seed-all.sh (ΕΝΙΑΙΟ seed: policy → gen-citizens.sh bulk AADE →
                │                      gen-external.sh bulk γη/ΛΠΙΣ/τράπεζα/απόθεμα) · show-farmer.sh (inspector)
                ├── compose/<org>/     per-org network/backend/frontend.yaml (+ farmers/ = CA-only)
                ├── env/dev/<org>.env  παράγεται από gen-env.sh (από topology.conf)
                ├── org/ · ship/       prod driver (org.sh) + build-and-ship
                └── keycloak/ mock-data/ core.yaml configtx.yaml(generated)
docs/           Οδηγοί (βλ. λίστα κάτω) — ΤΩΡΑ tracked στο git
frontends/      6 org portals + farmer-portal + wallet-extension
fabric-samples/ Fabric binaries (gitignored — εγκατάσταση με ./install-fabric.sh)
memory.md       αυτό το αρχείο (master reference)
roadmap.md      status ανά Plan
```

---

## 1. PROJECT OVERVIEW

Ιδιωτικό permissioned δίκτυο Hyperledger Fabric για τη διαχείριση αγροτικών επιδοτήσεων ΚΑΠ.
Έξι οργανισμοί συνεργάζονται (consortium) + οι **αγρότες** ως self-custody πολίτες (FarmersMSP).
Δύο ροές: **entitlement** (έκδοση δικαιωμάτων, μία φορά/περίοδο ΚΑΠ) και **subsidy** (ΕΑΕ κάθε χρόνο).
Event-driven orchestration: κάθε org backend ακούει chaincode events και αντιδρά αυτόνομα.

**Κατάσταση:** όλα LIVE σε single-host dev· E2E ροή αποδεδειγμένη στο ledger· Keycloak seeded·
farmer self-custody (FarmersMSP) DONE & live-verified.

---

## 2. TECH STACK

- **Hyperledger Fabric v3.0.0**, consensus **SmartBFT** (4 orderers, f=1, quorum=3).
- **Chaincodes:** Go, CCaaS (chaincode-as-a-service), CouchDB world-state, Private Data Collections (PDC).
- **Backends:** Go, `fabric-gateway v1.5.0` SDK, ένα identity ανά org (`backend@<org>`).
- **Frontends:** React 19 + Vite + TypeScript + Tailwind CSS v4, zustand, TanStack Query.
- **Wallet:** Chrome MV3 extension — non-extractable ECDSA P-256 (Web Crypto/IndexedDB).
- **Auth:** (Α) αγρότης = self-custody X.509 (FarmersMSP) · (Β) staff = Keycloak 26 OIDC (realm-per-org).
- **Infra (prod):** Docker Compose ανά VM, **Tailscale/Headscale** mesh VPN (100.64.0.x) — ΟΧΙ WireGuard.

---

## 3. ORGANIZATIONS & ROLES

| # | Org | MSP ID | ip (prod) | Ρόλος |
|---|---|---|---|---|
| 1 | OPEKEPE | OpekepeMSP | 10.10.0.10 | orchestrator, ΛΠΙΣ owner, gateway peer, farmer offline-signing |
| 2 | AADE | AAADEMSP | 10.10.0.20 | φορολογική επαλήθευση |
| 3 | Regional | RegionalMSP | 10.10.0.30 | γη (Regional Land DB) |
| 4 | Ministry | MinistryMSP | 10.10.0.40 | escalation + national allocation |
| 5 | Bank | BankMSP | 10.10.0.50 | εκτέλεση πληρωμής |
| 6 | EUObserver | EUObserverMSP | 10.10.0.60 | read-only audit (observer) |
| 7 | **Farmers** | **FarmersMSP** | 10.10.0.70 | **citizen / client-only** (CA + MSP μόνο, no peer/orderer) |

- 4 orderer orgs (opekepe, aade, regional, ministry) → SmartBFT consenters 1-4.
- **FarmersMSP = client-only** (`role=citizen`): οι αγρότες δεν τρέχουν peers· είναι Application org
  ώστε τα μέλη τους να έχουν Writers rights και να υποβάλλουν tx (υπογράφοντας ΟΙΔΙΟΙ).

---

## 4. CHAINCODES

Channel: **`subsidychannel`**. Chaincodes: `policy-chaincode`, `entitlement-chaincode`, `subsidy-chaincode`.
Endorsement policies (deploy/lib/chaincode.sh): `POL=AND(Opekepe,Ministry)`,
`ENT=OR(Opekepe,AADE,Regional,Ministry)`, `SUB=OR(Opekepe,AADE,Regional,Ministry,Bank)`.

### 4.1 policy-chaincode
| Contract | Function | Endorser | Event |
|---|---|---|---|
| PolicyContract | CreatePolicy / UpdatePolicy | AND(Opekepe,Ministry) | POLICY_CREATED / POLICY_UPDATED |
| PolicyContract | GetActivePolicy / GetPolicyByVersion / ListPolicyVersions / GetPolicyHistory | query | — |

State: `POLICY::{version}`, `POLICY::ACTIVE`. Τα άλλα chaincodes διαβάζουν policy απευθείας
(`GetState("POLICY::ACTIVE")`) — ίδιο World State, χωρίς cross-chaincode call.
**KAP penalty:** ≤3% καμία, 3-20% μείωση=διαφορά, 20-50% ποινή 1×, >50% αποκλεισμός·
`BES = min(declared,validated) × entitlementValue × (1-penalty)`.

### 4.2 entitlement-chaincode
| Contract | Function | Endorser | Event |
|---|---|---|---|
| FarmerContract | RegisterFarmer / DeactivateFarmer | OPEKEPE | FARMER_REGISTERED |
| FarmerContract | GetFarmer / GetFarmerByFabricID | query | — |
| EntitlementRequestContract | SubmitEntitlementRequest | OPEKEPE | ENTITLEMENT_REQUEST_SUBMITTED |
| EntitlementVerificationContract | RecordFarmerVerification | AADE | FARMER_VERIFIED |
| EntitlementVerificationContract | RecordRegionalLandData | Regional | REGIONAL_LAND_RECORDED |
| EntitlementVerificationContract | RecordLPISConfirmation | OPEKEPE | LAND_VERIFIED |
| EntitlementAllocationContract | ApproveNationalAllocation | Ministry | NATIONAL_ALLOCATION_APPROVED |
| EntitlementIssuanceContract | IssueEntitlements | AND(Opekepe,Ministry) | ENTITLEMENTS_ISSUED |
| EntitlementQueryContract | GetFarmerEntitlements / GetEntitlementHistory / QueryEntitlementRequests (2026-07-18, rich query για τη λίστα των aade/regional οθονών) / **GetFarmerParcels** (2026-07-19, per-farmer αγροτεμάχια από Regional PDC, βλ. §7 CHECKPOINT §Β) | query | — |

State: `ENT_REQ::` · `ENT_VERIFY::{requestId}::{FARMER|LAND_REGIONAL|LAND}` · `ENT_ALLOC::` ·
`ENT::{farmerId}::{kapPeriod}::{index}` · `ENT_SUMMARY::`.
PDC: `entitlement-opekepe-aade-collection` (tax), `entitlement-opekepe-regional-collection` (geo).

### 4.3 subsidy-chaincode
| Contract | Function | Endorser | Event |
|---|---|---|---|
| ApplicationContract | **RegisterApplication** | **OPEKEPE ή FarmersMSP** (self-custody + afm-bind) | APPLICATION_SUBMITTED |
| ApplicationContract | ValidateCompleteness / CancelApplication | OPEKEPE | APPLICATION_COMPLETE / _CANCELLED |
| ApplicationContract | GetApplicationStatus | query | — |
| ValidationContract | RecordTaxValidation | AADE | TAX_VALIDATED |
| ValidationContract | RecordRegionalLandValidation | Regional | REGIONAL_LAND_VALIDATED |
| ValidationContract | RecordLPISValidation / CollectAuthorityValidations | OPEKEPE | LAND_VALIDATED / ALL_VALIDATIONS_COMPLETE |
| EligibilityContract | AssessEligibility / CalculateEligibleAmount | OPEKEPE (+Ministry αν escalation) | ELIGIBILITY_ASSESSED |
| ApprovalContract | EvaluateApprovalPolicy / FinalizeApprovalDecision | OPEKEPE ή AND(Opekepe,Ministry) | APPLICATION_APPROVED / _REJECTED |
| PaymentContract | IssuePaymentOrder | OPEKEPE | PAYMENT_ORDER_ISSUED |
| PaymentContract | RecordPaymentExecution | Bank | PAYMENT_COMPLETED / _FAILED |
| AuditContract | GetApplicationHistory / QueryApplicationsByStatus / QueryByFarmer / QueryByScheme | query | — |

State: `APPLICATION::` · `VALIDATION::{id}::{TAX|LAND_REGIONAL|LAND_LPIS|LAND}` · `ELIGIBILITY::` ·
`DECISION::` · `PAYMENT_ORDER::` · `PAYMENT_RECORD::`.
PDC: `opekepe-aade-collection` (tax), `opekepe-regional-collection` (land), `opekepe-bank-collection` (πλέον **αχρησιμοποίητο** — βλ. κάτω).
**Εξωτερικά μητρώα → per-org Postgres (2026-07): κάθε αρχή έχει δική της βάση (`backends/internal/store` + `deploy/compose/<org>/database.yaml`)** αντί για το compiled-in `mock.Dataset`: AADE=tax, Regional=κτηματολόγιο, OPEKEPE=ΛΠΙΣ, Bank=core banking, Ministry=εθνικό απόθεμα (**και τα 5 live-verified**). Provisioning: **αποκλειστικά μέσω admin API κάθε αρχής (own realm token), ΠΟΤΕ raw SQL/mock browser** — `deploy/scripts/seed-all.sh` (ένα entrypoint: policy → bulk πολίτες → registries, βλ. §9). **ΑΛΛΑΓΗ 2026-07-15:** οι 7 curated demo αγρότες ΑΦΑΙΡΕΘΗΚΑΝ τελείως — το compiled-in `mock.Dataset` (`backends/internal/mock/data.go`) **άδειασε**, οπότε το boot-time auto-seed (`backends/internal/store/seed.go`) δεν γράφει πλέον τίποτα· ΟΛΑ τα test data έρχονται τώρα από τα bulk scripts (κάθε αγρότης ξεκινά από πραγματική Taxisnet ταυτότητα). Το `mock.Dataset`/`Lookup` κρατήθηκαν κενά μόνο για compile (no-DB fallback = "not found"). **IBAN βγήκε τελείως από το `IssuePaymentOrder`**: η εντολή φέρει μόνο ΑΦΜ+ποσό, η Τράπεζα βρίσκει τον λογαριασμό στο δικό της `bank-db` με ΑΦΜ (data sovereignty· ο ΟΠΕΚΕΠΕ δεν αγγίζει τραπεζικά δεδομένα).
**ΝΕΟ (self-custody):** το `RegisterApplication` δέχεται **FarmersMSP** creator και επιβάλλει
`app.FarmerID == cert.attr.afm` (ο αγρότης δεν υποβάλλει ποτέ για ΑΦΜ τρίτου). ValidateCompleteness/Cancel
παραμένουν **OpekepeMSP-only**.

---

## 5. FLOWS

**5.1 Policy:** Admin ετοιμάζει κανόνες ΚΑΠ off-chain → `CreatePolicy/UpdatePolicy` (AND Opekepe+Ministry)
→ `POLICY::{version}` + `POLICY::ACTIVE`. Τα άλλα chaincodes διαβάζουν τη νέα policy στο επόμενο tx.

**5.2 Entitlement (μία φορά/ΚΑΠ):** SubmitEntitlementRequest (OPEKEPE) → ΠΑΡΑΛΛΗΛΑ:
RecordFarmerVerification (AADE, PDC tax) + RecordRegionalLandData (Regional, PDC geo) →
RecordLPISConfirmation (OPEKEPE cross-check LPIS) → ApproveNationalAllocation (Ministry, +25% YOUNG) →
IssueEntitlements (AND Opekepe+Ministry) → N entitlements + summary.

**5.3 Subsidy (ΕΑΕ/χρόνο):**
`RegisterApplication` (**αγρότης self-custody** ή OPEKEPE seed) → ValidateCompleteness (OPEKEPE) →
ΠΑΡΑΛΛΗΛΑ: RecordTaxValidation (AADE) + RecordRegionalLandValidation (Regional) →
RecordLPISValidation (OPEKEPE) → CollectAuthorityValidations → AssessEligibility (cross-cc call →
GetFarmerEntitlements) → CalculateEligibleAmount (KAP penalty) → EvaluateApprovalPolicy +
FinalizeApprovalDecision (escalation >threshold → +Ministry) → IssuePaymentOrder (ΑΦΜ+ποσό, ΧΩΡΙΣ IBAN) →
RecordPaymentExecution (Bank) → PAYMENT_COMPLETED. Ο orchestrator (OPEKEPE backend) οδηγεί όλες τις
ενδιάμεσες μεταβάσεις αντιδρώντας στα events.

---

## 6. OFF-CHAIN COMPONENTS

- **Backends (Go):** ένα ανά org. Κάθε ένα συνδέεται ως `backend@<org>` (δικό του MSP), κάνει reads
  «μέσα από τα μάτια του org του», και εκθέτει REST (`internal/httpapi`, port 8090). Ο **OPEKEPE**
  backend είναι επιπλέον **orchestrator** (event listeners) + host του **farmer self-custody surface**
  (offline-signing gateway + enroll proxy — βλ. §7).
- **Frontends:** 6 org portals (staff, Keycloak) + farmer-portal (self-custody) + wallet-extension.
- **Mock external systems:** Mock Tax (AADE), Regional Land DB, Mock LPIS (OPEKEPE), National Reserve
  (Ministry), Core Banking (Bank) — υλοποιημένα ως mock data/handlers στα backends.

---

## 7. WALLET & AUTH

### 7α. Αγρότης — self-custody (FarmersMSP) · Γ2 / A3.2 · **DONE & live-verified**
- Ο αγρότης έχει **πραγματική Fabric ταυτότητα** κάτω από ξεχωριστό **FarmersMSP** και **υπογράφει ΟΙΔΙΟΣ**
  τα transactions του. Ιδιωτικό κλειδί: ECDSA P-256 στο **wallet-extension**, ζει ΜΟΝΟ εκεί — **extractable**
  πλέον (§7α') αλλά **κρυπτογραφημένο at rest με passphrase** (§7α''), ποτέ σε plaintext file/backup χωρίς αυτό.
- **Onboarding (production-like):** Taxisnet OAuth (AADE, port 8182) → αίτηση εγγραφής → υβριδική έγκριση
  ΟΠΕΚΕΠΕ (auto αν compliant, αλλιώς staff queue) → email Mailpit με link + plaintext secret →
  enroll (`/enroll?afm=`) με χειροκίνητη εισαγωγή ΑΦΜ+secret → wallet CSR → farmers-CA cert → PIN/WebAuthn.
- **Είσοδος:** wallet unlock (PIN ή WebAuthn), session 30min — όχι επανάληψη Taxisnet για νέα ΚΑΠ περίοδο.
- **CORS gotcha:** το SPA (:8181) κάνει `fetch` τα `/oauth/token` + `/oauth/userinfo` στον IdP (:8182) — cross-origin.
  Το AADE OAuth backend στέλνει CORS headers **μόνο** για registered client origins (από τα redirect URIs) +
  απαντά preflight (OPTIONS). Χωρίς αυτό ο browser έριχνε «Failed to fetch». (`backends/internal/oauth/oauth.go`
  → `cors()`/`originAllowed()`). authorize/login = navigations, δεν θέλουν CORS.
- Dev seed: `POST /api/admin/seed/registration` (αντί CLI `register-ca`).
- **Offline-signing** (ο browser δεν είναι native gateway client): OPEKEPE backend κρατά gRPC στο
  `peer0.opekepe`, χτίζει proposal με την ταυτότητα του αγρότη, ο αγρότης υπογράφει **2 φορές**
  (proposal + transaction envelope, low-S DER), το backend κάνει endorse/submit. Creator στο block = αγρότης.
- **Trustless:** το wallet **αποκωδικοποιεί & επαληθεύει** το proposal (minimal protobuf) ΠΡΙΝ υπογράψει —
  αρνείται αν creator≠self / MSP≠FarmersMSP / fn≠RegisterApplication / AFM mismatch.
- Endorsement policy **δεν άλλαξε** (οι αγρότες δεν endorse-άρουν· ο peer0.opekepe endorse-άρει).
- Αρχεία: `backends/internal/fabric/offline.go`, `backends/opekepe/farmer_gateway.go`,
  `frontends/wallet-extension/src/{der,protobuf}.js`, `frontends/farmer-portal/src/api/wallet.ts`.
  **Πλήρης οδηγός: docs/09. FARMER SELF-CUSTODY.md** · **docs/10. FARMER REGISTRATION.md**
- **MV3 wallet gotchas (διορθωμένα):**
  1. Το unlock-session ΔΕΝ ζει σε μεταβλητή μνήμης — ο service worker σκοτώνεται μετά ~30s
     και θα έχανε το «κλείδωμα»/session. Persist σε **`chrome.storage.session`** (`src/lock.js`,
     όλες οι lock συναρτήσεις πλέον async + awaited στο `background.js`).
  2. Ο πρώτος message που ξυπνά κοιμισμένο worker μπορεί να χαθεί → `setPin` έκανε timeout.
     `content.js` → `sendToBackground()` με per-try timeout + **retry μία φορά** (ops idempotent).
  3. WebAuthn στο βήμα PIN «κρεμούσε» σε Linux/dev χωρίς platform authenticator. Τώρα
     `isUserVerifyingPlatformAuthenticatorAvailable()` gate + `authenticatorAttachment:'platform'`
     + `timeout` → γρήγορη/καθαρή αποτυχία (τα βιομετρικά είναι προαιρετικά, PIN = primary).
  4. Popup «Κλείδωμα Wallet» = τερματίζει το unlocked window (ΔΕΝ σβήνει ταυτότητα· αυτό = «Εκκαθάριση»).
  - **Το extension είναι unpacked** → μετά από αλλαγές: chrome://extensions → Reload + reload της σελίδας.

### 7α´. Wallet recovery ("lost device") + encrypted backup · **DONE**
- **Πρόβλημα:** το ιδιωτικό κλειδί ζει ΜΟΝΟ στο IndexedDB της επέκτασης — χαμένη συσκευή/καθαρισμός
  browser/απεγκατάσταση = μόνιμη απώλεια δυνατότητας υπογραφής. Το on-chain ιστορικό/δικαιώματα/ΕΑΕ
  ΔΕΝ κινδυνεύουν όμως (είναι keyed by ΑΦΜ, όχι by cert) — μόνο η *δυνατότητα νέας υπογραφής* χανόταν.
- **Λύση 1 — encrypted full-wallet backup (πρωτεύον μονοπάτι, προληπτικό):**
  `crypto.js` → `generateKeyPair` πλέον **extractable:true** (private key PKCS8-exportable). Νέο
  `keystore.js`: `deriveKeyFromPassphrase` (PBKDF2-SHA256, 600k iterations) → AES-GCM-256,
  `exportEncryptedKeystore`/`importEncryptedKeystore` — export ΟΛΟΚΛΗΡΟΥ wallet (private+public key+cert)
  σε ένα portable JSON blob, **ξεχωριστό export passphrase** (ΟΧΙ το 4ψήφιο PIN — `lock.js` δεν
  άλλαξε καθόλου). Popup UI: «Αντίγραφο ασφαλείας / Μεταφορά σε άλλη συσκευή» (Export/Import). Ίδιο
  αρχείο = migration σε νέα συσκευή χωρίς κανένα re-enroll.
- **Λύση 2 — recovery-request flow (fallback, όταν ΔΕΝ υπάρχει backup):**
  1. Chaincode: `FarmerContract.ReactivateFarmer` (συμμετρικό στο ήδη υπάρχον `DeactivateFarmer`,
     μόνο OpekepeMSP) + νέο `getFarmerActiveStatus` cross-chaincode helper (subsidy→entitlement) που
     **fail-closed** γκειτάρει το `RegisterApplication` self-custody path: deactivated farmer's key
     δεν μπορεί πλέον να υποβάλει ΕΑΕ (έκλεισε και ένα προϋπάρχον κενό — το `DeactivateFarmer` δεν
     έκοβε στην πράξη τίποτα πριν).
  2. Backend `POST /api/farmer/recovery-request` (`backends/opekepe/recovery.go`) — ίδιο
     Taxisnet-authenticated verification με την εγγραφή, αλλά **μόνο για ήδη `RegEnrolled` ΑΦΜ**
     (πρώτη εγγραφή παραμένει `/register`). On success: `DeactivateFarmer` άμεσα (κλείνει το παλιό
     write-path σε ταχύτητα Fabric-commit, χωρίς CRL/config-update) → νέο `FarmerCARegister` secret
     (ίδιο FabricID `farmer_<afm>`) → email (`mail.SendRecoveryApproved`). `onEnrolled` (`api.go`) πλέον
     καλεί `ReactivateFarmer` αντί για `MarkEnrolled` όταν το ΑΦΜ ήταν ήδη `RegEnrolled` (re-enroll μετά
     recovery, ΟΧΙ πρώτη εγγραφή).
  3. Farmer-portal: νέες σελίδες `/recover` → `/recover/confirm` → `/recover/approved` → `/enroll`.
     Το OAuth redirect_uri του Taxisnet-mock IdP είναι server-side whitelisted (`backends/internal/oauth`)
     σε ΕΝΑ μόνο `/register/callback` ανά environment· η ροή recovery μοιράζεται το ΙΔΙΟ callback και
     διακλαδίζεται μέσω ενός sessionStorage `oauth_intent` flag (`api/oauth.ts`:
     `setOAuthIntent`/`getOAuthIntent`/`clearOAuthIntent`) που διαβάζεται στο `RegisterCallback.tsx`
     μετά το token exchange. Entry point: `Login.tsx` όταν η επέκταση δεν έχει καμία ταυτότητα
     («Ανάκτηση πρόσβασης» δίπλα στο «Εγγραφή νέου χρήστη»).
- **Deferred (καταγράφηκε ρητά στο `tests/BUGS.md`):** network-wide CA CRL / MSP config-update
  revocation enforcement — μεγάλο, governance-touching lift· το per-transaction `Active` gate καλύπτει
  το πρακτικό ρίσκο (χαμένο/κλεμμένο key δεν μπορεί να κάνει τίποτα ουσιαστικό) με πολύ μικρότερο blast radius.

### 7α''. Private key encrypted at rest με passphrase (PIN = re-auth only) · **DONE, ΕΚΚΡΕΜΕΙ live verify**
- **Μοντέλο (2026-07-18, η' συνεδρία):** ΤΡΙΑ επίπεδα storage στο `storage.js` (IndexedDB):
  `PUBLIC_KEY_ID` (μόνιμο, unencrypted CryptoKey) · `PENDING_PRIVATE_KEY_ID` (προσωρινό plaintext
  CryptoKey, ζει ΜΟΝΟ ανάμεσα σε CSR generation και το πρώτο `SET_PASSPHRASE` στο setup screen) ·
  `PRIVATE_KEY_ENVELOPE_ID` (μόνιμο, PBKDF2-SHA256 600k iter → AES-GCM-256 ciphertext — η πραγματική
  at-rest προστασία). `isWalletReady()` = true όταν (envelope ή pending) + cert υπάρχουν.
- **Session cache (νέο, `lock.js`):** `hasCachedKey()`/`cacheKey()`/`getCachedKey()`/`clearCachedKey()`
  πάνω σε **`chrome.storage.session`** (memory-only, ΟΧΙ module variable — MV3 service worker
  eviction ~30s idle σβήνει JS μεταβλητές, ίδιο gotcha με το PIN window §7α). Το decrypted PKCS8 μένει
  εκεί μέχρι κλείσιμο browser ή `CLEAR_WALLET` — `lockSession()` (Κλείδωμα-κουμπί/30-min λήξη) **ΔΕΝ**
  το αγγίζει, ρητά test-pinned.
- **`getStatus().needsPassphrase`** = `!hasCachedKey()`. Το `popup.js::route()` το ελέγχει ΠΡΙΝ το
  απλό "locked" (PIN-only) screen, ώστε να μη δείχνεται ποτέ μπερδεμένο PIN prompt όταν λείπει το κλειδί
  από το cache — δείχνει ξεχωριστό "needs-passphrase" screen. Defensive backstop σε
  `handleUnlock`/`handleUnlockWithPassphrase` (background.js) για robustness.
- **Νέα message types:** `SET_PASSPHRASE` (πρώτη φορά, μετά το CSR) / `UNLOCK_WITH_PASSPHRASE` (μετά
  restart browser). `handleSignFabric`/`handleExportFullBackup` διαβάζουν το κλειδί από το session
  cache (`getUnlockedPrivateKey()`), όχι απευθείας από storage.
- **`keystore.js`** έγινε καθαρό crypto module (μηδέν εξάρτηση από storage.js/`chrome.*`) — shared
  `encryptBytes`/`decryptBytes` helpers τα χρησιμοποιούν ΚΑΙ το at-rest envelope ΚΑΙ το προϋπάρχον
  full-backup file format (§7α'), καμία duplicate PBKDF2/AES-GCM λογική.
- **Ρητά αποδεκτό trade-off:** κανένα migration path για wallets ήδη εγγεγραμμένα με το παλιό plaintext
  format — χρειάζονται `CLEAR_WALLET` + re-enroll/re-import (π.χ. ο test farmer AFM 900000005).
- **Αρχεία:** `frontends/wallet-extension/src/{keystore,storage,lock}.js`, `background.js`,
  `popup.{html,js}`. Tests: `tests/unit/frontend/wallet-extension/{storage,lock,keystore}.test.ts`
  (119/119 πράσινα). Πλάνο: `~/.claude/plans/frolicking-gliding-oasis.md`. Detail: `tests/BUGS.md`
  η' entry + open item #12 (live browser verification εκκρεμεί).

### 7β. Staff — Keycloak OIDC (org portals)
- Realm-per-org (6 realms), OIDC Authorization Code + PKCE. Το backend κάθε org επαληθεύει JWT του
  ΔΙΚΟΥ του realm· η υπογραφή του ledger γίνεται από το **OrgMSP** (managed identity, Model B).
- Dev: seeded staff users + live password-grant OK. Prod: TLS/HTTPS + real domains (εκκρεμεί).

---

## 8. ROADMAP (status)

| Plan / Βήμα | Status |
|---|---|
| 1 Data Models · 2 Chaincode Skeleton · 3 Network Config | ✅ DONE |
| 4 Entitlement · 4.5 Policy · 5 Subsidy chaincodes | ✅ DONE |
| 6 Backends (6 orgs) | ✅ DONE |
| 7 Portals (6 org + farmer) + wallet-extension | ✅ DONE |
| 10 Production Infra (Tailscale/Headscale) | ✅ DONE |
| Unified deploy/ tree (dev+prod modes) | ✅ DONE — LIVE (single-host) |
| Keycloak SSO (dev) | ✅ SEEDED & FUNCTIONAL |
| E2E flow (dev) | ✅ PROVEN LIVE (PAYMENT_COMPLETE στο ledger) |
| **Farmer authentication (FarmersMSP self-custody)** | ✅ **DONE & live-verified (2026-07-12)** |
| **Wallet (real CSR + offline signing)** | ✅ **DONE & live-verified (2026-07-12)** |
| **UI/UX + λειτουργικά κουμπιά (real logos)** | 🔜 ΕΠΟΜΕΝΟ |
| Keycloak σε prod (TLS + real domains) | TODO |
| Oracle VM (Nginx SSL + δημόσιο farmer-portal) | TODO |
| Plan 8 formal E2E σενάρια · Plan 9 demo/thesis | TODO |

Σειρά υλοποίησης εκκρεμών: **UI/UX → Keycloak prod → Oracle VM → rest**.

---

## 9. QUICK RUN (single-host dev)

```bash
./install-fabric.sh                          # μία φορά: fabric-samples/bin
cd deploy
./scripts/network.sh up                      # crypto (7 orgs incl farmers) + genesis + chaincodes
./scripts/run-stack.sh                       # ΕΝΙΑΙΟ: 6 backends + Keycloak → μετά 7 portals (σωστή σειρά)
./scripts/seed-all.sh                        # ΕΝΙΑΙΟ seed: policy + 100 bulk πολίτες + external registries
                                              # (σωστή σειρά: policy → AADE/Taxisnet → γη/ΛΠΙΣ/τράπεζα/απόθεμα, idempotent)
# ./scripts/seed-all.sh 250                  # ίδιο με 250 πολίτες
# ./scripts/show-farmer.sh <afm>             # dump δεδομένων ενός αγρότη σε όλα τα συστήματα
# farmer registration test (emails στο Mailpit :8025):
# → http://localhost:8181/register  (Taxisnet: ΑΦΜ + per-user κωδικός από deploy/.taxisnet-citizens)
# teardown: ./scripts/network.sh down --clean
```
Λεπτομέρειες ανά βήμα: `docs/`. Ports (dev): CA 7054+i·1000, peer 7051+i·1000, couch 5984+i,
backend 8090+i, portal 8175+i (farmers = CA-only, host 13054).

---

## 10. DOCS INDEX (docs/)
- **00. ARCHITECTURE & GETTING STARTED** — δομή + πλήρης σειρά εκτέλεσης.
- **01. POLICY CHAINCODE** / **03. ENTITLEMENT CHAINCODE** / **04. SUBSIDY CHAINCODE** — business logic.
- **02. FARMER ENROLLMENT** — FarmersMSP CA enrollment (legacy staff path).
- **10. FARMER REGISTRATION** — Taxisnet OAuth, hybrid approval, Mailpit, PIN/WebAuthn (ΝΕΟ).
- **05. SEED & QUERY** — network up, seed data, CouchDB/terminal queries.
- **06. BACKENDS** — 6 event-driven Go services.
- **08. PORTALS** — 6 org portals + farmer portal.
- **09. FARMER SELF-CUSTODY (FarmersMSP)** — πλήρης οδηγός + ordered run steps (ΝΕΟ).

---

## 12. ΠΡΟΑΙΡΕΤΙΚΟ (on-hold) — Κυβερνητικό redesign των 6 org-portals

> **Κατάσταση: ΟΧΙ προτεραιότητα τώρα.** Συμφωνήθηκε σχέδιο στις 2026-07-18, αποθηκεύεται εδώ για
> όταν ο χρήστης το ζητήσει ρητά — ΔΕΝ ξεκινάει μόνο του. Πλήρες σκεπτικό/ανάλυση επίσης σε
> auto-memory `gov_portal_redesign_plan.md`.

**Πρόβλημα (verified live στον κώδικα 2026-07-18):** τα 6 org-portals (opekepe/aade/regional/
ministry/bank/observer) είναι **byte-identical scaffold templates** — ίδιο `index.css` (Inter font,
Tailwind slate `#f8fafc`/`#0f172a` defaults), ίδιο generic split-hero-gradient `Login.tsx`, ίδιο
`Card.tsx` (`bg-white rounded-xl shadow-sm`) — μόνο το accent χρώμα διαφέρει ανά org. Κλασικό
"AI-generated SaaS" look. Το `public/icons.svg`/`favicon.svg` σε κάθε portal είναι ΚΥΡΙΟΛΕΚΤΙΚΑ
scaffold leftovers (Bluesky icon sprite + μοβ Vite-placeholder `fill="#863bff"`) — κανένα πραγματικό
λογότυπο οργανισμού. **Καλή είδηση:** το in-app `components/logos/OrgLogo.tsx` (custom SVG λογότυπα
ΟΠΕΚΕΠΕ/ΑΑΔΕ/Περιφέρεια/Υπουργείο/Τράπεζα/EU-Observer) είναι ήδη καλής ποιότητας και shared/identical
με το farmer-portal — δεν χρειάζεται δουλειά εκεί.

**Σχέδιο όταν ξεκινήσει:**
1. **Πραγματικά επίσημα λογότυπα/σήματα** (ΟΧΙ custom-drawn) — sourcing από επίσημες πηγές:
   ΟΠΕΚΕΠΕ (opekepe.gr), ΑΑΔΕ (aade.gr), Υπ. Αγροτικής Ανάπτυξης (minagric.gr), επίσημο **EU emblem**
   (europa.eu vector kit, ελεύθερη επαναχρησιμοποίηση), gov.gr/Ελληνική Δημοκρατία wordmark. Για
   Περιφέρεια και Τράπεζα χρειάζεται πρώτα απόφαση χρήστη ποια συγκεκριμένη (π.χ. μία πραγματική
   Περιφέρεια ή γενικό ΕΝΠΕ· stand-in τράπεζα).
2. **Κοινή θεσμική γραμματική** = gov.gr Design System (`@digigov/css` 2.4.2) + ECL (`@ecl/preset-ec`
   5.0.1, μόνο για το EU emblem στο observer-portal) ως shared shell: header emblem+wordmark,
   breadcrumbs, footer gov.gr πρότυπο, Roboto/Commissioner font, `#003375` βάση χρώμα (Roboto = ρητή
   εξαίρεση στη λίστα απαγορευμένων generic fonts, μόνο υπό gov.gr DS adoption — βλ. auto-memory
   `design_skills_stack.md`).
3. **Διαφοροποίηση ανά org μέσα σε αυτή τη γραμματική**: το οργανωσιακό χρώμα γίνεται δευτερεύον
   accent (κουμπιά/active-nav/badges), όχι ολόκληρη ταυτότητα όπως τώρα — ώστε τα 6 να μοιάζουν
   "αδέρφια από την ίδια κυβέρνηση" αντί για άσχετα SaaS με διαφορετικό χρώμα.
4. **Pipeline εκτέλεσης**: `frontend-design` (ground rules/entry) → `ui-ux-pro-max` (CSV
   style/palette query) → `impeccable` (craft/audit/polish ανά σελίδα) → `vercel-web-design-guidelines`
   (τελικό QA).

**Χρόνος (εκτίμηση):** όχι 6× ίδιο κόστος. Το 1ο portal (πρόταση: ΟΠΕΚΕΠΕ, το πιο σύνθετο/5 admin
σελίδες) κουβαλάει τη βαριά δουλειά — shared shell + λογότυπα sourcing (κοινό υλικό για όλα). Τα
επόμενα 5 = προπαγάνδα shell + αλλαγή accent + λιγότερες σελίδες το καθένα → πολύ πιο γρήγορα.
Δομή "1 βαρύ + 5 ελαφριά", όχι "6× το ίδιο".

**Test impact (αν η αλλαγή μείνει ΜΟΝΟ οπτική/appearance):**
- Chaincode/backend unit+integration, security/static (Go): **ανεπηρέαστα** (μηδέν Go αλλάζει).
- Frontend vitest unit + regression (`format`/`oauth-state`/`wallet-installed`/`hasPendingEntitlementRequest`,
  `eae_duplicate_year`/`status_normalization`): **ανεπηρέαστα**, verified — όλα farmer-portal hooks/utils,
  καμία εξάρτηση από org-portal components.
- **E2E Playwright aade/regional**: **ΝΑΙ, χρειάζονται ξανά-τρέξιμο** αν αλλάξουν DOM/selectors σε
  login/nav (μόνα 2 από τα 6 org-portals με real specs σήμερα· opekepe/ministry/bank/observer
  τρέχουν με 0 tests — τίποτα να σπάσει εκεί, ξεχωριστό known gap, βλ. `tests/BUGS.md` item #5).
- `npm audit`: μόνο αν προστεθεί νέο dependency (π.χ. `@digigov/css`).
- Smoke test: ναι, μετά από κάθε rebuild+redeploy (τυπικό βήμα ούτως ή άλλως).
- Συμπέρασμα: **targeted re-run**, όχι πλήρες test-suite re-run.

---

## 11. NOTES / GOTCHAS
- **container ports role-standard** και στα δύο modes → genesis block byte-identical dev↔prod.
- **collect (build-and-ship) αβγαίνει σε private keys** (`*_sk`/`*.key`) — ποτέ δεν φεύγουν από org.
- **Fabric απορρίπτει high-S signatures** → το wallet κάνει low-S normalization + DER (der.js).
- **Web Crypto SHA-256 internal** → το wallet υπογράφει RAW bytes (όχι το digest) για να μη γίνει double-hash.
- **down --clean** διατηρεί το `deploy/organizations/` (papadooo-owned)· καθαρίζει μόνο τα subdirs.
  ΜΗΝ σβήνεις όλο το `organizations/` (το docker το ξαναφτιάχνει ως root → permission denied στο up).
- **fabric-samples/** gitignored — ο κάθε dev το εγκαθιστά με `./install-fabric.sh`.
- **Seeding (2026-07-15, αναθεωρημένο):** `seed-all.sh` είναι ΤΟ ΕΝΙΑΙΟ, ΑΥΤΟΤΕΛΕΣ entrypoint — τρέχει inline
  με σωστή λογική σειρά: **(1) policy CAP-2026-v1** (on-chain, μέσω OPEKEPE `/api/admin/seed/policy`) → **(2)**
  `gen-citizens.sh` (bulk AADE/Taxisnet) → **(3)** `gen-external.sh` (bulk γη/ΛΠΙΣ/τράπεζα/απόθεμα, ίδιο ΑΦΜ set
  λόγω κοινού `--seed=20260715`). Δικαιώματα/ΕΑΕ ΔΕΝ seed-άρονται — τα υποβάλλει ο ίδιος ο αγρότης (self-custody).
  **Καταργήθηκαν (merged/deleted):** `seed-backends.sh` (curated 7 on-chain) + `seed-external.sh` (raw-SQL) +
  `seed-policy.sh` + `seed-citizens.sh` + `seed-registries.sh` — ΟΛΑ ενσωματώθηκαν στο `seed-all.sh` (μόνο οι
  γεννήτριες `gen-citizens.sh`/`gen-external.sh` έμειναν). **Οι 7 curated έφυγαν τελείως** και από το compiled-in
  `mock.Dataset` (data.go άδειασε), άρα δεν ξαναεμφανίζονται στο boot auto-seed.
- **Scripts consolidation (2026-07-15):** τα `run-backends.sh` + `run-frontends.sh` ΕΝΩΘΗΚΑΝ στο **`run-stack.sh`**
  (σβήστηκαν τα δύο παλιά). Bring-up με σωστή σειρά **backends → frontends** (τα portals proxy-άρουν /api στο
  backend, άρα backend πρώτα)· teardown αντίστροφα. CLI: `run-stack.sh` (up all) · `stop`/`down` · και πλήρης
  πρόσβαση στα επιμέρους με prefix `run-stack.sh backend <cmd>` / `run-stack.sh frontend <cmd>` (build/stop/logs/local).
- **Shell generators (2026-07-15):** `gen-citizens.py`/`gen-external.py` → **bash** (`gen-citizens.sh`/`gen-external.sh`,
  pure bash+curl· δικό μας glibc-style LCG για determinism· `gen-external.sh` κάνει `source` το `gen-citizens.sh`
  για το `generate_citizens`). **GOTCHA:** τα records ΔΕΝ χρησιμοποιούν TAB — ο `IFS=$'\t' read` **συμπτύσσει**
  consecutive tabs (tab = IFS-whitespace) και χάνει κενά πεδία (π.χ. κενό rejectionCode) → column shift. Λύση:
  delimiter **US `0x1f`** (non-whitespace, δεν συμπτύσσεται). Πιάστηκε μόνο σε live τρέξιμο, όχι σε `bash -n`.
- **Σειρά από το μηδέν / μετά από `down --clean`** (δες RUNBOOK box): `gen-env.sh` (ΜΙΑ ΦΟΡΑ / topology change· τα
  `env/dev/*.env` είναι committed, ΔΕΝ σβήνονται) → `network.sh up` → `run-stack.sh` → `seed-all.sh`. Το `down`
  σβήνει τα Postgres volumes → `seed-all.sh` ΠΑΝΤΑ ξανά. **Rebuild backends** για να ισχύσει αλλαγή Go: `run-stack.sh backend build`.
