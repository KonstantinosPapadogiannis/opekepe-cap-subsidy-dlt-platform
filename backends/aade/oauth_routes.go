package main

import (
	"net/http"
	"strings"

	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/oauth"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

// oauthRoutes mounts the Taxisnet-mock citizen identity provider (OAuth2 + PKCE)
// plus the internal tax-screen lookup. Authentication is delegated to a pluggable
// taxisnetProvider selected by TAXISNET_MODE (local bcrypt store by default,
// GSIS delegation scaffold otherwise).
func oauthRoutes(s *svc.Service, st *store.Store, debtLimit debtLimiter) func(*http.ServeMux) {
	provider := newTaxisnetProvider(s, st)

	srv := oauth.NewServer(func(afm, password string) (*oauth.UserInfo, error) {
		return provider.authenticate(afm, password)
	})
	srv.Activate = func(afm, fullName, email, password string) error {
		return provider.activate(afm, fullName, email, password)
	}

	return func(mux *http.ServeMux) {
		srv.Mount(mux)
		mux.HandleFunc("/api/internal/tax-screen", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
				return
			}
			afm := strings.TrimSpace(r.URL.Query().Get("afm"))
			if afm == "" {
				httpapi.WriteErr(w, http.StatusBadRequest, "afm required")
				return
			}
			if st == nil {
				httpapi.WriteJSON(w, http.StatusOK, map[string]any{
					"compliant": true, "category": "PROFESSIONAL", "rejectionCode": "",
				})
				return
			}
			// ΛΠ-08 — ίδιο κατώφλι οφειλών με την αυτόματη διασταύρωση, ώστε το ίδιο ΑΦΜ
			// να μην κρίνεται συμμορφούμενο εδώ και μη συμμορφούμενο εκεί.
			res, err := st.ScreenTax(r.Context(), afm, debtLimit())
			if err != nil || !res.Found {
				httpapi.WriteErr(w, http.StatusNotFound, "ΑΦΜ not in tax registry")
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"compliant":     res.Status == "APPROVED",
				"category":      res.ConfirmedCategory,
				"rejectionCode": res.RejectionCode,
			})
		})
	}
}
