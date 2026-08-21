# ΟΠΕΚΕΠΕ‑HLF — κοινοπραξία Hyperledger Fabric για τις ενισχύσεις της ΚΑΠ

> **© 2025–2026 Konstantinos Papadogiannis, Anastasia Zerva & Harokopeio University of Athens. All Rights Reserved.**
> This repository is proprietary academic work — **no license is granted** for use, copying, modification, or
> redistribution. See [LICENSE](LICENSE) for the full terms and enforcement provisions.

Διπλωματική εργασία. Το σύστημα υλοποιεί τον κύκλο ζωής μιας αγροτικής
ενίσχυσης — από την εγγραφή του αγρότη ως την εντολή πληρωμής — πάνω σε ένα
**πραγματικό** δίκτυο Hyperledger Fabric 3.0 με SmartBFT, όπου κάθε φορέας
τρέχει τον δικό του κόμβο, στο δικό του μηχάνημα, με το δικό του κλειδί.

Δεν είναι προσομοίωση: τρέχει σε **έξι φυσικά μηχανήματα** πάνω από ένα
WireGuard overlay, με έναν έβδομο κόμβο (Oracle Cloud) να δίνει τη δημόσια
πρόσοψη προς τον πολίτη.

---

## Τι κάνει, σε μία εικόνα

```
        ΠΟΛΙΤΗΣ / ΑΓΡΟΤΗΣ                    ΥΠΑΛΛΗΛΟΣ ΦΟΡΕΑ
              │                                     │
     Taxisnet OAuth (ΑΑΔΕ)                  Keycloak (realm ανά φορέα)
              │                                     │
              ▼                                     ▼
    ┌───────────────────────────────────────────────────────┐
    │  ΠΥΛΕΣ (nginx + React) — μία ανά φορέα, + του αγρότη   │
    └───────────────────────────────────────────────────────┘
                              │  /api  (same-origin, χωρίς CORS)
                              ▼
    ┌───────────────────────────────────────────────────────┐
    │  CONNECTORS  — mTLS gateway · event listeners · REST   │
    └───────────────────────────────────────────────────────┘
            │                                   │
   /v1 HTTP │                                   │ gRPC / mTLS
            ▼                                   ▼
 ┌────────────────────┐            ┌──────────────────────────────┐
 │ ΜΗΤΡΩΑ ΤΩΝ ΦΟΡΕΩΝ  │            │  CONSORTIUM                   │
 │ φορολογικό (ΑΑΔΕ)  │            │  4 consenters (SmartBFT)      │
 │ κτηματολόγιο       │            │  6 peers · CouchDB            │
 │ core banking       │            │  3 chaincodes (CCaaS)         │
 │ Εθνικό Απόθεμα     │            │  κανάλι: subsidychannel       │
 │ ΛΠΙΣ               │            │  PDC ανά φορέα                │
 └────────────────────┘            └──────────────────────────────┘
   Postgres ανά φορέα                 Fabric 3.0
   ΠΡΟΫΠΑΡΧΟΥΝ του blockchain          ΕΡΧΕΤΑΙ και συνδέεται
```

Επτά οργανισμοί: **ΟΠΕΚΕΠΕ** (orchestrator), **ΑΑΔΕ**, **Περιφέρεια**,
**Υπουργείο**, **Τράπεζα**, **EU Observer** (παρατηρητής), **FarmersMSP**
(πολίτες με self‑custody κλειδιά).

---

## Η αρχή που κρατά τη δομή: τρία επίπεδα, μία κατεύθυνση

```
EXTERNAL  ←  CONNECTOR  →  CONSORTIUM
```

| Επίπεδο | Τι είναι | Ξέρει για Fabric; | Ξέρει για βάση; |
|---|---|:-:|:-:|
| **External** (`external/`) | το κυρίαρχο μητρώο κάθε φορέα — προϋπάρχει του blockchain | ✗ ποτέ | ✓ |
| **Connector** (`backends/`) | mTLS gateway, event listeners, REST για την πύλη | ✓ | ✗ ποτέ |
| **Consortium** (`chaincodes/`, `deploy/`) | CA · orderers · peers · CCaaS · κανάλι | ✓ | — |

Η ΑΑΔΕ τηρούσε φορολογικό μητρώο δεκαετίες πριν υπάρξει consortium· η Τράπεζα
είχε core banking πριν γεννηθεί το Fabric. Το consortium **έρχεται και συνδέεται**
σε συστήματα που ήδη δουλεύουν — δεν τα δημιουργεί. Γι' αυτό είναι ξεχωριστές
διεργασίες, ξεχωριστά δίκτυα, ξεχωριστά Go modules.

Η κατεύθυνση δεν είναι σύμβαση ονομάτων — **ελέγχεται**:

