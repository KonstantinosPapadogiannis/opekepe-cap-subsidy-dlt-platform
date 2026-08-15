// Coverage for the submission-window (campaign) feature across both chaincodes:
// the on-chain time-gate (submit/edit blocked after deadline, verifications blocked
// while OPEN), the open/close lifecycle with the deterministic TxTimestamp authority,
// and the entitlement-request edit path.
package chaincodes_test

import (
	"strings"
	"testing"
	"time"

	entcontracts "OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	entmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
	subcontracts "OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
)

func TestEntitlementCampaign_OpenCloseLifecycle(t *testing.T) {
	ctx, stub := ctxStub("OpekepeMSP")
	cc := &entcontracts.EntitlementCampaignContract{}

	if err := cc.OpenEntitlementCampaign(ctx, "2023-2027", "2026-06-01T00:00:00Z"); err != nil {
		t.Fatalf("open: %v", err)
	}
	// A second OPEN for the same period is refused.
	if err := cc.OpenEntitlementCampaign(ctx, "2023-2027", "2026-06-01T00:00:00Z"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("dup open = %v, want 'already exists'", err)
	}
	// The chaincode is the time authority: closing before the deadline is refused,
	// even for OpekepeMSP (the cron/officer cannot close early).
	if err := cc.CloseEntitlementCampaign(ctx, "2023-2027"); err == nil || !strings.Contains(err.Error(), "before its deadline") {
		t.Fatalf("early close = %v, want 'before its deadline'", err)
	}
	// Advance the clock past the deadline → close is now permitted.
	stub.SetTimestamp(time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC))
	if err := cc.CloseEntitlementCampaign(ctx, "2023-2027"); err != nil {
		t.Fatalf("close: %v", err)
	}
	if stub.Events[entmodels.EventEntitlementCampaignClosed] == nil {
		t.Error("ENT_CAMPAIGN_CLOSED not emitted")
	}
	// Idempotent: a second close is a benign no-op error.
	if err := cc.CloseEntitlementCampaign(ctx, "2023-2027"); err == nil || !strings.Contains(err.Error(), "already CLOSED") {
		t.Fatalf("re-close = %v, want 'already CLOSED'", err)
	}
}

func TestEntitlementCampaign_CloseWrongMSPRejected(t *testing.T) {
	ctx, _ := ctxStub("OpekepeMSP")
	cc := &entcontracts.EntitlementCampaignContract{}
	if err := cc.OpenEntitlementCampaign(ctx, "2023-2027", "2026-06-01T00:00:00Z"); err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := cc.CloseEntitlementCampaign(mustCtxFrom(ctx, "MinistryMSP"), "2023-2027"); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("wrong-MSP close = %v, want 'only OpekepeMSP'", err)
	}
}

func TestSubmitEntitlementRequest_AfterDeadlineRejected(t *testing.T) {
	c := &entcontracts.EntitlementRequestContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	seedFarmer(t, ctx, "800000001")
	openEntCampaign(t, ctx)
	// Window still OPEN, but the wall clock has passed the deadline → the on-chain
	// time-gate refuses the submission regardless of the OPEN status.
	stub.SetTimestamp(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC))
	err := c.SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001")))
	if err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("after-deadline submit = %v, want a deadline error", err)
	}
}

func TestUpdateEntitlementRequest_EditsWhileOpenThenLocks(t *testing.T) {
	c := &entcontracts.EntitlementRequestContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	seedFarmer(t, ctx, "800000001")
	openEntCampaign(t, ctx)
	if err := c.SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001"))); err != nil {
		t.Fatalf("submit: %v", err)
	}

	// Edit while the window is OPEN — replace the declared parcels.
	upd := baseRequest("800000001")
	upd.DeclaredParcels = []entmodels.DeclaredParcel{
		{ParcelID: "NEW-1", Hectares: 10, LandUseCode: "AC"},
		{ParcelID: "NEW-2", Hectares: 5, LandUseCode: "PG"},
	}
	if err := c.UpdateEntitlementRequest(ctx, toJSON(t, upd)); err != nil {
		t.Fatalf("update while open: %v", err)
	}
	if stub.Events[entmodels.EventEntitlementRequestUpdated] == nil {
		t.Error("ENTITLEMENT_REQUEST_UPDATED not emitted")
	}
	stored := stub.State[entmodels.PrefixEntitlementRequest+"::800000001::2023-2027"]
	if stored == nil || !strings.Contains(string(stored), "NEW-1") {
		t.Errorf("updated parcels not persisted: %s", stored)
	}

	// Once the window closes, editing is refused.
	closeEntCampaign(t, ctx)
	if err := c.UpdateEntitlementRequest(ctx, toJSON(t, upd)); err == nil || !strings.Contains(err.Error(), "CLOSED") {
		t.Fatalf("update after close = %v, want a CLOSED error", err)
	}
}

func TestRecordFarmerVerification_BlockedWhileWindowOpen(t *testing.T) {
	// Verifications must NOT run while the submission window is still OPEN — they start
	// only after the deadline closes (the deferred flow).
	c := &entcontracts.EntitlementVerificationContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	seedFarmer(t, ctx, "800000001")
	openEntCampaign(t, ctx)
	if err := (&entcontracts.EntitlementRequestContract{}).SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001"))); err != nil {
		t.Fatalf("submit: %v", err)
	}
	err := c.RecordFarmerVerification(mustCtxFrom(ctx, "AAADEMSP"), toJSON(t, farmerVerif(entmodels.VerificationApproved)))
	if err == nil || !strings.Contains(err.Error(), "still OPEN") {
		t.Fatalf("verify while open = %v, want 'still OPEN'", err)
	}
}

func TestSubsidyCampaign_CloseBeforeDeadlineRejected(t *testing.T) {
	ctx, stub := ctxStub("OpekepeMSP")
	cc := &subcontracts.SubsidyCampaignContract{}
	if err := cc.OpenSubsidyCampaign(ctx, 2026, "2026-06-01T00:00:00Z"); err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := cc.CloseSubsidyCampaign(ctx, 2026); err == nil || !strings.Contains(err.Error(), "before its deadline") {
		t.Fatalf("early close = %v, want 'before its deadline'", err)
	}
	stub.SetTimestamp(time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC))
	if err := cc.CloseSubsidyCampaign(ctx, 2026); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestValidateCompleteness_BlockedWhileWindowOpen(t *testing.T) {
	// Completeness validation (→ UNDER_VALIDATION, which unblocks the parallel
	// AADE/Regional/LPIS checks and eventually payment) must NOT run while the ΕΑΕ
	// submission window is still OPEN — it starts only after the deadline closes,
	// exactly like the entitlement flow above.
	c := &subcontracts.ApplicationContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	id := registerApp(t, ctx, "800000001", 2026)
	err := c.ValidateCompleteness(ctx, id)
	if err == nil || !strings.Contains(err.Error(), "still OPEN") {
		t.Fatalf("validate while open = %v, want 'still OPEN'", err)
	}
}
