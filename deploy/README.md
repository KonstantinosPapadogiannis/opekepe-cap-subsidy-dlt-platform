# deploy/ — ένα δέντρο ανάπτυξης για dev ΚΑΙ prod

Υπάρχει **μία** περιγραφή της κοινοπραξίας. Το **dev** και το **prod** είναι δύο
*modes* των ίδιων αρχείων, όχι δύο αντίγραφα.

Λεπτομερής περιγραφή κάθε βήματος και κάθε πύλης:
[docs/25 — BOOTSTRAP STEPS & READINESS GATES](../docs/25.%20BOOTSTRAP%20STEPS%20%26%20READINESS%20GATES.md).

---

## Οι αρχές

1. **`topology.conf` είναι η μοναδική πηγή αλήθειας.** Κάθε τιμή ανά φορέα (IP,
   MSP id, ρόλος orderer, consenter id, κατάλογος πύλης, μέγεθος VM) δηλώνεται
   εκεί μία φορά. Το `gen/env.sh` παράγει τα `env/dev/<org>.env` από αυτό —
   τίποτα δεν συντηρείται δύο φορές. Η **σειρά των γραμμών είναι φέρουσα** στο
   dev: ο row index οδηγεί κάθε δημοσιευμένη θύρα.

2. **Ένα compose project ανά φορέα, ένα αρχείο ανά αρμοδιότητα.** Ο κάθε
   οργανισμός κατέχει τα `compose/<org>/{network,database,registry,backend,frontend}.yaml`.
   Ρητά, αυτοτελή, ανεξάρτητα — καθρεφτίζουν το «ένας φορέας = μία νομική
   οντότητα = ένα μηχάνημα».

3. **Οι θύρες των containers είναι role‑standard και στα ΔΥΟ modes** (peer 7051 ·
   ca 7054 · orderer 7050 · couch 5984 · backend 8090 · registry 8100 · portal 443).
   Αλλάζει μόνο η *publish* πλευρά, και έρχεται από το env. Άρα το dev
   καθρεφτίζει το prod σε επίπεδο container.

4. **Τρία επίπεδα, μία κατεύθυνση εξάρτησης** — `EXTERNAL ← CONNECTOR → CONSORTIUM`.
   Το μητρώο κάθε φορέα (`registry`) είναι **μόνο** στο `<org>-net`, ποτέ στο
   `fabric-public`· ο connector δεν κρατά ποτέ credential βάσης. Το επιβάλλει το
   CI, όχι η καλή πρόθεση.

---

## Διάταξη

```
deploy/
├── ctl                           ΤΟ ΕΝΑ σημείο εισόδου (dev + prod)
├── topology.conf                 SSOT: ο χάρτης της κοινοπραξίας
├── versions.env                  σταθερές εκδόσεις + κανάλι + ταβάνια πόρων
├── steps/                        ΕΝΑ αρχείο ανά βήμα: _up() · _gate() · _down()
│   platform · external · identity · ordering · ledger
│   contracts · connectors · portals · seed
├── lib/
│   ├── compose.sh                dc <org> — Η ΜΙΑ κλήση του docker compose
│   ├── wait.sh                   ΟΛΕΣ οι πύλες, με timeout + τελευταίο σφάλμα
│   ├── utils.sh                  topology · θύρες · endpoints (ο ΜΟΝΟΣ κλάδος dev/prod)
│   └── crypto · channel · chaincode · farmer · keycloak · mailpit · monitoring
├── gen/                          γεννήτριες: env.sh · citizens.sh · registries.sh
├── org/                          εργαλεία ΕΝΟΣ μηχανήματος (prod)
│   org.sh (init·hosts·sparse·reset) · exchange.sh · doctor.sh
├── compose/
│   ├── <org>/network.yaml        ca · couchdb · peer · [orderer] · 3× CCaaS
│   ├── <org>/database.yaml       η κυρίαρχη Postgres του φορέα
│   ├── <org>/registry.yaml       το ΜΗΤΡΩΟ του φορέα (org-net ΜΟΝΟ)
│   ├── <org>/backend.yaml        ο connector
│   ├── <org>/frontend.yaml       η πύλη (+ portal-farmer στον ΟΠΕΚΕΠΕ)
│   └── shared/                   keycloak · mailpit · monitoring
├── overlays/{dev,prod}/          HTTP :80 vs TLS :443
├── env/{dev,prod}/<org>.env      dev: παραγόμενο · prod: η ΤΑΥΤΟΤΗΤΑ του μηχανήματος
├── infra/                        wg (mesh) · oracle (δορυφόρος) · registry
├── organizations/                crypto (dev: όλοι· prod: ο τοπικός + δημόσια bundles)
├── exchange/                     ΔΗΜΟΣΙΑ bundles + genesis + chaincode package ids
└── channel-artifacts/ · keycloak/realms/ · mock-data/ · policies/
```

