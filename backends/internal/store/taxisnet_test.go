package store

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
)

// TestTaxisnetAccountsIntegration exercises the citizen Taxisnet-mock identity
// store (provisioning, self-activation, login + lockout) against a real
// Postgres. Skipped unless DATABASE_URL is set:
//
//	DATABASE_URL=postgres://opekepe:opekepe2026@localhost:5433/aade?sslmode=disable \
//	  go test ./internal/store/ -run TestTaxisnetAccountsIntegration -v
func TestTaxisnetAccountsIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	st, err := Open(ctx, nil)
	if err != nil || st == nil {
		t.Fatalf("Open: %v (store=%v)", err, st)
	}
	defer st.Close()

	for _, tbl := range []string{"taxisnet_accounts", "tax_records"} {
		if _, err := st.pool.Exec(ctx, "DROP TABLE IF EXISTS "+tbl); err != nil {
			t.Fatalf("drop %s: %v", tbl, err)
		}
	}
	if err := st.Migrate(ctx, "aade"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	const knownAFM = "800111222"    // has a tax_records row (real taxpayer)
	const strangerAFM = "800999888" // no tax_records row at all

	if err := st.UpsertTax(ctx, TaxRecord{AFM: knownAFM, TaxCompliant: true, ConfirmedCategory: "PROFESSIONAL"}, "seed"); err != nil {
		t.Fatalf("UpsertTax: %v", err)
	}

	t.Run("provision requires a tax record", func(t *testing.T) {
		if err := st.ProvisionTaxisnetAccount(ctx, strangerAFM, "Ξένος", "x@example.gr", "irrelevant1", "provisioned"); !errors.Is(err, ErrTaxisnetNoTaxRecord) {
			t.Fatalf("provision unknown AFM: got %v, want ErrTaxisnetNoTaxRecord", err)
		}
	})

	t.Run("provision without password leaves account un-activated", func(t *testing.T) {
		afm := "800111001"
		if err := st.UpsertTax(ctx, TaxRecord{AFM: afm, TaxCompliant: true}, "seed"); err != nil {
			t.Fatalf("UpsertTax: %v", err)
		}
		if err := st.ProvisionTaxisnetAccount(ctx, afm, "Νέος Αγρότης", "n@example.gr", "", "provisioned"); err != nil {
			t.Fatalf("ProvisionTaxisnetAccount: %v", err)
		}
		acct, err := st.GetTaxisnetAccount(ctx, afm)
		if err != nil {
			t.Fatalf("GetTaxisnetAccount: %v", err)
		}
		if acct == nil || acct.HasPassword || acct.Status != "provisioned" {
			t.Fatalf("got %+v, want provisioned/no password", acct)
		}
		// Logging in before activation is a distinct, named error (not "bad password").
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, "whatever1"); !errors.Is(err, ErrTaxisnetNotActivated) {
			t.Fatalf("login before activation: got %v, want ErrTaxisnetNotActivated", err)
		}
	})

	t.Run("provision with password is immediately active and rejects weak passwords", func(t *testing.T) {
		afm := "800111002"
		if err := st.UpsertTax(ctx, TaxRecord{AFM: afm, TaxCompliant: true}, "seed"); err != nil {
			t.Fatalf("UpsertTax: %v", err)
		}
		if err := st.ProvisionTaxisnetAccount(ctx, afm, "Ενεργός", "e@example.gr", "short", "provisioned"); !errors.Is(err, ErrTaxisnetWeakPassword) {
			t.Fatalf("weak password: got %v, want ErrTaxisnetWeakPassword", err)
		}
		if err := st.ProvisionTaxisnetAccount(ctx, afm, "Ενεργός", "e@example.gr", "Str0ngPass!", "provisioned"); err != nil {
			t.Fatalf("ProvisionTaxisnetAccount: %v", err)
		}
		acct, err := st.VerifyTaxisnetLogin(ctx, afm, "Str0ngPass!")
		if err != nil {
			t.Fatalf("VerifyTaxisnetLogin: %v", err)
		}
		if acct.AFM != afm || acct.FullName != "Ενεργός" {
			t.Fatalf("got %+v", acct)
		}
	})

	t.Run("re-provisioning without a password never clobbers an active status", func(t *testing.T) {
		afm := "800111003"
		if err := st.UpsertTax(ctx, TaxRecord{AFM: afm, TaxCompliant: true}, "seed"); err != nil {
			t.Fatalf("UpsertTax: %v", err)
		}
		if err := st.ProvisionTaxisnetAccount(ctx, afm, "Α", "a@example.gr", "FirstPass1", "provisioned"); err != nil {
			t.Fatalf("provision active: %v", err)
		}
		// A later provisioning call (e.g. staff editing contact details) with no
		// password must not downgrade the account back to "provisioned".
		if err := st.ProvisionTaxisnetAccount(ctx, afm, "Α Νέο Όνομα", "a2@example.gr", "", "provisioned"); err != nil {
			t.Fatalf("re-provision no password: %v", err)
		}
		acct, err := st.GetTaxisnetAccount(ctx, afm)
		if err != nil {
			t.Fatalf("GetTaxisnetAccount: %v", err)
		}
		if acct.Status != "active" || !acct.HasPassword || acct.FullName != "Α Νέο Όνομα" {
			t.Fatalf("got %+v, want still-active with updated name", acct)
		}
		// The original password must still work — it was not overwritten.
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, "FirstPass1"); err != nil {
			t.Fatalf("original password should still work: %v", err)
		}
	})

	t.Run("self-activation happy path then rejects double-activation", func(t *testing.T) {
		afm := "800111004"
		if err := st.UpsertTax(ctx, TaxRecord{AFM: afm, TaxCompliant: true}, "seed"); err != nil {
			t.Fatalf("UpsertTax: %v", err)
		}
		if err := st.ActivateTaxisnetAccount(ctx, afm, "Πρώτος", "p@example.gr", "MyOwnPass1"); err != nil {
			t.Fatalf("ActivateTaxisnetAccount: %v", err)
		}
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, "MyOwnPass1"); err != nil {
			t.Fatalf("login after activation: %v", err)
		}
		if err := st.ActivateTaxisnetAccount(ctx, afm, "Πρώτος", "p@example.gr", "AnotherPass2"); !errors.Is(err, ErrTaxisnetExists) {
			t.Fatalf("double-activation: got %v, want ErrTaxisnetExists", err)
		}
		// The second (rejected) activation must not have overwritten the password.
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, "MyOwnPass1"); err != nil {
			t.Fatalf("original password must still work after rejected re-activation: %v", err)
		}
	})

	t.Run("activation requires a tax record and a strong password", func(t *testing.T) {
		if err := st.ActivateTaxisnetAccount(ctx, strangerAFM, "Ξ", "x@example.gr", "irrelevant1"); !errors.Is(err, ErrTaxisnetNoTaxRecord) {
			t.Fatalf("unknown AFM: got %v, want ErrTaxisnetNoTaxRecord", err)
		}
		if err := st.ActivateTaxisnetAccount(ctx, knownAFM, "Κ", "k@example.gr", "short"); !errors.Is(err, ErrTaxisnetWeakPassword) {
			t.Fatalf("weak password: got %v, want ErrTaxisnetWeakPassword", err)
		}
	})

	// Regression guard for the fixed TOCTOU race: many goroutines race to
	// self-activate the SAME brand-new ΑΦΜ with different passwords. Exactly one
	// must win; every loser must observe ErrTaxisnetExists, and only the winner's
	// password must authenticate afterwards. Before the WHERE password_hash IS
	// NULL guard was added to the upsert, concurrent callers could all pass the
	// pre-check and the last writer would silently overwrite an earlier winner's
	// password — this test fails intermittently under `-race -count=20` on that
	// old code and passes reliably on the fixed atomic upsert.
	t.Run("concurrent self-activation of the same AFM: exactly one winner", func(t *testing.T) {
		afm := "800111005"
		if err := st.UpsertTax(ctx, TaxRecord{AFM: afm, TaxCompliant: true}, "seed"); err != nil {
			t.Fatalf("UpsertTax: %v", err)
		}
		const n = 8
		passwords := make([]string, n)
		for i := range passwords {
			passwords[i] = "RacerPass" + string(rune('A'+i)) + "1"
		}
		var wg sync.WaitGroup
		results := make([]error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i] = st.ActivateTaxisnetAccount(ctx, afm, "Racer", "racer@example.gr", passwords[i])
			}(i)
		}
		wg.Wait()

		wins, losses := 0, 0
		winner := -1
		for i, err := range results {
			switch {
			case err == nil:
				wins++
				winner = i
			case errors.Is(err, ErrTaxisnetExists):
				losses++
			default:
				t.Fatalf("racer %d: unexpected error %v", i, err)
			}
		}
		if wins != 1 || losses != n-1 {
			t.Fatalf("got %d wins / %d losses (want 1/%d) — race guard did not serialize activation", wins, losses, n-1)
		}
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, passwords[winner]); err != nil {
			t.Fatalf("winner's password must authenticate: %v", err)
		}
		// Only probe ONE loser password, right after the successful login above
		// (which reset failed_attempts to 0): looping over all n-1 losers would
		// itself trip the account lockout after taxisnetMaxFailedAttempts wrong
		// guesses and mask what we're actually asserting here — that a loser's
		// password was never written to the row, not that lockout works (that is
		// covered separately below).
		loserIdx := (winner + 1) % n
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, passwords[loserIdx]); !errors.Is(err, ErrTaxisnetBadPassword) {
			t.Fatalf("loser %d password must NOT authenticate, got %v", loserIdx, err)
		}
	})

	t.Run("lockout after repeated failures, and unlocks are AFM-scoped", func(t *testing.T) {
		afm := "800111006"
		other := "800111007"
		if err := st.UpsertTax(ctx, TaxRecord{AFM: afm, TaxCompliant: true}, "seed"); err != nil {
			t.Fatalf("UpsertTax: %v", err)
		}
		if err := st.UpsertTax(ctx, TaxRecord{AFM: other, TaxCompliant: true}, "seed"); err != nil {
			t.Fatalf("UpsertTax: %v", err)
		}
		if err := st.ProvisionTaxisnetAccount(ctx, afm, "Λ", "l@example.gr", "CorrectPass1", "provisioned"); err != nil {
			t.Fatalf("provision: %v", err)
		}
		if err := st.ProvisionTaxisnetAccount(ctx, other, "Ο", "o@example.gr", "OtherPass99", "provisioned"); err != nil {
			t.Fatalf("provision other: %v", err)
		}

		for i := 0; i < taxisnetMaxFailedAttempts-1; i++ {
			if _, err := st.VerifyTaxisnetLogin(ctx, afm, "WrongPass1"); !errors.Is(err, ErrTaxisnetBadPassword) {
				t.Fatalf("failure #%d: got %v, want ErrTaxisnetBadPassword", i+1, err)
			}
		}
		// The Nth failure trips the lock.
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, "WrongPass1"); !errors.Is(err, ErrTaxisnetLocked) {
			t.Fatalf("final failure: got %v, want ErrTaxisnetLocked", err)
		}
		// Locked out even with the CORRECT password.
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, "CorrectPass1"); !errors.Is(err, ErrTaxisnetLocked) {
			t.Fatalf("correct password while locked: got %v, want ErrTaxisnetLocked", err)
		}
		// The lockout is scoped to this ΑΦΜ only — an unrelated account is unaffected.
		if _, err := st.VerifyTaxisnetLogin(ctx, other, "OtherPass99"); err != nil {
			t.Fatalf("unrelated account must be unaffected by afm's lockout: %v", err)
		}
	})

	t.Run("unknown AFM and disabled account do not leak state", func(t *testing.T) {
		if _, err := st.VerifyTaxisnetLogin(ctx, "800111999", "anything12"); !errors.Is(err, ErrTaxisnetBadPassword) {
			t.Fatalf("unknown AFM: got %v, want ErrTaxisnetBadPassword (no existence leak)", err)
		}
		afm := "800111008"
		if err := st.UpsertTax(ctx, TaxRecord{AFM: afm, TaxCompliant: true}, "seed"); err != nil {
			t.Fatalf("UpsertTax: %v", err)
		}
		if err := st.ProvisionTaxisnetAccount(ctx, afm, "Δ", "d@example.gr", "DisabledPass1", "provisioned"); err != nil {
			t.Fatalf("provision: %v", err)
		}
		if _, err := st.pool.Exec(ctx, `UPDATE taxisnet_accounts SET status='disabled' WHERE afm=$1`, afm); err != nil {
			t.Fatalf("disable: %v", err)
		}
		if _, err := st.VerifyTaxisnetLogin(ctx, afm, "DisabledPass1"); !errors.Is(err, ErrTaxisnetBadPassword) {
			t.Fatalf("disabled account: got %v, want ErrTaxisnetBadPassword", err)
		}
	})

	t.Run("bcryptCost honors TAXISNET_BCRYPT_COST within range and falls back otherwise", func(t *testing.T) {
		defer os.Unsetenv("TAXISNET_BCRYPT_COST")

		os.Setenv("TAXISNET_BCRYPT_COST", "10")
		if c := bcryptCost(); c != 10 {
			t.Fatalf("got %d, want 10", c)
		}
		os.Setenv("TAXISNET_BCRYPT_COST", "not-a-number")
		if c := bcryptCost(); c != taxisnetDefaultBcryptCost {
			t.Fatalf("got %d, want default %d", c, taxisnetDefaultBcryptCost)
		}
		os.Setenv("TAXISNET_BCRYPT_COST", "999")
		if c := bcryptCost(); c != taxisnetDefaultBcryptCost {
			t.Fatalf("out-of-range: got %d, want default %d", c, taxisnetDefaultBcryptCost)
		}
	})

	t.Logf("OK — taxisnet accounts: provisioning, self-activation, activation race fix, lockout, no state-leak")
}
