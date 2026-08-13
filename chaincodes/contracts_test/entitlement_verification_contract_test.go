// Adversarial + happy-path coverage for entitlement-chaincode
// EntitlementVerificationContract (the three authority-gated verification writes).
// Covers impersonation (each write is locked to exactly one MSP), input tampering
// (bad status enum), unauthorized transitions (writing against a terminal request),
// the LPIS "regional-first" precondition, and PDC transient persistence.
package chaincodes_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

const reqID = "800000001_2023-2027"

// seedSubmittedRequest registers the farmer and submits a request, leaving it in
// SUBMITTED status, and returns a context (shared ledger) plus its stub.
func seedSubmittedRequest(t *testing.T) (*contractapi.TransactionContext, *mocks.Stub) {
	t.Helper()
	ctx, stub := ctxStub("OpekepeMSP")
	seedFarmer(t, ctx, "800000001")
	openEntCampaign(t, ctx)
	if err := (&contracts.EntitlementRequestContract{}).SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001"))); err != nil {
		t.Fatalf("seed submit: %v", err)
	}
	// Close the window (advances the clock past the deadline) so verifications — which
	// require a CLOSED campaign — are permitted, mirroring the real deferred flow.
	closeEntCampaign(t, ctx)
	return ctx, stub
}

func farmerVerif(status localmodels.VerificationStatus) localmodels.FarmerVerification {
	return localmodels.FarmerVerification{
		RequestID:    reqID,
		FarmerID:     "800000001",
		Status:       status,
		TaxCompliant: status == localmodels.VerificationApproved,
	}
}

// forceRequestStatus rewrites the stored request's status field, simulating a
// request that has already reached a terminal state by another path.
func forceRequestStatus(t *testing.T, stub *mocks.Stub, status localmodels.RequestStatus) {
	t.Helper()
	key := localmodels.PrefixEntitlementRequest + "::800000001::2023-2027"
	var req map[string]any
	if err := json.Unmarshal(stub.State[key], &req); err != nil {
		t.Fatalf("decode stored request: %v", err)
	}
	req["status"] = string(status)
	b, _ := json.Marshal(req)
	stub.State[key] = b
}

func TestRecordFarmerVerification_Valid(t *testing.T) {
	base, stub := seedSubmittedRequest(t)
	aade := mustCtxFrom(base, "AAADEMSP")
	stub.Transient["tax_private"] = []byte(`{"income":42000,"amka":"01019000123"}`)

	c := &contracts.EntitlementVerificationContract{}
	if err := c.RecordFarmerVerification(aade, toJSON(t, farmerVerif(localmodels.VerificationApproved))); err != nil {
		t.Fatalf("RecordFarmerVerification() error: %v", err)
	}
	if stub.State[localmodels.PrefixVerification+"::"+reqID+"::"+localmodels.VerifSuffixFarmer] == nil {
		t.Error("FARMER verification record not stored")
	}
	// The sensitive tax payload must land in the AADE private collection, not public state.
	if stub.PrivateData[localmodels.CollectionAADE]["ENT_PRIVATE::"+reqID+"::TAX"] == nil {
		t.Error("private tax data not written to AADE collection")
	}
	if stub.Events[localmodels.EventFarmerVerified] == nil {
		t.Error("FARMER_VERIFIED event not emitted")
	}
}

func TestRecordFarmerVerification_WrongMSPRejected(t *testing.T) {
	// IMPERSONATION: only AAADEMSP may record the tax verification.
	for _, msp := range []string{"OpekepeMSP", "RegionalMSP", "FarmersMSP"} {
		t.Run(msp, func(t *testing.T) {
			base, _ := seedSubmittedRequest(t)
			c := &contracts.EntitlementVerificationContract{}
			err := c.RecordFarmerVerification(mustCtxFrom(base, msp), toJSON(t, farmerVerif(localmodels.VerificationApproved)))
			if err == nil || !strings.Contains(err.Error(), "only AAADEMSP") {
				t.Fatalf("%s error = %v, want substring %q", msp, err, "only AAADEMSP")
			}
		})
	}
}

func TestRecordFarmerVerification_InvalidStatusRejected(t *testing.T) {
	// TAMPERING: status must be APPROVED or REJECTED — anything else is refused.
	base, _ := seedSubmittedRequest(t)
	c := &contracts.EntitlementVerificationContract{}
	err := c.RecordFarmerVerification(mustCtxFrom(base, "AAADEMSP"), toJSON(t, farmerVerif("PENDING")))
	if err == nil || !strings.Contains(err.Error(), "status must be APPROVED or REJECTED") {
		t.Fatalf("error = %v, want substring %q", err, "status must be APPROVED or REJECTED")
	}
}

