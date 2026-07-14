package httpapi

// OIDC / Keycloak authentication for the REST API.
//
// Every org backend trusts ITS OWN Keycloak realm (realm-per-org). Incoming
// requests must carry a `Bearer` access token issued by that realm; the token's
// signature, issuer and expiry are verified server-side against the realm's JWKS
// (fetched via OIDC discovery). Verified role/identity claims are stashed on the
// request context so org-specific handlers can enforce role-based authorisation.
//
// The employee's Keycloak identity authorises WHO may request an action; the
// ledger write itself is still signed by the ORG's MSP (Model B). Auth can be
// turned off for local debugging with AUTH_ENABLED=false.

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"opekepe/backends/internal/svc"
)

// realmFor maps a backend org key to its Keycloak realm id. Realms use the
// frontend org ids, so the EU Observer backend (key "euobserver") → realm
// "observer"; every other org key equals its realm.
func realmFor(orgKey string) string {
	if orgKey == "euobserver" {
		return "observer"
	}
	return orgKey
}

// Claims are the verified token claims we care about.
type Claims struct {
	Username    string `json:"preferred_username"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Org         string `json:"org"`
	MSP         string `json:"msp"`
	Department  string `json:"department"`
	RealmAccess struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
}

// HasRole reports whether the claims include any of the given realm roles.
func (c *Claims) HasRole(roles ...string) bool {
	for _, want := range roles {
		for _, have := range c.RealmAccess.Roles {
			if have == want {
				return true
			}
		}
	}
	return false
}

type claimsCtxKey struct{}

// ClaimsFrom returns the verified claims attached to the request (or nil when
// auth is disabled / the route is unauthenticated).
func ClaimsFrom(r *http.Request) *Claims {
	c, _ := r.Context().Value(claimsCtxKey{}).(*Claims)
	return c
}

// authz verifies Keycloak access tokens for one org's realm.
type authz struct {
	enabled  bool
	verifier *oidc.IDTokenVerifier
	log      *svc.Service
}

// newAuthz builds the verifier for this backend's realm. Keycloak may still be
// starting, so OIDC discovery is retried. If AUTH_ENABLED=false, auth is off.
func newAuthz(s *svc.Service) *authz {
	if os.Getenv("AUTH_ENABLED") == "false" {
		s.Log.Warn("AUTH DISABLED (AUTH_ENABLED=false) — REST API is UNAUTHENTICATED")
		return &authz{enabled: false, log: s}
	}
	base := os.Getenv("KEYCLOAK_URL")
	if base == "" {
		base = "http://keycloak:8080"
	}
	issuer := base + "/realms/" + realmFor(s.Key)

	var provider *oidc.Provider
	var err error
	for i := 1; i <= 10; i++ {
		provider, err = oidc.NewProvider(context.Background(), issuer)
		if err == nil {
			break
		}
		s.Log.Info("waiting for Keycloak issuer %s (%d/10): %v", issuer, i, err)
		time.Sleep(3 * time.Second)
	}
	if err != nil {
		// Fail CLOSED: enabled but no verifier → every request is rejected, so a
		// misconfigured/unreachable Keycloak never silently drops authentication.
		s.Log.Error("OIDC init failed for %s: %v — REST API will reject all requests", issuer, err)
		return &authz{enabled: true, verifier: nil, log: s}
	}
	s.Log.Info("OIDC auth enabled · realm issuer %s", issuer)
	// Access tokens (not id tokens): skip the client-id/audience check and rely on
	// signature + issuer + expiry, then enforce roles per-route.
	return &authz{enabled: true, verifier: provider.Verifier(&oidc.Config{SkipClientIDCheck: true}), log: s}
}

// wrap authenticates every request except /health, attaching verified Claims to
// the context. It performs authENTICATION only; per-route role checks use Claims.
func (a *authz) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// /health is public. The /api/farmer/* self-custody surface is also exempt
		// from Keycloak BY DESIGN: αγρότες authenticate with their OWN X.509 key
		// (FarmersMSP), not with staff SSO — the security boundary is the
		// cryptographic signature they alone can produce plus the afm-bound
		// chaincode ACL, not a bearer token.
		if !a.enabled || r.URL.Path == "/health" ||
			strings.HasPrefix(r.URL.Path, "/api/farmer/") ||
			strings.HasPrefix(r.URL.Path, "/oauth/") ||
			strings.HasPrefix(r.URL.Path, "/api/internal/") {
			next.ServeHTTP(w, r)
			return
		}
		if a.verifier == nil {
			WriteErr(w, http.StatusServiceUnavailable, "authentication unavailable")
			return
		}
		raw := bearerToken(r)
		if raw == "" {
			WriteErr(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		tok, err := a.verifier.Verify(r.Context(), raw)
		if err != nil {
			WriteErr(w, http.StatusUnauthorized, "invalid token: "+err.Error())
			return
		}
		var c Claims
		_ = tok.Claims(&c)
		ctx := context.WithValue(r.Context(), claimsCtxKey{}, &c)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}
