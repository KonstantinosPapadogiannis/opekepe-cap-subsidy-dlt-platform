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

// adminRoutes mounts the Ministry's reserve-configuration surface on top of the
// shared read API. Unlike the other registries the reserve is not per-farmer, so
// the write configures the national budget (capacity + parameters) and can reset
// the consumed counter.
//
//	POST /api/admin/reserve   body = ReserveConfig   → upsert
//
// URL and payload unchanged; the connector now asks the reserve service instead
// of writing into its database. Staff authentication stays here in the connector.
func adminRoutes(s *svc.Service, res reserve, defaultPeriod string) func(*http.ServeMux) {
	return func(mux *http.ServeMux) {
		mux.HandleFunc("/api/admin/reserve", func(w http.ResponseWriter, r *http.Request) {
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
			var cfg ReserveConfig
			if err := json.Unmarshal(raw, &cfg); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid reserve config: "+err.Error())
				return
			}
			if strings.TrimSpace(cfg.KAPPeriod) == "" {
				cfg.KAPPeriod = defaultPeriod
			}
			out, err := res.configure(r.Context(), cfg.KAPPeriod, map[string]any{
				"capacity":         cfg.Capacity,
				"entitlementValue": cfg.EntitlementValue,
				"bonusRate":        cfg.BonusRate,
				"resetConsumed":    cfg.ResetConsumed,
			})
			if err != nil {
				status := http.StatusBadGateway
				var apiErr *regclient.APIError
				if errors.As(err, &apiErr) {
					status = apiErr.Status
				}
				httpapi.WriteErr(w, status, "configure failed: "+err.Error())
				return
			}
			s.Log.Info("national reserve configured for %s (capacity %d, reset=%v)",
				cfg.KAPPeriod, cfg.Capacity, cfg.ResetConsumed)
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"result": "configured", "reserve": out})
		})
	}
}
