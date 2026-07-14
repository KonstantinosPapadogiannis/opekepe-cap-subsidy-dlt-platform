package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"

	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/oauth"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

func oauthRoutes(s *svc.Service, st *store.Store) func(*http.ServeMux) {
	demoPass := os.Getenv("TAXISNET_DEMO_PASSWORD")
	if demoPass == "" {
		demoPass = "taxisnet2026"
	}
	auth := func(afm, password string) (*oauth.UserInfo, error) {
		afm = strings.TrimSpace(afm)
		if afm == "" || password != demoPass {
			return nil, fmt.Errorf("λάθος ΑΦΜ ή κωδικός Taxisnet")
		}
		if st != nil {
			res, err := st.ScreenTax(context.Background(), afm)
			if err != nil || !res.Found {
				return nil, fmt.Errorf("ο ΑΦΜ δεν βρέθηκε στο μητρώο της ΑΑΔΕ")
			}
		}
		return &oauth.UserInfo{
			Sub:   "taxisnet:" + afm,
			AFM:   afm,
			Name:  "Πολίτης " + afm,
			Email: afm + "@citizen.gov.gr",
		}, nil
	}
	srv := oauth.NewServer(auth)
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
			res, err := st.ScreenTax(r.Context(), afm)
			if err != nil || !res.Found {
				httpapi.WriteErr(w, http.StatusNotFound, "ΑΦΜ not in tax registry")
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"compliant":     res.TaxCompliant,
				"category":      res.ConfirmedCategory,
				"rejectionCode": res.RejectionCode,
			})
		})
	}
}
