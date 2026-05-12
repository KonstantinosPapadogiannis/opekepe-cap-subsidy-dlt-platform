# OPEKEPE-HLF — Roadmap Υλοποίησης

> Λεπτομέρειες για κάθε plan: βλ. [memory.md](memory.md)

---

## PLAN 1 — Data Models `[ DONE ]`
> `chaincode/entitlement-chaincode/models/` · `chaincode/subsidy-chaincode/models/` · `chaincode/models/`

- [x] entitlement models: `entitlement_request.go`, `verifications.go`, `allocation.go`, `entitlement.go`, `events.go`
- [x] subsidy models: `application.go`, `farmer.go`, `farm.go`, `validation.go`, `eligibility.go`, `approval.go`, `payment.go`, `events.go`
- [x] shared policy model: `chaincode/models/policy.go` (EligibilityPolicy structs — βλ. §4.3)
- [x] `collections_config.json` για κάθε chaincode
- [x] `go build ./...` ✓

---

## PLAN 2 — Chaincode Skeleton `[ TODO ]`
> `chaincode/`

- [ ] Αλλαγή `go.mod` module name → `github.com/opekepe/chaincode`
- [ ] Προσθήκη `fabric-contract-api-go/v2 v2.0.0` dependency
- [ ] Stub contracts: 6 για entitlement-chaincode + 7 για subsidy-chaincode (συμπ. `policy_contract.go`)
- [ ] `engine/policy_engine.go` + `engine/penalty_calculator.go` (stubs)
- [ ] `go build ./...` ✓

---

## PLAN 3 — Fabric Network Configuration `[ TODO ]`
> `network/`

- [ ] `configtx.yaml` — 6 orgs, SmartBFT (f=1, quorum=3), channel `subsidychannel`
- [ ] `docker-compose.yaml` — 6 peers + CouchDB, 4 orderers, 5 CAs
- [ ] `.env` — ports, paths, image versions
- [ ] `scripts/network.sh` — up / down / createChannel / joinChannel / deployCC
- [ ] `scripts/crypto-config.sh` — MSP generation, CA enrollment
- [ ] Verify: `./network.sh up` → όλα τα containers running ✓

---

## PLAN 4 — Chaincode Implementation: Entitlement `[ TODO ]`
> `chaincode/entitlement-chaincode/`

- [ ] `EntitlementRequestContract` — SubmitEntitlementRequest
- [ ] `EntitlementVerificationContract` — RecordFarmerVerification, **RecordRegionalLandData** (Regional endorses), **RecordLPISConfirmation** (OPEKEPE endorses)
- [ ] `EntitlementAllocationContract` — ApproveNationalAllocation + **LoadActivePolicy()** (bonus rates)
- [ ] `EntitlementIssuanceContract` — IssueEntitlements
- [ ] `EntitlementTransferContract` — TransferEntitlement
- [ ] `EntitlementQueryContract` — GetFarmerEntitlements, GetEntitlementHistory
- [ ] Unit tests για κάθε contract
- [ ] Deploy: package → install → approve (5 orgs) → commit

---

## PLAN 5 — Chaincode Implementation: Subsidy `[ TODO ]`
> `chaincode/subsidy-chaincode/`

- [ ] `ApplicationContract` — RegisterApplication, ValidateCompleteness, CancelApplication
- [ ] `ValidationContract` — RecordTaxValidation, **RecordRegionalLandValidation** (Regional endorses), **RecordLPISValidation** (OPEKEPE endorses), CollectAuthorityValidations
- [ ] `PolicyContract` — **UpdateEligibilityPolicy** (AND MinistryMSP+OpekepeMSP), GetActivePolicy
- [ ] `engine/policy_engine.go` — LoadActivePolicy, ApplyPenalty, IsEligibleFarmerCategory
- [ ] `EligibilityContract` — AssessEligibility (cross-chaincode call) + CalculateEligibleAmount (**dynamic policy**)
- [ ] `ApprovalContract` — EvaluateApprovalPolicy, FinalizeApprovalDecision (escalation threshold από policy)
- [ ] `PaymentContract` — IssuePaymentOrder, RecordPaymentExecution
- [ ] `AuditContract` — queries (GetHistoryForKey, CouchDB rich queries)
- [ ] Unit tests + policy update scenarios
- [ ] Deploy + seed CAP-2026-v1 policy on-chain (`policies/scripts/upload-policy.sh`)

