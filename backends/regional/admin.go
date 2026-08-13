package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/regclient"
	"opekepe/backends/internal/svc"
)

// adminRoutes mounts Regional's registry surface on top of the shared read API.
// Staff of the regional authority create or update a farmer's land holding (both
// the entitlement and ΕΑΕ views) in Regional's own database, and read back the
// registry itself — the parcel base the portal displays.
//
//	GET  /api/admin/registry                       → every parcel on record
//	POST /api/admin/registry   body = LandRecord   → upsert (source=provisioned)
//
// The URL and payloads are unchanged — regional-portal and gen-external.sh call
// exactly what they called before. What changed is behind it: the connector now
// asks the cadastre instead of writing into its database. Staff authentication
// (Keycloak realm role) stays here; the cadastre only checks the service token.
//
// The routes are always mounted. They used to vanish when no DATABASE_URL was
// set, so a misconfigured deployment answered 404 — indistinguishable from "this
// endpoint does not exist".
func adminRoutes(s *svc.Service, cad cadastre) func(*http.ServeMux) {
	return func(mux *http.ServeMux) {
		mux.HandleFunc("/api/admin/registry", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				parcels, err := cad.listParcels(r.Context())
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
			var rec LandRecord
			if err := json.Unmarshal(raw, &rec); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid land record: "+err.Error())
				return
			}
			rec.AFM = strings.TrimSpace(rec.AFM)
			if rec.AFM == "" {
				httpapi.WriteErr(w, http.StatusBadRequest, "afm is required")
				return
			}
			out, err := cad.provision(r.Context(), rec)
			if err != nil {
				status := http.StatusBadGateway
				var apiErr *regclient.APIError
				if errors.As(err, &apiErr) {
					status = apiErr.Status
				}
				httpapi.WriteErr(w, status, "provision failed: "+err.Error())
				return
			}
			s.Log.Info("land registry provisioned ΑΦΜ %s (%.2f ha)", rec.AFM, rec.EligibleHa)
			httpapi.WriteJSON(w, http.StatusOK, out)
		})
	}
}
