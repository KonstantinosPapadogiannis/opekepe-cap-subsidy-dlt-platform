# Subsidy Chaincode — Οδηγός Εκτέλεσης Βημάτων

> **Chaincode:** `subsidy-chaincode`  
> **Channel:** `subsidychannel`  
> **Πηγή:** `chaincode/subsidy-chaincode/`

Αυτός ο οδηγός καλύπτει **τέσσερα σενάρια εκτέλεσης** για το subsidy-chaincode:  
1. Happy Path (PROFESSIONAL farmer)  
2. YOUNG farmer με bonus supplement  
3. Tax validation failure → rejection  
4. Escalation (ποσό > threshold) → Ministry co-endorsement  

Κάθε βήμα δείχνει: ποιος καλεί τη συνάρτηση, τι παράμετρους στέλνει, ποιο state γράφεται, και ποιο event εκπέμπεται.

---

## Προαπαιτούμενα

Πριν εκτελεστεί οποιοδήποτε βήμα του subsidy-chaincode:

- Το network είναι up (`./scripts/network.sh up`)
- Το `subsidychannel` έχει δημιουργηθεί (`./scripts/network.sh createChannel`)
- Και τα 3 chaincodes έχουν deployed:
  - `policy-chaincode` (ΠΡΩΤΑ — διαβάζεται από τα άλλα δύο)
  - `entitlement-chaincode` (ΠΡΙΝ subsidy — ο αγρότης χρειάζεται entitlements)
  - `subsidy-chaincode`
- Ο αγρότης έχει **ολοκληρωμένη** Entitlement Flow (status: COMPLETED) για το τρέχον KAP period
- Υπάρχει ενεργή policy στο `policy-chaincode` (POLICY::ACTIVE → π.χ. `CAP-2026-v1`)

---

## Βήμα 0 — Deploy subsidy-chaincode (μία φορά)

**Ποιος:** OPEKEPE admin (network operator)

```bash
# Package
peer lifecycle chaincode package subsidy.tar.gz \
  --path chaincode/subsidy-chaincode \
  --lang golang \
  --label subsidy_1.0

# Install σε κάθε org (OPEKEPE, AADE, Regional, Ministry, Bank)
peer lifecycle chaincode install subsidy.tar.gz

# Approve (5 orgs — OR policy)
peer lifecycle chaincode approveformyorg \
  --channelID subsidychannel \
  --name subsidy-chaincode \
  --version 1.0 \
  --sequence 1 \
  --collections-config chaincode/subsidy-chaincode/collections_config.json

# Commit
peer lifecycle chaincode commit \
  --channelID subsidychannel \
  --name subsidy-chaincode \
  --version 1.0 \
  --sequence 1 \
  --collections-config chaincode/subsidy-chaincode/collections_config.json
```

---

## Σενάριο 1 — Happy Path (PROFESSIONAL farmer)

### Βήμα 1.1 — RegisterApplication

**Ποιος:** OPEKEPE backend (μετά από farmer submission μέσω dApp)  
**Contract:** `ApplicationContract`  
**Endorser:** OpekepeMSP  

**Input JSON** (`applicationJSON`):
```json
{
  "farmerId": "GR123456789",
  "kapPeriod": "2023-2027",
  "submissionYear": 2026,
  "declaredParcels": [
    {
      "parcelId": "LPIS-ATT-001",
      "declaredHa": 3.2,
      "cropCode": "W100",
      "landUseType": "AC",
      "eligibleSchemes": ["BPS"]
    },
    {
      "parcelId": "LPIS-ATT-002",
      "declaredHa": 1.8,
      "cropCode": "B100",
      "landUseType": "AC",
      "eligibleSchemes": ["BPS"]
    }
  ],
  "requestedSchemes": ["BPS"],
  "supportingDocsIpfs": []
}
```

**Αποτέλεσμα:**
- State: `APPLICATION::{TxID}` → SubsidyApplication (status=SUBMITTED, totalDeclaredHa=5.0)
- Composite index: `appByFarmer~GR123456789~2026~{TxID}`
- Composite index: `appByStatus~SUBMITTED~2026~{TxID}`
- Event: `APPLICATION_SUBMITTED` → `{applicationId, farmerId, submissionYear, totalDeclaredHa, submittedAt}`

