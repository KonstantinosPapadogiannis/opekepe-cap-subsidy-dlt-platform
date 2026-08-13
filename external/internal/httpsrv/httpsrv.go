// Package httpsrv is the HTTP plumbing every external-registry service shares:
// a bearer-token gate, an access log that carries the caller's request id, the
// /v1/health and /v1/ready probes, JSON helpers, and a server with a full set of
// timeouts and graceful shutdown.
//
// It holds NO business logic and knows nothing about tax, land, payments or
// entitlements — each registry mounts its own routes on the returned mux.
//
// Trust model: a registry is reachable ONLY from its own org's private docker
// network (compose/<org>/registry.yaml declares org-net and never fabric-public,
// and publishes a port on loopback alone). The token below is defence in depth
// on top of that fence, not the fence itself — but it does close the gap that
// would otherwise open by replacing a password-protected Postgres with an
// unauthenticated HTTP service.
package httpsrv

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"opekepe/external/internal/logx"
)

// maxBody caps every request body. Registry payloads are small records; the one
// large upload in the system (the young-farmer diploma PDF) is handled by the
// OPEKEPE connector against IPFS and never reaches a registry.
const maxBody = 1 << 20

// ReadyFunc reports whether the service can serve traffic. Returning an error
// makes /v1/ready answer 503, which is what the compose healthcheck — and
// therefore the connector's depends_on — is waiting on.
type ReadyFunc func(ctx context.Context) error

// Server is one registry's HTTP surface.
type Server struct {
	Log   *logx.Logger
	mux   *http.ServeMux
	token string
	ready ReadyFunc
	name  string
}

// New builds a Server that requires REGISTRY_TOKEN on every route except the two
// probes. A missing or empty token is fatal: a registry that accepts anonymous
// callers is strictly weaker than the password-protected database it replaces,
// and that regression must not be possible to introduce by forgetting an env var.
func New(name string, log *logx.Logger, ready ReadyFunc) (*Server, error) {
	token := os.Getenv("REGISTRY_TOKEN")
	if token == "" {
		return nil, errors.New("REGISTRY_TOKEN is not set — refusing to serve an unauthenticated registry")
	}
	if len(token) < 16 {
		return nil, errors.New("REGISTRY_TOKEN is too short (<16 chars) — refusing to start")
	}
	return &Server{Log: log, mux: http.NewServeMux(), token: token, ready: ready, name: name}, nil
}

// Mux exposes the router so each registry can register its own /v1 routes.
func (s *Server) Mux() *http.ServeMux { return s.mux }

// Serve runs until ctx is cancelled, then drains in-flight requests.
func (s *Server) Serve(ctx context.Context) error {
	port := os.Getenv("REGISTRY_PORT")
	if port == "" {
		port = "8100"
	}

	s.mux.HandleFunc("/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "registry": s.name})
	})
	s.mux.HandleFunc("/v1/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := s.ready(r.Context()); err != nil {
			WriteErr(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"status": "ready", "registry": s.name})
	})

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: s.accessLog(s.authenticate(s.mux)),
		// A registry answers small queries against a local database. Every phase
		// of a request is bounded so one stuck caller cannot pin a connection.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Server-lifecycle goroutine, not a request handler: ctx is already cancelled
	// (that is what wakes it), so a fresh context is required to bound Shutdown.
	go func() { // #nosec G118 -- server-lifecycle goroutine, no request context exists here
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	s.Log.Info("registry API listening on :%s (org-net only)", port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// authenticate gates every route but the two probes on the shared service token.
// The probes stay open so a compose healthcheck — which has no way to hold a
// secret — can still tell whether the process is serving.
func (s *Server) authenticate(next http.Handler) http.Handler {
	want := []byte(s.token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The two probes are open so a compose healthcheck — which has no way to
		// hold a secret — can tell whether the process is serving.
		//
		// /oauth/* is open because it is reached by a CITIZEN'S BROWSER through the
		// connector's verbatim proxy, not by the connector itself: a browser has no
		// service token, and requiring one would break every Taxisnet login. Its
		// security is the OAuth flow's own (PKCE, exact redirect_uri allowlist,
		// bcrypt credentials, double-submit CSRF), not this gate. Only the ΑΑΔΕ
		// registry mounts anything under that prefix.
		if r.URL.Path == "/v1/health" || r.URL.Path == "/v1/ready" ||
			strings.HasPrefix(r.URL.Path, "/oauth/") {
			next.ServeHTTP(w, r)
			return
		}
		got := []byte(bearer(r))
		// Compare a fixed-size digest-shaped pair: ConstantTimeCompare returns 0
		// for differing lengths, which would leak length by timing on the length
		// check itself, so guard the length separately and cheaply.
		if len(got) != len(want) || subtle.ConstantTimeCompare(got, want) != 1 {
			s.Log.Warn("rejected unauthenticated %s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
			WriteErr(w, http.StatusUnauthorized, "invalid service token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearer(r *http.Request) string {
	const p = "Bearer "
	h := r.Header.Get("Authorization")
	if len(h) > len(p) && h[:len(p)] == p {
		return h[len(p):]
	}
	return ""
}

// RequestIDHeader carries the connector's correlation id so a connector log line
// and a registry log line for the same call can be joined.
const RequestIDHeader = "X-Request-Id"

type ridKey struct{}

// RequestID returns the caller's correlation id, or "-" when absent.
func RequestID(ctx context.Context) string {
	if v, ok := ctx.Value(ridKey{}).(string); ok && v != "" {
		return v
	}
	return "-"
}

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := r.Header.Get(RequestIDHeader)
		if rid == "" {
			rid = newID()
		}
		w.Header().Set(RequestIDHeader, rid)
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), ridKey{}, rid)))
		// 5xx is the registry's own fault and must be visible without OPEKEPE_DEBUG;
		// everything else is routine traffic on a private network.
		if rec.status >= 500 {
			s.Log.Error("%s %s → %d (%s) rid=%s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond), rid)
			return
		}
		s.Log.Debug("%s %s → %d (%s) rid=%s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond), rid)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Flush forwards to the wrapper writer when it supports it, so the recorder does
// not silently disable streaming for any handler that needs it.
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// Cannot happen on any supported OS; a time-based id is still unique
		// enough for log correlation and is better than an all-zero one.
		return fmt.Sprintf("t%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// ── JSON helpers ─────────────────────────────────────────────────────────────

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteErr writes a {"error": msg} body with the given status. The connector's
// regclient maps 404 to ErrNotFound (a business fact) and 5xx to ErrUnavailable
// (a failure) — the distinction the old mock fallback collapsed.
func WriteErr(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg})
}

// DecodeBody reads and decodes a JSON request body, capped at maxBody.
func DecodeBody(r *http.Request, v any) error {
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	if len(b) == 0 {
		return errors.New("empty request body")
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

// Method rejects anything but the wanted verb, returning false when it wrote a
// 405 so the handler can simply return.
func Method(w http.ResponseWriter, r *http.Request, want string) bool {
	if r.Method != want {
		WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	return true
}
