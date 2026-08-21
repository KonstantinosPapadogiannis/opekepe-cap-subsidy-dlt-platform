# backends/ — οι 6 connectors της κοινοπραξίας

Ο connector είναι το **μόνο** σημείο του συστήματος που γνωρίζει και τα δύο επίπεδα.
Μιλάει gRPC/mTLS στο **δικό του** peer, υπογράφοντας με το κλειδί του MSP του φορέα,
ακούει chaincode events και αντιδρά αυτόνομα, ρωτά το **δικό του** μητρώο πάνω από
HTTP, και σερβίρει το REST API στη **δική του** πύλη.

Αυτό το README είναι ο χάρτης του module. Το REST API αναλυτικά, ο πίνακας «ποιος
επιτρέπεται πού» και ο οδηγός επίλυσης προβλημάτων ζουν στο
[docs/06 — BACKENDS_GUIDE](../docs/06.%20BACKENDS_GUIDE.md).

---

## Η θέση στην αρχιτεκτονική

```
EXTERNAL  ←  CONNECTOR  →  CONSORTIUM
external/      backends/      chaincodes/ + deploy/
```

Ο connector **δεν κρατά credential βάσης** — ποτέ. Ρωτά πάντα το μητρώο του φορέα
πάνω από HTTP (`internal/regclient`), ακριβώς όπως θα έκανε με ένα πραγματικό,
προϋπάρχον σύστημα που δεν του ανήκει. Δεν είναι σύμβαση ονομάτων· το επιβάλλει το CI
πάνω στο πραγματικό transitive closure των εξαρτήσεων:

```bash
cd tests && make test-static
#   ok: connectors have no database driver        (go list -deps ./...)
#   ok: no connector reads DATABASE_URL
```

---

## Δομή του module

```
backends/                    module opekepe/backends · go 1.25
├── internal/                κοινή υποδομή — την έχουν όλοι οι φορείς
│   ├── svc/        η υπηρεσία: bootstrap, chaincode listeners, healthcheck, graceful shutdown
│   ├── fabric/     Gateway mTLS + offline signing για τον αγρότη
│   ├── chain/      τύποι Go που αντιστοιχούν byte-for-byte στα on-chain μοντέλα
│   ├── httpapi/    το κοινό, read-only REST API + authn + routepolicy
│   ├── regclient/  ο ΜΟΝΟΣ τρόπος να ρωτηθεί το μητρώο του φορέα (HTTP)
│   ├── sse/        ζωντανά chaincode events προς την πύλη
│   └── config/ logx/ mail/ ipfs/
├── opekepe/      ενορχηστρωτής + ΛΠΙΣ + farmer gateway (self-custody) + IdP proxy   (13 αρχεία)
├── aade/         φορολογική επαλήθευση                                              (4 αρχεία)
├── regional/     επαλήθευση γης & εκταρίων                                          (3 αρχεία)
├── ministry/     Εθνικό Απόθεμα + συνυπογραφή κλιμάκωσης                            (3 αρχεία)
├── bank/         εντολές πληρωμής                                                   (3 αρχεία)
└── euobserver/   read-only committer, καμία υπογραφή                                (1 αρχείο)
```

Η αναλογία δείχνει το σχεδιαστικό σημείο: η συντριπτική πλειονότητα του κώδικα ζει
στο κοινό `internal/`. Το backend της Τράπεζας είναι τρία αρχεία. Δεν μοιράζεσαι
«τον κώδικα του καθενός» — μοιράζεσαι υποδομή
([docs/22](../docs/22.%20PER-ORG%20CODE%20ISOLATION.md)).

Μέσα σε κάθε φάκελο φορέα, η ίδια σύμβαση: `main.go` (ποιος είμαι, τι ακούω),
`registry.go` (πώς ρωτώ το ΔΙΚΟ ΜΟΥ μητρώο), `admin.go` (οι δικές μου staff
διαδρομές γραφής). Ο ΟΠΕΚΕΠΕ έχει επιπλέον `campaign.go`, `coordinator.go`,
`farmer_gateway.go`, `farmer_session.go`, `onboarding_guard.go`, `orchestrator.go`,
`reconcile.go`, `recovery.go`, `registration.go`, `taxisnet_token.go` — αυτός
φιλοξενεί, πέρα από τον δικό του ρόλο ως endorser, και όλη την επιφάνεια του αγρότη
και τη λογική συντονισμού των δύο ροών.

