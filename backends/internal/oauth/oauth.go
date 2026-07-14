// Package oauth provides a minimal OAuth2 Authorization Server (code + PKCE)
// for the Taxisnet-mock citizen identity flow.
package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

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

// Authenticator validates Taxisnet credentials.
type Authenticator func(afm, password string) (*UserInfo, error)

// Server is an in-memory OAuth2 authorization server.
type Server struct {
	Clients       map[string]Client
	Auth          Authenticator
	JWTSecret     []byte
	TokenTTL      time.Duration
	mu            sync.Mutex
	codes         map[string]authCode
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
		secret = "opekepe-taxisnet-dev-secret-change-in-prod"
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
	mux.HandleFunc("/oauth/token", s.handleToken)
	mux.HandleFunc("/oauth/userinfo", s.handleUserinfo)
}

func (s *Server) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	clientID := q.Get("client_id")
	redirectURI := q.Get("redirect_uri")
	state := q.Get("state")
	codeChallenge := q.Get("code_challenge")
	method := q.Get("code_challenge_method")
	if method == "" {
		method = "S256"
	}
	if err := s.validateAuthorize(clientID, redirectURI, codeChallenge, method); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// Serve login page (Taxisnet-mock branding).
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, taxisnetLoginHTML, htmlEscape(redirectURI), htmlEscape(clientID),
		htmlEscape(state), htmlEscape(codeChallenge), htmlEscape(method))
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
	afm := strings.TrimSpace(r.FormValue("afm"))
	password := r.FormValue("password")
	clientID := r.FormValue("client_id")
	redirectURI := r.FormValue("redirect_uri")
	state := r.FormValue("state")
	codeChallenge := r.FormValue("code_challenge")
	method := r.FormValue("code_challenge_method")
	if method == "" {
		method = "S256"
	}
	if err := s.validateAuthorize(clientID, redirectURI, codeChallenge, method); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	user, err := s.Auth(afm, password)
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, taxisnetLoginErrorHTML, htmlEscape(err.Error()),
			htmlEscape(redirectURI), htmlEscape(clientID), htmlEscape(state),
			htmlEscape(codeChallenge), htmlEscape(method))
		return
	}
	code, err := s.issueCode(clientID, redirectURI, codeChallenge, method, *user)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	redir, _ := url.Parse(redirectURI)
	params := redir.Query()
	params.Set("code", code)
	if state != "" {
		params.Set("state", state)
	}
	redir.RawQuery = params.Encode()
	http.Redirect(w, r, redir.String(), http.StatusFound)
}

func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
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

const taxisnetLoginHTML = `<!DOCTYPE html>
<html lang="el"><head><meta charset="utf-8"><title>Σύνδεση Taxisnet</title>
<style>
body{font-family:system-ui,sans-serif;background:#f0f4f8;margin:0;padding:2rem}
.card{max-width:420px;margin:0 auto;background:#fff;border-radius:8px;box-shadow:0 2px 8px #0002;padding:2rem}
h1{color:#003375;font-size:1.25rem;margin:0 0 .5rem}
.sub{color:#666;font-size:.85rem;margin-bottom:1.5rem}
label{display:block;font-size:.85rem;margin:.75rem 0 .25rem;color:#333}
input{width:100%%;padding:.6rem;border:1px solid #ccc;border-radius:4px;box-sizing:border-box}
button{width:100%%;margin-top:1.25rem;padding:.75rem;background:#003375;color:#fff;border:none;border-radius:4px;font-size:1rem;cursor:pointer}
.badge{background:#e8f0fe;color:#003375;padding:.25rem .5rem;border-radius:4px;font-size:.75rem}
</style></head><body>
<div class="card">
<p class="badge">ΑΑΔΕ · Taxisnet</p>
<h1>Σύνδεση πολίτη</h1>
<p class="sub">Ταυτοποίηση για πρόσβαση στην πύλη ΟΠΕΚΕΠΕ</p>
<form method="POST" action="/oauth/login">
<input type="hidden" name="redirect_uri" value="%s">
<input type="hidden" name="client_id" value="%s">
<input type="hidden" name="state" value="%s">
<input type="hidden" name="code_challenge" value="%s">
<input type="hidden" name="code_challenge_method" value="%s">
<label>ΑΦΜ</label><input name="afm" required pattern="[0-9]+" autocomplete="username">
<label>Κωδικός Taxisnet</label><input name="password" type="password" required autocomplete="current-password">
<button type="submit">Σύνδεση</button>
</form>
<p class="sub" style="margin-top:1rem">Demo: ΑΦΜ από tax registry · κωδικός <code>taxisnet2026</code></p>
</div></body></html>`

const taxisnetLoginErrorHTML = `<!DOCTYPE html>
<html lang="el"><head><meta charset="utf-8"><title>Σφάλμα σύνδεσης</title></head><body style="font-family:system-ui;padding:2rem">
<p style="color:#c00">%s</p>
<a href="/oauth/authorize?client_id=%s&amp;redirect_uri=%s&amp;state=%s&amp;code_challenge=%s&amp;code_challenge_method=%s&amp;response_type=code">Δοκιμάστε ξανά</a>
</body></html>`
