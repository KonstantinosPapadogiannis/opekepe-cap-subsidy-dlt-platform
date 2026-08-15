// Adversarial + happy-path coverage for subsidy-chaincode ValidationContract
// (RecordTaxValidation, RecordRegionalLandValidation, RecordLPISValidation,
// CollectAuthorityValidations). Each authority write is MSP-locked and only valid
// while the application is UNDER_VALIDATION; sensitive payloads go to PDC; the final
// LPIS write requires the Regional intermediate; collection needs both validations.
package chaincodes_test

import (
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// seedValidatingApp registers an application, closes the ΕΑΕ window (validations
// only start after the deadline), and validates completeness, leaving it
// UNDER_VALIDATION and ready for the authority validations.
func seedValidatingApp(t *testing.T) (*contractapi.TransactionContext, *mocks.Stub, string) {
	t.Helper()
	ctx, stub := ctxStub("OpekepeMSP")
	appID := registerApp(t, ctx, "800000001", 2026)
	closeSubCampaign(t, ctx, 2026)
	if err := (&contracts.ApplicationContract{}).ValidateCompleteness(ctx, appID); err != nil {
		t.Fatalf("seed validate completeness: %v", err)
	}
	return ctx, stub, appID
}

func taxValidation(appID string, status submodels.VerificationStatus) submodels.TaxValidation {
	return submodels.TaxValidation{
		ApplicationID: appID,
		FarmerID:      "800000001",
		Status:        status,
		TaxCompliant:  status == submodels.VerificationApproved,
	}
}

func landValidation(appID string, status submodels.VerificationStatus) submodels.LandValidation {
	return submodels.LandValidation{
		ApplicationID: appID,
		FarmerID:      "800000001",
		Status:        status,
		ValidatedHa:   3.9,
	}
}

func TestRecordTaxValidation(t *testing.T) {
	c := &contracts.ValidationContract{}

	// IMPERSONATION.
	base, _, appID := seedValidatingApp(t)
	if err := c.RecordTaxValidation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, taxValidation(appID, submodels.VerificationApproved))); err == nil || !strings.Contains(err.Error(), "only AAADEMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only AAADEMSP")
	}

	// FarmerId mismatch (TAMPERING): validation must reference the app's own farmer.
	bad := taxValidation(appID, submodels.VerificationApproved)
	bad.FarmerID = "800009999"
	if err := c.RecordTaxValidation(mustCtxFrom(base, "AAADEMSP"), toJSON(t, bad)); err == nil || !strings.Contains(err.Error(), "farmerId mismatch") {
		t.Fatalf("farmerId-mismatch error = %v, want substring %q", err, "farmerId mismatch")
	}

	// Happy path + PDC.
	stub := base.GetStub().(*mocks.Stub)
	stub.Transient["taxPrivate"] = []byte(`{"debt":0}`)
	if err := c.RecordTaxValidation(mustCtxFrom(base, "AAADEMSP"), toJSON(t, taxValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("RecordTaxValidation(): %v", err)
	}
	if stub.State[submodels.PrefixValidation+"::"+appID+"::"+submodels.ValidationSuffixTax] == nil {
		t.Error("TAX validation not stored")
	}
	if stub.PrivateData[submodels.CollectionAADE]["TAX_PRIVATE::"+appID] == nil {
		t.Error("private tax data not written to AADE collection")
	}
}

func TestRecordTaxValidation_WrongAppStatus(t *testing.T) {
	// STATE TRANSITION: a validation may only be recorded while UNDER_VALIDATION.
	// Here the app is only SUBMITTED (completeness not yet validated).
	ctx, _ := ctxStub("OpekepeMSP")
	appID := registerApp(t, ctx, "800000001", 2026)
	err := (&contracts.ValidationContract{}).RecordTaxValidation(mustCtxFrom(ctx, "AAADEMSP"), toJSON(t, taxValidation(appID, submodels.VerificationApproved)))
	if err == nil || !strings.Contains(err.Error(), "must be UNDER_VALIDATION") {
		t.Fatalf("error = %v, want substring %q", err, "must be UNDER_VALIDATION")
	}
}

func TestRecordRegionalLandValidation(t *testing.T) {
	c := &contracts.ValidationContract{}
	base, stub, appID := seedValidatingApp(t)

	// IMPERSONATION.
	if err := c.RecordRegionalLandValidation(mustCtxFrom(base, "AAADEMSP"), toJSON(t, landValidation(appID, submodels.VerificationApproved))); err == nil || !strings.Contains(err.Error(), "only RegionalMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only RegionalMSP")
	}

	// Happy path + PDC.
	stub.Transient["landPrivate"] = []byte(`{"geojson":"..."}`)
	if err := c.RecordRegionalLandValidation(mustCtxFrom(base, "RegionalMSP"), toJSON(t, landValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("RecordRegionalLandValidation(): %v", err)
	}
	if stub.State[submodels.PrefixValidation+"::"+appID+"::"+submodels.ValidationSuffixLandRegional] == nil {
		t.Error("LAND_REGIONAL validation not stored")
	}
	if stub.PrivateData[submodels.CollectionRegional]["LAND_PRIVATE::"+appID] == nil {
		t.Error("private land data not written to Regional collection")
	}
}

func TestRecordLPISValidation_RequiresRegionalFirst(t *testing.T) {
	// STATE PRECONDITION: OPEKEPE's final LPIS write needs the Regional intermediate.
	base, _, appID := seedValidatingApp(t)
	err := (&contracts.ValidationContract{}).RecordLPISValidation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, landValidation(appID, submodels.VerificationApproved)))
	if err == nil || !strings.Contains(err.Error(), "must be recorded before LPIS") {
		t.Fatalf("error = %v, want substring %q", err, "must be recorded before LPIS")
	}
}

func TestCollectAuthorityValidations(t *testing.T) {
	c := &contracts.ValidationContract{}
	base, stub, appID := seedValidatingApp(t)

	// IMPERSONATION.
	if err := c.CollectAuthorityValidations(mustCtxFrom(base, "RegionalMSP"), appID); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only OpekepeMSP")
	}

	// PRECONDITION: both validations must exist first.
	if err := c.CollectAuthorityValidations(mustCtxFrom(base, "OpekepeMSP"), appID); err == nil || !strings.Contains(err.Error(), "tax validation not yet recorded") {
		t.Fatalf("no-validations error = %v, want substring %q", err, "tax validation not yet recorded")
	}

	// Record tax + regional + LPIS, then collect → VALIDATION_COMPLETE.
	if err := c.RecordTaxValidation(mustCtxFrom(base, "AAADEMSP"), toJSON(t, taxValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("tax: %v", err)
	}
	if err := c.RecordRegionalLandValidation(mustCtxFrom(base, "RegionalMSP"), toJSON(t, landValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("regional: %v", err)
	}
	if err := c.RecordLPISValidation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, landValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("lpis: %v", err)
	}
	if err := c.CollectAuthorityValidations(mustCtxFrom(base, "OpekepeMSP"), appID); err != nil {
		t.Fatalf("CollectAuthorityValidations(): %v", err)
	}
	if stub.Events[submodels.EventAllValidationsComplete] == nil {
		t.Error("ALL_VALIDATIONS_COMPLETE event not emitted")
	}
	app, _ := (&contracts.ApplicationContract{}).GetApplicationStatus(base, appID)
	if !strings.Contains(app, string(submodels.AppValidationComplete)) {
		t.Errorf("application status after collect = %s, want VALIDATION_COMPLETE", app)
	}
}
