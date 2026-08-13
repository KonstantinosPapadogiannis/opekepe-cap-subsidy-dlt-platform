package store

import (
	"context"
	"os"
	"testing"

	"opekepe/external/internal/logx"
	"opekepe/external/internal/pg"
)

// TestBankRegistryIntegration exercises the Core Banking store against a real
// Postgres, including the PAYMENT_FAILURE → reprocess scenario.
//
// The test provisions the accounts it needs rather than relying on a compiled-in
// seed: seeding used to copy the in-memory mock fixtures into the database, and
// those fixtures are gone — real data now arrives through
// deploy/scripts/gen-external.sh, which drives the same provisioning path this
// test uses. A test that depends on demo data baked into the binary is testing
// the binary's contents, not the registry.
//
// Skipped unless DATABASE_URL is set:
//
//	DATABASE_URL=postgres://opekepe:opekepe2026@localhost:5436/bank?sslmode=disable \
//	  go test ./bank-core/store/ -run TestBankRegistryIntegration -v
func TestBankRegistryIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	db, err := pg.Open(ctx, logx.New("test"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	st := New(db)

	if _, err := db.Pool.Exec(ctx, "DROP TABLE IF EXISTS bank_accounts"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := st.Ready(ctx); err != nil {
		t.Fatalf("Ready after Migrate: %v", err)
	}

	const (
		happyAFM = "800123456"
		failAFM  = "211789012"
		newAFM   = "800999777"
	)

	// A customer whose transfers clear on the first attempt.
	if err := st.UpsertBankAccount(ctx, BankAccount{
		AFM: happyAFM, IBAN: "GR1601101250000000012300695", BankName: "Εθνική Τράπεζα",
		AccountHolder: "ΠΑΠΑΔΟΠΟΥΛΟΣ ΓΕΩΡΓΙΟΣ", Success: true, BankReference: "REF" + happyAFM,
	}, "test"); err != nil {
		t.Fatalf("provision happy: %v", err)
	}
	// The PAYMENT_FAILURE customer: attempt #1 times out, the reprocess clears.
	if err := st.UpsertBankAccount(ctx, BankAccount{
		AFM: failAFM, IBAN: "GR9608100010000001234567890", BankName: "Alpha Bank",
		AccountHolder: "ΚΩΝΣΤΑΝΤΙΝΟΥ ΜΑΡΙΑ",
		Success:       false, ErrorCode: "PAYMENT_EXECUTION_TIMEOUT", ErrorMessage: "Λήξη χρόνου εκτέλεσης",
		RetrySuccess: true, RetryBankReference: "RETRY" + failAFM,
	}, "test"); err != nil {
		t.Fatalf("provision failure scenario: %v", err)
	}

	// 1) First attempt clears with a bank reference.
	res, err := st.ExecutePayment(ctx, happyAFM, 9492.0, 1)
	if err != nil {
		t.Fatalf("ExecutePayment happy: %v", err)
	}
	if !res.Success || res.BankReference == "" {
		t.Fatalf("happy path: got %+v", res)
	}

	// 2) Attempt #1 fails with a timeout, attempt #2 (reprocess) succeeds. A
	//    timeout is an UNKNOWN outcome, not a definitive failure — which is why
	//    the connector reconciles by retrying before recording anything on-chain.
	res, err = st.ExecutePayment(ctx, failAFM, 5000.0, 1)
	if err != nil {
		t.Fatalf("ExecutePayment fail#1: %v", err)
	}
	if res.Success || res.ErrorCode != "PAYMENT_EXECUTION_TIMEOUT" {
		t.Fatalf("failure attempt#1: expected timeout, got %+v", res)
	}
	res, err = st.ExecutePayment(ctx, failAFM, 5000.0, 2)
	if err != nil {
		t.Fatalf("ExecutePayment retry: %v", err)
	}
	if !res.Success || res.BankReference == "" {
		t.Fatalf("reprocess attempt#2: expected success, got %+v", res)
	}

	// 3) An ΑΦΜ that is not a customer is ACCOUNT_NOT_FOUND — an answer, not an
	//    error. The registry returns 404 for this and the connector endorses the
	//    rejection; it must never be confused with "the bank did not respond".
	res, err = st.ExecutePayment(ctx, newAFM, 1000.0, 1)
	if err != nil {
		t.Fatalf("ExecutePayment new: %v", err)
	}
	if res.Success || res.ErrorCode != "ACCOUNT_NOT_FOUND" {
		t.Fatalf("new farmer before provisioning: got %+v", res)
	}

	// 4) Provision a valid account → the transfer now clears.
	if err := st.UpsertBankAccount(ctx, BankAccount{
		AFM: newAFM, IBAN: "GR1601101250000000012300695", BankName: "Τράπεζα Πειραιώς",
		Success: true, BankReference: "PROV" + newAFM,
	}, "provisioned"); err != nil {
		t.Fatalf("UpsertBankAccount: %v", err)
	}
	res, err = st.ExecutePayment(ctx, newAFM, 1000.0, 1)
	if err != nil {
		t.Fatalf("ExecutePayment provisioned: %v", err)
	}
	if !res.Success {
		t.Fatalf("new farmer after provisioning: got %+v", res)
	}
	t.Logf("OK — core banking: happy path, PAYMENT_FAILURE→reprocess, unknown ΑΦΜ→provisioned")
}

// TestValidateIBAN covers the structural check without needing a database, so it
// runs in the normal unit pass.
func TestValidateIBAN(t *testing.T) {
	for _, tc := range []struct {
		iban string
		want bool
	}{
		{"GR1601101250000000012300695", true},
		{"gr1601101250000000012300695", true},         // case-insensitive
		{" GR16 0110 1250 0000 0001 2300 695 ", true}, // spaces are formatting
		{"", false},
		{"GR160110125000000001230069", false},   // one short
		{"GR16011012500000000123006951", false}, // one long
		{"DE89370400440532013000", false},       // not Greek
		{"1601101250000000012300695GR", false},  // country code not leading
	} {
		if got := ValidateIBAN(tc.iban); got != tc.want {
			t.Errorf("ValidateIBAN(%q) = %v, want %v", tc.iban, got, tc.want)
		}
	}
}