---

## Οι 6 φορείς

| Φορέας | MSP | Θύρα | Κάνει |
|---|---|---|---|
| ΟΠΕΚΕΠΕ | `OpekepeMSP` | `8090` | ενορχηστρωτής · ΛΠΙΣ · φιλοξενεί το farmer gateway (self-custody) |
| ΑΑΔΕ | `AADEMSP` | `8091` | φορολογική επαλήθευση · ευαίσθητα δεδομένα μέσω transient → PDC |
| Περιφέρεια | `RegionalMSP` | `8092` | επαλήθευση γης & εκταρίων από το κτηματολόγιο |
| Υπουργείο | `MinistryMSP` | `8093` | κατανομή από το Εθνικό Απόθεμα · συνυπογραφή αποφάσεων άνω κατωφλίου |
| Τράπεζα | `BankMSP` | `8094` | εκτέλεση εντολών πληρωμής (IBAN) |
| EU Observer | `EUObserverMSP` | `8095` | read-only committer — δεν κάνει endorsement, δεν γράφει τίποτα |

Ο αγρότης (**FarmersMSP**) δεν τρέχει connector: είναι client-only, υπογράφει ο
ίδιος στον browser του ([docs/09](../docs/09.%20FARMER%20SELF-CUSTODY.md)).

**Event-driven, όχι κεντρικά ενορχηστρωμένο.** Κανείς δεν «καλεί» την ΑΑΔΕ: η ΑΑΔΕ
ακούει το κανάλι, βλέπει ότι υποβλήθηκε αίτηση, κάνει τον δικό της έλεγχο και
υπογράφει το αποτέλεσμα με το δικό της κλειδί.

---

## Εντολές

```bash
./deploy/ctl up connectors            # και τους 6, μέσα σε container
./deploy/ctl up connectors aade       # ΕΝΑΝ φορέα

./deploy/ctl dev backend aade         # go build + τρέξιμο στον host (~2΄΄, με delve)
./deploy/ctl restart aade backend     # ξαναδημιουργία από το ΤΡΕΧΟΝ compose
./deploy/ctl rebuild aade backend     # άλλαξες Go κώδικα → ξαναχτίσε ΚΑΙ αντικατέστησε
./deploy/ctl logs aade backend

cd backends && GOWORK=off go test ./...   # καθαρή λογική connector, χωρίς live Fabric
```

Κάθε φορέας έχει δικό του `Dockerfile`, αλλά όλοι μοιράζονται το ίδιο `go.mod` —
το build context είναι πάντα η ρίζα του `backends/`, όχι ο υποφάκελος του φορέα:

```bash
docker build -t opekepe-hlf-backend-aade:latest -f aade/Dockerfile .   # από backends/
```

Στην πράξη δεν χρειάζεται χειροκίνητα — το κάνει το `ctl rebuild`.

---

## Έλεγχος υγείας

```bash
curl -s http://localhost:8090/ready | python3 -m json.tool
```

Τρία επίπεδα: `/health` (η διεργασία ζει, πάντα 200) → `/ready` (το μητρώο απαντά
**και** το peer είναι προσιτό — αυτό χρησιμοποιεί το docker healthcheck) →
`/ready/chain` (+ το κανάλι απαντά — αυτό περιμένει το βήμα `seed`). Πλήρης πίνακας
και οδηγός επίλυσης προβλημάτων: [docs/06 §5](../docs/06.%20BACKENDS_GUIDE.md).

---

## Τεκμηρίωση

| | |
|---|---|
| [docs/06](../docs/06.%20BACKENDS_GUIDE.md) | ο πλήρης οδηγός — REST API, ποιος επιτρέπεται πού, σενάρια επιβεβαίωσης, επίλυση προβλημάτων |
| [docs/09](../docs/09.%20FARMER%20SELF-CUSTODY.md) | το farmer gateway που φιλοξενεί ο ΟΠΕΚΕΠΕ |
| [docs/22](../docs/22.%20PER-ORG%20CODE%20ISOLATION.md) | γιατί ο κώδικας ενός φορέα δεν βλέπει τον κώδικα ενός άλλου |
| [docs/26](../docs/26.%20CONNECTOR-REGISTRY%20SPLIT%20%26%20DEPLOYMENT%20ORDER%20PLAN.md) | ο διαχωρισμός connector/μητρώου |
