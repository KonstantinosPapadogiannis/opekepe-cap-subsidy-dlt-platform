// Command ministry-reserve is the Ministry's National Reserve service.
//
// It is an EXTERNAL system: it holds the State's budget of allocatable payment
// entitlements for a ΚΑΠ period and the policy figures attached to it. The
// Ministry's connector (backends/ministry) asks it whether an allocation fits
// before endorsing one on-chain, and tells it what was actually allocated.
//
// The two-phase escalation flow — RecordMinistryDecision, then OPEKEPE's
// FinalizeApprovalDecision — is NOT here. That is orchestration between two
// organisations on a shared ledger, not a fact about the reserve, so it stays in
// the connector.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"opekepe/external/internal/httpsrv"
	"opekepe/external/internal/idem"
	"opekepe/external/internal/logx"
	"opekepe/external/internal/pg"
	"opekepe/external/ministry-reserve/store"
)

// defaultKAPPeriod matches the connector's config.DefaultKAPPeriod. It is a
// fallback only: every route takes the period in its path, so the two cannot
// drift into disagreeing about which period a request meant.
const defaultKAPPeriod = "2023-2027"

func main() {
	// `<binary> --healthcheck` probes this process's own /v1/ready and exits.
	httpsrv.HealthcheckMain()

	log := logx.New("ministry-res")
	log.Banner("Υπουργείο — Εθνικό Απόθεμα Δικαιωμάτων",
		"external registry · allocatable entitlements · no blockchain awareness")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := pg.Open(ctx, log)
	if err != nil {
		log.Error("cannot open national reserve database: %v", err)
		os.Exit(1)
	}
	defer db.Close()

	st := store.New(db)
	if err := st.Migrate(ctx); err != nil {
		log.Error("schema migration failed: %v", err)
		os.Exit(1)
	}

	// Open the reserve for the current period if it has never been opened. Never
	// resets a consumed counter — a restart must not hand the State a fresh budget
	// it has already spent.
	period := os.Getenv("RESERVE_KAP_PERIOD")
	if period == "" {
		period = defaultKAPPeriod
	}
	params := store.ParamsFromEnv()
	if created, err := st.Initialise(ctx, period, params); err != nil {
		log.Error("could not initialise the reserve for %s: %v", period, err)
		os.Exit(1)
	} else if created {
		log.Info("reserve opened for %s: capacity %d @ €%.0f, young-farmer bonus %.0f%%",
			period, params.Capacity, params.EntitlementValue, params.BonusRate*100)
	}

	guard, err := idem.New(ctx, db)
	if err != nil {
		log.Error("idempotency log unavailable: %v", err)
		os.Exit(1)
	}

	srv, err := httpsrv.New("ministry-reserve", log, st.Ready)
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

// periodOf extracts {period} from /v1/reserve/{period}[/suffix].
func periodOf(path string) (period, suffix string) {
	rest := strings.TrimPrefix(path, "/v1/reserve/")
	if i := strings.Index(rest, "/"); i >= 0 {
		return rest[:i], rest[i+1:]
	}
	return rest, ""
}

func routes(srv *httpsrv.Server, st *store.Store, guard *idem.Guard, log *logx.Logger) {
	mux := srv.Mux()

	commit := guard.Wrap("POST /v1/reserve/commit", func(w http.ResponseWriter, r *http.Request) {
		period, _ := periodOf(r.URL.Path)
		var req struct {
			Count int `json:"count"`
		}
		if err := httpsrv.DecodeBody(r, &req); err != nil {
			httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Count <= 0 {
			httpsrv.WriteErr(w, http.StatusBadRequest, "count must be positive")
			return
		}
		if err := st.ReserveCommit(r.Context(), period, req.Count); err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "commit failed: "+err.Error())
			return
		}
		capacity, consumed, remaining, err := st.ReserveSnapshot(r.Context(), period)
		if err != nil {
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		log.Step("committed %d entitlements for %s · remaining %d rid=%s",
			req.Count, period, remaining, httpsrv.RequestID(r.Context()))
		httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
			"kapPeriod": period, "committed": req.Count,
			"capacity": capacity, "consumed": consumed, "remaining": remaining,
		})
	})

	mux.HandleFunc("/v1/reserve/", func(w http.ResponseWriter, r *http.Request) {
		period, suffix := periodOf(r.URL.Path)
		if period == "" {
			httpsrv.WriteErr(w, http.StatusBadRequest, "expected /v1/reserve/{kapPeriod}")
			return
		}

		switch {
		// POST /v1/reserve/{period}/commit — draw entitlements from the reserve.
		// Requires Idempotency-Key: res:{requestID}. This is the write that must
		// never be applied twice.
		case suffix == "commit" && r.Method == http.MethodPost:
			commit(w, r)

		// GET /v1/reserve/{period}/availability?count=N — can the reserve cover N?
		case suffix == "availability" && r.Method == http.MethodGet:
			n, err := strconv.Atoi(r.URL.Query().Get("count"))
			if err != nil || n < 0 {
				httpsrv.WriteErr(w, http.StatusBadRequest, "count must be a non-negative integer")
				return
			}
			ok, remaining, err := st.ReserveCheckAvailability(r.Context(), period, n)
			if err != nil {
				httpsrv.WriteErr(w, http.StatusNotFound, err.Error())
				return
			}
			httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
				"kapPeriod": period, "requested": n, "available": ok, "remaining": remaining,
			})

		// GET /v1/reserve/{period} — the full picture in one call, so the connector
		// does not need two round-trips to render the portal's reserve panel.
		case suffix == "" && r.Method == http.MethodGet:
			capacity, consumed, remaining, err := st.ReserveSnapshot(r.Context(), period)
			if err != nil {
				httpsrv.WriteErr(w, http.StatusNotFound, err.Error())
				return
			}
			value, _ := st.ReserveEntitlementValue(r.Context(), period)
			bonus, _ := st.BonusRate(r.Context(), period)
			httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
				"kapPeriod": period, "capacity": capacity, "consumed": consumed,
				"remaining": remaining, "entitlementValue": value, "bonusRate": bonus,
			})

		// PUT /v1/reserve/{period} — set the reserve's parameters (Ministry staff).
		//
		// POST is accepted as an alias for the same idempotent replace. The seed
		// generator posts to every registry uniformly, and making it special-case
		// one verb for one authority would buy nothing: this operation replaces the
		// period's parameters wholesale either way, so it is idempotent by nature.
		case suffix == "" && (r.Method == http.MethodPut || r.Method == http.MethodPost):
			var cfg store.ReserveConfig
			if err := httpsrv.DecodeBody(r, &cfg); err != nil {
				httpsrv.WriteErr(w, http.StatusBadRequest, err.Error())
				return
			}
			cfg.KAPPeriod = period
			if err := st.ConfigureReserve(r.Context(), cfg); err != nil {
				httpsrv.WriteErr(w, http.StatusServiceUnavailable, "configure failed: "+err.Error())
				return
			}
			capacity, consumed, remaining, err := st.ReserveSnapshot(r.Context(), period)
			if err != nil {
				httpsrv.WriteErr(w, http.StatusServiceUnavailable, err.Error())
				return
			}
			log.Info("reserve reconfigured for %s: capacity %d (consumed %d) rid=%s",
				period, capacity, consumed, httpsrv.RequestID(r.Context()))
			httpsrv.WriteJSON(w, http.StatusOK, map[string]any{
				"kapPeriod": period, "capacity": capacity,
				"consumed": consumed, "remaining": remaining,
			})

		default:
			httpsrv.WriteErr(w, http.StatusMethodNotAllowed, "method not allowed for this path")
		}
	})
}
