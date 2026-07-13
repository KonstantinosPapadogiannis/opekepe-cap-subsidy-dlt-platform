package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

// adminRoutes mounts AADE's registry-provisioning surface on top of the shared
// read API. It is the "real" onboarding path: staff of the tax authority create
// or update a taxpayer's record in AADE's own database, the same way the
// registry would already hold every real citizen. Returns nil when no DB is
// configured, so the route is simply absent (→ 404) on a fixtures-only host.
//
//	POST /api/admin/registry   body = store.TaxRecord   → upsert (source=provisioned)
func adminRoutes(s *svc.Service, st *store.Store) func(*http.ServeMux) {
	if st == nil {
		return nil
	}
	return func(mux *http.ServeMux) {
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
