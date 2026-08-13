# Unit tests

**Τα Go unit tests ΔΕΝ ζουν εδώ.** Ζουν μέσα στο module που τεστάρουν, δίπλα στον
κώδικά τους — και αυτός ο φάκελος κρατά πλέον μόνο τα frontend tests, που έχουν
άλλο toolchain (Vitest) και δεν έχουν αντίστοιχη έννοια «module».

```
chaincodes/contracts_test/          122 tests συμβολαίων + το mocks/ shim
backends/internal/*/*_test.go       καθαρή λογική connector (10 πακέτα)
external/*/store/*_test.go          λογική μητρώων (5 φορείς)
external/opekepe-lpis/regapproval/  ο idempotency guard της έγκρισης εγγραφής
tests/unit/frontend/                Vitest — καθαρές συναρτήσεις από frontends/*/src
```

## Γιατί μετακόμισαν

Υπήρχαν δύο ξεχωριστά Go modules κάτω από `tests/unit/` (`chaincodes/`,
`backends/`), καθένα με δικό του `go.mod` και `replace` προς τον κώδικα που
τεστάρει. Το πρόβλημα δεν ήταν η αταξία — ήταν ότι:

```
cd chaincodes && go test ./...      →  ok, 0 tests
```

Η εντολή που θα έτρεχε οποιοσδήποτε, και που τρέχει κάθε CI, ανέφερε **επιτυχία**
έχοντας τρέξει **μηδέν** tests. 122 adversarial tests συμβολαίων — η ουσιαστική
προδιαγραφή της λογικής ΚΑΠ — ήταν αόρατα σε όποιον δεν ήξερε το δεύτερο
μονοπάτι. Ένα test που δεν τρέχει από μόνο του δεν είναι δίχτυ ασφαλείας· είναι
τεκμηρίωση με τη μορφή κώδικα.

Σήμερα ισχύει το προφανές: **ο κώδικας και τα tests του ζουν μαζί**, και το
`go test ./...` μέσα σε κάθε module τα τρέχει όλα.

## `chaincodes/contracts_test/` — ένα πακέτο, όχι τρία

Τα 16 αρχεία είναι ΕΝΑ external test package (`package chaincodes_test`) και όχι
χωρισμένα ανά chaincode, επειδή η σουίτα είναι εγκάρσια εκ σχεδιασμού: το
`helpers_test.go` στήνει contracts και του entitlement και του subsidy, και το
`campaign_contract_test.go` ελέγχει ότι το παράθυρο υποβολής κλειδώνει **και στα
δύο** chaincodes με τον ίδιο κανόνα. Ένα σπάσιμο σε τρεις καταλόγους θα ζητούσε
είτε τριπλασιασμό των helpers είτε ένα κοινό exported πακέτο — δηλαδή αλλαγές
στα ίδια τα tests, με ρίσκο σε κώδικα που υπάρχει για να πιάνει ρίσκα.

Ο κατάλογος έχει μόνο `_test.go` αρχεία. Αυτό είναι έγκυρο για το Go: το
`go build ./...` το προσπερνά, το `go test ./...` το τρέχει, και το image του
chaincode δεν το βλέπει ποτέ (το `go build` αγνοεί τα `_test.go`).

## Κάλυψη chaincodes (34/34 exported functions)

Και τα 3 chaincodes καλύπτονται πλήρως, με **adversarial** σενάρια σε κάθε
state-mutating function (όχι μόνο happy-path):

- **policy-chaincode** — `policy_contract_test.go` (6 functions: create/update/get/
  getByVersion/list/history· dup-version, validation, range-scan, GetHistoryForKey).
- **entitlement-chaincode** — 6 test αρχεία (farmer/request/verification/allocation/
  issuance/query): impersonation (λάθος MSP), self-custody afm-binding (αγρότης δεν
  υποβάλλει για ΑΦΜ τρίτου), replay (double register/allocate), PDC transient writes,
  cross-chaincode → policy (mocked `InvokeChaincode`).
- **subsidy-chaincode** — 6 test αρχεία (application/validation/eligibility/approval/
  payment/audit): one-active-ΕΑΕ-ανά-έτος dedup (partial-composite scan), escalation
  **SBE lock** (`SetStateValidationParameter`), two-phase Ministry co-endorsement
  (OPEKEPE δεν οριστικοποιεί escalated χωρίς/ενάντια στη γνώμη Υπουργείου), no-double-
  payment (execute σε ήδη-EXECUTED order απορρίπτεται).

