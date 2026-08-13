// Adversarial + happy-path coverage for entitlement-chaincode FarmerContract.
// Exercises impersonation (wrong MSP), replay (duplicate register), unauthorized
// state transitions (double-deactivate), and input tampering (bad category/age).
package chaincodes_test

import (
	"strings"
	"testing"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	models "OPEKEPE-HLF/chaincode/models"
)

func baseFarmer(afm string) models.Farmer {
	return models.Farmer{
		FarmerID:  afm,
		FabricID:  "farmer_" + afm,
		FullName:  "Γεώργιος Παπαδόπουλος",
		Category:  models.FarmerProfessional,
		BirthYear: 1985,
	}
}

func TestRegisterFarmer_Valid(t *testing.T) {
	c := &contracts.FarmerContract{}
	ctx, stub := ctxStub("OpekepeMSP")

	if err := c.RegisterFarmer(ctx, toJSON(t, baseFarmer("800000001"))); err != nil {
		t.Fatalf("RegisterFarmer() unexpected error: %v", err)
	}

	// Both the FARMER::{afm} record and the FARMER_FABRIC::{cn} reverse pointer
	// must be written, and the registration event emitted.
	if stub.State[models.PrefixFarmer+"::800000001"] == nil {
		t.Error("farmer record not stored")
	}
	if got := string(stub.State[models.PrefixFarmerFabric+"::farmer_800000001"]); got != "800000001" {
		t.Errorf("fabric pointer = %q, want 800000001", got)
	}
	if stub.Events[models.EventFarmerRegistered] == nil {
		t.Error("FARMER_REGISTERED event not emitted")
	}

	got, err := c.GetFarmer(ctx, "800000001")
	if err != nil {
		t.Fatalf("GetFarmer() error: %v", err)
	}
	if !got.Active || got.RegisteredBy != "OpekepeMSP" {
		t.Errorf("stored farmer = %+v, want Active=true RegisteredBy=OpekepeMSP", got)
	}
}

func TestRegisterFarmer_YoungWithinAgeLimit(t *testing.T) {
	// A YOUNG farmer at/under 40 WITH a reviewed diploma registers cleanly — the ≤40
	// gate only rejects over-age YOUNG applicants, never legitimate young farmers.
	// The DegreeIPFS link is what an OPEKEPE officer stored after seeing the degree;
	// without it the registry refuses YOUNG outright (see the case below).
	c := &contracts.FarmerContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	f := baseFarmer("800000009")
	f.Category = models.FarmerYoung
	f.BirthYear = 2000
	f.DegreeIPFS = "QmYoungFarmerDiplomaCID"
	if err := c.RegisterFarmer(ctx, toJSON(t, f)); err != nil {
		t.Fatalf("RegisterFarmer(valid YOUNG ≤40) unexpected error: %v", err)
	}
}

func TestRegisterFarmer_YoungWithoutDiplomaRejected(t *testing.T) {
	// CIS-YF GATE: age ≤40 is necessary but NOT sufficient — Καν. (ΕΕ) 2021/2115 also
	// requires professional qualifications. A YOUNG registration with no diploma link
	// means no human ever saw a degree, so the registry must refuse it: otherwise the
	// 25% supplement can be paid on an unverified claim. Nothing may be written.
	c := &contracts.FarmerContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	f := baseFarmer("800000010")
	f.Category = models.FarmerYoung
	f.BirthYear = 2000

	err := c.RegisterFarmer(ctx, toJSON(t, f))
	if err == nil || !strings.Contains(err.Error(), "degreeIpfs is required") {
		t.Fatalf("RegisterFarmer(YOUNG without diploma) error = %v, want substring %q", err, "degreeIpfs is required")
	}
	if len(stub.State) != 0 {
		t.Errorf("rejected YOUNG register still wrote %d state keys", len(stub.State))
	}
}

