# Οδηγοί του αποθετηρίου

Αυτός ο φάκελος εξηγεί **πώς στήνεται και πώς διαβάζεται ο κώδικας**. Δεν υποκαθιστά
τις δύο πτυχιακές εκθέσεις (αυτές είναι τα PDF που κατατέθηκαν).

Όλες οι εντολές τρέχουν από τη ρίζα του repository, εκτός αν γράφει αλλιώς ο οδηγός.

---

## Από πού να ξεκινήσεις

| Θέλω να… | Άνοιξε |
|---|---|
| Καταλάβω τι είναι το σύστημα, σε μία σελίδα | [README στη ρίζα](../README.md) |
| Σηκώσω τα πάντα σε **ένα** μηχάνημα | [00. Αρχιτεκτονική και πρώτα βήματα](00.%20ARCHITECTURE%20%26%20GETTING%20STARTED.md) και μετά `./deploy/ctl up` |
| Δω τι κάνει κάθε βήμα του `ctl` | [25. Βήματα εκκίνησης και πύλες ετοιμότητας](25.%20BOOTSTRAP%20STEPS%20%26%20READINESS%20GATES.md) |
| Τρέξω μια πλήρη ροή (εγγραφή, αίτηση, ledger) | [RUNBOOK](../RUNBOOK.md) |
| Σηκώσω παραγωγή σε πολλά μηχανήματα | [19. Fabric πάνω από το πλέγμα](19.%20FABRIC%20OVER%20THE%20MESH%20-%20OPERATOR%20RUNBOOK.md) |

Προϋποθέσεις για dev: Docker Compose v2, Go 1.25, Node 22, και τα binaries του Fabric
(`./install-fabric.sh --fabric-version 3.0.0 --ca-version 1.5.12 binary`).

---

## Πύλες στο περιβάλλον ενός μηχανήματος

| Πύλη | Διεύθυνση |
|---|---|
| ΟΠΕΚΕΠΕ | http://localhost:8175 |
| ΑΑΔΕ | http://localhost:8176 |
| Περιφέρεια | http://localhost:8177 |
| Υπουργείο | http://localhost:8178 |
| Τράπεζα | http://localhost:8179 |
| EU Observer | http://localhost:8180 |
| Γεωργός | http://localhost:8181 |
| Taxisnet (προσομοίωση IdP) | http://localhost:8182 |

Ο γεωργός μπαίνει με wallet επέκτασης περιηγητή, όχι με Keycloak. Οι υπάλληλοι
μπαίνουν με Keycloak, ένα realm ανά φορέα. Λεπτομέρειες:
[07. Πύλες](07.%20FRONTENDS%20%26%20PORTALS%20GUIDE.md),
[08. Self-custody](08.%20FARMER%20SELF-CUSTODY.md).

---

## Οδηγοί ανά θέμα

| Οδηγός | Τι εξηγεί |
|---|---|
| [01. policy-chaincode](01.%20POLICY%20%20CHAINCODE.md) | Η πολιτική στο ledger ως δεδομένο (`CAP-2026-v1`), όχι ως σταθερές στον κώδικα. |
| [02. Εγγραφή γεωργού (προσωπικό)](02.%20FARMER%20ENROLLMENT.md) | Πώς το προσωπικό του ΟΠΕΚΕΠΕ εγκρίνει αίτηση εγγραφής. |
| [03. entitlement-chaincode](03.%20ENTITLEMENT%20CHAINCODE.md) | Δικαιώματα ενίσχυσης. |
| [04. subsidy-chaincode](04.%20SUBSIDY%20CHAINCODE.md) | Ενιαία Αίτηση Ενίσχυσης, έλεγχοι, πληρωμή. |
| [05. Seed και ερωτήματα](05.%20SEED-AND-QUERY-GUIDE.md) | Πώς γεμίζουν τα μητρώα και πώς ρωτάς το ledger. |
| [06. Backends](06.%20BACKENDS_GUIDE.md) | Connectors: REST προς την πύλη, gRPC προς το Fabric, HTTP προς το μητρώο. |
| [07. Πύλες](07.%20FRONTENDS%20%26%20PORTALS%20GUIDE.md) | Επτά πύλες React, θύρες, σύνδεση. |
| [08. Self-custody](08.%20FARMER%20SELF-CUSTODY.md) | Το wallet. Το κλειδί μένει στη συσκευή. |
| [09. Εγγραφή πολίτη](09.%20FARMER%20REGISTRATION.md) | Από Taxisnet μέχρι FarmersMSP. |
| [10. IPFS και πτυχίο](10.%20IPFS%20DIPLOMA%20STORAGE.md) | Πτυχίο νέου γεωργού εκτός αλυσίδας. |
| [11. Σενάρια από άκρο σε άκρο](11.%20E2E%20TESTING%20SCENARIOS%20GUIDE.md) | Τι να δοκιμάσεις στο UI. |
| [20. Απομόνωση ανά φορέα](20.%20PER-ORG%20CODE%20ISOLATION.md) | Κάθε μηχάνημα κρατά μόνο τον δικό του κώδικα. |
| [23. Δομή κώδικα](23.%20CODEBASE%20STRUCTURE%20REVIEW.md) | Γιατί οι φάκελοι είναι έτσι. |
| [24. Connector και μητρώο](24.%20CONNECTOR-REGISTRY%20SPLIT%20%26%20DEPLOYMENT%20ORDER%20PLAN.md) | Τα τρία επίπεδα: μητρώο, connector, κοινοπραξία. |
| [26. Ευρήματα ασφαλείας](26.%20SECURITY%20FINDINGS%20%26%20REMEDIATION.md) | Τι βρέθηκε, τι διορθώθηκε, τι μένει. |
| [27. Δοκιμές παραγωγής](27.%20PRODUCTION%20TEST%20PLAN%20%26%20RESEARCH-QUESTION%20MAPPING.md) | Πλάνο δοκιμών και ερευνητικά ερωτήματα. |
| [28. Ερευνητικά ερωτήματα](28.%20ΕΡΕΥΝΗΤΙΚΑ%20ΕΡΩΤΗΜΑΤΑ%20—%20ΚΑΤΑΣΤΑΣΗ%20ΚΑΙ%20ΕΥΡΗΜΑΤΑ.md) | Κατάσταση και μετρήσεις. |

Σύντομοι χάρτες φακέλων (όχι δεύτερη έκθεση):
[`chaincodes/README.md`](../chaincodes/README.md),
[`backends/README.md`](../backends/README.md),
[`external/README.md`](../external/README.md),
[`frontends/README.md`](../frontends/README.md),
[`deploy/README.md`](../deploy/README.md),
[`tests/README.md`](../tests/README.md).

---

## Σημειώματα συγγραφής των εκθέσεων

Τα αρχεία 12–18, 21–22, 29–31 είναι εσωτερικά πλάνα των δύο πτυχιακών
(όρια θεμάτων, σχήματα, μετρήσεις). Χρήσιμα αν γράφεις την έκθεση. Δεν είναι
οδηγός εγκατάστασης.
