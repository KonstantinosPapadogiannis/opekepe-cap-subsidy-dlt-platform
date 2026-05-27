# OPEKEPE-HLF — Subsidy Chaincode Οδηγός Δοκιμής

  
**Base directory (your machine)**: `/home/papadooo/Desktop/OPEKEPE-HLF`

Καλύπτει **τέσσερα σενάρια** με βήμα-βήμα εντολές:

1. Happy Path — PROFESSIONAL farmer, χωρίς ποινή
2. YOUNG farmer — με Young Farmer Bonus supplement
3. Tax Rejection — φορολογική απόρριψη → αίτηση REJECTED
4. Escalation — μεγάλη εκμετάλλευση → AND(OPEKEPE, Ministry) endorsement

---

## 1️⃣ Περιβάλλον (κοινό για όλα τα σενάρια)

```bash
# Μετακίνηση στο root του project
cd /home/nasty/Desktop/hua/OPEKEPE-HLF
# Βασικός φάκελος network
export NET="/home/nasty/Desktop/hua/OPEKEPE-HLF/network"
export FABRIC_CFG_PATH="$NET"
```


*Γιατί;* Το `FABRIC_CFG_PATH` χρησιμοποιείται από το Fabric CLI (`peer`) για να βρει το `core.yaml`. Ορίζεται μία φορά, ισχύει για όλες τις εντολές.

---

## 2️⃣ Κοινές μεταβλητές

```bash
# Channel
CH="subsidychannel"

# Orderer (OPEKEPE orderer — χρησιμοποιείται σε όλα τα invokes)
ORD_TLS="$NET/organizations/opekepeMSP/orderers/orderer0.opekepe/tls/ca.crt"

# ── MSP Config paths (φάκελος με signcert + keystore κάθε admin) ──
OPEKEPE_MSP="$NET/organizations/opekepeMSP/users/Admin@opekepe/msp"
AADE_MSP="$NET/organizations/aaadeMSP/users/Admin@aade/msp"
REG_MSP="$NET/organizations/regionalMSP/users/Admin@regional/msp"
MIN_MSP="$NET/organizations/ministryMSP/users/Admin@ministry/msp"
BANK_MSP="$NET/organizations/bankMSP/users/Admin@bank/msp"
  
# ── TLS root certs (κάθε peer) ──
OPEKEPE_TLS="$NET/organizations/opekepeMSP/peers/peer0.opekepe/tls/ca.crt"
AADE_TLS="$NET/organizations/aaadeMSP/peers/peer0.aade/tls/ca.crt"
REG_TLS="$NET/organizations/regionalMSP/peers/peer0.regional/tls/ca.crt"
MIN_TLS="$NET/organizations/ministryMSP/peers/peer0.ministry/tls/ca.crt"
BANK_TLS="$NET/organizations/bankMSP/peers/peer0.bank/tls/ca.crt"

# ── Chaincode name ──
SC="subsidy-chaincode"
```


*Γιατί;* Κεντρικές μεταβλητές ώστε κάθε εντολή να μην επαναλαμβάνει τα ίδια paths — αρκεί να αλλάξεις εδώ και ισχύει παντού.


---  

## 3️⃣ Βήματα Προαπαιτούμενων

> Τρέξε αυτά **μία φορά** πριν ξεκινήσεις οποιοδήποτε σενάριο. Επιβεβαιώνουν ότι το network, η policy και τα entitlements είναι έτοιμα.

### 🔍 Βήμα P.1 — Επαλήθευση ενεργής policy

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode query \
-C $CH -n policy-chaincode \
-c '{"function":"PolicyContract:GetActivePolicy","Args":[]}'
```

*Τι περιμένεις;* JSON με `"version":"CAP-2026-v1"`. Αν επιστρέψει σφάλμα `no active policy`, τρέξε πρώτα `CreatePolicy` στο policy-chaincode.

---

### 🔍 Βήμα P.2 — Εύρεση existing farmer ID

Αν έχεις ήδη αγρότη εγγεγραμμένο, βρες το `farmerId` του:

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode query \
-C $CH -n entitlement-chaincode \
-c '{"function":"FarmerContract:GetFarmer","Args":["111888777"]}'
```

Αντικατέστησε `<ΑΦΜ_ή_ID_αγρότη>` με τον αριθμό που χρησιμοποίησες στο `RegisterFarmer`. Αντέγραψε το `farmerId` από την απάντηση.

---

### 🔍 Βήμα P.3 — Επαλήθευση entitlements αγρότη

```bash
# Αντικατέστησε FARMER_ID και KAP_PERIOD με τα σωστά για τον αγρότη σου
FARMER_ID="111888777"
KAP="2023-2027"
  
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode query \
-C $CH -n entitlement-chaincode \
-c "{\"function\":\"EntitlementQueryContract:GetFarmerEntitlements\",\"Args\":[\"${FARMER_ID}\",\"${KAP}\"]}"
```


*Τι περιμένεις;* JSON array με `"status":"ACTIVE"` entitlements. Αν επιστρέψει κενό array, ο αγρότης δεν έχει entitlements — η `AssessEligibility` θα τον αποκλείσει. Ολοκλήρωσε πρώτα το entitlement flow.


---

### 🔍 Βήμα P.4 — (Προαιρετικό) Deploy subsidy-chaincode

Αν **δεν έχεις ήδη** κάνει deploy το subsidy-chaincode, τρέξε:

