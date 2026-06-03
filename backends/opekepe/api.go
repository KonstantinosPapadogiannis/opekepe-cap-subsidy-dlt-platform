package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/opekepe/backends/internal/config"
	"github.com/opekepe/backends/internal/mock"
	"github.com/opekepe/backends/internal/svc"
)

// API exposes read-only chaincode queries over HTTP for the dApp / admins.
type API struct {
	s *svc.Service
}

// NewAPI builds the REST surface.
func NewAPI(s *svc.Service) *API { return &API{s: s} }

// Serve starts the HTTP server and shuts it down when ctx is cancelled.
func (a *API) Serve(ctx context.Context) {
	port := os.Getenv("OPEKEPE_API_PORT")
	if port == "" {
		port = "8090"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", a.health)
	mux.HandleFunc("/api/farmers/", a.getFarmer)
	mux.HandleFunc("/api/entitlements/", a.getEntitlements)
	mux.HandleFunc("/api/applications/", a.getApplication)
	mux.HandleFunc("/api/applications", a.queryApplications)
	mux.HandleFunc("/api/admin/overview", a.overview)

	// ── Seed / write endpoints (POST only) ──
	mux.HandleFunc("/api/admin/seed/policy", a.seedPolicy)
	mux.HandleFunc("/api/admin/seed/farmer", a.seedFarmer)
	mux.HandleFunc("/api/admin/seed/entitlement-request", a.seedEntitlementRequest)
	mux.HandleFunc("/api/admin/seed/application", a.seedApplication)

	srv := &http.Server{Addr: ":" + port, Handler: logging(a.s, mux)}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	a.s.Log.Info("REST API listening on http://localhost:%s  (/health, /api/admin/overview)", port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		a.s.Log.Error("REST API stopped: %v", err)
	}
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "opekepe-orchestrator",
		"msp":     a.s.Conn.MSPID(),
		"channel": config.ChannelName,
	})
}

// GET /api/farmers/{afm}
func (a *API) getFarmer(w http.ResponseWriter, r *http.Request) {
	afm := strings.TrimPrefix(r.URL.Path, "/api/farmers/")
	if afm == "" {
		writeErr(w, http.StatusBadRequest, "missing ΑΦΜ")
		return
	}
	raw, err := a.s.Conn.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", afm)
	a.respond(w, raw, err)
}

// GET /api/entitlements/{afm}?period=2023-2027
func (a *API) getEntitlements(w http.ResponseWriter, r *http.Request) {
	afm := strings.TrimPrefix(r.URL.Path, "/api/entitlements/")
	if afm == "" {
		writeErr(w, http.StatusBadRequest, "missing ΑΦΜ")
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
func (a *API) getApplication(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/applications/")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", id)
	a.respond(w, raw, err)
}

// GET /api/applications?status=SUBMITTED&year=2026  OR  ?farmer=800123456&year=2026
func (a *API) queryApplications(w http.ResponseWriter, r *http.Request) {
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
		writeErr(w, http.StatusBadRequest, "provide ?status=… or ?farmer=…")
	}
}

// GET /api/admin/overview — aggregated status across all seeded farmers.
func (a *API) overview(w http.ResponseWriter, r *http.Request) {
	type row struct {
		FarmerID     string          `json:"farmerId"`
		FullName     string          `json:"fullName"`
		Scenario     string          `json:"scenario"`
		Farmer       json.RawMessage `json:"farmer,omitempty"`
		Entitlements json.RawMessage `json:"entitlements,omitempty"`
		Applications json.RawMessage `json:"applications,omitempty"`
	}
	out := make([]row, 0, len(mock.Dataset))
	for afm, prof := range mock.Dataset {
		rw := row{FarmerID: afm, FullName: prof.FullName, Scenario: prof.Scenario}
		if raw, err := a.s.Conn.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", afm); err == nil {
			rw.Farmer = raw
		}
		if raw, err := a.s.Conn.Evaluate(config.EntitlementCC, "EntitlementQueryContract:GetFarmerEntitlements", afm, config.DefaultKAPPeriod); err == nil {
			rw.Entitlements = raw
		}
		if raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryByFarmer", afm, "2026"); err == nil {
			rw.Applications = raw
		}
		out = append(out, rw)
	}
	writeJSON(w, http.StatusOK, map[string]any{"farmers": out, "count": len(out)})
}

// respond writes a chaincode query result (already JSON) or an error.
func (a *API) respond(w http.ResponseWriter, raw []byte, err error) {
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if len(raw) == 0 {
		raw = []byte("null")
	}
	_, _ = w.Write(raw)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// logging is a tiny access-log middleware.
func logging(s *svc.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		s.Log.Debug("HTTP %s %s", r.Method, r.URL.Path)
	})
}

// ── Seed endpoints (POST) ────────────────────────────────────────────────────

// POST /api/admin/seed/policy — body: full policy JSON
func (a *API) seedPolicy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	endorsers := []string{"OpekepeMSP", "MinistryMSP"}
	_, err = a.s.Conn.SubmitOpts(config.PolicyCC,
		"PolicyContract:CreatePolicy", nil, endorsers, string(body))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "policy created"})
}

// POST /api/admin/seed/farmer — body: {"farmerId","fabricId","fullName","category","birthYear"}
func (a *API) seedFarmer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.EntitlementCC,
		"FarmerContract:RegisterFarmer", string(body))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "farmer registered"})
}

// POST /api/admin/seed/entitlement-request — body: full SubmitEntitlementRequest JSON
func (a *API) seedEntitlementRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.EntitlementCC,
		"EntitlementRequestContract:SubmitEntitlementRequest", string(body))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "entitlement request submitted"})
}

// POST /api/admin/seed/application — body: full RegisterApplication JSON
func (a *API) seedApplication(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.SubsidyCC,
		"ApplicationContract:RegisterApplication", string(body))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "application registered"})
}

func readBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 1<<20)) // 1 MB max
}

