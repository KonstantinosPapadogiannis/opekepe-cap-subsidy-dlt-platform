// Command regional-cadastre is the Regional Authority's own land registry.
//
// It is an EXTERNAL system: it records who holds which parcels in this region,
// how large they are and what they are eligible for, and it would exist unchanged
// if the consortium were switched off. The Region's connector
// (backends/regional) queries it before endorsing a land verification on-chain.
//
// Two views of the same holding are served, because the two CAP processes ask
// different questions: ENTITLEMENT ("how much eligible land does this farmer
// hold?") and SUBSIDY ("how does the area they declared this year compare with
// what we measure?"). Which view to use is the caller's decision, so it is a
// query parameter — the cadastre does not know what an entitlement is.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"opekepe/external/internal/httpsrv"
	"opekepe/external/internal/idem"
	"opekepe/external/internal/logx"
	"opekepe/external/internal/pg"
	"opekepe/external/regional-cadastre/store"
)

func main() {
	// `<binary> --healthcheck` probes this process's own /v1/ready and exits.
	httpsrv.HealthcheckMain()

	log := logx.New("regional-cad")
	log.Banner("Περιφέρεια — Κτηματολόγιο (Regional Cadastre)",
		"external registry · parcels + measured area · no blockchain awareness")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := pg.Open(ctx, log)
	if err != nil {
		log.Error("cannot open cadastre database: %v", err)
		os.Exit(1)
	}
	defer db.Close()

	st := store.New(db)
	if err := st.Migrate(ctx); err != nil {
		log.Error("schema migration failed: %v", err)
		os.Exit(1)
	}

	guard, err := idem.New(ctx, db)
	if err != nil {
		log.Error("idempotency log unavailable: %v", err)
		os.Exit(1)
	}

	srv, err := httpsrv.New("regional-cadastre", log, st.Ready)
	if err != nil {
		log.Error("%v", err)
		os.Exit(1)
	}
	routes(srv, st, guard, log)

	if err := srv.Serve(ctx); err != nil {
		log.Error("registry stopped: %v", err)
		os.Exit(1)
	}
}

func routes(srv *httpsrv.Server, st *store.Store, guard *idem.Guard, log *logx.Logger) {
	mux := srv.Mux()

	// GET  /v1/land/parcels — the whole registry, for the portal's parcel table.
	// POST /v1/land/parcels — provision or replace one farmer's holding.
	mux.HandleFunc("/v1/land/parcels", guard.Wrap("POST /v1/land/parcels", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			parcels, err := st.ListRegistryParcels(r.Context())
			if err != nil {
				httpsrv.WriteErr(w, http.StatusServiceUnavailable, "registry read failed: "+err.Error())
				return
			}
			httpsrv.WriteJSON(w, http.StatusOK, parcels)
		case http.MethodPost:
			var rec store.LandRecord
			if err := httpsrv.DecodeBody(r, &rec); err != nil {
				httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
				return
			}
			rec.AFM = strings.TrimSpace(rec.AFM)
			if rec.AFM == "" {
				httpsrv.WriteErr(w, http.StatusBadRequest, "afm is required")
				return
			}
			if err := st.ProvisionLand(r.Context(), rec, "provisioned"); err != nil {
				httpsrv.WriteErr(w, http.StatusServiceUnavailable, "provision failed: "+err.Error())
				return
			}
			log.Info("holding provisioned ΑΦΜ %s (%.2f ha) rid=%s", rec.AFM, rec.EligibleHa, httpsrv.RequestID(r.Context()))
			httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
				"result": "provisioned", "afm": rec.AFM, "record": rec,
			})
		default:
			httpsrv.WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}))

	// GET /v1/land/{afm}?view=entitlement|subsidy
	//
	// 404 when the ΑΦΜ holds nothing on record here. The connector turns that into
	// PARCELS_NOT_IN_REGIONAL_REGISTRY and endorses the rejection — which is
	// correct, and is exactly what must NOT happen when the cadastre is merely
	// unreachable.
	mux.HandleFunc("/v1/land/", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodGet) {
			return
		}
		afm := strings.TrimPrefix(r.URL.Path, "/v1/land/")
		if afm == "" || strings.Contains(afm, "/") {
			httpsrv.WriteErr(w, http.StatusBadRequest, "expected /v1/land/{afm}?view=entitlement|subsidy")
			return
		}
		var (
			res store.RegionalResult
			err error
		)
		switch r.URL.Query().Get("view") {
		case "entitlement", "":
			res, err = st.QueryRegionalEntitlement(r.Context(), afm)
		case "subsidy":
			res, err = st.QueryRegionalSubsidy(r.Context(), afm)
		default:
			httpsrv.WriteErr(w, http.StatusBadRequest, "view must be entitlement or subsidy")
			return
		}
		if err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "cadastre query failed: "+err.Error())
			return
		}
		if !res.Found {
			httpsrv.WriteErr(w, http.StatusNotFound, "ΑΦΜ holds no parcels in this regional registry")
			return
		}
		httpsrv.WriteJSON(w, http.StatusOK, res)
	})
}
