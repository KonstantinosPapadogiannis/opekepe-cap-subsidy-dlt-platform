# Οδηγός Εκτέλεσης & Δοκιμών: Plan 6 (Consortium Backends)

Αυτός ο οδηγός περιγράφει αναλυτικά τα βήματα για την προετοιμασία του δικτύου Hyperledger Fabric, τη μεταγλώττιση (compile) και την εκκίνηση των 5 backend υπηρεσιών της κοινοπραξίας ΟΠΕΚΕΠΕ, καθώς και τη δοκιμή των 5 επιχειρησιακών σεναρίων.

---

## 🏗️ Αρχιτεκτονική & Ρόλοι Υπηρεσιών

Οι 5 backend υπηρεσίες λειτουργούν με βάση τα γεγονότα (**Event-Driven**) και συνδέονται στο κανάλι `subsidychannel` χρησιμοποιώντας τα δικά τους MSP identities:

1. **OPEKEPE (`OpekepeMSP`)**: Ο ενορχηστρωτής του δικτύου και ιδιοκτήτης του εθνικού ΛΠΙΣ. Τρέχει το REST API και συντονίζει τα βήματα εγκυρότητας και πληρωμών.
2. **AADE (`AAADEMSP`)**: Η φορολογική αρχή. Ελέγχει τη φορολογική ενημερότητα και την κατηγορία του αγρότη. Στέλνει ευαίσθητα δεδομένα (ΑΦΜ, εισόδημα) μέσω **Transient Data** στο Private Data Collection (PDC).
3. **Regional (`RegionalMSP`)**: Η Περιφερειακή Αρχή. Ελέγχει και καταγράφει τα γεωγραφικά δεδομένα των αγροτεμαχίων από την τοπική βάση δεδομένων.
4. **Ministry (`MinistryMSP`)**: Το Υπουργείο. Εγκρίνει τις εθνικές κατανομές δικαιωμάτων και συνυπογράφει (co-endorse) αποφάσεις μεγάλης αξίας (>100.000€).
5. **Bank (`BankMSP`)**: Η πληρώτρια τράπεζα. Εκτελεί τις εντολές πληρωμής μεταφέροντας τα ποσά στους IBAN των αγροτών.

---

## 📋 Προαπαιτούμενα

Βεβαιωθείτε ότι βρίσκεστε στο σωστό φάκελο και έχετε εγκατεστημένα τα εργαλεία:
- **Go 1.21+**
- **Docker & Docker Compose**
- **Fabric Samples Binaries** (εγκατεστημένα στο `./fabric-samples/bin`)

---

## 🛠️ Βήμα 1: Ανάσταση & Προετοιμασία του Δικτύου (Fabric Network)

Αν το δίκτυο έχει σταματήσει ή έχει γίνει επανεκκίνηση του συστήματος, τα CCaaS (Chaincode-as-a-Service) containers πρέπει να ξεκινήσουν με τα σωστά **Package IDs**. 

Τρέξτε τις παρακάτω εντολές με τη σειρά:

```bash
# 1. Μετάβαση στο root folder
cd ~/Desktop/OPEKEPE-HLF

# 2. Ρύθμιση των μεταβλητών περιβάλλοντος για τα εργαλεία peer
NET="$HOME/Desktop/OPEKEPE-HLF/network"
export FABRIC_CFG_PATH="$NET"
export PATH="$HOME/Desktop/OPEKEPE-HLF/fabric-samples/bin:$PATH"

# 3. Υπολογισμός των Package IDs από τα ήδη εγκατεστημένα chaincode packages
POL_ID=$(peer lifecycle chaincode calculatepackageid "${NET}/channel-artifacts/packages/policy-chaincode.tar.gz")
ENT_ID=$(peer lifecycle chaincode calculatepackageid "${NET}/channel-artifacts/packages/entitlement-chaincode.tar.gz")
SUB_ID=$(peer lifecycle chaincode calculatepackageid "${NET}/channel-artifacts/packages/subsidy-chaincode.tar.gz")

echo "Package IDs calculated successfully:"
echo "  Policy: $POL_ID"
echo "  Entitlement: $ENT_ID"
echo "  Subsidy: $SUB_ID"

# 4. Εκκίνηση των chaincode containers με τα σωστά IDs
POLICY_CC_PACKAGE_ID="${POL_ID}" \
ENTITLEMENT_CC_PACKAGE_ID="${ENT_ID}" \
SUBSIDY_CC_PACKAGE_ID="${SUB_ID}" \
docker compose -f "${NET}/docker-compose.yaml" --env-file "${NET}/.env" up -d \
  policy-cc-opekepe       policy-cc-aade       policy-cc-regional \
  policy-cc-ministry      policy-cc-bank       \
  entitlement-cc-opekepe  entitlement-cc-aade  entitlement-cc-regional \
  entitlement-cc-ministry entitlement-cc-bank  \
  subsidy-cc-opekepe      subsidy-cc-aade      subsidy-cc-regional \
  subsidy-cc-ministry     subsidy-cc-bank
```

