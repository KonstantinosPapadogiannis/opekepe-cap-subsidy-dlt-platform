# OPEKEPE-HLF — Master Reference

> Πτυχιακή εργασία: Κατανεμημένο σύστημα διαχείρισης αγροτικών επιδοτήσεων ΚΑΠ μέσω Hyperledger Fabric blockchain.
> Git branch: `nasty` | Project root: `~/Desktop/hua/OPEKEPE-HLF/`

---

## 0. REPO STRUCTURE (current — 2026-07-12 UNIFICATION)

```
backends/      Go REST/event services (6: opekepe,aade,regional,ministry,bank,euobserver) · module opekepe/backends
               + PER-ORG Dockerfile (backends/<org>/Dockerfile → image opekepe-hlf-backend-<org>)
chaincodes/    Go smart contracts (policy/entitlement/subsidy) · module OPEKEPE-HLF/chaincode
               + ONE parametric Dockerfile (ARG CC_BINARY → image opekepe-hlf-<name>-cc:1.0)
deploy/        SINGLE unified tree — dev AND prod are two MODES of the same files (see §17)
frontends/     all UIs: 6 org portals + farmer-portal + dapp + wallet-extension
               + PER-APP Dockerfile (frontends/<app>/Dockerfile → image opekepe-hlf-portal-<app>)
docs/          the 1–8 numbered guides (local-only, gitignored)
fabric-samples/ Fabric binaries (peer, orderer, configtxgen, osnadmin) — gitignored
```

**2026-07-12 unification:** `dev-deploy/` + `prod-deploy/` → **one `deploy/` tree**
(§17). Old shared `backends/Dockerfile` + `frontends/Dockerfile` retired in favour
of per-org / per-app Dockerfiles. Committed & pushed (`64ba9fb`), LIVE-verified.

**Renames done 2026-07-09 (historical):** `network/`→`dev-deploy/` · `deploy/`→`prod-deploy/` ·
`chaincode/`→`chaincodes/` · `frontend/`→`frontends/` · guides→`docs/`.
Backends module `github.com/opekepe/backends`→`opekepe/backends`.
⚠️ Path references further down that say `dev-deploy/` or `prod-deploy/` are HISTORICAL — the live tree is now `deploy/`.

---

## 1. PROJECT OVERVIEW

Αντικαθιστά την κεντρικοποιημένη διαχείριση του ΟΠΕΚΕΠΕ (Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων) με consortium-based distributed trust model. Πολλαπλοί κρατικοί φορείς (ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρεια, Υπουργείο, Τράπεζα, ΕΕ) συμμετέχουν στο endorsement και validation των επιδοτήσεων ΚΑΠ.

**Τρία ανεξάρτητα chaincodes στο ίδιο channel (`subsidychannel`):**
- **entitlement-chaincode** → τρέχει μία φορά ανά ΚΑΠ περίοδο (απόδοση δικαιωμάτων)
- **subsidy-chaincode** → τρέχει κάθε χρόνο (ΕΑΕ — Ενιαία Αίτηση Ενίσχυσης)
- **policy-chaincode** → διαχείριση κανόνων ΚΑΠ (ανεξάρτητο lifecycle — διοικητική ενέργεια)

---

## 2. TECH STACK 

| Τεχνολογία | Έκδοση |
|---|---|
| Hyperledger Fabric | v3.0.0 (SmartBFT — μόνο v3+ υποστηρίζει) |
| Fabric CA | v1.5.12 |
| Go | 1.21.13 |
| fabric-contract-api-go/v2 | v2.0.0 |
| fabric-gateway (SDK) | v1.4.0 |
| Node.js | v22 |
| React | 19 |
| Vite | 8 |
| TypeScript | ~6.0.2 |
| CouchDB | latest (state database, rich queries) |
| IPFS Kubo | v0.32.1 |
| Docker | 29.6.1 |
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
| OPEKEPE | peer0.opekepe | ca.opekepe | orderer0.opekepe | ✓ (για dApp) | Orchestrator, κύριος Endorser, **ΛΠΙΣ System Owner** |
| AADE | peer0.aade | ca.aade | orderer0.aade | ✓ (δικό backend) | Tax Validation Endorser |
| Regional | peer0.regional | ca.regional | orderer0.regional | ✓ (δικό backend) | Land Validation Endorser (Regional Land DB) |
| Ministry | peer0.ministry | ca.ministry | orderer0.ministry | ✓ (δικό backend) | Escalation + National Allocation Endorser |
| Bank | peer0.bank | ca.bank | — | ✓ (δικό backend) | Payment Endorser |
| EU Observer | peer0.euobserver | ca.eu | — | — | Committer ONLY (read-only audit) |

**Orderers:** 4 (OPEKEPE, AADE, Regional, Ministry) — SmartBFT consensus, f=1, quorum=3
**EU Observer:** χωρίς orderer, χωρίς gateway — μόνο committer

---

## 4. CHAINCODES

### 4.1 policy-chaincode

**Smart Contracts & Endorsement Policies:**

| Contract | Function | Endorser | Event |
|---|---|---|---|
| PolicyContract | CreatePolicy() | AND(OpekepeMSP, MinistryMSP) | POLICY_CREATED |
| PolicyContract | UpdatePolicy() | AND(OpekepeMSP, MinistryMSP) | POLICY_UPDATED |
| PolicyContract | GetActivePolicy() | — query only — | — |
| PolicyContract | GetPolicyByVersion() | — query only — | — |
| PolicyContract | ListPolicyVersions() | — query only — | — |
| PolicyContract | GetPolicyHistory() | — query only — | — |

**State Keys:**
```
POLICY::{version}   → EligibilityPolicy JSON (π.χ. POLICY::CAP-2026-v1)
POLICY::ACTIVE      → string με το version της ενεργής policy
```

**Σημείωση reads από άλλα chaincodes:**  
Τα entitlement-chaincode και subsidy-chaincode διαβάζουν policy απευθείας μέσω `ctx.GetStub().GetState("POLICY::ACTIVE")` — **χωρίς cross-chaincode call** — αφού μοιράζονται το ίδιο World State (ίδιο channel).

**Policy structs:** `EligibilityPolicy`, `PenaltyRule`, `PaymentScheme` κλπ. ορίζονται στο shared `chaincode/models/policy.go`.

---

**KAP Penalty Logic (CalculateEligibleAmount):**
```
≤3% διαφορά (declared vs validated ha)  → καμία ποινή
3-20% διαφορά                           → μείωση = διαφορά
20-50% διαφορά                          → ποινή 1× διαφορά
>50% διαφορά                            → αποκλεισμός

BES = min(declared, validated) × entitlementValue × (1 - penalty)
```

### 4.2 entitlement-chaincode

**Smart Contracts & Endorsement Policies:**

| Contract | Function | Endorser | Event |
|---|---|---|---|
| FarmerContract | RegisterFarmer() | OPEKEPE | FARMER_REGISTERED |
| FarmerContract | DeactivateFarmer() | OPEKEPE | — |
| FarmerContract | GetFarmer() | — query only — | — |
| FarmerContract | GetFarmerByFabricID() | — query only — | — |
| EntitlementRequestContract | SubmitEntitlementRequest() | OPEKEPE | ENTITLEMENT_REQUEST_SUBMITTED |
| EntitlementVerificationContract | RecordFarmerVerification() | AADE | FARMER_VERIFIED |
| EntitlementVerificationContract | RecordRegionalLandData() | Regional | REGIONAL_LAND_RECORDED |
| EntitlementVerificationContract | RecordLPISConfirmation() | OPEKEPE | LAND_VERIFIED |
| EntitlementAllocationContract | ApproveNationalAllocation() | Ministry | NATIONAL_ALLOCATION_APPROVED |
| EntitlementIssuanceContract | IssueEntitlements() | AND(OPEKEPE, Ministry) | ENTITLEMENTS_ISSUED |
| EntitlementQueryContract | GetFarmerEntitlements() | — query only — | — |
| EntitlementQueryContract | GetEntitlementHistory() | — query only — | — |

**Σημείωση:** `EntitlementTransferContract` αφαιρέθηκε από το codebase (git: "entitlement_transfer deleted").

**State Keys:**
```
ENT_REQ::{farmerId}::{kapPeriod}
ENT_VERIFY::{requestId}::FARMER
ENT_VERIFY::{requestId}::LAND_REGIONAL   ← Regional Land DB validation (ενδιάμεση εγγραφή Περιφέρειας)
ENT_VERIFY::{requestId}::LAND            ← τελικό combined (γράφεται από OPEKEPE μετά LPIS cross-check)
ENT_ALLOC::{requestId}
ENT::{farmerId}::{kapPeriod}::{index:04d}
ENT_SUMMARY::{farmerId}::{kapPeriod}
```

**Σημείωση:** Δεν υπάρχει `LAND_LPIS` key — το LPIS confirmation γράφει απευθείας στο τελικό `LAND` key.

**Private Data Collections (PDC):**
```
PDC (tax details)  → entitlement-opekepe-aade-collection
PDC (regional geo) → entitlement-opekepe-regional-collection
```

---

### 4.3 subsidy-chaincode

**Smart Contracts & Endorsement Policies:**

| Contract | Function | Endorser | Event |
|---|---|---|---|
| ApplicationContract | RegisterApplication() | OPEKEPE | APPLICATION_SUBMITTED |
| ApplicationContract | ValidateCompleteness() | OPEKEPE | APPLICATION_COMPLETE |
| ApplicationContract | CancelApplication() | OPEKEPE | APPLICATION_CANCELLED |
| ApplicationContract | GetApplicationStatus() | — query only — | — |
| ValidationContract | RecordTaxValidation() | AADE | TAX_VALIDATED |
| ValidationContract | RecordRegionalLandValidation() | Regional | REGIONAL_LAND_VALIDATED |
| ValidationContract | RecordLPISValidation() | OPEKEPE | LAND_VALIDATED |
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
VALIDATION::{applicationId}::LAND_REGIONAL   ← Regional Land DB validation
VALIDATION::{applicationId}::LAND_LPIS       ← OPEKEPE LPIS confirmation
VALIDATION::{applicationId}::LAND            ← τελικό combined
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


---

## 5. FLOWS


### 5.1 Policy Update Flow (διοικητική ενέργεια — ανεξάρτητο από farmer flows)

