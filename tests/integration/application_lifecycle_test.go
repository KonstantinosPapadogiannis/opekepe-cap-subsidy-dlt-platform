// Integration coverage for the organisational write actions along the ΕΑΕ payment
// path: Ministry approve (ministry backend) and Bank execute (bank backend). These
// are signed by the backend's own Fabric identity (not self-custody), so they are
// fully integration-testable against the live stack.
//
// Focus: routing + guard behaviour that holds regardless of seed state (each write
// route is mounted only on its owning org and rejects unknown / wrong-state targets
// with a 4xx, never a silent 200). A full happy path over a specific seeded
// application id can be driven via OPEKEPE_TEST_ESCALATED_ID.
package integration_test

import (
	"fmt"
	"net/http"
	"os"
	"testing"
)

// TestMinistryApprove_RouteGuards: the Ministry backend mounts POST
// /api/applications/{id}/approve; an unknown application must be rejected (4xx).
func TestMinistryApprove_RouteGuards(t *testing.T) {
	status, body := postAs(t, fmt.Sprintf("%s/api/applications/%s/approve", ministryURL, "NONEXISTENT-APP"), "ministry", nil)
	if status < 400 || status >= 500 {
		t.Fatalf("approve unknown app: status %d, body %v — want a 4xx rejection", status, body)
	}
}

// TestBankExecute_RouteGuards: the Bank backend mounts POST
// /api/payment-orders/{id}/execute; an unknown order must be rejected (4xx).
func TestBankExecute_RouteGuards(t *testing.T) {
	status, body := postAs(t, fmt.Sprintf("%s/api/payment-orders/%s/execute", bankURL, "NONEXISTENT-ORDER"), "bank", nil)
	if status < 400 || status >= 500 {
		t.Fatalf("execute unknown order: status %d, body %v — want a 4xx rejection", status, body)
	}
}

// TestExecute_NotAvailableOnMinistry: payment execution is Bank-only; the same route
// on the Ministry backend must be absent (404), proving the On* hooks are per-org.
func TestExecute_NotAvailableOnMinistry(t *testing.T) {
	status, _ := postAs(t, fmt.Sprintf("%s/api/payment-orders/%s/execute", ministryURL, "ANY"), "ministry", nil)
	if status != http.StatusNotFound {
		t.Fatalf("execute on Ministry: status %d, want 404 (route absent)", status)
	}
}

// TestApprove_AuthRequired: the approve route is OIDC-gated — no token → 401.
func TestApprove_AuthRequired(t *testing.T) {
	status, _ := postNoAuth(t, fmt.Sprintf("%s/api/applications/%s/approve", ministryURL, "ANY"), nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("no-token approve: status %d, want 401", status)
	}
}

// TestFullApprovalToPayment drives approve → execute over a specific seeded ESCALATED
// application when its id is provided, verifying the CouchDB PAYMENT record reaches
// EXECUTED. Skipped unless OPEKEPE_TEST_ESCALATED_ID is set (seed-dependent).
func TestFullApprovalToPayment(t *testing.T) {
	appID := os.Getenv("OPEKEPE_TEST_ESCALATED_ID")
	if appID == "" {
		t.Skip("set OPEKEPE_TEST_ESCALATED_ID to a seeded ESCALATED application id to run the full approve→pay flow")
	}
	if status, body := postAs(t, fmt.Sprintf("%s/api/applications/%s/approve", ministryURL, appID), "ministry", nil); status != http.StatusOK {
		t.Fatalf("ministry approve %s: status %d, body %v", appID, status, body)
	}
	if status, body := postAs(t, fmt.Sprintf("%s/api/payment-orders/%s/execute", bankURL, appID), "bank", nil); status != http.StatusOK {
		t.Fatalf("bank execute %s: status %d, body %v", appID, status, body)
	}
	doc := getCouchDoc(t, "subsidychannel_subsidy-chaincode", "PAYMENT_RECORD::"+appID)
	if doc["status"] != "EXECUTED" {
		t.Errorf("payment record status = %v, want EXECUTED", doc["status"])
	}
}
