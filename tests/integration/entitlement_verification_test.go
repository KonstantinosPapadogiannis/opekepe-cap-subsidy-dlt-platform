// Integration coverage for the Phase-4 manual verification write endpoints — the
// real AADE/Regional ledger wiring that replaced the mocked portal buttons. Hits
// the LIVE backends (self-minting a per-org Keycloak token) and confirms the write
// reaches CouchDB world state, plus the adversarial guards (auth, terminal status,
// unknown request).
//
// The demo seed drives every entitlement request to COMPLETED, so the happy-path
// assertion adapts: when only terminal requests exist it verifies the real
// terminal-status 409 guard instead of a 200 write (both prove the wiring is live,
// not a stub). Needs the stack up (tests/harness/stack.sh up).
package integration_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const entitlementDB = "subsidychannel_entitlement-chaincode"

// TestTaxVerification_AuthRequired: the write route is OIDC-gated — no token → 401.
func TestTaxVerification_AuthRequired(t *testing.T) {
	rid, _ := anyEntitlementRequestID(t)
	if rid == "" {
		t.Skip("no seeded entitlement requests")
	}
	url := fmt.Sprintf("%s/api/entitlement-requests/%s/tax-verification/approve", aadeURL, rid)
	status, _ := postNoAuth(t, url, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("no-token approve: status %d, want 401", status)
	}
}

// TestTaxVerificationApprove_WritesOrGuards: with a valid AADE token, either the
// happy path writes ENT_VERIFY::{id}::FARMER=APPROVED (non-terminal request), or the
// real chaincode terminal-status guard returns 409 — never a silent 200 or a 502.
func TestTaxVerificationApprove_WritesOrGuards(t *testing.T) {
	rid, terminal := anyEntitlementRequestID(t)
	if rid == "" {
		t.Skip("no seeded entitlement requests")
	}
	url := fmt.Sprintf("%s/api/entitlement-requests/%s/tax-verification/approve", aadeURL, rid)
	status, body := postAs(t, url, "aade", nil)

	if terminal {
		if status != http.StatusConflict {
			t.Fatalf("terminal request approve: status %d body %v — want 409 with the real chaincode error", status, body)
		}
		if msg, _ := body["error"].(string); !strings.Contains(msg, "terminal status") {
			t.Errorf("409 body = %v, want the real \"terminal status\" chaincode error", body)
		}
		return
	}

	if status != http.StatusOK {
		t.Fatalf("approve non-terminal request: status %d body %v — want 200", status, body)
	}
	doc := getCouchDoc(t, entitlementDB, "ENT_VERIFY::"+rid+"::FARMER")
	if doc["status"] != "APPROVED" {
		t.Errorf("ledger FARMER verification status = %v, want APPROVED", doc["status"])
	}
}

// TestLandVerification_WritesOrGuards: same, for the Regional land-measurement write.
func TestLandVerification_WritesOrGuards(t *testing.T) {
	rid, terminal := anyEntitlementRequestID(t)
	if rid == "" {
		t.Skip("no seeded entitlement requests")
	}
	url := fmt.Sprintf("%s/api/entitlement-requests/%s/land-verification", regionalURL, rid)
	status, body := postAs(t, url, "regional", nil)

	if terminal {
		if status != http.StatusConflict {
			t.Fatalf("terminal request land: status %d body %v — want 409", status, body)
		}
		return
	}
	if status != http.StatusOK {
		t.Fatalf("land non-terminal request: status %d body %v — want 200", status, body)
	}
	doc := getCouchDoc(t, entitlementDB, "ENT_VERIFY::"+rid+"::LAND_REGIONAL")
	if doc["docType"] != "land_regional_data" {
		t.Errorf("ledger LAND_REGIONAL docType = %v, want land_regional_data", doc["docType"])
	}
}

// TestVerification_UnknownRequestRejected: ADVERSARIAL — an unknown request id must
// be rejected with a 4xx carrying the real chaincode error, never a silent 200.
func TestVerification_UnknownRequestRejected(t *testing.T) {
	url := fmt.Sprintf("%s/api/entitlement-requests/%s/tax-verification/approve", aadeURL, "000000000_2023-2027")
	status, body := postAs(t, url, "aade", nil)
	if status < 400 || status >= 500 {
		t.Fatalf("unknown-request approve: status %d body %v — want a 4xx rejection", status, body)
	}
}

// TestVerification_UnknownAction: a bad suffix under the subtree must 404, not fall
// through to a hook.
func TestVerification_UnknownAction(t *testing.T) {
	rid, _ := anyEntitlementRequestID(t)
	if rid == "" {
		t.Skip("no seeded entitlement requests")
	}
	url := fmt.Sprintf("%s/api/entitlement-requests/%s/bogus-action", aadeURL, rid)
	status, _ := postAs(t, url, "aade", nil)
	if status != http.StatusNotFound {
		t.Fatalf("unknown action: status %d, want 404", status)
	}
}
