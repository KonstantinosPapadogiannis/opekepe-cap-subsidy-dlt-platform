# ΟΠΕΚΕΠΕ‑HLF — κοινοπραξία Hyperledger Fabric για τις ενισχύσεις της ΚΑΠ

> **© 2025–2026 Konstantinos Papadogiannis, Anastasia Zerva & Harokopeio University of Athens. All Rights Reserved.**
> This repository is proprietary academic work — **no license is granted** for use, copying, modification, or
> redistribution. See [LICENSE](LICENSE) for the full terms and enforcement provisions.

## Για την εξεταστική επιτροπή

Το αποθετήριο είναι ιδιωτικό. Συνοδεύει δύο πτυχιακές εργασίες του Τμήματος
Πληροφορικής και Τηλεματικής του Χαροκοπείου Πανεπιστημίου, πάνω στο **ίδιο**
σύστημα. Το ακαδημαϊκό κείμενο είναι το PDF που κατατέθηκε. Εδώ είναι ο κώδικας.

| | |
|---|---|
| **Αναστασία Ζέρβα** (AM it2022119) | *Αρχιτεκτονική, ενορχήστρωση και αξιολόγηση υποδομής ιδιωτικού δικτύου blockchain.* Πώς στήνεται το δίκτυο Hyperledger Fabric και πώς αντέχει: συναίνεση SmartBFT, κανάλι, ταυτότητες, ανάπτυξη σε μηχανήματα πάνω από WireGuard. |
| **Κωνσταντίνος Παπαδογιάννης** (AM it2022141) | *Ανάπτυξη dApp και έξυπνων συμβολαίων.* Τρία chaincodes, wallet self-custody, backends και επτά πύλες. |
| Επιβλέπων | Ανάργυρος Τσαδήμας |
| Εξεταστική επιτροπή | Ανάργυρος Τσαδήμας, Βασίλειος Δαλάκας, Γεώργιος Κουσιουρής |

### Τι κάνει το σύστημα

Ο γεωργός ζητά ενίσχυση και την υπογράφει ο ίδιος, από wallet επέκτασης περιηγητή.
Το ιδιωτικό κλειδί δεν φεύγει από τη συσκευή (self-custody). Τρία chaincodes
χωρίζουν την πολιτική, τα δικαιώματα ενίσχυσης και την αίτηση. Η ενεργή πολιτική
ονομάζεται `CAP-2026-v1`: είναι δοκιμαστική πολιτική στο ledger, εμπνευσμένη από
την ΚΑΠ, όχι κείμενο Εφημερίδας της Ένωσης.

Επτά οργανισμοί μοιράζονται ένα ledger. Κανένας δεν το ελέγχει μόνος του.
Το ΑΦΜ και το αγροτεμάχιο μένουν σε PDC. Το IBAN δεν γράφεται στο ledger, το λύνει
η Τράπεζα στο δικό της μητρώο.

Δεν είναι προσομοίωση. Τρέχει σε **έξι φυσικά μηχανήματα** πάνω από WireGuard,
με έβδομο κόμβο στην Oracle Cloud για την πρόσοψη προς τον πολίτη. Κάθε φορέας
έχει τον δικό του κόμβο, στο δικό του μηχάνημα, με το δικό του κλειδί.

### Τι δεν είναι

Ερευνητικό πρωτότυπο φοιτητών. Δεν είναι το σύστημα πληρωμών του ΟΠΕΚΕΠΕ
και δεν είναι επίσημη υλοποίηση της ΚΑΠ.

### Πώς υπογράφεται μία συναλλαγή

<p align="center">
  <img src="docs/figures/readme/F17-transaction-lifecycle.png" alt="Κύκλος ζωής υπογεγραμμένης συναλλαγής: γεωργός, πύλη, wallet, backend ΟΠΕΚΕΠΕ, peer" width="720">
</p>

*Σχήμα 17 της έκθεσης «Ανάπτυξη dApp και έξυπνων συμβολαίων»: δύο γύροι υπογραφής στο wallet. Το backend μεταφέρει τη συναλλαγή, δεν την εξουσιοδοτεί.*

### Πού να κοιτάξετε

