package regclient

// Το ΕΝΑ πράγμα που πρέπει να αποδειχθεί εδώ: ότι ο connector ξεχωρίζει το
// «η αρχή απάντησε, δεν υπάρχει τέτοια εγγραφή» από το «η αρχή δεν απάντησε».
//
// Πριν από αυτό το πακέτο, τα δύο κατέληγαν στην ίδια συμπεριφορά — άδεια
// fixtures, δηλαδή απόρριψη — και η απόρριψη υπογραφόταν και γραφόταν στο ledger
// σαν να είχε όντως ελεγχθεί κάτι. Ένας αγρότης απορριπτόταν επειδή ήταν πεσμένη
// μια βάση, και τίποτα στο σύστημα δεν ξεχώριζε τις δύο περιπτώσεις εκ των
// υστέρων.
//
// Άρα τα tests εδώ δεν είναι για το HTTP. Είναι για αυτή τη διάκριση, και για
// τους δύο κανόνες που την προστατεύουν: τι επαναλαμβάνεται και τι όχι.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"opekepe/backends/internal/logx"
)

// newTestClient points a Client at a test server, bypassing New() — which reads
// the environment and is itself tested separately below.
func newTestClient(t *testing.T, base string) *Client {
	t.Helper()
	return &Client{base: base, token: "test-token", hc: http.DefaultClient, log: logx.New("test")}
}

// ── η διάκριση ────────────────────────────────────────────────────────────────

func TestGet404IsAFactNotAFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	var out map[string]any
	err := newTestClient(t, srv.URL).Get(context.Background(), "/v1/tax/records/1", &out)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("404 must be ErrNotFound (a business fact), got %v", err)
	}
	if errors.Is(err, ErrUnavailable) {
		t.Fatal("404 must NOT also be ErrUnavailable — that collapses the whole distinction")
	}
}

func TestGet5xxIsAFailureNotAFact(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL).Get(context.Background(), "/v1/x", nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("502 must be ErrUnavailable, got %v", err)
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatal("502 must NOT read as 'no such record' — that is the bug this package exists to prevent")
	}
}

func TestDialFailureIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close() // nothing is listening now

	err := newTestClient(t, url).Get(context.Background(), "/v1/x", nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a refused connection must be ErrUnavailable, got %v", err)
	}
}