func TestRegisterFarmer_ProfessionalNeedsNoDiploma(t *testing.T) {
	// The diploma requirement is scoped to YOUNG only. A professional farmer never
	// claims CIS-YF, so demanding a degree from them would lock out the common case.
	c := &contracts.FarmerContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	f := baseFarmer("800000011")
	f.Category = models.FarmerProfessional
	if f.DegreeIPFS != "" {
		t.Fatalf("baseFarmer unexpectedly carries a diploma: %q", f.DegreeIPFS)
	}
	if err := c.RegisterFarmer(ctx, toJSON(t, f)); err != nil {
		t.Fatalf("RegisterFarmer(PROFESSIONAL without diploma) unexpected error: %v", err)
	}
}

func TestRegisterFarmer_WrongMSPRejected(t *testing.T) {
	// IMPERSONATION: only OpekepeMSP may register farmers. A FarmersMSP or AADEMSP
	// caller (even with otherwise-valid input) must be refused before any write.
	for _, msp := range []string{"FarmersMSP", "AADEMSP", "RegionalMSP"} {
		t.Run(msp, func(t *testing.T) {
			c := &contracts.FarmerContract{}
			ctx, stub := ctxStub(msp)
			err := c.RegisterFarmer(ctx, toJSON(t, baseFarmer("800000001")))
			if err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
				t.Fatalf("RegisterFarmer() error = %v, want substring %q", err, "only OpekepeMSP")
			}
			if len(stub.State) != 0 {
				t.Errorf("rejected register still wrote %d state keys", len(stub.State))
			}
		})
	}
}

func TestRegisterFarmer_DuplicateRejected(t *testing.T) {
	// REPLAY: re-registering the same ΑΦΜ must be rejected, not silently overwrite.
	c := &contracts.FarmerContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	if err := c.RegisterFarmer(ctx, toJSON(t, baseFarmer("800000001"))); err != nil {
		t.Fatalf("first RegisterFarmer(): %v", err)
	}
	err := c.RegisterFarmer(ctx, toJSON(t, baseFarmer("800000001")))
	if err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("duplicate RegisterFarmer() error = %v, want substring %q", err, "already registered")
	}
}