| Φάκελος | Τι θα βρείτε |
|---|---|
| [`chaincodes/`](chaincodes/) | Τα τρία έξυπνα συμβόλαια: πολιτική, δικαιώματα ενίσχυσης, αίτηση. |
| [`frontends/wallet-extension/`](frontends/wallet-extension/) | Το wallet του γεωργού. Το κλειδί μένει στη συσκευή. |
| [`frontends/`](frontends/) | Επτά πύλες React: γεωργός, ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρεια, Υπουργείο, Τράπεζα, EU Observer. |
| [`backends/`](backends/) | Connectors. Μιλάνε στο ledger και στις πύλες. Δεν ανοίγουν τη βάση του φορέα. |
| [`external/`](external/) | Τα μητρώα των φορέων (φορολογικό, ΛΠΙΣ, κτηματολόγιο, απόθεμα, core banking). |
| [`deploy/`](deploy/) | Πώς σηκώνεται το δίκτυο. Ίδια βήματα σε ένα μηχάνημα και στην παραγωγή. |
| [`docs/`](docs/) | Τεχνικοί οδηγοί του αποθετηρίου. Δεν υποκαθιστούν τις δύο εκθέσεις. |
| [`LICENSE`](LICENSE) | Proprietary. Δεν χορηγείται άδεια χρήσης, αντιγραφής ή αναδιανομής. |

Από εδώ και κάτω ακολουθεί ο τεχνικός οδηγός του αποθετηρίου: αρχιτεκτονική,
εκκίνηση, δομή φακέλων και έλεγχοι.

---

## Τι κάνει, σε μία εικόνα

<p align="center">
  <img src="docs/figures/readme/F01-seven-actors-context.png" alt="Οι επτά οργανισμοί γύρω από το κανάλι subsidychannel" width="780">
</p>

*Σχήμα 1 της έκθεσης «Ανάπτυξη dApp και έξυπνων συμβολαίων»: επτά οργανισμοί, ένα κανάλι. Κανένας δεν ελέγχει μόνος του το ledger.*

Επτά οργανισμοί: **ΟΠΕΚΕΠΕ** (orchestrator), **ΑΑΔΕ**, **Περιφέρεια**,
**Υπουργείο**, **Τράπεζα**, **EU Observer** (παρατηρητής), **FarmersMSP**
(πολίτες με self-custody κλειδιά). Το μητρώο κάθε φορέα προϋπάρχει του
blockchain και δεν μαθαίνει ποτέ ότι υπάρχει Fabric.

---

## Η αρχή που κρατά τη δομή: τρία επίπεδα, μία κατεύθυνση

```
EXTERNAL  ←  CONNECTOR  →  CONSORTIUM
```

| Επίπεδο | Τι είναι | Ξέρει για Fabric; | Ξέρει για βάση; |
|---|---|:-:|:-:|
| **External** (`external/`) | το κυρίαρχο μητρώο κάθε φορέα — προϋπάρχει του blockchain | όχι ποτέ | ναι |
| **Connector** (`backends/`) | mTLS gateway, event listeners, REST για την πύλη | ναι | όχι ποτέ |
| **Consortium** (`chaincodes/`, `deploy/`) | CA, orderers, peers, CCaaS, κανάλι | ναι | — |

Η ΑΑΔΕ τηρούσε φορολογικό μητρώο δεκαετίες πριν υπάρξει consortium, η Τράπεζα
είχε core banking πριν γεννηθεί το Fabric. Το consortium **έρχεται και συνδέεται**
σε συστήματα που ήδη δουλεύουν — δεν τα δημιουργεί. Γι' αυτό είναι ξεχωριστές
διεργασίες, ξεχωριστά δίκτυα, ξεχωριστά Go modules.

Η κατεύθυνση δεν είναι σύμβαση ονομάτων — **ελέγχεται**:

