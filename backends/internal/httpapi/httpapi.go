// Package httpapi is the shared read-only REST surface that EVERY consortium
// backend exposes for its own portal. Each handler runs a Fabric *Evaluate*
// (query) through the backend's own Conn — i.e. against THAT org's own peer and
// MSP identity — so every portal reads the ledger "through its own org's eyes",
// including only the Private Data Collections that org is a member of.
//
// Writes and admin operations are NOT here: they stay org-specific (e.g. the
// OPEKEPE orchestrator's /api/admin/seed/* routes) and are added via the `extra`
// hook of Serve. The browser never talks to a peer directly — this HTTP layer is
// the bridge that holds the org's signing identity server-side and translates
// HTTP/JSON ⇄ signed Fabric gateway calls.
package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/svc"
)

// Server serves the shared read-only routes for one org's backend.
type Server struct{ s *svc.Service }

// New builds a read API bound to the given backend service (its own peer).
func New(s *svc.Service) *Server { return &Server{s: s} }

// Register mounts the shared read-only routes onto mux.
func (a *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("/health", a.health)
	mux.HandleFunc("/api/farmers/", a.getFarmer)
	mux.HandleFunc("/api/entitlements/", a.getEntitlements)
	mux.HandleFunc("/api/applications/", a.getApplication)
	mux.HandleFunc("/api/applications", a.queryApplications)
}

// Serve mounts the shared read routes (plus any org-specific `extra` routes) and
// runs the HTTP server on API_PORT (default 8090) until ctx is cancelled.
func (a *Server) Serve(ctx context.Context, extra func(*http.ServeMux)) {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8090"
	}

	mux := http.NewServeMux()
	a.Register(mux)
	if extra != nil {
		extra(mux)
	}

	// OIDC: verify every request's Bearer token (except /health) against this
	// org's Keycloak realm before it reaches any handler.
	auth := newAuthz(a.s)
	srv := &http.Server{Addr: ":" + port, Handler: logging(a.s, auth.wrap(mux))}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	a.s.Log.Info("REST API listening on :%s (reads → own peer, MSP %s)", port, a.s.Conn.MSPID())
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		a.s.Log.Error("REST API stopped: %v", err)
	}
}

func (a *Server) health(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"msp":     a.s.Conn.MSPID(),
		"channel": config.ChannelName,
	})
}

// GET /api/farmers/{afm}
func (a *Server) getFarmer(w http.ResponseWriter, r *http.Request) {
	afm := strings.TrimPrefix(r.URL.Path, "/api/farmers/")
	if afm == "" {
		WriteErr(w, http.StatusBadRequest, "missing ΑΦΜ")
		return
	}
	raw, err := a.s.Conn.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", afm)
	a.respond(w, raw, err)
}

// GET /api/entitlements/{afm}?period=2023-2027
func (a *Server) getEntitlements(w http.ResponseWriter, r *http.Request) {
	afm := strings.TrimPrefix(r.URL.Path, "/api/entitlements/")
	if afm == "" {
		WriteErr(w, http.StatusBadRequest, "missing ΑΦΜ")
		return
	}
	period := r.URL.Query().Get("period")
	if period == "" {
		period = config.DefaultKAPPeriod
	}
	raw, err := a.s.Conn.Evaluate(config.EntitlementCC,
		"EntitlementQueryContract:GetFarmerEntitlements", afm, period)
	a.respond(w, raw, err)
}

// GET /api/applications/{id}
func (a *Server) getApplication(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/applications/")
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", id)
	a.respond(w, raw, err)
}

// GET /api/applications?status=SUBMITTED&year=2026  OR  ?farmer=800123456&year=2026
func (a *Server) queryApplications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	year := q.Get("year")
	if year == "" {
		year = "2026"
	}
	switch {
	case q.Get("farmer") != "":
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryByFarmer", q.Get("farmer"), year)
		a.respond(w, raw, err)
	case q.Get("status") != "":
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", q.Get("status"), year)
		a.respond(w, raw, err)
	default:
		WriteErr(w, http.StatusBadRequest, "provide ?status=… or ?farmer=…")
	}
}

// respond writes a chaincode query result (already JSON) or maps the error.
func (a *Server) respond(w http.ResponseWriter, raw []byte, err error) {
	if err != nil {
		WriteErr(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if len(raw) == 0 {
		raw = []byte("null")
	}
	_, _ = w.Write(raw)
}

// ── shared helpers (exported so org-specific handlers reuse the conventions) ──

// WriteJSON writes v as a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteErr writes a {"error": msg} JSON body with the given status.
func WriteErr(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg})
}

// ReadBody reads a request body, capped at 1 MB.
func ReadBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 1<<20))
}

// logging is a tiny access-log middleware.
func logging(s *svc.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		s.Log.Debug("HTTP %s %s", r.Method, r.URL.Path)
	})
}
