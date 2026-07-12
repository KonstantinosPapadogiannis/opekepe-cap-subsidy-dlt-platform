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
	"opekepe/backends/internal/mock"
	"opekepe/backends/internal/svc"
)

// allApplicationStatuses is the full set of subsidy_application states, used to
// aggregate a "list all applications" view from the per-status rich queries the
// chaincode exposes (there is no single GetAll query).
var allApplicationStatuses = []string{
	"SUBMITTED", "UNDER_VALIDATION", "VALIDATION_COMPLETE", "ELIGIBILITY_ASSESSED",
	"APPROVED", "PAYMENT_ORDER_ISSUED", "PAYMENT_COMPLETE", "PAYMENT_FAILED",
	"REJECTED", "CANCELLED",
}

// paymentStatuses are the states that carry a payment order/record.
var paymentStatuses = []string{"PAYMENT_ORDER_ISSUED", "PAYMENT_COMPLETE", "PAYMENT_FAILED"}

// Server serves the shared read-only routes for one org's backend.
type Server struct{ s *svc.Service }

// New builds a read API bound to the given backend service (its own peer).
func New(s *svc.Service) *Server { return &Server{s: s} }

// Register mounts the shared read-only routes onto mux.
func (a *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("/health", a.health)
	mux.HandleFunc("/api/farmers", a.listFarmers)  // exact: list all
	mux.HandleFunc("/api/farmers/", a.getFarmer)   // subtree: {afm} · {afm}/applications
	mux.HandleFunc("/api/entitlements/", a.getEntitlements)
	mux.HandleFunc("/api/applications", a.queryApplications) // exact: list/query
	mux.HandleFunc("/api/applications/", a.getApplication)   // subtree: {id} · {id}/history · {id}/validations
	mux.HandleFunc("/api/payment-orders", a.listPaymentOrders)
	mux.HandleFunc("/api/national-reserve", a.nationalReserve)
	mux.HandleFunc("/api/entitlement-requests", a.listEntitlementRequests)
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

// GET /api/farmers/{afm}  ·  GET /api/farmers/{afm}/applications
func (a *Server) getFarmer(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/farmers/")
	if rest == "" {
		WriteErr(w, http.StatusBadRequest, "missing ΑΦΜ")
		return
	}
	// {afm}/applications → this farmer's applications
	if afm, ok := strings.CutSuffix(rest, "/applications"); ok {
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryByFarmer", afm)
		a.respond(w, raw, err)
		return
	}
	raw, err := a.s.Conn.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", rest)
	a.respond(w, raw, err)
}

// GET /api/farmers — list every farmer. The entitlement chaincode has no "list all"
// query, so we derive the roster from the application ledger (unique farmerIds) and
// resolve each. Farmers registered only in the CA (self-custody, not yet on-chain)
// are skipped silently.
func (a *Server) listFarmers(w http.ResponseWriter, _ *http.Request) {
	ids, err := a.allFarmerIDs()
	if err != nil {
		WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]json.RawMessage, 0, len(ids))
	for _, id := range ids {
		raw, err := a.s.Conn.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", id)
		if err == nil && len(raw) > 0 {
			out = append(out, raw)
		}
	}
	WriteJSON(w, http.StatusOK, out)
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

// GET /api/applications/{id}  ·  /{id}/history  ·  /{id}/validations
func (a *Server) getApplication(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/applications/")
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	switch {
	case strings.HasSuffix(id, "/history"):
		id = strings.TrimSuffix(id, "/history")
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:GetApplicationHistory", id)
		a.respond(w, raw, err)
	case strings.HasSuffix(id, "/validations"):
		id = strings.TrimSuffix(id, "/validations")
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:GetValidationAuditTrail", id)
		a.respond(w, raw, err)
	default:
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", id)
		a.respond(w, raw, err)
	}
}

// GET /api/applications                       → all applications (aggregated)
// GET /api/applications?status=SUBMITTED       → by status
// GET /api/applications?farmer=800123456       → by farmer
func (a *Server) queryApplications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch {
	case q.Get("farmer") != "":
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryByFarmer", q.Get("farmer"))
		a.respond(w, raw, err)
	case q.Get("status") != "":
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", q.Get("status"))
		a.respond(w, raw, err)
	default:
		a.respondJSONList(w, a.aggregateByStatus(allApplicationStatuses))
	}
}

// GET /api/payment-orders — applications in a payment-carrying state.
func (a *Server) listPaymentOrders(w http.ResponseWriter, _ *http.Request) {
	a.respondJSONList(w, a.aggregateByStatus(paymentStatuses))
}

// GET /api/national-reserve — the Ministry backend's live reserve view (mock).
func (a *Server) nationalReserve(w http.ResponseWriter, _ *http.Request) {
	capacity, consumed, remaining := mock.Reserve.Snapshot()
	util := 0.0
	if capacity > 0 {
		util = float64(consumed) / float64(capacity) * 100
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"kapPeriod":             config.DefaultKAPPeriod,
		"totalEntitlements":     capacity,
		"availableEntitlements": remaining,
		"allocatedEntitlements": consumed,
		"utilizationPercent":    util,
	})
}

// GET /api/entitlement-requests — the entitlement chaincode exposes no rich query
// for requests, so this returns an empty list for now (proper GetAll is a chaincode
// upgrade). Kept so the portal gets a valid [] instead of a 404.
func (a *Server) listEntitlementRequests(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, []json.RawMessage{})
}

// ── aggregation helpers ───────────────────────────────────────────────────────

// aggregateByStatus merges the rich-query results of several statuses into one
// flat list of the raw application objects (rich-query {key,value} pairs).
func (a *Server) aggregateByStatus(statuses []string) []json.RawMessage {
	out := []json.RawMessage{}
	for _, st := range statuses {
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", st)
		if err != nil || len(raw) == 0 {
			continue
		}
		var rows []json.RawMessage
		if json.Unmarshal(raw, &rows) == nil {
			out = append(out, rows...)
		}
	}
	return out
}

// allFarmerIDs collects the distinct farmerIds seen across all applications.
func (a *Server) allFarmerIDs() ([]string, error) {
	rows := a.aggregateByStatus(allApplicationStatuses)
	seen := map[string]bool{}
	ids := []string{}
	for _, row := range rows {
		var wrap struct {
			Value struct {
				FarmerID string `json:"farmerId"`
			} `json:"value"`
			FarmerID string `json:"farmerId"`
		}
		if json.Unmarshal(row, &wrap) != nil {
			continue
		}
		id := wrap.Value.FarmerID
		if id == "" {
			id = wrap.FarmerID
		}
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// respondJSONList writes a slice of already-encoded JSON objects as a JSON array.
func (a *Server) respondJSONList(w http.ResponseWriter, items []json.RawMessage) {
	if items == nil {
		items = []json.RawMessage{}
	}
	WriteJSON(w, http.StatusOK, items)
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
