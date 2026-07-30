package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

// adminRoutes mounts Regional's registry surface on top of the shared read API.
// Staff of the regional authority create or update a farmer's land holding (both
// the entitlement and ΕΑΕ views) in Regional's own database, and read back the
// registry itself — the parcel base the portal displays.
// Returns nil when no DB is configured (→ route absent, 404).
//
//	GET  /api/admin/registry                             → every parcel on record
//	POST /api/admin/registry   body = store.LandRecord   → upsert (source=provisioned)
func adminRoutes(s *svc.Service, st *store.Store) func(*http.ServeMux) {
	if st == nil {
		return nil
	}
	return func(mux *http.ServeMux) {
		mux.HandleFunc("/api/admin/registry", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				parcels, err := st.ListRegistryParcels(r.Context())
				if err != nil {
					httpapi.WriteErr(w, http.StatusBadGateway, "registry read failed: "+err.Error())
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, parcels)
				return
			}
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
			var rec store.LandRecord
			if err := json.Unmarshal(raw, &rec); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid land record: "+err.Error())
				return
			}
			rec.AFM = strings.TrimSpace(rec.AFM)
			if rec.AFM == "" {
				httpapi.WriteErr(w, http.StatusBadRequest, "afm is required")
				return
			}
			if err := st.ProvisionLand(r.Context(), rec, "provisioned"); err != nil {
				httpapi.WriteErr(w, http.StatusBadGateway, "provision failed: "+err.Error())
				return
			}
			s.Log.Info("land registry provisioned ΑΦΜ %s (%.2f ha)", rec.AFM, rec.EligibleHa)
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"result": "provisioned",
				"afm":    rec.AFM,
				"record": rec,
			})
		})
	}
}
