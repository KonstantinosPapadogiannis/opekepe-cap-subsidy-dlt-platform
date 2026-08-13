// Coverage for entitlement-chaincode EntitlementIssuanceContract.IssueEntitlements
// and EntitlementQueryContract (GetFarmerEntitlements, GetEntitlementHistory).
// IssueEntitlements has no in-chaincode MSP gate (access is enforced by the AND(...)
// endorsement policy), so its adversarial surface is state-transition guards: it
// must refuse a request that isn't ALLOCATED, and must be replay-safe once COMPLETED.
package chaincodes_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// driveToAllocated runs submit → both verifications APPROVED → allocate, leaving the
// request in ALLOCATED status with an allocation record ready for issuance.
func driveToAllocated(t *testing.T) (*contractapi.TransactionContext, int) {
	t.Helper()
	base, stub := seedSubmittedRequest(t)
	recordBothVerifications(t, base, localmodels.VerificationApproved, localmodels.VerificationApproved)
	stubActivePolicy(t, stub)
	n, err := (&contracts.EntitlementAllocationContract{}).ApproveNationalAllocation(mustCtxFrom(base, "MinistryMSP"), reqID)
	if err != nil {
		t.Fatalf("drive allocate: %v", err)
	}
	return base, n
}

func TestIssueEntitlements_NotAllocatedRejected(t *testing.T) {
	// STATE TRANSITION: issuance is only valid from ALLOCATED. A freshly SUBMITTED
	// request must be refused (no minting entitlements that were never allocated).
	base, _ := seedSubmittedRequest(t)
	err := (&contracts.EntitlementIssuanceContract{}).IssueEntitlements(mustCtxFrom(base, "OpekepeMSP"), reqID)
	if err == nil || !strings.Contains(err.Error(), "must be ALLOCATED before issuance") {
		t.Fatalf("error = %v, want substring %q", err, "must be ALLOCATED before issuance")
	}
}

func TestIssueEntitlements_EmptyRequestIDRejected(t *testing.T) {
	base, _ := seedSubmittedRequest(t)
	if err := (&contracts.EntitlementIssuanceContract{}).IssueEntitlements(mustCtxFrom(base, "OpekepeMSP"), ""); err == nil || !strings.Contains(err.Error(), "requestId is required") {
		t.Fatalf("error = %v, want substring %q", err, "requestId is required")
	}
}

func TestIssueEntitlements_HappyPathAndReplay(t *testing.T) {
	base, allocated := driveToAllocated(t)
	stub := base.GetStub().(interface {
		GetState(string) ([]byte, error)
	})

	ic := &contracts.EntitlementIssuanceContract{}
	if err := ic.IssueEntitlements(mustCtxFrom(base, "OpekepeMSP"), reqID); err != nil {
		t.Fatalf("IssueEntitlements() error: %v", err)
	}

	// One Entitlement object per allocated count, plus the aggregate summary.
	qc := &contracts.EntitlementQueryContract{}
	summary, err := qc.GetFarmerEntitlements(base, "800000001", "2023-2027")
	if err != nil {
		t.Fatalf("GetFarmerEntitlements() error: %v", err)
	}
	if summary.TotalCount != allocated || summary.ActiveCount != allocated {
		t.Errorf("summary counts = total %d/active %d, want %d/%d", summary.TotalCount, summary.ActiveCount, allocated, allocated)
	}

	// The request must now be COMPLETED, making issuance replay-safe.
	reqBytes, _ := stub.GetState(localmodels.PrefixEntitlementRequest + "::800000001::2023-2027")
	var req map[string]any
	_ = json.Unmarshal(reqBytes, &req)
	if req["status"] != string(localmodels.RequestCompleted) {
		t.Errorf("request status = %v, want COMPLETED", req["status"])
	}

	// REPLAY: re-issuing must fail because status is no longer ALLOCATED.
	if err := ic.IssueEntitlements(mustCtxFrom(base, "OpekepeMSP"), reqID); err == nil || !strings.Contains(err.Error(), "must be ALLOCATED before issuance") {
		t.Fatalf("replay error = %v, want substring %q", err, "must be ALLOCATED before issuance")
	}
}

func TestQueryEntitlementRequests(t *testing.T) {
	// Rich-query listing that backs the aade/regional entitlement-verification
	// screens. Seed one SUBMITTED request; the query must return it (all + by-status),
	// and return an empty array (not error) for a status with no matches.
	base, _ := seedSubmittedRequest(t)
	qc := &contracts.EntitlementQueryContract{}

	all, err := qc.QueryEntitlementRequests(base, "")
	if err != nil {
		t.Fatalf("QueryEntitlementRequests(all): %v", err)
	}
	if !strings.Contains(all, "800000001") || !strings.Contains(all, "entitlement_request") {
		t.Errorf("all query = %s, want the seeded SUBMITTED request", all)
	}

	byStatus, err := qc.QueryEntitlementRequests(base, "SUBMITTED")
	if err != nil {
		t.Fatalf("QueryEntitlementRequests(SUBMITTED): %v", err)
	}
	if !strings.Contains(byStatus, "800000001") {
		t.Errorf("SUBMITTED query = %s, want the seeded request", byStatus)
	}

	none, err := qc.QueryEntitlementRequests(base, "COMPLETED")
	if err != nil || strings.Contains(none, "800000001") {
		t.Errorf("COMPLETED query = %s (err %v), want no matches (empty array)", none, err)
	}
}

func TestGetFarmerEntitlements_Validation(t *testing.T) {
	base, _ := seedSubmittedRequest(t)
	qc := &contracts.EntitlementQueryContract{}
	if _, err := qc.GetFarmerEntitlements(base, "", "2023-2027"); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("empty-arg error = %v, want substring %q", err, "required")
	}
	if _, err := qc.GetFarmerEntitlements(base, "800000001", "2023-2027"); err == nil || !strings.Contains(err.Error(), "no entitlements found") {
		t.Fatalf("missing-summary error = %v, want substring %q", err, "no entitlements found")
	}
}

func TestGetEntitlementHistory(t *testing.T) {
	base, _ := driveToAllocated(t)
	if err := (&contracts.EntitlementIssuanceContract{}).IssueEntitlements(mustCtxFrom(base, "OpekepeMSP"), reqID); err != nil {
		t.Fatalf("issue: %v", err)
	}

	qc := &contracts.EntitlementQueryContract{}
	if _, err := qc.GetEntitlementHistory(base, ""); err == nil || !strings.Contains(err.Error(), "entitlementID is required") {
		t.Fatalf("empty-id error = %v, want substring %q", err, "entitlementID is required")
	}

	// The first issued entitlement's history must contain its creation snapshot.
	out, err := qc.GetEntitlementHistory(base, "800000001::2023-2027::0000")
	if err != nil {
		t.Fatalf("GetEntitlementHistory() error: %v", err)
	}
	if !strings.Contains(out, "tx-mock-1") && !strings.Contains(out, "txId") {
		t.Errorf("history = %s, want a JSON array with a txId entry", out)
	}
}
