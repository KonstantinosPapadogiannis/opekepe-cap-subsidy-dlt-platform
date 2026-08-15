// Package oauth provides a minimal OAuth2 Authorization Server (code + PKCE)
// for the Taxisnet-mock citizen identity flow.
package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// DevJWTSecretFallback is the shared dev/demo signing secret used when
// OAUTH_JWT_SECRET is unset. It must be identical across the AADE backend
// (issues Taxisnet-login JWTs) and the OPEKEPE backend (validates them), so a
// per-process random fallback isn't an option — the secret has to be a single,
// well-known constant here rather than duplicated as literals in each caller
// (duplication risks one copy silently drifting and breaking cross-service
// verification). Production deployments must set OAUTH_JWT_SECRET explicitly;
// NewServer logs a warning when this fallback is in use.
const DevJWTSecretFallback = "opekepe-taxisnet-dev-secret-change-in-prod" // #nosec G101 -- intentional, documented dev-only placeholder, not a real credential; used only when OAUTH_JWT_SECRET is unset, and logs a warning when it is

// Client describes a registered OAuth client.
type Client struct {
	ID           string
	RedirectURIs []string
}

// UserInfo returned after successful Taxisnet authentication.
type UserInfo struct {
	Sub   string `json:"sub"`
	AFM   string `json:"afm"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Authenticator validates Taxisnet credentials (ΑΦΜ + password).
type Authenticator func(afm, password string) (*UserInfo, error)

// Activator provisions a citizen's own password on first-time activation. Wired
// by the AADE backend to the taxisnet_accounts store; nil when activation is
// delegated to an external IdP (TAXISNET_MODE=gsis).
type Activator func(afm, fullName, email, password string) error

// Server is an in-memory OAuth2 authorization server.
type Server struct {
	Clients   map[string]Client
	Auth      Authenticator
	Activate  Activator
	JWTSecret []byte
	TokenTTL  time.Duration
	mu        sync.Mutex
	codes     map[string]authCode
}

type authCode struct {
	ClientID            string
	RedirectURI         string
	CodeChallenge       string
	CodeChallengeMethod string
	User                UserInfo
	Expires             time.Time
}

// NewServer creates an OAuth server with default farmer-portal client.
// NewServer builds the Taxisnet OAuth server.
//
// Whether this is a development or a production deployment is decided by ONE
// signal: OAUTH_JWT_SECRET. That key is the entire security of the Taxisnet
// login — the AADE backend signs the token with it and the OPEKEPE backend
// verifies it, so anyone holding it can mint a valid token for ANY ΑΦΜ. A
// deployment that sets a real one is production, by definition, and everything
// that only makes sense in dev has to disappear at the same moment.
//
// Two things used to survive that transition and must not:
//
//   - The localhost redirect_uris were appended unconditionally, so
//     http://localhost:8181/register/callback stayed a valid callback for the
//     farmer-portal client in production. An authorisation code is only ever
//     supposed to come back to the real portal; leaving a dev target registered
//     hands an attacker a second place to try to have one delivered.
//   - An unset secret fell back to a constant that is published in this very
//     file, logged a line, and carried on serving. A missing or mistyped env var
//     in production therefore degraded — silently, from the operator's point of
//     view — into "anyone can forge a login for any taxpayer".
//
// Now: real secret ⇒ the allowlist is EXACTLY what OAUTH_REDIRECT_URIS declares,
// and refusing to declare it is a startup failure rather than a silent default.
func NewServer(auth Authenticator) *Server {
	secret := os.Getenv("OAUTH_JWT_SECRET")
	prod := secret != ""

	var redirects []string
	if !prod {
		// FAIL CLOSED. The fallback below is a constant published in this file, so
		// running with it means anyone who can read the repository can mint a valid
		// Taxisnet token for any ΑΦΜ. Until now that was a log line and the service
		// carried on — a missing env var quietly became a total authentication
		// bypass, and the only evidence was one warning in a stream nobody reads.
		//
		// AUTH_ENABLED is the deployment's own declaration that it expects real
		// authentication (it already gates the Keycloak middleware in every
		// connector). If it is anything but an explicit "false", an unset
		// OAUTH_JWT_SECRET is a configuration error and the process refuses to
		// start. Dev keeps working by setting AUTH_ENABLED=false, which is an
		// explicit statement rather than an omission.
		if strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_ENABLED"))) != "false" {
			log.Fatal("oauth: OAUTH_JWT_SECRET is unset while AUTH_ENABLED is not \"false\" — refusing to start. " +
				"The built-in fallback secret is published in this source file: running with it lets anyone " +
				"forge a Taxisnet login for any ΑΦΜ. Set OAUTH_JWT_SECRET, or set AUTH_ENABLED=false to state " +
				"explicitly that this deployment is not authenticating anyone.")
		}
		secret = DevJWTSecretFallback
		log.Print("oauth: AUTH_ENABLED=false and OAUTH_JWT_SECRET unset — using the well-known dev secret " +
			"and dev redirect_uris. This deployment authenticates NOBODY; never expose it.")
		redirects = []string{
			"http://localhost:8181/register/callback",
			"http://localhost:5174/register/callback",
		}
	}

	for _, u := range strings.Split(os.Getenv("OAUTH_REDIRECT_URIS"), ",") {
		if t := strings.TrimSpace(u); t != "" {
			redirects = append(redirects, t)
		}
	}

	if prod && auth != nil && len(redirects) == 0 {
		// Fatal on purpose. Starting with an empty allowlist would reject every
		// real login, and the failure would surface to operators as "OAuth is
		// broken" long after the deploy — not as the missing setting it is.
		//
		// Only for an ISSUER, though. auth == nil is the validator-only server the
		// OPEKEPE backend builds (registration.go): it verifies tokens the AADE
		// backend signed and never runs an authorisation-code flow, so it has no
		// callback to declare and an empty allowlist costs it nothing. Fatal-ing
		// there took down a backend over a setting it cannot use — and with it the
		// portal, whose nginx cannot resolve an upstream that is crash-looping,
		// so the visible symptom was a dead portal several layers from the cause.
		log.Fatal("oauth: OAUTH_JWT_SECRET is set (production) but OAUTH_REDIRECT_URIS is empty — " +
			"declare the portal's exact callback, e.g. OAUTH_REDIRECT_URIS=https://<domain>/register/callback")
	}
	return &Server{
		Clients: map[string]Client{
			"farmer-portal": {ID: "farmer-portal", RedirectURIs: redirects},
		},
		Auth:      auth,
		JWTSecret: []byte(secret),
		TokenTTL:  time.Hour,
		codes:     make(map[string]authCode),
	}
}

// Mount registers OAuth routes on mux.
func (s *Server) Mount(mux *http.ServeMux) {
	mux.HandleFunc("/oauth/authorize", s.handleAuthorize)
	mux.HandleFunc("/oauth/login", s.handleLogin)
	mux.HandleFunc("/oauth/activate", s.handleActivate)
	mux.HandleFunc("/oauth/token", s.handleToken)
	mux.HandleFunc("/oauth/userinfo", s.handleUserinfo)
}

// oauthParams are the PKCE authorize parameters threaded through the login and
// activation forms so the flow can resume after the user authenticates.
type oauthParams struct {
	ClientID      string
	RedirectURI   string
	State         string
	CodeChallenge string
	Method        string
}

func readParams(get func(string) string) oauthParams {
	p := oauthParams{
		ClientID:      get("client_id"),
		RedirectURI:   get("redirect_uri"),
		State:         get("state"),
		CodeChallenge: get("code_challenge"),
		Method:        get("code_challenge_method"),
	}
	if p.Method == "" {
		p.Method = "S256"
	}
	return p
}

func (p oauthParams) vars() map[string]string {
	return map[string]string{
		"client_id":             p.ClientID,
		"redirect_uri":          p.RedirectURI,
		"state":                 p.State,
		"code_challenge":        p.CodeChallenge,
		"code_challenge_method": p.Method,
	}
}

// authorizeURL rebuilds the /oauth/authorize link (used to resume the flow after
// a failed login or a successful activation).
func (p oauthParams) authorizeURL(extra map[string]string) string {
	v := url.Values{}
	v.Set("response_type", "code")
	v.Set("client_id", p.ClientID)
	v.Set("redirect_uri", p.RedirectURI)
	v.Set("state", p.State)
	v.Set("code_challenge", p.CodeChallenge)
	v.Set("code_challenge_method", p.Method)
	for k, val := range extra {
		v.Set(k, val)
	}
	return "/oauth/authorize?" + v.Encode()
}

// --- CSRF (double-submit cookie) -------------------------------------------

const csrfCookie = "taxisnet_csrf"

// setCSRF issues a double-submit CSRF cookie; HttpOnly is deliberately false so
// the login/activation form's JS can read it back as the csrf_token form value.
// Secure is derived from the request itself (TLS or a trusted reverse-proxy
// header) rather than hardcoded, since this flow also runs in plain-HTTP local
// dev/integration-test environments where a hardcoded Secure cookie would
// silently stop round-tripping.
func setCSRF(w http.ResponseWriter, r *http.Request) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	tok := base64.RawURLEncoding.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- HttpOnly:false is required by the double-submit pattern (JS reads it back); Secure is set per-request scheme, not hardcoded
		Name: csrfCookie, Value: tok, Path: "/",
		SameSite: http.SameSiteLaxMode, MaxAge: 900, HttpOnly: false,
		Secure: isRequestSecure(r),
	})
	return tok
}

// isRequestSecure reports whether r arrived over TLS, directly or via a
// terminating reverse proxy that sets the standard forwarded-proto header.
func isRequestSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func checkCSRF(r *http.Request) bool {
	c, err := r.Cookie(csrfCookie)
	if err != nil || c.Value == "" {
		return false
	}
	got := r.FormValue("csrf_token")
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(got)) == 1
}

// rawTemplateKeys hold pre-sanitised HTML and must not be re-escaped.
var rawTemplateKeys = map[string]bool{"notice": true}

// render fills {{key}} placeholders (HTML-escaped, except raw keys) and writes.
func render(w http.ResponseWriter, status int, tmpl string, vars map[string]string) {
	out := tmpl
	for k, v := range vars {
		if !rawTemplateKeys[k] {
			v = htmlEscape(v)
		}
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, out)
}

func (s *Server) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	p := readParams(r.URL.Query().Get)
	if err := s.validateAuthorize(p.ClientID, p.RedirectURI, p.CodeChallenge, p.Method); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	vars := p.vars()
	vars["csrf_token"] = setCSRF(w, r)
	vars["notice"] = ""
	if r.URL.Query().Get("activated") == "1" {
		vars["notice"] = `<p class="ok">✓ Ο λογαριασμός ενεργοποιήθηκε. Συνδεθείτε με το ΑΦΜ και τον νέο σας κωδικό.</p>`
	}
	render(w, http.StatusOK, taxisnetLoginHTML, vars)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	p := readParams(r.FormValue)
	if err := s.validateAuthorize(p.ClientID, p.RedirectURI, p.CodeChallenge, p.Method); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !checkCSRF(r) {
		s.renderLoginError(w, r, p, "Η συνεδρία έληξε. Δοκιμάστε ξανά.")
		return
	}
	afm := strings.TrimSpace(r.FormValue("afm"))
	password := r.FormValue("password")
	user, err := s.Auth(afm, password)
	if err != nil {
		s.renderLoginError(w, r, p, err.Error())
		return
	}
	code, err := s.issueCode(p.ClientID, p.RedirectURI, p.CodeChallenge, p.Method, *user)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	redir, _ := url.Parse(p.RedirectURI)
	params := redir.Query()
	params.Set("code", code)
	if p.State != "" {
		params.Set("state", p.State)
	}
	redir.RawQuery = params.Encode()
	http.Redirect(w, r, redir.String(), http.StatusFound)
}

// renderLoginError re-renders the login page with an inline error, preserving
// the OAuth params and issuing a fresh CSRF token.
func (s *Server) renderLoginError(w http.ResponseWriter, r *http.Request, p oauthParams, msg string) {
	vars := p.vars()
	vars["csrf_token"] = setCSRF(w, r)
	vars["notice"] = `<p class="err">` + htmlEscape(msg) + `</p>`
	render(w, http.StatusUnauthorized, taxisnetLoginHTML, vars)
}

// handleActivate lets a first-time citizen (known taxpayer, no password yet) set
// their own Taxisnet password: ΑΦΜ + κωδικός, no κλειδάριθμος.
func (s *Server) handleActivate(w http.ResponseWriter, r *http.Request) {
	if s.Activate == nil {
		http.Error(w, "activation not available", http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodGet:
		p := readParams(r.URL.Query().Get)
		vars := p.vars()
		vars["csrf_token"] = setCSRF(w, r)
		vars["notice"] = ""
		render(w, http.StatusOK, taxisnetActivateHTML, vars)
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		p := readParams(r.FormValue)
		if !checkCSRF(r) {
			s.renderActivateError(w, r, p, "Η συνεδρία έληξε. Δοκιμάστε ξανά.")
			return
		}
		afm := strings.TrimSpace(r.FormValue("afm"))
		fullName := strings.TrimSpace(r.FormValue("full_name"))
		email := strings.TrimSpace(r.FormValue("email"))
		password := r.FormValue("password")
		confirm := r.FormValue("password_confirm")
		if password != confirm {
			s.renderActivateError(w, r, p, "Οι κωδικοί δεν ταιριάζουν.")
			return
		}
		if err := s.Activate(afm, fullName, email, password); err != nil {
			s.renderActivateError(w, r, p, err.Error())
			return
		}
		http.Redirect(w, r, p.authorizeURL(map[string]string{"activated": "1"}), http.StatusFound)
	default:
		http.Error(w, "GET or POST only", http.StatusMethodNotAllowed)
	}
}

func (s *Server) renderActivateError(w http.ResponseWriter, r *http.Request, p oauthParams, msg string) {
	vars := p.vars()
	vars["csrf_token"] = setCSRF(w, r)
	vars["notice"] = `<p class="err">` + htmlEscape(msg) + `</p>`
	render(w, http.StatusBadRequest, taxisnetActivateHTML, vars)
}

// originAllowed reports whether a browser Origin belongs to a registered client
// (derived from its redirect URIs). Used to scope CORS on the token/userinfo
// endpoints, which the farmer SPA fetches cross-origin (portal :8181 → IdP :8182).
func (s *Server) originAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	for _, c := range s.Clients {
		for _, ru := range c.RedirectURIs {
			if u, err := url.Parse(ru); err == nil && origin == u.Scheme+"://"+u.Host {
				return true
			}
		}
	}
	return false
}

// cors applies CORS headers for allowed origins and answers the CORS preflight
// (OPTIONS). Returns true when the request was a preflight now fully handled.
func (s *Server) cors(w http.ResponseWriter, r *http.Request) bool {
	if origin := r.Header.Get("Origin"); s.originAllowed(origin) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		h.Add("Vary", "Origin")
		h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		h.Set("Access-Control-Max-Age", "600")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
	if s.cors(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	grant := r.FormValue("grant_type")
	if grant != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}
	code := r.FormValue("code")
	verifier := r.FormValue("code_verifier")
	clientID := r.FormValue("client_id")
	redirectURI := r.FormValue("redirect_uri")

	s.mu.Lock()
	ac, ok := s.codes[code]
	if ok {
		delete(s.codes, code)
	}
	s.mu.Unlock()

	if !ok || time.Now().After(ac.Expires) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	if ac.ClientID != clientID || ac.RedirectURI != redirectURI {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	if !verifyPKCE(ac.CodeChallenge, ac.CodeChallengeMethod, verifier) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "pkce verification failed"})
		return
	}

	access, err := s.signAccessToken(ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   int(s.TokenTTL.Seconds()),
	})
}

func (s *Server) handleUserinfo(w http.ResponseWriter, r *http.Request) {
	if s.cors(w, r) {
		return
	}
	user, err := s.userFromBearer(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// ValidateAccessToken parses and validates a Bearer access token.
func (s *Server) ValidateAccessToken(tokenStr string) (*UserInfo, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.JWTSecret, nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid token")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}
	return &UserInfo{
		Sub:   claimStr(claims, "sub"),
		AFM:   claimStr(claims, "afm"),
		Name:  claimStr(claims, "name"),
		Email: claimStr(claims, "email"),
	}, nil
}

func (s *Server) userFromBearer(r *http.Request) (*UserInfo, error) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil, errors.New("missing bearer")
	}
	return s.ValidateAccessToken(strings.TrimPrefix(h, "Bearer "))
}

func (s *Server) validateAuthorize(clientID, redirectURI, codeChallenge, method string) error {
	if clientID == "" || redirectURI == "" || codeChallenge == "" {
		return errors.New("missing required OAuth parameters")
	}
	if method != "S256" {
		return errors.New("code_challenge_method must be S256")
	}
	c, ok := s.Clients[clientID]
	if !ok {
		return errors.New("unknown client_id")
	}
	allowed := false
	for _, u := range c.RedirectURIs {
		if u == redirectURI {
			allowed = true
			break
		}
	}
	if !allowed {
		return errors.New("invalid redirect_uri")
	}
	return nil
}

func (s *Server) issueCode(clientID, redirectURI, challenge, method string, user UserInfo) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	code := base64.RawURLEncoding.EncodeToString(b)
	s.mu.Lock()
	s.codes[code] = authCode{
		ClientID: clientID, RedirectURI: redirectURI,
		CodeChallenge: challenge, CodeChallengeMethod: method,
		User: user, Expires: time.Now().Add(5 * time.Minute),
	}
	s.mu.Unlock()
	return code, nil
}

func (s *Server) signAccessToken(user UserInfo) (string, error) {
	claims := jwt.MapClaims{
		"sub":   user.Sub,
		"afm":   user.AFM,
		"name":  user.Name,
		"email": user.Email,
		"iss":   "taxisnet-mock",
		"exp":   time.Now().Add(s.TokenTTL).Unix(),
		"iat":   time.Now().Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.JWTSecret)
}

func verifyPKCE(challenge, method, verifier string) bool {
	if method != "S256" {
		return false
	}
	h := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(h[:])
	return computed == challenge
}

func claimStr(c jwt.MapClaims, key string) string {
	if v, ok := c[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

const taxisnetPageCSS = `:root{color-scheme:light}
*{box-sizing:border-box}
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;background:#eef2f7;margin:0;min-height:100vh;display:flex;flex-direction:column}
.govbar{background:#003375;color:#fff;padding:.55rem 1.25rem;display:flex;flex-wrap:wrap;align-items:center;gap:.5rem;font-size:.75rem;letter-spacing:.02em}
.govbar strong{font-weight:700}
.govbar .sep{opacity:.45;margin:0 .1rem}
.main{flex:1;display:flex;align-items:center;justify-content:center;padding:2.5rem 1.5rem}
.card{width:100%;max-width:400px;background:#fff;border-radius:14px;box-shadow:0 1px 2px rgba(0,0,0,.04),0 16px 32px -12px rgba(0,51,117,.18);padding:2.5rem 2.25rem;border:1px solid #e2e8f0}
.brand{display:flex;align-items:center;gap:.85rem;margin-bottom:1.5rem}
.brand-text p{margin:0}
.brand-text p:first-child{font-weight:800;color:#003375;font-size:1rem;letter-spacing:.02em;line-height:1.25}
.brand-text p:last-child{color:#8592a6;font-size:.72rem;margin-top:.15rem}
.badge{display:inline-flex;align-items:center;gap:.4rem;background:#e8f0fe;color:#003375;padding:.3rem .7rem;border-radius:999px;font-size:.7rem;font-weight:700;letter-spacing:.03em;margin-bottom:1rem}
h1{color:#0f172a;font-size:1.5rem;font-weight:800;margin:0 0 .4rem;letter-spacing:-.01em}
.sub{color:#64748b;font-size:.875rem;margin:0 0 1.75rem;line-height:1.5}
label{display:block;font-size:.8rem;font-weight:600;margin:1.35rem 0 .4rem;color:#334155}
input{width:100%;padding:.7rem .85rem;border:1.5px solid #cbd5e1;border-radius:8px;font-size:.95rem;color:#0f172a;background:#fff;box-sizing:border-box;transition:border-color .15s,box-shadow .15s}
input:focus{outline:none;border-color:#1e40af;box-shadow:0 0 0 3px rgba(30,64,175,.15)}
button{width:100%;margin-top:1.75rem;padding:.85rem;background:#003375;color:#fff;border:none;border-radius:8px;font-size:.95rem;font-weight:700;cursor:pointer;transition:background .15s}
button:hover{background:#00285c}
button:focus-visible{outline:3px solid rgba(30,64,175,.35);outline-offset:2px}
.err{display:flex;gap:.5rem;align-items:flex-start;background:#fef2f2;color:#b91c1c;border:1px solid #fecaca;padding:.7rem .9rem;border-radius:8px;font-size:.85rem;margin:0 0 1.25rem;line-height:1.4}
.ok{background:#f0fdf4;color:#15803d;border:1px solid #bbf7d0;padding:.7rem .9rem;border-radius:8px;font-size:.85rem;margin:0 0 1.25rem;line-height:1.4}
.alt{margin-top:1.75rem;text-align:center;font-size:.85rem;color:#64748b}
.alt a{color:#003375;font-weight:600;text-decoration:none}
.alt a:hover{text-decoration:underline}
.foot{text-align:center;font-size:.7rem;color:#94a3b8;margin-top:1.75rem}
@media (max-width:480px){.card{padding:2rem 1.5rem;border-radius:10px}.govbar{font-size:.68rem}}`

// aadeEmblem is the ΑΑΔΕ brand seal — the real generated studio badge used across
// the org's React portals (public/brand, OrgLogo.tsx), embedded here for the
// Taxisnet OAuth login/consent page so the branding matches everywhere.
const aadeEmblem = `<img width="44" height="44" alt="ΑΑΔΕ" style="border-radius:8px;display:block" src="data:image/png;base64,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" />`

// greekFlag is a small inline rendition of the national flag used in the
// gov.gr-style top bar shown on every Greek public-sector portal.
const greekFlag = `<svg width="20" height="14" viewBox="0 0 27 18" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
<rect width="27" height="18" fill="#0D5EAF"/>
<g fill="#fff"><rect y="2" width="27" height="2"/><rect y="6" width="27" height="2"/><rect y="10" width="27" height="2"/><rect y="14" width="27" height="2"/></g>
<rect width="10" height="10" fill="#0D5EAF"/>
<rect x="4" width="2" height="10" fill="#fff"/>
<rect y="4" width="10" height="2" fill="#fff"/>
</svg>`

const taxisnetGovbar = `<div class="govbar">` + greekFlag + `
<strong>ΕΛΛΗΝΙΚΗ ΔΗΜΟΚΡΑΤΙΑ</strong><span class="sep">·</span><span>Ανεξάρτητη Αρχή Δημοσίων Εσόδων</span>
</div>`

// Οι διαδρομές των φορμών παρακάτω είναι ΣΧΕΤΙΚΕΣ ("login", όχι "/oauth/login"),
// και αυτό είναι λειτουργική απαίτηση, όχι στυλ. Ο IdP σερβίρεται σε δύο διαφορετικά
// σημεία προσάρτησης: απευθείας στο /oauth/... μέσα στο mesh, και κάτω από το
// /taxisnet/oauth/... όταν τον προωθεί ο δημόσιος satellite (deploy/infra/oracle).
// Μια απόλυτη διαδρομή επιλύεται από τον browser ως προς το ORIGIN, οπότε η φόρμα
// του πολίτη υπέβαλλε στο https://<δημόσιο-domain>/oauth/login — διαδρομή που δεν
// προωθείται πουθενά και την έπιανε το location των στατικών αρχείων: nginx 405,
// με τη σελίδα login να έχει εμφανιστεί κανονικά. Όλα τα routes είναι /oauth/<leaf>
// χωρίς trailing slash, άρα η σχετική διαδρομή δίνει το σωστό αποτέλεσμα και στις
// δύο τοποθετήσεις — και σε όποια τρίτη προκύψει.
const taxisnetLoginHTML = `<!DOCTYPE html>
<html lang="el"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Σύνδεση Taxisnet</title>
<style>` + taxisnetPageCSS + `</style></head><body>
` + taxisnetGovbar + `
<main class="main"><div class="card">
<div class="brand">` + aadeEmblem + `<div class="brand-text"><p>Α.Α.Δ.Ε.</p><p>Ανεξάρτητη Αρχή Δημοσίων Εσόδων</p></div></div>
<p class="badge">TAXISnet · Ταυτοποίηση</p>
<h1>Σύνδεση πολίτη</h1>
<p class="sub">Ταυτοποίηση για πρόσβαση στην πύλη ΟΠΕΚΕΠΕ</p>
{{notice}}
<form method="POST" action="login">
<input type="hidden" name="redirect_uri" value="{{redirect_uri}}">
<input type="hidden" name="client_id" value="{{client_id}}">
<input type="hidden" name="state" value="{{state}}">
<input type="hidden" name="code_challenge" value="{{code_challenge}}">
<input type="hidden" name="code_challenge_method" value="{{code_challenge_method}}">
<input type="hidden" name="csrf_token" value="{{csrf_token}}">
<label for="afm">ΑΦΜ</label><input id="afm" name="afm" required pattern="[0-9]+" inputmode="numeric" autocomplete="username">
<label for="password">Κωδικός Taxisnet</label><input id="password" name="password" type="password" required autocomplete="current-password">
<button type="submit">Σύνδεση</button>
</form>
<p class="foot">© 2026 Α.Α.Δ.Ε. — Επίσημη πύλη Taxisnet</p>
</div></main></body></html>`

const taxisnetActivateHTML = `<!DOCTYPE html>
<html lang="el"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Ενεργοποίηση Taxisnet</title>
<style>` + taxisnetPageCSS + `</style></head><body>
` + taxisnetGovbar + `
<main class="main"><div class="card">
<div class="brand">` + aadeEmblem + `<div class="brand-text"><p>Α.Α.Δ.Ε.</p><p>Ανεξάρτητη Αρχή Δημοσίων Εσόδων</p></div></div>
<p class="badge">TAXISnet · Ενεργοποίηση</p>
<h1>Ενεργοποίηση λογαριασμού</h1>
<p class="sub">Ορίστε τον προσωπικό σας κωδικό. Το ΑΦΜ πρέπει να υπάρχει στο φορολογικό μητρώο.</p>
{{notice}}
<form method="POST" action="activate">
<input type="hidden" name="redirect_uri" value="{{redirect_uri}}">
<input type="hidden" name="client_id" value="{{client_id}}">
<input type="hidden" name="state" value="{{state}}">
<input type="hidden" name="code_challenge" value="{{code_challenge}}">
<input type="hidden" name="code_challenge_method" value="{{code_challenge_method}}">
<input type="hidden" name="csrf_token" value="{{csrf_token}}">
<label for="afm">ΑΦΜ</label><input id="afm" name="afm" required pattern="[0-9]+" inputmode="numeric" autocomplete="username">
<label for="full_name">Ονοματεπώνυμο (προαιρετικό)</label><input id="full_name" name="full_name" autocomplete="name">
<label for="email">Email (προαιρετικό)</label><input id="email" name="email" type="email" autocomplete="email">
<label for="password">Νέος κωδικός (τουλάχιστον 8 χαρακτήρες)</label><input id="password" name="password" type="password" required minlength="8" autocomplete="new-password">
<label for="password_confirm">Επιβεβαίωση κωδικού</label><input id="password_confirm" name="password_confirm" type="password" required minlength="8" autocomplete="new-password">
<button type="submit">Ενεργοποίηση</button>
</form>
<p class="alt">Έχετε ήδη κωδικό; <a href="authorize?response_type=code&amp;client_id={{client_id}}&amp;redirect_uri={{redirect_uri}}&amp;state={{state}}&amp;code_challenge={{code_challenge}}&amp;code_challenge_method={{code_challenge_method}}">Σύνδεση</a></p>
<p class="foot">© 2026 Α.Α.Δ.Ε. — Επίσημη πύλη Taxisnet</p>
</div></main></body></html>`
