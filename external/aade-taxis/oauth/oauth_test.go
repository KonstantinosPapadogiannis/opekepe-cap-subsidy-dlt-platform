package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

// TestMain declares, explicitly, that this test process authenticates nobody.
//
// NewServer now refuses to start when OAUTH_JWT_SECRET is unset unless
// AUTH_ENABLED is exactly "false". That guard exists because the fallback signing
// key is a constant published in oauth.go: running with it means anyone who can
// read this repository can mint a valid Taxisnet token for any ΑΦΜ, and until now
// that degradation was a log line rather than a refusal.
//
// The tests exercise the dev configuration deliberately, so they must say so
// rather than inherit it from an unset variable — which is the whole point of the
// change. This line failing to compile away is the signal that the guard works.
func TestMain(m *testing.M) {
	os.Setenv("AUTH_ENABLED", "false")
	os.Exit(m.Run())
}

var errInvalidCredentials = errors.New("λάθος ΑΦΜ ή κωδικός")

func decodeJSONBody(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode body: %v", err)
	}
}

const (
	testRedirect = "http://localhost:8181/register/callback"
	testVerifier = "s3cr3t-pkce-verifier-0123456789-abcdefghij"
)

func challengeFor(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// testServer builds a real OAuth Server (with a stub Authenticator/Activator) mounted
// on an httptest server, plus a redirect-suppressing client with a cookie jar.
func testServer(t *testing.T) (*Server, *httptest.Server, *http.Client) {
	t.Helper()
	// Setting a real secret puts NewServer in production mode, where the callback
	// allowlist is exactly what is declared here — the localhost defaults exist
	// only when the well-known dev secret is in use. Declaring it explicitly is
	// also what a deployment has to do, so the test exercises the same path.
	t.Setenv("OAUTH_JWT_SECRET", "test-secret")
	t.Setenv("OAUTH_REDIRECT_URIS", testRedirect)
	srv := NewServer(func(afm, password string) (*UserInfo, error) {
		if afm == "800000001" && password == "correct-horse" {
			return &UserInfo{Sub: "sub-1", AFM: afm, Name: "Γιώργος", Email: "g@example.gr"}, nil
		}
		return nil, errInvalidCredentials
	})
	mux := http.NewServeMux()
	srv.Mount(mux)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return srv, ts, client
}

// mintCode issues an auth code directly (bypassing the login UI) so the token-
// exchange security paths can be tested in isolation.
func mintCode(t *testing.T, srv *Server) string {
	t.Helper()
	code, err := srv.issueCode("farmer-portal", testRedirect, challengeFor(testVerifier), "S256",
		UserInfo{Sub: "sub-1", AFM: "800000001", Name: "Γιώργος", Email: "g@example.gr"})
	if err != nil {
		t.Fatalf("issueCode: %v", err)
	}
	return code
}

func postToken(t *testing.T, ts *httptest.Server, client *http.Client, code, verifier string) *http.Response {
	t.Helper()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"client_id":     {"farmer-portal"},
		"redirect_uri":  {testRedirect},
	}
	resp, err := client.PostForm(ts.URL+"/oauth/token", form)
	if err != nil {
		t.Fatalf("POST /oauth/token: %v", err)
	}
	return resp
}

func TestVerifyPKCE(t *testing.T) {
	ch := challengeFor(testVerifier)
	if !verifyPKCE(ch, "S256", testVerifier) {
		t.Error("verifyPKCE rejected a valid S256 verifier")
	}
	if verifyPKCE(ch, "S256", "wrong-verifier") {
		t.Error("verifyPKCE accepted a wrong verifier")
	}
	// The "plain" method is deliberately unsupported (S256 only).
	if verifyPKCE(testVerifier, "plain", testVerifier) {
		t.Error("verifyPKCE accepted the plain method")
	}
}

func TestTokenExchange_HappyThenReplay(t *testing.T) {
	srv, ts, client := testServer(t)
	code := mintCode(t, srv)

	// Valid exchange → 200 + a Bearer access token.
	resp := postToken(t, ts, client, code, testVerifier)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("token status = %d, want 200", resp.StatusCode)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	decodeJSONBody(t, resp, &tok)
	if tok.AccessToken == "" || tok.TokenType != "Bearer" {
		t.Fatalf("token response = %+v, want a Bearer access_token", tok)
	}

	// REPLAY: the auth code is single-use — a second exchange must fail invalid_grant.
	replay := postToken(t, ts, client, code, testVerifier)
	if replay.StatusCode != http.StatusBadRequest {
		t.Errorf("replayed code status = %d, want 400 invalid_grant", replay.StatusCode)
	}

	// The issued token authenticates against /oauth/userinfo.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/oauth/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	ui, err := client.Do(req)
	if err != nil {
		t.Fatalf("userinfo: %v", err)
	}
	if ui.StatusCode != http.StatusOK {
		t.Fatalf("userinfo status = %d, want 200", ui.StatusCode)
	}
	var user UserInfo
	decodeJSONBody(t, ui, &user)
	if user.AFM != "800000001" {
		t.Errorf("userinfo AFM = %q, want 800000001", user.AFM)
	}
}