**Αποθήκευση `applicationId`:** το TxID αυτής της transaction (π.χ. `abc123...`)

---

### Βήμα 1.2 — ValidateCompleteness

**Ποιος:** OPEKEPE backend (αμέσως μετά την υποβολή)  
**Contract:** `ApplicationContract`  
**Endorser:** OpekepeMSP  

**Παράμετροι:**
```
applicationID = "abc123..."
```

**Αποτέλεσμα:**
- State: `APPLICATION::abc123...` → status=UNDER_VALIDATION
- Event: `APPLICATION_COMPLETE` → `{applicationId, farmerId, validatedAt}`

> Από εδώ, AADE και Regional backends ακούνε και ξεκινούν **παράλληλα** τις επαληθεύσεις.

---

### Βήμα 1.3α — RecordTaxValidation (AADE)

**Ποιος:** AADE backend (ακούει `APPLICATION_COMPLETE`)  
**Contract:** `ValidationContract`  
**Endorser:** AAADEMSP  

**Input JSON** (`validationJSON`):
```json
{
  "applicationId": "abc123...",
  "farmerId": "GR123456789",
  "status": "APPROVED",
  "confirmedCategory": "PROFESSIONAL",
  "taxCompliant": true,
  "insuranceActive": true
}
```

**Transient map** (ευαίσθητα φορολογικά στοιχεία):
```json
{
  "taxPrivate": {
    "applicationId": "abc123...",
    "taxId": "123456789",
    "debtAmount": 0,
    "clearanceDate": "2026-03-15T00:00:00Z"
  }
}
```

**Αποτέλεσμα:**
- State: `VALIDATION::abc123...::TAX` → TaxValidation (status=APPROVED)
- PDC `opekepe-aade-collection`: `TAX_PRIVATE::abc123...` → TaxValidationPrivate
- Forward ref: `APPLICATION::abc123...` → taxValidationId="abc123..._TAX"
- Event: `TAX_VALIDATED` → `{applicationId, farmerId, status="APPROVED", confirmedCategory="PROFESSIONAL"}`

---

### Βήμα 1.3β — RecordRegionalLandValidation (Regional)

**Ποιος:** Regional backend (ακούει `APPLICATION_COMPLETE`, παράλληλα με AADE)  
**Contract:** `ValidationContract`  
**Endorser:** RegionalMSP  

**Input JSON** (`validationJSON`):
```json
{
  "applicationId": "abc123...",
  "farmerId": "GR123456789",
  "status": "APPROVED",
  "validatedHa": 4.9,
  "hectareDiffPct": 0.02
}
```

**Transient map** (συντεταγμένες αγροτεμαχίων):
```json
{
  "landPrivate": {
    "applicationId": "abc123...",
    "validatedParcels": [
      {"parcelId": "LPIS-ATT-001", "declaredHa": 3.2, "validatedHa": 3.1, "coordinates": [[23.1, 38.0], [23.2, 38.0], [23.2, 38.1], [23.1, 38.0]], "overlapDetected": false, "eligibleSchemes": ["BPS"]},
      {"parcelId": "LPIS-ATT-002", "declaredHa": 1.8, "validatedHa": 1.8, "coordinates": [[23.3, 38.0], [23.4, 38.0], [23.4, 38.1], [23.3, 38.0]], "overlapDetected": false, "eligibleSchemes": ["BPS"]}
    ]
  }
}
```

**Αποτέλεσμα:**
- State: `VALIDATION::abc123...::LAND_REGIONAL` → LandValidation intermediate
- PDC `opekepe-regional-collection`: `LAND_PRIVATE::abc123...` → LandValidationPrivate
- Event: `REGIONAL_LAND_VALIDATED` → `{applicationId, farmerId, status, validatedHa=4.9, hectareDiffPct=0.02}`

---

### Βήμα 1.4 — RecordLPISValidation (OPEKEPE)

**Ποιος:** OPEKEPE backend (ακούει `REGIONAL_LAND_VALIDATED`, cross-check με Mock LPIS)  
**Contract:** `ValidationContract`  
**Endorser:** OpekepeMSP  