---

## ⚙️ Βήμα 2: Μεταγλώττιση (Compile) των Backends

Τα backends είναι οργανωμένα σε ένα ενιαίο Go Module για αποφυγή διπλότυπου κώδικα. Μεταγλωττίζουμε και τα 5 binaries εκτελώντας:

```bash
# Μετάβαση στο φάκελο backends
cd ~/Desktop/OPEKEPE-HLF/backends

# Compile όλων των υπηρεσιών
go build -o bin/opekepe ./opekepe
go build -o bin/aade ./aade
go build -o bin/regional ./regional
go build -o bin/ministry ./ministry
go build -o bin/bank ./bank

# Επιβεβαίωση δημιουργίας των binaries
ls -la bin/
```

---

## 🚀 Βήμα 3: Εκκίνηση των Υπηρεσιών

Χρησιμοποιούμε το script `run-backends.sh` για να ξεκινήσουμε όλες τις υπηρεσίες μαζί. Το script αναλαμβάνει να περάσει τις σωστές ταυτότητες (certificates) και να καταγράψει τα logs.

```bash
# Εκκίνηση όλων των backends στο παρασκήνιο (foreground logs)
dev-deploy/scripts/run-backends.sh
```

> [!TIP]
> Μπορείτε να παρακολουθήσετε τα logs ξεχωριστά ανά υπηρεσία ανοίγοντας ένα νέο τερματικό και εκτελώντας:
> `tail -f ../.backend-logs/opekepe.log`
> `tail -f ../.backend-logs/bank.log`

---

## 🔍 Βήμα 4: REST API & Έλεγχος Σεναρίων (Testing)

Η υπηρεσία του ΟΠΕΚΕΠΕ (`opekepe`) εκθέτει ένα HTTP REST API στη θύρα `8090` για την ανάκτηση της κατάστασης των αιτήσεων και των αγροτών.

### Χρήσιμα API Endpoints (curl commands):

```bash
# 1. Έλεγχος Υγείας & Σύνδεσης Gateway
curl -s http://localhost:8090/health | python3 -m json.tool

# 2. Συνολική εικόνα (Overview) όλων των seeded αγροτών
curl -s http://localhost:8090/api/admin/overview | python3 -m json.tool

# 3. Αναζήτηση συγκεκριμένου αγρότη (ΑΦΜ 800123456)
curl -s http://localhost:8090/api/farmers/800123456 | python3 -m json.tool

# 4. Αναζήτηση δικαιωμάτων συγκεκριμένου αγρότη
curl -s http://localhost:8090/api/entitlements/800123456 | python3 -m json.tool

# 5. Αναζήτηση αιτήσεων ανά κατάσταση (π.χ. ολοκληρωμένες πληρωμές)
curl -s "http://localhost:8090/api/applications?status=PAYMENT_COMPLETE" | python3 -m json.tool
```

---

## 🧪 Ανάλυση Επιχειρησιακών Σεναρίων

Στο mock σύστημα (`backends/internal/mock/data.go`) υπάρχουν προ-εγκατεστημένοι αγρότες που αντιπροσωπεύουν 5 διαφορετικά επιχειρησιακά σενάρια:

