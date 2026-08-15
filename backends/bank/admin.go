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

// adminRoutes mounts the Bank's account-provisioning surface on top of the
// shared read API. Staff of the paying bank create or update a farmer's Core
// Banking account.
//
//	POST /api/admin/registry   body = BankAccount   → upsert (source=provisioned)
//
// The URL and payload are unchanged: deploy/scripts/gen-external.sh and the
// bank-portal call exactly what they called before. What changed is behind it —
// the connector no longer writes into core banking's database, it asks core
// banking to do it. Staff authentication (Keycloak realm role) stays here in the
// connector; the registry only checks the service token.
//
// The route is now always mounted. It used to disappear when no DATABASE_URL was
// configured, which meant a misconfigured deployment answered 404 to
// provisioning — indistinguishable from "this endpoint does not exist".
func adminRoutes(s *svc.Service, bk banker) func(*http.ServeMux) {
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
			var acct BankAccount
			if err := json.Unmarshal(raw, &acct); err != nil {
				httpapi.WriteErr(w, http.StatusBadRequest, "invalid bank account: "+err.Error())
				return
			}
			acct.AFM = strings.TrimSpace(acct.AFM)
			if acct.AFM == "" {
				httpapi.WriteErr(w, http.StatusBadRequest, "afm is required")
				return
			}
			out, err := bk.upsertAccount(r.Context(), acct)
			if err != nil {
				status := http.StatusBadGateway
				var apiErr *regclient.APIError
				if errors.As(err, &apiErr) {
					// A rejection by core banking is the caller's problem, not a
					// gateway failure — pass its status through so the portal can
					// show the real reason.
					status = apiErr.Status
				}
				httpapi.WriteErr(w, status, "provision failed: "+err.Error())
				return
			}
			s.Log.Info("core banking provisioned ΑΦΜ %s (%s)", acct.AFM, acct.BankName)
			httpapi.WriteJSON(w, http.StatusOK, out)
		})
	}
}
