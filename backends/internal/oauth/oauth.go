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
func NewServer(auth Authenticator) *Server {
	secret := os.Getenv("OAUTH_JWT_SECRET")
	if secret == "" {
		secret = DevJWTSecretFallback
		log.Print("oauth: OAUTH_JWT_SECRET is unset — falling back to the well-known dev secret; this MUST be set to a real secret in production")
	}
	redirects := []string{
		"http://localhost:8181/register/callback",
		"http://localhost:5174/register/callback",
	}
	if extra := os.Getenv("OAUTH_REDIRECT_URIS"); extra != "" {
		for _, u := range strings.Split(extra, ",") {
			if t := strings.TrimSpace(u); t != "" {
				redirects = append(redirects, t)
			}
		}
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
		"client_id":            p.ClientID,
		"redirect_uri":         p.RedirectURI,
		"state":                p.State,
		"code_challenge":       p.CodeChallenge,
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

// aadeEmblem is the ΑΑΔΕ "scales of justice" mark, kept visually identical to
// the badge used across the org's React portals (OrgLogo.tsx) for brand consistency.
const aadeEmblem = `<svg width="44" height="44" viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
<rect x="2" y="2" width="60" height="60" rx="12" fill="#1565C0"/>
<rect x="2" y="2" width="60" height="60" rx="12" fill="none" stroke="#42A5F5" stroke-width="1.5"/>
<line x1="32" y1="14" x2="32" y2="52" stroke="#BBDEFB" stroke-width="2.5" stroke-linecap="round"/>
<line x1="16" y1="22" x2="48" y2="22" stroke="#BBDEFB" stroke-width="2" stroke-linecap="round"/>
<line x1="16" y1="22" x2="16" y2="34" stroke="#90CAF9" stroke-width="1.5"/>
<path d="M11 34 Q16 38 21 34" stroke="#90CAF9" stroke-width="1.5" fill="none"/>
<line x1="48" y1="22" x2="48" y2="34" stroke="#90CAF9" stroke-width="1.5"/>
<path d="M43 34 Q48 38 53 34" stroke="#90CAF9" stroke-width="1.5" fill="none"/>
<path d="M26 50 L38 50" stroke="#BBDEFB" stroke-width="2" stroke-linecap="round"/>
<rect x="5" y="5" width="54" height="3" rx="1.5" fill="#1976D2"/>
<rect x="5" y="56" width="54" height="3" rx="1.5" fill="#1976D2"/>
</svg>`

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
<form method="POST" action="/oauth/login">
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
<form method="POST" action="/oauth/activate">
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
<p class="alt">Έχετε ήδη κωδικό; <a href="/oauth/authorize?response_type=code&amp;client_id={{client_id}}&amp;redirect_uri={{redirect_uri}}&amp;state={{state}}&amp;code_challenge={{code_challenge}}&amp;code_challenge_method={{code_challenge_method}}">Σύνδεση</a></p>
<p class="foot">© 2026 Α.Α.Δ.Ε. — Επίσημη πύλη Taxisnet</p>
</div></main></body></html>`
