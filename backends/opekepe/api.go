package main

import (
	"context"
	"encoding/json"
	"net/http"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mock"
	"opekepe/backends/internal/svc"
)

// API adds the OPEKEPE-only admin/seed/overview routes on top of the shared
// read-only surface (internal/httpapi). Reads are the shared surface; writes and
// the aggregated demo overview stay here, as they are the orchestrator's job.
type API struct {
	s  *svc.Service
	fa *farmerAPI // self-custody αγρότες (FarmersMSP): enroll proxy + offline signing
}

// NewAPI builds the OPEKEPE REST extras. The farmer self-custody surface is
// best-effort: if its gateway can't initialise (e.g. FarmersMSP crypto not yet
// generated) the rest of the API still serves and those routes are simply absent.
func NewAPI(s *svc.Service) *API {
	a := &API{s: s}
	if fa, err := newFarmerAPI(s); err != nil {
		s.Log.Error("farmer self-custody gateway disabled: %v", err)
	} else {
		a.fa = fa
	}
	return a
}

// Serve starts the shared read API plus OPEKEPE's admin extras on the same port.
func (a *API) Serve(ctx context.Context) {
	httpapi.New(a.s).Serve(ctx, a.registerAdmin)
}

// registerAdmin mounts the OPEKEPE-specific (write / orchestrator) routes.
func (a *API) registerAdmin(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/overview", a.overview)
	mux.HandleFunc("/api/admin/seed/policy", a.seedPolicy)
	mux.HandleFunc("/api/admin/seed/farmer", a.seedFarmer)
	mux.HandleFunc("/api/admin/seed/entitlement-request", a.seedEntitlementRequest)
	mux.HandleFunc("/api/admin/seed/application", a.seedApplication)
	if a.fa != nil {
		a.fa.register(mux)
	}
}

// GET /api/admin/overview — aggregated status across all seeded test farmers.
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
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"farmers": out, "count": len(out)})
}

// ── Seed endpoints (POST) ────────────────────────────────────────────────────

// POST /api/admin/seed/policy — body: full policy JSON
func (a *API) seedPolicy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	endorsers := []string{"OpekepeMSP", "MinistryMSP"}
	_, err = a.s.Conn.SubmitOpts(config.PolicyCC,
		"PolicyContract:CreatePolicy", nil, endorsers, string(body))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "policy created"})
}

// POST /api/admin/seed/farmer — body: {"farmerId","fabricId","fullName","category","birthYear"}
func (a *API) seedFarmer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.EntitlementCC,
		"FarmerContract:RegisterFarmer", string(body))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "farmer registered"})
}

// POST /api/admin/seed/entitlement-request — body: full SubmitEntitlementRequest JSON
func (a *API) seedEntitlementRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.EntitlementCC,
		"EntitlementRequestContract:SubmitEntitlementRequest", string(body))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "entitlement request submitted"})
}

// POST /api/admin/seed/application — body: full RegisterApplication JSON
func (a *API) seedApplication(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.SubsidyCC,
		"ApplicationContract:RegisterApplication", string(body))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "application registered"})
}