**Input JSON** (`validationJSON`):
```json
{
  "applicationId": "abc123...",
  "farmerId": "GR123456789",
  "status": "APPROVED",
  "validatedHa": 4.9,
  "hectareDiffPct": 0.02
}
```

**Αποτέλεσμα:**
- State: `VALIDATION::abc123...::LAND` → LandValidation τελικό (status=APPROVED, validatedHa=4.9, diff=2%)
- Forward ref: `APPLICATION::abc123...` → landValidationId="abc123..._LAND"
- Event: `LAND_VALIDATED` → `{applicationId, farmerId, status="APPROVED", validatedHa=4.9, hectareDiffPct=0.02}`

---

### Βήμα 1.5 — CollectAuthorityValidations (OPEKEPE)

**Ποιος:** OPEKEPE backend (ακούει `TAX_VALIDATED` + `LAND_VALIDATED`)  
**Contract:** `ValidationContract`  
**Endorser:** OpekepeMSP  

**Παράμετροι:**
```
applicationID = "abc123..."
```

**Αποτέλεσμα:**
- State: `APPLICATION::abc123...` → status=VALIDATION_COMPLETE
- Event: `ALL_VALIDATIONS_COMPLETE` → `{applicationId, farmerId, taxStatus="APPROVED", landStatus="APPROVED"}`

---

### Βήμα 1.6 — AssessEligibility (OPEKEPE)

**Ποιος:** OPEKEPE backend (ακούει `ALL_VALIDATIONS_COMPLETE`)  
**Contract:** `EligibilityContract`  
**Endorser:** OpekepeMSP  

**Παράμετροι:**
```
applicationID = "abc123..."
```

**Εσωτερικά βήματα (αυτόματα):**
1. Διαβάζει `VALIDATION::abc123...::TAX` → status=APPROVED, category=PROFESSIONAL
2. Διαβάζει `VALIDATION::abc123...::LAND` → validatedHa=4.9, diff=2%
3. Cross-chaincode → `policy-chaincode:GetActivePolicy()` → CAP-2026-v1
4. Cross-chaincode → `entitlement-chaincode:GetFarmerEntitlements("GR123456789", "2023-2027")` → {activeCount=5, totalValue=1000.0}
5. Υπολογισμός:
   - EntitlementValue = 1000/5 = 200 €/ha
   - EligibleHa = min(5.0, 4.9) = 4.9 ha, capped at 5 entitlements → 4.9 ha
   - Diff = 2% → policy rule ≤3%: penaltyFraction=0.0
   - GrossAmount = 4.9 × 200 = 980 €
   - PenaltyAmount = 0 €
   - NetEligibleAmount = 980 €
   - PROFESSIONAL → no supplement
   - FinalAmount = 980 €
   - RequiresEscalation = false (980 < threshold)

**Αποτέλεσμα:**
- State: `ELIGIBILITY::abc123...` → EligibilityAssessment (finalAmount=980, excluded=false)
- State: `APPLICATION::abc123...` → status=ELIGIBILITY_ASSESSED
- Event: `ELIGIBILITY_ASSESSED` → `{applicationId, farmerId, finalAmount=980, excluded=false, requiresEscalation=false}`

---

### Βήμα 1.7 — EvaluateApprovalPolicy (query — προαιρετικό)

**Ποιος:** OPEKEPE backend (πριν το FinalizeApprovalDecision)  
**Contract:** `ApprovalContract`  
**Τύπος:** evaluate (query, δεν γράφει state)  

**Παράμετροι:**
```
applicationID = "abc123..."
```

**Αποτέλεσμα:** `false` (no escalation needed)

---

### Βήμα 1.8 — FinalizeApprovalDecision (OPEKEPE)

**Ποιος:** OPEKEPE backend  
**Contract:** `ApprovalContract`  
**Endorser:** OpekepeMSP (μόνος, δεν χρειάζεται Ministry)  

**Παράμετροι:**
```
applicationID = "abc123..."
decision      = "APPROVED"
```

**Αποτέλεσμα:**
- State: `DECISION::abc123...` → ApprovalDecision (decision=APPROVED, approvedAmount=980, wasEscalated=false)
- State: `APPLICATION::abc123...` → status=APPROVED
- Event: `APPLICATION_APPROVED` → `{applicationId, farmerId, approvedAmount=980, wasEscalated=false}`

