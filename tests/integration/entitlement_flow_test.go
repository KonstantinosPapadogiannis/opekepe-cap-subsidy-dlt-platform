// Package integration_test χτυπάει το ΖΩΝΤΑΝΟ opekepe backend REST API (όχι
// mocks, όχι colocated import από backends/) και επιβεβαιώνει ότι ό,τι
// επιστρέφει το REST layer ταιριάζει byte-for-byte με το πραγματικό
// world-state doc στο CouchDB — δηλαδή ότι backend → gateway → peer →
// chaincode → ledger είναι πραγματικά ενωμένα, όχι stub.
//
// Scope note: το πλήρες "farmer self-custody submit" flow (prepare/endorse/
// submit με ECDSA υπογραφή από το wallet) χρειάζεται ιδιωτικό κλειδί που ζει
// ΜΟΝΟ μέσα στην browser extension — δεν αναπαράγεται ρεαλιστικά από ένα Go
// integration test χωρίς να ξαναφτιάξουμε το wallet signing σε Go. Το E2E
// suite (tests/e2e) καλύπτει το submit flow μέσω πραγματικού browser. Αυτό εδώ
// καλύπτει το read path (GET /api/farmer/*, exempt από OIDC bearer-auth,
// authn.go) πάνω σε ήδη seeded δεδομένα — αρκετό για να πιάσει ένα σπασμένο
// REST↔ledger wiring χωρίς mocking.
package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

var (
	backendURL = envOr("OPEKEPE_TEST_BACKEND_URL", "http://localhost:8090")
	couchURL   = envOr("OPEKEPE_TEST_COUCHDB_URL", "http://localhost:5984")
	couchUser  = envOr("OPEKEPE_TEST_COUCHDB_USER", "admin")
	couchPass  = envOr("OPEKEPE_TEST_COUCHDB_PASSWORD", "adminpw")
	testAFM    = envOr("OPEKEPE_TEST_AFM", "449470347") // driven by tests/harness/drive-showcase.sh (deterministic: register→entitlements→ΕΑΕ)
	testPeriod = "2023-2027"

	httpClient = &http.Client{Timeout: 10 * time.Second}
)

func getJSON(t *testing.T, url string) map[string]any {
	t.Helper()
	resp, err := httpClient.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v\n(τρέχει το stack; ./tests/harness/stack.sh up ή make test-integration το κάνει αυτόματα)", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: αναμενόταν 200, ήρθε %d", url, resp.StatusCode)
	}

	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("GET %s: μη έγκυρο JSON body: %v", url, err)
	}
	return out
}

func getCouchDoc(t *testing.T, db, id string) map[string]any {
	t.Helper()
	url := fmt.Sprintf("%s/%s/%s", couchURL, db, id)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("build request %s: %v", url, err)
	}
	auth := base64.StdEncoding.EncodeToString([]byte(couchUser + ":" + couchPass))
	req.Header.Set("Authorization", "Basic "+auth)

	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CouchDB GET %s: αναμενόταν 200, ήρθε %d — υπάρχει το doc %q στο %q;", url, resp.StatusCode, id, db)
	}

	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("CouchDB GET %s: μη έγκυρο JSON body: %v", url, err)
	}
	return out
}

// TestFarmerProfile_MatchesLedgerState: GET /api/farmer/profile (REST, χωρίς
// bearer token) πρέπει να δείχνει ΑΚΡΙΒΩΣ το ίδιο docType/farmerId/fullName/
// txId με το πραγματικό FARMER::{afm} doc στο entitlement-chaincode world
// state — αν σπάσει, είτε το REST layer γύρισε stale/cache data είτε δεν
// μιλάει καν στο σωστό peer/channel.
func TestFarmerProfile_MatchesLedgerState(t *testing.T) {
	rest := getJSON(t, fmt.Sprintf("%s/api/farmer/profile?afm=%s", backendURL, testAFM))

	if rest["docType"] != "farmer" {
		t.Fatalf("REST profile: docType = %v, θέλαμε \"farmer\"", rest["docType"])
	}
	if rest["farmerId"] != testAFM {
		t.Fatalf("REST profile: farmerId = %v, θέλαμε %q", rest["farmerId"], testAFM)
	}
	txID, _ := rest["txId"].(string)
	if txID == "" {
		t.Fatal("REST profile: κενό txId — δεν φαίνεται να προέρχεται από πραγματικό commit")
	}

	ledger := getCouchDoc(t, "subsidychannel_entitlement-chaincode", "FARMER::"+testAFM)

	for _, field := range []string{"docType", "farmerId", "fullName", "txId", "registeredBy"} {
		if rest[field] != ledger[field] {
			t.Errorf("πεδίο %q διαφέρει: REST=%v, ledger=%v", field, rest[field], ledger[field])
		}
	}
}

// TestEntitlementSummary_MatchesLedgerState: το ίδιο cross-check για
// GET /api/farmer/entitlements — REST summary έναντι ENT_SUMMARY::{afm}::
// {period} doc, ΣΥΝ ένα εσωτερικό invariant (activeCount == totalCount, καμία
// ανακληθείσα entitlement σε φρέσκο seed).
func TestEntitlementSummary_MatchesLedgerState(t *testing.T) {
	rest := getJSON(t, fmt.Sprintf("%s/api/farmer/entitlements?afm=%s&period=%s", backendURL, testAFM, testPeriod))

	if rest["docType"] != "entitlement_summary" {
		t.Fatalf("REST entitlements: docType = %v, θέλαμε \"entitlement_summary\"", rest["docType"])
	}

	active, ok := rest["activeCount"].(float64)
	if !ok || active <= 0 {
		t.Fatalf("REST entitlements: activeCount = %v, θέλαμε θετικό αριθμό (seeded farmer)", rest["activeCount"])
	}
	if rest["activeCount"] != rest["totalCount"] {
		t.Errorf("activeCount (%v) != totalCount (%v) — αναμενόταν να ταιριάζουν σε φρέσκο seed χωρίς ανακλήσεις", rest["activeCount"], rest["totalCount"])
	}

	ledger := getCouchDoc(t, "subsidychannel_entitlement-chaincode", fmt.Sprintf("ENT_SUMMARY::%s::%s", testAFM, testPeriod))

	for _, field := range []string{"docType", "farmerId", "kapPeriod", "activeCount", "totalCount", "baseValue", "totalValue"} {
		if rest[field] != ledger[field] {
			t.Errorf("πεδίο %q διαφέρει: REST=%v, ledger=%v", field, rest[field], ledger[field])
		}
	}
}