func TestRecordFarmerVerification_TerminalRequestRejected(t *testing.T) {
	// UNAUTHORIZED STATE TRANSITION: no verification may be recorded against a request
	// that has already reached a terminal (COMPLETED/REJECTED) status.
	base, stub := seedSubmittedRequest(t)
	forceRequestStatus(t, stub, localmodels.RequestCompleted)
	c := &contracts.EntitlementVerificationContract{}
	err := c.RecordFarmerVerification(mustCtxFrom(base, "AAADEMSP"), toJSON(t, farmerVerif(localmodels.VerificationApproved)))
	if err == nil || !strings.Contains(err.Error(), "terminal status") {
		t.Fatalf("error = %v, want substring %q", err, "terminal status")
	}
}

func TestRecordRegionalLandData_ValidAndWrongMSP(t *testing.T) {
	land := map[string]any{"requestId": reqID, "farmerId": "800000001", "eligibleHa": 5.5, "parcelCount": 2}

	// IMPERSONATION: only RegionalMSP may record land data.
	base, stub := seedSubmittedRequest(t)
	c := &contracts.EntitlementVerificationContract{}
	if err := c.RecordRegionalLandData(mustCtxFrom(base, "AAADEMSP"), toJSON(t, land)); err == nil || !strings.Contains(err.Error(), "only RegionalMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only RegionalMSP")
	}

	// Happy path + PDC.
	reg := mustCtxFrom(base, "RegionalMSP")
	stub.Transient["land_private"] = []byte(`{"geojson":"..."}`)
	if err := c.RecordRegionalLandData(reg, toJSON(t, land)); err != nil {
		t.Fatalf("RecordRegionalLandData() error: %v", err)
	}
	if stub.State[localmodels.PrefixVerification+"::"+reqID+"::"+localmodels.VerifSuffixLandRegional] == nil {
		t.Error("LAND_REGIONAL record not stored")
	}
	if stub.PrivateData[localmodels.CollectionRegional]["ENT_PRIVATE::"+reqID+"::LAND"] == nil {
		t.Error("private land data not written to Regional collection")
	}
}

func TestRecordLPISConfirmation_RequiresRegionalFirst(t *testing.T) {
	// STATE PRECONDITION: OPEKEPE's final LPIS confirmation must fail if the Regional
	// intermediate land record isn't present yet.
	base, _ := seedSubmittedRequest(t)
	lpis := map[string]any{"requestId": reqID, "farmerId": "800000001", "status": "APPROVED", "eligibleHa": 5.5, "parcelCount": 2}
	c := &contracts.EntitlementVerificationContract{}
	err := c.RecordLPISConfirmation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, lpis))
	if err == nil || !strings.Contains(err.Error(), "RecordRegionalLandData must be called first") {
		t.Fatalf("error = %v, want substring %q", err, "RecordRegionalLandData must be called first")
	}
}

func TestRecordLPISConfirmation_ValidAndWrongMSP(t *testing.T) {
	base, stub := seedSubmittedRequest(t)
	c := &contracts.EntitlementVerificationContract{}
	// Regional writes its intermediate record first.
	land := map[string]any{"requestId": reqID, "farmerId": "800000001", "eligibleHa": 5.5, "parcelCount": 2}
	if err := c.RecordRegionalLandData(mustCtxFrom(base, "RegionalMSP"), toJSON(t, land)); err != nil {
		t.Fatalf("regional seed: %v", err)
	}

	lpis := map[string]any{"requestId": reqID, "farmerId": "800000001", "status": "APPROVED", "eligibleHa": 5.5, "parcelCount": 2}
	// IMPERSONATION: only OpekepeMSP may record the final LPIS confirmation.
	if err := c.RecordLPISConfirmation(mustCtxFrom(base, "RegionalMSP"), toJSON(t, lpis)); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only OpekepeMSP")
	}

	// Happy path.
	if err := c.RecordLPISConfirmation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, lpis)); err != nil {
		t.Fatalf("RecordLPISConfirmation() error: %v", err)
	}
	if stub.State[localmodels.PrefixVerification+"::"+reqID+"::"+localmodels.VerifSuffixLand] == nil {
		t.Error("final LAND verification record not stored")
	}
	if stub.Events[localmodels.EventLandVerified] == nil {
		t.Error("LAND_VERIFIED event not emitted")
	}
}
