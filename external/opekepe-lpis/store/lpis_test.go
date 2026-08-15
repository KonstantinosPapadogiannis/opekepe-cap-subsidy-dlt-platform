package store

import (
	"context"
	"os"
	"testing"
)

// TestLPISRegistryIntegration exercises the OPEKEPE national ΛΠΙΣ store path
// against a real Postgres. Skipped unless DATABASE_URL is set:
//
//	DATABASE_URL=postgres://opekepe:opekepe2026@localhost:5432/opekepe?sslmode=disable \
//	  go test ./opekepe-lpis/store/ -run TestLPISRegistryIntegration -v
func TestLPISRegistryIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	st, err := Open(ctx, nil)
	if err != nil || st == nil {
		t.Fatalf("Open: %v (store=%v)", err, st)
	}
	defer st.Close()

	if _, err := st.db.Pool.Exec(ctx, "DROP TABLE IF EXISTS lpis_holdings"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Provision the holding this test reasons about (the compiled-in mock fixture
	// it used to rely on is gone — and had been empty since the real databases
	// landed). ProvisionLPIS is the same path gen-external.sh drives.
	if err := st.ProvisionLPIS(ctx, LPISRecord{
		AFM: "800123456", OfficialHa: 45.20, ParcelCount: 3,
	}, "test"); err != nil {
		t.Fatalf("ProvisionLPIS: %v", err)
	}

	// 1) Entitlement cross-check confirms the official hectares.
	ent, err := st.CrossCheckEntitlement(ctx, "633678901") // ESCALATION_MINISTRY, 490 ha
	if err != nil {
		t.Fatalf("CrossCheckEntitlement: %v", err)
	}
	if !ent.Found || ent.Status != "APPROVED" || ent.OfficialHa != 490.00 || ent.ParcelCount != 5 {
		t.Fatalf("entitlement seeded: got %+v", ent)
	}

	// 2) Subsidy cross-check carries the hectare diff (PENALTY_15PCT).
	sub, err := st.CrossCheckSubsidy(ctx, "700234567")
	if err != nil {
		t.Fatalf("CrossCheckSubsidy: %v", err)
	}
	if sub.OfficialHa != 25.50 || sub.HectareDiffPct != 0.15 {
		t.Fatalf("subsidy seeded: got official=%.2f diff=%.2f", sub.OfficialHa, sub.HectareDiffPct)
	}

	// 3) A brand-new ΑΦΜ dead-ends until provisioned.
	newAFM := "800999654"
	res, err := st.CrossCheckEntitlement(ctx, newAFM)
	if err != nil {
		t.Fatalf("cross-check new: %v", err)
	}
	if res.Found || res.RejectionCode != "PARCELS_NOT_IN_LPIS" {
		t.Fatalf("new farmer before provisioning: got %+v", res)
	}

	// 4) Provision it → cross-check now confirms.
	if err := st.ProvisionLPIS(ctx, LPISRecord{AFM: newAFM, OfficialHa: 18.0, ParcelCount: 2}, "provisioned"); err != nil {
		t.Fatalf("ProvisionLPIS: %v", err)
	}
	res, err = st.CrossCheckEntitlement(ctx, newAFM)
	if err != nil {
		t.Fatalf("cross-check provisioned: %v", err)
	}
	if !res.Found || res.Status != "APPROVED" || res.OfficialHa != 18.0 {
		t.Fatalf("new farmer after provisioning: got %+v", res)
	}
	t.Logf("OK — ΛΠΙΣ registry: seeded cross-checks, new ΑΦΜ dead-end → provisioned")
}