func TestRegisterFarmer_InvalidInputRejected(t *testing.T) {
	// TAMPERING: malformed or out-of-range input must be rejected before state write.
	c := &contracts.FarmerContract{}

	if err := c.RegisterFarmer(mustCtx("OpekepeMSP"), "{not json"); err == nil || !strings.Contains(err.Error(), "invalid farmer JSON") {
		t.Fatalf("bad JSON error = %v, want substring %q", err, "invalid farmer JSON")
	}

	cases := []struct {
		name    string
		mutate  func(*models.Farmer)
		wantErr string
	}{
		{"missing afm", func(f *models.Farmer) { f.FarmerID = "" }, "farmerId (ΑΦΜ) is required"},
		{"missing fabricId", func(f *models.Farmer) { f.FabricID = "" }, "fabricId (X.509 CN) is required"},
		{"missing name", func(f *models.Farmer) { f.FullName = "" }, "fullName is required"},
		{"invalid category", func(f *models.Farmer) { f.Category = "ROBOT" }, "invalid category"},
		{"underage birthYear", func(f *models.Farmer) { f.BirthYear = 2020 }, "must be at least 18"},
		{"prehistoric birthYear", func(f *models.Farmer) { f.BirthYear = 1800 }, "is invalid"},
		{"young over 40", func(f *models.Farmer) { f.Category = models.FarmerYoung; f.BirthYear = 1980 }, "at most 40"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := baseFarmer("800000001")
			tc.mutate(&f)
			err := c.RegisterFarmer(mustCtx("OpekepeMSP"), toJSON(t, f))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("RegisterFarmer() error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestGetFarmer_And_ByFabricID(t *testing.T) {
	c := &contracts.FarmerContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	if err := c.RegisterFarmer(ctx, toJSON(t, baseFarmer("800000001"))); err != nil {
		t.Fatalf("seed RegisterFarmer(): %v", err)
	}

	if _, err := c.GetFarmer(ctx, ""); err == nil || !strings.Contains(err.Error(), "farmerId is required") {
		t.Fatalf("GetFarmer(empty) error = %v, want substring %q", err, "farmerId is required")
	}
	if _, err := c.GetFarmer(ctx, "999999999"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("GetFarmer(missing) error = %v, want substring %q", err, "not found")
	}

	byFab, err := c.GetFarmerByFabricID(ctx, "farmer_800000001")
	if err != nil {
		t.Fatalf("GetFarmerByFabricID() error: %v", err)
	}
	if byFab.FarmerID != "800000001" {
		t.Errorf("resolved farmerId = %q, want 800000001", byFab.FarmerID)
	}
	if _, err := c.GetFarmerByFabricID(ctx, ""); err == nil || !strings.Contains(err.Error(), "fabricId is required") {
		t.Fatalf("GetFarmerByFabricID(empty) error = %v, want substring %q", err, "fabricId is required")
	}
	if _, err := c.GetFarmerByFabricID(ctx, "farmer_unknown"); err == nil || !strings.Contains(err.Error(), "no farmer found") {
		t.Fatalf("GetFarmerByFabricID(missing) error = %v, want substring %q", err, "no farmer found")
	}
}

func TestDeactivateFarmer(t *testing.T) {
	c := &contracts.FarmerContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	if err := c.RegisterFarmer(ctx, toJSON(t, baseFarmer("800000001"))); err != nil {
		t.Fatalf("seed RegisterFarmer(): %v", err)
	}

	// IMPERSONATION: non-OPEKEPE caller cannot deactivate.
	if err := c.DeactivateFarmer(mustCtxFrom(ctx, "AADEMSP"), "800000001"); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("DeactivateFarmer(AADEMSP) error = %v, want substring %q", err, "only OpekepeMSP")
	}

	// Happy path.
	if err := c.DeactivateFarmer(ctx, "800000001"); err != nil {
		t.Fatalf("DeactivateFarmer() error: %v", err)
	}
	got, _ := c.GetFarmer(ctx, "800000001")
	if got.Active {
		t.Error("farmer still Active after DeactivateFarmer")
	}

	// UNAUTHORIZED STATE TRANSITION: double-deactivate must be rejected.
	if err := c.DeactivateFarmer(ctx, "800000001"); err == nil || !strings.Contains(err.Error(), "already inactive") {
		t.Fatalf("double DeactivateFarmer() error = %v, want substring %q", err, "already inactive")
	}

	// Missing farmer.
	if err := c.DeactivateFarmer(ctx, "999999999"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("DeactivateFarmer(missing) error = %v, want substring %q", err, "not found")
	}
}

func TestReactivateFarmer(t *testing.T) {
	// Symmetric to TestDeactivateFarmer — exercises the wallet-recovery flow's
	// on-chain flip back to Active.
	c := &contracts.FarmerContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	if err := c.RegisterFarmer(ctx, toJSON(t, baseFarmer("800000001"))); err != nil {
		t.Fatalf("seed RegisterFarmer(): %v", err)
	}
	if err := c.DeactivateFarmer(ctx, "800000001"); err != nil {
		t.Fatalf("seed DeactivateFarmer(): %v", err)
	}

	// IMPERSONATION: non-OPEKEPE caller cannot reactivate.
	if err := c.ReactivateFarmer(mustCtxFrom(ctx, "AADEMSP"), "800000001"); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("ReactivateFarmer(AADEMSP) error = %v, want substring %q", err, "only OpekepeMSP")
	}

	// Happy path.
	if err := c.ReactivateFarmer(ctx, "800000001"); err != nil {
		t.Fatalf("ReactivateFarmer() error: %v", err)
	}
	got, _ := c.GetFarmer(ctx, "800000001")
	if !got.Active {
		t.Error("farmer still inactive after ReactivateFarmer")
	}
	if stub.Events[models.EventFarmerReactivated] == nil {
		t.Error("FARMER_REACTIVATED event not emitted")
	}

	// UNAUTHORIZED STATE TRANSITION: double-reactivate must be rejected.
	if err := c.ReactivateFarmer(ctx, "800000001"); err == nil || !strings.Contains(err.Error(), "already active") {
		t.Fatalf("double ReactivateFarmer() error = %v, want substring %q", err, "already active")
	}

	// Missing farmer.
	if err := c.ReactivateFarmer(ctx, "999999999"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("ReactivateFarmer(missing) error = %v, want substring %q", err, "not found")
	}
}