### 1. Happy Path (ΑΦΜ: `800123456` - Γεώργιος Γεωργίου)
- **Περιγραφή**: Ο αγρότης είναι πλήρως ενήμερος, δεν έχει επικαλύψεις στα αγροτεμάχια.
- **Ροή**: Completeness Check ➔ Tax/Land Validations OK ➔ LPIS Cross-Check OK ➔ Eligibility Assessed (BISS) ➔ Approved ➔ Payment Executed.
- **Έλεγχος**: 
  `curl -s http://localhost:8090/api/farmers/800123456` (Θα πρέπει να επιστρέψει active: true).

### 2. Escalation / High-Value (ΑΦΜ: `633678901` - Δημήτριος Δημητρίου)
- **Περιγραφή**: Μεγάλος αγρότης (210.5 ha) με αιτούμενο ποσό επιδότησης άνω των 100.000€.
- **Ροή**: Η αίτηση περνάει κανονικά τις επικυρώσεις, αλλά λόγω υψηλού ποσού απαιτεί **διπλή υπογραφή (escalation)**. Το backend του ΟΠΕΚΕΠΕ καλεί τη gateway ζητώντας co-endorsement από το peer του Υπουργείου (`MinistryMSP`).
- **Έλεγχος**: 
  Στα logs του `opekepe.log` θα δείτε: `FinalizeApprovalDecision ... decision=APPROVED · endorsement=OPEKEPE+Ministry (escalated)`.

### 3. Tax Rejection (ΑΦΜ: `711456789` - Ιωάννης Ιωάννου)
- **Περιγραφή**: Ο αγρότης έχει ληξιπρόθεσμα χρέη στην ΑΑΔΕ ή δεν είναι εγγεγραμμένος στο φορολογικό μητρώο.
- **Ροή**: Κατά το Tax Validation, η ΑΑΔΕ επιστρέφει σφάλμα. Η αίτηση απορρίπτεται άμεσα.
- **Έλεγχος**:
  `curl -s "http://localhost:8090/api/applications?status=REJECTED"` (Θα δείτε την αίτηση του Ιωάννη με Rejection Code: `TAX_NON_COMPLIANT`).

### 4. Young Farmer Bonus (ΑΦΜ: `722567890` - Μαρία Παπαδοπούλου)
- **Περιγραφή**: Νέα αγρότισσα. Δικαιούται επιπλέον ενίσχυση (Young Farmer Bonus) από το εθνικό απόθεμα.
- **Ροή**: Κατά την έγκριση κατανομής από το Υπουργείο, υπολογίζεται το Bonus και εκδίδονται τα ανάλογα δικαιώματα.
- **Έλεγχος**:
  `curl -s http://localhost:8090/api/entitlements/722567890` (Θα εμφανίσει `bonusIssued` > 0).

### 5. Payment Failure / Timeout (ΑΦΜ: `211789012` - Κωνσταντίνος Κωνσταντίνου)
- **Περιγραφή**: Κατά την πληρωμή, το core banking σύστημα της τράπεζας επιστρέφει προσωρινό σφάλμα (timeout).
- **Ροή**: Η τράπεζα (`bank` service) λαμβάνει το event πληρωμής, αποτυγχάνει η πρώτη προσπάθεια, αλλά πραγματοποιεί αυτόματο internal retry. Η δεύτερη προσπάθεια πετυχαίνει και η αίτηση ολοκληρώνεται.
- **Έλεγχος**:
  Στα logs της τράπεζας (`bank.log`) θα δείτε: `attempt #1 failed ... core banking reconciliation: reprocessing ... reprocess succeeded`.

---

## 🛑 Βήμα 5: Τερματισμός των Υπηρεσιών

Για να σταματήσετε με ασφάλεια όλες τις backend υπηρεσίες που τρέχουν στο background, εκτελέστε:

```bash
cd ~/Desktop/OPEKEPE-HLF/backends
dev-deploy/scripts/run-backends.sh stop
```
