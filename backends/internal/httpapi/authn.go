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
	"sync/atomic"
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
//
// The verifier is stored atomically because discovery may not succeed at start-up:
// in production each org runs its own Keycloak on its own machine, and after a
// host reboot Docker restarts containers in no particular order, so the backend
// regularly comes up first. Rather than stay broken until somebody notices and
// restarts it, the backend keeps retrying in the background and swaps the verifier
// in the moment discovery succeeds. Until then it still fails CLOSED.
type authz struct {
	enabled  bool
	verifier atomic.Pointer[oidc.IDTokenVerifier]
	log      *svc.Service
}

func (a *authz) setVerifier(p *oidc.Provider) {
	// Access tokens (not id tokens): skip the client-id/audience check and rely on
	// signature + issuer + expiry, then enforce roles per-route.
	a.verifier.Store(p.Verifier(&oidc.Config{SkipClientIDCheck: true}))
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
	realm := realmFor(s.Key)
	discovery := base + "/realms/" + realm

	// Two different addresses for one Keycloak, and they are not interchangeable:
	//
	//   KEYCLOAK_URL        where THIS PROCESS dials it — a container alias on the
	//                       org's private docker network.
	//   KEYCLOAK_URL_PUBLIC where the BROWSER dials it, and therefore the issuer
	//                       string Keycloak stamps into every token it signs.
	//
	// They used to be the same value, which quietly required the backend to reach
	// its own host's published port from inside a container. That works on some
	// machines and not on others (docker bridge → host INPUT is firewalled on
	// several of ours), so the same config produced a working auth stack on one
	// org and a permanently 401-ing one on the next.
	//
	// Fetch discovery over the internal address, verify tokens against the public
	// issuer. InsecureIssuerURLContext is what tells go-oidc that the mismatch
	// between the two is intended — without it NewProvider rejects the document.
	// Keycloak completes the split with KC_HOSTNAME_BACKCHANNEL_DYNAMIC, which
	// keeps jwks_uri on whichever host the request came in on, so key fetches stay
	// on the internal network too.
	issuer := discovery
	if pub := os.Getenv("KEYCLOAK_URL_PUBLIC"); pub != "" && pub != base {
		issuer = pub + "/realms/" + realm
	}
	ctx := context.Background()
	if issuer != discovery {
		ctx = oidc.InsecureIssuerURLContext(ctx, issuer)
	}

	a := &authz{enabled: true, log: s}
	for i := 1; i <= 10; i++ {
		provider, err := oidc.NewProvider(ctx, discovery)
		if err == nil {
			a.setVerifier(provider)
			if issuer != discovery {
				s.Log.Info("OIDC auth enabled · issuer %s · discovery %s", issuer, discovery)
			} else {
				s.Log.Info("OIDC auth enabled · realm issuer %s", issuer)
			}
			return a
		}
		s.Log.Info("waiting for Keycloak issuer %s (%d/10): %v", issuer, i, err)
		time.Sleep(3 * time.Second)
	}

	// Fail CLOSED: enabled but no verifier → every request is rejected, so a
	// misconfigured or unreachable Keycloak never silently drops authentication.
	// Then keep trying in the background: a cold Keycloak can take well over the
	// 30s above (it runs its own build on first boot), and giving up permanently
	// would leave the org's whole REST API dead until a human restarts it.
	s.Log.Error("OIDC init failed for %s — rejecting all requests, retrying in background", issuer)
	go func() {
		for {
			time.Sleep(15 * time.Second)
			provider, err := oidc.NewProvider(ctx, discovery)
			if err != nil {
				continue
			}
			a.setVerifier(provider)
			s.Log.Info("OIDC auth recovered · realm issuer %s", issuer)
			return
		}
	}()
	return a
}

// wrap applies the ROUTE POLICY (routepolicy.go) to every request.
//
// Each path is classified by AUDIENCE — probe, citizen, farmer, staff — and an
// unclassified path is DENIED. That inversion is the point: the previous version
// exempted whole prefixes from authentication, so a route added under one of them
// was public by accident of its name rather than by anyone's decision.
//
// Only the staff class is verified here; the other classes carry their own proof
// (the OAuth flow for a citizen, a signed challenge for a farmer) and are checked
// by the handlers that understand them.
func (a *authz) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aud := audienceFor(r.URL.Path)

		// A path nobody classified is not served. The cost of forgetting to add a
		// rule is a 404 in development; the cost of the old default was an
		// unauthenticated endpoint in production that nobody knew existed.
		if aud == AudUnknown {
			WriteErr(w, http.StatusNotFound, "no such route")
			return
		}

		// Probes and citizen/farmer routes never carry a staff token.
		if aud == AudProbe || aud == AudCitizen || aud == AudFarmer {
			next.ServeHTTP(w, r)
			return
		}

		if !a.enabled {
			next.ServeHTTP(w, r)
			return
		}
		verifier := a.verifier.Load()
		if verifier == nil {
			WriteErr(w, http.StatusServiceUnavailable, "authentication unavailable")
			return
		}
		raw := bearerToken(r)
		if raw == "" {
			WriteErr(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		tok, err := verifier.Verify(r.Context(), raw)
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
