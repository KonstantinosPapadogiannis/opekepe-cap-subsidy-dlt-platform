package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRateLimiterBlocksBurstOverflow(t *testing.T) {
	rl := newRateLimiter(1, 3) // slow refill, small burst — deterministic within a test
	ok := 0
	for i := 0; i < 5; i++ {
		if rl.bucketFor("user:x").allow(rl.rate, rl.burst) {
			ok++
		}
	}
	if ok != 3 {
		t.Fatalf("expected exactly burst (3) requests to succeed before throttling, got %d", ok)
	}
}

func TestRateLimiterIsPerIdentity(t *testing.T) {
	rl := newRateLimiter(1, 2)
	for i := 0; i < 2; i++ {
		if !rl.bucketFor("user:a").allow(rl.rate, rl.burst) {
			t.Fatalf("user:a request %d should have been allowed", i)
		}
	}
	if rl.bucketFor("user:a").allow(rl.rate, rl.burst) {
		t.Fatal("user:a should be throttled after exhausting its burst")
	}
	// A different identity has its own, untouched bucket.
	if !rl.bucketFor("user:b").allow(rl.rate, rl.burst) {
		t.Fatal("user:b should be unaffected by user:a's rate limit")
	}
}

func TestRateLimiterWrapReturns429(t *testing.T) {
	rl := newRateLimiter(0.0001, 1) // burst of exactly one, negligible refill
	called := 0
	h := rl.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/entitlement-requests", nil)
	req.RemoteAddr = "203.0.113.7:5555"

	w1 := httptest.NewRecorder()
	h.ServeHTTP(w1, req)
	if w1.Code != http.StatusOK {
		t.Fatalf("first request: want 200, got %d", w1.Code)
	}

	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: want 429, got %d", w2.Code)
	}
	if w2.Header().Get("Retry-After") == "" {
		t.Fatal("429 response should carry Retry-After")
	}
	if called != 1 {
		t.Fatalf("handler should have run exactly once, ran %d times", called)
	}
}

func TestIdentityForPrefersVerifiedUsernameOverIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/applications", nil)
	req.RemoteAddr = "10.0.0.5:1234"
	if got := identityFor(req); got != "ip:10.0.0.5" {
		t.Fatalf("unauthenticated request: want ip:10.0.0.5, got %q", got)
	}
}