---

## PLAN 6 — Backend Services `[ TODO ]`
> `backends/`

- [ ] **OPEKEPE**: REST API (`/api/applications`, `/api/entitlements`, `/api/admin`) + orchestration + **Mock ΛΠΙΣ** (verifyParcelLPIS, getOfficialHectares, detectOverlaps)
- [ ] **AADE**: event listener + Mock Tax System (checkTaxCompliance, getFarmerCategory, verifyFarmerRegistry)
- [ ] **Regional**: event listener + **Mock Regional Land DB** (verifyParcel, getEligibleHectares, getLandCategory — περιφερειακά αρχεία, ανεξάρτητα από ΛΠΙΣ)
- [ ] **Ministry**: event listener + Mock National Reserve (checkAvailability, getEntitlementValue, getBonusRate)
- [ ] **Bank**: event listener + Mock Core Banking (validateIBAN, executePayment)
- [ ] Καθάρισμα `backends/ministry/go.mod` (αφαίρεση gRPC deps)
- [ ] Mock data: 3 αγρότες (PROFESSIONAL / YOUNG / rejection scenario)

---

## PLAN 7 — dApp + Wallet Extension `[ TODO ]`
> `dapp/` · `wallet-extension/`

- [ ] **Chrome Extension (MV3)**: Web Crypto API key pair (ECDSA P-256), IndexedDB storage, signing
- [ ] **Enrollment & Login flow** (πριν το Farmer Portal)
- [ ] **Farmer Portal** (`/farmer`): υποβολή αίτησης, IPFS upload, status tracking + timeline
- [ ] **Admin Portal** (`/admin`): OPEKEPE — διαχείριση αιτήσεων, escalations
- [ ] **Observer Interface** (`/observer`): EU Observer — read-only audit

---

## PLAN 8 — Integration & Testing `[ TODO ]`
> E2E — σύνδεση dApp με real OPEKEPE backend

- [ ] Happy Path BES (PROFESSIONAL farmer)
- [ ] Happy Path με penalty (15% διαφορά εκταρίων)
- [ ] YOUNG farmer με bonus entitlements
- [ ] Tax validation failure → rejection
- [ ] Escalation (ποσό > threshold) → Ministry endorsement
- [ ] Payment failure → reprocess
- [ ] EU Observer audit query
- [ ] **Policy update scenario**: νέα policy → verify ότι τα νέα rules εφαρμόζονται

---

## PLAN 9 — Demo Preparation `[ TODO ]`
> `scripts/` · `governance/` · `policies/`

- [ ] Seed script: 3 test farmers με pre-enrolled identities
- [ ] `policies/cap-2026/eligibility.yaml` + `upload-policy.sh`
- [ ] `governance/approved-policies/CAP-2026-v1.json`
- [ ] Demo script: network up → backends → dApp → full flow demo
- [ ] `README.md`, `ARCHITECTURE.md`

---

## Σύνοψη

| Plan | Περιγραφή | Status |
|---|---|---|
| 1 | Data Models (Go structs) | DONE ✓ |
| 2 | Chaincode Skeleton (compile-ready) | TODO |
| 3 | Fabric Network Config (Docker, configtx) | TODO |
| 4 | Entitlement Chaincode (business logic) | TODO |
| 5 | Subsidy Chaincode + Policy Engine | TODO |
| 6 | Backend Services (5 orgs) | TODO |
| 7 | dApp + Chrome Wallet Extension | TODO |
| 8 | Integration & E2E Testing | TODO |
| 9 | Demo Preparation | TODO |
