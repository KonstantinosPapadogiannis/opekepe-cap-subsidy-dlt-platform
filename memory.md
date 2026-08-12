# OPEKEPE-HLF — Master Reference

> **Πτυχιακή:** «Σχεδιασμός & Υλοποίηση Ιδιωτικού Δικτύου Blockchain για την Αποκεντρωμένη
> Διαχείριση Δημόσιων Επιδοτήσεων». Production-grade, όχι demo. Δύο φοιτητές: Kostas + συνεργάτιδα.
>
> **Τελευταία ενημέρωση:** 2026-07-28 (κζ' συνεδρία) — **η επεξεργασία ΕΑΕ ήταν σπασμένη από την πρώτη
> μέρα**: το πορτοφόλι αρνιόταν να υπογράψει πρόταση χωρίς `farmerId` στο φορτίο, άρα κανένα αίτημα
> επεξεργασίας δεν έφτανε ποτέ στον διακομιστή. Μαζί: δήμος + κατηγορία γης πλέον on-chain και
> αυτόματα από το μητρώο, ο ψεύτικος wallet των E2E σταμάτησε να υπογράφει τυφλά, τα subsidy specs
> ήταν σιωπηλά idempotent. Commit `be8cd73`, pushed. Δες **CHECKPOINT 2026-07-28 (κζ')** αμέσως κάτω.
> Προηγ. checkpoint 2026-07-25 (κστ' SSE cross-portal sync) πιο κάτω· ενδιάμεσα 2026-07-26/27
> συνοπτικά στο ίδιο section.
> Προηγ. checkpoint 2026-07-25 (κε' gov-portal reskin) πιο κάτω.
> Προηγ. checkpoints (2026-07-24 κδ' monitoring, κγ', 2026-07-23 γ'/β'/α', 2026-07-21 α', 2026-07-20
> δ'/γ'/β'/α', 2026-07-19, 2026-07-18, 2026-07-15) πιο κάτω.

---

## 🔖 ΣΗΜΕΙΟ ΕΠΙΣΤΡΟΦΗΣ (rollback point) πριν το IPFS — commit `ae85c6e` (2026-07-25)

**Γιατί υπάρχει αυτή η καταγραφή:** πριν ξεκινήσει η εκτενής συζήτηση/υλοποίηση για IPFS
(private-document-storage feature), ο χρήστης ζήτησε ρητά να καταγραφεί το ακριβές σημείο όπου
το dev-σύστημα είναι άρτιο, live-verified, functional — ώστε αν κάτι σπάσει στην πορεία του IPFS
work να υπάρχει σίγουρο σημείο επιστροφής.

- **HEAD:** `ae85c6ed02db11f8a0f041e39fa19333c8a0d7d5` (branch `main`, όχι tagged)
- **Μήνυμα commit:** `docs(memory,bugs,roadmap): document the SSE cross-portal sync rollout`
- **Προηγούμενο feature commit:** `4ea8812` — real-time cross-portal sync via SSE (item #19 closed)
- **Working tree κατά την καταγραφή:** χωρίς uncommitted αλλαγές σε κώδικα. Μόνο θόρυβος:
  `tests/test-results/.last-run.json` (Playwright run artifact) + μερικοί untracked
  `tests/test-results/<spec-name>/` φάκελοι (παλιά test-run outputs) + untracked
  `docs/Architecture_Diagrams/` (exports εργαλείου διαγραμμάτων, άσχετο με τον κώδικα — βλ.
  `git_hygiene_audit_2026_07_24` στις εσωτερικές μνήμες). Κανένα από αυτά δεν επηρεάζει
  build/deploy.
- **Για επιστροφή σε αυτό ακριβώς το σημείο:** `git reset --hard ae85c6e` (ΠΡΟΣΟΧΗ: destructive,
  θα σβήσει οτιδήποτε committed μετά από αυτό — να επιβεβαιωθεί πρώτα με τον χρήστη πριν
  εκτελεστεί). Αν το IPFS work γίνει σε ξεχωριστό branch, δεν χρειάζεται καν reset — αρκεί να
  μείνει το `main` εδώ μέχρι να αποφασιστεί merge.

---

## ✅ ΚΛΕΙΔΩΜΕΝΕΣ ΑΠΟΦΑΣΕΙΣ — IPFS/Kubo diploma-gate (2026-07-25· σχεδιασμός LOCKED, υλοποίηση ΕΚΚΡΕΜΕΙ)

> ⚠️⚠️ **PROD REMINDER — ΝΑ ΤΟ ΘΥΜΙΖΩ ΚΑΘΕ ΦΟΡΑ (ρητή εντολή χρήστη):**
> Το IPFS/Kubo υλοποιείται & τεστάρεται **ΜΟΝΟ στο dev τώρα**. Στο **prod ΔΕΝ ενεργοποιείται**
> μέχρι να ολοκληρωθεί + τεσταριστεί το **WireGuard mesh** (v3 — roadmap βήμα 2/2α, σήμερα ΗΜΙΤΕΛΕΣ,
> σε εξέλιξη από τη συνεργάτιδα). Λόγος: στο prod οι 2 Kubo κόμβοι (OPEKEPE, Ministry) είναι σε
> **ΔΙΑΦΟΡΕΤΙΚΑ μηχανήματα** και το swarm τους (:4001) περνάει **ΠΑΝΩ από το mesh** — χωρίς έτοιμο
> mesh η αντιγραφή δεν έχει δρόμο. Δεν βλάπτει το prod ΑΝ μείνει gated στο **dev overlay** (ένα
> `MODE=prod` deploy απλά δεν σηκώνει Kubo). **ΜΕΤΑ το mesh:** prod setup = **config-only** (bootstrap
> peers + swarm.key + prod overlay)· ο κώδικας είναι transport-agnostic (`IPFS_API_URL`) → τίποτα
> από όσα χτίζουμε τώρα δεν ξαναγράφεται. **ΜΗΝ ξεχαστεί να σεταριστεί σωστά & άρτια το IPFS/Kubo στο
> prod μετά το mesh.** (Βλ. auto-memory `ipfs_prod_deferred_after_mesh`.)

**Scope (LOCKED):** IPFS/Kubo private, **ΜΟΝΟ για το πτυχίο νέου γεωργού**. Ο **τίτλος ιδιοκτησίας
ΑΠΟΡΡΙΦΘΗΚΕ** ως έγγραφο (το title-deed hard-gate στο `RecordRegionalLandData` εγκαταλείφθηκε — μένει
η αυτόματη Regional/ΛΠΙΣ ροή ως έχει).

**Τοπολογία (LOCKED): 2 Kubo κόμβοι = OPEKEPE + Ministry** (ΟΧΙ Observer).
- Αιτιολόγηση: durability (2 ανεξάρτητα αντίγραφα) + no-single-custodian (2 οργανισμοί) καλύπτονται
  πλήρως με 2. Ο Observer βγήκε **σκόπιμα**: το πτυχίο = προσωπικό δεδομένο → GDPR data-minimization
  (ο auditor δεν κρατά μόνιμο αντίγραφο κάθε πολίτη). Ο έλεγχος διατηρείται: ο auditor βλέπει on-chain
  το CID + το approval trail και, αν χρειαστεί, ζητά το αρχείο on-demand και επαληθεύει hash == CID.
- Dev: 2 κόμβοι στο ίδιο docker network (peer-άρουν τετριμμένα). Prod: 2 κόμβοι / 2 μηχανήματα πάνω
  από το mesh (βλ. PROD REMINDER).

**Ροή CID (LOCKED):** το αρχείο ζει ΜΟΝΟ στο Kubo (ποτέ σε DB/on-chain). Το CID αποθηκεύεται στο
`registrations` DB όσο η αίτηση είναι `pending_review`· γράφεται **on-chain (`Farmer.DegreeIPFS`)
ΜΟΝΟ στην έγκριση** (`RegisterFarmer`) για αμετάβλητο audit link.

**Gate (LOCKED):** στη φόρμα εγγραφής, `category==YOUNG` → **υποχρεωτικό upload πτυχίου** → η αίτηση
μπλοκάρει σε `pending_review` **ακόμα κι αν είναι φορολογικά compliant** (αυτή είναι η ΜΟΝΗ αλλαγή
συμπεριφοράς) → υπάλληλος ΟΠΕΚΕΠΕ βλέπει CID/PDF (read-proxy από Kubo) → Έγκριση → κλασική ροή
(`approveAndNotify` → Mailpit secret → wallet). **PROFESSIONAL = byte-identical με σήμερα.** Reject =
υπάρχουσα `RejectRegistration`. Επαναχρησιμοποιεί το ήδη υπάρχον pending-review pattern του
`backends/opekepe/registration.go` (μη-compliant πάνε ήδη εκεί) — όχι νέα ροή.

**Ασφάλεια/υλοποίηση (LOCKED αρχές):** feature flag `DIPLOMA_GATE_ENABLED` (default off → instant
rollback χωρίς redeploy)· optional field `DegreeIPFS` με `json omitempty` + `metadata:",optional"`
(schema-gotcha, αλλιώς 500 σε παλιές εγγραφές)· Kubo: `swarm.key` + `LIBP2P_FORCE_PNET=1`, API `:5001`
**ΜΟΝΟ εσωτερικά**· PDF magic-bytes + size check· το upload είναι authed με το Taxisnet token (υπάρχον).

**Συνέργεια:** ο έλεγχος **≤40** (chaincode `validateFarmer`, ΕΓΙΝΕ + deployed + live-verified
2026-07-25) + το **πτυχίο** (έγγραφο + άνθρωπος) = **πλήρης** κάλυψη επιλεξιμότητας YOUNG: ηλικία από
την αλυσίδα (ντετερμινιστικά), προσόν από το έγγραφο (human review). [Ίδια συνεδρία μπήκε και το gate
ασφαλιστικής ενημερότητας στον AADE screener — βλ. §Insurance παρακάτω/commit.]

**Props (έτοιμα):** το Cursor έφτιαξε **26 συνθετικά πτυχία** (1 ανά YOUNG showcase, keyed by ΑΦΜ) σε
`~/Desktop/OPEKEPE-ΑΓΡΟΤΕΣ-ΕΓΓΡΑΦΑ/Πτυχίο/`. **ΔΕΝ μπαίνουν σε DB/seed/showcase-scenarios** — ανεβαίνουν
χειροκίνητα ανά αγρότη στη demo εγγραφή (props). Δόθηκε prompt διόρθωσης 3 λαθών δεδομένων (αναχρονισμός
έτους ίδρυσης· φύλο σε μορφή template· πατρώνυμο=επώνυμο) **χωρίς καμία αλλαγή εμφάνισης**. (Υπάρχουν και
200 τίτλοι ιδιοκτησίας στον ίδιο φάκελο — **αχρησιμοποίητοι** πλέον.)

**Μελλοντική επέκταση (ιδέα, ΟΧΙ απόφαση):** computer-vision/OCR AI ως εργαλείο **υποβοήθησης** του
υπαλλήλου (εξαγωγή έτους/σχολής, cross-check με έτος γέννησης) — ποτέ αυτόνομη έγκριση/απόρριψη.

**Status: σχεδιασμός LOCKED, υλοποίηση ΔΕΝ έχει ξεκινήσει.** Επόμενο βήμα: αναλυτικό step-by-step
implementation plan (dev). Πλήρεις αποφάσεις & αιτιολόγηση: auto-memories `ipfs_diploma_gate_decisions`
+ `ipfs_prod_deferred_after_mesh`.

---

## ✅ CHECKPOINT — πού μείναμε (2026-07-28, κζ' συνεδρία) — Η επεξεργασία ΕΑΕ ήταν σπασμένη εξαρχής

**Πλαίσιο:** ο χρήστης ανέφερε **δύο φορές** ότι το «Υπογραφή και αποθήκευση αλλαγών» σε υποβεβλημένη
ΕΑΕ απέτυχε. Την πρώτη φορά η αιτία αποδόθηκε **λανθασμένα** στον υποχρεωτικό δήμο του `validate()`·
ο χρήστης την κατέρριψε αναπαράγοντας την αποτυχία με τους δήμους κανονικά συμπληρωμένους. Μάθημα:
όταν ο χρήστης λέει «όχι, δεν είναι αυτό», δεν είναι αυτό.

### Η πραγματική αιτία (commit `be8cd73`)
`updateApplicationSelfCustody` (`frontends/farmer-portal/src/api/farmer.ts`) **δεν έβαζε `farmerId`**
στο ωφέλιμο φορτίο της πρότασης, ενώ περνούσε `expected.afm` στο `wallet.signFabric`. Η επέκταση
(`background.js`) αποκωδικοποιεί την πρόταση και **αρνείται να υπογράψει** αν το φορτίο δεν φέρει τον
ΑΦΜ της ταυτότητάς της («application AFM does not match this wallet»). Άρα **κανένα αίτημα δεν έφτανε
ποτέ στον διακομιστή** — μηδέν γραμμές `farmer-updated application committed` στα logs σε όλη τη ζωή
του έργου. Το chaincode αγνοεί το πεδίο (δένει στον `farmerId` του φορτωμένου ρεκόρ), οπότε η προσθήκη
**δεν ανοίγει καμία δίοδο πλαστογράφησης** — απλώς κάνει την πρόταση επαληθεύσιμη από το πορτοφόλι.

### Γιατί καμία δοκιμή δεν το έπιασε — δύο ξεχωριστά κενά
1. **Ο ψεύτικος wallet υπέγραφε τυφλά.** Το `tests/e2e/specs/support/selfCustody.ts` αγνοούσε εντελώς
   το `expected`. Προστέθηκε ισοδύναμος έλεγχος AFM (ο ΑΦΜ πρέπει να εμφανίζεται μέσα στα bytes της
   πρότασης). **Αποδεδειγμένα πιάνει το bug**: με τη διόρθωση προσωρινά αφαιρεμένη και το portal
   ξαναχτισμένο το spec **έπεσε** (900000761)· με τη διόρθωση **πέρασε** (900000748).
2. **Τα subsidy specs ήταν σιωπηλά idempotent.** Διακλαδίζονται στο «υπάρχει ήδη αίτηση» — μόλις ένας
   πολίτης περνούσε τη ροή, κάθε επόμενο τρέξιμο έπεφτε σε αυτόν τον κλάδο και **περνούσε χωρίς να
   εκτελέσει τίποτα** (1,8 δευτερόλεπτα = δεν έτρεξε). Πλέον παραμετρικά μέσω
   `OPEKEPE_AMEND_CITIZEN_INDEX` / `OPEKEPE_SUBSIDY_CITIZEN_INDEX`. Επίσης το `TOTAL_HA` του amend spec
   άθροιζε **όλα** τα τεμάχια του πολίτη ενώ η ροή δηλώνει μόνο δύο — έσπαγε σε πολίτες με 3+.

> **Κανόνας που προέκυψε:** ένα spec που τερματίζει ύποπτα γρήγορα δεν είναι πράσινο, είναι
> αναπάντητο. Έλεγχε τη διάρκεια, όχι μόνο το χρώμα.

### Δήμος + κατηγορία γης — ήταν δομικά ελλιπή
- Νέο πεδίο `Municipality` στο `DeclaredSubsidyParcel` (`chaincodes/subsidy-chaincode/models/farm.go`).
  Το `LandUseType` **υπήρχε αλλά δεν γεμιζόταν ποτέ**. Και τα δύο στέλνονται πλέον **και από τις δύο**
  διαδρομές (υποβολή + επεξεργασία) και ξαναδιαβάζονται στο prefill: ο βοσκότοπος δεν γυρίζει πια
  σιωπηλά σε αρόσιμη γη.
- Έρχονται **αυτόματα από το επίσημο μητρώο** μόλις αναγνωριστεί ο ΑΤΑΚ (`useFarmerParcels`) και
  κλειδώνουν. Υλοποίηση ως **παράγωγη τιμή** (`effectiveParcels` useMemo), **ΟΧΙ setState μέσα σε
  effect** — το eslint plugin απορρίπτει το δεύτερο.
- `municipality` προστέθηκε και στα views των πυλών (`backends/internal/httpapi/ledgerviews.go`).
- Δυναμικό κουμπί **«Επεξεργασία αίτησης»** στη λίστα ΕΑΕ (`Applications.tsx`), ίδια σύμβαση με
  `Entitlements.tsx` — έλυσε το «Νέα αίτηση» που στην πραγματικότητα συνέχιζε υπάρχουσα.
- Προϋπάρχουσα αποτυχία 7/7 στο `EntitlementRequest.test.tsx` (έλειπε το `useActivePolicy` export από
  το mock) — επιβεβαιώθηκε προϋπάρχουσα με `git stash` και διορθώθηκε.

### Επαλήθευση
900000748 / 900000773 / 900000160 μέσω spec, και **πλήρης χειροκίνητη ροή από τον χρήστη** με τον
174505470 (Απόστολος Βλάχος): 4 τεμάχια σε 4 δήμους και 3 κατηγορίες γης → δικαιώματα 48 × 210 € →
ΕΑΕ με 3 τεμάχια → **τροποποίηση με 4ο** → `PAYMENT_COMPLETE` 10.080,00 €. On-chain `landUseType`
PG/PG/AC/PC και `municipality` σωστά γεμάτα σε κάθε τεμάχιο. 46/46 farmer E2E, 253/253 unit, 5/5
regression, `go build`/`go vet`/`tsc`/eslint καθαρά. Το stale `policy_contract_test` **παραμένει
προϋπάρχον** (kapPeriod validation order — άσχετο, δεν αγγίζεται από κανένα diff).

### Τα υπόλοιπα 4 commits της ίδιας ημέρας
- **`3df2742`** — **deadline-gating ΕΑΕ**: όσο η περίοδος υποβολής είναι ανοικτή,
  `ValidateCompleteness`/`RecordTaxValidation`/`RecordRegionalLandValidation`/`RecordLPISValidation`
  απορρίπτονται (`requireClosedSubsidyCampaign` ×4). Ο orchestrator σκουπίζει (sweep) τις εκκρεμείς
  αιτήσεις **μόνο** όταν κλείσει η περίοδος — ακριβώς όπως ήδη στη ροή δικαιωμάτων. Λύνει το
  «παράθυρο επεξεργασίας πολύ στενό» που είχε καταγραφεί στο `d6b5473`.
- **`d6b5473`** — **μία ενεργή ΕΑΕ ανά αγρότη/έτος** (`ACTIVE_APP` marker, releaseται στο
  `CancelApplication`). Ο αγρότης μπορούσε να υποβάλει ΔΥΟ ξεχωριστές αιτήσεις για το ίδιο έτος με δύο
  ανεξάρτητα pipeline — άθροισμα σωστό, αλλά **δομικά επέτρεπε διαμοιρασμό δήλωσης σε πολλαπλές
  αιτήσεις για αποφυγή υψηλότερου κλιμακίου ποινής**.
- **`937a498`** — ο έλεγχος φορολογικής/ασφαλιστικής ενημερότητας **μετακόμισε από την εγγραφή στην
  επαλήθευση δικαιωμάτων**. Η ενημερότητα είναι **περιοδική κατάσταση**, όχι μόνιμο χαρακτηριστικό
  όπως το πτυχίο — δεν έχει νόημα να αποκλείει κάποιον μόνιμα από το Μητρώο. Ίδιος υπάρχων μηχανισμός
  ΑΑΔΕ, καμία νέα υποδομή. **Η πύλη πτυχίου νέου γεωργού παραμένει η μόνη πύλη εγγραφής.**
  User-verified ολόκληρη τη ροή μόνος του (Αγγελοπούλου 900000576).
- **`82002c4`** — το 409 της αίτησης εγγραφής έδειχνε ωμό «Request failed with status code 409»·
  τώρα εξήγηση σε ελληνικά. User-verified live με τον 900000392.

### Δύο νέα λογικά κενά — ΟΧΙ bugs → `docs/14. LOGIC ISSUES REGISTER.md`
- **ΛΠ-06 (🔴 ανοιχτό)** — **κανένα καθεστώς πέρα από τη βασική ενίσχυση δεν προσθέτει χρήματα**·
  επαληθεύτηκε σε 20/20 αξιολογήσεις on-chain. Γενικότερο του ΛΠ-03: αν λυθεί το ΛΠ-06, λύνεται και
  εκείνο.
- **ΛΠ-07 (🔴 ανοιχτό)** — η τροποποίηση εμφανίζεται ως δεύτερη «Υποβολή αίτησης» στο ιστορικό
  ενεργειών.

### ⚠️ Παρενέργεια που πρέπει να είναι γνωστή
Τα E2E specs **κλείνουν την κοινή καμπάνια ΕΑΕ του έτους**. Το sweep-on-close προχωράει και αιτήσεις
**άσχετων** αγροτών σε `PAYMENT_ORDERED` — μέσα στη συνεδρία προχώρησε η αίτηση της 134107670
(2.505,30 €) και έπαψε να είναι επεξεργάσιμη. **Πριν από χειροκίνητη δοκιμή ΕΑΕ, άνοιξε καμπάνια.**

---

## 📌 Συνεδρίες 2026-07-26 και 2026-07-27 (χωρίς αναλυτικό checkpoint — σύνοψη από τα commits)

Δύο ημέρες δουλειάς έμειναν ακαταγράφητες επειδή οι συνεδρίες τερματίστηκαν σε session limit. Πλήρες
context: τα commit bodies (`git log 4ea8812..3df2742`) και τα αντίστοιχα αρχεία μνήμης.

**2026-07-26 — έλεγχοι επιλεξιμότητας, δυναμικά «γιατί», seed-robust δοκιμές**
- `a1763f3` ιδιωτικό IPFS/Kubo για πτυχία νέου γεωργού (dev) → `fe13f44` **η πύλη πτυχίου έγινε
  μόνιμος κανόνας** (το flag αφαιρέθηκε· κάθε YOUNG υποχρεωτικά ανεβάζει πτυχίο, άρα κάθε YOUNG seed
  θέλει `degreeIpfs`).
- `5b70065` πύλη ηλικίας YOUNG ≤40 + έλεγχος ενεργής ασφάλισης (ΕΦΚΑ/ΟΓΑ)· `521bfaf` real-time
  έγκριση εγγραφής.
- `e050493`/`9a85e53`/`8dc04b6` **δυναμικό per-status «γιατί» σε ΟΛΕΣ τις ροές** (απόρριψη
  δικαιωμάτων + ποινή/αποκλεισμός υπερ-δήλωσης + απόρριψη ΕΑΕ) μέσω shared `rejection.ts` + read-only
  εμπλουτισμό chaincode.
- `caece7d`/`54d69f5`/`513ba8c`/`f845084` **clean-seed** (seed-all `[0/3] TRUNCATE`, μηδέν
  υπολείμματα) + seed-robust specs (πολίτες ανά use-case, όχι hardcoded ΑΦΜ) + per-scenario browser
  verification + οδηγός χειροκίνητου ελέγχου (`docs/13`).
- `575a53f` **αυστηρός έλεγχος συμβατότητας προγράμματος–αγροτεμαχίου**: ασύμβατο καθεστώς
  **αφαιρείται** (μερική έγκριση) βάσει πιστοποίησης Περιφέρειας· `3b992a5` κενό έτος γέννησης στη
  φόρμα εγγραφής + validation.

**2026-07-27 — πληρωμές, πύλη νέου γεωργού, γέννηση του μητρώου ΛΠ**
- `b8d8a3f` 🔒 **ΚΛΕΙΔΩΜΕΝΟ**: ποσό/δικαιούχος/IBAN στην εντολή πληρωμής + ακαριαία ανανέωση στο
  κλείσιμο καμπάνιας + trim κωδικού τεμαχίου. User-verified 900000263 (21.000 €). **ΜΗΝ ΤΟ ΣΠΑΣΕΙΣ.**
- `faaa5ef` η πύλη πτυχίου νέου γεωργού **επιβάλλεται πραγματικά** (κατηγορία από τον αγρότη όχι από
  ΑΑΔΕ· προσαύξηση ΕΑΕ μόνο σε πιστοποιημένο· ορατή απόρριψη + email).
- `ad0cc6e` **νέο `docs/14. LOGIC ISSUES REGISTER.md`** — ξεχωριστό μητρώο για σχεδιαστικά κενά, όπου
  ο κώδικας κάνει ακριβώς ό,τι γράφτηκε αλλά η προδιαγραφή είχε τρύπα. Το `BUGS.md` μένει για ό,τι
  όντως σπάει. **ΛΠ-01**: ο τίτλος σπουδών δεν συνδέεται με τον κάτοχό του (900000380 με πτυχίο
  900000411) — απόφαση εκκρεμούσε για 28/07, **ΜΗΝ υλοποιηθεί χωρίς έγκριση**.
- `51c2fa5` **ΛΠ-02/03/04** — τα δύο μπόνους 25% του νέου γεωργού **δεν είναι διπλοεγγραφή**:
  δικαιώματα από εθνικό απόθεμα (άρ. 26, χωρίς όριο εκταρίων, = χωρητικότητα) ≠ προσαύξηση CIS-YF
  (άρ. 30, όριο 90 ha, = χρήμα). Ο 900000460 πληρώθηκε **σωστά** 24.675 €· τα 23 πλεονάζοντα
  δικαιώματα δεν κόστισαν τίποτα. **ΜΗΝ τα ενοποιήσεις ποτέ.**
- `02216a3` (00:0x 28/07) **ΛΠ-05 λύθηκε**: το `UNIQUE(afm)` έκανε κάθε απόρριψη εγγραφής **ισόβιο
  αποκλεισμό**· έγινε μερικό ευρετήριο `WHERE status <> 'rejected'` (μία **ενεργή** γραμμή ανά ΑΦΜ,
  άπειρο ιστορικό απορρίψεων). `GetRegistrationByAFM` → νεότερη γραμμή. Το seed endpoint μένει
  **σκόπιμα** ως έχει, ώστε batch script να μην αναιρεί απόφαση υπαλλήλου.

---

## ✅ CHECKPOINT — πού μείναμε (2026-07-25, κστ' συνεδρία) — Real-time cross-portal sync via SSE (item #19 closed)

**Πλαίσιο:** συνέχεια της κε' συνεδρίας ίδιας ημέρας (gov-portal reskin). Ο χρήστης ζήτησε να κλείσει
το αρχιτεκτονικό κενό που είχε καταγραφεί στο `tests/BUGS.md` item #19 (καμία push/real-time sync
μεταξύ staff portals, μόνο σποραδικό polling) με **πραγματικό push (Option B: Server-Sent Events)**,
με ρητούς όρους: (1) καμία υπάρχουσα λειτουργικότητα να μη σπάσει, (2) πλήρες test πέρασμα μετά,
(3) rebuild/redeploy όπου χρειάζεται, (4) ενημέρωση στο τέλος για ανεξάρτητο farmer-side testing. Και
**ρητή, hard constraint**: καμία νέα notification UI (καμπανάκι/toast/badge) σε κανένα staff portal —
όλες οι ειδοποιήσεις προς τον αγρότη παραμένουν αποκλειστικά μέσω email (Mailpit), όπως ήδη δουλεύουν
καλά.

### ΣΤ. Server-Sent Events — Hub pattern, backend→frontend, χωρίς νέο notification UI
- **`backends/internal/sse/hub.go`** (νέο): in-memory pub/sub broadcaster, ένα instance ανά backend
  process (stdlib `sync` μόνο, καμία νέα dependency). `Broadcast` είναι **μη-μπλοκάρον** (`select`/
  `default` ανά client channel) — ένα κολλημένο/αργό browser tab δεν μπορεί ποτέ να καθυστερήσει το
  πραγματικό event-processing loop του orchestrator.
- **`backends/internal/svc/service.go`**: νέο `Events *sse.Hub` field στο `Service`· το `listenLoop`
  κάνει `Broadcast` **αμέσως μετά** τον υπάρχοντα business-logic handler `h(ctx, ev)` — δηλαδή το SSE
  layer δεν μπορεί ποτέ να επηρεάσει ή να καθυστερήσει την κανονική επεξεργασία chaincode events.
- **`backends/internal/httpapi/httpapi.go`**: νέο route `GET /api/events`, κληρονομεί αυτόματα το
  ίδιο per-org Keycloak OIDC auth wrapping όπως κάθε άλλο route (κανένας νέος auth κώδικας).
- **`backends/euobserver/main.go`**: το observer backend δεν είχε ΚΑΝΕΝΑ `Listen()` call (μόνο
  committer, καμία endorsement/write) — προστέθηκαν δύο no-op `s.Listen` (Entitlement+Subsidy CC) απλά
  ώστε να υπάρχουν events προς broadcast στο observer-portal· δεν διασχίζει νέο trust boundary
  (`ChaincodeEvents` ήδη προσβάσιμο σε κάθε channel member, το observer ήδη committer σε όλο το
  ledger).
- **nginx**: νέο `location = /api/events` block (exact-match, `proxy_buffering off`,
  `proxy_read_timeout 3600s`) σε `deploy/compose/nginx.dev.conf` (το πραγματικά live-mounted αρχείο σε
  ΟΛΑ τα 6 dev portal containers) + στα 6 per-portal `nginx.conf` (prod parity).
- **Frontend, ×6 portals** (opekepe/aade/regional/ministry/bank/observer): νέο `hooks/useLiveUpdates.ts`
  (fetch+ReadableStream, ΟΧΙ native `EventSource` — χρειάζεται custom `Authorization: Bearer` header)
  + `hooks/sseParse.ts` (καθαρή, unit-testable frame-parsing function)· debounced (300ms) blanket
  `queryClient.invalidateQueries()` σε κάθε event, χωρίς per-event queryKey mapping (σκόπιμη απλότητα)·
  reconnect με exponential backoff capped στα 15s· mount ως πρώτη γραμμή του `App()`. **Δεν αγγίζει
  καθόλου** το υπάρχον polling (`refetchInterval`) — παραμένει fallback αν το SSE stream αποτύχει.
  **farmer-portal εντελώς άθικτο** (μηδέν αρχεία στο diff) — εκτός scope εξ ορισμού, ήδη έχει επαρκές
  dedicated polling.

### Testing / verification
Πλήρες regression πέρασμα: Go build+vet, `make test-static` (golangci-lint+gosec καθαρό στο νέο `sse`
package), `make test-unit` (Go+Vitest, incl. νέο `hub_test.go` — race-safe concurrent register/
broadcast/unregister, broadcast ποτέ δεν μπλοκάρει με γεμάτο client buffer· νέο
`tests/unit/frontend/sse-parse.test.ts`), rebuild+redeploy και μετά `make test-smoke`,
`make test-integration`, `make test-regression`. **Ζωντανή επαλήθευση** μέσω πραγματικών Keycloak
staff tokens (`orgToken` helper pattern): 401 χωρίς token / 200 με token σε `/api/events` και στα 6
portals μέσω nginx, stream ζωντανό αρκετά ώστε να φτάσει keepalive comment χωρίς nginx buffering (το
πιο ρισκαρισμένο σημείο της υλοποίησης) — επιβεβαιωμένο OK. farmer-portal επιβεβαιωμένο ανεπηρέαστο
(ποτέ δεν ξαναχτίστηκε αυτή τη συνεδρία, ακόμα έτρεχε το παλιό rendered nginx config, άρα το
nginx.dev.conf edit αποδεδειγμένα δεν μπορούσε να προκάλεσε καμία αλλαγή εκεί).

**6 e2e failures σε farmer specs (onboarding/subsidy/entitlement) — προϋπάρχον, ΟΧΙ regression:** τα
specs έχουν hardcoded 2 curated Taxisnet AFMs (`209874906`/`427896102`) που δεν υπάρχουν πια στο
τρέχον bulk-seed (`gen-citizens.sh`, 300 τυχαία citizens, καμία curated ταυτότητα) — επιβεβαιωμένο ότι
κανένα seed/taxisnet/citizens αρχείο δεν αγγίζεται σε αυτό το diff. Αφέθηκε ασχολίαστο ως εκτός scope,
αναφέρθηκε διαφανώς στον χρήστη. Ομοίως, `make test-security` npm-audit/CVE ευρήματα προϋπάρχοντα
(grpc-go ήδη fixed σε παλαιότερη συνεδρία, Debian CVEs χωρίς patch, accepted risk).

### Commit (main)
`4ea8812` — 32 αρχεία, +1415/-1. Push OK: `46ad30d..4ea8812 main -> main`.

---

## ✅ CHECKPOINT — πού μείναμε (2026-07-25, κε' συνεδρία) — Gov Portal Reskin «Χαρτί & Μελάνι»

**Πλαίσιο:** μετά εκτενή αισθητικό σχεδιασμό (mockups/artifacts), ο χρήστης ενέκρινε και ζήτησε
**ρητά** ενιαίο «gov-grade» reskin σε ΟΛΑ τα org-portals ως **καθαρά αισθητικό reskin** («τα πάντα
ίδια — κουμπιά/λειτουργίες/συγχρονισμό/επικοινωνία portals — μόνο αισθητικά να αλλάξει»). Έγινε
**ένα-ένα με έγκριση**: build → redeploy → E2E → screenshots → commit ανά org.

> ⚠️ **Η «Πολιτική σημάνσεων» §12 (2026-07-21: κανένα πραγματικό λογότυπο/χρώμα υπαρκτού φορέα)
> ΑΝΑΤΡΑΠΗΚΕ ΡΗΤΑ από τον χρήστη σε αυτή τη φάση.** Ζήτησε πραγματικά θεσμικά χρώματα (ΟΠΕΚΕΠΕ
> πράσινο #2E7D32, ΑΑΔΕ navy, κ.λπ.), **πραγματική vector σημαία ΕΕ**, και **generated brand seals**
> ανά org. Το §12 κρατείται πλέον ως ιστορικό.

### Η φόρμουλα «Χαρτί & Μελάνι» (πλήρης συνταγή: `docs/11. GOV PORTAL RESKIN FORMULA.md`)
- **Chrome:** paper σώμα· **deep institutional masthead** (per-org βαθύ χρώμα) σε header + footer +
  sidebar top/bottom **caps** ευθυγραμμισμένα (cap 84px = gov-strip 28 + header 56· caps & footer
  52px)· bright org χρώμα **ΜΟΝΟ ως interactive accent** (active nav/κουμπιά/links)· gov micro-strip
  (ελληνική vector σημαία + εποπτεύουσα αρχή)· responsive (sidebar→drawer <lg, footer single-line).
- **Login = κεντρική πύλη ασφαλείας** (pattern login.gov/EU-Login/USWDS, ΟΧΙ split-hero): full
  deep-color πεδίο, μία κεντρική επίσημη κάρτα (seal **χωρίς πλαίσιο**, eyebrow, security banner, ένα
  SSO κουμπί, realm, Ν.4624 fine-print), πραγματική σημαία ΕΕ κάτω.
- **Υλοποίηση:** καθαρό **parametric** `OrgLayout.tsx`/`Login.tsx` (διαβάζουν χρώματα από
  `theme/orgs.ts`: `masthead`/`mastheadStrip`/`mastheadLine`/`paper`· active-nav σε accent, όχι
  hardcoded tailwind πράσινο· chrome text ουδέτερο λευκό-rgba)· νέο `components/shared/EUFlag.tsx`
  (vector, ίδιο με farmer-portal)· διαγράφηκε το stale μωβ-αστραπάκι `favicon.svg`, μπήκαν PNG
  favicons + brand seals. **Τα dashboard pages ΔΕΝ πειράχτηκαν** — μπαίνουν αυτόματα στο νέο chrome.

### Ανά portal (όλα committed+pushed· functionality byte-for-byte άθικτη· E2E `--project=<org>` pass)
opekepe :8175 πράσινο · aade :8176 navy · regional :8177 teal · ministry :8178 purple · bank :8179
navy (**νέο ΕΤΕ seal — δεν υπήρχε: γεννήθηκε + OrgLogo από παλιό inline SVG → brand asset**) ·
observer :8180 EU blue (read-only). Per-org βαθύ masthead: aade `#0C1D30`, regional `#04231E`,
ministry `#1B0A2E`, bank `#0A1728`, observer `#001233`.

### Taxisnet (:8182) — ΑΑΔΕ logo στο BACKEND
Το ΑΑΔΕ logo της Taxisnet OAuth login/consent σελίδας ήταν inline SVG («scales») στο
`backends/internal/oauth/oauth.go` (`aadeEmblem`), ΟΧΙ frontend → αντικαταστάθηκε με το ΑΑΔΕ brand
seal ως base64 `<img>` (rebuild `run-stack.sh backend aade`).

### Observer de-slop + πραγματικά exports
emoji 🇪🇺 → vector EUFlag· καθαρό επίσημο EU card (όχι gradient)· KPI δείκτες **από ζωντανά δεδομένα**
σε λιτά tiles· **όλα τα «Εξαγωγή» κουμπιά κατεβάζουν πραγματικό αρχείο** (`observer-portal/src/lib/
exporters.ts`: CSV με UTF-8 BOM + `;` για Ελληνικά-Excel, JSON audit trail, XML IACS, PDF via print·
IBAN masked, μητρώο ψευδωνυμοποιημένο)· αφαιρέθηκε το redundant «Αιτήσεις» nav+route+σελίδα· **η
σφραγίδα ΕΕ μπήκε στο PDF export** ως επίσημο letterhead (αρ. πρωτ. `CAP-AUD-YYYY-NNNNNN`) + bottom
**stamp γνησιότητας** («Ηλεκτρονικά εκδοθέν έγγραφο — Επικυρωμένο από το κατανεμημένο μητρώο»)· seal
inlined ως base64 (`src/lib/euSeal.ts`, γιατί το print window είναι about:blank).

### Νέα seals (2026-07-25, ρητή εντολή)
ΑΑΔΕ → **obol μπλε badge** (ασημένιες ακτίνες σιταριού)· Υπουργείο → **κόκκινο pewter medallion**
(ασπίδα+στάχυ+δάφνη)· regenerated όλα τα μεγέθη + το Taxisnet emblem.

### Commits (main)
opekepe `07f0dc1`/`170bc8c` · formula doc `4f645fd` · aade `2d36dd9` · regional `be27588` · ministry
`e7e926a` · bank `7fd0246` · observer `1f105f0` · taxisnet emblem `4ac5689` · observer de-slop/exports
`7ecb970` · νέα aade/ministry seals `630489d` · PDF seal `bbbf3dc`.

### Εκκρεμεί (noted, βλ. auto-memory `seals_in_documents_todo`)
Σφραγίδα και σε **άλλα έγγραφα** (αποφάσεις/βεβαιώσεις/εντολές πληρωμής/email headers), με το ίδιο
base64-inline pattern ανά org — ΔΕΝ έγινε ακόμη (μόνο το observer PDF).

---

## ✅ CHECKPOINT — πού μείναμε (2026-07-24, κδ' συνεδρία)

**Πλαίσιο:** ο χρήστης ρώτησε αν έχει νόημα να μπει Prometheus/Grafana monitoring στην τρέχουσα dev
φάση, τι συνέπειες/reversibility θα είχε, ζήτησε αναλυτική εκπαιδευτική εξήγηση σε απλά λόγια τι
είναι/πώς δουλεύουν/πού βάζονται (frontend vs backend vs dev tool), μετά αποφάσισε να προχωρήσει
**μόνο** στο Fabric layer (peers/orderers) σαν πρώτο, μηδενικού-ρίσκου βήμα (Phase 1), ζήτησε σοβαρό
πλάνο υλοποίησης (Plan Mode), το ενέκρινε, ζήτησε redeploy/rebuild + live επαλήθευση από το UI, τα
credentials σύνδεσης, εξήγηση του live Grafana dashboard screenshot που έστειλε, γενική εξήγηση
ημερήσιας χρήσης, και τέλος να τεκμηριωθούν οι αλλαγές (αυτό το checkpoint + roadmap.md +
RUNBOOK.md) και να γίνει push στο GitHub main.

### Ε. Prometheus + Grafana monitoring — Fabric layer μόνο (peers/orderers), dev, Phase 1
Νέο, εντελώς ανεξάρτητο compose project `monitoring` (`deploy/compose/shared/monitoring.dev.yaml`),
ίδιο πρότυπο με τα ήδη υπάρχοντα `mailpit`/`keycloak` shared services: joins το εξωτερικό δίκτυο
`fabric-public` και σκανάρει τα peers/orderers μέσω των ήδη υπαρχόντων FQDN aliases τους
(`peer0.<org>:9444`, `orderer0.<org>:17050`) — **καμία αλλαγή** σε κανένα org `network.yaml` (το
`CORE_METRICS_PROVIDER=prometheus`/`ORDERER_METRICS_PROVIDER=prometheus` ήταν ήδη ενεργό παντού πριν
από αυτή τη συνεδρία). Νέα αρχεία: `deploy/monitoring/prometheus/prometheus.yml` (scrape config, 2
jobs: `fabric-peers` ×6 orgs, `fabric-orderers` ×4 orgs, 15s interval), `deploy/monitoring/grafana/
provisioning/{datasources,dashboards}/*.yml` (auto-provisioning) + `deploy/monitoring/grafana/
dashboards/fabric-overview.json` (χειροποίητο 5-panel starter dashboard: peers/orderers up, target
health ανά org, ledger block height ανά org, scrape duration — **μόνο** μετρικές που ήταν σίγουρα
υπαρκτές, ρητά αποφεύχθηκε import έτοιμου community dashboard ID με άγνωστα/πιθανά SmartBFT metric
names). Helper `deploy/lib/monitoring.sh` (mirror του `mailpit.sh`: `dc_monitoring`/`monitoring_up`/
`monitoring_down`, με guard "λείπει το fabric-public"). Hooked στο `deploy/scripts/run-stack.sh`
ακριβώς όπως Keycloak/Mailpit — ανεβαίνει/κατεβαίνει αυτόματα μαζί με το default (χωρίς org-arg)
backend flow, και στο `local` mode.

**Ζωντανή επαλήθευση:** `http://localhost:9090/targets` → 10/10 targets (6 peers + 4 orderers) `UP`·
`http://localhost:3000` (admin/admin) → datasource + dashboard "Fabric Overview" auto-provisioned,
live data (`ledger_blockchain_height`=88 συνεπές σε όλα τα orgs, target health flat στο 1, scrape
duration 2-6ms) — screenshot επιβεβαιώθηκε από τον χρήστη. **Μηδενική επίδραση** στο υπόλοιπο stack:
συγκρίθηκε container uptime πριν/μετά (`peer0.*`/`orderer0.*`/`*-backend-1` όλα ίδιο "Up 2 hours"),
καμία επανεκκίνηση πουθενά. Rollback: `docker compose -p monitoring down -v` αφαιρεί τα πάντα χωρίς
ίχνος στο υπόλοιπο stack (ξεχωριστό project + volumes).

**Εκτός scope (ρητά, επόμενες φάσεις):** backend Go `/metrics` instrumentation, node-exporter/
cAdvisor (container resource metrics), Alertmanager, production/mesh wiring. Καμία αλλαγή σε
production κώδικα ή στο mesh deployment. Οδηγίες χρήσης/URLs → `RUNBOOK.md` Φάση 1.5.

---

## ✅ PREVIOUS CHECKPOINT (2026-07-24, κγ' συνεδρία)

**Πλαίσιο:** ο χρήστης βρήκε παλιό Mailpit screenshot με stale seed-data format και ζήτησε πλήρες
ground-up bring-up του stack από μηδενική κατάσταση (RUNBOOK.md, 4 φάσεις) για να επιβεβαιωθεί ότι ο
νέος seed κώδικας της κβ' συνεδρίας είναι live. Μετά ζήτησε γενική επιβεβαίωση real-time
cross-portal sync (χωρίς αλλαγές, μόνο παρατήρηση), και τέλος δύο στοχευμένα ερωτήματα μετά από
χειροκίνητο δικό του testing στο browser: (Α) δουλεύουν με ακρίβεια τα κουμπιά Άνοιγμα/Κλείσιμο
περιόδου; (Β) υπάρχει ήδη λογική επεξεργασίας/προσθήκης αγροτεμαχίων σε αίτηση δικαιωμάτων όσο η
προθεσμία είναι ανοιχτή — «μην το φτιάξεις ακόμα, μόνο έλεγξε».

### Α. Full RUNBOOK bring-up — καμία αναντιστοιχία
`network.sh up` → `run-stack.sh backend` → `run-stack.sh frontend` → `seed-all.sh`, με επαλήθευση σε
κάθε φάση (containers/block-height/health). Spot-check στον ΑΦΜ `900000005` του αρχικού screenshot
επιβεβαίωσε τον νέο κώδικα live (`ETHN0900000005` bank ref, όχι πια `PROV-…`). Παράγωγο: φρέσκος
πίνακας 24 showcase-σεναρίων δόθηκε στον χρήστη. Πλήρες detail → `tests/BUGS.md` (κγ' συνεδρία §Α).

### Β. Επεξεργασία αίτησης δικαιωμάτων — επιβεβαιώθηκε ότι υπάρχει ήδη, καμία υλοποίηση
Chaincode (`UpdateEntitlementRequest`) + backend (offline-signing dance) + frontend (ορατό κουμπί
«Επεξεργασία αίτησης» στο `Entitlements.tsx`, edit-mode στο `EntitlementRequest.tsx` με prefill +
«Προσθήκη»/«Αφαίρεση» αγροτεμαχίων) — όλα ήδη πλήρως wired και σωστά gated (μόνο όσο η προθεσμία
είναι ανοιχτή ΚΑΙ η αίτηση δεν έχει προχωρήσει σε verification). **Καμία γραμμή κώδικα δεν άλλαξε.**
Πλήρες detail → `tests/BUGS.md` (κγ' συνεδρία §Β).

### Γ. Campaign open/close κουμπιά — live-timed browser test, 4/4 σωστά
Προσωρινό Playwright script (git-untracked, διαγράφηκε μετά, καμία επιρροή σε production κώδικα):
login ως ΟΠΕΚΕΠΕ admin, πάτημα Άνοιγμα/Κλείσιμο και στα δύο παράθυρα (Δικαιώματα ΚΑΠ 2023-2027, ΕΑΕ
2026), polling 50ms στο badge ΑΝΟΙΧΤΗ/ΚΛΕΙΣΤΗ. **4/4 σωστές μεταβάσεις, καμία αντιστροφή, 89-148ms.**
Cross-checked απευθείας πάνω στο raw chaincode state (bypass UI cache) — ταίριαξε 1:1. Αιτία που
δουλεύει σωστά: η ένδειξη είναι πάντα server-derived (`campaign?.status`), όχι local state. Πλήρης
πίνακας χρόνων → `tests/BUGS.md` (κγ' συνεδρία §Γ).

### Δ. Real-time cross-portal sync — αρχιτεκτονικό εύρημα (όχι bug), νέο item #19
Repo-wide grep: **καμία WebSocket/SSE/socket.io υλοποίηση πουθενά** — ο συγχρονισμός είναι 100% React
Query polling/refetch. Ίδιο tab/portal ενημερώνεται ακαριαία μετά από δική του ενέργεια
(`invalidateQueries` σε κάθε mutation). Cross-tab/cross-portal ΔΕΝ είναι πραγματικά real-time: τα
περισσότερα org-admin dashboard queries (`useAdminOverview`/`useAllApplications`/`useEscalations`/
`usePaymentOrders`/`useEntitlementRequests` σε opekepe/aade-portal) δεν έχουν κανένα
`refetchInterval` — μόνο mount/window-refocus/same-tab invalidation. Ελάχιστες εξαιρέσεις με ρητό
polling: `observer-portal` (5s σε 1 query), `farmer-portal` (5s, μόνο όσο κάτι είναι "pending"),
`opekepe-portal` `useRegistrationRequests` (30s). Τίμια απάντηση στον χρήστη: όχι, δεν είναι όλα
ακαριαία real-time cross-portal σήμερα — είναι polling-interval-dependent ή refocus-dependent.
**Καμία αλλαγή κώδικα** (ρητή απαίτηση χρήστη: «μην αλλάξεις κάτι, απλά παρατήρησε»). Πλήρες detail
+ πιθανές λύσεις αν ζητηθεί fix → `tests/BUGS.md` item #19.

---

## ✅ PREVIOUS CHECKPOINT (2026-07-23, γ' συνεδρία)

**Πλαίσιο:** ο χρήστης είχε ανοιχτή παράλληλα και δεύτερη συνεδρία που δούλευε ανεξάρτητα. Στο τέλος
της ημέρας ζήτησε: (1) έλεγχο όλης της σημερινής δουλειάς — και της δικής μου και της άλλης συνεδρίας,
(2) επιβεβαίωση ότι η άλλη συνεδρία ολοκλήρωσε σωστά τη δική της δουλειά, (3) πλήρη ενημέρωση
memory.md/BUGS.md, (4) commit+push στο git main.

### Δ. Ολοκλήρωση Playwright specs (συνέχεια του Γ' παρακάτω)
Και τα δύο specs (`entitlement-request.spec.ts`, `subsidy-application.spec.ts`) ολοκληρώθηκαν, περνάνε
επαναλήψιμα σε απομόνωση, επαληθευμένα ανεξάρτητα μέσω API/CouchDB (όχι μόνο το πράσινο Playwright
tick). Προστέθηκε idempotency pattern (Fabric ledger state δεν μηδενίζεται όπως το off-chain
`registration_requests` row) — pre-check μέσω `GET /api/farmer/entitlements`/`GET
/api/farmer/my-applications` πριν την UI υποβολή, με fallback σε ανεξάρτητη επαλήθευση αν η κατάσταση
υπάρχει ήδη. Καμία αλλαγή σε production κώδικα — μόνο τα test αρχεία. Πλήρες detail →
[[e2e_playwright_specs_entitlement_subsidy]] (auto-memory).

### Ε. Επαλήθευση της άλλης συνεδρίας — 1 regression βρέθηκε+διορθώθηκε
Η άλλη συνεδρία είχε κάνει δύο ανεξάρτητα κομμάτια δουλειάς:
- **Αφαίρεση MOCK_MODE/mockData.ts από 6 org-staff portals** (`admin.ts`+`farmer.ts` σε aade/bank/
  ministry/observer/opekepe/regional-portal) — καθαρή, σωστή αφαίρεση των `if (MOCK_MODE) return
  MOCK_XXX` κλάδων + διαγραφή του `mockData.ts` (407 γραμμές/portal). Επαληθεύτηκε με grep σε όλα τα
  `src/` ότι δεν έμεινε κανένα import.
- **Realism βελτιώσεις στους seed generators** (`deploy/scripts/gen-citizens.sh`,
  `deploy/scripts/gen-external.sh`): πραγματικές προσωπικές email domains (gmail/yahoo/hotmail/...) στη
  θέση του fake `@citizen.gov.gr`, πραγματικός αλγόριθμος ISO 7064 MOD-97-10 IBAN checksum (bash,
  digit-by-digit, χωρίς bignum), realistic bank reference format, ποικιλία AMKA/εισοδήματος/ΔΟΥ/
  ασφαλιστικής κλάσης ανά showcase-αγρότη (πριν ήταν fixed values για όλους τους 200) — όλα decorative
  πεδία, ποτέ δεν διαβάζονται από chaincode business logic (επιβεβαιωμένο με grep). Και τα δύο script
  περάσαν `bash -n` syntax check.

**Regression που βρέθηκε:** στο `opekepe-portal/src/api/farmer.ts`, μαζί με τη σωστή αφαίρεση του
MOCK_MODE, αφαιρέθηκε ΚΑΤΑ ΛΑΘΟΣ και το adapter mapping (`mapFarmer`/`mapApplication`/
`mapApplications`/`mapEntitlements`/`mapHistory` από `./adapters`) — όλα τα query hooks επέστρεφαν raw,
unmapped ledger JSON. Θα προκαλούσε πραγματικό crash σε κάθε προβολή `FarmerDetail.tsx` (γραμμή 135:
`farmer.iban.slice(...)` — το ledger farmer object δεν έχει `iban`). **Σημαντική διευκρίνιση:** αυτό
αφορούσε ΜΟΝΟ το opekepe-portal — οι άλλοι 5 org-staff portals (aade/bank/ministry/observer/regional)
δεν είχαν ΠΟΤΕ `adapters.ts`/mapper functions (ούτε πριν τη σημερινή αλλαγή) — το `return data` raw ήταν
ήδη η προϋπάρχουσα συμπεριφορά τους, όχι κάτι που έσπασε σήμερα. Επιβεβαιώθηκε με `git show HEAD:...`
σύγκριση πριν αποδοθεί οπουδήποτε.

**Fix:** επαναφέρθηκε το adapter import + τα 5 mapper calls στο `opekepe-portal/farmer.ts`, ταυτόσημο
με την HEAD έκδοση μείον τους σωστά αφαιρεμένους MOCK_MODE κλάδους (επιβεβαιώθηκε με `diff` ενάντια στο
`git show HEAD:...` ότι η μόνη υπόλοιπη διαφορά είναι το MOCK_MODE removal). Όλα τα 7 touched frontends
(aade/bank/ministry/observer/opekepe/regional/farmer-portal) περάσαν `tsc --noEmit` καθαρά μετά το fix.

`docs/Architecture_Diagrams/` (untracked) αναγνωρίστηκε ως WIP διαγραμμάτων της συνεργάτιδας (ίδιο
πρότυπο με τα προηγούμενα commits «diagrams» της) — **δεν αγγίχτηκε, δεν μπήκε στο commit.**

**➡ Commit/push:** βλ. τέλος αυτού του section μετά την ολοκλήρωση.

---

## ✅ PREVIOUS CHECKPOINT (2026-07-23, β' συνεδρία)

**Πλαίσιο:** μετά το fix του α' (entitlement-allocation penalty), ο χρήστης ρώτησε αν όλα τα σενάρια
αγροτών έχουν πραγματικά δοκιμαστεί end-to-end, και αν τα unenforced πεδία του `policy.Eligibility`
(`minHectares`/`maxHectares`/`exclusionCriteria`) + `debtAmount` είναι bug. Μέσω AskUserQuestion ο
χρήστης επέλεξε ρητά δύο ενέργειες: (1) καταγραφή του κενού στο BUGS.md, ΟΧΙ fix· (2) live E2E test
αντιπροσωπευτικών σεναρίων ΕΑΕ.

### Α. Κενό `policy.Eligibility`/`debtAmount` — καταγράφηκε, δεν διορθώθηκε
`Eligibility.MinHectares`/`MaxHectares`/`ExclusionCriteria` και `TaxValidationPrivate.DebtAmount`
επικυρώνονται δομικά στη δημιουργία policy αλλά ποτέ δεν διαβάζονται στο `AssessEligibility` —
decorative πεδία. `AllowedFarmerCategories` είναι στην πράξη moot (το `farmer_contract.go` περιορίζει
ήδη την κατηγορία σε `{PROFESSIONAL,YOUNG}` prior). `MinAge` enforced αλλά από hardcoded 18 στο
`validateFarmer`, ΟΧΙ από την policy τιμή. Πλήρης λεπτομέρεια → `tests/BUGS.md` item 18 (κ' συνεδρία).
**Καμία αλλαγή κώδικα.**

### Β. Live E2E verification — 11 αντιπροσωπευτικά σενάρια, 11/11 ταίριαξαν ακριβώς
Πλήρες πέρασμα πάνω στο πραγματικό stack (πραγματικά Fabric tx, backend orchestration, CouchDB — όχι
mock): normal, νέος γεωργός (κάτω/πάνω από cap), tax-noncompliant αποκλεισμός, ποινές 0%/50%/100%,
πλήρης αποκλεισμός (~59% diff), δύο escalation σενάρια (ένα φυσιολογικό, ένα στο entitlement-cap
500), συνδυασμός 4 καθεστώτων. Όλα τα πεδία (`activeCount`/`totalValue`/`EligibleHa`/`DiffPct`/
`Excluded`/`FinalAmount`) ταίριαξαν 1:1 με τον χειροκίνητο υπολογισμό από τον ίδιο τον κώδικα (penalty
tiers, διπλός μηχανισμός 25% bonus νέου γεωργού, entitlement cap). Πλήρης πίνακας + μεθοδολογία →
`tests/BUGS.md` (κα' συνεδρία).

**Σημαντική διαφάνεια:** η πρώτη απόπειρα (11 άλλοι ΑΦΜ) απέτυχε πλήρως (όλα μηδέν/αποκλεισμένα) —
ΟΧΙ bug συστήματος, δικό μου test-harness λάθος (εικονικά parcelId που δεν ταίριαζαν με το πραγματικό
`regional-db-1` registry· το `backends/regional/main.go` σωστά μηδένισε την επαλήθευση γης).
Επιβεβαιώθηκε η αιτία μέσω container logs πριν αποδοθεί οπουδήποτε. Διορθώθηκε με φρέσκους ΑΦΜ +
πραγματικά parcelId από το registry. Σύνολο 22 ΑΦΜ άγγιξαν το dev σήμερα, μόνο dev/CouchDB επίδραση.

### Γ. Playwright specs για entitlement-request/subsidy-application — ΟΛΟΚΛΗΡΩΘΗΚΕ (βλ. γ' συνεδρία πάνω)
Το E2E test #Β επαληθεύει chaincode+backend+ledger, ΟΧΙ literal UI rendering. Βρέθηκε ότι το Playwright
tooling είναι ήδη πλήρως εγκατεστημένο (`@playwright/test@1.61.1`, browsers ήδη κατεβασμένα,
`tests/e2e/playwright.config.ts` με 7 portal projects) αλλά έλειπαν συγκεκριμένα specs για τις φόρμες
«Αίτηση χορήγησης δικαιωμάτων» και ΕΑΕ. Ο χρήστης ενέκρινε να γραφτούν+τρέξουν, ίδιο πρότυπο με το
ήδη υπάρχον `onboarding.spec.ts` (πραγματικό login, πραγματική φόρμα, πραγματικό backend, όχι mock).
Ολοκληρώθηκαν σε επόμενη (γ') συνεδρία της ίδιας ημέρας — βλ. section Δ πάνω.

---

## ✅ PREVIOUS CHECKPOINT (2026-07-23, α' συνεδρία)

**Πλαίσιο:** ρητό αίτημα να διορθωθεί **μόνο** ένα συγκεκριμένο, ήδη γνωστό bug
(`entitlement_allocation_contract.go:95`) — «με μεγάλη προσοχή, χωρίς να σπάσει τίποτα», με ρητή
επιβεβαίωση ότι όλο το υπόλοιπο σύστημα πρέπει να παραμείνει ακριβώς όπως είναι. Μετά το fix:
rebuild+redeploy, πλήρες test pass, live E2E, μετά UI-test οδηγίες προς τον χρήστη.

### Α. Το bug και το fix
`ApproveNationalAllocation` υπολόγιζε `baseCount := int(landVerif.EligibleHa)` — αγνοώντας τελείως το
`req.TotalDeclaredHa`. Fix: ίδιος ασύμμετρος μηχανισμός με το subsidy-chaincode (`min(δηλωμένα,
επίσημα)`, directional `hectareDiffPct`, `applyPenaltyRules` κατά της ενεργής policy — η υποδήλωση δεν
τιμωρείται ποτέ, Καν. (ΕΕ) 640/2014 άρ. 19). Νέα audit πεδία στο `NationalAllocation`
(`DeclaredHa`/`OfficialHa`/`HectareDiffPct`/`PenaltyFraction`/`Excluded`). 4 αρχεία άγγιξαν συνολικά
(3 chaincode + 1 test-assertion διόρθωση). Πλήρης λεπτομέρεια → `tests/BUGS.md` (ιθ' συνεδρία).

### Β. Ιστορικό — γιατί ξαναχρειάστηκε fix
Το ίδιο fix είχε γραφτεί+live-verified 2026-07-19 σε εκτός-σειράς συνεδρία, αλλά δεν έγινε ποτέ commit —
μπήκε σε `git stash` μαζί με deadline-gating δουλειά «για τη Νατάσα» και ξεχάστηκε εκεί, οπότε το bug
ήταν ζωντανό ξανά στο HEAD μέχρι σήμερα. Το fix τώρα είναι **φρέσκια υλοποίηση στο working tree**, ΟΧΙ
`git stash pop` (θα έσερνε μέσα και την πλέον ξεπερασμένη deadline-gating διαφορά — η ουσία της
τελευταίας καλύπτεται ήδη πλήρως από το campaign σύστημα της συνεργάτιδας). Το `stash@{0}` παρέμεινε
άθικτο.

### Γ. Redeploy + επαλήθευση
Rebuild Docker image + restart μόνο `entitlement-cc` σε 5 orgs — μηδενικό on-chain lifecycle αποτύπωμα
(`querycommitted` sequence αμετάβλητο και στα 3 chaincodes). `tests/unit/chaincodes` 77/87 (10
pre-existing άσχετες αποτυχίες στο policy-chaincode, επιβεβαιωμένο με stash-bisection ενάντια σε καθαρό
`main`)· `unit/backends`+`backends/internal` 100%· frontend vitest 240/247 (7 pre-existing άσχετες, ίδια
μέθοδος). **Live E2E** με πραγματική αλυσίδα ΑΑΔΕ→Περιφέρεια→ΟΠΕΚΕΠΕ-ΛΠΙΣ→Υπουργείο, δύο test-αγρότες:
ΑΦΜ 900000134 (25,00ha δηλωμένα = 25,00ha επίσημα → 0% ποινή → 25 δικαιώματα) και ΑΦΜ 900000785
(23,00ha δηλωμένα vs 20,00ha επίσημα, +15% υπερδήλωση → 50% ποινή → 10 δικαιώματα). Και τα δύο
`ENT_ALLOC::*` CouchDB docs ταίριαξαν 1:1 με τον χειροκίνητο υπολογισμό σε κάθε πεδίο. Καμπάνια επανήλθε
σε `CLOSED`.

### Δ. Documentation sync
`tests/BUGS.md` ενημερώθηκε (νέο update ιθ' συνεδρία — το bug δεν είχε καταγραφεί εκεί ποτέ πριν, τώρα
τεκμηριώνεται αναδρομικά μαζί με το fix). Αυτό το checkpoint + οι δύο σχετικές auto-memory εγγραφές
ενημερώθηκαν το ίδιο πέρασμα.

**➡ ΕΠΟΜΕΝΟ:** το fix ΔΕΝ έχει γίνει commit ακόμα — περιμένει το OK του χρήστη μετά το δικό του UI test.
Καμία άλλη εντολή εκκρεμεί.

---

## ✅ PREVIOUS CHECKPOINT (2026-07-21, α' συνεδρία)

**Πλαίσιο:** ρητό αίτημα «πολλά σοβαρά penetration tests, με προσοχή να μη σπάσει τίποτα, πρώτα report
μετά fixes» — με ρητή διόρθωση mid-task («μην τα τρέξεις από τερματικό, φτιάξε πρώτα αρχεία κώδικα στο
tests folder»). Μετά το report, ο χρήστης ζήτησε ανάλυση των
τελευταίων deployment-αλλαγών της συνεργάτιδας και το πώς αυτές διασταυρώνονται με τα pentest findings.

### Α. Νέο `tests/security/pentest.sh` — 36 OK / 20 findings, 0 HIGH/CRITICAL
Πλήρεις λεπτομέρειες → `tests/BUGS.md` update ιη' συνεδρία. Σύνοψη: auth enforcement (401) σωστό
παντού (6/6 orgs, read+write, με/χωρίς garbage token)· OAuth/PKCE hardening επιβεβαιωμένο (open-redirect
μπλοκαρισμένο, PKCE-downgrade μπλοκαρισμένο, unknown client μπλοκαρισμένο, νόμιμο flow ΔΕΝ σπάει)·
καμία injection δεν πέρασε. Το μόνο finding με ουσία: `/api/internal/tax-screen` (AADE :8091) είναι
σκόπιμα Keycloak-exempt αλλά η θύρα είναι δημοσιευμένη `0.0.0.0` — χαμηλό ρίσκο σε dev/localhost,
ουσιαστικό μόλις υπάρξουν πραγματικά μηχανήματα σε home LAN (βλ. §Γ). 7 LOW: λείπουν security headers
στα portal nginx configs. Wired σε νέο `make test-pentest` (ΔΕΝ στο `test-all` — audit ενέργεια).
Bug βρέθηκε ΚΑΙ διορθώθηκε ΣΤΟ ΙΔΙΟ ΤΟ SCRIPT (URL-encoding artifact στο injection-test helper), όχι στο
σύστημα. **Καμία διόρθωση στο ίδιο το σύστημα ακόμα** — ρητά «πρώτα report».

### Β. Ανακάλυψη — η deployment architecture έχει ήδη προσπεράσει τη 2026-07-08 απόφαση
Η απόφαση Headscale/Tailscale (§ Production Infra Decision, 2026-07-08) είναι **στην πράξη
εγκαταλελειμμένο** —
`deploy/infra/tailscale/hosts.env` υπόλειμμα, δεν ενημερώθηκε πρόσφατα. Η συνεργάτιδα έχει περάσει από
δύο γενιές WireGuard:
- **v2** `deploy/infra/wireguard/` (commit `34c82de`, DuckDNS-based dynamic IP + router port-forwarding
  + SSH-push distribution από τον orchestrator) — λειτουργικό αλλά με εξαρτήσεις (DuckDNS, port-forward).
- **v3** `deploy/infra/wg/` (commit `c4b45e0`, ΧΘΕΣΙΝΟ/τελευταίο, 2026-07-20 22:41) — ξαναγραμμένο:
  IPv6-over-underlay με σταθερό suffix (`ip token`), ΚΑΝΕΝΑ DNS/port-forwarding, pull-model (κάθε
  μηχάνημα τρέχει `setup-node.sh` τοπικά, δίνει pubkey out-of-band), + WiFi power-save OFF systemd unit
  (άμεση διόρθωση για το Orderer Consensus Stall Incident, 2026-07-17) + no-sleep laptop config.
  **ΗΜΙΤΕΛΕΣ**: λείπει το αντίστοιχο του `gen-mesh.sh` για IPv6 (μόνο `nodes.conf`+`setup-node.sh`).

### Γ. Production/mesh test-plan — 9 κατηγορίες, deferred μέχρι να ολοκληρωθεί το v3
Καταγράφηκε αναλυτικά σε `tests/BUGS.md` item #17 + `roadmap.md` βήμα 2α: mesh connectivity· IPv6
roaming/prefix-rotation resilience (η ουσία του v3 design)· Fabric πάνω από πραγματικό WAN (latency/
jitter/MTU)· soak test για το wifi-power-save fix· host firewall/segmentation audit (φυσική επέκταση
του §Α pentest.sh, μόλις υπάρξει πραγματικό `10.10.0.x` mesh IP)· Oracle↔internal-mesh segmentation·
cross-distro validation· failure/partition self-healing· DNS/FQDN provisioning. Καμία από αυτές
καλύπτεται σήμερα — όλο το υπάρχον test suite τρέχει σε ΕΝΑ μηχάνημα (Docker bridge), το mesh είναι
εντελώς νέο layer. Update επίσης roadmap.md (`10 | Production Infra` σβήστηκε το ψευδές "✅ DONE" claim
για Tailscale/Headscale, νέο βήμα 2/2α για το mesh + test-plan). Η παλιά § Production Infra Decision
πιο κάτω σε αυτό το αρχείο έχει μείνει stale (ακόμα λέει Headscale/Tailscale) — δεν ξαναγράφτηκε ακόμα.

**➡ ΕΠΟΜΕΝΟ:** καμία εντολή εκκρεμεί από το χρήστη αυτή τη στιγμή — περιμένουμε είτε συνέχεια του v3
mesh (η συνεργάτιδα) είτε απόφαση για το ποια findings του §Α διορθώνονται τώρα vs μετά το mesh. Καμία
commit (working tree μόνο).

---

## ✅ PREVIOUS CHECKPOINT (2026-07-20, δ' συνεδρία)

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
                ├── scripts/           DEV driver — δεν μπαίνει στο sparse-checkout των φορέων:
                │                      network.sh · run-stack.sh (backends→frontends) · gen-env.sh
                │                      seed-all.sh (ΕΝΙΑΙΟ seed: policy → gen-citizens.sh bulk AADE →
                │                      gen-external.sh bulk γη/ΛΠΙΣ/τράπεζα/απόθεμα)
                ├── show-farmer.sh     inspector ενός αγρότη (mode-aware). ΕΚΤΟΣ scripts/ επίτηδες:
                │                      αρχείο απευθείας στο deploy/ έρχεται με το cone-mode sparse-
                │                      checkout, όπως τα topology.conf/versions.env — άρα τρέχει και
                │                      στους φορείς, για το δικό τους μητρώο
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
| 10 Production Infra | ⚠️ **SUPERSEDED** — Tailscale/Headscale εγκαταλείφθηκε· τρέχον = WireGuard-over-IPv6 mesh v3 (`deploy/infra/wg/`), **ΗΜΙΤΕΛΕΣ** |
| Unified deploy/ tree (dev+prod modes) | ✅ DONE — LIVE (single-host) |
| Keycloak SSO (dev) | ✅ SEEDED & FUNCTIONAL |
| E2E flow (dev) | ✅ PROVEN LIVE (PAYMENT_COMPLETE στο ledger) |
| **Farmer authentication (FarmersMSP self-custody)** | ✅ **DONE & live-verified (2026-07-12)** |
| **Wallet (real CSR + offline signing)** | ✅ **DONE & live-verified (2026-07-12)** |
| **UI/UX + λειτουργικά κουμπιά (real logos)** | ✅ **DONE** — reskin «Χαρτί & Μελάνι» σε 6 org-portals + Taxisnet (2026-07-24/25)· απομένει μόνο προαιρετικό aesthetic upgrade farmer-portal (§13/§14) |
| **IPFS/Kubo diploma-gate (dev)** | ✅ **DONE & μόνιμος κανόνας** (2026-07-26) — prod gated στο mesh |
| **Πολλαπλών-hosts δίκτυο παραγωγής (WireGuard-over-IPv6 mesh v3)** | 🔜 **ΕΠΟΜΕΝΟ** — ΗΜΙΤΕΛΕΣ, από τη συνεργάτιδα |
| Production/mesh test-plan (9 κατηγορίες) | TODO — ξεκλειδώνει μόλις ολοκληρωθεί το mesh |
| Keycloak σε prod (TLS + real domains) | TODO |
| Oracle VM (Nginx SSL + δημόσιο farmer-portal) | TODO |
| Plan 8 formal E2E σενάρια · Plan 9 demo/thesis | TODO |

Σειρά υλοποίησης εκκρεμών: **mesh v3 → mesh test-plan → IPFS prod activation → Keycloak prod →
Oracle VM → rest**. (Το UI/UX βήμα ολοκληρώθηκε 2026-07-25.)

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
# ./show-farmer.sh <afm>             # dump δεδομένων ενός αγρότη σε όλα τα συστήματα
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
- **07. FRONTENDS OVERVIEW** — επισκόπηση των 7 React apps.
- **08. PORTALS** — 6 org portals + farmer portal.
- **09. FARMER SELF-CUSTODY (FarmersMSP)** — πλήρης οδηγός + ordered run steps (ΝΕΟ).
- **11. GOV PORTAL RESKIN FORMULA** — η επαναχρησιμοποιήσιμη συνταγή «Χαρτί & Μελάνι» ανά org.
- **12. IPFS DIPLOMA STORAGE** — ιδιωτικό Kubo, 2 κόμβοι (ΟΠΕΚΕΠΕ + Υπουργείο), CID → `Farmer.DegreeIPFS`.
- **13. E2E TESTING SCENARIOS GUIDE** — οδηγός χειροκίνητου ελέγχου, έναν αγρότη ανά σενάριο.
- **14. LOGIC ISSUES REGISTER (ΛΠ)** — **σχεδιαστικά κενά, ΟΧΙ bugs**: ο κώδικας κάνει ό,τι γράφτηκε
  αλλά η προδιαγραφή είχε τρύπα. ΛΠ-01…ΛΠ-07 (ΛΠ-05 λύθηκε· ΛΠ-06/07 ανοιχτά). Το `tests/BUGS.md`
  μένει για ό,τι όντως σπάει.

---

## 12. ΠΡΟΑΙΡΕΤΙΚΟ (on-hold) — Κυβερνητικό redesign των 6 org-portals

> **Κατάσταση: ✅ ΟΛΟΚΛΗΡΩΘΗΚΕ 2026-07-24/25** — υλοποιήθηκε ως reskin «Χαρτί & Μελάνι» σε ΟΛΑ τα 6
> org-portals + Taxisnet (βλ. **CHECKPOINT 2026-07-25 κε'** στην κορυφή + `docs/11. GOV PORTAL RESKIN
> FORMULA.md`). ⚠️ **Η «Πολιτική σημάνσεων» παρακάτω (2026-07-21: κανένα πραγματικό λογότυπο/χρώμα
> υπαρκτού φορέα) ΑΝΑΤΡΑΠΗΚΕ ΡΗΤΑ** από τον χρήστη — τελικά χρησιμοποιήθηκαν πραγματικά θεσμικά χρώματα,
> πραγματική vector σημαία ΕΕ και generated brand seals ανά org. Τα παρακάτω κρατούνται ως **ιστορικό**.

**Πρόβλημα (verified live στον κώδικα 2026-07-18):** τα 6 org-portals (opekepe/aade/regional/
ministry/bank/observer) είναι **byte-identical scaffold templates** — ίδιο `index.css` (Inter font,
Tailwind slate `#f8fafc`/`#0f172a` defaults), ίδιο generic split-hero-gradient `Login.tsx`, ίδιο
`Card.tsx` (`bg-white rounded-xl shadow-sm`) — μόνο το accent χρώμα διαφέρει ανά org. Κλασικό
"AI-generated SaaS" look. Το `public/icons.svg`/`favicon.svg` σε κάθε portal είναι ΚΥΡΙΟΛΕΚΤΙΚΑ
scaffold leftovers (Bluesky icon sprite + μοβ Vite-placeholder `fill="#863bff"`) — κανένα πραγματικό
λογότυπο οργανισμού. **Καλή είδηση:** το in-app `components/logos/OrgLogo.tsx` (custom SVG λογότυπα
ΟΠΕΚΕΠΕ/ΑΑΔΕ/Περιφέρεια/Υπουργείο/Τράπεζα/EU-Observer) είναι ήδη καλής ποιότητας και shared/identical
με το farmer-portal — δεν χρειάζεται δουλειά εκεί.

**Πολιτική σημάνσεων (αποφασίστηκε 2026-07-21, ισχύει μέχρι ρητή νέα οδηγία):** ΚΑΝΕΝΑ πραγματικό
επίσημο λογότυπο/σήμα/badge υπαρκτού φορέα (ΟΠΕΚΕΠΕ, ΑΑΔΕ, Υπ. Αγροτικής Ανάπτυξης, EU emblem, gov.gr
wordmark) — ούτε ως "λογότυπο" ούτε ως "σήμανση", ο χρήστης ρητά διευκρίνισε ότι εννοεί και τα δύο.
Λόγος: αυτά υπάρχουν ειδικά για να σηματοδοτούν γνησιότητα κρατικής αρχής· η αναπαραγωγή τους σε
fictional portal (ακόμα κι αν είναι staff-facing μέσω Keycloak, όχι citizen-facing) παραμένει
impersonation οπτικής ταυτότητας πραγματικού φορέα, ανεξάρτητα από πρόθεση/deployment scope. Ίδια
πολιτική ισχύει και για το Taxisnet-style login flow στο farmer-portal (συζητήθηκε ίδια συνεδρία,
ίδιο σκεπτικό — δεν έγινε αλλαγή εκεί). Αντ' αυτού: **δικά μας custom θεσμικά badges** (π.χ.
"ψηφιακή υπογραφή επιβεβαιωμένη", accessibility-compliance badge) που ακολουθούν τη *μορφή*
πραγματικών κρατικών σημάνσεων χωρίς να είναι σήμα συγκεκριμένου υπαρκτού φορέα. Επιπλέον: **μηδέν
emoji** σε ολόκληρο το UI/UX των org-portals.

**Σχέδιο όταν ξεκινήσει:**
1. **Custom θεσμικά λογότυπα/badges** (ΟΧΙ sourcing πραγματικών επίσημων σημάτων — βλ. Πολιτική
   σημάνσεων πάνω) — το ήδη-υπαρκτό `OrgLogo.tsx` μένει η βάση· προστίθενται custom-φτιαγμένα
   θεσμικά badges/σφραγίδες τύπου κρατικού εγγράφου. Για Περιφέρεια και Τράπεζα χρειάζεται απόφαση
   χρήστη ποιο **fictional** όνομα/ταυτότητα να χρησιμοποιηθεί (όχι πια "ποια πραγματική Περιφέρεια",
   αφού δεν αντιγράφουμε υπαρκτό φορέα).
2. **Κοινή θεσμική γραμματική** = έμπνευση δομής/τυπογραφίας (ΟΧΙ verbatim κλώνος) από πραγματικά,
   δημόσια, ελεύθερα design systems: gov.gr Design System (`@digigov/css`), **GOV.UK Design System**,
   EU/ECL preset (`@ecl/preset-ec`), **USWDS** — header/breadcrumbs/footer πρότυπο, Roboto/Commissioner
   font, `#003375`-τύπου βάση χρώμα (Roboto = ρητή εξαίρεση στη λίστα απαγορευμένων generic fonts,
   μόνο υπό gov.gr DS-ύφος adoption — βλ. auto-memory `design_skills_stack.md`). Αν χρησιμοποιηθεί
   literal package (π.χ. `@digigov/css`), το built-in emblem/wordmark markup του header component
   αντικαθίσταται με τα custom badges — δεν χρησιμοποιείται ως έχει.
3. **Διαφοροποίηση ανά org μέσα σε αυτή τη γραμματική**: το οργανωσιακό χρώμα γίνεται δευτερεύον
   accent (κουμπιά/active-nav/badges), όχι ολόκληρη ταυτότητα όπως τώρα — ώστε τα 6 να μοιάζουν
   "αδέρφια από την ίδια κυβέρνηση" αντί για άσχετα SaaS με διαφορετικό χρώμα.
4. **Ρεαλιστικό αλλά πρωτότυπο περιεχόμενο** σε home/header/footer: σωστή θεσμική γλώσσα/register,
   πραγματικές συμβάσεις (νομικές αναφορές, "τελευταία ενημέρωση", σωστή δομή μενού) — ΟΧΙ αντιγραφή
   λέξη-προς-λέξη πραγματικού κειμένου από opekepe.gr/aade.gr κλπ.
5. **Pipeline εκτέλεσης**: `frontend-design` (ground rules/entry) → `ui-ux-pro-max` (style/palette
   ανά org) → `impeccable` (craft/audit/polish ανά σελίδα) → `vercel-web-design-guidelines` (τελικό
   QA). Επιπλέον όπου χρειάζεται: `dataviz` (dashboards/στατιστικά, π.χ. ΟΠΕΚΕΠΕ admin σελίδες),
   `webapp-testing`/`verify` (functional validation μετά το redesign, όχι μόνο οπτικό QA).
6. **Πιθανό μελλοντικό εργαλείο**: Figma Dev Mode MCP server — θα επέτρεπε ανάγνωση ακριβών design
   tokens από νόμιμα δημόσια Figma community kits πραγματικών gov design systems (GOV.UK DS, USWDS)
   αντί για μάντεμα. Συζητήθηκε 2026-07-21, ΔΕΝ έχει στηθεί — χρειάζεται interactive OAuth setup
   (`claude mcp add`/`/mcp`), δεν μπορεί να γίνει σε non-interactive session.

**Χρόνος (εκτίμηση):** όχι 6× ίδιο κόστος. Το 1ο portal (πρόταση: ΟΠΕΚΕΠΕ, το πιο σύνθετο/5 admin
σελίδες) κουβαλάει τη βαριά δουλειά — shared shell + custom badges (κοινό υλικό για όλα, χωρίς πλέον
την πολυπλοκότητα πραγματικού-λογότυπου sourcing/αδειοδότησης). Τα επόμενα 5 = επαναχρησιμοποίηση
shell + αλλαγή accent + λιγότερες σελίδες το καθένα → πολύ πιο γρήγορα. Δομή "1 βαρύ + 5 ελαφριά",
όχι "6× το ίδιο".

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

## 13. ΠΡΟΑΙΡΕΤΙΚΟ (on-hold) — Αισθητική αναβάθμιση UI/UX farmer-portal

> **Κατάσταση: ιδέα/brainstorm, ΔΕΝ ξεκίνησε.** Συζητήθηκε 2026-07-21. Καθαρά αισθητικό —
> **η λειτουργικότητα είναι ήδη άρτια και δεν αγγίζεται** (ρητή οδηγία χρήστη). Χτίζεται *πάνω*
> στην υπάρχουσα ταυτότητα ([[farmer_portal_web3]]: dark/glass/network, Manrope+JetBrains,
> emerald/blue), δεν την αντικαθιστά.

**Εγκεκριμένες ιδέες effects/animations** (ό,τι ειπώθηκε ΕΚΤΟΣ από ένα σημείο — βλ. Απορρίφθηκε):
- **Φόντο/βάθος**: aurora/gradient-mesh blobs που μετατοπίζονται αργά πίσω από τα glass panels·
  grain/noise texture overlay πάνω σε gradients (σπάει το "flat AI gradient" look)· ambient
  cursor-spotlight glow σε σκούρο φόντο.
- **Οπτικοποίηση πραγματικών δεδομένων** (όχι fake — αυτό είναι που τα κάνει πραγματικά
  εντυπωσιακά): animated block-confirmation όταν επιβεβαιώνεται πραγματική συναλλαγή στο ledger·
  verification-chain κόμβοι που ανάβουν διαδοχικά με πραγματικά chaincode status events·
  odometer-style count-up σε ποσά **μόνο** μεταξύ πραγματικών τιμών (ΠΟΤΕ arbitrary/placeholder
  ενδιάμεσες τιμές — θα ήταν παραπλανητικό για τον αγρότη)· decrypt/scramble-reveal effect σε
  πραγματικό txId.
- **Micro-interactions**: magnetic buttons σε primary CTAs· glass cards με 3D tilt-on-hover + glare
  sweep· skeleton loaders σε "scanning shimmer" στυλ αντί για γενικά γκρι κουτιά· spring-physics
  micro-animation σε success states.
- **Πλοήγηση**: shared-element page transitions (Framer Motion `layoutId`)· staggered scroll-reveal
  choreography· Cmd+K command palette (προσοχή σε conflicts με shortcuts του wallet extension).
- **Real-time ζωντάνια**: WebSocket-driven toast notifications με animation σε πραγματικά events
  (π.χ. έγκριση αίτησης)· προαιρετικό, toggle-able sound design σε confirm/error actions.

**Απορρίφθηκε ρητά:** ορατός network/peers-count indicator (πόσοι κόμβοι online κλπ.) — ο χρήστης
έκρινε ότι δεν ταιριάζει στην οπτική γωνία του αγρότη· αυτό είναι πιο θεσμικό/observer-portal
concept, όχι farmer-facing.

**Guardrails υλοποίησης (functionality-safety, συμφωνήθηκαν 2026-07-21):**
- Όλα τα effects = επίπεδο παρουσίασης πάνω στα υπάρχοντα data-fetching hooks/state — ΠΟΤΕ αλλαγή
  στο πώς έρχονται/ενημερώνονται τα δεδομένα.
- Animated αριθμοί interpolate ΜΟΝΟ μεταξύ δύο πραγματικών τιμών που έχουν όντως έρθει από backend.
- Έλεγχος DOM/selector σταθερότητας αν υπάρχουν Playwright E2E specs στο farmer-portal δεμένα σε
  συγκεκριμένα elements.
- Wallet-signing flow (το πιο κρίσιμο σημείο του portal) μένει ελαφρύ/γρήγορο — καθόλου βαριά
  animation εκεί.
- Σύσταση δόσης: 6-8 effects καλά εκτελεσμένα (μέσω `impeccable` πολλαπλά περάσματα) > 20 effects
  μαζί, που ειρωνικά είναι το πιο κλασικό "AI overdid it" tell.
- Μετά την υλοποίηση: ίδιο targeted smoke-test (login, live sync, wallet signing) όπως παντού αλλού
  στο project, όχι μόνο οπτικό QA.

**Skills/εργαλεία:** ίδιο pipeline `frontend-design` → `ui-ux-pro-max` → `impeccable` →
`vercel-web-design-guidelines`, + `dataviz` (wallet/on-chain ιστορικού γραφήματα). Καμία ειδική
"Web3 dApp" skill δεν υπάρχει σήμερα ξεχωριστά — τα γενικά design skills καλύπτουν επαρκώς με σωστή
πρόθεση/παραμέτρους. Πραγματικά effects/animations = κώδικας (Framer Motion, προαιρετικά React
Three Fiber/Three.js για 3D/particle, CSS `backdrop-filter`/`clip-path` για glassmorphism) — **όχι**
κάτι που παράγεται από MCP server· το MCP είναι για πρόσβαση σε εξωτερικά δεδομένα/εργαλεία, όχι
πηγή animation.

**MCP servers που αξίζει να στηθούν** (κανένα δεν έχει στηθεί ακόμα — χρειάζονται interactive OAuth
μέσω `claude mcp add`/`/mcp`, δεν γίνεται σε non-interactive session):
- **Figma Dev Mode MCP** — ανάγνωση ακριβών design tokens· επιπλέον αξία αν φτιαχτεί λογαριασμός:
  single source of truth για tokens (χρώματα/spacing/easing curves)· Smart Animate prototyping πριν
  τον κώδικα· community Web3/dashboard UI kits ως νόμιμη αναφορά· Dev Mode inspect→ακριβείς τιμές·
  visual docs για την παρουσίαση της πτυχιακής.
- **Chrome DevTools MCP** (επίσημο, Google) — profiling animations live (frame rate, layout
  thrashing), πραγματικά console errors.
- **Playwright MCP** (επίσημο, Microsoft) — persistent browser automation/screenshots.
- **Context7** — ζωντανή τεκμηρίωση βιβλιοθηκών (Framer Motion/R3F/GSAP), αποφεύγει hallucinated API.
- **shadcn MCP** — αν χρησιμοποιηθούν shadcn/ui components, τραβάει το πραγματικό source.

**Μοντέλο υλοποίησης:** ο χρήστης ρώτησε Sonnet vs Opus για "καλύτερη δυνατή απόδοση" σε αυτού του
είδους taste-heavy/judgment-heavy δουλειά· σύσταση: **Opus** για το πρώτο, βαρύ πέρασμα που ορίζει
κατεύθυνση + τα `impeccable` audit περάσματα (εκεί κρίνεται η ποιότητα)· Sonnet αρκετό για μηχανικό
follow-through σε ήδη-εγκεκριμένο pattern. Αναφέρθηκε επίσης ως ιδέα το μοντέλο "Fable 5"
(`claude-fable-5`) — εφικτό μόνο ως per-subagent `model` override στο Agent tool, όχι ως αλλαγή
μοντέλου σε ολόκληρο το session (αυτό γίνεται από τον χρήστη μέσω `/model`). Καμία τελική απόφαση
Opus vs Fable 5.

Related: [[gov_portal_redesign_plan]] (ίδια πολιτική σημάνσεων principle, εκεί εφαρμόστηκε σε
org-portals)· [[farmer_portal_web3]] (η υπάρχουσα ταυτότητα πάνω στην οποία χτίζεται αυτό)·
[[design_skills_stack]] (skills pipeline).

---

## 14. ΠΡΟΑΙΡΕΤΙΚΟ (wave 2, μετά το §13) — Βαριά 3D/graphics ιδέες farmer-portal

> **Κατάσταση: δεύτερο κύμα ιδεών, ρητά ΜΕΤΑ το §13.** Ο χρήστης είπε ρητά "πρώτα να δούμε αν
> γίνουν αυτά στην πρώτη υποσημείωση και μετά βλέπουμε για αυτά" (2026-07-21) — σειρά εκτέλεσης:
> §13 πρώτα, αυτό το §14 μόνο αν/όταν το §13 έχει δοκιμαστεί/εγκριθεί. Ίδιο πλαίσιο ισχύει: καθαρά
> αισθητικό, η λειτουργικότητα δεν αγγίζεται, brainstorm — δεν έχει ξεκινήσει τίποτα.

**Flip "ψηφιακή ταυτότητα" κάρτα** (λεπτομέρεια πάνω σε idea του §13): προτεινόμενη θέση = σελίδα
"Η ταυτότητά μου" ή στο ήδη υπάρχον wallet section (εκεί που δείχνεται σήμερα public key/address).
Μπροστά: όνομα, avatar, αριθμός μητρώου, portal branding, custom security-pattern (ΟΧΙ αντιγραφή
πραγματικής κρατικής ταυτότητας — ίδια πολιτική σημάνσεων με §12/§13). 3D flip (perspective
rotateY) → πίσω: πραγματικά στοιχεία επαλήθευσης (MSP identity/cert fingerprint, self-custody
status, κατάσταση ανά φορέα ΑΑΔΕ/Περιφέρεια/ΟΠΕΚΕΠΕ/Υπουργείο).

**3D αντικείμενα μέσα στις σελίδες (React Three Fiber/Three.js):**
- Περιστρεφόμενος γυάλινος κύβος block στη σελίδα ledger — πραγματικό hash λάμπει στην επιφάνεια,
  νέα blocks στοιβάζονται πάνω στα προηγούμενα
- 3D terrain mesh στη σελίδα αγροτεμαχίων, βασισμένο σε πραγματικά δεδομένα GetFarmerParcels,
  orbit/tilt controls
- 3D νόμισμα-token flip animation σε πληρωμή επιδότησης (δικό μας custom coin, όχι πραγματικό
  νόμισμα)
- Έγγραφο/πιστοποιητικό που "ξεδιπλώνεται" σε 3D τη στιγμή έγκρισης δικαιώματος
- 3D card-stack (πραγματικά Three.js planes, όχι fake CSS parallax) για ιστορικό αιτήσεων
- Floating grain/σπόρος particles με depth-of-field στο login/landing

**Βαριά graphics/shader ιδέες** (εφικτά λόγω δυνατού hardware, ρητά αναφέρθηκε από χρήστη "έχουμε
πολύ δυνατά μηχανήματα" 2026-07-21):
- Live GLSL fluid/liquid-metal shader background (πραγματική real-time κίνηση, όχι static gradient)
- Αληθινό γυαλί με refraction/reflection (Three.js environment maps) στα glass panels αντί για
  faked CSS blur
- Volumetric lighting/bloom post-processing (Three.js EffectComposer)
- Animated Sankey-style flow diagram στη σελίδα επιδοτήσεων (σωματίδια ρέουν ΕΕ/εθνικός
  προϋπολογισμός → ΟΠΕΚΕΠΕ → αγρότης)
- Isometric "ψηφιακό δίδυμο" του αγροκτήματος, ανανεώνεται με πραγματικά δεδομένα (αγροτεμάχια/
  καλλιέργειες)
- Chart morphing (D3 + Framer Motion) σε αλλαγή φίλτρου/εύρους αντί για απότομο cut
- Πλήρες hero animated illustration ελληνικής υπαίθρου στο landing, layered parallax
- Depth-of-field εστίαση σε στοιχεία φόντου
- Particle burst σε ορόσημα (πληρωμή/έγκριση) με θεματικό υλικό (π.χ. χρυσοί κόκκοι σιταριού) αντί
  για generic confetti
- Πραγματικός καιρός περιοχής του αγρότη ως ατμοσφαιρικό layer φόντου (λειτουργικό + όμορφο μαζί)

**Guardrail (ίδιο με §13, ισχύει ξεχωριστά εδώ):** το wallet-signing flow μένει ελαφρύ/CSS-SVG
pseudo-3D, ΟΧΙ πλήρες WebGL εκεί, ανεξάρτητα πόσο δυνατό είναι το hardware.

**Σημείωση μελλοντικής ασφάλειας** (όχι περιορισμός τώρα): graceful-degradation switch για
ενδεχόμενο πραγματικοί αγρότες σε πιο αδύναμες συσκευές αργότερα — απλά να το έχουμε υπόψη.

Related: [[design_skills_stack]] (skills pipeline)· βλ. §13 πάνω για wave 1 (πρέπει να προηγηθεί
πριν εξεταστεί αυτό).

---

## 15. ΑΝΟΙΧΤΑ ΓΙΑ ΣΥΖΗΤΗΣΗ — IPFS φωτογραφίες, PDF έγγραφα, seed/DB ρεαλισμός (2026-07-21)

> **Κατάσταση: μόνο συζήτηση, καμία απόφαση, τίποτα δεν έχει ξεκινήσει.** Πλατύτερο από το
> farmer-portal — αγγίζει IPFS infra, PDF στρατηγική σε ΟΛΑ τα org-portals, και seed/DB μεθοδολογία
> σε επίπεδο project.

**1. Θέση 3D flip ταυτότητας σε σχέση με το wallet extension**: το extension popup μένει συμπαγές
(identity chip + κουμπί "Προβολή Ψηφιακής Ταυτότητας"), η πλήρης 3D εμπειρία ζει στο farmer-portal
— ίδιο μοτίβο με το ήδη υπάρχον PIN/lock split (ασφάλεια-ενέργειες στο extension, πλούσια
προβολή στο portal). Βλ. [[farmer_portal_ui_upgrade_plan]] §13/§14 για το ίδιο το concept της
κάρτας.

**2. IPFS για πραγματικές φωτογραφίες αγροτών**: αρχιτεκτονική = upload → IPFS → μόνο το CID
γράφεται on-chain (ΠΟΤΕ binary blob στο ledger — σωστό pattern). Σημείωση: προτιμότερο self-hosted/
ιδιωτικό IPFS node (Kubo) αντί για δημόσιο pinning service — μια πραγματική προσωπική φωτογραφία σε
δημόσιο IPFS γίνεται πρακτικά μη αναστρέψιμη μόλις pinned από άλλους. Ίδια φιλοσοφία data
sovereignty με τα ήδη υπάρχοντα per-org Postgres εξωτερικά μητρώα.

**3. PDF στρατηγική ανά org-portal**:
- ΟΠΕΚΕΠΕ: Βεβαίωση υποβολής ΕΑΕ, Απόφαση έγκρισης/απόρριψης δικαιώματος, Ετήσιο εκκαθαριστικό
- ΑΑΔΕ: Φορολογική ενημερότητα, Εκκαθαριστικό φόρου εισοδήματος
- Περιφέρεια: Κτηματολογικό απόσπασμα/τοπογραφικό διάγραμμα
- Υπουργείο: Απόφαση κατανομής εθνικού αποθέματος, στυλ αναφοράς ΦΕΚ/κανονιστικής πράξης
- Τράπεζα: Βεβαίωση IBAN, αποδεικτικό κατάθεσης πληρωμής
- Farmer-portal: Βεβαίωση Ψηφιακής Ταυτότητας, ετήσιο συνοπτικό PDF

Ο ρεαλισμός εδώ πηγάζει από τη **μορφή** (αριθμός πρωτοκόλλου, μορφή ΑΔΑ, "Ακριβές αντίγραφο"
boilerplate, θέση υπογραφής χωρίς πραγματικό όνομα) — ΟΧΙ από πραγματικά σήματα/λογότυπα. Ίδια
πολιτική σημάνσεων με [[gov_portal_redesign_plan]] §12, επεκτεινόμενη ρητά και σε έγγραφα.

**4. Μεθοδολογία ρεαλισμού seed-data/εξωτερικών βάσεων** (project-wide, όχι μόνο farmer-portal):
- Στατιστικά ρεαλιστικές κατανομές (μέγεθος αγροκτήματος, ηλικία, γεωγραφικά συνεπείς καλλιέργειες)
- Referential συνέπεια μεταξύ των 5 org Postgres βάσεων — το ίδιο ΑΦΜ λογικά συνεπές παντού, όχι
  ανεξάρτητα παραγόμενες "νησίδες" δεδομένων ανά βάση
- Χρονική ρεαλικότητα δεμένη με το πραγματικό ΚΑΠ ημερολόγιο, πολυετές ιστορικό όχι μόνο ένα snapshot
- Σκόπιμη "ατέλεια"/edge cases (εκκρεμείς αιτήσεις, χαμένες προθεσμίες) — 100% καθαρά εγκεκριμένα
  δεδομένα παντού είναι το ίδιο tell
- Έγκυρα identifiers (ΑΦΜ με σωστό check-digit, σωστοί κωδικοί ΔΟΥ/ΚΑΔ, ΤΚ συνεπής με δήμο)
- Ρεαλιστική κατανομή συχνότητας ονομάτων, όχι επανάληψη λίγων test ονομάτων
- Πλήρες audit trail ανά αίτηση (ρεαλιστικά χρονικά κενά μεταξύ σταδίων, όχι ίδιο timestamp)

**Why:** στόχος μέγιστου production-grade ρεαλισμού ("να μην μπορεί να διακρίνει άνθρωπος ότι το
έκανε AI") μέσω σωστής μεθοδολογίας/δομής, ρητά ΟΧΙ μέσω αντιγραφής υπαρκτών φορέων — συνεπές με
την πολιτική σημάνσεων που ισχύει ήδη σε §12/§13/§14.

Related: [[farmer_portal_ui_upgrade_plan]], [[gov_portal_redesign_plan]], [[seed_all_unified]],
[[seed_registries]].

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