```bash
cd tests && make test-static
# ok: connectors have no database driver          (go list -deps ./...)
# ok: external registries have no Fabric dependency
# ok: no connector reads DATABASE_URL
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
[docs/25 — BOOTSTRAP STEPS & READINESS GATES](docs/25.%20BOOTSTRAP%20STEPS%20%26%20READINESS%20GATES.md).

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
στο παλιό μονοπάτι, δεν υπάρχει κανένα άνευ όρων σήμερα.

**Το ίδιο μονοπάτι σε dev και prod.** Το mode αλλάζει την εμβέλεια, όχι τα
βήματα: στο dev κάθε βήμα αφορά όλους τους φορείς, στο prod μόνο τον φορέα
αυτού του μηχανήματος. Ανιχνεύεται μόνο του (`env/prod/<org>.env` ⇒ αυτό το
μηχάνημα ΕΙΝΑΙ εκείνος ο φορέας) — δεν υπάρχει σημαία να ξεχάσει κανείς.

---

## Δομή του repository

```
backends/     module opekepe/backends    connectors — fabric-gateway ΝΑΙ, pgx ΠΟΤΕ
  internal/   svc, fabric, httpapi, chain, regclient, sse, logx, mail, ipfs, config
  aade/ bank/ regional/ ministry/ opekepe/ euobserver/

external/     module opekepe/external    μητρώα — pgx ΝΑΙ, fabric ΠΟΤΕ
  internal/   pg, httpsrv, idem, logx      (plumbing μόνο, καμία λογική φορέα)
  aade-taxis/ bank-core/ regional-cadastre/ ministry-reserve/ opekepe-lpis/

chaincodes/   module OPEKEPE-HLF/chaincode
  policy- entitlement- subsidy-chaincode/    + contracts_test/ (122 tests)

frontends/    7 πύλες React + το wallet-extension του γεωργού
deploy/       ctl, steps/, lib/, gen/, compose/, org/, infra/
tests/        static-analysis, integration, e2e, security, smoke, regression
docs/         αρχιτεκτονική, chaincodes, runbooks, ευρήματα ασφαλείας
```

**Κάθε φορέας τρέχει μόνο τον δικό του κώδικα.** Το
`./deploy/org/org.sh sparse <org>` αφαιρεί τα `backends/<άλλων>`,
`external/<άλλων>`, `frontends/<άλλων>-portal` — και ο έλεγχος αποδοχής είναι
ότι μετά το `go build ./...` **περνά**. Βλ.
[docs/20](docs/20.%20PER-ORG%20CODE%20ISOLATION.md).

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

Πλήρες runbook: [docs/19](docs/19.%20FABRIC%20OVER%20THE%20MESH%20-%20OPERATOR%20RUNBOOK.md).

---

## Έλεγχοι

```bash
cd tests
make test-unit      # 17 Go πακέτα + 292 frontend tests — ΔΕΝ χρειάζεται stack
make test-static    # plane invariants, standalone builds, golangci-lint, eslint, shellcheck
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

Πρώτα το ευρετήριο: [docs/README.md](docs/README.md). Από εκεί φεύγεις στον οδηγό
που σε αφορά. Τα πιο χρήσιμα:

| Οδηγός | Τι είναι |
|---|---|
| [00. Αρχιτεκτονική και πρώτα βήματα](docs/00.%20ARCHITECTURE%20%26%20GETTING%20STARTED.md) | Πώς στήνεται το σύστημα σε ένα μηχάνημα. |
| [RUNBOOK](RUNBOOK.md) | Από το μηδέν μέχρι μια πλήρη ροή στο UI και έλεγχο στο ledger. |
| [05. Seed και ερωτήματα](docs/05.%20SEED-AND-QUERY-GUIDE.md) | Δεδομένα και ερωτήματα στο ledger. |
| [06. Backends](docs/06.%20BACKENDS_GUIDE.md) | Connectors. |
| [07. Πύλες](docs/07.%20FRONTENDS%20%26%20PORTALS%20GUIDE.md) | Επτά πύλες, θύρες, σύνδεση. |
| [08. Self-custody](docs/08.%20FARMER%20SELF-CUSTODY.md), [09. Εγγραφή](docs/09.%20FARMER%20REGISTRATION.md) | Wallet και εγγραφή γεωργού. |
| [19. Παραγωγή](docs/19.%20FABRIC%20OVER%20THE%20MESH%20-%20OPERATOR%20RUNBOOK.md) | Έξι μηχανήματα πάνω από WireGuard. |
| [25. Βήματα `ctl`](docs/25.%20BOOTSTRAP%20STEPS%20%26%20READINESS%20GATES.md) | Τι κάνει το κάθε βήμα εκκίνησης και πότε προχωρά. |
