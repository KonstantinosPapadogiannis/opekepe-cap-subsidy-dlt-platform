// Coverage for subsidy-chaincode AuditContract (GetApplicationHistory,
// GetValidationAuditTrail, QueryApplicationsByStatus, QueryByFarmer, QueryByScheme).
// These are read-only, so the focus is input validation plus exercising the mock's
// GetHistoryForKey (audit trail) and GetQueryResult (the naive CouchDB selector
// matcher) against the exact selector shapes the contract emits.
package chaincodes_test

import (
	"encoding/json"
	"strings"
	"testing"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

func TestGetApplicationHistory(t *testing.T) {
	c := &contracts.AuditContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	appID := registerApp(t, ctx, "800000001", 2026)
	closeSubCampaign(t, ctx, 2026)
	stub.NextTx("tx-hist-2")
	if err := (&contracts.ApplicationContract{}).ValidateCompleteness(ctx, appID); err != nil {
		t.Fatalf("validate: %v", err)
	}

	if _, err := c.GetApplicationHistory(ctx, ""); err == nil || !strings.Contains(err.Error(), "applicationId is required") {
		t.Fatalf("empty-id error = %v, want substring %q", err, "applicationId is required")
	}

	out, err := c.GetApplicationHistory(ctx, appID)
	if err != nil {
		t.Fatalf("GetApplicationHistory(): %v", err)
	}
	// Two writes to the APPLICATION key (register + validate) across two txs → the
	// audit trail must show both, oldest tx first.
	if !strings.Contains(out, "tx-mock-1") || !strings.Contains(out, "tx-hist-2") {
		t.Errorf("history = %s, want both tx-mock-1 and tx-hist-2 entries", out)
	}
}

// Η επεξεργασία της ΕΑΕ αφήνει το status στο SUBMITTED, οπότε ένας καταναλωτής που
// παράγει ετικέτα από το status διάβαζε δύο πανομοιότυπες «Υποβολή αίτησης». Το
// ιστορικό πρέπει να σημαδεύει ρητά τη ΔΕΥΤΕΡΗ εγγραφή ως APPLICATION_UPDATED —
// και να ΜΗΝ σημαδεύει την αρχική υποβολή.
func TestGetApplicationHistory_MarksEdits(t *testing.T) {
	c := &contracts.AuditContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	appID := registerApp(t, ctx, "800000001", 2026)

	updated := baseSubsidyApp("800000001", 2026)
	updated.ApplicationID = appID
	updated.DeclaredParcels = append(updated.DeclaredParcels, submodels.DeclaredSubsidyParcel{
		ParcelID: "GR-2", DeclaredHa: 2.0, CropCode: "0101", LandUseType: "AC", EligibleSchemes: []string{"BISS"},
	})
	stub.NextTx("tx-edit-2")
	if err := (&contracts.ApplicationContract{}).UpdateApplication(ctx, toJSON(t, updated)); err != nil {
		t.Fatalf("UpdateApplication(): %v", err)
	}

	out, err := c.GetApplicationHistory(ctx, appID)
	if err != nil {
		t.Fatalf("GetApplicationHistory(): %v", err)
	}

	var entries []struct {
		TxID  string `json:"txId"`
		Event string `json:"event"`
	}
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("unmarshal history: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("history has %d entries, want 2: %s", len(entries), out)
	}
	if entries[0].Event != "" {
		t.Errorf("initial submission marked as %q, want no explicit event", entries[0].Event)
	}
	if entries[1].Event != submodels.EventApplicationUpdated {
		t.Errorf("edit event = %q, want %q", entries[1].Event, submodels.EventApplicationUpdated)
	}
}

func TestGetValidationAuditTrail(t *testing.T) {
	c := &contracts.AuditContract{}
	base, _, appID := seedValidatingApp(t)
	vc := &contracts.ValidationContract{}
	if err := vc.RecordTaxValidation(mustCtxFrom(base, "AAADEMSP"), toJSON(t, taxValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("tax: %v", err)
	}
	if err := vc.RecordRegionalLandValidation(mustCtxFrom(base, "RegionalMSP"), toJSON(t, landValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("regional: %v", err)
	}
	if err := vc.RecordLPISValidation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, landValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("lpis: %v", err)
	}

	if _, err := c.GetValidationAuditTrail(base, ""); err == nil || !strings.Contains(err.Error(), "applicationId is required") {
		t.Fatalf("empty-id error = %v, want substring %q", err, "applicationId is required")
	}
	out, err := c.GetValidationAuditTrail(base, appID)
	if err != nil {
		t.Fatalf("GetValidationAuditTrail(): %v", err)
	}
	// Both the tax and land validation snapshots must be present.
	if !strings.Contains(out, "tax_validation") || !strings.Contains(out, "land_validation") {
		t.Errorf("audit trail = %s, want both tax and land validations", out)
	}
}

func TestQueryApplicationsByStatus(t *testing.T) {
	c := &contracts.AuditContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	registerApp(t, ctx, "800000001", 2026)

	// Validation.
	if _, err := c.QueryApplicationsByStatus(ctx, ""); err == nil || !strings.Contains(err.Error(), "status is required") {
		t.Fatalf("empty-status error = %v, want substring %q", err, "status is required")
	}
	if _, err := c.QueryApplicationsByStatus(ctx, "BOGUS"); err == nil || !strings.Contains(err.Error(), "invalid status") {
		t.Fatalf("bad-status error = %v, want substring %q", err, "invalid status")
	}

	// The freshly registered application is SUBMITTED → the selector must find it.
	out, err := c.QueryApplicationsByStatus(ctx, "SUBMITTED")
	if err != nil {
		t.Fatalf("QueryApplicationsByStatus(): %v", err)
	}
	if !strings.Contains(out, "800000001") {
		t.Errorf("SUBMITTED query = %s, want the seeded application", out)
	}
	// A status with no matching document returns an empty array, not an error.
	empty, err := c.QueryApplicationsByStatus(ctx, "APPROVED")
	if err != nil || strings.Contains(empty, "800000001") {
		t.Errorf("APPROVED query = %s (err %v), want no matches", empty, err)
	}
}

func TestQueryByFarmerAndScheme(t *testing.T) {
	c := &contracts.AuditContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	registerApp(t, ctx, "800000001", 2026) // claims GR-1
	stub.NextTx("tx-farmer-2")
	// distinct parcel — a parcel is claimable by only one farmer per year (GR-1 is taken)
	app2 := baseSubsidyApp("800000002", 2026)
	app2.DeclaredParcels[0].ParcelID = "GR-2"
	if err := (&contracts.ApplicationContract{}).RegisterApplication(ctx, toJSON(t, app2)); err != nil {
		t.Fatalf("register farmer-2: %v", err)
	}

	// QueryByFarmer must isolate one farmer's applications.
	out, err := c.QueryByFarmer(ctx, "800000001")
	if err != nil {
		t.Fatalf("QueryByFarmer(): %v", err)
	}
	if !strings.Contains(out, "800000001") || strings.Contains(out, "800000002") {
		t.Errorf("QueryByFarmer(800000001) = %s, want only farmer 800000001", out)
	}

	// QueryByScheme uses the $elemMatch/$eq array-membership selector form.
	byScheme, err := c.QueryByScheme(ctx, "BISS")
	if err != nil {
		t.Fatalf("QueryByScheme(): %v", err)
	}
	if !strings.Contains(byScheme, "800000001") {
		t.Errorf("QueryByScheme(BISS) = %s, want applications requesting BISS", byScheme)
	}
	none, err := c.QueryByScheme(ctx, "NONEXISTENT")
	if err != nil || strings.Contains(none, "800000001") {
		t.Errorf("QueryByScheme(NONEXISTENT) = %s (err %v), want no matches", none, err)
	}

	if _, err := c.QueryByFarmer(ctx, ""); err == nil || !strings.Contains(err.Error(), "farmerID is required") {
		t.Fatalf("empty-farmer error = %v, want substring %q", err, "farmerID is required")
	}
}
