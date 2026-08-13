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

// registryStatus maps a registry failure to the status the portal should see.
//
// The ΑΑΔΕ decides what is a bad request (no tax record for this ΑΦΜ, weak
// password) and what is a conflict (the account already exists) — those rules
// belong to the tax authority, not to the connector, so the connector no longer
// enumerates them. It simply passes the registry's own status through, and
// reserves 502 for "the ΑΑΔΕ did not answer at all".
func registryStatus(err error) int {
	var apiErr *regclient.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status
	}
	return http.StatusBadGateway
}

// adminRoutes mounts AADE's registry-provisioning surface on top of the shared
// read API. It is the "real" onboarding path: staff of the tax authority create
// or update a taxpayer's record in the ΑΑΔΕ's own registry, the same way it would
// already hold every real citizen.
//
//	POST /api/admin/registry            body = TaxRecord   → upsert (source=provisioned)
//	POST /api/admin/taxisnet/provision  body = {afm,fullName,email,password} → create Taxisnet account
//
// URLs and payloads are unchanged — gen-citizens.sh, gen-external.sh and the
// aade-portal call exactly what they called before. Staff authentication
// (Keycloak realm role) stays here in the connector; the registry checks only the
// service token. The routes are now always mounted: they used to vanish without a
// DATABASE_URL, so a misconfigured deployment answered 404 rather than saying so.
func adminRoutes(s *svc.Service, tx taxis) func(*http.ServeMux) {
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
			if _, err := tx.provisionTaxisnet(r.Context(), req.AFM, req.FullName, req.Email, req.Password); err != nil {
				httpapi.WriteErr(w, registryStatus(err), "provision failed: "+err.Error())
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
			var rec TaxRecord
			if err := json.Unmarshal(raw, &rec); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid tax record: "+err.Error())
				return
			}
			rec.AFM = strings.TrimSpace(rec.AFM)
			if rec.AFM == "" {
				httpapi.WriteErr(w, http.StatusBadRequest, "afm is required")
				return
			}
			out, err := tx.upsertTax(r.Context(), rec)
			if err != nil {
				httpapi.WriteErr(w, registryStatus(err), "provision failed: "+err.Error())
				return
			}
			s.Log.Info("tax registry provisioned ΑΦΜ %s (category %s, compliant=%v)",
				rec.AFM, rec.ConfirmedCategory, rec.TaxCompliant)
			httpapi.WriteJSON(w, http.StatusOK, out)
		})
	}
}