---

### Βήμα 1.9 — IssuePaymentOrder (OPEKEPE)

**Ποιος:** OPEKEPE backend (ακούει `APPLICATION_APPROVED`)  
**Contract:** `PaymentContract`  
**Endorser:** OpekepeMSP  

**Παράμετροι:**
```
applicationID = "abc123..."
```

**Transient map** (IBAN — ποτέ στο ledger):
```json
{
  "paymentPrivate": {
    "iban": "GR1601101250000000012300695",
    "bankName": "Alpha Bank",
    "accountHolder": "Γεώργιος Παπαδόπουλος"
  }
}
```

**Αποτέλεσμα:**
- State: `PAYMENT_ORDER::abc123...` → PaymentOrder (amount=980, currency=EUR, status=PENDING)
- PDC `opekepe-bank-collection`: `PAYMENT_PRIVATE::abc123...` → PaymentPrivate (IBAN)
- Composite index: `payByStatus~PENDING~abc123...`
- State: `APPLICATION::abc123...` → status=PAYMENT_ORDERED
- Event: `PAYMENT_ORDER_ISSUED` → `{applicationId, farmerId, orderId, amount=980, currency="EUR"}`

---

### Βήμα 1.10 — RecordPaymentExecution (Bank)

**Ποιος:** Bank backend (ακούει `PAYMENT_ORDER_ISSUED`, εκτελεί πληρωμή στο core banking)  
**Contract:** `PaymentContract`  
**Endorser:** BankMSP  

**Input JSON** (`paymentRecordJSON`):
```json
{
  "applicationId": "abc123...",
  "status": "EXECUTED",
  "executedAmount": 980.0,
  "transactionRef": "BANK-TXN-2026-00123"
}
```

**Αποτέλεσμα:**
- State: `PAYMENT_RECORD::abc123...` → PaymentRecord (status=EXECUTED, transactionRef=BANK-TXN-2026-00123)
- State: `PAYMENT_ORDER::abc123...` → status=EXECUTED
- State: `APPLICATION::abc123...` → status=PAYMENT_COMPLETE
- Event: `PAYMENT_COMPLETED` → `{applicationId, farmerId, executedAmount=980, transactionRef}`

> **Τέλος Happy Path.** Ο αγρότης λαμβάνει 980 € ΒΕΣ.

---

## Σενάριο 2 — YOUNG farmer με bonus supplement

Ίδιο με Σενάριο 1 εκτός από:

### Βήμα 2.3α — RecordTaxValidation (AADE)

Η AADE επιβεβαιώνει κατηγορία YOUNG:
```json
{
  "applicationId": "def456...",
  "farmerId": "GR987654321",
  "status": "APPROVED",
  "confirmedCategory": "YOUNG",
  "taxCompliant": true,
  "insuranceActive": true
}
```

### Βήμα 2.6 — AssessEligibility (OPEKEPE)

Η εκτίμηση επιλεξιμότητας εφαρμόζει Young Farmer Bonus:

**Εσωτερικός υπολογισμός:**
- EntitlementValue = 200 €/ha
- EligibleHa = 4.9 ha
- Diff = 2% → no penalty
- GrossAmount = 4.9 × 200 = 980 €
- NetEligibleAmount = 980 €
- Young Farmer Supplement:
  - BonusFactor = 0.25 (από policy)
  - MaxHectares (π.χ. 5 ha) → bonusHa = 4.9
  - Supplement = 4.9 × 200 × 0.25 = 245 €
- FinalAmount = 980 + 245 = **1225 €**

> Αν 1225 > ThresholdEuros (π.χ. 1000): `RequiresEscalation = true` → βλέπε Σενάριο 4.

---

## Σενάριο 3 — Tax validation failure → Rejection

### Βήμα 3.3α — RecordTaxValidation (AADE) — REJECTED

```json
{
  "applicationId": "ghi789...",
  "farmerId": "GR111222333",
  "status": "REJECTED",
  "confirmedCategory": "PROFESSIONAL",
  "taxCompliant": false,
  "insuranceActive": false,
  "rejectionCode": "TAX_DEBT_OUTSTANDING"
}
```

**Αποτέλεσμα:**
- State: `VALIDATION::ghi789...::TAX` → status=REJECTED

