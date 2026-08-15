// Command bank-core is the paying bank's Core Banking system.
//
// It is an EXTERNAL system: it owns the accounts of the farmers it pays, it
// executes transfers, and it does not know that a blockchain consortium exists.
// The Bank's connector (backends/bank) consults it over the org's private
// network before endorsing a payment result on-chain — exactly as a real bank's
// integration layer would call the core banking system it does not own.
//
// The module boundary makes that structural rather than aspirational: this
// binary lives in the opekepe/external module, which does not require
// fabric-gateway at all, so an import of the Fabric SDK here does not compile.
//
// Network posture: reachable only on <org>-net (never fabric-public), published
// on loopback alone in production, and every route but the two probes requires
// the service token both containers read from the same rendered env file.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"opekepe/external/bank-core/store"
	"opekepe/external/internal/httpsrv"
	"opekepe/external/internal/idem"
	"opekepe/external/internal/logx"
	"opekepe/external/internal/pg"
)

func main() {
	// `<binary> --healthcheck` probes this process's own /v1/ready and exits.
	httpsrv.HealthcheckMain()

	log := logx.New("bank-core")
	log.Banner("Τράπεζα — Core Banking System",
		"external registry · accounts + transfers · no blockchain awareness")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := pg.Open(ctx, log)
	if err != nil {
		log.Error("cannot open core banking database: %v", err)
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

	srv, err := httpsrv.New("bank-core", log, st.Ready)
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

	// GET /v1/accounts/{afm} — the beneficiary's account. 404 when the ΑΦΜ is not
	// a customer, which the connector translates into ACCOUNT_NOT_FOUND. That
	// distinction (answered-and-absent vs could-not-ask) is the whole reason this
	// boundary exists.
	//
	// POST /v1/accounts — provision or update an account (bank staff).
	mux.HandleFunc("/v1/accounts", guard.Wrap("POST /v1/accounts", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodPost) {
			return
		}
		var acct store.BankAccount
		if err := httpsrv.DecodeBody(r, &acct); err != nil {
			httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		acct.AFM = strings.TrimSpace(acct.AFM)
		if acct.AFM == "" {
			httpsrv.WriteErr(w, http.StatusBadRequest, "afm is required")
			return
		}
		// A provisioned account defaults to a successful first attempt unless the
		// caller explicitly describes a failure scenario (an error code, or a
		// retry-only success). Preserved verbatim from bank/admin.go.
		if acct.ErrorCode == "" && !acct.RetrySuccess {
			acct.Success = true
		}
		if err := st.UpsertBankAccount(r.Context(), acct, "provisioned"); err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "provision failed: "+err.Error())
			return
		}
		log.Info("account provisioned ΑΦΜ %s (%s) rid=%s", acct.AFM, acct.BankName, httpsrv.RequestID(r.Context()))
		httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
			"result": "provisioned", "afm": acct.AFM, "record": acct,
		})
	}))

	mux.HandleFunc("/v1/accounts/", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodGet) {
			return
		}
		afm := strings.TrimPrefix(r.URL.Path, "/v1/accounts/")
		if afm == "" || strings.Contains(afm, "/") {
			httpsrv.WriteErr(w, http.StatusBadRequest, "expected /v1/accounts/{afm}")
			return
		}
		acct, found, err := st.GetBankAccount(r.Context(), afm)
		if err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "core banking query failed: "+err.Error())
			return
		}
		if !found {
			httpsrv.WriteErr(w, http.StatusNotFound, "ΑΦΜ is not a customer of this bank")
			return
		}
		// ibanValid is computed here, not by the caller: whether an IBAN is
		// acceptable is the bank's rule, not the consortium's.
		httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
			"account":   acct,
			"ibanValid": store.ValidateIBAN(acct.IBAN),
		})
	})

	// POST /v1/payments — execute a transfer.
	//
	// This is the one call in the whole system that moves money, so it is the one
	// call that must never be retried blind. The connector sends
	// Idempotency-Key: pay:{applicationID}:{attempt}; a repeat of the same key
	// replays the stored response instead of transferring twice.
	mux.HandleFunc("/v1/payments", guard.Wrap("POST /v1/payments", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodPost) {
			return
		}
		var req struct {
			AFM     string  `json:"afm"`
			Amount  float64 `json:"amount"`
			Attempt int     `json:"attempt"`
		}
		if err := httpsrv.DecodeBody(r, &req); err != nil {
			httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.TrimSpace(req.AFM) == "" {
			httpsrv.WriteErr(w, http.StatusBadRequest, "afm is required")
			return
		}
		if req.Attempt < 1 {
			req.Attempt = 1
		}
		res, err := st.ExecutePayment(r.Context(), req.AFM, req.Amount, req.Attempt)
		if err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "core banking execution failed: "+err.Error())
			return
		}
		// A declined transfer is a 200 with success=false, not an HTTP error: the
		// bank answered, and "this payment cannot be made" is the answer. Only an
		// inability to answer is a 5xx.
		log.Step("transfer ΑΦΜ %s €%.2f attempt #%d → %s rid=%s",
			req.AFM, req.Amount, req.Attempt, outcome(res), httpsrv.RequestID(r.Context()))
		httpsrv.WriteJSON(w, http.StatusOK, res)
	}))
}

func outcome(r store.PaymentResult) string {
	if r.Success {
		return "EXECUTED ref=" + r.BankReference
	}
	if r.ErrorCode == "" {
		return "DECLINED"
	}
	return "DECLINED " + r.ErrorCode
}
