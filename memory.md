# OPEKEPE-HLF — Master Reference

> Πτυχιακή εργασία: Κατανεμημένο σύστημα διαχείρισης αγροτικών επιδοτήσεων ΚΑΠ μέσω Hyperledger Fabric blockchain.
> Git branch: `nasty` | Project root: `~/Desktop/hua/OPEKEPE-HLF/`

---

## 1. PROJECT OVERVIEW

Αντικαθιστά την κεντρικοποιημένη διαχείριση του ΟΠΕΚΕΠΕ (Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων) με consortium-based distributed trust model. Πολλαπλοί κρατικοί φορείς (ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρεια, Υπουργείο, Τράπεζα, ΕΕ) συμμετέχουν στο endorsement και validation των επιδοτήσεων ΚΑΠ.

**Δύο ανεξάρτητα chaincodes στο ίδιο channel (`subsidychannel`):**
- **entitlement-chaincode** → τρέχει μία φορά ανά ΚΑΠ περίοδο (απόδοση δικαιωμάτων)
- **subsidy-chaincode** → τρέχει κάθε χρόνο (ΕΑΕ — Ενιαία Αίτηση Ενίσχυσης)

---

## 2. TECH STACK (FROZEN — μην αλλάζεις εκδόσεις χωρίς ερώτηση)