Το `mocks/` shim υλοποιεί την πλήρη επιφάνεια που καλούν τα contracts: real
`\x00`-delimited composite keys, `GetStateByRange/PartialCompositeKey`,
`GetHistoryForKey`, PDC, `InvokeChaincode` (injectable), naive `GetQueryResult`
matcher (top-level equality + `$elemMatch/$eq`), `SetStateValidationParameter`.
Coverage: **~77% statements** στα 3 contracts packages (`go test -coverpkg=...`).

## `backends/internal/regclient` — η διάκριση που κρατά το σύστημα ειλικρινές

Το `regclient_test.go` δεν τεστάρει HTTP. Τεστάρει ότι ο connector ξεχωρίζει
«η αρχή απάντησε, δεν υπάρχει εγγραφή» (`ErrNotFound` — γεγονός, γράψ' το στο
ledger) από «η αρχή δεν απάντησε» (`ErrUnavailable` — μην υπογράψεις τίποτα).
Πριν από αυτό το πακέτο τα δύο κατέληγαν στην ίδια συμπεριφορά: άδεια fixtures,
άρα απόρριψη, υπογεγραμμένη σαν να είχε γίνει έλεγχος.

Δύο tests εκεί προστατεύουν χρήματα και αξίζουν ονομαστική αναφορά:
`TestPostWithoutIdempotencyKeyIsNeverRetried` (μια γραφή χωρίς κλειδί
επαναλαμβάνεται **ποτέ** — ένα timeout στην πληρωμή είναι διφορούμενο, και μια
τυφλή επανάληψη πληρώνει τον αγρότη δύο φορές) και
`TestPostWithIdempotencyKeyIsRetried` (με κλειδί είναι ασφαλής εξ ορισμού, γιατί
το μητρώο ξαναπαίζει την αποθηκευμένη απάντηση αντί να ξαναεκτελέσει).

## `frontend/wallet-extension/` — trustless-signing κρίσιμος κώδικας

`der.test.ts`/`protobuf.test.ts`/`lock.test.ts`/`storage.test.ts`/`crypto.test.ts` καλύπτουν τα 5
αρχεία του `frontends/wallet-extension/src/` που αποφασίζουν αν θα υπογραφεί ένα tx. Adversarial
στυλ: cross-implementation verification με `node:crypto` πάνω σε ανεξάρτητους, χειρόγραφους
DER/protobuf readers (όχι reuse της υπό-δοκιμή λογικής), tampered/wrong-field-number/unknown-field
σενάρια, functional round-trip πραγματικού `CryptoKey` μέσα από `fake-indexeddb`.

**jsdom `window.crypto` δεν έχει `.subtle`** (επιβεβαιωμένο) — κάθε αρχείο που αγγίζει
`crypto.subtle` βάζει `// @vitest-environment node` σαν πρώτο σχόλιο, ώστε να τρέξει με το Web-Crypto-
πλήρες Node runtime αντί για το προεπιλεγμένο jsdom του suite. `protobuf.test.ts` δεν το χρειάζεται
(καθαρή byte/`TextDecoder` λογική). `storage.test.ts` κάνει επιπλέον `import 'fake-indexeddb/auto'`
για τον global `indexedDB`.

## Ρητά εκτός scope

`backends/internal/fabric` πέρα από τις καθαρές του συναρτήσεις (mTLS Gateway +
shell-out στο fabric-ca-client binary — χρειάζεται πραγματικό δίκτυο Fabric, δεν
έχει interface seam) και `svc.Bootstrap`/`svc.Listen` (χρειάζονται ζωντανό
Gateway). Αυτά καλύπτονται από `tests/integration` και `tests/e2e`, που σηκώνουν
το stack.

## Πώς τρέχουν

```
make test-unit
```

που είναι, χωρίς τίποτα κρυφό:

```
cd chaincodes && GOWORK=off go test ./...
cd external   && GOWORK=off go test ./...
cd backends   && GOWORK=off go test ./...
npx vitest run unit/frontend
```

`GOWORK=off` επειδή έτσι ακριβώς χτίζουν και τα images: κάθε module μόνο του.
