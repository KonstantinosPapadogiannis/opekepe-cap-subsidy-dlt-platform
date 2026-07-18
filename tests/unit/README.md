# Unit tests

Δύο υποφάκελοι, δύο τελείως διαφορετικά toolchains — κοινό είναι μόνο ότι ΚΑΝΕΝΑΣ
δεν χρειάζεται το stack πάνω (`tests/harness/stack.sh`). Καθαρή, γρήγορη λογική.

- `chaincodes/` — Go, mocked `shim.ChaincodeStubInterface`/`cid.ClientIdentity`
  (`mocks/`), δικό του module με `replace` προς `../../../chaincodes`.
- `backends/` — Go, δικό του module (`opekepe-tests/unit/backends`) με `replace`
  προς `../../../backends`, ίδιο pattern με το `chaincodes/`. Τεσταρίζει
  **exported** πακέτα κάτω από `backends/` που ΔΕΝ είναι `internal/` ούτε
  `package main` (π.χ. `backends/regapproval`) — αυτά ΕΙΝΑΙ κανονικά importable
  από sibling module, άρα ο test κώδικας ζει κανονικά εδώ, ΧΩΡΙΣ να χρειάζεται
  η colocation εξαίρεση του §κάτω. Αν μια λογική χρειάζεται test από το `tests/`
  αλλά σήμερα ζει μέσα σε `internal/` ή σε `package main` (π.χ. μέσα σε ένα org
  backend όπως `backends/opekepe/`), το πρότυπο είναι να εξαχθεί σε ένα μικρό
  exported πακέτο κάτω από `backends/` (όχι `internal/`) — ακριβώς όπως έγινε με
  το `regapproval` (idempotency guard για registration approval, 2026-07-18).
- `frontend/` — Vitest, testάρει καθαρές (side-effect-free) συναρτήσεις από
  `frontends/*/src/**` με σχετικό import path.

### `frontend/wallet-extension/` — trustless-signing κρίσιμος κώδικας (2026-07-18)

`der.test.ts`/`protobuf.test.ts`/`lock.test.ts`/`storage.test.ts`/`crypto.test.ts` καλύπτουν τα 5
αρχεία του `frontends/wallet-extension/src/` που αποφασίζουν αν θα υπογραφεί ένα tx (§7α του
`memory.md`). Adversarial στυλ: cross-implementation verification με `node:crypto` πάνω σε
ανεξάρτητους, χειρόγραφους DER/protobuf readers (όχι reuse της υπό-δοκιμή λογικής), tampered/wrong-
field-number/unknown-field σενάρια, functional round-trip πραγματικού `CryptoKey` μέσα από
`fake-indexeddb`.

**jsdom `window.crypto` δεν έχει `.subtle`** (επιβεβαιωμένο) — κάθε αρχείο που αγγίζει
`crypto.subtle` βάζει `// @vitest-environment node` σαν πρώτο σχόλιο, ώστε να τρέξει με το Web-Crypto-
πλήρες Node runtime αντί για το προεπιλεγμένο jsdom του suite. `protobuf.test.ts` δεν το χρειάζεται
(καθαρή byte/`TextDecoder` λογική). `storage.test.ts` κάνει επιπλέον `import 'fake-indexeddb/auto'`
για τον global `indexedDB` (νέο devDependency, `tests/package.json`).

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

## Η εξαίρεση: `backends/internal/*_test.go`

Τα test αρχεία των backend packages **παραμένουν colocated** μέσα στο `backends/`,
ΔΕΝ μετακινούνται στο `tests/`:

```
backends/internal/httpapi/httpapi_test.go   # (προϋπήρχε)
backends/internal/store/*_test.go           # store (πραγματικό local Postgres, gated)
backends/internal/chain/chain_test.go       # DTO JSON round-trip + field-shape guard
backends/internal/config/config_test.go     # Org lookup + env override
backends/internal/logx/logx_test.go         # capture stdout/stderr ανά level
backends/internal/mail/mail_test.go          # ΠΡΑΓΜΑΤΙΚΟΣ local fake SMTP listener
backends/internal/mock/mock_test.go          # καθαρές screening/IBAN/allocation fns
backends/internal/oauth/oauth_test.go        # πλήρες PKCE/CSRF flow + replay (httptest)
backends/internal/svc/helpers_test.go        # Unmarshal/Short/Benign
```

**Γιατί:** ο κανόνας ορατότητας πακέτων `internal/` της Go είναι
compiler-enforced — κώδικας κάτω από `backends/internal/` μπορεί να γίνει import
ΜΟΝΟ από κώδικα κάτω από `backends/`. Ένα sibling module σαν το `tests/` δεν
μπορεί ποτέ να τα κάνει import, ό,τι path/replace directive κι αν χρησιμοποιηθεί
— δεν είναι θέμα tooling, είναι όριο της γλώσσας. Η μόνη εναλλακτική θα ήταν να
μετονομαστεί το πακέτο (να πάψει να είναι `internal/`), κάτι εκτός scope εδώ.

**Ρητά εκτός scope:** `backends/internal/fabric` (mTLS Gateway + shell-out σε
fabric-ca-client binary — χρειάζεται πραγματικό Fabric network, δεν έχει interface
seam) και `svc.Bootstrap`/`svc.Listen` (χρειάζονται live Gateway). Μόνο οι καθαρές
helpers του `svc` τεσταρίζονται μονάδα.

**Τι σημαίνει στην πράξη:** αυτά τα αρχεία είναι η ΜΟΝΗ τεκμηριωμένη εξαίρεση
στον κανόνα "όλος ο νέος test code μέσα στο `tests/`". Τρέχουν όπως είναι, εξ
αποστάσεως, μέσω:

```
make test-unit    # καλεί, μεταξύ άλλων: go test ./backends/internal/...
```

δηλαδή το `tests/Makefile` τα ΚΑΛΕΙ, δεν τα ΠΕΡΙΕΧΕΙ.
