package store

import (
	"context"
	"os"
	"testing"
)

// TestBankRegistryIntegration exercises the Bank's Core Banking store path
// against a real Postgres, including the PAYMENT_FAILURE → retry scenario.
// Skipped unless DATABASE_URL is set:
//
//	DATABASE_URL=postgres://opekepe:opekepe2026@localhost:5436/bank?sslmode=disable \
//	  go test ./internal/store/ -run TestBankRegistryIntegration -v
func TestBankRegistryIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	st, err := Open(ctx, nil)
	if err != nil || st == nil {
		t.Fatalf("Open: %v (store=%v)", err, st)
	}
	defer st.Close()

	if _, err := st.pool.Exec(ctx, "DROP TABLE IF EXISTS bank_accounts"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if err := st.Migrate(ctx, "bank"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := st.SeedBank(ctx); err != nil {
		t.Fatalf("SeedBank: %v", err)
	}

	// 1) A HAPPY_PATH farmer's first attempt succeeds with a bank reference.
	res, err := st.ExecutePayment(ctx, "800123456", 9492.0, 1)
	if err != nil {
		t.Fatalf("ExecutePayment happy: %v", err)
	}
	if !res.Success || res.BankReference == "" {
		t.Fatalf("happy path: got %+v", res)
	}

	// 2) The PAYMENT_FAILURE farmer (Κωνσταντίνου, 211789012) fails attempt #1
	//    with a timeout, then succeeds on the reprocess (attempt #2).
	res, err = st.ExecutePayment(ctx, "211789012", 5000.0, 1)
	if err != nil {
		t.Fatalf("ExecutePayment fail#1: %v", err)
	}
	if res.Success || res.ErrorCode != "PAYMENT_EXECUTION_TIMEOUT" {
		t.Fatalf("failure attempt#1: expected timeout, got %+v", res)
	}
	res, err = st.ExecutePayment(ctx, "211789012", 5000.0, 2)
	if err != nil {
		t.Fatalf("ExecutePayment retry: %v", err)
	}
	if !res.Success || res.BankReference == "" {
		t.Fatalf("reprocess attempt#2: expected success, got %+v", res)
	}

	// 3) A brand-new ΑΦΜ has no account → ACCOUNT_NOT_FOUND until provisioned.
	newAFM := "800999777"
	res, err = st.ExecutePayment(ctx, newAFM, 1000.0, 1)
	if err != nil {
		t.Fatalf("ExecutePayment new: %v", err)
	}
	if res.Success || res.ErrorCode != "ACCOUNT_NOT_FOUND" {
		t.Fatalf("new farmer before provisioning: got %+v", res)
	}

	// 4) Provision a valid account → payment now succeeds.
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
	t.Logf("OK — core banking: happy path, PAYMENT_FAILURE→retry, new ΑΦΜ dead-end→provisioned")
}