### Βήματα 3.3β → 3.5

Εκτελούνται κανονικά (Land validation, LPIS, CollectAuthorityValidations).  
Το `CollectAuthorityValidations` δεν απορρίπτει αν TAX=REJECTED — απλά το καταγράφει.

### Βήμα 3.6 — AssessEligibility → Exclusion

**Εσωτερικός υπολογισμός:**
- Tax validation status = REJECTED → **exclusion αμέσως**
- FinalAmount = 0, Excluded = true, RequiresEscalation = false

### Βήμα 3.8 — FinalizeApprovalDecision

**Παράμετροι:**
```
applicationID = "ghi789..."
decision      = "REJECTED"
```

**Αποτέλεσμα:**
- State: `DECISION::ghi789...` → ApprovalDecision (decision=REJECTED, rejectionCode=TAX_NON_COMPLIANT)
- State: `APPLICATION::ghi789...` → status=REJECTED
- Event: `APPLICATION_REJECTED` → `{applicationId, farmerId, rejectionCode="TAX_NON_COMPLIANT", rejectionReason="farmer is not tax compliant"}`

> Δεν εκδίδεται payment order. Ο αγρότης ενημερώνεται μέσω dApp event listener.

---

## Σενάριο 4 — Escalation (FinalAmount > threshold)

### Βήμα 4.6 — AssessEligibility → RequiresEscalation

Αν ο αγρότης έχει μεγάλες εκτάσεις ή YOUNG bonus και FinalAmount > ThresholdEuros:
- `RequiresEscalation = true`
- Event: `ELIGIBILITY_ASSESSED` → `{..., requiresEscalation=true}`

### Βήμα 4.7 — EvaluateApprovalPolicy

**Αποτέλεσμα:** `true` (escalation required)

**Το OPEKEPE backend:**
1. Ενημερώνει το Ministry backend
2. Ζητά co-endorsement για το επόμενο βήμα

### Βήμα 4.8 — FinalizeApprovalDecision (AND endorsement)

**Παράμετροι:**
```
applicationID = "jkl012..."
decision      = "APPROVED"
```

**Endorsement policy (network):** AND(OpekepeMSP, MinistryMSP)

Η transaction πρέπει να εγκριθεί και από OPEKEPE gateway και από Ministry gateway.

**Αποτέλεσμα:**
- State: `DECISION::jkl012...` → ApprovalDecision (wasEscalated=true, secondaryEndorser="MinistryMSP")
- Event: `APPLICATION_APPROVED` → `{..., wasEscalated=true}`

---

## Queries (Read-only — χωρίς endorsement)

### GetApplicationStatus

```bash
peer chaincode query \
  -C subsidychannel \
  -n subsidy-chaincode \
  -c '{"Args":["ApplicationContract:GetApplicationStatus","abc123..."]}'
```

### CalculateEligibleAmount

```bash
peer chaincode query \
  -C subsidychannel \
  -n subsidy-chaincode \
  -c '{"Args":["EligibilityContract:CalculateEligibleAmount","abc123..."]}'
# Απάντηση: 980
```

### EvaluateApprovalPolicy

```bash
peer chaincode query \
  -C subsidychannel \
  -n subsidy-chaincode \
  -c '{"Args":["ApprovalContract:EvaluateApprovalPolicy","abc123..."]}'
# Απάντηση: false
```

### GetApplicationHistory (audit)

```bash
peer chaincode query \
  -C subsidychannel \
  -n subsidy-chaincode \
  -c '{"Args":["AuditContract:GetApplicationHistory","abc123..."]}'
```

### GetValidationAuditTrail

```bash
peer chaincode query \
  -C subsidychannel \
  -n subsidy-chaincode \
  -c '{"Args":["AuditContract:GetValidationAuditTrail","abc123..."]}'
```

### QueryApplicationsByStatus (CouchDB)

```bash
peer chaincode query \
  -C subsidychannel \
  -n subsidy-chaincode \
  -c '{"Args":["AuditContract:QueryApplicationsByStatus","APPROVED"]}'
```

### QueryByFarmer (CouchDB)

```bash
peer chaincode query \
  -C subsidychannel \
  -n subsidy-chaincode \
  -c '{"Args":["AuditContract:QueryByFarmer","GR123456789"]}'
```

