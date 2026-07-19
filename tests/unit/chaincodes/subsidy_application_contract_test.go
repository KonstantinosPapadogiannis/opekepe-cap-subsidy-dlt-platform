// Adversarial + happy-path coverage for subsidy-chaincode ApplicationContract
// (RegisterApplication, ValidateCompleteness, CancelApplication, GetApplicationStatus).
// Highlights: the self-custody afm-binding (a farmer can't file an ΕΑΕ for another
// ΑΦΜ), the one-active-application-per-year anti-double-dipping rule (driven through
// the partial-composite-key index scan), and status-guarded transitions.
package chaincodes_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
	sharedmodels "OPEKEPE-HLF/chaincode/models"

	"opekepe-tests/unit/chaincodes/mocks"
)

// farmerActiveStub wires InvokeChaincode so a FarmerContract:GetFarmer call to
// entitlement-chaincode returns the given Active flag for farmerID — used to drive
// RegisterApplication's self-custody Active-status gate.
func farmerActiveStub(t *testing.T, stub *mocks.Stub, farmerID string, active bool) {
	t.Helper()
	stub.InvokeChaincodeFunc = func(name string, args [][]byte, channel string) *peer.Response {
		if name == "entitlement-chaincode" && len(args) >= 1 && string(args[0]) == "FarmerContract:GetFarmer" {
			b, _ := json.Marshal(sharedmodels.Farmer{FarmerID: farmerID, Active: active})
			return &peer.Response{Status: 200, Payload: b}
		}
		return &peer.Response{Status: 500, Message: "unexpected chaincode call: " + name}
	}
}

func baseSubsidyApp(afm string, year int) submodels.SubsidyApplication {
	return submodels.SubsidyApplication{
		FarmerID:       afm,
		SubmissionYear: year,
		KAPPeriod:      "2023-2027",
		RequestedSchemes: []string{"BISS"},
		DeclaredParcels: []submodels.DeclaredSubsidyParcel{
			{ParcelID: "GR-1", DeclaredHa: 4.0, CropCode: "0101", LandUseType: "AC", EligibleSchemes: []string{"BISS"}},
		},
	}
}

// registerApp submits an application and returns its ApplicationID (= the tx id at
// submit time).
func registerApp(t *testing.T, ctx *contractapi.TransactionContext, afm string, year int) string {
	t.Helper()
	ensureSubCampaign(t, ctx, year)
	stub := ctx.GetStub().(*mocks.Stub)
	txid := stub.TxID
	if err := (&contracts.ApplicationContract{}).RegisterApplication(ctx, toJSON(t, baseSubsidyApp(afm, year))); err != nil {
		t.Fatalf("registerApp: %v", err)
	}
	return txid
}

func TestRegisterApplication_OpekepeValid(t *testing.T) {
	c := &contracts.ApplicationContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	openSubCampaign(t, ctx, 2026)
	if err := c.RegisterApplication(ctx, toJSON(t, baseSubsidyApp("800000001", 2026))); err != nil {
		t.Fatalf("RegisterApplication() error: %v", err)
	}
	if stub.State[submodels.PrefixApplication+"::"+stub.TxID] == nil {
		t.Error("application record not stored under APPLICATION::{txid}")
	}
	if stub.Events[submodels.EventApplicationSubmitted] == nil {
		t.Error("APPLICATION_SUBMITTED event not emitted")
	}
}

func TestRegisterApplication_SelfCustodyForeignAFMRejected(t *testing.T) {
	// IMPERSONATION: a FarmersMSP caller (cert afm=800000001) must not file an ΕΑΕ
	// for a different ΑΦΜ.
	base, _ := ctxStub("OpekepeMSP")
	c := &contracts.ApplicationContract{}
	err := c.RegisterApplication(farmerCtx(base, "800000001"), toJSON(t, baseSubsidyApp("800000999", 2026)))
	if err == nil || !strings.Contains(err.Error(), "identity/application mismatch") {
		t.Fatalf("error = %v, want substring %q", err, "identity/application mismatch")
	}
}