```bash
# Package
peer lifecycle chaincode package subsidy.tar.gz \
--path /home/papadooo/Desktop/OPEKEPE-HLF/chaincode/subsidy-chaincode \
--lang golang \
--label subsidy_1.0

# Install σε OPEKEPE peer
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer lifecycle chaincode install subsidy.tar.gz

# Install σε AADE peer
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=AAADEMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$AADE_TLS \
CORE_PEER_MSPCONFIGPATH=$AADE_MSP \
CORE_PEER_ADDRESS=localhost:8051 \

peer lifecycle chaincode install subsidy.tar.gz

# Install σε Regional peer
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=RegionalMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$REG_TLS \
CORE_PEER_MSPCONFIGPATH=$REG_MSP \
CORE_PEER_ADDRESS=localhost:9051 \
peer lifecycle chaincode install subsidy.tar.gz

# Install σε Ministry peer
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=MinistryMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$MIN_TLS \
CORE_PEER_MSPCONFIGPATH=$MIN_MSP \
CORE_PEER_ADDRESS=localhost:10051 \

peer lifecycle chaincode install subsidy.tar.gz

# Install σε Bank peer
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=BankMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$BANK_TLS \
CORE_PEER_MSPCONFIGPATH=$BANK_MSP \
CORE_PEER_ADDRESS=localhost:11051 \
peer lifecycle chaincode install subsidy.tar.gz

# Πάρε το package ID από ένα peer
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \
peer lifecycle chaincode queryinstalled

# Αντέγραψε το Package ID (π.χ. subsidy-chaincode_1.0:3d8fae...)
CC_PKG_ID="subsidy-chaincode_1.0:3d8faebd29c38e5bfa1f1e78dd53d59dd440a3d960a997ef6b13d6e3f2cd9e8f"

# Approve — OPEKEPE
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer lifecycle chaincode approveformyorg \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
--channelID $CH --name $SC --version 1.0 --sequence 1 \
--package-id $CC_PKG_ID \
--collections-config /home/papadooo/Desktop/OPEKEPE-HLF/chaincode/subsidy-chaincode/collections_config.json

# Approve — AADE
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=AAADEMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$AADE_TLS \
CORE_PEER_MSPCONFIGPATH=$AADE_MSP \
CORE_PEER_ADDRESS=localhost:8051 \

peer lifecycle chaincode approveformyorg \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe 
--tls --cafile $ORD_TLS \
--channelID $CH --name $SC --version 1.0 --sequence 1 \
--package-id $CC_PKG_ID \
--collections-config /home/papadooo/Desktop/OPEKEPE-HLF/chaincode/subsidy-chaincode/collections_config.json

# Approve — Regional
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=RegionalMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$REG_TLS \
CORE_PEER_MSPCONFIGPATH=$REG_MSP \
CORE_PEER_ADDRESS=localhost:9051 \

peer lifecycle chaincode approveformyorg \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
--channelID $CH --name $SC --version 1.0 --sequence 1 \
--package-id $CC_PKG_ID \
--collections-config /home/papadooo/Desktop/OPEKEPE-HLF/chaincode/subsidy-chaincode/collections_config.json

# Approve — Ministry
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=MinistryMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$MIN_TLS \
CORE_PEER_MSPCONFIGPATH=$MIN_MSP \
CORE_PEER_ADDRESS=localhost:10051 \

peer lifecycle chaincode approveformyorg \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
--channelID $CH --name $SC --version 1.0 --sequence 1 \
--package-id $CC_PKG_ID \
--collections-config /home/papadooo/Desktop/OPEKEPE-HLF/chaincode/subsidy-chaincode/collections_config.json

# Approve — Bank
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=BankMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$BANK_TLS \
CORE_PEER_MSPCONFIGPATH=$BANK_MSP \
CORE_PEER_ADDRESS=localhost:11051 \

peer lifecycle chaincode approveformyorg \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
--channelID $CH --name $SC --version 1.0 --sequence 1 \
--package-id $CC_PKG_ID \
--collections-config /home/papadooo/Desktop/OPEKEPE-HLF/chaincode/subsidy-chaincode/collections_config.json

# Έλεγχος readiness (πρέπει 5/5 orgs)
peer lifecycle chaincode checkcommitreadiness \
--channelID $CH --name $SC --version 1.0 --sequence 1 \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS

# Commit
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer lifecycle chaincode commit \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
--channelID $CH --name $SC --version 1.0 --sequence 1 \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
--peerAddresses localhost:8051 --tlsRootCertFiles $AADE_TLS \
--peerAddresses localhost:9051 --tlsRootCertFiles $REG_TLS \
--peerAddresses localhost:10051 --tlsRootCertFiles $MIN_TLS \
--peerAddresses localhost:11051 --tlsRootCertFiles $BANK_TLS \
--collections-config /home/papadooo/Desktop/OPEKEPE-HLF/chaincode/subsidy-chaincode/collections_config.json
```


Επαλήθευση deploy:

```bash
peer lifecycle chaincode querycommitted --channelID $CH --name $SC \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS
```

---

## 4️⃣ Σενάριο 1 — Happy Path (PROFESSIONAL farmer)

**Αγρότης:** `GR123456789` | 5 εκτάρια | Διαφορά: 2% (≤3%) | Ποινή: 0
**Υπολογισμός:** 4.9 ha × 210 €/ha = **1.029 €** (χωρίς ποινή, χωρίς escalation)


Ορισμός μεταβλητών σεναρίου:

```bash
FARMER_ID="111888777"
KAP="2023-2027"
```


> **Σημείωση:** Μετά το βήμα 1.1 πρέπει να διαβάσεις το TxID για να το χρησιμοποιήσεις ως `APP_ID` σε όλα τα επόμενα βήματα. Δες βήμα 1.1 παρακάτω.

---

### 🔹 Βήμα 1.1 — RegisterApplication (OPEKEPE)

**Ποιος:** OPEKEPE (εκτελεί για λογαριασμό αγρότη μετά από dApp υποβολή)
**Endorser:** `OpekepeMSP`

```bash
APP_JSON=$(cat <<'EOF'
{
"farmerId": "111888777",
"kapPeriod": "2023-2027",
"submissionYear": 2026,
"declaredParcels": [
{
"parcelId": "LPIS-ATT-001",
"declaredHa": 3.2,
"cropCode": "W100",
"landUseType": "AC",
"eligibleSchemes": ["BISS"]
},
{
"parcelId": "LPIS-ATT-002",
"declaredHa": 1.8,
"cropCode": "B100",
"landUseType": "AC",
"eligibleSchemes": ["BISS"]
}
],
"requestedSchemes": ["BISS"],
"supportingDocsIpfs": []
}
EOF
)

APP_ARG=$(echo "$APP_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')

  

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ApplicationContract:RegisterApplication\",\"Args\":[${APP_ARG}]}" \
--waitForEvent 2>&1 | tee /tmp/register_app_output.txt
```

**Εύρεση Application ID (TxID):** Το `applicationId` είναι το TxID της transaction. Βρες το:

```bash
# Από το output της παραπάνω εντολής ψάξε για "txid" ή χρησιμοποίησε query:
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode query \
-C $CH -n $SC \
-c "{\"function\":\"AuditContract:QueryByFarmer\",\"Args\":[\"${FARMER_ID}\"]}"
```

Αντέγραψε το `applicationId` από την απάντηση και ορισέ το:

```bash
APP_ID="<applicationId_που_επέστρεψε_η_query>"
```

*Γιατί;* Το `applicationId` = TxID της RegisterApplication transaction. Χρησιμοποιείται ως primary key σε όλα τα επόμενα state keys.

**State που γράφεται:**

```
APPLICATION::{APP_ID} → status=SUBMITTED, totalDeclaredHa=5.0
Composite: appByFarmer~GR123456789~2026~{APP_ID}
Composite: appByStatus~SUBMITTED~2026~{APP_ID}
```

**Event:** `APPLICATION_SUBMITTED`

---

### 🔹 Βήμα 1.2 — ValidateCompleteness (OPEKEPE)

**Ποιος:** OPEKEPE backend (αμέσως μετά την υποβολή)
**Endorser:** `OpekepeMSP`

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ApplicationContract:ValidateCompleteness\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent
```

**State:** `APPLICATION::{APP_ID}` → `status=UNDER_VALIDATION`
**Event:** `APPLICATION_COMPLETE`

  *Γιατί;* Μετά από αυτό, η AADE και η Περιφέρεια ακούν το event και ξεκινούν **παράλληλα** τις επαληθεύσεις (βήματα 1.3α και 1.3β).

---

### 🔹 Βήμα 1.3α — RecordTaxValidation (AADE)

**Ποιος:** AADE backend (ακούει `APPLICATION_COMPLETE`)
**Endorser:** `AAADEMSP`
**Transient:** ΑΦΜ και φορολογικά στοιχεία (ποτέ στο ledger — μόνο στο PDC)

```bash
# Public validation data
TAX_JSON=$(cat <<'EOF'
{
"applicationId": "PLACEHOLDER",
"farmerId": "111888777",
"status": "APPROVED",
"confirmedCategory": "PROFESSIONAL",
"taxCompliant": true,
"insuranceActive": true,
"rejectionCode": ""
}
EOF
)

