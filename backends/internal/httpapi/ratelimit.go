package httpapi

// Per-identity rate limiting for the staff REST API — the mitigation half of
// docs/28 SECURITY FINDINGS #17: a CouchDB index (chaincodes/*/META-INF/statedb/
// couchdb/indexes/) fixes the PER-QUERY cost of a rich query; this fixes the
// VOLUME an already-authenticated identity can throw at the API, independent of
// how cheap any single request is. Neither mesh isolation nor the Keycloak Bearer
// check in authn.go stops a valid, authenticated caller from firing the same
// request in a loop — this is the layer that does.
//
// Token bucket, one per identity, in-process. Each org backend is a single
// process with no shared state across replicas, so an in-memory bucket is the
// right level of complexity here — no external dependency, no round trip on the
// hot path.

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type tokenBucket struct {
	mu       sync.Mutex
	tokens   float64
	lastFill time.Time
}

func (b *tokenBucket) allow(rate, burst float64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.tokens += now.Sub(b.lastFill).Seconds() * rate
	b.lastFill = now
	if b.tokens > burst {
		b.tokens = burst
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// rateLimiter caps sustained request volume per identity: the verified Keycloak
// username when the request is authenticated, the remote address otherwise (auth
// disabled locally, or a probe route that never carries a token) — every caller
// has SOME bound, never an unlimited one.
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
	rate    float64 // tokens replenished per second
	burst   float64 // bucket capacity — how bursty legitimate use may be
}

// newRateLimiter: rate/burst are generous for a human staff UI (a portal page
// firing several concurrent list calls should never see a 429) and punishing for
// a scripted loop against the same identity.
func newRateLimiter(ratePerSecond, burst float64) *rateLimiter {
	return &rateLimiter{buckets: make(map[string]*tokenBucket), rate: ratePerSecond, burst: burst}
}

func (rl *rateLimiter) bucketFor(key string) *tokenBucket {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	b, ok := rl.buckets[key]
	if !ok {
		b = &tokenBucket{tokens: rl.burst, lastFill: time.Now()}
		rl.buckets[key] = b
	}
	return b
}

func identityFor(r *http.Request) string {
	if c := ClaimsFrom(r); c != nil && c.Username != "" {
		return "user:" + c.Username
	}
	return "ip:" + remoteIP(r)
}

func remoteIP(r *http.Request) string {
	// XFF first: requests arrive through the org's nginx edge, so RemoteAddr
	// alone would bucket every caller behind it as one identity.
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		if i := strings.IndexByte(xf, ','); i >= 0 {
			return strings.TrimSpace(xf[:i])
		}
		return strings.TrimSpace(xf)
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// wrap enforces the limit. Must run AFTER authz.wrap in the handler chain (see
// Serve() in httpapi.go) so ClaimsFrom(r) is already populated — rate-limiting by
// verified identity, not by whatever the caller claims to be.
func (rl *rateLimiter) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !rl.bucketFor(identityFor(r)).allow(rl.rate, rl.burst) {
			w.Header().Set("Retry-After", "1")
			WriteErr(w, http.StatusTooManyRequests, "rate limit exceeded — slow down")
			return
		}
		next.ServeHTTP(w, r)
	})
}
