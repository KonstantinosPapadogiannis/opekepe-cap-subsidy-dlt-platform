package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

// taxisnetProvisionStatus maps store provisioning errors to HTTP status codes.
func taxisnetProvisionStatus(err error) int {
	switch {
	case errors.Is(err, store.ErrTaxisnetNoTaxRecord), errors.Is(err, store.ErrTaxisnetWeakPassword):
		return http.StatusBadRequest
	case errors.Is(err, store.ErrTaxisnetExists):
		return http.StatusConflict
	default:
		return http.StatusBadGateway
	}
}

// adminRoutes mounts AADE's registry-provisioning surface on top of the shared
// read API. It is the "real" onboarding path: staff of the tax authority create
// or update a taxpayer's record in AADE's own database, the same way the
// registry would already hold every real citizen. Returns nil when no DB is
// configured, so the route is simply absent (→ 404) on a fixtures-only host.
//
//	POST /api/admin/registry            body = store.TaxRecord   → upsert (source=provisioned)
//	POST /api/admin/taxisnet/provision  body = {afm,fullName,email,password} → create Taxisnet account
func adminRoutes(s *svc.Service, st *store.Store) func(*http.ServeMux) {
	if st == nil {
		return nil
	}
	return func(mux *http.ServeMux) {
		mux.HandleFunc("/api/admin/taxisnet/provision", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				httpapi.WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			if !httpapi.RequireActor(w, r) {
				return
			}
			raw, err := httpapi.ReadBody(r)
			if err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "could not read body")
				return
			}
			var req struct {
				AFM      string `json:"afm"`
				FullName string `json:"fullName"`
				Email    string `json:"email"`
				Password string `json:"password"`
			}
			if err := json.Unmarshal(raw, &req); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid request: "+err.Error())
				return
			}
			req.AFM = strings.TrimSpace(req.AFM)
			if req.AFM == "" {
				httpapi.WriteErr(w, http.StatusBadRequest, "afm is required")
				return
			}
			if err := st.ProvisionTaxisnetAccount(r.Context(), req.AFM, req.FullName, req.Email, req.Password, "provisioned"); err != nil {
				httpapi.WriteErr(w, taxisnetProvisionStatus(err), "provision failed: "+err.Error())
				return
			}
			status := "provisioned"
			if req.Password != "" {
				status = "active"
			}
			s.Log.Info("taxisnet account provisioned ΑΦΜ %s (status %s)", req.AFM, status)
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"result": status,
				"afm":    req.AFM,
			})
		})

		mux.HandleFunc("/api/admin/registry", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				httpapi.WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			if !httpapi.RequireActor(w, r) {
				return
			}
			raw, err := httpapi.ReadBody(r)
			if err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "could not read body")
				return
			}
			var rec store.TaxRecord
			if err := json.Unmarshal(raw, &rec); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid tax record: "+err.Error())
				return
			}
			rec.AFM = strings.TrimSpace(rec.AFM)
			if rec.AFM == "" {
				httpapi.WriteErr(w, http.StatusBadRequest, "afm is required")
				return
			}
			if err := st.UpsertTax(r.Context(), rec, "provisioned"); err != nil {
				httpapi.WriteErr(w, http.StatusBadGateway, "provision failed: "+err.Error())
				return
			}
			s.Log.Info("tax registry provisioned ΑΦΜ %s (category %s, compliant=%v)",
				rec.AFM, rec.ConfirmedCategory, rec.TaxCompliant)
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"result": "provisioned",
				"afm":    rec.AFM,
				"record": rec,
			})
		})
	}
}