func TestClientErrorIsNeither(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"idempotency key reused with a different body"}`))
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL).Post(context.Background(), "/v1/payments", "pay:1", map[string]int{"a": 1}, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("409 must surface as *APIError, got %T %v", err, err)
	}
	if apiErr.Status != http.StatusConflict {
		t.Errorf("status = %d, want 409", apiErr.Status)
	}
	// The registry's own message must survive to the log, not be replaced by "409".
	if apiErr.Message != "idempotency key reused with a different body" {
		t.Errorf("message = %q — the registry's explanation was lost", apiErr.Message)
	}
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrNotFound) {
		t.Error("a 4xx is OUR bug — it is neither a fact about the farmer nor an outage")
	}
}

// ── τι επαναλαμβάνεται ────────────────────────────────────────────────────────

func TestGetRetriesUnavailable(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&calls, 1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	var out struct {
		OK bool `json:"ok"`
	}
	if err := newTestClient(t, srv.URL).Get(context.Background(), "/v1/x", &out); err != nil {
		t.Fatalf("a read must ride out a registry restart: %v", err)
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Errorf("attempts = %d, want 3", got)
	}
	if !out.OK {
		t.Error("the successful attempt's body was not decoded")
	}
}

func TestGetDoesNotRetryA404(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	_ = newTestClient(t, srv.URL).Get(context.Background(), "/v1/x", nil)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("a 404 is an ANSWER — asking again cannot change it (attempts = %d)", got)
	}
}

// TestPostWithoutIdempotencyKeyIsNeverRetried is the one that protects money.
//
// A timeout on a write is genuinely ambiguous: the registry may have committed
// the payment and then lost the connection. Without a key, a blind retry pays the
// farmer twice — and the second payment looks exactly as legitimate as the first.
func TestPostWithoutIdempotencyKeyIsNeverRetried(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL).Post(context.Background(), "/v1/payments", "", map[string]int{"amount": 11340}, nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("an unkeyed write must be attempted EXACTLY once (attempts = %d) — a retry here can double-pay", got)
	}
}

func TestPostWithIdempotencyKeyIsRetried(t *testing.T) {
	var calls int32
	var seenKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenKey = r.Header.Get("Idempotency-Key")
		if atomic.AddInt32(&calls, 1) < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if err := newTestClient(t, srv.URL).Post(context.Background(), "/v1/payments", "pay:app-1:0", map[string]int{"amount": 1}, nil); err != nil {
		t.Fatalf("a keyed write is safe to repeat: %v", err)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
	if seenKey != "pay:app-1:0" {
		t.Errorf("Idempotency-Key = %q — without it on the wire the retry is NOT safe", seenKey)
	}
}

func TestContextCancellationStopsRetrying(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := newTestClient(t, srv.URL).Get(ctx, "/v1/x", nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a cancelled call is still 'not consulted', i.e. ErrUnavailable — got %v", err)
	}
}

// ── τι ταξιδεύει στο σύρμα ────────────────────────────────────────────────────

func TestEveryRequestCarriesTokenAndRequestID(t *testing.T) {
	var auth, rid, ctype string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, rid, ctype = r.Header.Get("Authorization"), r.Header.Get("X-Request-Id"), r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := newTestClient(t, srv.URL).Post(context.Background(), "/v1/x", "", map[string]string{"a": "b"}, nil); err != nil {
		t.Fatalf("post: %v", err)
	}
	if auth != "Bearer test-token" {
		t.Errorf("Authorization = %q", auth)
	}
	if rid == "" {
		t.Error("X-Request-Id missing — a connector log and a registry log can no longer be joined")
	}
	if ctype != "application/json" {
		t.Errorf("Content-Type = %q", ctype)
	}
}

func TestRequestIDIsStableAcrossRetries(t *testing.T) {
	var ids []string
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ids = append(ids, r.Header.Get("X-Request-Id"))
		if atomic.AddInt32(&calls, 1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := newTestClient(t, srv.URL).Get(context.Background(), "/v1/x", nil); err != nil {
		t.Fatalf("get: %v", err)
	}
	// One logical call, one id: otherwise three retries read as three unrelated
	// requests in the registry's log and the correlation is worthless.
	for i, id := range ids {
		if id != ids[0] {
			t.Fatalf("attempt %d used a different X-Request-Id (%s vs %s)", i, id, ids[0])
		}
	}
}

func TestMalformedBodyIsNotRetried(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		_, _ = w.Write([]byte(`{not json`))
	}))
	defer srv.Close()

	var out map[string]any
	err := newTestClient(t, srv.URL).Get(context.Background(), "/v1/x", &out)
	if err == nil {
		t.Fatal("a malformed body must be an error")
	}
	if errors.Is(err, ErrUnavailable) {
		t.Error("garbage from our OWN registry is a contract break, not an outage — retrying will produce the same garbage")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("attempts = %d, want 1", got)
	}
}

// ── η εκκίνηση αποτυγχάνει θορυβωδώς ─────────────────────────────────────────

func TestNewRefusesToRunWithoutConfiguration(t *testing.T) {
	log := logx.New("test")
	for _, tc := range []struct{ name, url, token string }{
		{"no url", "", "t"},
		{"no token", "http://registry.aade:8100", ""},
		{"neither", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("REGISTRY_URL", tc.url)
			t.Setenv("REGISTRY_TOKEN", tc.token)
			// There is deliberately no "no registry configured" mode: that was the
			// old store.Open (nil, nil) contract, and it is exactly what let a
			// misconfigured deployment answer from nothing and look healthy.
			if _, err := New(log); err == nil {
				t.Fatal("New must refuse to build a client that cannot reach its authority")
			}
		})
	}
}

func TestNewTrimsTrailingSlash(t *testing.T) {
	t.Setenv("REGISTRY_URL", "http://registry.aade:8100/")
	t.Setenv("REGISTRY_TOKEN", "t")
	c, err := New(logx.New("test"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Otherwise every path becomes //v1/... — which some proxies rewrite and
	// others 404, i.e. a difference that only shows up in one environment.
	if c.BaseURL() != "http://registry.aade:8100" {
		t.Errorf("BaseURL = %q", c.BaseURL())
	}
}

func TestReadyMapsAnythingButOKToUnavailable(t *testing.T) {
	var status int32 = http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/ready" {
			t.Errorf("Ready hit %s, want /v1/ready", r.URL.Path)
		}
		w.WriteHeader(int(atomic.LoadInt32(&status)))
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	if err := c.Ready(context.Background()); err != nil {
		t.Fatalf("200 must mean ready: %v", err)
	}
	atomic.StoreInt32(&status, http.StatusServiceUnavailable)
	if err := c.Ready(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("503 must make the connector's own /ready go red, got %v", err)
	}
}