---

## Το mode είναι μία μεταβλητή — και ανιχνεύεται μόνο του

Αν υπάρχει **ένα** `env/prod/<org>.env`, αυτό το μηχάνημα **ΕΙΝΑΙ** εκείνος ο
φορέας. Δεν υπάρχει σημαία να ξεχάσει κανείς, και το `ctl` αρνείται να ενεργήσει
για άλλον φορέα.

Το mode αλλάζει την **εμβέλεια**, όχι τα βήματα:

- **dev** — ένας host· κάθε βήμα αφορά όλους τους φορείς.
- **prod** — ένα μηχάνημα ανά φορέα· κάθε βήμα αφορά **αυτόν** τον φορέα, και όπου
  η κοινοπραξία πρέπει να συμφωνήσει (genesis, commit) το βήμα σταματά σε φράγμα.

Το `./ctl mode` λέει ποιο ισχύει **και γιατί**.

---

## Καθημερινές εντολές

```bash
./ctl up                      # όλα τα βήματα, με τη σειρά, με πραγματικές πύλες
./ctl up external             # ΕΝΑ βήμα
./ctl up connectors aade      # ΕΝΑ βήμα, ΕΝΑΣ φορέας            (dev)
./ctl up --from contracts     # από εδώ και μετά

./ctl status [org]            # πίνακας πυλών, ΧΩΡΙΣ παρενέργειες
./ctl gate ledger             # ένας έλεγχος, exit 0/1 — για scripts & CI
./ctl channel                 # ύψος μπλοκ ανά peer + committed chaincodes
./ctl inspect                 # δίκτυα ανά φορέα + έλεγχος απομόνωσης
./ctl logs bank backend

./ctl restart bank backend    # ΜΙΑ υπηρεσία — ξαναδημιουργείται από το τρέχον compose
./ctl rebuild bank backend    # ξαναχτίζει την εικόνα ΚΑΙ την αντικαθιστά
./ctl stop bank

./ctl farmer register --afm … # CA + on-chain εγγραφή αγρότη
./ctl farmer show <ΑΦΜ>       # ό,τι κρατά ΚΑΘΕ αρχή για έναν αγρότη
./ctl dev backend opekepe     # το Go binary στον host — debugger, 2΄΄ build
./ctl dev portal farmer       # Vite με hot reload

./ctl down [step]             # κατέβασμα (τα volumes μένουν)
./ctl reset                   # + volumes/crypto/genesis — καθαρό rebootstrap
./ctl nuke                    # + ΟΛΟ το docker περιβάλλον (dev ↔ prod)
```

Δύο παγίδες που ζουν στα εργαλεία και όχι στο runbook:

- **`restart` ξαναδημιουργεί.** Το `docker compose restart` ξεκινά το *υπάρχον*
  container, που κουβαλά τις ρυθμίσεις με τις οποίες φτιάχτηκε — αλλάζεις ένα
  όριο, το βλέπεις υγιές, και δεν έχει εφαρμοστεί.
- **`rebuild` ≠ `restart`.** Μια ξαναχτισμένη εικόνα με το **ίδιο tag** δεν
  αντικαθιστά από μόνη της ένα container που τρέχει.

---

## Παραγωγή, ανά μηχάνημα

```bash
./org/org.sh init <org>              # αυτό το μηχάνημα γίνεται ΕΝΑΣ φορέας
sudo ./infra/wg/join-mesh.sh <org>   # overlay
./ctl up                             # ΤΑ ΙΔΙΑ βήματα, τώρα για έναν φορέα
./org/exchange.sh push|collect       # ΜΟΝΟ δημόσιο υλικό ταξιδεύει
./org/doctor.sh                      # διάγνωση αυτού του μηχανήματος
./org/org.sh sparse <org>            # πετά τον κώδικα των ΑΛΛΩΝ φορέων
```

Το `exchange.sh` **ποτέ** δεν μετακινεί ιδιωτικό κλειδί: το `collect` ματαιώνεται
αν βρεθεί `*_sk`/`*.key` μέσα σε bundle. Αυτό είναι το μοντέλο εμπιστοσύνης, όχι
περιορισμός της υλοποίησης.

---

## Κατάσταση

Ζωντανό σε **έξι φυσικά μηχανήματα** πάνω από WireGuard overlay, με έναν δορυφόρο
Oracle Cloud για τη δημόσια πρόσοψη. Πλήρες bootstrap από το μηδέν, και στα δύο
modes, με κάθε πύλη πράσινη.
