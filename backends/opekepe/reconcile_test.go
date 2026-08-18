package main

import (
	"os"
	"testing"
	"time"
)

// TestOlderThan_GivesTheLiveHandlerFirstRefusal covers the rule that keeps the
// reconciler from racing the event handler for the same transaction: a state is
// only "owed" once it has sat there longer than the grace period.
func TestOlderThan_GivesTheLiveHandlerFirstRefusal(t *testing.T) {
	now := time.Now().UTC()
	fresh := now.Add(-5 * time.Second).Format(time.RFC3339)
	stuck := now.Add(-10 * time.Minute).Format(time.RFC3339)

	if olderThan(fresh, reconcileGrace) {
		t.Error("a request allocated seconds ago is still the event handler's — the sweep must not touch it")
	}
	if !olderThan(stuck, reconcileGrace) {
		t.Error("a request allocated ten minutes ago is owed and must be re-driven")
	}
}

// TestOlderThan_UndatableRecordsAreSwept pins the fail-safe direction. A record
// we cannot date is not one a live handler is plausibly still working on, and
// leaving a farmer's entitlements unissued forever is the worse failure.
func TestOlderThan_UndatableRecordsAreSwept(t *testing.T) {
	for _, ts := range []string{"", "not-a-timestamp", "2026-08-18 19:56:56"} {
		if !olderThan(ts, reconcileGrace) {
			t.Errorf("olderThan(%q) = false, want true — an undatable record must still be reconciled", ts)
		}
	}
}

func TestReconcileGraceFromEnv(t *testing.T) {
	if got := reconcileGraceFromEnv(); got != reconcileGrace {
		t.Errorf("default grace = %s, want %s", got, reconcileGrace)
	}
	t.Setenv("OPEKEPE_RECONCILE_GRACE", "5")
	if got := reconcileGraceFromEnv(); got != 5*time.Second {
		t.Errorf("grace = %s, want 5s from OPEKEPE_RECONCILE_GRACE", got)
	}
	// Nonsense must not disable the backstop.
	for _, v := range []string{"0", "-1", "soon"} {
		os.Setenv("OPEKEPE_RECONCILE_GRACE", v)
		if got := reconcileGraceFromEnv(); got != reconcileGrace {
			t.Errorf("grace for %q = %s, want the %s default", v, got, reconcileGrace)
		}
	}
}
