// Command aade-taxis is the ΑΑΔΕ's own systems: the tax registry and the
// Taxisnet identity provider citizens log into.
//
// It is an EXTERNAL system, and the clearest case for the whole architecture: the
// ΑΑΔΕ has kept a tax register for decades and would keep it if every blockchain
// on earth were switched off. The consortium consumes its answers; it does not
// own them. This binary lives in the opekepe/external module, which does not
// require fabric-gateway at all, so it cannot import the Fabric SDK by accident.
//
// # Why the OAuth server lives here and not in the connector
//
// The Taxisnet IdP authenticates citizens against taxisnet_accounts. Its entire
// state is in this database, so moving it here removes the last reason for the
// connector to hold a database credential. The connector proxies /oauth/* to this
// service verbatim, which keeps the citizen-facing origin and the redirect
// allowlist byte-identical — the farmer portal cannot tell the difference.
//
// # What deliberately did NOT move
//
// The debt threshold. It is a value from the ACTIVE CAP POLICY, which lives on
// the ledger, and the connector reads it from the policy chaincode and passes it
// in as a query parameter. The tax registry is told the threshold to apply; it is
// never told where the threshold came from. That is the dependency direction of
// the whole system in a single parameter.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"opekepe/external/aade-taxis/oauth"
	"opekepe/external/aade-taxis/store"
	"opekepe/external/internal/httpsrv"
	"opekepe/external/internal/idem"
	"opekepe/external/internal/logx"
	"opekepe/external/internal/pg"
)

func main() {
	// `<binary> --healthcheck` probes this process's own /v1/ready and exits.
	httpsrv.HealthcheckMain()

	log := logx.New("aade-taxis")
	log.Banner("ΑΑΔΕ — Φορολογικό Μητρώο + Taxisnet",
		"external registry · tax screening + citizen IdP · no blockchain awareness")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := pg.Open(ctx, log)
	if err != nil {
		log.Error("cannot open tax registry database: %v", err)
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

	srv, err := httpsrv.New("aade-taxis", log, st.Ready)
	if err != nil {
		log.Error("%v", err)
		os.Exit(1)
	}
	routes(srv, st, guard, log)
	mountTaxisnetIdP(srv, st, log)

	if err := srv.Serve(ctx); err != nil {
		log.Error("registry stopped: %v", err)
		os.Exit(1)
	}
}

// mountTaxisnetIdP wires the citizen identity provider. Its routes are under
// /oauth/*, which httpsrv leaves outside the service-token gate — they are
// reached by a citizen's browser through the connector's verbatim proxy, not by
// the connector itself, so a bearer token the browser does not have would break
// every login.
func mountTaxisnetIdP(srv *httpsrv.Server, st *store.Store, log *logx.Logger) {
	provider := newTaxisnetProvider(log, st)
	idp := oauth.NewServer(func(afm, password string) (*oauth.UserInfo, error) {
		return provider.authenticate(afm, password)
	})
	idp.Activate = func(afm, fullName, email, password string) error {
		return provider.activate(afm, fullName, email, password)
	}
	idp.Mount(srv.Mux())
	log.Info("Taxisnet IdP mounted on /oauth/* (proxied verbatim by the connector)")
}

func routes(srv *httpsrv.Server, st *store.Store, guard *idem.Guard, log *logx.Logger) {
	mux := srv.Mux()

	// GET /v1/tax/screen?afm=…&maxDebtEuros=…
	//
	// maxDebtEuros is the ACTIVE CAP POLICY's debt threshold, read from the policy
	// chaincode by the connector and handed in here. Absent or 0 means "apply no
	// threshold" — the registry then judges solely on its own taxCompliant flag,
	// which is exactly how it behaved before any policy threshold existed. A
	// failed policy read therefore degrades to the historical behaviour instead of
	// inventing a threshold of its own.
	mux.HandleFunc("/v1/tax/screen", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodGet) {
			return
		}
		afm := strings.TrimSpace(r.URL.Query().Get("afm"))
		if afm == "" {
			httpsrv.WriteErr(w, http.StatusBadRequest, "afm is required")
			return
		}
		maxDebt := 0.0
		if v := r.URL.Query().Get("maxDebtEuros"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				maxDebt = f
			}
		}
		res, err := st.ScreenTax(r.Context(), afm, maxDebt)
		if err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "tax registry query failed: "+err.Error())
			return
		}
		if !res.Found {
			// 404 is a FACT: this ΑΦΜ is not in the tax register. The connector
			// endorses the corresponding rejection. It must never be confused with
			// "the ΑΑΔΕ could not be reached", which is a 5xx and endorses nothing.
			httpsrv.WriteErr(w, http.StatusNotFound, "ΑΦΜ is not in the tax registry")
			return
		}
		httpsrv.WriteJSON(w, http.StatusOK, res)
	})

	// POST /v1/tax/records — provision or update a taxpayer (ΑΑΔΕ staff).
	mux.HandleFunc("/v1/tax/records", guard.Wrap("POST /v1/tax/records", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodPost) {
			return
		}
		var rec store.TaxRecord
		if err := httpsrv.DecodeBody(r, &rec); err != nil {
			httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rec.AFM = strings.TrimSpace(rec.AFM)
		if rec.AFM == "" {
			httpsrv.WriteErr(w, http.StatusBadRequest, "afm is required")
			return
		}
		if err := st.UpsertTax(r.Context(), rec, "provisioned"); err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "provision failed: "+err.Error())
			return
		}
		log.Info("tax record provisioned ΑΦΜ %s (%s) rid=%s", rec.AFM, rec.ConfirmedCategory, httpsrv.RequestID(r.Context()))
		httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
			"result": "provisioned", "afm": rec.AFM, "record": rec,
		})
	}))

	// POST /v1/taxisnet/accounts — provision a citizen's Taxisnet account.
	mux.HandleFunc("/v1/taxisnet/accounts", guard.Wrap("POST /v1/taxisnet/accounts", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodPost) {
			return
		}
		var req struct {
			AFM      string `json:"afm"`
			FullName string `json:"fullName"`
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := httpsrv.DecodeBody(r, &req); err != nil {
			httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		req.AFM = strings.TrimSpace(req.AFM)
		if req.AFM == "" {
			httpsrv.WriteErr(w, http.StatusBadRequest, "afm is required")
			return
		}
		if err := st.ProvisionTaxisnetAccount(r.Context(), req.AFM, req.FullName, req.Email, req.Password, "provisioned"); err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "provision failed: "+err.Error())
			return
		}
		log.Info("taxisnet account provisioned ΑΦΜ %s rid=%s", req.AFM, httpsrv.RequestID(r.Context()))
		// The password is never echoed back, not even to an authenticated caller
		// on a private network.
		httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
			"result": "provisioned", "afm": req.AFM, "fullName": req.FullName, "email": req.Email,
		})
	}))
}