| Τεχνολογία | Έκδοση |
|---|---|
| Hyperledger Fabric | v3.0.0 (Sm
| fabric-contract-api-go/v2 | v2.0.0 |
| fabric-gateway (SDK) | v1.4.0 |
| Node.js | v22 |
| React | 19 |
| Vite | 8 |
| TypeScript | ~6.0.2 |
| CouchDB | latest (state database, rich queries) |
| IPFS Kubo | v0.32.1 |
| Docker | 29.x |
| Docker Compose | v5 |
| Chrome Extension | Manifest V3 + Web Crypto API |

**dApp dependencies (από package.json):**
- `@tanstack/react-query` ^5.100.6
- `axios` ^1.15.2
- `react-router-dom` ^7.14.2
- `zustand` ^5.0.12

---

## 3. ORGANIZATIONS & ROLES

| Org | Peer | CA | Orderer | Gateway | Role |
|---|---|---|---|---|---|
| OPEKEPE | peer0.opekepe | ca.opekepe | orderer0.opekepe | ✓ (για dApp) | Orchestrator, κύριος Endorser |
| AADE | peer0.aade | ca.aade | orderer0.aade | ✓ (δικό backend) | Tax Validation Endorser |
| Regional | peer0.regional | ca.regional | orderer0.regional | ✓ (δικό backend) | Land Validation Endorser |
| Ministry | peer0.ministry | ca.ministry | orderer0.ministry | ✓ (δικό backend) | Escalation + National Allocation Endorser |
| Bank | peer0.bank | ca.bank | — | ✓ (δικό backend) | Payment Endorser |
| EU Observer | peer0.euobserver | ca.eu | — | ✓ (for analytics dashboard) | Committer ONLY (read-only audit) |

**Orderers:** 4 (OPEKEPE, AADE, Regional, Ministry) — SmartBFT consensus, f=1, quorum=3

---

## 4. CHAINCODES

### 4.1 entitlement-chaincode

**Smart Contracts & Endorsement Policies:**

| Contract | Function | Endorser | Event |
|---|---|---|---|
| EntitlementRequestContract | SubmitEntitlementRequest() | OPEKEPE | ENTITLEMENT_REQUEST_SUBMITTED |
| EntitlementVerificationContract | RecordFarmerVerification() | AADE | FARMER_VERIFIED |
| EntitlementVerificationContract | RecordLandVerification() | Regional | LAND_VERIFIED |
| EntitlementAllocationContract | ApproveNationalAllocation() | Ministry | NATIONAL_ALLOCATION_APPROVED |
| EntitlementIssuanceContract | IssueEntitlements() | AND(OPEKEPE, Ministry) | ENTITLEMENTS_ISSUED |
| EntitlementTransferContract | TransferEntitlement() | AND(OPEKEPE, Ministry) | ENTITLEMENT_TRANSFERRED |
| EntitlementQueryContract | GetFarmerEntitlements() | — query only — | — |
| EntitlementQueryContract | GetEntitlementHistory() | — query only — | — |

**State Keys:**
```
ENT_REQ::{farmerId}::{kapPeriod}
ENT_VERIFY::{requestId}::FARMER
ENT_VERIFY::{requestId}::LAND
ENT_ALLOCATION::{requestId}
ENT::{farmerId}::{kapPeriod}::{index}
ENT_SUMMARY::{farmerId}::{kapPeriod}
```

**Private Data Collections (PDC):**
```
PDC: ENT_PRIVATE::{requestId}::TAX   → entitlement-opekepe-aade-collection
PDC: ENT_PRIVATE::{requestId}::LAND  → entitlement-opekepe-regional-collection
```

---

### 4.2 subsidy-chaincode

**Smart Contracts & Endorsement Policies:**

| Contract | Function | Endorser | Event |
|---|---|---|---|
| ApplicationContract | RegisterApplication() | OPEKEPE | APPLICATION_SUBMITTED |
| ApplicationContract | ValidateCompleteness() | OPEKEPE | APPLICATION_COMPLETE |
| ApplicationContract | CancelApplication() | OPEKEPE | APPLICATION_CANCELLED |
| ApplicationContract | GetApplicationStatus() | — query only — | — |
| ValidationContract | RecordTaxValidation() | AADE | TAX_VALIDATED |
| ValidationContract | RecordLandValidation() | Regional | LAND_VALIDATED |
| ValidationContract | CollectAuthorityValidations() | OPEKEPE | ALL_VALIDATIONS_COMPLETE |
| EligibilityContract | AssessEligibility() | OPEKEPE (+Ministry αν escalation) | ELIGIBILITY_ASSESSED |
| EligibilityContract | CalculateEligibleAmount() | OPEKEPE | — |
| ApprovalContract | EvaluateApprovalPolicy() | OPEKEPE | — |
| ApprovalContract | FinalizeApprovalDecision() | OPEKEPE ή AND(OPEKEPE,Ministry) | APPLICATION_APPROVED / APPLICATION_REJECTED |
| PaymentContract | IssuePaymentOrder() | OPEKEPE | PAYMENT_ORDER_ISSUED |
| PaymentContract | RecordPaymentExecution() | Bank | PAYMENT_COMPLETED / PAYMENT_FAILED |
| AuditContract | GetApplicationHistory() | — query only — | — |
| AuditContract | GetValidationAuditTrail() | — query only — | — |
| AuditContract | QueryApplicationsByStatus() | — query only (CouchDB) — | — |
| AuditContract | QueryByFarmer() | — query only — | — |
| AuditContract | QueryByScheme() | — query only — | — |

**State Keys:**
```
APPLICATION::{applicationId}
VALIDATION::{applicationId}::TAX
VALIDATION::{applicationId}::LAND
ELIGIBILITY::{applicationId}
DECISION::{applicationId}
PAYMENT_ORDER::{applicationId}
PAYMENT_RECORD::{applicationId}
```

**Private Data Collections (PDC):**
```
PDC: TAX_PRIVATE::{applicationId}     → opekepe-aade-collection
PDC: LAND_PRIVATE::{applicationId}    → opekepe-regional-collection
PDC: PAYMENT_PRIVATE::{applicationId} → opekepe-bank-collection
```

**KAP Penalty Logic (CalculateEligibleAmount):**

> ⚠️ Δεν είναι πλέον hardcoded — φορτώνεται dynamically από το active CAP policy (βλ. §4.3).

```
Default rules (CAP-2026-v1 — εφόσον δεν έχει ανέβει policy, χρησιμοποιούνται αυτές):
≤3% διαφορά (declared vs validated ha)  → καμία ποινή
3-20% διαφορά                           → μείωση = διαφορά
20-50% διαφορά                          → ποινή 1× διαφορά
>50% διαφορά                            → αποκλεισμός

BES = min(declared, validated) × entitlementValue × (1 - penalty)
```

---

### 4.3 CAP Policy Engine (Dynamic Eligibility)

**Γιατί χρειαζόμαστε policy engine:**
- Η ΚΑΠ αλλάζει κάθε μερικά χρόνια (CAP 2014-2020, CAP 2023-2027, CAP 2026+)
- Χωρίς policy engine: κάθε αλλαγή → chaincode rewrite + redeploy + approve από 5 orgs
- Με policy engine: νέο YAML → Ministry+OPEKEPE υπογράφουν `UpdateEligibilityPolicy()` → policy stored on-chain → chaincode τη διαβάζει αυτόματα

**Αρχιτεκτονικό Flow:**
```
EU Regulation
  → YAML Policy file (off-chain)
  → scripts/validate-policy.sh (JSON Schema validation)
  → scripts/upload-policy.sh (parse YAML → JSON)
  → UpdateEligibilityPolicy(policyJSON, version) transaction
  → AND(MinistryMSP, OpekepeMSP) endorsement
  → POLICY::{version} + POLICY::ACTIVE stored on-chain
  → CalculateEligibleAmount() / IssueEntitlements() call LoadActivePolicy()
  → Dynamic validation βάσει active policy
```

**YAML Policy Schema (off-chain format):**
```yaml
version: "CAP-2026-v1"
effectiveDate: "2026-01-01"
expiryDate: "2030-12-31"
eligibility:
  minHectares: 1.0
  maxHectares: 500.0
  minAge: 18
  allowedFarmerCategories: [PROFESSIONAL, YOUNG]
  exclusionCriteria: [TAX_NON_COMPLIANT, CRIMINAL_RECORD, FALSIFIED_DOCUMENTS]
youngFarmerBonus:
  bonusFactor: 0.25
  maxHectares: 90
penaltyRules:
  - maxDiffPercent: 0.03   # ≤3%  → καμία ποινή
    penaltyFactor: 0.0
  - maxDiffPercent: 0.20   # 3-20% → μείωση = διαφορά
    penaltyFactor: 1.0
  - maxDiffPercent: 0.50   # 20-50% → ποινή 1× διαφορά
    penaltyFactor: 2.0
  - maxDiffPercent: 1.0    # >50%  → αποκλεισμός
    penaltyFactor: -1
paymentSchemes:
  BPS:
    name: "Basic Payment Scheme"
    baseValuePerHectare: 250.0
    maxPaymentEuros: 150000.0
  YOUNG_SUPPLEMENT:
    name: "Young Farmer Supplement"
    bonusFactor: 0.25
    maxHectares: 90
entitlementRules:
  baseValuePerHectare: 250.0
  youngFarmerBonusFactor: 0.25
  maxEntitlementsPerFarmer: 500
escalation:
  thresholdEuros: 100000.0
```

> **Σημαντικό:** Το YAML είναι OFF-CHAIN format. Parse με script → JSON → submit ως string argument στο transaction. Το chaincode δεν αγγίζει ποτέ YAML ή filesystem.

**Go Structs (`chaincode/models/policy.go` — shared και στα δύο chaincodes):**
```go
type EligibilityPolicy struct {
    Version          string                     `json:"version"`
    EffectiveDate    string                     `json:"effectiveDate"`
    ExpiryDate       string                     `json:"expiryDate"`
    Eligibility      EligibilityRules           `json:"eligibility"`
    YoungFarmerBonus YoungFarmerBonusConfig     `json:"youngFarmerBonus"`
    PenaltyRules     []PenaltyRule              `json:"penaltyRules"`
    PaymentSchemes   map[string]PaymentScheme   `json:"paymentSchemes"`
    EntitlementRules EntitlementRulesConfig     `json:"entitlementRules"`
    Escalation       EscalationConfig           `json:"escalation"`
    UpdatedBy        string                     `json:"updatedBy"`
    UpdatedAt        string                     `json:"updatedAt"`
    TxID             string                     `json:"txId"`
}

type EligibilityRules struct {
    MinHectares             float64  `json:"minHectares"`
    MaxHectares             float64  `json:"maxHectares"`
    MinAge                  int      `json:"minAge"`
    AllowedFarmerCategories []string `json:"allowedFarmerCategories"`
    ExclusionCriteria       []string `json:"exclusionCriteria"`
}

type PenaltyRule struct {
    MaxDiffPercent float64 `json:"maxDiffPercent"`
    PenaltyFactor  float64 `json:"penaltyFactor"` // -1 = αποκλεισμός
}

type YoungFarmerBonusConfig struct {
    BonusFactor float64 `json:"bonusFactor"`
    MaxHectares float64 `json:"maxHectares"`
}

type PaymentScheme struct {
    Name                string  `json:"name"`
    BaseValuePerHectare float64 `json:"baseValuePerHectare,omitempty"`
    MaxPaymentEuros     float64 `json:"maxPaymentEuros,omitempty"`
    BonusFactor         float64 `json:"bonusFactor,omitempty"`
    MaxHectares         float64 `json:"maxHectares,omitempty"`
}

type EntitlementRulesConfig struct {
    BaseValuePerHectare      float64 `json:"baseValuePerHectare"`
    YoungFarmerBonusFactor   float64 `json:"youngFarmerBonusFactor"`
    MaxEntitlementsPerFarmer int     `json:"maxEntitlementsPerFarmer"`
}

type EscalationConfig struct {
    ThresholdEuros float64 `json:"thresholdEuros"`
}
```

**Νέος Contract: PolicyContract (στο subsidy-chaincode):**

| Function | Endorser | Event |
|---|---|---|
| UpdateEligibilityPolicy(policyJSON, version) | AND(MinistryMSP, OpekepeMSP) | POLICY_UPDATED |
| GetActivePolicy() | — query only — | — |
| GetPolicyByVersion(version) | — query only — | — |
| ListPolicyVersions() | — query only — | — |

**State Keys (policy):**
```
POLICY::ACTIVE        → string του τρέχοντος version (π.χ. "CAP-2026-v1")
POLICY::{version}     → full policy JSON blob
```

**ACL/MSP Check μέσα στο UpdateEligibilityPolicy():**
```go
mspID, _ := ctx.GetClientIdentity().GetMSPID()
if mspID != "MinistryMSP" && mspID != "OpekepeMSP" {
    return fmt.Errorf("unauthorized: only Ministry or OPEKEPE can update policies")
}
```

**Policy Engine (`chaincode/subsidy-chaincode/engine/policy_engine.go`):**
```go
// LoadActivePolicy: διαβάζει από ledger — ΠΟΤΕ από filesystem
func LoadActivePolicy(ctx contractapi.TransactionContextInterface) (*models.EligibilityPolicy, error) {
    versionBytes, _ := ctx.GetStub().GetState("POLICY::ACTIVE")
    policyBytes, _ := ctx.GetStub().GetState("POLICY::" + string(versionBytes))
    var policy models.EligibilityPolicy
    json.Unmarshal(policyBytes, &policy)
    return &policy, nil
}

// ApplyPenalty: dynamic penalty βάσει penaltyRules από policy
func ApplyPenalty(policy *models.EligibilityPolicy, declaredHa, validatedHa float64) (penaltyFraction float64, excluded bool) {
    diff := math.Abs(declaredHa-validatedHa) / validatedHa
    for _, rule := range policy.PenaltyRules {
        if diff <= rule.MaxDiffPercent {
            if rule.PenaltyFactor == -1 { return 0, true }
            return diff * rule.PenaltyFactor, false
        }
    }
    return 0, true // fallback: exclusion
}

// IsEligibleFarmerCategory: ελέγχει αν category επιτρέπεται από policy
func IsEligibleFarmerCategory(policy *models.EligibilityPolicy, category string) bool {
    for _, allowed := range policy.Eligibility.AllowedFarmerCategories {
        if allowed == category { return true }
    }
    return false
}
```

**Γιατί είναι deterministic (όλοι οι peers συμφωνούν):**
Το chaincode καλεί `ctx.GetStub().GetState("POLICY::ACTIVE")` → ίδιο ledger state σε όλα τα endorsing peers → ίδιο αποτέλεσμα → deterministic ✓. Δεν υπάρχει εξωτερική κλήση, δεν υπάρχει filesystem read.

**Production-grade Directory Structure:**
```
policies/
  schemas/
    cap-policy.schema.json        ← JSON Schema για YAML validation
  cap-2023/
    eligibility.yaml              ← CAP 2023-2027 rules
  cap-2026/
    eligibility.yaml              ← CAP 2026 rules (τρέχον)
  scripts/
    validate-policy.sh            ← YAML → JSON Schema check (off-chain)
    upload-policy.sh              ← parse YAML → JSON → submit transaction

chaincode/
  subsidy-chaincode/
    contracts/
      policy_contract.go          ← UpdateEligibilityPolicy, GetActivePolicy
      eligibility_contract.go     ← χρησιμοποιεί LoadActivePolicy()
    engine/
      policy_engine.go            ← LoadActivePolicy, ApplyPenalty, IsEligibleFarmerCategory
      penalty_calculator.go       ← BES calculation logic

governance/
  policy-update-procedure.md      ← διαδικασία έγκρισης νέας ΚΑΠ policy
  approved-policies/
    CAP-2026-v1.json              ← immutable reference (signed Ministry + OPEKEPE)
```

---

## 5. FLOWS

### 5.1 Entitlement Flow (μία φορά ανά ΚΑΠ περίοδο)

```
[OFF] Αγρότης: ανεβάζει έγγραφα IPFS, συμπληρώνει φόρμα, wallet υπογράφει
[ON]  SubmitEntitlementRequest()        OPEKEPE endorses    status=SUBMITTED
      Event: ENTITLEMENT_REQUEST_SUBMITTED

ΠΑΡΑΛΛΗΛΑ:
[OFF] AADE backend ακούει event → query Mock Tax System
      (checkTaxCompliance, getFarmerCategory, verifyFarmerRegistry)
[ON]  RecordFarmerVerification()        AADE endorses
      PDC: tax details → entitlement-opekepe-aade-collection
      Event: FARMER_VERIFIED

[OFF] Regional backend ακούει event → query Mock LPIS
      (verifyParcel, getEligibleHectares, getLandCategory, checkOverlaps)
[ON]  RecordLandVerification()          Regional endorses
      PDC: coordinates → entitlement-opekepe-regional-collection
      Event: LAND_VERIFIED

[OFF] Ministry backend ακούει FARMER_VERIFIED + LAND_VERIFIED
      query Mock National Reserve (checkAvailability, getEntitlementValue, getBonusRate)
      allocatedCount = floor(eligibleHectares), bonus +25% για YOUNG farmers
[ON]  ApproveNationalAllocation()       Ministry endorses
      Event: NATIONAL_ALLOCATION_APPROVED

[OFF] OPEKEPE backend ακούει NATIONAL_ALLOCATION_APPROVED
[ON]  IssueEntitlements()              AND(OPEKEPE+Ministry) endorses
      Δημιουργεί N Entitlement objects + EntitlementSummary
      Event: ENTITLEMENTS_ISSUED

[OFF] mail service λαμβάνει event → ενημερώνει τον αγρότη
```

---

### 5.2 Subsidy Flow (κάθε χρόνο — ΕΑΕ)

```
[OFF] Αγρότης: ΕΑΕ φόρμα (αγροτεμάχια, καθεστώτα ΚΑΠ), wallet υπογράφει
[ON]  RegisterApplication()            OPEKEPE endorses    status=SUBMITTED
      ValidateCompleteness()           OPEKEPE endorses    status=UNDER_VALIDATION
      Events: APPLICATION_SUBMITTED, APPLICATION_COMPLETE

ΠΑΡΑΛΛΗΛΑ:
[OFF] AADE backend → Mock Tax System (φορολογική ενημερότητα)
[ON]  RecordTaxValidation()            AADE endorses
      PDC: tax details → opekepe-aade-collection
      Event: TAX_VALIDATED

[OFF] Regional backend → Mock LPIS (επαλήθευση αγροτεμαχίων)
[ON]  RecordLandValidation()           Regional endorses
      PDC: coordinates → opekepe-regional-collection
      Event: LAND_VALIDATED

[ON]  CollectAuthorityValidations()    OPEKEPE endorses
      Event: ALL_VALIDATIONS_COMPLETE

[ON]  AssessEligibility()              OPEKEPE endorses
      Cross-chaincode call → entitlement-chaincode:GetFarmerEntitlements()
      Event: ELIGIBILITY_ASSESSED

      CalculateEligibleAmount()        OPEKEPE endorses (KAP penalty logic)

[ON]  EvaluateApprovalPolicy()         ελέγχει escalation threshold
      FinalizeApprovalDecision()       OPEKEPE ή AND(OPEKEPE,Ministry) αν escalation
      Event: APPLICATION_APPROVED | APPLICATION_REJECTED

[ON]  IssuePaymentOrder()              OPEKEPE endorses
      PDC: IBAN → opekepe-bank-collection
      Event: PAYMENT_ORDER_ISSUED

[OFF] Bank backend → Mock Core Banking (executePayment)
[ON]  RecordPaymentExecution()         Bank endorses
      Event: PAYMENT_COMPLETED | PAYMENT_FAILED

[OFF] dApp λαμβάνει event → αγρότης βλέπει αποτέλεσμα + timeline
```

---

## 6. OFF-CHAIN COMPONENTS

### 6.1 Backends (Go binaries)

**OPEKEPE Backend** (`backends/opekepe/`):
- REST API Server: `/api/applications`, `/api/entitlements`, `/api/admin`
- Orchestration Service (event listener — συντονίζει ροή)
- Gateway Client → `peer0.opekepe`

**AADE Backend** (`backends/aade/`):
- Event Listener: `ENTITLEMENT_REQUEST_SUBMITTED`, `APPLICATION_SUBMITTED`
- Mock Tax System: `checkTaxCompliance`, `getFarmerCategory`, `verifyFarmerRegistry`, `checkInsuranceStatus`
- Gateway Client → `peer0.aade`

**Regional Backend** (`backends/regional/`):
- Event Listener: `ENTITLEMENT_REQUEST_SUBMITTED`, `APPLICATION_SUBMITTED`
- Mock LPIS System: `verifyParcel`, `getEligibleHectares`, `getLandCategory`, `checkOverlaps`
- Gateway Client → `peer0.regional`

**Ministry Backend** (`backends/ministry/`):
- Event Listener: `FARMER_VERIFIED+LAND_VERIFIED`, `ELIGIBILITY_ASSESSED` (αν escalation)
- Mock National Reserve: `checkAvailability`, `getEntitlementValue`, `getBonusRate`
- Gateway Client → `peer0.ministry`

**Bank Backend** (`backends/bank/`):
- Event Listener: `PAYMENT_ORDER_ISSUED`
- Mock Core Banking: `validateIBAN`, `executePayment`
- Gateway Client → `peer0.bank`

### 6.2 dApp (React — `dapp/`)

| Route | Portal | Description |
|---|---|---|
| `/farmer` | Farmer Portal | Υποβολή αίτησης, παρακολούθηση |
| `/admin` | OPEKEPE Admin | Διαχείριση αιτήσεων, escalations |
| `/observer` | EU Observer | Read-only audit interface |

**Chrome Extension (Wallet MV3):**
- IndexedDB: X.509 certificate + private key (ΠΟΤΕ δεν φεύγει από extension)
- Web Crypto API: signing proposals (ECDSA P-256)

### 6.3 IPFS Documents

**Entitlement Request:**
```
identity.pdf, maa_certificate.pdf, tax_declaration.pdf,
insurance_cert.pdf, title_deed_*.pdf, topographic_*.pdf,
degree.pdf (μόνο YOUNG farmers)
```

**Subsidy Application:**
```
supporting_docs.pdf (αν χρειάζεται)
```

---

## 7. WALLET & AUTH

### Enrollment (μία φορά)
```
1. OPEKEPE Admin καταχωρεί αγρότη στο Fabric CA → παράγεται enrollment secret
2. Αγρότης εισάγει secret στο dApp
3. Wallet Extension: Web Crypto API παράγει key pair (ECDSA P-256) τοπικά
   - Private key → μένει ΠΑΝΤΑ στο extension (IndexedDB), ΠΟΤΕ δεν φεύγει
   - Public key → στέλνεται στο OPEKEPE Fabric CA
4. OPEKEPE Fabric CA υπογράφει το public key → παράγει X.509 Certificate
5. Certificate αποθηκεύεται στο Wallet Extension (IndexedDB) μαζί με private key
```

### Login (κάθε φορά)
```
1. dApp ρωτά Wallet Extension → "υπάρχει αποθηκευμένο certificate;"
2. Extension επιστρέφει certificate (ΟΧΙ private key)
3. dApp → OPEKEPE Backend: επαληθεύει έγκυρο certificate από OPEKEPE CA
4. Αν έγκυρο → αγρότης logged in
```

### Αλλαγή συσκευής
```
Αγρότης εξάγει κρυπτογραφημένο keystore file από extension
→ εισαγωγή στη νέα συσκευή. Χωρίς αυτό → νέο enrollment.
```

### Υπογραφή Transaction
```
dApp δημιουργεί proposal
→ στέλνει στο Extension
→ Extension υπογράφει με private key (Web Crypto API)
→ επιστρέφει μόνο την υπογραφή
→ dApp προωθεί στο OPEKEPE Gateway Peer
```

---

## 8. ROADMAP

### PLAN 1 — Data Models `[ TODO ]`
**Στόχος:** Go structs για entitlement-chaincode και subsidy-chaincode  
**Φάκελοι:** `chaincode/entitlement-chaincode/models/`, `chaincode/subsidy-chaincode/models/`

Αρχεία entitlement (`chaincode/entitlement-chaincode/models/`):
- `entitlement_request.go` — EntitlementRequest struct
- `verifications.go` — FarmerVerification, LandVerification
- `allocation.go` — NationalAllocation
- `entitlement.go` — Entitlement, EntitlementSummary
- `events.go` — όλα τα event structs (entitlement)

Αρχεία subsidy (`chaincode/subsidy-chaincode/models/`):
- `application.go` — SubsidyApplication
- `farmer.go` — Farmer, FarmerCategory (PROFESSIONAL/YOUNG)
- `farm.go` — Parcel, FarmDeclaration
- `validation.go` — TaxValidation, LandValidation
- `eligibility.go` — EligibilityAssessment, PenaltyCalculation
- `approval.go` — ApprovalDecision
- `payment.go` — PaymentOrder, PaymentRecord
- `events.go` — όλα τα event structs (subsidy)

**Policy model (`chaincode/models/policy.go` — shared package):**
- `policy.go` — EligibilityPolicy, EligibilityRules, PenaltyRule, PaymentScheme,
                  YoungFarmerBonusConfig, EntitlementRulesConfig, EscalationConfig

Επίσης: `collections_config.json` για κάθε chaincode  
**Κανένας κώδικας logic** — μόνο struct definitions

---

### PLAN 2 — Chaincode Skeleton `[ TODO ]`
**Στόχος:** Stub implementations (επιστρέφουν nil/empty), compile-ready

```
chaincode/
  go.mod  ← module: github.com/opekepe/chaincode (να αλλαχθεί από subsidy-chaincode)
  models/
    policy.go              ← shared EligibilityPolicy structs (βλ. §4.3)
  entitlement-chaincode/
    main.go
    contracts/
      entitlement_request_contract.go
      entitlement_verification_contract.go
      entitlement_allocation_contract.go   ← θα χρησιμοποιεί LoadActivePolicy()
      entitlement_issuance_contract.go
      entitlement_transfer_contract.go
      entitlement_query_contract.go
  subsidy-chaincode/
    main.go
    contracts/
      application_contract.go
      validation_contract.go
      eligibility_contract.go              ← θα χρησιμοποιεί LoadActivePolicy()
      approval_contract.go
      payment_contract.go
      audit_contract.go
      policy_contract.go                   ← UpdateEligibilityPolicy, GetActivePolicy
    engine/
      policy_engine.go                     ← LoadActivePolicy, ApplyPenalty
      penalty_calculator.go                ← BES calculation
```

Κάθε contract implements `contractapi.Contract`  
Verify: `go build ./...` ✓

---

### PLAN 3 — Fabric Network Configuration `[ TODO ]`
**Στόχος:** Πλήρης network setup

```
network/
  configtx.yaml      ← 6 orgs, SmartBFT orderer, channel policies
  docker-compose.yaml ← 6 peers + CouchDB, 4 orderers, 6 CAs
  .env               ← ports, paths
  scripts/
    network.sh       ← up/down/createChannel/joinChannel/deployCC
    crypto-config.sh ← CA enrollment, MSP generation
```

Verify: `./network.sh up` → όλα τα containers running ✓

---

### PLAN 4 — Chaincode Implementation: Entitlement `[ TODO ]`
**Στόχος:** Πλήρης business logic για entitlement-chaincode

Σειρά υλοποίησης:
1. EntitlementRequestContract
2. EntitlementVerificationContract
3. EntitlementAllocationContract — χρησιμοποιεί `LoadActivePolicy()` για:
   - `entitlementRules.baseValuePerHectare`
   - `entitlementRules.youngFarmerBonusFactor` (+25% για YOUNG)
   - `entitlementRules.maxEntitlementsPerFarmer`
4. EntitlementIssuanceContract
5. EntitlementTransferContract
6. EntitlementQueryContract

**Σημείωση:** Το entitlement-chaincode δεν έχει PolicyContract (αυτό ανήκει στο subsidy-chaincode).
Χρησιμοποιεί cross-chaincode call → subsidy-chaincode:GetActivePolicy() ΄Η` διαβάζει `POLICY::ACTIVE` state key απευθείας (ίδιο channel).

Unit tests για κάθε contract  
Deploy: package → install → approve (5 orgs) → commit

---

### PLAN 5 — Chaincode Implementation: Subsidy `[ TODO ]`
**Στόχος:** Πλήρης business logic για subsidy-chaincode

Σειρά υλοποίησης:
1. ApplicationContract
2. ValidationContract
3. **PolicyContract** (ΠΡΩΤΑ — πριν το EligibilityContract)
   - `UpdateEligibilityPolicy(policyJSON, version)` → AND(MinistryMSP, OpekepeMSP)
   - `GetActivePolicy()`, `GetPolicyByVersion()`, `ListPolicyVersions()` → queries
   - Υπογραφή policy seed script με CAP-2026-v1 defaults
4. **policy_engine.go** — `LoadActivePolicy()`, `ApplyPenalty()`, `IsEligibleFarmerCategory()`
5. EligibilityContract (cross-chaincode call + **LoadActivePolicy()** αντί hardcoded logic)
6. ApprovalContract (escalation threshold **από policy**, όχι hardcoded)
7. PaymentContract
8. AuditContract

Unit tests για κάθε contract (συμπεριλαμβανομένων policy update scenarios)  
Deploy: package → install → approve → commit  
**Seed:** submit CAP-2026-v1.yaml → `upload-policy.sh` → on-chain πριν το Plan 8

---

### PLAN 6 — Backend Services `[ TODO ]`
**Στόχος:** 5 Go backends με event listeners + mock systems

Σειρά: OPEKEPE → AADE → Regional → Ministry → Bank

Κάθε backend:
- Event listener (fabric-gateway SDK)
- Mock external system
- Gateway client

**Note:** Καθάρισμα `backends/ministry/go.mod` (αφαίρεση gRPC deps)

**Mock test data — 3 αγρότες:**
1. PROFESSIONAL farmer → happy path BES
2. YOUNG farmer → bonus entitlements (+25%)
3. Rejection scenario → tax validation failure

---

### PLAN 7 — dApp + Wallet Extension `[ TODO ]`
**Στόχος:** React app + Chrome MV3 extension

Σειρά:
1. Wallet Extension (Chrome MV3, Web Crypto API, IndexedDB)
2. Enrollment & Login flow (ΠΡΙΝ το Farmer Portal)
3. Farmer Portal (`/farmer`) — υποβολή + status tracking
4. Admin Portal (`/admin`) — OPEKEPE admin
5. Observer Interface (`/observer`) — EU Observer

IPFS integration για document upload

---

### PLAN 8 — Integration & Testing `[ TODO ]`
**Στόχος:** E2E testing — σύνδεση dApp με real backend

Test scenarios:
1. Happy Path BES (PROFESSIONAL farmer)
2. Happy Path με penalty (15% διαφορά εκταρίων)
3. YOUNG farmer με bonus entitlements
4. Tax validation failure → rejection
5. Escalation (ποσό > threshold) → Ministry endorsement
6. Payment failure → reprocess
7. EU Observer audit query

---

### PLAN 9 — Demo Preparation `[ TODO ]`
**Στόχος:** Έτοιμο για παρουσίαση πτυχιακής

- Seed script: 3 test farmers με mock data
- Demo script: εκκίνηση network → backends → dApp → full flow
- Documentation: README.md, ARCHITECTURE.md

---

## 9. FILE STRUCTURE (Τρέχουσα Κατάσταση)

```
OPEKEPE-HLF/
├── memory.md                    ← αυτό το αρχείο
├── .gitignore
├── policies/                    ← κενό (δημιουργείται στο Plan 5)
│   ├── schemas/
│   │   └── cap-policy.schema.json
│   ├── cap-2026/
│   │   └── eligibility.yaml
│   └── scripts/
│       ├── validate-policy.sh
│       └── upload-policy.sh
├── governance/                  ← κενό (δημιουργείται στο Plan 9)
│   ├── policy-update-procedure.md
│   └── approved-policies/
│       └── CAP-2026-v1.json
├── backends/
│   ├── aade/
│   │   ├── go.mod               ← module: github.com/opekepe/backend-aade (κενό)
│   │   └── go.sum
│   ├── bank/
│   │   ├── go.mod               ← module: github.com/opekepe/backend-bank (κενό)
│   │   └── go.sum
│   ├── ministry/
│   │   ├── go.mod               ← έχει gRPC deps (πρέπει να καθαριστεί στο Plan 6)
│   │   └── go.sum
│   ├── opekepe/
│   │   ├── go.mod               ← module: github.com/opekepe/backend-opekepe (κενό)
│   │   └── go.sum
│   └── regional/
│       ├── go.mod               ← module: github.com/opekepe/backend-regional (κενό)
│       └── go.sum
├── chaincode/
│   ├── go.mod                   ← module: github.com/opekepe/subsidy-chaincode ⚠️ να αλλαχθεί
│   ├── go.sum
│   ├── contracts/               ← κενό (θα αφαιρεθεί — τα contracts πάνε στους υποφακέλους)
│   └── models/                  ← κενό (θα αφαιρεθεί — τα models πάνε στους υποφακέλους)
├── dapp/
│   ├── package.json
│   ├── vite.config.ts
│   ├── tsconfig.json
│   ├── index.html
│   └── src/
│       ├── App.tsx              ← vanilla Vite template (θα αντικατασταθεί)
│       ├── main.tsx
│       └── index.css
├── network/                     ← κενό
└── fabric-samples/              ← gitignored reference
```

---

## 10. KNOWN ISSUES

| # | Issue | Status | Plan |
|---|---|---|---|
| 1 | `chaincode/go.mod` module name είναι `github.com/opekepe/subsidy-chaincode` — πρέπει να γίνει `github.com/opekepe/chaincode` | OPEN | Plan 2 |
| 2 | `chaincode/contracts/` και `chaincode/models/` είναι κενοί flat φάκελοι — στη νέα δομή τα contracts/models πάνε μέσα στους υποφακέλους κάθε chaincode | OPEN | Plan 1 |
| 3 | `backends/ministry/go.mod` έχει gRPC/protobuf deps που δεν χρειάζονται | OPEN | Plan 6 |
| 4 | Κανένα chaincode dependency δεν έχει προστεθεί στο go.mod (`fabric-contract-api-go/v2`, `fabric-protos-go-apiv2`) | OPEN | Plan 2 |
| 5 | `dapp/index.html` title είναι "dapp" — πρέπει να αλλάξει | OPEN | Plan 7 |

---

## 11. DECISIONS LOG

| # | Απόφαση | Ημερομηνία | Λόγος |
|---|---|---|---|
| 1 | Chaincode structure: ένα Go module (`chaincode/go.mod`) με δύο υποφακέλους (`entitlement-chaincode/`, `subsidy-chaincode/`), κάθε ένας με δικό `main.go` | 2026-05-02 | Απλούστερο dependency management, ένα `go.sum` |
| 2 | SmartBFT ordering (f=1, quorum=3) με 4 orderers | — | Απαίτηση πτυχιακής για Byzantine fault tolerance |
| 3 | CouchDB ως state database | — | Rich queries για audit (QueryApplicationsByStatus κλπ) |
| 4 | EU Observer: committer-only, χωρίς CA, χωρίς gateway | — | Read-only audit, αποφυγή write δικαιωμάτων |
| 5 | Private keys ΠΟΤΕ δεν φεύγουν από Chrome Extension | — | Security requirement — Web Crypto API non-extractable keys |
| 6 | CAP eligibility rules υλοποιούνται ως dynamic policy engine (YAML off-chain → JSON on-chain) — όχι hardcoded logic | 2026-05-12 | Αποφυγή chaincode redeploy κάθε φορά που αλλάζει η ΚΑΠ. Policy update = transaction, όχι code change. |
| 7 | `UpdateEligibilityPolicy()` απαιτεί AND(MinistryMSP, OpekepeMSP) endorsement | 2026-05-12 | Dual control για κρίσιμες αλλαγές policy — κανένας οργανισμός μόνος του δεν μπορεί να αλλάξει τους κανόνες |
| 8 | Policy structs (`policy.go`) τοποθετούνται σε shared `chaincode/models/` — accessible και από τα δύο chaincodes | 2026-05-12 | Αποφυγή duplication — ίδιοι τύποι για entitlement + subsidy policy loading |

---

## 12. ΓΡΗΓΟΡΗ ΑΝΑΦΟΡΑ — ΕΠΟΜΕΝΟ ΒΗΜΑ

**Τρέχον Plan:** PLAN 1 — Data Models  
**Status:** TODO  
**Πρώτο βήμα:** Δημιουργία Go structs στα `chaincode/entitlement-chaincode/models/` και `chaincode/subsidy-chaincode/models/`

**Πριν ξεκινήσει το Plan 1:**
- Αλλαγή `chaincode/go.mod` module name σε `github.com/opekepe/chaincode`
- Προσθήκη `fabric-contract-api-go/v2 v2.0.0` dependency

---

*Τελευταία ενημέρωση: 2026-05-12*