```
[OFF] Admin (OPEKEPE + Υπουργείο) ετοιμάζει νέους κανόνες ΚΑΠ (YAML/JSON off-chain)
[OFF] OPEKEPE backend κάνει parse → EligibilityPolicy JSON

[ON]  CreatePolicy() ή UpdatePolicy()     AND(OPEKEPE+Ministry) endorses
      Γράφεται POLICY::{version}          (π.χ. POLICY::CAP-2026-v1)
      Ενημερώνεται POLICY::ACTIVE         → νέο version string
      Event: POLICY_CREATED | POLICY_UPDATED

Σημείωση: τα entitlement + subsidy chaincodes διαβάζουν αυτόματα τη νέα policy
          στο επόμενο transaction (GetState("POLICY::ACTIVE") → GetState("POLICY::{version}"))
          Δεν χρειάζεται restart ή re-deploy των άλλων chaincodes.
```


### 5.2 Entitlement Flow (μία φορά ανά ΚΑΠ περίοδο)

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

[OFF] Regional backend ακούει event → query Regional Land DB
      (verifyParcel, getEligibleHectares, getLandCategory, checkOverlaps)
[ON]  RecordRegionalLandData()          Regional endorses
      PDC: regional coordinates → entitlement-opekepe-regional-collection
      Event: REGIONAL_LAND_RECORDED

[OFF] OPEKEPE backend ακούει REGIONAL_LAND_RECORDED → cross-check με Mock LPIS
      (verifyParcelLPIS, getOfficialHectares, detectOverlaps)
[ON]  RecordLPISConfirmation()          OPEKEPE endorses
      Γράφει τελικό ENT_VERIFY::{requestId}::LAND (combined)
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

### 5.3 Subsidy Flow (κάθε χρόνο — ΕΑΕ)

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

[OFF] Regional backend → Regional Land DB (επαλήθευση αγροτεμαχίων από περιφερειακά αρχεία)
[ON]  RecordRegionalLandValidation()   Regional endorses
      PDC: regional coordinates → opekepe-regional-collection
      Event: REGIONAL_LAND_VALIDATED

[OFF] OPEKEPE backend ακούει REGIONAL_LAND_VALIDATED → cross-check με Mock LPIS
      (verifyParcelLPIS, getOfficialHectares, detectOverlaps)
[ON]  RecordLPISValidation()           OPEKEPE endorses
      Γράφει τελικό VALIDATION::{applicationId}::LAND (combined)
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
«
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
- **Mock LPIS System**: `verifyParcelLPIS`, `getOfficialHectares`, `detectOverlaps`
  _(ακούει `REGIONAL_LAND_RECORDED` / `REGIONAL_LAND_VALIDATED` → cross-check → RecordLPISConfirmation/RecordLPISValidation)_
- Gateway Client → `peer0.opekepe`

**AADE Backend** (`backends/aade/`):
- Event Listener: `ENTITLEMENT_REQUEST_SUBMITTED`, `APPLICATION_SUBMITTED`
- Mock Tax System: `checkTaxCompliance`, `getFarmerCategory`, `verifyFarmerRegistry`, `checkInsuranceStatus`
- Gateway Client → `peer0.aade`

**Regional Backend** (`backends/regional/`):
- Event Listener: `ENTITLEMENT_REQUEST_SUBMITTED`, `APPLICATION_SUBMITTED`
- **Mock Regional Land DB**: `verifyParcel`, `getEligibleHectares`, `getLandCategory`, `checkOverlaps`
  _(περιφερειακά αρχεία γης — ανεξάρτητα από ΛΠΙΣ)_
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

| Route | Portal | Org | Description |
|---|---|---|---|
| `/` | Landing | — | Επιλογή portal/org — κεντρική πύλη εισόδου |
| `/farmer` | Farmer Portal | Αγρότης | Εγγραφή δικαιωμάτων, ΕΑΕ αίτηση, παρακολούθηση |
| `/admin` | OPEKEPE Admin | ΟΠΕΚΕΠΕ | Διαχείριση αιτήσεων, escalations, seed data |
| `/aade` | AADE Portal | ΑΑΔΕ | Φορολογικές επαληθεύσεις (entitlement + subsidy) |
| `/regional` | Regional Portal | Περιφέρεια | Επαληθεύσεις αγροτεμαχίων (Regional Land DB) |
| `/ministry` | Ministry Portal | Υπουργείο | Εθνική κατανομή δικαιωμάτων, escalations |
| `/bank` | Bank Portal | Τράπεζα | Εκτέλεση εντολών πληρωμής |
| `/observer` | EU Observer | ΕΕ | Read-only audit interface — διαφάνεια |