func TestRegisterApplication_SelfCustody_ActiveFarmerAllowed(t *testing.T) {
	// HAPPY PATH: a FarmersMSP caller whose on-chain Active flag is true can submit.
	base, stub := ctxStub("OpekepeMSP")
	openSubCampaign(t, base, 2026)
	farmerActiveStub(t, stub, "800000001", true)
	c := &contracts.ApplicationContract{}
	err := c.RegisterApplication(farmerCtx(base, "800000001"), toJSON(t, baseSubsidyApp("800000001", 2026)))
	if err != nil {
		t.Fatalf("RegisterApplication() error: %v", err)
	}
	if stub.Events[submodels.EventApplicationSubmitted] == nil {
		t.Error("APPLICATION_SUBMITTED event not emitted")
	}
}

func TestRegisterApplication_SelfCustody_DeactivatedFarmerRejected(t *testing.T) {
	// RECOVERY GATE: a deactivated farmer (old key, mid wallet-recovery) cannot
	// self-submit an ΕΑΕ even with a cert that still passes the afm-binding check.
	base, stub := ctxStub("OpekepeMSP")
	farmerActiveStub(t, stub, "800000001", false)
	c := &contracts.ApplicationContract{}
	err := c.RegisterApplication(farmerCtx(base, "800000001"), toJSON(t, baseSubsidyApp("800000001", 2026)))
	if err == nil || !strings.Contains(err.Error(), "deactivated") {
		t.Fatalf("error = %v, want substring %q", err, "deactivated")
	}
	if len(stub.State) != 0 {
		t.Errorf("rejected submission from deactivated farmer still wrote %d state keys", len(stub.State))
	}
}

func TestRegisterApplication_SelfCustody_FarmerLookupFailurePropagates(t *testing.T) {
	// An unreachable/failing entitlement-chaincode lookup must be a hard error, never
	// silently treated as "active" (fail-closed, not fail-open).
	base, _ := ctxStub("OpekepeMSP") // InvokeChaincodeFunc left unstubbed → 500
	c := &contracts.ApplicationContract{}
	err := c.RegisterApplication(farmerCtx(base, "800000001"), toJSON(t, baseSubsidyApp("800000001", 2026)))
	if err == nil || !strings.Contains(err.Error(), "failed to look up farmer") {
		t.Fatalf("error = %v, want substring %q", err, "failed to look up farmer")
	}
}

func TestRegisterApplication_WrongMSPRejected(t *testing.T) {
	// IMPERSONATION: only OpekepeMSP or FarmersMSP may register.
	for _, msp := range []string{"AAADEMSP", "RegionalMSP", "MinistryMSP", "BankMSP"} {
		t.Run(msp, func(t *testing.T) {
			ctx, _ := ctxStub(msp)
			err := (&contracts.ApplicationContract{}).RegisterApplication(ctx, toJSON(t, baseSubsidyApp("800000001", 2026)))
			if err == nil || !strings.Contains(err.Error(), "only OpekepeMSP or FarmersMSP") {
				t.Fatalf("%s error = %v, want substring %q", msp, err, "only OpekepeMSP or FarmersMSP")
			}
		})
	}
}