func TestTokenExchange_TamperedPKCERejected(t *testing.T) {
	// A stolen auth code without the matching code_verifier is useless — this is the
	// whole point of PKCE. Wrong verifier → invalid_grant, no token issued.
	srv, ts, client := testServer(t)
	code := mintCode(t, srv)
	resp := postToken(t, ts, client, code, "attacker-does-not-know-the-verifier")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("tampered-PKCE status = %d, want 400", resp.StatusCode)
	}
}

func TestUserinfo_TamperedTokenRejected(t *testing.T) {
	_, ts, client := testServer(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/oauth/userinfo", nil)
	req.Header.Set("Authorization", "Bearer not.a.valid.jwt")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("userinfo: %v", err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("tampered-token userinfo status = %d, want 401", resp.StatusCode)
	}
}

func TestFullAuthorizeLoginFlow(t *testing.T) {
	_, ts, client := testServer(t)
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {"farmer-portal"},
		"redirect_uri":          {testRedirect},
		"state":                 {"xyz-state"},
		"code_challenge":        {challengeFor(testVerifier)},
		"code_challenge_method": {"S256"},
	}

	// 1) GET /authorize renders the login page and sets the double-submit CSRF cookie.
	authResp, err := client.Get(ts.URL + "/oauth/authorize?" + q.Encode())
	if err != nil {
		t.Fatalf("GET /authorize: %v", err)
	}
	if authResp.StatusCode != http.StatusOK {
		t.Fatalf("authorize status = %d, want 200", authResp.StatusCode)
	}
	csrf := csrfFromJar(client, ts.URL)
	if csrf == "" {
		t.Fatal("no CSRF cookie set by /authorize")
	}

	// 2) POST /login with matching CSRF cookie+field and valid credentials → 302 with code.
	form := url.Values{}
	for k, v := range q {
		form[k] = v
	}
	form.Set("afm", "800000001")
	form.Set("password", "correct-horse")
	form.Set("csrf_token", csrf)
	loginResp, err := client.PostForm(ts.URL+"/oauth/login", form)
	if err != nil {
		t.Fatalf("POST /login: %v", err)
	}
	if loginResp.StatusCode != http.StatusFound {
		t.Fatalf("login status = %d, want 302 redirect", loginResp.StatusCode)
	}
	loc := loginResp.Header.Get("Location")
	if !strings.Contains(loc, "code=") || !strings.Contains(loc, "state=xyz-state") {
		t.Errorf("redirect Location = %q, want a code and the echoed state", loc)
	}

	// 3) A wrong password does NOT redirect to the client (no code issued).
	bad := url.Values{}
	for k, v := range form {
		bad[k] = v
	}
	bad.Set("password", "wrong")
	bad.Set("csrf_token", csrfFromJar(client, ts.URL))
	badResp, err := client.PostForm(ts.URL+"/oauth/login", bad)
	if err != nil {
		t.Fatalf("POST /login(bad): %v", err)
	}
	if badResp.StatusCode == http.StatusFound {
		t.Error("login with wrong password returned a redirect (code issued), want a re-render")
	}
}

func csrfFromJar(client *http.Client, rawURL string) string {
	u, _ := url.Parse(rawURL)
	for _, c := range client.Jar.Cookies(u) {
		if c.Name == "taxisnet_csrf" {
			return c.Value
		}
	}
	return ""
}

// TestRedirectAllowlistIsExactInProduction pins the security property behind the
// OAUTH_JWT_SECRET signal: a deployment that sets a real signing secret gets the
// callbacks it declared and NOTHING else.
//
// The localhost entries used to be appended unconditionally, so
// http://localhost:8181/register/callback stayed a registered callback for the
// farmer-portal client in production — a second place an authorisation code could
// be asked to land. The regression is silent (every real login keeps working), so
// it needs a test rather than review to stay fixed.
func TestRedirectAllowlistIsExactInProduction(t *testing.T) {
	t.Setenv("OAUTH_JWT_SECRET", "a-real-secret")
	t.Setenv("OAUTH_REDIRECT_URIS", "https://portal.example.gr/register/callback")

	srv := NewServer(func(afm, password string) (*UserInfo, error) { return nil, errInvalidCredentials })
	got := srv.Clients["farmer-portal"].RedirectURIs

	if len(got) != 1 || got[0] != "https://portal.example.gr/register/callback" {
		t.Fatalf("production allowlist must be exactly the declared callback, got %q", got)
	}
	for _, u := range got {
		if strings.Contains(u, "localhost") {
			t.Fatalf("dev redirect_uri leaked into a production allowlist: %q", u)
		}
	}
}

// TestDevKeepsLocalhostRedirects — the flip side: with no secret set we are in dev,
// where the well-known fallback secret and the localhost callbacks are what make
// `npm run dev` work without any configuration at all.
func TestDevKeepsLocalhostRedirects(t *testing.T) {
	t.Setenv("OAUTH_JWT_SECRET", "")
	t.Setenv("OAUTH_REDIRECT_URIS", "")

	srv := NewServer(func(afm, password string) (*UserInfo, error) { return nil, errInvalidCredentials })
	got := srv.Clients["farmer-portal"].RedirectURIs

	if len(got) == 0 {
		t.Fatal("dev mode must keep the localhost callbacks")
	}
	var found bool
	for _, u := range got {
		if u == "http://localhost:8181/register/callback" {
			found = true
		}
	}
	if !found {
		t.Fatalf("dev mode lost its localhost callback, got %q", got)
	}
}
