package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// The Taxisnet token is a PROTOCOL between two organisations, not a library.
//
// The ΑΑΔΕ issues it (external/aade-taxis/oauth) and ΟΠΕΚΕΠΕ verifies it. Those
// are two different institutions running two different programs in two different
// Go modules, and the only thing they share is an HMAC key and the claim names
// below — roughly thirty lines on each side.
//
// Importing the issuer's package here to reuse its verify function would have
// been shorter and would have coupled ΟΠΕΚΕΠΕ's connector to the ΑΑΔΕ's internal
// code: the ΑΑΔΕ could not change its IdP without recompiling another agency's
// service. That is exactly backwards. A wire contract is the correct seam, and it
// is the same reason the two planes do not share a logging library.
//
// If the ΑΑΔΕ ever delegates to the real GSIS/TaxisNet (TAXISNET_MODE=gsis), only
// this file changes on ΟΠΕΚΕΠΕ's side — it starts verifying GSIS's signature
// instead of a shared secret — and nothing else in the connector notices.

// TaxisnetUser is the citizen identity carried by a verified Taxisnet token.
type TaxisnetUser struct {
	Sub   string
	AFM   string
	Name  string
	Email string
}

// ErrNoTaxisnetToken means the request carried no bearer token at all.
var ErrNoTaxisnetToken = errors.New("missing Taxisnet bearer token")

// taxisnetVerifier checks tokens the ΑΑΔΕ signed.
type taxisnetVerifier struct {
	secret []byte
}

// newTaxisnetVerifier reads the shared signing key.
//
// It fails closed for the same reason the issuer does: the historical fallback
// was a constant published in the source, so an unset variable turned token
// verification into "accept anything anyone signed with a public key". The
// deployment must either supply the real secret or state, via AUTH_ENABLED=false,
// that it is authenticating nobody.
func newTaxisnetVerifier() (*taxisnetVerifier, error) {
	secret := os.Getenv("OAUTH_JWT_SECRET")
	if secret == "" {
		if strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_ENABLED"))) != "false" {
			return nil, errors.New("OAUTH_JWT_SECRET is unset while AUTH_ENABLED is not \"false\" — " +
				"refusing to verify Taxisnet tokens against the published dev secret")
		}
		// Must match external/aade-taxis/oauth.DevJWTSecretFallback. Duplicated
		// deliberately: it is one end of a wire protocol, not a shared library.
		secret = "opekepe-taxisnet-dev-secret-change-in-prod" // #nosec G101 -- dev-only, gated on AUTH_ENABLED=false above
	}
	return &taxisnetVerifier{secret: []byte(secret)}, nil
}

// verify parses and validates a Taxisnet access token.
func (v *taxisnetVerifier) verify(tokenStr string) (*TaxisnetUser, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		// Pin the algorithm. Without this, a token with alg=none — or one signed
		// with a key of the attacker's choosing — could be accepted.
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method %q", t.Method.Alg())
		}
		return v.secret, nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid Taxisnet token")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New("invalid Taxisnet claims")
	}
	u := &TaxisnetUser{
		Sub:   claimStr(claims, "sub"),
		AFM:   claimStr(claims, "afm"),
		Name:  claimStr(claims, "name"),
		Email: claimStr(claims, "email"),
	}
	if u.AFM == "" {
		// Every downstream use keys off the ΑΦΜ; a token without one identifies
		// nobody and must not be treated as an authenticated citizen.
		return nil, errors.New("taxisnet token carries no ΑΦΜ")
	}
	return u, nil
}

// fromRequest verifies the Authorization header of an incoming request.
func (v *taxisnetVerifier) fromRequest(r *http.Request) (*TaxisnetUser, error) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil, ErrNoTaxisnetToken
	}
	return v.verify(strings.TrimPrefix(h, "Bearer "))
}

func claimStr(c jwt.MapClaims, k string) string {
	if v, ok := c[k].(string); ok {
		return v
	}
	return ""
}
