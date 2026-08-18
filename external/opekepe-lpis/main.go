// Command opekepe-lpis is ΟΠΕΚΕΠΕ's own back-office: the national ΛΠΙΣ and the
// farmer-registration workbench.
//
// The ΛΠΙΣ is an EU-mandated land register every member state keeps regardless of
// any ledger, and it is the authority the Region's independent measurements are
// cross-checked against. The registration register is the agency's case file for
// farmers who have applied but are not yet enrolled.
//
// ΟΠΕΚΕΠΕ's ORCHESTRATION stays in the connector — campaign scheduling, the farmer
// self-custody gateway, CA enrolment, the two-phase escalation with the Ministry,
// and the email carrying a farmer's enrolment secret. Including OPEKEPE here was
// the one scope decision that differed from the original plan (docs/26 excluded
// it), and it is what makes the invariant absolute rather than "every connector
// except one": no connector in the system holds a database credential.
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
	"opekepe/external/opekepe-lpis/regapproval"
	"opekepe/external/opekepe-lpis/store"
)

func main() {
	// `<binary> --healthcheck` probes this process's own /v1/ready and exits.
	httpsrv.HealthcheckMain()

	log := logx.New("opekepe-lpis")
	log.Banner("ΟΠΕΚΕΠΕ — ΛΠΙΣ + Μητρώο Εγγραφών",
		"external registry · national land register + registration workbench")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := pg.Open(ctx, log)
	if err != nil {
		log.Error("cannot open ΛΠΙΣ database: %v", err)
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

	srv, err := httpsrv.New("opekepe-lpis", log, st.Ready)
	if err != nil {
		log.Error("%v", err)
		os.Exit(1)
	}
	lpisRoutes(srv, st, guard, log)
	registrationRoutes(srv, st, guard, log)

	if err := srv.Serve(ctx); err != nil {
		log.Error("registry stopped: %v", err)
		os.Exit(1)
	}
}

func lpisRoutes(srv *httpsrv.Server, st *store.Store, guard *idem.Guard, log *logx.Logger) {
	mux := srv.Mux()

	// POST /v1/lpis — provision or update a farmer's national ΛΠΙΣ figures.
	mux.HandleFunc("/v1/lpis", guard.Wrap("POST /v1/lpis", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodPost) {
			return
		}
		var rec store.LPISRecord
		if err := httpsrv.DecodeBody(r, &rec); err != nil {
			httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rec.AFM = strings.TrimSpace(rec.AFM)
		if rec.AFM == "" {
			httpsrv.WriteErr(w, http.StatusBadRequest, "afm is required")
			return
		}
		if err := st.ProvisionLPIS(r.Context(), rec, "provisioned"); err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "provision failed: "+err.Error())
			return
		}
		log.Info("ΛΠΙΣ provisioned ΑΦΜ %s (%.2f ha) rid=%s", rec.AFM, rec.OfficialHa, httpsrv.RequestID(r.Context()))
		httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
			"result": "provisioned", "afm": rec.AFM, "record": rec,
		})
	}))

	// GET /v1/lpis/{afm}?view=entitlement|subsidy — the national cross-check.
	mux.HandleFunc("/v1/lpis/", func(w http.ResponseWriter, r *http.Request) {
		if !httpsrv.Method(w, r, http.MethodGet) {
			return
		}
		afm := strings.TrimPrefix(r.URL.Path, "/v1/lpis/")
		if afm == "" || strings.Contains(afm, "/") {
			httpsrv.WriteErr(w, http.StatusBadRequest, "expected /v1/lpis/{afm}?view=entitlement|subsidy")
			return
		}
		var (
			res store.LPISResult
			err error
		)
		switch r.URL.Query().Get("view") {
		case "entitlement", "":
			res, err = st.CrossCheckEntitlement(r.Context(), afm)
		case "subsidy":
			res, err = st.CrossCheckSubsidy(r.Context(), afm)
		default:
			httpsrv.WriteErr(w, http.StatusBadRequest, "view must be entitlement or subsidy")
			return
		}
		if err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "ΛΠΙΣ query failed: "+err.Error())
			return
		}
		if !res.Found {
			httpsrv.WriteErr(w, http.StatusNotFound, "ΑΦΜ has no holding in the national ΛΠΙΣ")
			return
		}
		httpsrv.WriteJSON(w, http.StatusOK, res)
	})
}