```bash
cd tests && make test-static
#   ok: connectors have no database driver          (go list -deps ./...)
#   ok: external registries have no Fabric dependency
#   ok: no connector reads DATABASE_URL
```

Ένα λάθος import δεν μεταγλωττίζεται (τα `go.mod` δεν δηλώνουν τη λάθος
βιβλιοθήκη) **και** δεν περνά το CI (το `go list -deps` βλέπει το πραγματικό
transitive closure, άρα πιάνει και τη μεταβατική άφιξη).

---

## Γρήγορη εκκίνηση (dev — ένα μηχάνημα, όλοι οι φορείς)

**Προϋποθέσεις:** Docker + compose v2, Go 1.25, Node 22, και τα Fabric binaries
(`./install-fabric.sh --fabric-version 3.0.0 --ca-version 1.5.12 binary` — το `ctl`
τα βρίσκει είτε καταλήξουν σε `bin/` είτε σε `fabric-samples/bin/`).

```bash
./deploy/ctl up          # και τα 9 βήματα, με τη σειρά, με πραγματικές πύλες
./deploy/ctl status      # πίνακας πυλών, χωρίς καμία παρενέργεια
```

Οι πύλες σερβίρουν στο `http://localhost:8175‑8182`, οι connectors στο
`8090‑8095`, τα μητρώα στο `8100‑8104`. Ο πίνακας θυρών παράγεται από το
[`deploy/topology.conf`](deploy/topology.conf) — δεν υπάρχει δεύτερο σημείο.

Ένα βήμα, ή ένας φορέας:

```bash
./deploy/ctl up external           # μόνο τα μητρώα
./deploy/ctl up connectors aade    # μόνο ο connector της ΑΑΔΕ
./deploy/ctl restart bank backend  # μία υπηρεσία ενός φορέα
```

Καθάρισμα:

```bash
./deploy/ctl down     # κατέβασμα (τα volumes μένουν)
./deploy/ctl reset    # + crypto/genesis/bundles — καθαρό rebootstrap
./deploy/ctl nuke     # + ΟΛΟ το docker περιβάλλον (dev↔prod εναλλαγή)
```

Πλήρης περιγραφή κάθε βήματος και κάθε πύλης:
[docs/27 — BOOTSTRAP STEPS & READINESS GATES](docs/27.%20BOOTSTRAP%20STEPS%20%26%20READINESS%20GATES.md).

---

## Η σειρά εκκίνησης — και γιατί αυτή

```
platform → external → identity → ordering → ledger → contracts → connectors → portals → seed
```

**Τα εξωτερικά συστήματα πρώτα.** Η απόδειξη ότι ο διαχωρισμός είναι αληθινός
βρίσκεται σε αυτό το βήμα: το `ctl up external` τρέχει ΟΛΟΚΛΗΡΟ χωρίς να υπάρχει
ούτε ένα peer, ούτε κανάλι, ούτε chaincode. Αν κάποτε πάψει να τρέχει μόνο του,
ο διαχωρισμός έχει σπάσει.

Κάθε μετάβαση έχει **πραγματική πύλη**, όχι `sleep`: το βήμα προχωρά όταν το
προηγούμενο **αποδεδειγμένα** απαντά (`/v1/ready` του μητρώου, `peer channel
list`, `querycommitted`, `/ready` του connector). Υπήρχαν τρία σταθερά `sleep`
στο παλιό μονοπάτι· δεν υπάρχει κανένα άνευ όρων σήμερα.

**Το ίδιο μονοπάτι σε dev και prod.** Το mode αλλάζει την εμβέλεια, όχι τα
βήματα: στο dev κάθε βήμα αφορά όλους τους φορείς, στο prod μόνο τον φορέα
αυτού του μηχανήματος. Ανιχνεύεται μόνο του (`env/prod/<org>.env` ⇒ αυτό το
μηχάνημα ΕΙΝΑΙ εκείνος ο φορέας) — δεν υπάρχει σημαία να ξεχάσει κανείς.

---

## Δομή του repository

```
backends/     module opekepe/backends    connectors — fabric-gateway ΝΑΙ · pgx ΠΟΤΕ
  internal/   svc · fabric · httpapi · chain · regclient · sse · logx · mail · ipfs · config
  aade/ bank/ regional/ ministry/ opekepe/ euobserver/

external/     module opekepe/external    μητρώα — pgx ΝΑΙ · fabric ΠΟΤΕ
  internal/   pg · httpsrv · idem · logx      (plumbing μόνο, καμία λογική φορέα)
  aade-taxis/ bank-core/ regional-cadastre/ ministry-reserve/ opekepe-lpis/

chaincodes/   module OPEKEPE-HLF/chaincode
  policy- entitlement- subsidy-chaincode/    + contracts_test/ (122 tests)

frontends/    7 πύλες React + το wallet-extension του αγρότη
deploy/       ctl · steps/ · lib/ · gen/ · compose/ · org/ · infra/
tests/        static-analysis · integration · e2e · security · smoke · regression
docs/         αρχιτεκτονική, chaincodes, runbooks, ευρήματα ασφαλείας
```

