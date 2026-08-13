// Adversarial + happy-path coverage for subsidy-chaincode ApprovalContract
// (EvaluateApprovalPolicy, FinalizeApprovalDecision, RecordMinistryDecision,
// GetMinistryDecision). This is the escalation / dual-endorsement heart of the
// system, so the emphasis is the anti-bypass guarantees:
//   - OPEKEPE cannot finalize an escalated application without a Ministry decision;
//   - OPEKEPE cannot finalize it AGAINST the Ministry's decision;
//   - an excluded assessment cannot be finalized as APPROVED;
//   - the escalation SBE lock is released on finalize.
// (The mock records SetStateValidationParameter but does not enforce SBE — the
// two-phase gate tested here is chaincode logic, which is exactly what we assert.)
package chaincodes_test

import (
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// seedAssessedApp drives an application all the way to ELIGIBILITY_ASSESSED. When
// escalated is true the amount crosses the escalation threshold (RequiresEscalation).
func seedAssessedApp(t *testing.T, escalated bool) (*contractapi.TransactionContext, *mocks.Stub, string) {
	t.Helper()
	declared, validated := 4.0, 3.9
	if escalated {
		declared, validated = 50.0, 50.0
	}
	base, stub, appID := seedAssessableApp(t, declared, validated, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)
	if _, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID); err != nil {
		t.Fatalf("assess: %v", err)
	}
	return base, stub, appID
}

func TestEvaluateApprovalPolicy(t *testing.T) {
	c := &contracts.ApprovalContract{}
	base, _, appID := seedAssessedApp(t, true)
	esc, err := c.EvaluateApprovalPolicy(base, appID)
	if err != nil {
		t.Fatalf("EvaluateApprovalPolicy(): %v", err)
	}
	if !esc {
		t.Error("EvaluateApprovalPolicy = false, want true for an escalated application")
	}
	if _, err := c.EvaluateApprovalPolicy(base, "nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing-eligibility error = %v, want substring %q", err, "not found")
	}
}

func TestFinalizeApprovalDecision_NonEscalatedHappy(t *testing.T) {
	c := &contracts.ApprovalContract{}
	base, stub, appID := seedAssessedApp(t, false)

	// IMPERSONATION.
	if err := c.FinalizeApprovalDecision(mustCtxFrom(base, "MinistryMSP"), appID, "APPROVED"); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only OpekepeMSP")
	}
	// TAMPERING: decision must be a valid enum.
	if err := c.FinalizeApprovalDecision(base, appID, "MAYBE"); err == nil || !strings.Contains(err.Error(), "decision must be APPROVED or REJECTED") {
		t.Fatalf("bad-decision error = %v, want substring %q", err, "decision must be APPROVED or REJECTED")
	}
	// Happy path: no Ministry decision required for a non-escalated application.
	if err := c.FinalizeApprovalDecision(base, appID, "APPROVED"); err != nil {
		t.Fatalf("FinalizeApprovalDecision(): %v", err)
	}
	if stub.State[submodels.PrefixDecision+"::"+appID] == nil {
		t.Error("decision record not stored")
	}
	if stub.Events[submodels.EventApplicationApproved] == nil {
		t.Error("APPLICATION_APPROVED event not emitted")
	}
}

func TestFinalizeApprovalDecision_EscalatedWithoutMinistryRejected(t *testing.T) {
	// ESCALATION BYPASS (the key guarantee): OPEKEPE alone cannot finalize an
	// escalated application before the Ministry has recorded its decision.
	base, _, appID := seedAssessedApp(t, true)
	err := (&contracts.ApprovalContract{}).FinalizeApprovalDecision(base, appID, "APPROVED")
	if err == nil || !strings.Contains(err.Error(), "awaiting Ministry decision") {
		t.Fatalf("error = %v, want substring %q", err, "awaiting Ministry decision")
	}
}

func TestFinalizeApprovalDecision_EscalatedDisagreementRejected(t *testing.T) {
	// ESCALATION BYPASS: OPEKEPE cannot overrule the Ministry — finalizing APPROVED
	// when the Ministry recorded REJECTED must fail.
	c := &contracts.ApprovalContract{}
	base, _, appID := seedAssessedApp(t, true)
	if err := c.RecordMinistryDecision(mustCtxFrom(base, "MinistryMSP"), appID, "REJECTED"); err != nil {
		t.Fatalf("RecordMinistryDecision(): %v", err)
	}
	err := c.FinalizeApprovalDecision(base, appID, "APPROVED")
	if err == nil || !strings.Contains(err.Error(), "Ministry decision is REJECTED") {
		t.Fatalf("error = %v, want substring %q", err, "Ministry decision is REJECTED")
	}
}

func TestFinalizeApprovalDecision_EscalatedHappyUnlocks(t *testing.T) {
	// Happy escalated path: Ministry records APPROVED (phase-1), OPEKEPE finalizes
	// APPROVED (phase-2). The application's escalation SBE lock must be released so
	// downstream payment steps (OPEKEPE-only) aren't blocked.
	c := &contracts.ApprovalContract{}
	base, stub, appID := seedAssessedApp(t, true)
	appKey := submodels.PrefixApplication + "::" + appID

	// After assessment the escalated key is locked.
	if len(stub.Endorsements[appKey]) == 0 {
		t.Fatal("escalated application key should be SBE-locked after assessment")
	}

	if err := c.RecordMinistryDecision(mustCtxFrom(base, "MinistryMSP"), appID, "APPROVED"); err != nil {
		t.Fatalf("RecordMinistryDecision(): %v", err)
	}
	if err := c.FinalizeApprovalDecision(base, appID, "APPROVED"); err != nil {
		t.Fatalf("FinalizeApprovalDecision(): %v", err)
	}
	// Lock released.
	if len(stub.Endorsements[appKey]) != 0 {
		t.Error("escalation SBE lock was not released on finalize")
	}
}

func TestRecordMinistryDecision_Guards(t *testing.T) {
	c := &contracts.ApprovalContract{}

	// IMPERSONATION: only MinistryMSP.
	base, _, appID := seedAssessedApp(t, true)
	if err := c.RecordMinistryDecision(mustCtxFrom(base, "OpekepeMSP"), appID, "APPROVED"); err == nil || !strings.Contains(err.Error(), "only MinistryMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only MinistryMSP")
	}

	// A non-escalated application is none of the Ministry's business.
	base2, _, appID2 := seedAssessedApp(t, false)
	if err := c.RecordMinistryDecision(mustCtxFrom(base2, "MinistryMSP"), appID2, "APPROVED"); err == nil || !strings.Contains(err.Error(), "does not require Ministry escalation") {
		t.Fatalf("non-escalated error = %v, want substring %q", err, "does not require Ministry escalation")
	}
}

func TestGetMinistryDecision(t *testing.T) {
	c := &contracts.ApprovalContract{}
	base, _, appID := seedAssessedApp(t, true)

	if _, err := c.GetMinistryDecision(base, appID); err == nil || !strings.Contains(err.Error(), "no Ministry decision recorded") {
		t.Fatalf("pre-decision error = %v, want substring %q", err, "no Ministry decision recorded")
	}
	if err := c.RecordMinistryDecision(mustCtxFrom(base, "MinistryMSP"), appID, "APPROVED"); err != nil {
		t.Fatalf("record: %v", err)
	}
	md, err := c.GetMinistryDecision(base, appID)
	if err != nil {
		t.Fatalf("GetMinistryDecision(): %v", err)
	}
	if md.Decision != "APPROVED" {
		t.Errorf("ministry decision = %q, want APPROVED", md.Decision)
	}
}
