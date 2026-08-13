// Adversarial + happy-path coverage for entitlement-chaincode
// EntitlementAllocationContract.ApproveNationalAllocation — the single serial
// writer that finalizes a request. Covers impersonation (MinistryMSP-only),
// the "both verifications required" precondition, the rejected-verification
// negative path, replay idempotency, and the cross-chaincode policy read (stubbed
// via the mock's InvokeChaincodeFunc).
package chaincodes_test

import (
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// stubActivePolicy makes InvokeChaincode("policy-chaincode", ...) return the shared
// basePolicy, so getActivePolicy resolves during allocation.
func stubActivePolicy(t *testing.T, stub *mocks.Stub) {
	t.Helper()
	policyJSON := marshal(t, basePolicy("CAP-2026-v1"))
	stub.InvokeChaincodeFunc = func(name string, args [][]byte, channel string) *peer.Response {
		return &peer.Response{Status: 200, Payload: []byte(policyJSON)}
	}
}

// recordBothVerifications drives FARMER (AADE) + LAND (Regional→OPEKEPE) verifications
// to the given statuses on a submitted request, so allocation can finalize.
func recordBothVerifications(t *testing.T, base *contractapi.TransactionContext, farmerStatus, landStatus localmodels.VerificationStatus) {
	t.Helper()
	vc := &contracts.EntitlementVerificationContract{}
	if err := vc.RecordFarmerVerification(mustCtxFrom(base, "AAADEMSP"), toJSON(t, farmerVerif(farmerStatus))); err != nil {
		t.Fatalf("record farmer verif: %v", err)
	}
	land := map[string]any{"requestId": reqID, "farmerId": "800000001", "eligibleHa": 5.5, "parcelCount": 2}
	if err := vc.RecordRegionalLandData(mustCtxFrom(base, "RegionalMSP"), toJSON(t, land)); err != nil {
		t.Fatalf("record regional land: %v", err)
	}
	lpis := map[string]any{"requestId": reqID, "farmerId": "800000001", "status": string(landStatus), "eligibleHa": 5.5, "parcelCount": 2}
	if err := vc.RecordLPISConfirmation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, lpis)); err != nil {
		t.Fatalf("record LPIS: %v", err)
	}
}

func TestApproveNationalAllocation_WrongMSPRejected(t *testing.T) {
	// IMPERSONATION: only MinistryMSP may approve a national allocation.
	base, _ := seedSubmittedRequest(t)
	c := &contracts.EntitlementAllocationContract{}
	for _, msp := range []string{"OpekepeMSP", "AAADEMSP", "FarmersMSP"} {
		if _, err := c.ApproveNationalAllocation(mustCtxFrom(base, msp), reqID); err == nil || !strings.Contains(err.Error(), "only MinistryMSP") {
			t.Fatalf("%s error = %v, want substring %q", msp, err, "only MinistryMSP")
		}
	}
}

func TestApproveNationalAllocation_RequiresBothVerifications(t *testing.T) {
	// PRECONDITION: allocation before both verifications exist is a benign error
	// (the event that will re-trigger it hasn't happened yet).
	base, _ := seedSubmittedRequest(t)
	c := &contracts.EntitlementAllocationContract{}
	if _, err := c.ApproveNationalAllocation(mustCtxFrom(base, "MinistryMSP"), reqID); err == nil || !strings.Contains(err.Error(), "both verifications not yet recorded") {
		t.Fatalf("error = %v, want substring %q", err, "both verifications not yet recorded")
	}
}

func TestApproveNationalAllocation_RejectedVerificationRejectsRequest(t *testing.T) {
	// NEGATIVE PATH: if either authority REJECTED, the request is finalized REJECTED
	// with zero entitlements allocated — no bypass of a failed check.
	base, stub := seedSubmittedRequest(t)
	recordBothVerifications(t, base, localmodels.VerificationRejected, localmodels.VerificationApproved)
	c := &contracts.EntitlementAllocationContract{}
	n, err := c.ApproveNationalAllocation(mustCtxFrom(base, "MinistryMSP"), reqID)
	if err != nil {
		t.Fatalf("ApproveNationalAllocation() error: %v", err)
	}
	if n != 0 {
		t.Errorf("allocated %d, want 0 for a rejected verification", n)
	}
	if stub.State[localmodels.PrefixAllocation+"::"+reqID] != nil {
		t.Error("an allocation record was written despite a rejected verification")
	}
}

func TestApproveNationalAllocation_HappyPathAndReplay(t *testing.T) {
	base, stub := seedSubmittedRequest(t)
	recordBothVerifications(t, base, localmodels.VerificationApproved, localmodels.VerificationApproved)
	stubActivePolicy(t, stub)

	c := &contracts.EntitlementAllocationContract{}
	n, err := c.ApproveNationalAllocation(mustCtxFrom(base, "MinistryMSP"), reqID)
	if err != nil {
		t.Fatalf("ApproveNationalAllocation() error: %v", err)
	}
	// declared 6.0 (4.2+1.8 parcels) vs official 5.5 → over-declared by (6.0-5.5)/5.5
	// = 9.09%, in the policy's (0.03, 0.2] tier → 50% penalty. base = floor(min(6.0,5.5)
	// × (1-0.5)) = floor(2.75) = 2. PROFESSIONAL farmer → no bonus.
	if n != 2 {
		t.Errorf("allocated = %d, want 2 (5.5 eligible ha × 50%% over-declaration penalty, no young bonus)", n)
	}
	if stub.State[localmodels.PrefixAllocation+"::"+reqID] == nil {
		t.Error("allocation record not stored")
	}
	if stub.Events[localmodels.EventNationalAllocationApproved] == nil {
		t.Error("NATIONAL_ALLOCATION_APPROVED event not emitted")
	}

	// REPLAY: a second approval on the now-ALLOCATED request must be refused.
	if _, err := c.ApproveNationalAllocation(mustCtxFrom(base, "MinistryMSP"), reqID); err == nil || !strings.Contains(err.Error(), "already allocated") {
		t.Fatalf("replay error = %v, want substring %q", err, "already allocated")
	}
}
