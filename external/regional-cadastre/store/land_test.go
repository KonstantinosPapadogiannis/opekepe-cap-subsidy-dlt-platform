package store

import (
	"context"
	"os"
	"testing"
)

// TestRegionalRegistryIntegration exercises the full Regional store path against
// a real Postgres. Skipped unless DATABASE_URL points at a reachable database:
//
//	DATABASE_URL=postgres://opekepe:opekepe2026@localhost:5434/regional?sslmode=disable \
//	  go test ./regional-cadastre/store/ -run TestRegionalRegistryIntegration -v
func TestRegionalRegistryIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	st, err := Open(ctx, nil)
	if err != nil || st == nil {
		t.Fatalf("Open: %v (store=%v)", err, st)
	}
	defer st.Close()

	for _, tbl := range []string{"land_parcels", "land_holdings"} {
		if _, err := st.db.Pool.Exec(ctx, "DROP TABLE IF EXISTS "+tbl); err != nil {
			t.Fatalf("drop %s: %v", tbl, err)
		}
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Provision the holdings this test reasons about. They used to arrive from a
	// compiled-in mock fixture; that fixture was emptied when the real per-org
	// databases landed, so the assertions below were passing against data that no
	// longer existed. Real data now arrives through ProvisionLand — the same path
	// deploy/scripts/gen-external.sh drives — so the test exercises the real one.
	const (
		bigAFM     = "800123456" // 3 parcels, 45.20 ha eligible
		penaltyAFM = "700234567" // declared 30.00 vs validated 25.50 → 15% penalty
	)
	if err := st.ProvisionLand(ctx, LandRecord{
		AFM: bigAFM, EligibleHa: 45.20, ParcelCount: 3,
		Schemes: []string{"BISS", "CRISS"}, Region: "TR",
	}, "test"); err != nil {
		t.Fatalf("ProvisionLand %s: %v", bigAFM, err)
	}
	if err := st.ProvisionLand(ctx, LandRecord{
		AFM: penaltyAFM, EligibleHa: 25.50, DeclaredHa: 30.00, ValidatedHa: 25.50,
		DiffPct: 0.15, ParcelCount: 2, Schemes: []string{"BISS"}, Region: "TR",
	}, "test"); err != nil {
		t.Fatalf("ProvisionLand %s: %v", penaltyAFM, err)
	}

	// 1) Entitlement view carries eligible ha + parcels with coordinates
	//    preserved through the JSONB round-trip.
	ent, err := st.QueryRegionalEntitlement(ctx, bigAFM)
	if err != nil {
		t.Fatalf("QueryRegionalEntitlement: %v", err)
	}
	if !ent.Found || ent.Status != "APPROVED" || ent.EligibleHa != 45.20 || ent.ParcelCount != 3 {
		t.Fatalf("entitlement: got %+v", ent)
	}
	if len(ent.Parcels) != 3 || len(ent.Parcels[0].Coordinates) == 0 {
		t.Fatalf("entitlement parcels/coords lost: %+v", ent.Parcels)
	}

	// 2) Subsidy view: the penalty case keeps declared > validated, and the
	//    text[] schemes survive the round-trip.
	sub, err := st.QueryRegionalSubsidy(ctx, penaltyAFM)
	if err != nil {
		t.Fatalf("QueryRegionalSubsidy: %v", err)
	}
	if sub.DeclaredHa != 30.00 || sub.ValidatedHa != 25.50 || sub.HectareDiffPct != 0.15 {
		t.Fatalf("subsidy: got declared=%.2f validated=%.2f diff=%.2f", sub.DeclaredHa, sub.ValidatedHa, sub.HectareDiffPct)
	}
	foundSchemes := false
	for _, p := range sub.Parcels {
		if len(p.EligibleSchemes) > 0 {
			foundSchemes = true
		}
	}
	if !foundSchemes {
		t.Fatalf("subsidy schemes (text[]) lost: %+v", sub.Parcels)
	}

	// 3) A brand-new ΑΦΜ dead-ends until provisioned.
	newAFM := "800999321"
	res, err := st.QueryRegionalEntitlement(ctx, newAFM)
	if err != nil {
		t.Fatalf("query new: %v", err)
	}
	if res.Found || res.RejectionCode != "PARCELS_NOT_IN_REGIONAL_REGISTRY" {
		t.Fatalf("new farmer before provisioning: got %+v", res)
	}

	// 4) Provision it → both views now resolve.
	if err := st.ProvisionLand(ctx, LandRecord{AFM: newAFM, EligibleHa: 12.5, Schemes: []string{"BISS", "CRISS"}}, "provisioned"); err != nil {
		t.Fatalf("ProvisionLand: %v", err)
	}
	ent, err = st.QueryRegionalEntitlement(ctx, newAFM)
	if err != nil {
		t.Fatalf("query provisioned ent: %v", err)
	}
	if !ent.Found || ent.EligibleHa != 12.5 {
		t.Fatalf("provisioned entitlement: got %+v", ent)
	}
	sub, err = st.QueryRegionalSubsidy(ctx, newAFM)
	if err != nil {
		t.Fatalf("query provisioned sub: %v", err)
	}
	if !sub.Found || sub.ValidatedHa != 12.5 {
		t.Fatalf("provisioned subsidy: got %+v", sub)
	}
	t.Logf("OK — cadastre: both views queried, coords+schemes preserved, unknown ΑΦΜ provisioned")
}
