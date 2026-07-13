package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

// adminRoutes mounts the Bank's account-provisioning surface on top of the
// shared read API. Staff of the paying bank create or update a farmer's Core
// Banking account. Returns nil when no DB is configured (→ route absent, 404).
//
//	POST /api/admin/registry   body = store.BankAccount   → upsert (source=provisioned)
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
			var acct store.BankAccount
			if err := json.Unmarshal(raw, &acct); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid bank account: "+err.Error())
				return
			}
			acct.AFM = strings.TrimSpace(acct.AFM)
			if acct.AFM == "" {
				httpapi.WriteErr(w, http.StatusBadRequest, "afm is required")
				return
			}
			// A provisioned account defaults to a successful first attempt unless the
			// caller explicitly describes a failure scenario (an error code, or a
			// retry-only success).
			if acct.ErrorCode == "" && !acct.RetrySuccess {
				acct.Success = true
			}
			if err := st.UpsertBankAccount(r.Context(), acct, "provisioned"); err != nil {
				httpapi.WriteErr(w, http.StatusBadGateway, "provision failed: "+err.Error())
				return
			}
			s.Log.Info("core banking provisioned ΑΦΜ %s (%s)", acct.AFM, acct.BankName)
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"result": "provisioned",
				"afm":    acct.AFM,
				"record": acct,
			})
		})
	}
}
