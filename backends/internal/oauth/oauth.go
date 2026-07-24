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
