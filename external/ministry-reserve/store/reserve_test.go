package store

import (
	"context"
	"os"
	"testing"
)

// TestReserveIntegration exercises the Ministry's National Reserve store path
// against a real Postgres. Skipped unless DATABASE_URL is set:
//
//	DATABASE_URL=postgres://opekepe:opekepe2026@localhost:5435/ministry?sslmode=disable \
//	  go test ./ministry-reserve/store/ -run TestReserveIntegration -v
func TestReserveIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()
	const period = "2023-2027"

	st, err := Open(ctx, nil)
	if err != nil || st == nil {
		t.Fatalf("Open: %v (store=%v)", err, st)
	}
	defer st.Close()

	if _, err := st.db.Pool.Exec(ctx, "DROP TABLE IF EXISTS national_reserve"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Opening parameters now come from the Ministry's own configuration rather
	// than from constants compiled into a mock package — national policy figures
	// should be changeable by an official, not by a rebuild.
	if _, err := st.Initialise(ctx, period, Params{
		Capacity: 1_000_000, EntitlementValue: 210.0, BonusRate: 0.25,
	}); err != nil {
		t.Fatalf("Initialise: %v", err)
	}

	// 1) Freshly seeded: full capacity, nothing consumed.
	capacity, consumed, remaining, err := st.ReserveSnapshot(ctx, period)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if capacity != 1_000_000 || consumed != 0 || remaining != capacity {
		t.Fatalf("seeded snapshot: cap=%d consumed=%d rem=%d", capacity, consumed, remaining)
	}
	if v, _ := st.ReserveEntitlementValue(ctx, period); v != 210.0 {
		t.Fatalf("entitlement value = %.2f, want 210", v)
	}

	// 2) Availability gate: yes below capacity, no above.
	if ok, _, _ := st.ReserveCheckAvailability(ctx, period, 500); !ok {
		t.Fatalf("expected 500 to be available")
	}
	if ok, _, _ := st.ReserveCheckAvailability(ctx, period, capacity+1); ok {
		t.Fatalf("expected over-capacity to be unavailable")
	}

	// 3) Commit draws down consumed atomically.
	if err := st.ReserveCommit(ctx, period, 45); err != nil {
		t.Fatalf("Commit 45: %v", err)
	}
	if err := st.ReserveCommit(ctx, period, 5); err != nil {
		t.Fatalf("Commit 5: %v", err)
	}
	_, consumed, remaining, _ = st.ReserveSnapshot(ctx, period)
	if consumed != 50 || remaining != capacity-50 {
		t.Fatalf("after commits: consumed=%d rem=%d (want 50/%d)", consumed, remaining, capacity-50)
	}

	// 4) Admin reconfigure: shrink capacity + reset consumed.
	if err := st.ConfigureReserve(ctx, ReserveConfig{
		KAPPeriod: period, Capacity: 100, EntitlementValue: 220, BonusRate: 0.30, ResetConsumed: true,
	}); err != nil {
		t.Fatalf("ConfigureReserve: %v", err)
	}
	capacity, consumed, remaining, _ = st.ReserveSnapshot(ctx, period)
	if capacity != 100 || consumed != 0 || remaining != 100 {
		t.Fatalf("after reconfigure: cap=%d consumed=%d rem=%d", capacity, consumed, remaining)
	}
	// Exhaustion gate now bites at the smaller capacity.
	if ok, rem, _ := st.ReserveCheckAvailability(ctx, period, 150); ok {
		t.Fatalf("expected 150 > capacity 100 to be unavailable (rem=%d)", rem)
	}
	t.Logf("OK — national reserve: seed, availability gate, atomic commit, admin reconfigure")
}
