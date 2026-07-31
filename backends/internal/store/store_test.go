package store

import (
	"context"
	"os"
	"testing"

	"opekepe/backends/internal/mock"
)

// TestTaxRegistryIntegration exercises the full AADE store path against a real
// Postgres. It is skipped unless DATABASE_URL points at a reachable database:
//
//	DATABASE_URL=postgres://opekepe:opekepe2026@localhost:5433/aade?sslmode=disable \
//	  go test ./internal/store/ -run TestTaxRegistryIntegration -v
func TestTaxRegistryIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	st, err := Open(ctx, nil)
	if err != nil || st == nil {
		t.Fatalf("Open: %v (store=%v)", err, st)
	}
	defer st.Close()

	// Clean slate so the seed actually runs.
	if _, err := st.pool.Exec(ctx, `DROP TABLE IF EXISTS tax_records`); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if err := st.Migrate(ctx, "aade"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := st.SeedTax(ctx); err != nil {
		t.Fatalf("SeedTax: %v", err)
	}

	// 1) A seeded HAPPY_PATH farmer screens APPROVED with the right category.
	res, err := st.ScreenTax(ctx, "800123456", 0)
	if err != nil {
		t.Fatalf("ScreenTax seeded: %v", err)
	}
	if !res.Found || res.Status != "APPROVED" || res.ConfirmedCategory != "PROFESSIONAL" {
		t.Fatalf("seeded farmer: got %+v", res)
	}

	// 2) The TAX_REJECTION farmer screens REJECTED with a rejection code.
	res, err = st.ScreenTax(ctx, "722567890", 0)
	if err != nil {
		t.Fatalf("ScreenTax rejection: %v", err)
	}
	if res.Status != "REJECTED" || res.RejectionCode == "" {
		t.Fatalf("rejection farmer: got %+v", res)
	}

	// 3) A brand-new ΑΦΜ is unknown → dead-end (the current production bug).
	newAFM := "800999123"
	res, err = st.ScreenTax(ctx, newAFM, 0)
	if err != nil {
		t.Fatalf("ScreenTax new: %v", err)
	}
	if res.Found || res.RejectionCode != "FARMER_NOT_IN_TAX_REGISTRY" {
		t.Fatalf("new farmer before provisioning: expected not-in-registry, got %+v", res)
	}

	// 4) Provision that ΑΦΜ (what onboarding does) → now it screens APPROVED.
	if err := st.UpsertTax(ctx, TaxRecord{
		AFM: newAFM, TaxCompliant: true, ConfirmedCategory: "YOUNG",
		InsuranceActive: true, FarmerSinceYear: 2021,
	}, "provisioned"); err != nil {
		t.Fatalf("UpsertTax: %v", err)
	}
	res, err = st.ScreenTax(ctx, newAFM, 0)
	if err != nil {
		t.Fatalf("ScreenTax provisioned: %v", err)
	}
	if !res.Found || res.Status != "APPROVED" || res.ConfirmedCategory != "YOUNG" {
		t.Fatalf("new farmer after provisioning: got %+v", res)
	}

	// Seed count matches the fixtures + the one provisioned record.
	var count int
	if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM tax_records`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if want := len(mock.Dataset) + 1; count != want {
		t.Fatalf("row count = %d, want %d", count, want)
	}
	t.Logf("OK — %d tax records (%d seeded + 1 provisioned)", count, len(mock.Dataset))
}
