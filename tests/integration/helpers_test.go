package integration_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// Per-org backend base URLs (dev host-publish port map, tests/harness/stack.sh).
var (
	aadeURL     = envOr("OPEKEPE_TEST_AADE_URL", "http://localhost:8091")
	regionalURL = envOr("OPEKEPE_TEST_REGIONAL_URL", "http://localhost:8092")
	ministryURL = envOr("OPEKEPE_TEST_MINISTRY_URL", "http://localhost:8093")
	bankURL     = envOr("OPEKEPE_TEST_BANK_URL", "http://localhost:8094")

	keycloakURL = envOr("OPEKEPE_TEST_KEYCLOAK_URL", "http://localhost:8080")
)

// seededStaff is one acting-staff (OFFICER) account per org realm, from
// deploy/keycloak/realms/*.json — used to mint tokens for the authed write routes.
var seededStaff = map[string][2]string{
	"opekepe":  {"m.papadaki", "opekepe2026"},
	"aade":     {"e.nikolaou", "aade2026"},
	"regional": {"d.makris", "regional2026"},
	"ministry": {"k.dimou", "ministry2026"},
	"bank":     {"v.theodorou", "bank2026"},
}

var (
	tokenCache = map[string]string{}
	tokenMu    sync.Mutex
)

// orgToken mints (and caches) a Keycloak access token for an org realm via the
// Direct Access Grant, using the seeded OFFICER account and the org's public
// portal client. Skips the calling test if Keycloak or the account is unavailable,
// so the suite degrades gracefully rather than false-failing.
func orgToken(t *testing.T, org string) string {
	t.Helper()
	tokenMu.Lock()
	defer tokenMu.Unlock()
	if tok, ok := tokenCache[org]; ok {
		return tok
	}
	creds, ok := seededStaff[org]
	if !ok {
		t.Fatalf("no seeded staff account known for org %q", org)
	}
	form := url.Values{
		"grant_type": {"password"},
		"client_id":  {org + "-portal"},
		"username":   {creds[0]},
		"password":   {creds[1]},
	}
	resp, err := httpClient.PostForm(keycloakURL+"/realms/"+org+"/protocol/openid-connect/token", form)
	if err != nil {
		t.Skipf("Keycloak unreachable at %s (%v) — bring the stack up to run authed write-path tests", keycloakURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Skipf("could not mint %s token (status %d) — is the %s realm seeded?", org, resp.StatusCode, org)
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.AccessToken == "" {
		t.Skipf("empty %s token response", org)
	}
	tokenCache[org] = out.AccessToken
	return out.AccessToken
}

// postAs issues a POST authenticated as the given org's staff and returns the
// status code plus decoded JSON body. Never fatals on non-2xx — callers assert the
// status (adversarial tests expect 4xx).
func postAs(t *testing.T, url, org string, body any) (int, map[string]any) {
	t.Helper()
	return doPost(t, url, orgToken(t, org), body)
}

// postNoAuth is postAs without a token — for the "missing actor → 401" guard.
func postNoAuth(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	return doPost(t, url, "", body)
}

func doPost(t *testing.T, endpoint, token string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, reader)
	if err != nil {
		t.Fatalf("build POST %s: %v", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v\n(τρέχει το stack; ./tests/harness/stack.sh up)", endpoint, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// nonTerminalOrTerminalRequest returns a seeded entitlement requestId and whether
// it is in a terminal (COMPLETED/REJECTED) status, by scanning CouchDB. The demo
// seed drives every request to COMPLETED, so happy-path write tests adapt: they
// assert the real terminal-status 409 guard when no non-terminal request exists.
func anyEntitlementRequestID(t *testing.T) (id string, terminal bool) {
	t.Helper()
	body := getJSONBody(t, couchURL+"/"+entitlementDB+"/_find",
		`{"selector":{"docType":"entitlement_request"},"fields":["requestId","status"],"limit":50}`)
	docs, _ := body["docs"].([]any)
	for _, d := range docs {
		m, _ := d.(map[string]any)
		rid, _ := m["requestId"].(string)
		st, _ := m["status"].(string)
		if rid == "" {
			continue
		}
		isTerminal := st == "COMPLETED" || st == "REJECTED"
		if !isTerminal {
			return rid, false // prefer a non-terminal one for the happy path
		}
		id, terminal = rid, true
	}
	return id, terminal
}

// getJSONBody POSTs a CouchDB _find query (Basic auth) and returns the decoded body.
func getJSONBody(t *testing.T, endpoint, jsonBody string) map[string]any {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(jsonBody))
	req.SetBasicAuth(couchUser, couchPass)
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("CouchDB _find %s: %v", endpoint, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out
}