TAX_JSON="${TAX_JSON//PLACEHOLDER/$APP_ID}"
TAX_ARG=$(echo "$TAX_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')
  
# Private data (ΑΦΜ, οφειλές) — base64 κωδικοποιημένο για το transient map
TAX_PRIVATE=$(echo -n "{\"applicationId\":\"${APP_ID}\",\"taxId\":\"123456789\",\"debtAmount\":0,\"clearanceDate\":\"2026-03-15T00:00:00Z\"}" | base64 | tr -d '\n')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=AAADEMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$AADE_TLS \
CORE_PEER_MSPCONFIGPATH=$AADE_MSP \
CORE_PEER_ADDRESS=localhost:8051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:8051 --tlsRootCertFiles $AADE_TLS \
--transient "{\"taxPrivate\":\"${TAX_PRIVATE}\"}" \
-c "{\"function\":\"ValidationContract:RecordTaxValidation\",\"Args\":[${TAX_ARG}]}" \
--waitForEvent
```

**State:** `VALIDATION::{APP_ID}::TAX` → `status=APPROVED, confirmedCategory=PROFESSIONAL`
**PDC** `opekepe-aade-collection`: `TAX_PRIVATE::{APP_ID}` → ΑΦΜ + οφειλές (ιδιωτικά)
**Event:** `TAX_VALIDATED`
*Γιατί;* Ο caller πρέπει να ανήκει στο `AAADEMSP` — το chaincode ελέγχει MSP ID και απορρίπτει αν δεν είναι AADE. Τα ευαίσθητα φορολογικά δεδομένα περνούν μόνο μέσω transient map και αποθηκεύονται στο PDC, ποτέ στο public ledger.

---

### 🔹 Βήμα 1.3β — RecordRegionalLandValidation (Regional)

**Ποιος:** Regional backend (ακούει `APPLICATION_COMPLETE`, παράλληλα με AADE)
**Endorser:** `RegionalMSP`
**Transient:** Συντεταγμένες αγροτεμαχίων (ποτέ στο ledger — μόνο στο PDC)

```bash
# Public validation data
LAND_JSON=$(cat <<'EOF'
{
"applicationId": "PLACEHOLDER",
"farmerId": "111888777",
"status": "APPROVED",
"declaredHa": 5.0,
"validatedHa": 4.9,
"hectareDiffPct": 0.02,
"rejectionCode": ""
}
EOF
)

LAND_JSON="${LAND_JSON//PLACEHOLDER/$APP_ID}"
LAND_ARG=$(echo "$LAND_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')

# Private data (συντεταγμένες) — base64
LAND_PRIVATE=$(echo -n "{\"applicationId\":\"${APP_ID}\",\"validatedParcels\":[{\"parcelId\":\"LPIS-ATT-001\",\"declaredHa\":3.2,\"validatedHa\":3.1,\"coordinates\":[[23.1,38.0],[23.2,38.0],[23.2,38.1],[23.1,38.0]],\"overlapDetected\":false,\"eligibleSchemes\":[\"BISS\"]},{\"parcelId\":\"LPIS-ATT-002\",\"declaredHa\":1.8,\"validatedHa\":1.8,\"coordinates\":[[23.3,38.0],[23.4,38.0],[23.4,38.1],[23.3,38.0]],\"overlapDetected\":false,\"eligibleSchemes\":[\"BISS\"]}]}" | base64 | tr -d '\n')

  
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=RegionalMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$REG_TLS \
CORE_PEER_MSPCONFIGPATH=$REG_MSP \
CORE_PEER_ADDRESS=localhost:9051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:9051 --tlsRootCertFiles $REG_TLS \
--transient "{\"landPrivate\":\"${LAND_PRIVATE}\"}" \
-c "{\"function\":\"ValidationContract:RecordRegionalLandValidation\",\"Args\":[${LAND_ARG}]}" \
--waitForEvent
```


**State:** `VALIDATION::{APP_ID}::LAND_REGIONAL` → ενδιάμεση εγγραφή Περιφέρειας
**PDC** `opekepe-regional-collection`: `LAND_PRIVATE::{APP_ID}` → συντεταγμένες (ιδιωτικά)
**Event:** `REGIONAL_LAND_VALIDATED`

  *Γιατί;* Η Περιφέρεια εγγράφει ενδιάμεση επαλήθευση από τα δικά της αρχεία. Ο ΟΠΕΚΕΠΕ ακούει αυτό το event και κάνει cross-check με το ΛΠΙΣ (βήμα 1.4).

---

### 🔹 Βήμα 1.4 — RecordLPISValidation (OPEKEPE)

**Ποιος:** OPEKEPE backend (ακούει `REGIONAL_LAND_VALIDATED`, cross-check με ΛΠΙΣ)
**Endorser:** `OpekepeMSP`

```bash
LPIS_JSON=$(cat <<'EOF'
{
"applicationId": "PLACEHOLDER",
"farmerId": "111888777",
"status": "APPROVED",
"declaredHa": 5.0,
"validatedHa": 4.9,
"hectareDiffPct": 0.02,
"rejectionCode": ""
}
EOF
)
LPIS_JSON="${LPIS_JSON//PLACEHOLDER/$APP_ID}"
LPIS_ARG=$(echo "$LPIS_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')
  
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ValidationContract:RecordLPISValidation\",\"Args\":[${LPIS_ARG}]}" \
--waitForEvent
```

**State:** `VALIDATION::{APP_ID}::LAND` → τελικό (status=APPROVED, validatedHa=4.9, diff=2%)

*Γιατί;* Αυτό είναι το **τελικό** land key που χρησιμοποιεί η `AssessEligibility`. Γράφεται μόνο από OPEKEPE (ΛΠΙΣ owner) αφού επιβεβαιωθεί ότι υπάρχει το `LAND_REGIONAL` από την Περιφέρεια.

---

### 🔹 Βήμα 1.5 — CollectAuthorityValidations (OPEKEPE)

**Ποιος:** OPEKEPE backend (ακούει `TAX_VALIDATED` + `LAND_VALIDATED`)
**Endorser:** `OpekepeMSP`

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ValidationContract:CollectAuthorityValidations\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent
```

**State:** `APPLICATION::{APP_ID}` → `status=VALIDATION_COMPLETE`
**Event:** `ALL_VALIDATIONS_COMPLETE`

*Γιατί;* Ελέγχει ότι και τα δύο keys (`::TAX` και `::LAND`) υπάρχουν στο state. Δεν απαιτεί και τα δύο να είναι APPROVED — απλά να υπάρχουν. Αν κάποιο λείπει, επιστρέφει σφάλμα.

---

### 🔹 Βήμα 1.6 — AssessEligibility (OPEKEPE)

**Ποιος:** OPEKEPE backend (ακούει `ALL_VALIDATIONS_COMPLETE`)
**Endorser:** `OpekepeMSP`

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"EligibilityContract:AssessEligibility\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent
```

**Αυτόματος υπολογισμός (εσωτερικά):**

```
Cross-chaincode → policy-chaincode:GetActivePolicy() → CAP-2026-v1 (basealuePerHa=210)
Cross-chaincode → entitlement-chaincode:GetFarmerEntitlements("GR123456789","2023-2027")
→ activeCount=5, totalValue=1050.0
  

entitlementValuePerHa = 1050 / 5 = 210 €/ha
eligibleHa = min(declared=5.0, validated=4.9) = 4.9 ha
diffPct = 0.02 (2%) → penaltyRule ≤0.03 → penaltyFactor=0.0
grossAmount = 4.9 × 210 = 1029 €
penaltyAmount = 1029 × 0.0 = 0 €
netAmount = 1029 €
category=PROFESSIONAL → no Young Farmer supplement
finalAmount = 1029 €
RequiresEscalation = false (1029 < 100000)
```


**State:** `ELIGIBILITY::{APP_ID}` → EligibilityAssessment (finalAmount=1029, excluded=false)
**State:** `APPLICATION::{APP_ID}` → `status=ELIGIBILITY_ASSESSED`
**Event:** `ELIGIBILITY_ASSESSED` → `{applicationId, farmerId, finalAmount=1029, excluded=false, requiresEscalation=false}`

---

### 🔹 Βήμα 1.7 — EvaluateApprovalPolicy (query — προαιρετικό)

**Ποιος:** OPEKEPE backend (πριν το FinalizeApprovalDecision — ελέγχει αν χρειάζεται Ministry)
**Τύπος:** evaluate (query, δεν γράφει state, δεν χρειάζεται orderer)

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode query \
-C $CH -n $SC \
-c "{\"function\":\"ApprovalContract:EvaluateApprovalPolicy\",\"Args\":[\"${APP_ID}\"]}"
```

**Αναμενόμενο αποτέλεσμα:** `false` — δεν χρειάζεται Ministry co-endorsement.

*Γιατί;* Επιτρέπει στο backend να αποφασίσει αν θα περιμένει Ministry signature ή αν προχωρά με OPEKEPE μόνο.

---

### 🔹 Βήμα 1.8 — FinalizeApprovalDecision (OPEKEPE)

**Ποιος:** OPEKEPE backend
**Endorser:** `OpekepeMSP` (μόνο — δεν χρειάζεται Ministry γιατί `RequiresEscalation=false`)

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ApprovalContract:FinalizeApprovalDecision\",\"Args\":[\"${APP_ID}\",\"APPROVED\"]}" \
--waitForEvent
```

**State:** `DECISION::{APP_ID}` → ApprovalDecision (decision=APPROVED, approvedAmount=1029, wasEscalated=false)
**State:** `APPLICATION::{APP_ID}` → `status=APPROVED`
**Event:** `APPLICATION_APPROVED` → `{applicationId, farmerId, approvedAmount=1029, wasEscalated=false}`

---

### 🔹 Βήμα 1.9 — IssuePaymentOrder (OPEKEPE)

**Ποιος:** OPEKEPE backend (ακούει `APPLICATION_APPROVED`)
**Endorser:** `OpekepeMSP`
**Transient:** IBAN (ποτέ στο ledger — μόνο στο PDC)

```bash
# IBAN και τραπεζικά στοιχεία — base64 κωδικοποιημένα για transient
IBAN_PRIVATE=$(echo -n "{\"iban\":\"GR1601101250000000012300695\",\"bankName\":\"Alpha Bank\",\"accountHolder\":\"Γεώργιος Παπαδόπουλος\"}" | base64 | tr -d '\n')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
--transient "{\"paymentPrivate\":\"${IBAN_PRIVATE}\"}" \
-c "{\"function\":\"PaymentContract:IssuePaymentOrder\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent
```

**State:** `PAYMENT_ORDER::{APP_ID}` → PaymentOrder (amount=1029, currency=EUR, status=PENDING)
**PDC** `opekepe-bank-collection`: `PAYMENT_PRIVATE::{APP_ID}` → IBAN (ιδιωτικά, ορατό μόνο σε OPEKEPE+Bank)
**State:** `APPLICATION::{APP_ID}` → `status=PAYMENT_ORDERED`
**Event:** `PAYMENT_ORDER_ISSUED`

*Γιατί;* Το IBAN δεν μπαίνει ποτέ ως function argument ή στο public ledger — μόνο μέσω transient map σε PDC. Έτσι δεν εμφανίζεται στο blockchain history.

---

### 🔹 Βήμα 1.10 — RecordPaymentExecution (Bank)

**Ποιος:** Bank backend (ακούει `PAYMENT_ORDER_ISSUED`, εκτελεί πληρωμή στο core banking)
**Endorser:** `BankMSP`

```bash
PAY_JSON=$(cat <<'EOF'
{
"applicationId": "PLACEHOLDER",
"status": "EXECUTED",
"executedAmount": 1029.0,
"transactionRef": "ALPHA-TXN-2026-00123"
}
EOF
)

PAY_JSON="${PAY_JSON//PLACEHOLDER/$APP_ID}"
PAY_ARG=$(echo "$PAY_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=BankMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$BANK_TLS \
CORE_PEER_MSPCONFIGPATH=$BANK_MSP \
CORE_PEER_ADDRESS=localhost:11051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:11051 --tlsRootCertFiles $BANK_TLS \
-c "{\"function\":\"PaymentContract:RecordPaymentExecution\",\"Args\":[${PAY_ARG}]}" \
--waitForEvent
```

**State:** `PAYMENT_RECORD::{APP_ID}` → PaymentRecord (status=EXECUTED, transactionRef=ALPHA-TXN-2026-00123)
**State:** `PAYMENT_ORDER::{APP_ID}` → `status=EXECUTED`
**State:** `APPLICATION::{APP_ID}` → `status=PAYMENT_COMPLETE`
**Event:** `PAYMENT_COMPLETED`

> **Τέλος Σεναρίου 1.** Ο αγρότης έλαβε **1.029 €** BISS επιδότηση.

---

### 🔍 Queries μετά το Σενάριο 1

```bash
# Πλήρης κατάσταση αίτησης
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"ApplicationContract:GetApplicationStatus\",\"Args\":[\"${APP_ID}\"]}"

# Ελέγξτε το τελικό ποσό
peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"EligibilityContract:CalculateEligibleAmount\",\"Args\":[\"${APP_ID}\"]}"

# Πλήρες ιστορικό (blockchain audit trail)
peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"AuditContract:GetApplicationHistory\",\"Args\":[\"${APP_ID}\"]}"

# Validation audit trail (tax + land snapshot)
peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"AuditContract:GetValidationAuditTrail\",\"Args\":[\"${APP_ID}\"]}"
```

---

## 5️⃣ Σενάριο 2 — YOUNG farmer με Bonus Supplement

**Αγρότης:** `GR987654321` | 5 εκτάρια | Διαφορά: 2% | YOUNG category

**Υπολογισμός:**

```
BISS net = 4.9 × 210 × (1-0.0) = 1029 €
Supplement = 4.9 × 210 × 0.25 = 257.25 € (Young Farmer Bonus, policy bonusFactor=0.25)
FinalAmount = 1286.25 €
RequiresEscalation = false (1286 << 100000)
```

Ορισμός μεταβλητών:

```bash
FARMER_ID="GR987654321"
KAP="2023-2027"
```


Τα βήματα 2.1 έως 2.5 είναι **πανομοιότυπα** με το Σενάριο 1 — αντικατάστησε μόνο το `farmerId` σε όλα τα JSON. Η μόνη διαφορά είναι στα εξής βήματα:

---

### 🔹 Βήμα 2.3α — RecordTaxValidation (AADE) — YOUNG

Στο JSON, άλλαξε το `confirmedCategory` σε `"YOUNG"`:

```bash
TAX_JSON=$(cat <<'EOF'
{
"applicationId": "PLACEHOLDER",
"farmerId": "GR987654321",
"status": "APPROVED",
"confirmedCategory": "YOUNG",
"taxCompliant": true,
"insuranceActive": true,
"rejectionCode": ""
}
EOF
)

TAX_JSON="${TAX_JSON//PLACEHOLDER/$APP_ID}"
TAX_ARG=$(echo "$TAX_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')

TAX_PRIVATE=$(echo -n "{\"applicationId\":\"${APP_ID}\",\"taxId\":\"987654321\",\"debtAmount\":0,\"clearanceDate\":\"2026-02-10T00:00:00Z\"}" | base64 | tr -d '\n')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=AAADEMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$AADE_TLS \
CORE_PEER_MSPCONFIGPATH=$AADE_MSP \
CORE_PEER_ADDRESS=localhost:8051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:8051 --tlsRootCertFiles $AADE_TLS \
--transient "{\"taxPrivate\":\"${TAX_PRIVATE}\"}" \
-c "{\"function\":\"ValidationContract:RecordTaxValidation\",\"Args\":[${TAX_ARG}]}" \
--waitForEvent
```
  
*Γιατί;* Το `confirmedCategory=YOUNG` διαβάζεται στο `AssessEligibility` για να εφαρμοστεί ο Young Farmer Bonus.

---


### 🔹 Βήμα 2.6 — AssessEligibility (OPEKEPE)

Ίδια εντολή με Σενάριο 1 (αλλαγμένο `APP_ID`). Το chaincode διαβάζει `confirmedCategory=YOUNG` και εφαρμόζει το supplement αυτόματα.

**Αυτόματος υπολογισμός:**

```
entitlementValuePerHa = 210 €/ha
eligibleHa = 4.9 ha
diffPct=0.02 → penaltyFactor=0.0
grossAmount = 4.9 × 210 = 1029 €
netAmount = 1029 €

Young Farmer Bonus (policy.YoungFarmerBonus):
bonusFactor = 0.25
bonusHa = min(4.9, maxHectares=90) = 4.9 ha
supplement = 4.9 × 210 × 0.25 = 257.25 €

finalAmount = 1029 + 257.25 = 1286.25 €
RequiresEscalation = false (1286 << 100000)
```


**Event:** `ELIGIBILITY_ASSESSED` → `{finalAmount=1286.25, excluded=false, requiresEscalation=false}`

Τα βήματα 2.7 έως 2.10 (EvaluateApprovalPolicy, FinalizeApprovalDecision, IssuePaymentOrder, RecordPaymentExecution) είναι **ίδια** με Σενάριο 1.


> **Τέλος Σεναρίου 2.** Ο νέος αγρότης έλαβε **1.286,25 €** (BISS + Young Farmer Supplement).


---
  
## 6️⃣ Σενάριο 3 — Tax Rejection (αίτηση REJECTED)

**Αγρότης:** `GR111222333` | Φορολογική οφειλή → REJECTED

**Αποτέλεσμα:** AssessEligibility → exclusion → FinalizeApprovalDecision → REJECTED

Ορισμός μεταβλητών:

```bash
FARMER_ID="GR111222333"
KAP="2023-2027"
```

---

### 🔹 Βήμα 3.1 — RegisterApplication + ValidateCompleteness

Ίδια εντολή με Σενάριο 1 (αλλαγμένο `farmerId`). Αποθήκευσε το `APP_ID`:
  
```bash
APP_JSON=$(cat <<'EOF'
{
"farmerId": "GR111222333",
"kapPeriod": "2023-2027",
"submissionYear": 2026,
"declaredParcels": [
{
"parcelId": "LPIS-THE-001",
"declaredHa": 2.0,
"cropCode": "W100",
"landUseType": "AC",
"eligibleSchemes": ["BISS"]
}
],
"requestedSchemes": ["BISS"],
"supportingDocsIpfs": []
}
EOF
)

APP_ARG=$(echo "$APP_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ApplicationContract:RegisterApplication\",\"Args\":[${APP_ARG}]}" \
--waitForEvent

  

# Πάρε APP_ID
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"AuditContract:QueryByFarmer\",\"Args\":[\"GR111222333\"]}"
APP_ID="<applicationId_από_query>"


# ValidateCompleteness
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ApplicationContract:ValidateCompleteness\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent
```

---

### 🔹 Βήμα 3.3α — RecordTaxValidation (AADE) — REJECTED

```bash
TAX_JSON=$(cat <<'EOF'
{
"applicationId": "PLACEHOLDER",
"farmerId": "GR111222333",
"status": "REJECTED",
"confirmedCategory": "PROFESSIONAL",
"taxCompliant": false,
"insuranceActive": false,
"rejectionCode": "TAX_DEBT_OUTSTANDING"
}
EOF
)

TAX_JSON="${TAX_JSON//PLACEHOLDER/$APP_ID}"
TAX_ARG=$(echo "$TAX_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')
TAX_PRIVATE=$(echo -n "{\"applicationId\":\"${APP_ID}\",\"taxId\":\"111222333\",\"debtAmount\":8500.0}" | base64 | tr -d '\n')
  

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=AAADEMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$AADE_TLS \
CORE_PEER_MSPCONFIGPATH=$AADE_MSP \
CORE_PEER_ADDRESS=localhost:8051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:8051 --tlsRootCertFiles $AADE_TLS \
--transient "{\"taxPrivate\":\"${TAX_PRIVATE}\"}" \
-c "{\"function\":\"ValidationContract:RecordTaxValidation\",\"Args\":[${TAX_ARG}]}" \
--waitForEvent
```

**State:** `VALIDATION::{APP_ID}::TAX` → `status=REJECTED, rejectionCode=TAX_DEBT_OUTSTANDING`

*Γιατί;* Το `status=REJECTED` δεν σταματά τη ροή εδώ — η αίτηση συνεχίζει. Η απόρριψη πραγματοποιείται στο `AssessEligibility` (βήμα 3.6).

---

### 🔹 Βήμα 3.3β — RecordRegionalLandValidation + 3.4 RecordLPISValidation + 3.5 CollectAuthorityValidations

Εκτελούνται **κανονικά** ακόμα και αν το TAX είναι REJECTED:

```bash
# Regional Land Validation — APPROVED κανονικά
LAND_JSON=$(cat <<'EOF'
{
"applicationId": "PLACEHOLDER",
"farmerId": "GR111222333",
"status": "APPROVED",
"declaredHa": 2.0,
"validatedHa": 2.0,
"hectareDiffPct": 0.0,
"rejectionCode": ""
}
EOF
)

LAND_JSON="${LAND_JSON//PLACEHOLDER/$APP_ID}"
LAND_ARG=$(echo "$LAND_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')
LAND_PRIVATE=$(echo -n "{\"applicationId\":\"${APP_ID}\",\"validatedParcels\":[{\"parcelId\":\"LPIS-THE-001\",\"declaredHa\":2.0,\"validatedHa\":2.0,\"coordinates\":[[22.9,40.6],[23.0,40.6],[23.0,40.7],[22.9,40.6]],\"overlapDetected\":false,\"eligibleSchemes\":[\"BISS\"]}]}" | base64 | tr -d '\n')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=RegionalMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$REG_TLS \
CORE_PEER_MSPCONFIGPATH=$REG_MSP \
CORE_PEER_ADDRESS=localhost:9051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:9051 --tlsRootCertFiles $REG_TLS \
--transient "{\"landPrivate\":\"${LAND_PRIVATE}\"}" \
-c "{\"function\":\"ValidationContract:RecordRegionalLandValidation\",\"Args\":[${LAND_ARG}]}" \
--waitForEvent

# LPIS Validation — OPEKEPE
LPIS_JSON="${LAND_JSON}" # ίδιο JSON
LPIS_ARG="$LAND_ARG"
  

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ValidationContract:RecordLPISValidation\",\"Args\":[${LPIS_ARG}]}" \
--waitForEvent

# CollectAuthorityValidations
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ValidationContract:CollectAuthorityValidations\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent
```

*Γιατί;* Το `CollectAuthorityValidations` ελέγχει μόνο αν **υπάρχουν** και τα δύο records (TAX + LAND), όχι αν είναι APPROVED. Η αξιολόγηση γίνεται στο επόμενο βήμα.

---

### 🔹 Βήμα 3.6 — AssessEligibility (OPEKEPE) → Exclusion

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"EligibilityContract:AssessEligibility\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent
```

**Αυτόματος υπολογισμός:**

```
taxVal.Status == REJECTED → exclusion cascade αμέσως
finalAmount = 0, excluded = true, requiresEscalation = false
```

**State:** `ELIGIBILITY::{APP_ID}` → `{excluded=true, finalAmount=0}`

**Event:** `ELIGIBILITY_ASSESSED` → `{finalAmount=0, excluded=true}`

---

### 🔹 Βήμα 3.8 — FinalizeApprovalDecision → REJECTED

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ApprovalContract:FinalizeApprovalDecision\",\"Args\":[\"${APP_ID}\",\"REJECTED\"]}" \
--waitForEvent
```

  

**State:** `DECISION::{APP_ID}` → ApprovalDecision (decision=REJECTED, rejectionCode=TAX_NON_COMPLIANT)

**State:** `APPLICATION::{APP_ID}` → `status=REJECTED`

**Event:** `APPLICATION_REJECTED` → `{rejectionCode="TAX_NON_COMPLIANT", rejectionReason="farmer is not tax compliant"}`


*Σημείωση:* Αν προσπαθήσεις να περάσεις `"APPROVED"` με `excluded=true`, το chaincode επιστρέφει: `cannot approve application: eligibility assessment marks it as excluded`.

> **Τέλος Σεναρίου 3.** Η αίτηση απορρίφθηκε. Δεν εκδίδεται payment order.

---

## 7️⃣ Σενάριο 4 — Escalation (FinalAmount > 100.000 €)

**Αγρότης:** `GR555666777` | 500 εκτάρια | PROFESSIONAL | Διαφορά: 1%

**Υπολογισμός:**

```
eligibleHa = min(500.0, 495.0) = 495 ha (1% diff → penaltyFactor=0.0)
grossAmount = 495 × 210 = 103.950 €
finalAmount = 103.950 €
RequiresEscalation = true (103.950 > threshold=100.000)
```

Απαιτεί AND(OpekepeMSP, MinistryMSP) για το `FinalizeApprovalDecision`.

Ορισμός μεταβλητών:

```bash
FARMER_ID="GR555666777"
KAP="2023-2027"
```

*Σημείωση:* Ο αγρότης GR555666777 πρέπει να έχει **≥500 ενεργά entitlements** για την περίοδο 2023-2027. Βεβαιώσου με το βήμα P.3 παραπάνω.

---

### 🔹 Βήμα 4.1 — RegisterApplication (OPEKEPE)

```bash
APP_JSON=$(cat <<'EOF'
{
"farmerId": "GR555666777",
"kapPeriod": "2023-2027",
"submissionYear": 2026,
"declaredParcels": [
{
"parcelId": "LPIS-MAC-001",
"declaredHa": 300.0,
"cropCode": "W100",
"landUseType": "AC",
"eligibleSchemes": ["BISS"]
},
{
"parcelId": "LPIS-MAC-002",
"declaredHa": 200.0,
"cropCode": "B100",
"landUseType": "AC",
"eligibleSchemes": ["BISS"]
}
],
"requestedSchemes": ["BISS"],
"supportingDocsIpfs": []
}
EOF
)

APP_ARG=$(echo "$APP_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \
peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ApplicationContract:RegisterApplication\",\"Args\":[${APP_ARG}]}" \
--waitForEvent
  

# Πάρε APP_ID
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode query -C $CH -n $SC \
-c '{"function":"AuditContract:QueryByFarmer","Args":["GR555666777"]}'
APP_ID="<applicationId_από_query>"
```


---


### 🔹 Βήματα 4.2 έως 4.6 — Validation + AssessEligibility

Τα βήματα ValidateCompleteness, RecordTaxValidation, RecordRegionalLandValidation, RecordLPISValidation, CollectAuthorityValidations εκτελούνται **κανονικά** — αντικατάστησε `farmerId` και εκτάρια ανάλογα:

```bash
# ValidateCompleteness
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ApplicationContract:ValidateCompleteness\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent

# Tax Validation (AADE) — APPROVED, PROFESSIONAL
TAX_JSON=$(cat <<'EOF'
{"applicationId":"PLACEHOLDER","farmerId":"GR555666777","status":"APPROVED","confirmedCategory":"PROFESSIONAL","taxCompliant":true,"insuranceActive":true,"rejectionCode":""}
EOF
)

TAX_JSON="${TAX_JSON//PLACEHOLDER/$APP_ID}"
TAX_ARG=$(echo "$TAX_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')
TAX_PRIVATE=$(echo -n "{\"applicationId\":\"${APP_ID}\",\"taxId\":\"555666777\",\"debtAmount\":0}" | base64 | tr -d '\n')

  

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=AAADEMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$AADE_TLS \
CORE_PEER_MSPCONFIGPATH=$AADE_MSP \
CORE_PEER_ADDRESS=localhost:8051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:8051 --tlsRootCertFiles $AADE_TLS \
--transient "{\"taxPrivate\":\"${TAX_PRIVATE}\"}" \
-c "{\"function\":\"ValidationContract:RecordTaxValidation\",\"Args\":[${TAX_ARG}]}" \
--waitForEvent

# Regional Land Validation — 495 ha, 1% diff
LAND_JSON=$(cat <<'EOF'
{"applicationId":"PLACEHOLDER","farmerId":"GR555666777","status":"APPROVED","declaredHa":500.0,"validatedHa":495.0,"hectareDiffPct":0.01,"rejectionCode":""}
EOF
)

LAND_JSON="${LAND_JSON//PLACEHOLDER/$APP_ID}"
LAND_ARG=$(echo "$LAND_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')
LAND_PRIVATE=$(echo -n "{\"applicationId\":\"${APP_ID}\",\"validatedParcels\":[]}" | base64 | tr -d '\n')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=RegionalMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$REG_TLS \
CORE_PEER_MSPCONFIGPATH=$REG_MSP \
CORE_PEER_ADDRESS=localhost:9051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:9051 --tlsRootCertFiles $REG_TLS \
--transient "{\"landPrivate\":\"${LAND_PRIVATE}\"}" \
-c "{\"function\":\"ValidationContract:RecordRegionalLandValidation\",\"Args\":[${LAND_ARG}]}" \
--waitForEvent


# LPIS Validation — OPEKEPE
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ValidationContract:RecordLPISValidation\",\"Args\":[${LAND_ARG}]}" \
--waitForEvent

# CollectAuthorityValidations
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \
peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"ValidationContract:CollectAuthorityValidations\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent

# AssessEligibility
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
-c "{\"function\":\"EligibilityContract:AssessEligibility\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent
```


**Event:** `ELIGIBILITY_ASSESSED` → `{finalAmount=103950, excluded=false, requiresEscalation=true}`

---

### 🔹 Βήμα 4.7 — EvaluateApprovalPolicy (query)

  

```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \
peer chaincode query \
-C $CH -n $SC \
-c "{\"function\":\"ApprovalContract:EvaluateApprovalPolicy\",\"Args\":[\"${APP_ID}\"]}"
```

**Αναμενόμενο αποτέλεσμα:** `true` — απαιτείται Ministry co-endorsement.

*Τι κάνει το backend;* Ο OPEKEPE backend επικοινωνεί με το Ministry backend και ζητά co-endorsement για την επόμενη transaction.

---

### 🔹 Βήμα 4.8 — FinalizeApprovalDecision (AND endorsement: OPEKEPE + Ministry)

**Endorsers:** ΚΑΙ `OpekepeMSP` ΚΑΙ `MinistryMSP` — η transaction πρέπει να φέρει υπογραφές και από τους δύο.


```bash
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \
peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
--peerAddresses localhost:10051 --tlsRootCertFiles $MIN_TLS \
-c "{\"function\":\"ApprovalContract:FinalizeApprovalDecision\",\"Args\":[\"${APP_ID}\",\"APPROVED\"]}" \
--waitForEvent
```

*Γιατί δύο `--peerAddresses`;* Το Fabric CLI στέλνει το proposal σε **και τους δύο peers** για υπογραφή. Αν λείπει ένας από τους δύο endorsers, ο committing peer θα απορρίψει την transaction (η endorsement policy δεν ικανοποιείται).

**State:** `DECISION::{APP_ID}` → `{decision=APPROVED, approvedAmount=103950, wasEscalated=true, secondaryEndorser="MinistryMSP"}`

**State:** `APPLICATION::{APP_ID}` → `status=APPROVED`

**Event:** `APPLICATION_APPROVED` → `{approvedAmount=103950, wasEscalated=true}`

---

### 🔹 Βήματα 4.9 + 4.10 — IssuePaymentOrder + RecordPaymentExecution


Ίδια με Σενάριο 1 (βήματα 1.9 + 1.10), με IBAN μεγάλης εκμετάλλευσης:

```bash
IBAN_PRIVATE=$(echo -n "{\"iban\":\"GR9601402480148002320016776\",\"bankName\":\"Εθνική Τράπεζα\",\"accountHolder\":\"Αγροτική Εταιρεία Μακεδονία ΑΕ\"}" | base64 | tr -d '\n')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:7051 --tlsRootCertFiles $OPEKEPE_TLS \
--transient "{\"paymentPrivate\":\"${IBAN_PRIVATE}\"}" \
-c "{\"function\":\"PaymentContract:IssuePaymentOrder\",\"Args\":[\"${APP_ID}\"]}" \
--waitForEvent

# RecordPaymentExecution — Bank
PAY_JSON=$(cat <<'EOF'
{"applicationId":"PLACEHOLDER","status":"EXECUTED","executedAmount":103950.0,"transactionRef":"NBG-TXN-2026-09876"}
EOF
)

PAY_JSON="${PAY_JSON//PLACEHOLDER/$APP_ID}"
PAY_ARG=$(echo "$PAY_JSON" | tr -d '\n' | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')

CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=BankMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$BANK_TLS \
CORE_PEER_MSPCONFIGPATH=$BANK_MSP \
CORE_PEER_ADDRESS=localhost:11051 \

peer chaincode invoke \
-o localhost:7050 --ordererTLSHostnameOverride orderer0.opekepe \
--tls --cafile $ORD_TLS \
-C $CH -n $SC \
--peerAddresses localhost:11051 --tlsRootCertFiles $BANK_TLS \
-c "{\"function\":\"PaymentContract:RecordPaymentExecution\",\"Args\":[${PAY_ARG}]}" \
--waitForEvent
```


> **Τέλος Σεναρίου 4.** Η μεγάλη εκμετάλλευση έλαβε **103.950 €** με Ministry co-endorsement.

---

## 8️⃣ Audit Queries (read-only — χωρίς orderer)


Αυτές οι εντολές δεν χρειάζονται orderer και δεν γράφουν state.

```bash
# Λίστα όλων των αιτήσεων με status APPROVED
CORE_PEER_TLS_ENABLED=true \
CORE_PEER_LOCALMSPID=OpekepeMSP \
CORE_PEER_TLS_ROOTCERT_FILE=$OPEKEPE_TLS \
CORE_PEER_MSPCONFIGPATH=$OPEKEPE_MSP \
CORE_PEER_ADDRESS=localhost:7051 \
peer chaincode query -C $CH -n $SC \
-c '{"function":"AuditContract:QueryApplicationsByStatus","Args":["APPROVED"]}'
  
# Λίστα αιτήσεων συγκεκριμένου αγρότη
peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"AuditContract:QueryByFarmer\",\"Args\":[\"${FARMER_ID}\"]}"

# Αιτήσεις για συγκεκριμένο καθεστώς ΚΑΠ (CouchDB rich query)
peer chaincode query -C $CH -n $SC \
-c '{"function":"AuditContract:QueryByScheme","Args":["BISS"]}'

# Πλήρες blockchain ιστορικό αίτησης (όλες οι αλλαγές status)
peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"AuditContract:GetApplicationHistory\",\"Args\":[\"${APP_ID}\"]}"

# Snapshot validations (tax + land)
peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"AuditContract:GetValidationAuditTrail\",\"Args\":[\"${APP_ID}\"]}"

# Τελικό ποσό επιδότησης
peer chaincode query -C $CH -n $SC \
-c "{\"function\":\"EligibilityContract:CalculateEligibleAmount\",\"Args\":[\"${APP_ID}\"]}"
```

---

## 9️⃣ State Keys — Χάρτης World State

Μετά από ολοκληρωμένο Happy Path (`APP_ID = abc123...`):

```
APPLICATION::abc123... → status=PAYMENT_COMPLETE
VALIDATION::abc123...::TAX → status=APPROVED
VALIDATION::abc123...::LAND_REGIONAL → ενδιάμεση εγγραφή Περιφέρειας
VALIDATION::abc123...::LAND → status=APPROVED, validatedHa=4.9
ELIGIBILITY::abc123... → finalAmount=1029, excluded=false
DECISION::abc123... → decision=APPROVED, approvedAmount=1029
PAYMENT_ORDER::abc123... → status=EXECUTED
PAYMENT_RECORD::abc123... → status=EXECUTED, transactionRef=ALPHA-TXN-2026-00123
```

**Private Data Collections (ορατά μόνο στα συμμετέχοντα orgs):**

```
opekepe-aade-collection → TAX_PRIVATE::abc123... (OPEKEPE + AADE)
opekepe-regional-collection → LAND_PRIVATE::abc123... (OPEKEPE + Regional)
opekepe-bank-collection → PAYMENT_PRIVATE::abc123... (OPEKEPE + Bank)
```

**Composite Indexes:**

```
appByFarmer~GR123456789~2026~abc123... → 0x00
appByStatus~PAYMENT_COMPLETE~2026~abc123... → 0x00
payByStatus~EXECUTED~abc123... → 0x00
```

---

  

## 🔟 Event Timeline

```
APPLICATION_SUBMITTED ← RegisterApplication (OPEKEPE)
APPLICATION_COMPLETE ← ValidateCompleteness (OPEKEPE)
│

├── TAX_VALIDATED ← RecordTaxValidation (AADE) ──────────┐

│ │ παράλληλα

├── REGIONAL_LAND_VALIDATED ← RecordRegionalLandValidation (Regional) ──────┘

│

LAND_VALIDATED ← RecordLPISValidation (OPEKEPE)
ALL_VALIDATIONS_COMPLETE ← CollectAuthorityValidations (OPEKEPE)
ELIGIBILITY_ASSESSED ← AssessEligibility (OPEKEPE)
APPLICATION_APPROVED | REJECTED← FinalizeApprovalDecision (OPEKEPE [+Ministry])
PAYMENT_ORDER_ISSUED ← IssuePaymentOrder (OPEKEPE)
PAYMENT_COMPLETED | FAILED ← RecordPaymentExecution (Bank)

```

---

## 1️⃣1️⃣ KAP Penalty Reference (από policy CAP-2026-v1)

| Διαφορά δηλωμένων vs. επαληθευμένων εκτ. | penaltyFactor | Αποτέλεσμα |

|---|---|---| 
| ≤ 3% | 0.0 | Καμία ποινή — πλήρες BES |
| ≤ 20% | 0.5 | BES × (1 − 0.5) = 50% |
| ≤ 50% | 1.0 | BES × (1 − 1.0) = 0 € (πλήρης ποινή) |
| ≤ 100% | −1 | Αποκλεισμός (excluded=true) |

  

*Πηγή:* `network/policies/cap-2026-v1.json` → `penaltyRules`

---

  

## 1️⃣2️⃣ Σφάλματα και Αντιμετώπιση


| Σφάλμα | Αιτία | Λύση |

|---|---|---|

| `only OpekepeMSP can register applications, got AAADEMSP` | Λάθος `CORE_PEER_LOCALMSPID` ή λάθος `CORE_PEER_MSPCONFIGPATH` | Βεβαιώσου ότι χρησιμοποιείς τα σωστά env vars για κάθε org |

| `application X must be UNDER_VALIDATION` | Η `ValidateCompleteness` δεν εκτελέστηκε ή αποτύχε | Έλεγξε status με `GetApplicationStatus` |

| `LAND_REGIONAL validation not found` | `RecordLPISValidation` πριν `RecordRegionalLandValidation` | Σεβάσου τη σειρά: Regional → LPIS |

| `transient key 'taxPrivate' is required` | Λείπει το `--transient` flag | Πρόσθεσε `--transient "{\"taxPrivate\":\"...\"}"` |

| `transient key 'paymentPrivate' is required` | Λείπει IBAN από transient | Πρόσθεσε `--transient "{\"paymentPrivate\":\"...\"}"` |

| `no active policy configured` | `policy-chaincode` δεν έχει policy | Τρέξε `PolicyContract:CreatePolicy` |

| `application X must be APPROVED to issue a payment order` | Λείπει βήμα FinalizeApprovalDecision | Ολοκλήρωσε πρώτα FinalizeApprovalDecision |

| `cannot approve application: eligibility assessment marks it as excluded` | AssessEligibility έβαλε excluded=true | Δεν μπορεί να εγκριθεί — μόνο REJECTED |

| `rich query failed` | LevelDB αντί CouchDB | Βεβαιώσου ότι το docker-compose χρησιμοποιεί `CORE_LEDGER_STATE_STATEDATABASE=CouchDB` |

| `endorsement failure` για FinalizeApprovalDecision | Escalation αλλά λείπει το `--peerAddresses localhost:10051` | Πρόσθεσε Ministry peer address (βήμα 4.8) |


---
  

## 1️⃣3️⃣ Helper Script — `setup_subsidy_env.sh`
  

```bash
#!/usr/bin/env bash
# ---------------------------------------------------------------
# OPEKEPE-HLF subsidy-chaincode environment bootstrap
# Χρήση: source ./setup_subsidy_env.sh
# ---------------------------------------------------------------

export NET="/home/papadooo/Desktop/OPEKEPE-HLF/network"
export FABRIC_CFG_PATH="$NET"
export CH="subsidychannel"
export SC="subsidy-chaincode"

# Orderer TLS
export ORD_TLS="$NET/organizations/opekepeMSP/orderers/orderer0.opekepe/tls/ca.crt"


# MSP Config paths
export OPEKEPE_MSP="$NET/organizations/opekepeMSP/users/Admin@opekepe/msp"
export AADE_MSP="$NET/organizations/aaadeMSP/users/Admin@aade/msp"
export REG_MSP="$NET/organizations/regionalMSP/users/Admin@regional/msp"
export MIN_MSP="$NET/organizations/ministryMSP/users/Admin@ministry/msp"
export BANK_MSP="$NET/organizations/bankMSP/users/Admin@bank/msp"

# TLS Root Certs
export OPEKEPE_TLS="$NET/organizations/opekepeMSP/peers/peer0.opekepe/tls/ca.crt"
export AADE_TLS="$NET/organizations/aaadeMSP/peers/peer0.aade/tls/ca.crt"
export REG_TLS="$NET/organizations/regionalMSP/peers/peer0.regional/tls/ca.crt"
export MIN_TLS="$NET/organizations/ministryMSP/peers/peer0.ministry/tls/ca.crt"
export BANK_TLS="$NET/organizations/bankMSP/peers/peer0.bank/tls/ca.crt"

echo "✓ Subsidy chaincode environment loaded"
echo " Channel: $CH"
echo " Chaincode: $SC"
echo " Orderer TLS: $ORD_TLS"
```

Εκτέλεση: `source ./setup_subsidy_env.sh`

---

*Όλα τα paths αντιστοιχούν στη δομή του repo στο `/home/papadooo/Desktop/OPEKEPE-HLF`. Τα `FARMER_ID` και `APP_ID` πρέπει να αντικατασταθούν με τιμές από το τρέχον περιβάλλον.*