**Design System:**
- Κάθε portal έχει δικά του χρώματα, λογότυπο και branding
- ΟΠΕΚΕΠΕ: Πράσινο (#2E7D32) — αγροτικός χαρακτήρας
- ΑΑΔΕ: Σκούρο μπλε (#1565C0) — φορολογική αρχή
- Περιφέρεια: Teal (#00695C) — περιφερειακά αρχεία
- Υπουργείο: Βαθύ μωβ/μπλε (#4A148C) — κεντρική διοίκηση
- Τράπεζα: Navy (#0D47A1) — χρηματοπιστωτικό ίδρυμα
- EU Observer: EU μπλε (#003399) + χρυσό (#FFCC00)

**Chrome Extension (Wallet MV3) — `wallet-extension/`:**
- IndexedDB: X.509 certificate + private key (ΠΟΤΕ δεν φεύγει από extension)
- Web Crypto API: signing proposals (ECDSA P-256)
- Manifest V3: service worker background, popup UI
- Content script: επικοινωνία με dApp μέσω chrome.runtime.sendMessage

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

### 7β. STAFF AUTH — Keycloak OIDC (υπάλληλοι org portals) [2026-07-10]

**Δύο ΞΕΧΩΡΙΣΤΑ auth μοντέλα:** (α) αγρότης = wallet/self-custody cert (farmer-portal, πάνω).
(β) **υπάλληλοι των 6 org portals = Keycloak OIDC** (Model B: το Keycloak λέει ΠΟΙΟΣ
υπάλληλος· η υπογραφή στο ledger γίνεται από το ORG MSP στο backend, ΟΧΙ από τον χρήστη).

**Realm-per-org** (κάθε φορέας κυρίαρχος στους χρήστες του): 6 realms `opekepe/aade/
regional/ministry/bank/observer`. Dev = ΕΝΑ Keycloak container με τα 6 realms· prod =
ένα Keycloak ανά org (Φάση 4). Users = οι ίδιοι του παλιού `STAFF_BY_ORG` (admin/opekepe2026
κ.λπ.), roles `ADMIN/OFFICER/SUPERVISOR/AUDITOR`, OIDC client `<org>-portal` (public,
Auth Code + PKCE). Το euobserver backend → realm **observer** (map στον κώδικα).

**Ροή (Authorization Code + PKCE):** portal → redirect στο Keycloak → login εκεί (ο κωδικός
ΠΟΤΕ στο portal) → code → JWT (access+refresh) → portal κρατά token → κάθε κλήση `Bearer JWT`
→ backend επαληθεύει (JWKS του realm, iss/exp/sig) → 401/403 ή προχωράει (υπογράφει με MSP).

**STABLE ISSUER = `http://keycloak:8080/realms/<org>`** — ίδιο για browser ΚΑΙ backends
(αλλιώς η επαλήθευση αποτυγχάνει). Επιτυγχάνεται με:
- `KC_HOSTNAME=http://keycloak:8080` στο keycloak container
- host `/etc/hosts: 127.0.0.1 keycloak` (browser + LOCAL backends)
- DOCKER backends → alias `keycloak` στο **fabric-public** (πρόσθεσα fabric-public σε ΟΛΑ
  τα backend services· το keycloak κάθεται κι αυτό στο fabric-public, published :8080)

**Αρχεία:**
- `dev-deploy/compose/keycloak.yaml` — keycloak 26.0, `start-dev --import-realm`, fabric-public
- `dev-deploy/keycloak/realms/<org>-realm.json` — 6 realms (generator: scratchpad/gen_realms.py)
- Frontend (6 org portals, template-identical, οδηγούνται από `PORTAL_ORG`): νέο `src/api/keycloak.ts`
  (keycloak-js 26.2.4, init check-sso, PKCE, `sessionFromToken`), `main.tsx` (init πριν render),
  `Login.tsx` (κουμπί redirect όταν `KC_ENABLED=!MOCK_MODE`), `store/auth.ts` (+`clearSession`,
  logout→kcLogout), `client.ts` (interceptor: `updateToken`+`Bearer keycloak.token`).
  **MOCK_MODE=true → παλιό mock login (dev χωρίς Keycloak)· MOCK_MODE=false → OIDC.**
- Backend (`backends/`, go-oidc/v3 **v3.11.0** — v3.20 θέλει go1.25): `internal/httpapi/authn.go`
  (verifier ανά realm, JWKS, retry για boot, fail-closed· `Claims.HasRole`, `ClaimsFrom(r)`),
  `httpapi.go Serve` wrap-άρει το mux (auth παντού εκτός `/health`). Env: `KEYCLOAK_URL`
  (default keycloak:8080), `AUTH_ENABLED=false` για off. `run-backends.sh docker-build` +
  `run-frontends.sh` builds → **`--network=host`** (buildkit bridge δεν φτάνει registry/goproxy εδώ).

**Verified (dev):** 6 realms discovery 200· token με `realm_access.roles`/`org`/`msp`·
backend `/api/admin/overview`: χωρίς token→**401**, έγκυρο→**200**, garbage→**401**· portals
bundle περιέχει keycloak/realms. **Χρειάζεται host `/etc/hosts: 127.0.0.1 keycloak`** για το
browser login. Keycloak admin: http://keycloak:8080/admin (admin/admin).

---

## 8. ROADMAP

### PLAN 1 — Data Models `[ DONE ]`
**Στόχος:** Go structs για entitlement-chaincode και subsidy-chaincode  
**Φάκελοι:** `chaincode/entitlement-chaincode/models/`, `chaincode/subsidy-chaincode/models/`

Αρχεία entitlement:
- `entitlement_request.go` — EntitlementRequest struct
- `verifications.go` — FarmerVerification, LandVerification
- `allocation.go` — NationalAllocation
- `entitlement.go` — Entitlement, EntitlementSummary
- `events.go` — όλα τα event structs (entitlement)

**Σημείωση policy:** Δεν χρειάζονται νέα models για policy-chaincode — τα structs `EligibilityPolicy`, `PenaltyRule`, `PaymentScheme` κλπ. ήδη υπάρχουν στο shared `chaincode/models/policy.go` και είναι accessible και από τα 3 chaincodes.

Αρχεία subsidy:
- `application.go` — SubsidyApplication
- `farmer.go` — Farmer, FarmerCategory (PROFESSIONAL/YOUNG)
- `farm.go` — Parcel, FarmDeclaration
- `validation.go` — TaxValidation, LandValidation
- `eligibility.go` — EligibilityAssessment, PenaltyCalculation
- `approval.go` — ApprovalDecision
- `payment.go` — PaymentOrder, PaymentRecord
- `events.go` — όλα τα event structs (subsidy)

Επίσης: `collections_config.json` για κάθε chaincode  
**Κανένας κώδικας logic** — μόνο struct definitions

---

### PLAN 2 — Chaincode Skeleton `[ DONE ]`
**Στόχος:** Stub implementations (επιστρέφουν nil/empty), compile-ready

```
chaincode/
  go.mod  ← module: OPEKEPE-HLF/chaincode (single root module — ΟΧΙ github.com, repo is private)
  go.sum
  models/                  ← shared policy types (Decision #11 reinstated)
    policy.go              ← EligibilityPolicy, FarmerCategory, PenaltyRule κλπ.
    state_keys.go          ← POLICY::ACTIVE, events, payloads
  entitlement-chaincode/
    main.go
    contracts/
      entitlement_request_contract.go
      entitlement_verification_contract.go
      entitlement_allocation_contract.go
      entitlement_issuance_contract.go
      entitlement_transfer_contract.go
      entitlement_query_contract.go
  subsidy-chaincode/
    main.go
    contracts/
      application_contract.go
      validation_contract.go
      eligibility_contract.go
      approval_contract.go
      payment_contract.go
      audit_contract.go
  policy-chaincode/
    main.go
    contracts/
      policy_contract.go   ← CreatePolicy(), UpdatePolicy(), GetActivePolicy(), GetPolicyByVersion()
```

Κάθε contract implements `contractapi.Contract`  
Verify: `go build ./...` ✓ (2026-05-14)

---

### PLAN 3 — Fabric Network Configuration `[ DONE ]`
**Στόχος:** Πλήρης network setup — deploy **3 chaincodes** (entitlement, subsidy, policy)

```
network/
  configtx.yaml      ✓ 6 orgs, SmartBFT (f=1, quorum=3), SubsidyChannel profile
  docker-compose.yaml ✓ 6 peers+CouchDB, 4 orderers, 6 CAs
  .env               ✓ ports για όλα τα components
  scripts/
    network.sh       ✓ up/down/status/createChannel/deployCC
    crypto-config.sh ✓ CA enrollment για όλα τα orgs, MSP generation
```

**Σημαντικές επιλογές:**
- Orderers: `ORDERER_GENERAL_BOOTSTRAPMETHOD=none` + `ORDERER_CHANNELPARTICIPATION_ENABLED=true` (Fabric 3.0 — channel μέσω osnadmin)
- Channel capabilities: `V3_0` (SmartBFT), Orderer: `V2_0`, Application: `V2_5`
- Chaincode endorsement policies: entitlement/subsidy=OR(4/5 orgs), policy=AND(OPEKEPE,Ministry)
- Private Data Collections περνάνε ως `--collections-config` στο approve/commit

Verify: `./scripts/network.sh up` → όλα τα containers running ✓ (απαιτεί Fabric binaries v3.0.0)

---

### PLAN 4 — Chaincode Implementation: Entitlement `[ DONE ]`
**Στόχος:** Πλήρης business logic για entitlement-chaincode

Υλοποιήθηκαν (6 contracts, όλα πλήρη):
1. FarmerContract ✓ — RegisterFarmer, DeactivateFarmer, GetFarmer, GetFarmerByFabricID
2. EntitlementRequestContract ✓ — SubmitEntitlementRequest
3. EntitlementVerificationContract ✓ — RecordFarmerVerification, RecordRegionalLandData, RecordLPISConfirmation
4. EntitlementAllocationContract ✓ — ApproveNationalAllocation (policy-driven calculation)
5. EntitlementIssuanceContract ✓ — IssueEntitlements (N entitlement objects + summary)
6. EntitlementQueryContract ✓ — GetFarmerEntitlements, GetEntitlementHistory

**Σημείωση:** EntitlementTransferContract αφαιρέθηκε — δεν εφαρμόζεται στο τρέχον scope.

Unit tests: TODO  
Deploy: package → install → approve (5 orgs) → commit

---

### PLAN 4.5 — Chaincode Implementation: Policy `[ DONE ]`
**Στόχος:** Πλήρης business logic για policy-chaincode

Υλοποιήθηκαν (6 functions — `policy_contract.go`, 331 γραμμές):
1. `PolicyContract.CreatePolicy()` ✓ — γράφει POLICY::{version} + θέτει POLICY::ACTIVE + validation
2. `PolicyContract.UpdatePolicy()` ✓ — νέα version + ενημέρωση ACTIVE pointer
3. `PolicyContract.GetActivePolicy()` ✓ — query: reads ACTIVE → returns full policy JSON
4. `PolicyContract.GetPolicyByVersion()` ✓ — query: reads συγκεκριμένη version
5. `PolicyContract.ListPolicyVersions()` ✓ — range scan όλων των versions, φιλτράρει ACTIVE pointer
6. `PolicyContract.GetPolicyHistory()` ✓ — GetHistoryForKey για audit trail

Endorsement: AND(OpekepeMSP, MinistryMSP) για writes | query-only για reads  
Unit tests: TODO

---

### PLAN 5 — Chaincode Implementation: Subsidy `[ DONE ]`
**Στόχος:** Πλήρης business logic για subsidy-chaincode

Υλοποιήθηκαν (6 contracts + helpers.go):
1. ApplicationContract ✓ — RegisterApplication, ValidateCompleteness, CancelApplication, GetApplicationStatus
2. ValidationContract ✓ — RecordTaxValidation (PDC transient), RecordRegionalLandValidation, RecordLPISValidation, CollectAuthorityValidations
3. EligibilityContract ✓ — AssessEligibility (cross-chaincode calls, KAP penalty, Young bonus), CalculateEligibleAmount
4. ApprovalContract ✓ — EvaluateApprovalPolicy (query), FinalizeApprovalDecision (escalation-aware)
5. PaymentContract ✓ — IssuePaymentOrder (IBAN από transient/PDC), RecordPaymentExecution
6. AuditContract ✓ — GetApplicationHistory, GetValidationAuditTrail, QueryApplicationsByStatus/ByFarmer/ByScheme (CouchDB)
7. helpers.go ✓ — getApplication, updateAppStatus, getActivePolicy (cross-chaincode), getEntitlementSummary (cross-chaincode), applyPenaltyRules, richQuery

**Σημειώσεις υλοποίησης:**
- `VALIDATION::{id}::LAND_REGIONAL` ← Regional ενδιάμεση εγγραφή
- `VALIDATION::{id}::LAND` ← OPEKEPE τελικό (μετά LPIS cross-check)
- Policy + Entitlements: cross-chaincode InvokeChaincode (ΟΧΙ GetState — κάθε chaincode έχει δικό namespace)
- Ευαίσθητα στοιχεία (ΑΦΜ, συντεταγμένες, IBAN) → transient map → PDC
- `EvaluateApprovalPolicy`: query-only (δεν γράφει state)
- Young Farmer Bonus: netAmount × policy.YoungFarmerBonus.BonusFactor

Unit tests: TODO  
Οδηγός εκτέλεσης: `SUBSIDY_CHAINCODE_GUIDE.md`

---

### PLAN 6 — Backend Services `[ DONE ✓ ]`
**Στόχος:** 5 Go backends με event listeners + mock systems  
**Ολοκληρώθηκε:** 2026-06-26

- 3.000+ γραμμές Go, compiled binaries στο `backends/bin/`
- Event listeners (fabric-gateway SDK)
- Mock external systems (Tax, Regional Land DB, LPIS, National Reserve, Core Banking)
- Gateway clients (ένας ανά org)
- Επαληθεύτηκε live: `curl http://localhost:8090/health` → OK

**Mock test data — 3 αγρότες (για Plan 9 seed script):**
1. PROFESSIONAL farmer → happy path BES
2. YOUNG farmer → bonus entitlements (+25%)
3. Rejection scenario → tax validation failure

---

### PLAN 7 — dApp + Wallet Extension `[ IN PROGRESS ]`
**Στόχος:** React app (7 org portals) + Chrome MV3 wallet extension

**Portals (7 + landing):**
1. `/` — Landing page (org selector με logos + χρώματα)
2. `/farmer` — Farmer Portal (enrollment, entitlement request, ΕΑΕ form, timeline)
3. `/admin` — OPEKEPE Admin Portal (overview, escalations, seed)
4. `/aade` — ΑΑΔΕ Portal (pending tax validations, approve/reject)
5. `/regional` — Περιφέρεια Portal (land validation requests)
6. `/ministry` — Υπουργείο Portal (national allocation, escalations)
7. `/bank` — Τράπεζα Portal (payment orders, execution status)
8. `/observer` — EU Observer (read-only audit, blockchain history)

**Wallet Extension (`wallet-extension/`):**
- manifest.json (MV3)
- background.js (service worker — key operations)
- popup.html/js (enrollment UI, cert display)
- content.js (bridge: dApp ↔ extension via chrome.runtime)
- src/crypto.js (Web Crypto API — key generation, signing)
- src/storage.js (IndexedDB — cert + key storage)

**Design:** Tailwind CSS v4, lucide-react icons, SVG logos per org, CSS variables per portal

**Status:** 2026-06-07 — 6 ξεχωριστά intranet portals ✓ (+ farmer-portal)

**ΑΠΟΦΑΣΗ: Ξεχωριστά apps ανά οργανισμό (ΟΧΙ ενιαίο dapp).**
Κάθε οργανισμός = δικό του Vite app, δικό του port, intranet login.

| Portal | Φάκελος | Port | Auth |
|---|---|---|---|
| ΟΠΕΚΕΠΕ | `opekepe-portal/` | 5175 | intranet (admin/opekepe2026) |
| ΑΑΔΕ | `aade-portal/` | 5176 | intranet (admin/aade2026) |
| Περιφέρεια | `regional-portal/` | 5177 | intranet (admin/regional2026) |
| Υπουργείο | `ministry-portal/` | 5178 | intranet (admin/ministry2026) |
| Τράπεζα | `bank-portal/` | 5179 | intranet (admin/bank2026) |
| EU Observer | `observer-portal/` | 5180 | intranet read-only (admin/observer2026) |
| Αγρότης | `farmer-portal/` | 5174 | wallet (self-custody) |

**Auth = Μοντέλο Β (Managed/Gateway Identity):** υπάλληλος → intranet login (user/pass)·
το backend υπογράφει server-side με το `OrgMSP`. ΟΧΙ per-user certs. (Decision #8 συμβατό.)

**Template pattern:** `opekepe-portal/` είναι το πρότυπο. Κοινός κώδικας σε όλα
(theme/components/api/store). Μοναδικό diff ανά portal: `src/portal.ts` (1 γραμμή `PORTAL_ORG`),
package.json (port), index.html (title), App.tsx (routes), `pages/<org>/`.
Υπάλληλοι ορίζονται στο `src/api/auth.ts` → `STAFF_BY_ORG`.
MOCK_MODE default ON (VITE_MOCK_MODE=false για πραγματικό backend).
Όλα build-verified (tsc καθαρό) + HTTP 200. Οδηγός: `8. PORTALS_GUIDE.md`.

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
├── backends/                    ← 5 κενά skeletons (μόνο go.mod/go.sum)
│   ├── aade/go.mod              ← module: github.com/opekepe/backend-aade
│   ├── bank/go.mod              ← module: github.com/opekepe/backend-bank
│   ├── ministry/go.mod          ← έχει gRPC deps (καθαρίζεται στο Plan 6)
│   ├── opekepe/go.mod           ← module: github.com/opekepe/backend-opekepe
│   └── regional/go.mod          ← module: github.com/opekepe/backend-regional
├── chaincode/
│   ├── go.mod                   ← module: OPEKEPE-HLF/chaincode (single root module)
│   ├── go.sum
│   ├── models/                  ← shared types — accessible από όλα τα chaincodes
│   │   ├── policy.go            ← EligibilityPolicy, PenaltyRule, PaymentScheme, FarmerCategory κλπ.
│   │   ├── state_keys.go        ← POLICY::ACTIVE, event names, payloads
│   │   └── farmer.go            ← Farmer struct (shared)
│   ├── policy-chaincode/        ← PLAN 4.5 ✓ DONE
│   │   ├── main.go
│   │   └── contracts/
│   │       └── policy_contract.go  ← 6 functions πλήρως υλοποιημένες (331 γραμμές)
│   ├── entitlement-chaincode/   ← PLAN 4 ✓ DONE
│   │   ├── main.go
│   │   ├── contracts/
│   │   │   ├── farmer_contract.go              ← RegisterFarmer, DeactivateFarmer, GetFarmer, GetFarmerByFabricID
│   │   │   ├── entitlement_request_contract.go ← SubmitEntitlementRequest
│   │   │   ├── entitlement_verification_contract.go ← RecordFarmerVerification, RecordRegionalLandData, RecordLPISConfirmation
│   │   │   ├── entitlement_allocation_contract.go   ← ApproveNationalAllocation
│   │   │   ├── entitlement_issuance_contract.go     ← IssueEntitlements
│   │   │   ├── entitlement_query_contract.go        ← GetFarmerEntitlements, GetEntitlementHistory
│   │   │   └── helpers.go
│   │   └── models/
│   │       ├── state_keys.go        ← ENT_REQ, ENT_VERIFY, ENT_ALLOC, ENT, ENT_SUMMARY prefixes
│   │       ├── status_types.go      ← RequestStatus, EntitlementStatus enums
│   │       ├── farmer_category.go   ← FarmerCategoryLocal (PROFESSIONAL/YOUNG)
│   │       ├── entitlement_request.go ← EntitlementRequest struct
│   │       ├── verifications.go     ← FarmerVerification, LandVerification
│   │       ├── allocation.go        ← NationalAllocation
│   │       ├── entitlement.go       ← Entitlement, EntitlementSummary
│   │       └── events.go            ← όλα τα event payload structs
│   └── subsidy-chaincode/       ← PLAN 5 ✓ DONE
│       ├── main.go
│       ├── contracts/
│       │   ├── helpers.go                ← getApplication, getActivePolicy (cross-chaincode), applyPenaltyRules, richQuery
│       │   ├── application_contract.go   ← RegisterApplication, ValidateCompleteness, CancelApplication, GetApplicationStatus
│       │   ├── validation_contract.go    ← RecordTaxValidation, RecordRegionalLandValidation, RecordLPISValidation, CollectAuthorityValidations
│       │   ├── eligibility_contract.go   ← AssessEligibility (cross-chaincode calls + KAP penalty), CalculateEligibleAmount
│       │   ├── approval_contract.go      ← EvaluateApprovalPolicy, FinalizeApprovalDecision (escalation-aware)
│       │   ├── payment_contract.go       ← IssuePaymentOrder (transient IBAN→PDC), RecordPaymentExecution
│       │   └── audit_contract.go         ← GetApplicationHistory, GetValidationAuditTrail, QueryApplicationsByStatus/ByFarmer/ByScheme
│       └── models/
│           ├── state_keys.go             ← APPLICATION, VALIDATION, ELIGIBILITY, DECISION, PAYMENT_ORDER, PAYMENT_RECORD, LAND_REGIONAL suffix
│           ├── status_types.go           ← ApplicationStatus, PaymentStatus, VerificationStatus enums
│           ├── farmer.go, farm.go
│           ├── application.go, validation.go
│           ├── eligibility.go, approval.go, payment.go
│           └── events.go
├── dapp/
│   ├── package.json
│   ├── vite.config.ts, tsconfig.json, index.html
│   └── src/
│       ├── App.tsx              ← vanilla Vite template (θα αντικατασταθεί στο Plan 7)
│       ├── main.tsx
│       └── index.css
├── network/
│   ├── configtx.yaml            ← ✓ 6 orgs, SmartBFT, SubsidyChannel
│   ├── compose/                 ← ✓ PER-ORG compose (αντικατέστησε το μονολιθικό docker-compose.yaml)
│   │   ├── opekepe.yaml         ← ca+couch+peer+orderer+3×CCaaS+backend
│   │   ├── aade.yaml  regional.yaml  ministry.yaml   ← ίδιο shape (orderer orgs)
│   │   ├── bank.yaml            ← χωρίς orderer
│   │   └── euobserver.yaml      ← μόνο ca+couch+peer (committer-only)
│   ├── .env                     ← ✓ ports (org-offset), Fabric/CA versions, chaincode IDs
│   ├── organizations/           ← ✓ MSP + TLS certs για όλες τις orgs (gitignored)
│   ├── policies/
│   │   └── cap-2026-v1.json     ← sample CAP 2026 policy (seed data)
│   └── scripts/
│       ├── network.sh           ← ✓ up [<org>] / down [<org>|--clean] / crypto / createChannel / deployCC
│       └── lib/                 ← ✓ utils, crypto, channel, chaincode, farmer, observability (per-org dc_org)
└── fabric-samples/              ← gitignored reference
```

---

## 10. KNOWN ISSUES

| # | Issue | Status | Plan |
|---|---|---|---|
| 1 | `chaincode/go.mod` module name ήταν λάθος — διορθώθηκε σε `OPEKEPE-HLF/chaincode` (single root module) | **CLOSED** | Plan 2 ✓ |
| 2 | `chaincode/contracts/` και `chaincode/models/` ήταν κενοί flat φάκελοι — `chaincode/models/` τώρα έχει shared policy types | **CLOSED** | Plan 2 ✓ |
| 3 | `backends/ministry/go.mod` έχει gRPC/protobuf deps που δεν χρειάζονται | OPEN | Plan 6 |
| 4 | Κανένα chaincode dependency δεν έχει προστεθεί στο go.mod (`fabric-contract-api-go/v2`, `fabric-protos-go-apiv2`) | **CLOSED** | Plan 2 ✓ (υπάρχει στο go.mod) |
| 5 | `dapp/index.html` title είναι "dapp" — πρέπει να αλλάξει | OPEN | Plan 7 |

---

## 11. DECISIONS LOG

| # | Απόφαση | Ημερομηνία | Λόγος |
|---|---|---|---|
| 1 | Chaincode structure: ένα Go module (`chaincode/go.mod`) με δύο υποφακέλους (`entitlement-chaincode/`, `subsidy-chaincode/`), κάθε ένας με δικό `main.go` | 2026-05-02 | Απλούστερο dependency management, ένα `go.sum` |
| 2 | SmartBFT ordering (f=1, quorum=3) με 4 orderers | — | Απαίτηση πτυχιακής για Byzantine fault tolerance |
| 3 | CouchDB ως state database | — | Rich queries για audit (QueryApplicationsByStatus κλπ) |
| 4 | EU Observer: committer-only, **έχει** `ca.eu` (node/admin certs μόνο) αλλά **χωρίς** client enrollment και χωρίς orderer | 2026-05-12 | Ο peer χρειάζεται X.509 cert για να συμμετέχει στο channel, οπότε CA απαιτείται. Αλλά δεν εκδίδει certs για χρήστες/clients — μόνο για peer0 + admin |
| 5 | Private keys ΠΟΤΕ δεν φεύγουν από Chrome Extension | — | Security requirement — Web Crypto API non-extractable keys |
| 6 | MSP IDs: `OpekepeMSP`, `AAADEMSP`, `RegionalMSP`, `MinistryMSP`, `BankMSP`, `EUObserverMSP` | 2026-05-12 | Ονοματολογία για configtx.yaml — χρησιμοποιούνται στα endorsement policies του chaincode |
| 7 | Μόνο OPEKEPE CA κάνει enrollment clients (αγρότες + dApp gateway). Τα υπόλοιπα CAs εκδίδουν μόνο node + admin + backend service certs | 2026-05-12 | Αγρότες authenticate μόνο μέσω OPEKEPE — single point of identity για end users |
| 8 | Κάθε backend service (aade, regional, ministry, bank) κάνει enroll ως client στο δικό του CA και υπογράφει transactions με αυτή την ταυτότητα | 2026-05-12 | Isolation: AADE backend δεν μπορεί να υπογράψει transaction που απαιτεί `RegionalMSP` κ.ο.κ. |
| 9 | Το ΛΠΙΣ ανήκει αποκλειστικά στον ΟΠΕΚΕΠΕ — η Περιφέρεια χρησιμοποιεί δική της Regional Land DB (ανεξάρτητα αρχεία) | 2026-05-12 | Αντικατοπτρίζει την πραγματικότητα: ΛΠΙΣ = εθνικό σύστημα ΟΠΕΚΕΠΕ, όχι περιφερειακό |
| 10 | Land validation δύο βημάτων: `RecordRegionalLandData()` (Regional endorses → Regional Land DB) → `RecordLPISConfirmation()` (OPEKEPE endorses → ΛΠΙΣ) | 2026-05-12 | Κάθε org endorse μόνο αυτό που ξέρει. Dual-source validation: regional records + national ΛΠΙΣ. Αποφυγή single-point-of-trust για γη. |
| 11 | Policy structs (`EligibilityPolicy`, `FarmerCategory` κλπ.) στο shared `chaincode/models/policy.go` — accessible από όλα τα chaincodes | 2026-05-14 | **REINSTATED** — Ακυρώθηκε Decision #13. Κάθε chaincode κάνει `import "OPEKEPE-HLF/chaincode/models"`. |
| 12 | Ξεχωριστό policy-chaincode για διαχείριση κανόνων ΚΑΠ, αντί να ενσωματωθεί σε entitlement ή subsidy | 2026-05-13 | Ανεξάρτητο lifecycle (διοικητική ενέργεια, όχι farmer flow), καθαρός διαχωρισμός ευθυνών, δικό του endorsement policy AND(OpekepeMSP,MinistryMSP), δυνατότητα upgrade χωρίς να πειραχτούν τα άλλα chaincodes. Reads από entitlement/subsidy γίνονται απευθείας μέσω `GetState()` χωρίς cross-chaincode call (ίδιο channel/World State). |
| 13 | ~~Policy structs στο `policy-chaincode/models/`~~ — **ΑΚΥΡΩΘΗΚΕ** | 2026-05-14 | Επιστροφή στο Decision #11. Λόγος ακύρωσης: το repo είναι private, οπότε το module name είναι `OPEKEPE-HLF/chaincode` (local path). Με single root module, το shared `chaincode/models/` είναι η καθαρότερη λύση. |
| 14 | Go module name: `OPEKEPE-HLF/chaincode` (local path, ΟΧΙ `github.com/...`) | 2026-05-14 | Το GitHub repo είναι private — δεν θέλουμε imports που αναφέρονται σε private GitHub URL. Το `OPEKEPE-HLF/chaincode` είναι local vanity path, λειτουργεί με single root `chaincode/go.mod`. |
| 15 | `/network` dev deploy = **per-org compose projects** (`network/compose/<org>.yaml`), ΟΧΙ ένα μονολιθικό compose. Κάθε org σηκώνεται ξεχωριστά (`network.sh up <org>`), shared `fabric-public` external net για inter-org. | 2026-07-08 | Ο dev να προσομοιώνει το production multi-machine deploy (κάθε org = δικό του «μηχάνημα»/project/network). Το μονολιθικό `docker-compose.yaml` διαγράφηκε. Επαληθεύτηκε live: 6 projects, channel, 3 CCs committed, peers h=18. |
| 16 | **ΕΝΟΠΟΙΗΣΗ `dev-deploy/` + `prod-deploy/` σε ΕΝΑ `deploy/` tree** (§17). dev/prod = δύο **modes** των ΙΔΙΩΝ αρχείων (mode-aware `lib/` + drivers), ΟΧΙ δύο αντίγραφα. Frontends/Backends: **ένα Dockerfile ανά org/app** (δεν έχουν όλοι την ίδια συνταγή). Chaincodes: **ένα parametric** Dockerfile (`ARG CC_BINARY`). Compose: **3 αρχεία ανά org** (network/backend/frontend) + dev/prod overlays. | 2026-07-12 | Μία πηγή αλήθειας αντί για δύο trees που αποκλίνουν. Ο μόνος διαχωρισμός dev↔prod είναι το endpoint (`localhost:<host-port>` vs `<fqdn>:<role-port>`). Επαληθεύτηκε **live end-to-end** (6 peers consensus, 3 CCs, 6 backends, 8 portals, authenticated seed). Commit `64ba9fb`, pushed. Τα παλιά trees διαγράφηκαν. |

---

## 13. MSP & CA ΑΝΑΛΥΣΗ

### Τι παράγει κάθε CA (Plan 3 — crypto-config.sh)

| Org | MSP ID | CA | Εκδίδει certs για | Orderer |
|---|---|---|---|---|
| OPEKEPE | `OpekepeMSP` | `ca.opekepe` | peer0, orderer0, Admin, **αγρότες (enrollment)**, gateway client | ✓ |
| AADE | `AAADEMSP` | `ca.aade` | peer0, orderer0, Admin, backend service identity | ✓ |
| Regional | `RegionalMSP` | `ca.regional` | peer0, orderer0, Admin, backend service identity | ✓ |
| Ministry | `MinistryMSP` | `ca.ministry` | peer0, orderer0, Admin, backend service identity | ✓ |
| Bank | `BankMSP` | `ca.bank` | peer0, Admin, backend service identity | ✗ |
| EU Observer | `EUObserverMSP` | `ca.eu` | peer0, Admin ΜΟΝΟ (χωρίς client enrollment) | ✗ |

### MSP Folder Structure (παράγεται από crypto-config.sh)

```
organizations/
  opekepeMSP/
    ca/               ← CA root cert + private key (Fabric CA server process)
    msp/
      admincerts/
      cacerts/        ← root CA cert (public — μπαίνει στο configtx.yaml)
      tlscacerts/     ← TLS CA cert
    peers/
      peer0.opekepe/
        msp/          ← local MSP (signcert + keystore)
        tls/
    orderers/
      orderer0.opekepe/
        msp/
        tls/
    users/
      Admin@opekepe/msp/
      # enrolled farmers → runtime (δεν είναι static στο crypto-config)
  # bankMSP/ και euObserverMSP/ → χωρίς orderers/ υποφάκελο
```

### Endorsement Policies ↔ MSP IDs (για configtx.yaml)

| Policy | Expression |
|---|---|
| `IssueEntitlements()` | `AND('OpekepeMSP.peer', 'MinistryMSP.peer')` |
| `UpdateEligibilityPolicy()` | `AND('MinistryMSP.peer', 'OpekepeMSP.peer')` |
| `RecordPaymentExecution()` | `'BankMSP.peer'` |
| `FinalizeApprovalDecision()` escalation | `AND('OpekepeMSP.peer', 'MinistryMSP.peer')` |
| Channel read (query) | όλοι incl. `EUObserverMSP` |

### Αγρότης Enrollment Flow (OPEKEPE CA μόνο)

```
1. OPEKEPE Admin → Fabric CA register → enrollment secret
2. Αγρότης → dApp → Chrome Extension
3. Extension: Web Crypto API → ECDSA P-256 key pair (non-extractable)
4. Extension → OPEKEPE Backend → ca.opekepe: enroll(enrollmentID, secret, pubKey)
5. ca.opekepe → X.509 cert (signed by OpekepeMSP root)
6. cert αποθηκεύεται στο Extension (IndexedDB)
7. Μέσα στο cert: OU=client, MSP=OpekepeMSP → chaincode βλέπει OpekepeMSP identity
```

### Σημαντικές Παρατηρήσεις για Plan 3

- 4 Fabric CA servers (OPEKEPE, AADE, Regional, Ministry) — Bank + EU Observer μπορούν να χρησιμοποιήσουν standalone CA (openssl ή Fabric CA χωρίς enrollment endpoint)
- Κάθε CA χρειάζεται **TLS CA** εκτός από signing CA (ή intermediate CA setup)
- Backend services κάνουν enroll **μία φορά** κατά το `network.sh up` → αποθηκεύουν cert τοπικά
- `configtx.yaml` references `MSPDir:` για κάθε org (το `msp/` subfolder που περιέχει cacerts)

---

## 12. ΓΡΗΓΟΡΗ ΑΝΑΦΟΡΑ — ΤΡΕΧΟΥΣΑ ΚΑΤΑΣΤΑΣΗ (2026-07-08)

**Ολοκληρωμένα:** Plan 1 ✓ | Plan 2 ✓ | Plan 3 ✓ | Plan 4 ✓ | Plan 4.5 ✓ | Plan 5 ✓ | Plan 6 ✓ | Plan 7 ✓ | Plan 10 ✓ | **Crypto ✓** | **/network per-org refactor ✓** | **Local network UP ✓** | **backends/run-backends.sh ✓** | **deploy/ restructure ✓**  
**Εκκρεμή:** Plan 8 (E2E flow με real backend) | Plan 9 (Demo) | Wallet polish

**/network PER-ORG REFACTOR + LIVE BRING-UP (2026-07-08):**
- Το μονολιθικό `network/docker-compose.yaml` (σήκωνε όλα μαζί) **διαγράφηκε**. Αντικαταστάθηκε από **6 ξεχωριστά per-org compose projects** στο `network/compose/<org>.yaml` — κάθε org = δικό του `docker compose -p <org>` project (προσομοιώνει ξεχωριστό μηχάνημα).
- Κοινό inter-org net = **`fabric-public` (external)**, δημιουργείται μία φορά· κάθε org κρατά CA/CouchDB/CC στο δικό του `<org>-internal`.
- `network.sh`: νέα per-org lifecycle — `up <org>` (ένας org), `up` (loop org-by-org + channel + cc), `down <org>` / `down [--clean]`. Helper `dc_org` καλεί compose με `--project-directory network` ώστε τα relative paths (`./organizations`, `../backends`) να μένουν αμετάβλητα.
- `lib/chaincode.sh` + `lib/observability.sh`: όλα τα `docker compose` call sites → per-org loops μέσω `dc_org`. Fix: `peer channel info` → `getinfo` στο channelInfo.
- **Live E2E επιτυχές (Lenovo, rootful docker v29):** `./network.sh up` → 6 projects up (opekepe/aade/regional/ministry=7 containers, bank=6, euobserver=3, σύνολο 37) → channel `subsidychannel` → **3 chaincodes committed** (policy/entitlement/subsidy v1.0 seq1) → **όλα τα 6 peers block height=18**. Επαλήθευση: `./network.sh channel-info`.
- **Ports:** διατηρήθηκε το org-offset scheme (peer 7051/8051/9051/10051/11051/12051 κ.λπ.) — host CLI (install/approve/commit) μιλά σε `localhost:<port>`, cross-org container traffic μέσω `fabric-public` aliases.
- **Backends live test (2026-07-08):** `./run-backends.sh docker-build` → `curl http://localhost:8090/health` → `{"channel":"subsidychannel","msp":"OpekepeMSP","service":"opekepe-orchestrator","status":"ok"}` ✓

**Crypto Materials (2026-07-08):** X.509 certs για 6 orgs στο `network/organizations/`. Τρέξαμε `./network/scripts/network.sh crypto` στο Lenovo — CAs ξεκίνησαν, crypto παράχθηκε, CAs σταμάτησαν.

**VPN: Headscale/Tailscale** (αντί WireGuard). Server: Oracle VM 89.168.23.220:8080. Tailscale IPs: 100.64.0.x. Δουλεύει lab + internet (σπίτια).

**Chaincodes (3 συνολικά):** entitlement-chaincode | subsidy-chaincode | policy-chaincode  
**Policy-chaincode lifecycle:** ανεξάρτητο — deploy/upgrade χωρίς να πειραχτούν τα άλλα δύο

**Επόμενο βήμα:** Home setup (5 machines, 14km) → SSH key σε κάθε machine → build-and-ship.sh → docker up → createChannelDistributed → deployCC

---

## 12β. DEPLOY DIRECTORY RESTRUCTURE (2026-07-08)

**Πρόβλημα που λύθηκε:** `run-backends.sh` αναφερόταν στο διαγραμμένο `network/docker-compose.yaml` (line 37). Επίσης ανακαλύφθηκε ότι υπάρχουν 2 εντελώς ξεχωριστά deploy modes.

### backends/run-backends.sh — ΠΛΗΡΩΣ ΞΑΝΑΓΡΑΦΤΗΚΕ

Παλιός κώδικας χρησιμοποιούσε ανύπαρκτο `network/docker-compose.yaml`.  
Νέος κώδικας mirrors ακριβώς το `network.sh` με per-org `dc_org()` helper:

```bash
dc_org() {
  local org="$1"; shift
  docker compose -p "${org}" \
    --project-directory "${NETWORK_DIR}" \
    --env-file "${ENV_FILE}" \
    -f "${COMPOSE_DIR}/${org}.yaml" \
    --profile backend "$@"
}
```

Εντολές:
- `docker-build [org]` — build `opekepe-hlf-backends:latest` + start backends
- `docker [org]` — start backend containers (image must exist)
- `docker-stop [org]` — stop backend containers
- `docker-logs <org>` — tail logs
- (χωρίς arg) / `<org>` — local mode (Go binaries, foreground)
- `stop` — kill local backends

### deploy/ Δομή — flat (production only)  [2026-07-08 flatten]

Το `deploy/` περιέχει **ΜΟΝΟ** το multi-machine production deployment. Το
single-machine dev ζει στο `network/` + `backends/` (ΟΧΙ κάτω από deploy/). Το
περιττό `prod/` επίπεδο αφαιρέθηκε (`deploy/prod/*` → `deploy/*`) και το άδειο
`deploy/dev/` placeholder διαγράφηκε.

```
deploy/                    ← Multi-machine PRODUCTION (τελική παρουσίαση Σεπτέμβριος)
├── README.md              ← Τεκμηριώνει το flat layout + πίνακα dev vs prod
├── topology.conf          ← Single source of truth (org → IP, MSP, role, ports)
├── lib/                   ← utils.sh, crypto.sh, chaincode.sh (per-org, sourced)
├── org/                   ← org.sh: τρέχει ON κάθε org VM
│   ├── org.sh             ← init|enroll|genesis|up|join|cc-deploy|status|logs|down
│   ├── docker-compose.yml ← parametric (ίδιο παντού + .env)
│   └── .env.template
├── ship/                  ← build-and-ship.sh: τρέχει ΑΠΌ Lenovo (orchestrator)
│   └── <org>/.env         ← Tailscale-aware ανά org (παράγεται, δεν commit-άρεται)
└── infra/
    ├── tailscale/hosts.env  ← IPs + SSH users
    ├── wireguard/           ← εναλλακτικό lab scripts
    └── oracle/              ← Nginx + SSL + farmer-portal
```

**Dev deploy** = `network/scripts/network.sh` + `backends/run-backends.sh` (`network/scripts/lib/`).
**Prod deploy** = `deploy/` — κάθε org VM τρέχει `deploy/org/org.sh` (`deploy/lib/`).

> Δύο χωριστά `lib/` (`network/scripts/lib/` central-dev vs `deploy/lib/` per-org-prod):
> εσκεμμένα ίδια ονόματα, διαφορετικό trust model — δεν είναι duplication.

### Paths — flatten fixes (2026-07-08)

Το flatten διόρθωσε ΚΑΙ δύο latent bugs (το `prod/` επίπεδο έσπαγε τα relative `../..`):

| Αρχείο | Πριν (σπασμένο) | Μετά (σωστό) |
|---|---|---|
| `deploy/ship/build-and-ship.sh` | `PROJECT_ROOT=$SCRIPT_DIR/../..` → `deploy/` ⇒ `NETWORK_DIR=deploy/network` (MISSING) | → repo root ⇒ `network/` EXISTS |
| `deploy/org/org.sh` | fabric bin `../../fabric-samples/bin` → `deploy/fabric-samples/bin` (MISSING) | → repo `fabric-samples/bin` EXISTS |
| `deploy/org/org.sh` | comment `# deploy/prod/` | `# deploy/` |

### deploy/lib/channel.sh — per-VM channel (2026-07-08, ΥΛΟΠΟΙΗΘΗΚΕ)

Το `org.sh` καλούσε `assembleGenesis` + `joinLocal` που δεν υπήρχαν πουθενά (stubs).
Γράφτηκε το `deploy/lib/channel.sh` (per-VM «κάθε org κάνει join τον εαυτό της»):

- **`assembleGenesis`** (orchestrator μόνο): render prod `configtx.yaml` από
  `topology.conf` + `exchange/<MSPID>/` public bundles (MSPDir→`exchange/`, ports
  role-standard 7050/7051, SmartBFT ConsenterMapping από `consenter` column) →
  `configtxgen` → `assets/<channel>.block` + copy στο `exchange/` για ship. Διαβάζει
  **μόνο public** υλικό.
- **`joinLocal <org>`** (σε κάθε VM): `osnadmin channel join` στον δικό του orderer
  (αν έχει) + `peer channel join` στον δικό του peer, από το local block.

**Validation (2026-07-08):** έφτιαξα temp `exchange/` από το dev crypto → `assembleGenesis`
→ `configtxgen` παρήγαγε valid genesis **70417 bytes** (dev block = 70418, ίδια δομή). ✓
Το `joinLocal` (osnadmin/peer) δεν δοκιμάστηκε — θέλει ζωντανά containers (6 machines).

### Model Y reconciliation (2026-07-08, ΟΛΟΚΛΗΡΩΘΗΚΕ)

Επιλέχθηκε **Model Y** (per-VM self-enrolled crypto — η σωστή Fabric φιλοσοφία· το
Model X/κεντρικό cryptogen είναι dev-only anti-pattern). Αλλαγές:

1. **`build-and-ship.sh` ξαναγράφτηκε** ως transport tool — **δεν στέλνει ποτέ private
   keys**. Subcommands: `push` (deploy scripts + build contexts backend/chaincode/portal
   → κάθε VM), `collect` (public bundles `exchange/<MSPID>/` VM→orchestrator, με έλεγχο
   ότι δεν διέρρευσε `*_sk`), `distribute` (bundles + genesis → κάθε VM), `remote <org>
   <args>` (τρέχει `org.sh` σε VM μέσω SSH). rsync-based, sources μέσω `topo_*`.
2. **Path anchor fix (κρίσιμο):** πριν, το crypto ζητιόταν σε 3 διαφορετικά σημεία —
   compose `./organizations` (→`deploy/org/`), `org.sh init` (`SCRIPT_DIR`=`deploy/org/`),
   `crypto.sh`/`channel.sh` (`DEPLOY_DIR`=`deploy/`). Τώρα ΟΛΑ στο `DEPLOY_DIR`:
   `org.sh compose()` πήρε `--project-directory "${DEPLOY_DIR}"`, `org.sh init` φτιάχνει
   `organizations/exchange/tls/assets/build` κάτω από `DEPLOY_DIR`.
3. **compose YAML bug fix:** `aliases: [ca.${ORG}]` (unquoted flow-sequence με `${}`)
   έσπαγε το YAML parse → **κάθε `docker compose up`**. Έγινε `["ca.${ORG}"]` σε όλα τα
   services με `${ORG}`.

**Validation (2026-07-08):** `docker compose --project-directory deploy config` → exit 0,
τα bind-mounts resolve-άρουν σε `deploy/organizations/aaadeMSP/...`, `deploy/assets`,
`deploy/tls`, build contexts σε `deploy/build/{backends,portal}`. ✓ `push opekepe` (local)
γέμισε σωστά το `deploy/build/` (node_modules excluded). ✓ Δεν δοκιμάστηκε ζωντανά (docker
containers / 6 machines) — enroll/up/join θέλουν πραγματικό run (Plan 8).

**Εκκρεμεί (μικρό):** τα CCaaS images (`opekepe-hlf-*-cc:1.0`) χτίζονται μόνο στον
orchestrator (`ccPackageAll` guarded). Κάθε endorsing VM τα χρειάζεται — build per-VM ή ship.

### Docs — 2B merge & delete (2026-07-08)

`10. PRODUCTION_GUIDE.md` (δομικά ξεπερασμένο — περιέγραφε το διαγραμμένο
`deploy/docker/<org>/`) **διαγράφηκε**· τα χρήσιμα (Oracle Nginx/SSL, WireGuard mesh,
security port table, troubleshooting) μεταφέρθηκαν στο `deploy/README.md`.
`.gitignore`: προστέθηκαν `deploy/{organizations,exchange,assets,configtx.yaml,*.block,...}`.

### Αρχεία που διαγράφηκαν

- 6× `Dockerfile.backend` από `deploy/docker/<org>/`
- 6× `docker-compose.yml` από `deploy/docker/<org>/` (παλιά per-org prod compose)
- `deploy/docker/lan-ips.env`

---

## 14. ΑΠΟΦΑΣΕΙΣ & ΠΡΟΤΑΣΕΙΣ — 2026-06-26

> Συζητήθηκαν σήμερα μεταξύ Κώστα + Claude. Να τα δει και η συνάδελφος πριν αρχίσουμε υλοποίηση.

### 14.1 Επόμενα Βήματα Κώδικα (με σειρά)

Πρόταση σειράς υλοποίησης:

1. **Plan 8 — E2E Integration Test**  
   Τρέξιμο πλήρους ροής με πραγματικό Fabric: farmer υποβάλλει ΕΑΕ → αυτόματη αλυσίδα AADE → Regional → Eligibility → Approval → Bank. Στόχος: παραγωγή logs και block events ως απόδειξη λειτουργίας για πτυχιακή.

2. **Real Backend — Σύνδεση Portals**  
   `VITE_MOCK_MODE=false` + `VITE_API_BASE` σε `.env` κάθε portal. CORS verification στα backends. Μετά το Plan 8 που επαληθεύει ότι τα backends δουλεύουν.

3. **Plan 9 — Demo Preparation**  
   Seed script (3 test farmers), ARCHITECTURE.md, screenshots για πτυχιακή.

### 14.2 Wallet — Προτάσεις (να συζητηθούν)

**Chrome Extension (web):**  
Ο κώδικας υπάρχει ήδη (background.js, crypto.js, popup.html). Λείπουν PNG icons και visual polish. Εκτιμώμενη δουλειά: 2-3 ώρες. Τρία draft icons δημιουργήθηκαν σήμερα (`wallet-extension/icons/option-A/B/C.svg`) — να επιλεγεί ένα.

**Mobile:**  
- *Πρόταση Α (PWA):* Ο farmer-portal γίνεται installable στο κινητό (manifest.json + service worker). Δουλεύει σε iOS/Android browser, φαίνεται σαν native app. ~2-4 ώρες. Δεν χρειάζεται App Store. **Προτείνεται για πτυχιακή.**  
- *Πρόταση Β (React Native):* Ξεχωριστή native app με hardware-backed wallet (Android Keystore / iOS Secure Enclave). Μπαίνει στο Google Play. Εντυπωσιακό για CV. ~2-3 εβδομάδες. **Προτείνεται μετά την κατάθεση πτυχιακής.**

**Σημείωση:** Ο αγρότης ήδη μπορεί να χρησιμοποιήσει το farmer-portal από mobile browser (responsive React app). Το wallet σε demo mode χρησιμοποιεί Web Crypto API — λειτουργεί χωρίς extension.

### 14.3 Deployment — ΑΠΟΦΑΣΗ (2026-07-04)

**6 φυσικά μηχανήματα (school lab)** — ΟΧΙ LXC, ΟΧΙ k8s. Βλ. Section 15 για πλήρη ανάλυση.

- **Κάθε org** = ξεχωριστό Linux machine (Debian/Ubuntu/Mint) + Docker containers εντός
- **Oracle Cloud Free Tier VM** (89.168.23.220): μόνο για farmer-portal (Nginx SSL + reverse proxy)
- **WireGuard full mesh** μεταξύ 6 machines (LAN) + OPEKEPE→Oracle για farmer-portal
- **AADE MacBook keys:** ήδη έτοιμα (`s86IChTBy3HYUxJmIz0mI9es1qyLrmyN0FwJRcEb5xg=`)

### 14.4 Τεκμηρίωση Πτυχιακής — Προτάσεις

Claude μπορεί να παράγει όλα τα παρακάτω μόλις ολοκληρωθεί ο κώδικας:

| Τι | Ποιος | Εκτίμηση |
|---|---|---|
| Κείμενο πτυχιακής (7 κεφάλαια, ελληνικά) | Claude | 2-3 sessions |
| Διαγράμματα (Mermaid: architecture, sequence, UML, deployment, use case) | Claude | 1 session |
| ARCHITECTURE.md + API Reference + Setup Guide | Claude | Plan 9 |
| Slides παρουσίασης (15-20 slides, reveal.js ή content για Google Slides) | Claude | 1 session |
| Demo script (τι δείχνεις, σε ποια σειρά) | Claude | μαζί με Plan 9 |
| Academic paper (αγγλικά, IEEE two-column format, arXiv-ready) | Claude | 1 session |
| Demo video (screen recording) | Κώστας + συνάδελφος | ~30 λεπτά |

**Σειρά:** Plan 8 → Real Backend → Plan 9 → Slides → Κείμενο πτυχιακής → Demo video → Paper (αν χρειάζεται)

### 14.5 Εκτίμηση Ολοκλήρωσης

- **Κώδικας:** ~90% — λείπουν Wallet real impl + Plan 8 + Plan 9
- **Μετά από Wallet + Plan 8 + Plan 9:** ~98% κώδικας
- **Πλήρης πτυχιακή (κείμενο + slides + demo):** Ιούλιος-Αύγουστος 2026 (εκτίμηση)
- **Τελική παρουσίαση:** Σεπτέμβριος 2026, εργαστήριο, 6 real machines
- **Paper για arXiv/conference:** Προαιρετικό, μετά κατάθεση

---

## 16. HOME SETUP — ΕΠΟΜΕΝΟ ΒΗΜΑ (2026-07-09)

### 16.1 Τι έγινε στο εργαστήριο (2026-07-08)

**✓ DONE:**
- Headscale v0.23.0 εγκαταστάθηκε στο Oracle VM (89.168.23.220:8080)
- 5 machines συνδέθηκαν: thirio/OPEKEPE (100.64.0.3), makis/AADE (100.64.0.4), stone/Regional (100.64.0.2), Bank MacBook (100.64.0.5), mint/EU Observer (100.64.0.1)
- Ministry (100.64.0.6) δεν συνδέθηκε ποτέ (control plane issue — Tailscale 1.98.8 + HTTP Headscale)
- /etc/hosts με Tailscale IPs → Lenovo μόνο
- **Crypto materials DONE**: `./network/scripts/network.sh crypto` → `network/organizations/` πλήρες (6 orgs)
- Όλα τα deploy/docker/<org>/.env → Tailscale IPs (100.64.0.x)
- Νέα εντολή: `network.sh crypto` (CAs up → crypto → CAs down)
- Νέα εντολή: `network.sh createChannelDistributed` (join via Tailscale hostnames)
- `channel.sh`: `joinOrderersDistributed()` + `joinAllPeersDistributed()` (port 7053/7051 standard)
- `build-and-ship.sh`: Tailscale IPs, per-org SSH users, skip OPEKEPE (local)
- `deploy/docker/tailscale-hosts.env`: config file με IPs + SSH users
- SSH deploy key: `~/.ssh/opekepe_deploy` (pub: `ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGaTbi7ucKDT5YcBu7JNYOrvHc5+ADv9Eesmx/uBC9le`)

**✗ ΔΕΝ έγινε:**
- SSH key δεν μοιράστηκε στα remote machines
- Crypto δεν διανεμήθηκε (build-and-ship.sh δεν τρέχτηκε)
- Κανένα Fabric Docker container δεν τρέχει
- Channel + chaincodes: TODO

### 16.2 Home Setup (2026-07-09+)

**5 machines, EU Observer εκτός:**
| Org | Machine | Ποιος | Tailscale IP |
|---|---|---|---|
| OPEKEPE | Lenovo | Κώστας | 100.64.0.3 (ήδη) |
| AADE | MacBook ή 2ο laptop | Κώστας | 100.64.0.4 |
| Regional | Laptop 1 | Συνεργάτιδα | 100.64.0.2 |
| Ministry | Laptop 2 | Συνεργάτιδα | 100.64.0.6 |
| Bank | Laptop 3 ή PC | Συνεργάτιδα | 100.64.0.5 |

**Λειτουργεί ακριβώς όπως lab** — Tailscale δεν νοιάζεται για απόσταση.

**Σειρά εκτέλεσης:**
```bash
# 1. Κάθε νέο machine (αν δεν έχει Tailscale):
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up --login-server http://89.168.23.220:8080

# 2. SSH deploy key — κάθε remote machine (Telegram):
mkdir -p ~/.ssh && chmod 700 ~/.ssh
echo "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGaTbi7ucKDT5YcBu7JNYOrvHc5+ADv9Eesmx/uBC9le opekepe-hlf-deploy" >> ~/.ssh/authorized_keys
chmod 600 ~/.ssh/authorized_keys

# 3. /etc/hosts — κάθε machine:
sudo tee -a /etc/hosts <<'EOF'
100.64.0.3  peer0.opekepe orderer0.opekepe backend.opekepe ca.opekepe
100.64.0.4  peer0.aade orderer0.aade backend.aade ca.aade
100.64.0.2  peer0.regional orderer0.regional backend.regional ca.regional
100.64.0.6  peer0.ministry orderer0.ministry backend.ministry ca.ministry
100.64.0.5  peer0.bank backend.bank ca.bank
100.64.0.1  peer0.euobserver ca.euobserver
EOF

# 4. Από Lenovo — distribution:
cd ~/Desktop/OPEKEPE-HLF
./deploy/docker/build-and-ship.sh

# 5. Κάθε remote machine — docker up (SSH ή Telegram):
cd /opt/opekepe-hlf/deploy/docker/<org>
docker compose --env-file .env up -d

# 6. Από Lenovo — channel + chaincodes:
./network/scripts/network.sh createChannelDistributed
./network/scripts/network.sh deployCC
```

**SSH users per org** (βλ. deploy/docker/tailscale-hosts.env):
- Regional (stone): `nasty`
- AADE: `konstantinospapadogiannis`
- Bank: `konstantinospapadogiannis`
- Ministry, EU Observer: `papadooo` (default)

---

## 15. PRODUCTION LAB SETUP — PLAN 10 ✓ (2026-07-04)

### 15.1 Αρχιτεκτονική: 6 Φυσικά Μηχανήματα

| Org | Machine | OS | WG IP |
|---|---|---|---|
| OPEKEPE | Lenovo (Κώστας — main) | Debian | 10.99.1.1 |
| AADE | MacBook (Κώστας — "makis") | Debian | 10.99.1.2 |
| Regional | PC + Linux Mint USB (26GB persistent) | Linux Mint | 10.99.1.3 |
| Ministry | Συνεργάτης laptop | Debian (dual boot) | 10.99.1.4 |
| Bank | PC + external Ubuntu SSD | Ubuntu | 10.99.1.5 |
| EU Observer | PC + Kioxia Debian SSD | Debian | 10.99.1.6 |

**Δεν υπάρχει LXC** — κάθε org = ξεχωριστό physical machine. Μέσα: Docker containers (peer + CouchDB + CA + Go backend).

### 15.2 WireGuard Topology

```
[AADE MacBook]──────[Lenovo OPEKEPE]──────[Oracle VM 89.168.23.220]
      \                    │                    (farmers.opekepe.gr)
  [Regional PC]    [Ministry laptop]
       │
  [Bank PC]──[EU Observer PC]

Full mesh: κάθε org → κάθε άλλο (LAN endpoints, WireGuard)
ΜΟΝΟ OPEKEPE → Oracle VM (επιπλέον tunnel για farmer-portal)
```

**WireGuard IPs:**
- Oracle hub: 10.99.0.1
- Orgs: 10.99.1.1 (OPEKEPE) … 10.99.1.6 (EU Observer)

### 15.3 Scripts (deploy/docker/wireguard/)

| Script | Τρέχει σε | Τι κάνει |
|---|---|---|
| `setup-mesh-peer.sh <org>` | Κάθε machine | Install WG, gen keypair, temp wg0.conf |
| `distribute-mesh.sh` | OPEKEPE/Lenovo ΜΟΝΟ | Full mesh configs, SSH/scp διανομή, /etc/hosts |
| `setup-oracle-hub.sh` | Oracle VM | WG hub (ήδη εκτελέστηκε ✓) |
| `add-peer.sh` | Oracle VM | Hot-add org peer |
| `setup-org-peer.sh` | OPEKEPE machine | Σύνδεση OPEKEPE→Oracle |
| `build-and-ship.sh` | OPEKEPE/Lenovo | SCP crypto materials σε κάθε machine |

### 15.4 AADE MacBook Keys (ήδη έτοιμα)

```
Public Key : s86IChTBy3HYUxJmIz0mI9es1qyLrmyN0FwJRcEb5xg=
WG IP      : 10.99.1.2
School LAN : 10.100.138.39  ← θα αλλάξει Τρίτη
Home LAN   : 192.168.1.50
Files      : /etc/wireguard/keys/aade-{private,public}.key  (MacBook μόνο)
```

### 15.5 Oracle VM (ήδη setup)

- **IP:** 89.168.23.220 | **OS:** Ubuntu 22.04 | **user:** ubuntu
- WireGuard hub: ✓ DONE (setup-oracle-hub.sh εκτελέστηκε)
- add-peer.sh: ✓ ανέβηκε στο ~/add-peer.sh
- Nginx SSL + farmer-portal deploy: TODO (μετά lab test)

### 15.6 Πλάνο Τρίτης (Εργαστήριο)

```
1. sudo deploy/docker/wireguard/setup-mesh-peer.sh opekepe    # Lenovo
2. sudo deploy/docker/wireguard/setup-mesh-peer.sh aade       # MacBook (skip — ήδη έτοιμο)
3. Ίδιο για regional, ministry, bank, euobserver
4. Μάζεμα public keys + LAN IPs από κάθε machine
5. sudo deploy/docker/wireguard/distribute-mesh.sh \
     opekepe=PUBKEY@LAN_IP aade=s86ICh...@LAN_IP ...
6. Test: ping 10.99.1.2 (AADE) κλπ — όλα reachable;
7. network.sh up (CAs + crypto)
8. deploy/docker/build-and-ship.sh  → SCP crypto σε κάθε machine
9. Docker up σε κάθε machine (peer, CouchDB, CA, orderer, backend)
10. Channel create + 3 chaincodes deploy (από Lenovo)
11. sudo deploy/docker/wireguard/setup-org-peer.sh  # OPEKEPE→Oracle
12. Test full flow: farmer portal → AADE → Regional → Ministry → Bank
```

### 15.7 Τελική Παρουσίαση (Σεπτέμβριος 2026)

- 6 real machines, 6 orgs, live distributed HLF 3.0 SmartBFT
- Αγρότης: farmer-portal (farmers.opekepe.gr) → υποβάλλει ΕΑΕ
- Αυτόματη αλυσίδα: AADE → Regional → Ministry → Bank
- EU Observer: read-only audit real-time
- Καθηγητής βλέπει live το distributed blockchain
- Πρόταση για paper (IEEE/arXiv) από τον καθηγητή

---

## 17. UNIFIED `deploy/` TREE — ΕΝΟΠΟΙΗΣΗ (2026-07-12) ✓ LIVE-VERIFIED

Αντικαθιστά τα `dev-deploy/` + `prod-deploy/`. **Μία** ορισμός του consortium· **dev**
και **prod** είναι δύο *modes* των ίδιων αρχείων. Commit `64ba9fb`, pushed.

### 17.1 Αρχή σχεδίασης — «το mode είναι μία μεταβλητή»
Ο **μόνος** διαχωρισμός dev↔prod είναι το **endpoint** που καλεί ένα host-run Fabric CLI:
- **dev** → όλα σε ένα μηχάνημα → `localhost:<host-port>` (unique port ανά org, formula σε row-index)
- **prod** → κάθε org σε δικό του VM → `<fqdn>:<role-port>` (resolved μέσω `/etc/hosts` fragment)

Τα **container ports είναι role-standard και στα δύο** (peer 7051 · ca 7054 · orderer 7050 ·
couch 5984 · backend 8090 · portal 443/80). Άρα το **genesis block είναι byte-identical**
dev↔prod (ίδια `orderer0.<org>:7050` / `peer0.<org>:7051`) — στο dev το `fabric-public`
net λύνει τα cross-org FQDN που στο prod τα λύνει το hosts fragment. Το CCaaS package ID
είναι ίδιο σε όλους (ίδιο connection.json addr `<name>-cc:9999`).

### 17.2 Δομή
```
deploy/
├── topology.conf              SSOT: ip · msp_id · msp_dir · has_orderer · consenter · role · portal · vcpu · mem
├── versions.env               Fabric 3.0.0 · CA 1.5.12 · channel subsidychannel
├── core.yaml                  peer CLI config (FABRIC_CFG_PATH) — static
├── compose/<org>/network.yaml     ca·couchdb·peer0·[orderer0]·3×CCaaS  (generic svc names, FQDN=alias)
│           <org>/backend.yaml     backend (image opekepe-hlf-backend-<org>, env <ORG>_PEER_ENDPOINT)
│           <org>/frontend.yaml    portal (+ portal-farmer/portal-dapp μόνο στον orchestrator)
│   compose/shared/keycloak.dev.yaml   ΕΝΑ instance, όλα τα realms (project `keycloak`)
│   compose/shared/keycloak.prod.yaml  ΕΝΑ ανά org (name:${ORG}, profile keycloak)
│   compose/nginx.dev.conf      HTTP :80 template (mounted από dev overlay)
├── overlays/dev/<org>.frontend.yaml   mount nginx.dev.conf → plain HTTP
│   overlays/prod/<org>.frontend.yaml  mount ${TLS_DIR} → TLS :443
├── env/dev/<org>.env          generated από gen-env.sh (committed)
│   env/prod/<org>.env          rendered ανά VM από org.sh init (gitignored — secrets)
├── lib/  utils·crypto·channel·chaincode·observability·farmer·keycloak  (mode-aware, sourced)
├── scripts/  gen-env.sh · network.sh(dev) · run-backends · run-frontends · seed-backends
├── org/org.sh                 prod per-VM lifecycle driver
├── ship/build-and-ship.sh     prod: push code + PUBLIC bundles (ΠΟΤΕ private keys)
├── infra/{tailscale,wireguard,oracle,registry}
├── keycloak/realms/*.json · mock-data/ · policies/    (static, committed)
└── organizations/ · exchange/ · channel-artifacts/    (generated, gitignored)
```

### 17.3 Drivers & εντολές
**dev (ένα μηχάνημα):**
```
deploy/scripts/network.sh up          crypto → genesis → all orgs → channel → chaincode
                          down [--clean] · status · inspect · logs <org> <svc> · channel-info · deployCC
             run-backends.sh           build 6 per-org images + start (+ Keycloak)
             run-frontends.sh          build + start κάθε org portal(s)
             seed-backends.sh all      seed demo data μέσω authenticated API
```
**prod (ένα VM ανά org)** — από orchestrator μέσω `ship/build-and-ship.sh`:
```
build-and-ship.sh push → [VM] org.sh init/enroll → collect → [orch] genesis
→ distribute → [VM] up/join → [orch] cc-package ; [VM] cc-deploy ; [orch] cc-commit
```

### 17.4 Backend env (κρίσιμο)
- Ο org επιλέγεται από το **binary** (`cmd/<org>`), ΟΧΙ από `BACKEND_SERVICE`.
- Per-org override: `<ORG>_PEER_ENDPOINT` (π.χ. `AADE_PEER_ENDPOINT=peer0.aade:7051`).
  *(Διόρθωσε παλιό prod bug που έβαζε `OPEKEPE_` για όλους → non-opekepe έπεφταν σε localhost.)*
- Global: `OPEKEPE_NETWORK_DIR=/network` · `API_PORT=8090` · `OPEKEPE_START_BLOCK`.
- Χωρίς CORS env — same-origin μέσω nginx `/api` proxy. OIDC: `KEYCLOAK_URL` = issuer base
  (ο backend προσθέτει `/realms/<realm>`), realm = `portal%-portal` (euobserver→`observer`).
- `config.go NetworkDir` walk → `deploy/`.

### 17.5 Live end-to-end verification (2026-07-11)
`network.sh up` καθαρό: crypto (6 orgs, 0 private keys leaked) → genesis → 4 orderers joined
→ **6 peers height ίδιο block hash = consensus** → 3 chaincodes install/approve/**commit VALID**.
6 per-org backends: καθένας δική του MSP identity + δικό του OIDC realm, `/health` ok.
8 portals HTTP 200, `/api` same-origin proxy → backend. Seed μέσω Keycloak token: policy +
7 αγρότες (CA+on-chain) + entitlements + applications· read-back με txId· **χωρίς token → 401**.

### 17.6 Bugs που βρέθηκαν & διορθώθηκαν στο live run
1. **crypto env-leak** (κρίσιμο) — `generateAllCrypto` διέρρεε το env του τελευταίου org στο shell (shell env > `--env-file`) → λάθος ports. Fix: **subshell isolation**.
2. Λείπε **core.yaml** (peer CLI) — μεταφέρθηκε στο `deploy/`.
3. `_waitCCReady` — `local … deadline=$((…timeout))` σε μία γραμμή → unbound υπό `set -u`. Split.
4. CA creds — source per-org env πριν το host enroll.
5. `backend.yaml` cross-file `depends_on:[peer0]` → αφαιρέθηκε (ordering από τον driver).
6. Stale `env/dev/*.env` (χωρίς `PORTAL_SERVER_NAME`) → nginx crash. Re-run `gen-env.sh`.

---


