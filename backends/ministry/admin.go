package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

// adminRoutes mounts the Ministry's reserve-configuration surface on top of the
// shared read API. Unlike the other registries the reserve is not per-farmer, so
// the write configures the national budget (capacity + parameters) and can reset
// the consumed counter. Returns nil when no DB is configured (→ route absent).
//
//	POST /api/admin/reserve   body = store.ReserveConfig   → upsert
func adminRoutes(s *svc.Service, st *store.Store, defaultPeriod string) func(*http.ServeMux) {
	if st == nil {
		return nil
	}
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
			var cfg store.ReserveConfig
			if err := json.Unmarshal(raw, &cfg); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid reserve config: "+err.Error())
				return
			}
			if strings.TrimSpace(cfg.KAPPeriod) == "" {
				cfg.KAPPeriod = defaultPeriod
			}
			if err := st.ConfigureReserve(r.Context(), cfg); err != nil {
				httpapi.WriteErr(w, http.StatusBadGateway, "configure failed: "+err.Error())
				return
			}
			s.Log.Info("national reserve configured for %s (capacity %d, reset=%v)",
				cfg.KAPPeriod, cfg.Capacity, cfg.ResetConsumed)
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"result": "configured", "config": cfg})
		})
	}
}