**Κάθε φορέας τρέχει μόνο τον δικό του κώδικα.** Το
`./deploy/org/org.sh sparse <org>` αφαιρεί τα `backends/<άλλων>`,
`external/<άλλων>`, `frontends/<άλλων>-portal` — και ο έλεγχος αποδοχής είναι
ότι μετά το `go build ./...` **περνά**. Βλ.
[docs/22](docs/22.%20PER-ORG%20CODE%20ISOLATION.md).

---

## Παραγωγή (έξι μηχανήματα + δορυφόρος)

```bash
./deploy/org/org.sh init <org>     # αυτό το μηχάνημα γίνεται ΕΝΑΣ φορέας
sudo ./deploy/infra/wg/join-mesh.sh <org>
./deploy/ctl up                    # ΤΑ ΙΔΙΑ βήματα — τώρα για έναν φορέα
```

Ο κάθε φορέας εκδίδει **μόνο** τις δικές του ταυτότητες και δημοσιεύει **μόνο**
δημόσιο υλικό στο exchange hub. Κανένα ιδιωτικό κλειδί δεν διασχίζει ποτέ αυτό
το όριο — αυτό ΕΙΝΑΙ το μοντέλο εμπιστοσύνης, όχι περιορισμός της υλοποίησης.

Πλήρες runbook: [docs/21](docs/21.%20FABRIC%20OVER%20THE%20MESH%20-%20OPERATOR%20RUNBOOK.md).

---

## Έλεγχοι

```bash
cd tests
make test-unit      # 17 Go πακέτα + 292 frontend tests — ΔΕΝ χρειάζεται stack
make test-static    # plane invariants · standalone builds · golangci-lint · eslint · shellcheck
make test-smoke     # 21 endpoints, πάνω στο ζωντανό stack
make test-integration
make test-e2e       # Playwright, ανά πύλη
make test-pentest   # ζωντανά probes ασφαλείας (read-only)
```

Τα tests ζουν **μέσα** στο module που τεστάρουν. Το
`cd chaincodes && go test ./...` τρέχει τα 122 adversarial tests των συμβολαίων
— παλιότερα ανέφερε επιτυχία έχοντας τρέξει μηδέν.

---

## Τεκμηρίωση

| | |
|---|---|
| [00](docs/00.%20ARCHITECTURE%20%26%20GETTING%20STARTED.md) | αρχιτεκτονική & πρώτα βήματα |
| [01–04](docs/) | τα τρία chaincodes και η εγγραφή αγρότη |
| [05](docs/05.%20SEED-AND-QUERY-GUIDE.md) · [06](docs/06.%20BACKENDS_GUIDE.md) · [07](docs/07.%20FRONTENDS%20OVERVIEW.md) · [08](docs/08.%20PORTALS_GUIDE.md) | δεδομένα, connectors, πύλες |
| [09](docs/09.%20FARMER%20SELF-CUSTODY.md) · [10](docs/10.%20FARMER%20REGISTRATION.md) | self‑custody ταυτότητα του αγρότη |
| [13](docs/13.%20E2E%20TESTING%20SCENARIOS%20GUIDE.md) · [14](docs/14.%20LOGIC%20ISSUES%20REGISTER.md) | σενάρια και μητρώο ευρημάτων |
| [21](docs/21.%20FABRIC%20OVER%20THE%20MESH%20-%20OPERATOR%20RUNBOOK.md) · [22](docs/22.%20PER-ORG%20CODE%20ISOLATION.md) | παραγωγή και απομόνωση ανά φορέα |
| [25](docs/25.%20CODEBASE%20STRUCTURE%20REVIEW.md) · [26](docs/26.%20CONNECTOR-REGISTRY%20SPLIT%20%26%20DEPLOYMENT%20ORDER%20PLAN.md) | κριτική δομής · ο διαχωρισμός επιπέδων |
| [27](docs/27.%20BOOTSTRAP%20STEPS%20%26%20READINESS%20GATES.md) · [28](docs/28.%20SECURITY%20FINDINGS%20%26%20REMEDIATION.md) | βήματα & πύλες · ευρήματα ασφαλείας |
| [29](docs/29.%20PRODUCTION%20TEST%20PLAN%20%26%20RESEARCH-QUESTION%20MAPPING.md) · [30](docs/30.%20ΕΡΕΥΝΗΤΙΚΑ%20ΕΡΩΤΗΜΑΤΑ%20—%20ΚΑΤΑΣΤΑΣΗ%20ΚΑΙ%20ΕΥΡΗΜΑΤΑ.md) | πλάνο δοκιμών παραγωγής & χάρτης ερευνητικών ερωτημάτων |