func registrationRoutes(srv *httpsrv.Server, st *store.Store, guard *idem.Guard, log *logx.Logger) {
	mux := srv.Mux()

	// POST /v1/registrations       — a citizen applies.
	// GET  /v1/registrations?status= — the case officer's queue.
	mux.HandleFunc("/v1/registrations", guard.Wrap("POST /v1/registrations", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list, err := st.ListRegistrationsByStatus(r.Context(), r.URL.Query().Get("status"))
			if err != nil {
				httpsrv.WriteErr(w, http.StatusServiceUnavailable, "registry read failed: "+err.Error())
				return
			}
			httpsrv.WriteJSON(w, http.StatusOK, list)
		case http.MethodPost:
			var in store.CreateRegistrationInput
			if err := httpsrv.DecodeBody(r, &in); err != nil {
				httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
				return
			}
			rec, err := st.CreateRegistration(r.Context(), in)
			if err != nil {
				httpsrv.WriteErr(w, http.StatusConflict, err.Error())
				return
			}
			log.Info("registration created %s ΑΦΜ %s rid=%s", rec.ID, rec.AFM, httpsrv.RequestID(r.Context()))
			httpsrv.WriteJSON(w, http.StatusOK, rec)
		default:
			httpsrv.WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}))

	approve := guard.Wrap("POST /v1/registrations/approve", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/registrations/"), "/approve")
		var req struct {
			ApprovedBy string `json:"approvedBy"`
			SecretHash string `json:"secretHash"`
		}
		if err := httpsrv.DecodeBody(r, &req); err != nil {
			httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		// The guard is enforced HERE, not only in the caller. A second approval
		// silently resets a farmer's already-emailed CA enrolment secret, because
		// FarmerCARegister falls back to "identity modify" on an ΑΦΜ that is
		// already registered instead of failing. Putting the rule beside the record
		// means there is no path to the data that can skip it.
		rec, err := st.GetRegistrationByID(r.Context(), id)
		if err != nil {
			httpsrv.WriteErr(w, http.StatusNotFound, "registration not found")
			return
		}
		if err := regapproval.CheckApprovable(rec.Status); err != nil {
			httpsrv.WriteErr(w, http.StatusConflict, err.Error()+" (status "+rec.Status+")")
			return
		}
		if err := st.ApproveRegistration(r.Context(), id, req.ApprovedBy, req.SecretHash); err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "approve failed: "+err.Error())
			return
		}
		log.Step("registration %s approved by %s rid=%s", id, req.ApprovedBy, httpsrv.RequestID(r.Context()))
		httpsrv.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": store.RegApproved})
	})

	mux.HandleFunc("/v1/registrations/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/v1/registrations/")

		switch {
		// GET /v1/registrations/by-afm/{afm}
		case strings.HasPrefix(rest, "by-afm/") && r.Method == http.MethodGet:
			afm := strings.TrimPrefix(rest, "by-afm/")
			rec, err := st.GetRegistrationByAFM(r.Context(), afm)
			if err != nil || rec == nil {
				httpsrv.WriteErr(w, http.StatusNotFound, "no registration for this ΑΦΜ")
				return
			}
			httpsrv.WriteJSON(w, http.StatusOK, rec)

		// POST /v1/registrations/by-afm/{afm}/enrolled
		case strings.HasPrefix(rest, "by-afm/") && strings.HasSuffix(rest, "/enrolled") && r.Method == http.MethodPost:
			afm := strings.TrimSuffix(strings.TrimPrefix(rest, "by-afm/"), "/enrolled")
			if err := st.MarkEnrolled(r.Context(), afm); err != nil {
				httpsrv.WriteErr(w, http.StatusServiceUnavailable, "mark enrolled failed: "+err.Error())
				return
			}
			httpsrv.WriteJSON(w, http.StatusOK, map[string]any{"afm": afm, "status": store.RegEnrolled})

		// POST /v1/registrations/by-afm/{afm}/reopen-enrollment — ανάκτηση wallet.
		//
		// Επαναφέρει σε `approved` ένα ΑΦΜ που είναι ήδη `enrolled`, δηλαδή ξανανοίγει
		// το ΜΟΝΑΔΙΚΟ παράθυρο μέσα από το οποίο εκδίδεται πιστοποιητικό. Ο κανόνας
		// επιβάλλεται ΕΔΩ, δίπλα στην εγγραφή, όχι μόνο στον καλούντα: το enroll του
		// connector ρωτά αυτή τη γραμμή πριν μιλήσει στην Αρχή Πιστοποίησης, οπότε αν
		// ο κανόνας ζούσε μόνο εκεί, οποιοσδήποτε άλλος γράφει στο μητρώο θα τον
		// προσπερνούσε. Δες store.ReopenEnrollment για το γιατί ο κωδικός email δεν
		// είναι από μόνος του μιας χρήσης.
		case strings.HasPrefix(rest, "by-afm/") && strings.HasSuffix(rest, "/reopen-enrollment") && r.Method == http.MethodPost:
			afm := strings.TrimSuffix(strings.TrimPrefix(rest, "by-afm/"), "/reopen-enrollment")
			if err := st.ReopenEnrollment(r.Context(), afm); err != nil {
				httpsrv.WriteErr(w, http.StatusConflict, "reopen enrollment failed: "+err.Error())
				return
			}
			log.Step("enrollment window reopened for ΑΦΜ %s (wallet recovery) rid=%s", afm, httpsrv.RequestID(r.Context()))
			httpsrv.WriteJSON(w, http.StatusOK, map[string]any{"afm": afm, "status": store.RegApproved})

		case strings.HasSuffix(rest, "/approve") && r.Method == http.MethodPost:
			approve(w, r)

		// POST /v1/registrations/{id}/reject
		case strings.HasSuffix(rest, "/reject") && r.Method == http.MethodPost:
			id := strings.TrimSuffix(rest, "/reject")
			var req struct {
				Reason     string `json:"reason"`
				RejectedBy string `json:"rejectedBy"`
			}
			if err := httpsrv.DecodeBody(r, &req); err != nil {
				httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := st.RejectRegistration(r.Context(), id, req.Reason, req.RejectedBy); err != nil {
				httpsrv.WriteErr(w, http.StatusServiceUnavailable, "reject failed: "+err.Error())
				return
			}
			log.Step("registration %s rejected by %s rid=%s", id, req.RejectedBy, httpsrv.RequestID(r.Context()))
			httpsrv.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": store.RegRejected})

		// PATCH /v1/registrations/{id}/diploma — the young-farmer diploma CID.
		// Only the IPFS content id crosses this boundary: the PDF itself is
		// validated and pinned by the connector and never reaches the registry.
		case strings.HasSuffix(rest, "/diploma") && r.Method == http.MethodPatch:
			id := strings.TrimSuffix(rest, "/diploma")
			var req struct {
				CID string `json:"cid"`
			}
			if err := httpsrv.DecodeBody(r, &req); err != nil {
				httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := st.SetRegistrationDiplomaCID(r.Context(), id, req.CID); err != nil {
				httpsrv.WriteErr(w, http.StatusServiceUnavailable, "diploma update failed: "+err.Error())
				return
			}
			httpsrv.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "diplomaCid": req.CID})

		// GET /v1/registrations/{id}
		case r.Method == http.MethodGet && !strings.Contains(rest, "/"):
			rec, err := st.GetRegistrationByID(r.Context(), rest)
			if err != nil || rec == nil {
				httpsrv.WriteErr(w, http.StatusNotFound, "registration not found")
				return
			}
			httpsrv.WriteJSON(w, http.StatusOK, rec)

		default:
			httpsrv.WriteErr(w, http.StatusNotFound, "no such registration route")
		}
	})
}