func TestRegisterApplication_ValidationRejected(t *testing.T) {
	// TAMPERING: each required-field / positive-value guard fires before any write.
	c := &contracts.ApplicationContract{}
	cases := []struct {
		name    string
		mutate  func(*submodels.SubsidyApplication)
		wantErr string
	}{
		{"missing farmerId", func(a *submodels.SubsidyApplication) { a.FarmerID = "" }, "farmerId is required"},
		{"missing kapPeriod", func(a *submodels.SubsidyApplication) { a.KAPPeriod = "" }, "kapPeriod is required"},
		{"missing year", func(a *submodels.SubsidyApplication) { a.SubmissionYear = 0 }, "submissionYear is required"},
		{"no parcels", func(a *submodels.SubsidyApplication) { a.DeclaredParcels = nil }, "at least one declared parcel"},
		{"no schemes", func(a *submodels.SubsidyApplication) { a.RequestedSchemes = nil }, "at least one requested scheme"},
		{"non-positive ha", func(a *submodels.SubsidyApplication) { a.DeclaredParcels[0].DeclaredHa = 0 }, "declaredHa must be > 0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := ctxStub("OpekepeMSP")
			a := baseSubsidyApp("800000001", 2026)
			tc.mutate(&a)
			err := c.RegisterApplication(ctx, toJSON(t, a))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestRegisterApplication_PerParcelPerYear(t *testing.T) {
	// DOUBLE-DIPPING: a parcel may be claimed at most once per year. A second ΕΑΕ that
	// re-declares an already-claimed parcel is rejected; a DIFFERENT parcel is allowed
	// (per-parcel, not per-farmer — the farmer may file several ΕΑΕ or one combined).
	c := &contracts.ApplicationContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	registerApp(t, ctx, "800000001", 2026) // claims GR-1

	// Same parcel, same year → rejected.
	stub.NextTx("tx-app-2")
	err := c.RegisterApplication(ctx, toJSON(t, baseSubsidyApp("800000001", 2026)))
	if err == nil || !strings.Contains(err.Error(), "already claimed") {
		t.Fatalf("dup-parcel error = %v, want substring %q", err, "already claimed")
	}

	// A DIFFERENT parcel, same year → allowed.
	stub.NextTx("tx-app-3")
	app := baseSubsidyApp("800000001", 2026)
	app.DeclaredParcels[0].ParcelID = "GR-2"
	if err := c.RegisterApplication(ctx, toJSON(t, app)); err != nil {
		t.Fatalf("different-parcel submit should succeed, got: %v", err)
	}
}

func TestRegisterApplication_WindowClosedRejected(t *testing.T) {
	// WINDOW GATE: with no open ΕΑΕ campaign, registration is refused.
	c := &contracts.ApplicationContract{}
	ctx, _ := ctxStub("OpekepeMSP") // no campaign opened
	err := c.RegisterApplication(ctx, toJSON(t, baseSubsidyApp("800000001", 2026)))
	if err == nil || !strings.Contains(err.Error(), "no ΕΑΕ submission campaign is open") {
		t.Fatalf("closed-window error = %v, want 'no ΕΑΕ submission campaign is open'", err)
	}
}

func TestRegisterApplication_ResubmitAfterCancel(t *testing.T) {
	// The one-per-year rule releases once the prior application is CANCELLED.
	c := &contracts.ApplicationContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	id1 := registerApp(t, ctx, "800000001", 2026)

	if err := c.CancelApplication(ctx, id1, "farmer withdrew"); err != nil {
		t.Fatalf("CancelApplication(): %v", err)
	}
	stub.NextTx("tx-app-2")
	if err := c.RegisterApplication(ctx, toJSON(t, baseSubsidyApp("800000001", 2026))); err != nil {
		t.Fatalf("resubmit after cancel should succeed, got: %v", err)
	}
}

func TestValidateCompleteness(t *testing.T) {
	c := &contracts.ApplicationContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	id := registerApp(t, ctx, "800000001", 2026)

	// IMPERSONATION: only OpekepeMSP validates completeness.
	if err := c.ValidateCompleteness(farmerCtx(ctx, "800000001"), id); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only OpekepeMSP")
	}
	// Happy path SUBMITTED → UNDER_VALIDATION.
	if err := c.ValidateCompleteness(ctx, id); err != nil {
		t.Fatalf("ValidateCompleteness(): %v", err)
	}
	// STATE TRANSITION: validating again (now UNDER_VALIDATION) must be refused.
	if err := c.ValidateCompleteness(ctx, id); err == nil || !strings.Contains(err.Error(), "must be SUBMITTED") {
		t.Fatalf("re-validate error = %v, want substring %q", err, "must be SUBMITTED")
	}
}

func TestCancelApplication_StatusGuardAndStatusQuery(t *testing.T) {
	c := &contracts.ApplicationContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	id := registerApp(t, ctx, "800000001", 2026)

	// GetApplicationStatus validation + happy read.
	if _, err := c.GetApplicationStatus(ctx, ""); err == nil || !strings.Contains(err.Error(), "applicationId is required") {
		t.Fatalf("empty-id status error = %v, want substring %q", err, "applicationId is required")
	}
	if _, err := c.GetApplicationStatus(ctx, "nonexistent"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing status error = %v, want substring %q", err, "not found")
	}

	// Cancel once (SUBMITTED → CANCELLED), then a second cancel must be refused
	// because CANCELLED is not a cancellable state.
	if err := c.CancelApplication(ctx, id, "withdrew"); err != nil {
		t.Fatalf("CancelApplication(): %v", err)
	}
	if err := c.CancelApplication(ctx, id, "again"); err == nil || !strings.Contains(err.Error(), "cannot be cancelled in status") {
		t.Fatalf("double-cancel error = %v, want substring %q", err, "cannot be cancelled in status")
	}
}