### QueryByScheme (CouchDB)

```bash
peer chaincode query \
  -C subsidychannel \
  -n subsidy-chaincode \
  -c '{"Args":["AuditContract:QueryByScheme","BPS"]}'
```

---

## State Keys — Χάρτης World State

Μετά από ένα ολοκληρωμένο Happy Path, τα παρακάτω keys υπάρχουν στο World State:

```
APPLICATION::{applicationId}          → SubsidyApplication (status=PAYMENT_COMPLETE)
VALIDATION::{applicationId}::TAX      → TaxValidation (status=APPROVED)
VALIDATION::{applicationId}::LAND_REGIONAL → LandValidation intermediate
VALIDATION::{applicationId}::LAND     → LandValidation τελικό (status=APPROVED)
ELIGIBILITY::{applicationId}          → EligibilityAssessment (finalAmount=980)
DECISION::{applicationId}             → ApprovalDecision (decision=APPROVED)
PAYMENT_ORDER::{applicationId}        → PaymentOrder (status=EXECUTED)
PAYMENT_RECORD::{applicationId}       → PaymentRecord (status=EXECUTED)
POLICY::ACTIVE                        → "CAP-2026-v1" (από policy-chaincode)
```

**Private Data Collections (PDC):**
```
opekepe-aade-collection:    TAX_PRIVATE::{applicationId}
opekepe-regional-collection: LAND_PRIVATE::{applicationId}
opekepe-bank-collection:    PAYMENT_PRIVATE::{applicationId}
```

---

## Ροή Events — Timeline

```
APPLICATION_SUBMITTED          ← RegisterApplication
APPLICATION_COMPLETE           ← ValidateCompleteness
TAX_VALIDATED                  ← RecordTaxValidation (AADE)
REGIONAL_LAND_VALIDATED        ← RecordRegionalLandValidation (Regional)
LAND_VALIDATED                 ← RecordLPISValidation (OPEKEPE)
ALL_VALIDATIONS_COMPLETE       ← CollectAuthorityValidations (OPEKEPE)
ELIGIBILITY_ASSESSED           ← AssessEligibility (OPEKEPE)
APPLICATION_APPROVED | REJECTED ← FinalizeApprovalDecision
PAYMENT_ORDER_ISSUED           ← IssuePaymentOrder (OPEKEPE)
PAYMENT_COMPLETED | FAILED     ← RecordPaymentExecution (Bank)
```

---

## KAP Penalty Reference

| Διαφορά εκταρίων | PenaltyFactor (από policy) | Αποτέλεσμα |
|---|---|---|
| ≤ 3% | 0.0 | Καμία ποινή — πλήρες BES |
| 3–20% | 0.10 (ή άλλο από policy) | BES × (1 − penaltyFactor) |
| 20–50% | 0.50 (ή άλλο από policy) | BES × (1 − penaltyFactor) |
| > 50% | -1 (exclusion) | Αποκλεισμός — BES = 0 |

> Τα ακριβή thresholds και penalty factors ορίζονται στη policy `cap-2026-v1.json`  
> και μεταφορτώνονται on-chain μέσω `policy-chaincode:CreatePolicy()`.

---

## Σφάλματα και Αντιμετώπιση

| Σφάλμα | Αιτία | Λύση |
|---|---|---|
| `application X must be UNDER_VALIDATION` | Λάθος σειρά βημάτων | Ελέγξτε status με `GetApplicationStatus` |
| `transient key 'paymentPrivate' is required` | Λείπουν τραπεζικά στοιχεία | Στείλτε IBAN στο transient map |
| `no active policy configured` | Δεν υπάρχει policy on-chain | Deploy + `CreatePolicy()` στο policy-chaincode |
| `cannot approve application: excluded` | AssessEligibility εξέκλεισε | Ελέγξτε tax/land validations |
| `regional land validation not found` | RecordLPISValidation πριν RecordRegionalLandValidation | Σεβαστείτε τη σειρά βημάτων 1.3β → 1.4 |
| `rich query failed` | Peers με LevelDB αντί CouchDB | Βεβαιωθείτε CORE_LEDGER_STATE_STATEDATABASE=CouchDB |
