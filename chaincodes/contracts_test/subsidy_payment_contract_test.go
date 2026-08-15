// Adversarial + happy-path coverage for subsidy-chaincode PaymentContract
// (IssuePaymentOrder, RecordPaymentExecution). The headline adversarial scenario is
// double-execution: once a payment order is EXECUTED it must not be payable again
// (no paying a farmer twice), plus MSP gating and status-transition guards.
package chaincodes_test

import (
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// seedApprovedApp drives a (non-escalated) application to APPROVED, ready for a
// payment order.
func seedApprovedApp(t *testing.T) (*contractapi.TransactionContext, *mocks.Stub, string) {
	t.Helper()
	base, stub, appID := seedAssessedApp(t, false)
	if err := (&contracts.ApprovalContract{}).FinalizeApprovalDecision(base, appID, "APPROVED"); err != nil {
		t.Fatalf("finalize approve: %v", err)
	}
	return base, stub, appID
}

func paymentRecord(appID string, status submodels.PaymentStatus) submodels.PaymentRecord {
	r := submodels.PaymentRecord{ApplicationID: appID, Status: status}
	if status == submodels.PaymentExecuted {
		r.ExecutedAmount = 585
		r.TransactionRef = "BANK-REF-1"
	} else {
		r.FailureCode = "ACCOUNT_CLOSED"
	}
	return r
}

func TestIssuePaymentOrder(t *testing.T) {
	c := &contracts.PaymentContract{}
	base, stub, appID := seedApprovedApp(t)

	// IMPERSONATION.
	if err := c.IssuePaymentOrder(mustCtxFrom(base, "BankMSP"), appID); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only OpekepeMSP")
	}
	// Happy path APPROVED → PAYMENT_ORDERED.
	if err := c.IssuePaymentOrder(base, appID); err != nil {
		t.Fatalf("IssuePaymentOrder(): %v", err)
	}
	if stub.State[submodels.PrefixPaymentOrder+"::"+appID] == nil {
		t.Error("payment order not stored")
	}
	if stub.Events[submodels.EventPaymentOrderIssued] == nil {
		t.Error("PAYMENT_ORDER_ISSUED event not emitted")
	}
}

func TestIssuePaymentOrder_WrongStatusRejected(t *testing.T) {
	// STATE TRANSITION: a payment order can only be issued from APPROVED. An
	// ELIGIBILITY_ASSESSED (not-yet-approved) application must be refused.
	base, _, appID := seedAssessedApp(t, false)
	err := (&contracts.PaymentContract{}).IssuePaymentOrder(base, appID)
	if err == nil || !strings.Contains(err.Error(), "must be APPROVED") {
		t.Fatalf("error = %v, want substring %q", err, "must be APPROVED")
	}
}

func TestRecordPaymentExecution_HappyExecuted(t *testing.T) {
	c := &contracts.PaymentContract{}
	base, stub, appID := seedApprovedApp(t)
	if err := c.IssuePaymentOrder(base, appID); err != nil {
		t.Fatalf("issue: %v", err)
	}

	if err := c.RecordPaymentExecution(mustCtxFrom(base, "BankMSP"), toJSON(t, paymentRecord(appID, submodels.PaymentExecuted))); err != nil {
		t.Fatalf("RecordPaymentExecution(): %v", err)
	}
	if stub.State[submodels.PrefixPaymentRecord+"::"+appID] == nil {
		t.Error("payment record not stored")
	}
	if stub.Events[submodels.EventPaymentCompleted] == nil {
		t.Error("PAYMENT_COMPLETED event not emitted")
	}
}

func TestRecordPaymentExecution_Guards(t *testing.T) {
	c := &contracts.PaymentContract{}
	base, _, appID := seedApprovedApp(t)
	if err := c.IssuePaymentOrder(base, appID); err != nil {
		t.Fatalf("issue: %v", err)
	}

	// IMPERSONATION: only BankMSP executes.
	if err := c.RecordPaymentExecution(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, paymentRecord(appID, submodels.PaymentExecuted))); err == nil || !strings.Contains(err.Error(), "only BankMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only BankMSP")
	}
	// TAMPERING: status must be EXECUTED or FAILED.
	if err := c.RecordPaymentExecution(mustCtxFrom(base, "BankMSP"), toJSON(t, paymentRecord(appID, "PENDING"))); err == nil || !strings.Contains(err.Error(), "must be EXECUTED or FAILED") {
		t.Fatalf("bad-status error = %v, want substring %q", err, "must be EXECUTED or FAILED")
	}
	// Missing order for an unknown application.
	if err := c.RecordPaymentExecution(mustCtxFrom(base, "BankMSP"), toJSON(t, paymentRecord("no-such-app", submodels.PaymentExecuted))); err == nil || !strings.Contains(err.Error(), "payment order not found") {
		t.Fatalf("missing-order error = %v, want substring %q", err, "payment order not found")
	}
}

func TestRecordPaymentExecution_NoDoublePayment(t *testing.T) {
	// REPLAY (the money-critical one): once a payment order is EXECUTED, a second
	// execution must be refused — the farmer must not be paid twice.
	c := &contracts.PaymentContract{}
	base, _, appID := seedApprovedApp(t)
	if err := c.IssuePaymentOrder(base, appID); err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := c.RecordPaymentExecution(mustCtxFrom(base, "BankMSP"), toJSON(t, paymentRecord(appID, submodels.PaymentExecuted))); err != nil {
		t.Fatalf("first execute: %v", err)
	}
	err := c.RecordPaymentExecution(mustCtxFrom(base, "BankMSP"), toJSON(t, paymentRecord(appID, submodels.PaymentExecuted)))
	if err == nil || !strings.Contains(err.Error(), "not PENDING or REPROCESS") {
		t.Fatalf("double-execute error = %v, want substring %q", err, "not PENDING or REPROCESS")
	}
}

func TestRecordPaymentExecution_FailedPath(t *testing.T) {
	// A FAILED execution moves the application to PAYMENT_FAILED (the reprocess path
	// the mock core-bank models), not COMPLETE.
	c := &contracts.PaymentContract{}
	base, stub, appID := seedApprovedApp(t)
	if err := c.IssuePaymentOrder(base, appID); err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := c.RecordPaymentExecution(mustCtxFrom(base, "BankMSP"), toJSON(t, paymentRecord(appID, submodels.PaymentFailed))); err != nil {
		t.Fatalf("RecordPaymentExecution(FAILED): %v", err)
	}
	if stub.Events[submodels.EventPaymentFailed] == nil {
		t.Error("PAYMENT_FAILED event not emitted")
	}
	app, _ := (&contracts.ApplicationContract{}).GetApplicationStatus(base, appID)
	if !strings.Contains(app, string(submodels.AppPaymentFailed)) {
		t.Errorf("application status = %s, want PAYMENT_FAILED", app)
	}
}
