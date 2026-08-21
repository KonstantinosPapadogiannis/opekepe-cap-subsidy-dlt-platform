// Package httpapi is the shared read-only REST surface that EVERY consortium
// backend exposes for its own portal. Each handler runs a Fabric *Evaluate*
// (query) through the backend's own Conn — i.e. against THAT org's own peer and
// MSP identity — so every portal reads the ledger "through its own org's eyes",
// including only the Private Data Collections that org is a member of.
//
// Writes and admin operations are NOT here: they stay org-specific (e.g. the
// OPEKEPE orchestrator's /api/admin/seed/* routes) and are added via the `extra`
// hook of Serve. The browser never talks to a peer directly — this HTTP layer is
// the bridge that holds the org's signing identity server-side and translates
// HTTP/JSON ⇄ signed Fabric gateway calls.
package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/logx"
	"opekepe/backends/internal/sse"
)

// allApplicationStatuses is the full set of subsidy_application states, used to
// aggregate a "list all applications" view from the per-status rich queries the
// chaincode exposes (there is no single GetAll query). These reference the
// canonical chain.App* constants on purpose: a status string that does not match
// the chaincode byte-for-byte silently drops every application in that state from
// the list (e.g. the old "PAYMENT_ORDER_ISSUED" hid all PAYMENT_ORDERED apps).
var allApplicationStatuses = []string{
	chain.AppSubmitted, chain.AppUnderValidation, chain.AppValidationComplete,
	chain.AppEligibilityAssessed, chain.AppApproved, chain.AppRejected,
	chain.AppPaymentOrdered, chain.AppPaymentComplete, chain.AppPaymentFailed,
	chain.AppCancelled,
}

// paymentStatuses are the states that carry a payment order/record.
var paymentStatuses = []string{
	chain.AppPaymentOrdered, chain.AppPaymentComplete, chain.AppPaymentFailed,
}

// ActionFunc performs a state-changing action for one application id and returns
// a JSON result payload (echoed back to the caller) or an error. The actual
// ledger write is signed by the org's own MSP inside the closure.
type ActionFunc func(id string) (map[string]any, error)

// ActionReasonFunc is an ActionFunc that also carries a caller-supplied reason
// (audit context for a rejection — the formal on-chain code is derived on-chain).
type ActionReasonFunc func(id, reason string) (map[string]any, error)

// PayeeFunc resolves a farmer's ΑΦΜ to the beneficiary details held in the
// executing bank's own customer registry. The IBAN and account holder are
// deliberately NOT public ledger state (see models.PaymentOrder), so only the
// Bank backend wires this — every other org's payment list stays without them.
type PayeeFunc func(afm string) (holder, iban string, ok bool)

// Ledger is everything this REST layer needs from the org's Fabric connection:
// three read-only operations, named. *fabric.Conn satisfies it as-is, so nothing
// in internal/fabric changed to introduce this.
//
// It exists so the HTTP layer depends on a CONTRACT rather than on the running
// backend. Server used to hold the whole *svc.Service and reach through it —
// `a.s.Conn.Evaluate(…)`, two levels down — which meant no read handler could be
// exercised without a live peer, and so none of them ever was. The write paths
// already had this shape (the On* hooks below); the reads did not. Anything that
// can answer these three calls now serves, including a fake (see ledger_test.go).
type Ledger interface {
	// Evaluate runs a read-only chaincode query against this org's own peer.
	Evaluate(cc, fn string, args ...string) ([]byte, error)
	// MSPID is this org's MSP — reported by the health/ready routes.
	MSPID() string
	// Ping reports whether the org's gateway peer is reachable.
	Ping(ctx context.Context) error
}

// Server serves the shared read-only routes for one org's backend, plus any
// write actions the org opts into via the On* setters. A nil hook means the
// corresponding route is simply absent on that backend (→ 404), so approvals
// live only on OPEKEPE and payment execution only on the Bank, even though the
// routing table is shared.
type Server struct {
	// led answers ledger reads. In every running backend it is s.Conn and never
	// nil; the tests pass nil to exercise the routing table and the write hooks,
	// which touch no ledger. Read handlers dereference it, exactly as they
	// dereferenced a.s.Conn before — only enrichPaymentOrder guards, because it
	// degrades to "amount unknown" rather than failing the whole list.
	led             Ledger
	events          *sse.Hub                        // live chaincode-event fan-out for GET /api/events
	log             *logx.Logger                    // this org's logger
	orgKey          string                          // org key ("aade", …) — picks the Keycloak realm
	approveApp      ActionFunc                      // POST /api/applications/{id}/approve   (OPEKEPE)
	rejectApp       ActionReasonFunc                // POST /api/applications/{id}/reject     (OPEKEPE)
	executePayment  ActionFunc                      // POST /api/payment-orders/{id}/execute  (Bank)
	reserveSnapshot func() (cap, consumed, rem int) // GET  /api/national-reserve source      (Ministry → its DB)
	// Entitlement-request verification (manual, staff-triggered) — mirrors the
	// automatic event-driven writes so a portal button records the same on-chain
	// verification a submitted request would trigger.
	verifyFarmerTax    ActionFunc       // POST /api/entitlement-requests/{id}/tax-verification/approve  (AADE)
	rejectFarmerTax    ActionReasonFunc // POST /api/entitlement-requests/{id}/tax-verification/reject   (AADE)
	recordRegionalLand ActionFunc       // POST /api/entitlement-requests/{id}/land-verification         (Regional)
	resolvePayee       PayeeFunc        // GET  /api/payment-orders beneficiary enrichment               (Bank)
	// registryReady reports whether this org's EXTERNAL registry can be consulted.
	// Every org wires it except euobserver, which owns no registry — it is an
	// auditor, it reads the ledger and holds no records of its own.
	registryReady func(context.Context) error
}

// New builds a read API from the four things it actually needs. Callers pass
// them off their *svc.Service (New(s.Conn, s.Events, s.Log, s.Key)); the four
// parameter types are mutually distinct, so a mis-ordered call does not compile.
func New(led Ledger, events *sse.Hub, log *logx.Logger, orgKey string) *Server {
	return &Server{led: led, events: events, log: log, orgKey: orgKey}
}

// OnApproveApplication mounts POST /api/applications/{id}/approve on this backend.
func (a *Server) OnApproveApplication(fn ActionFunc) { a.approveApp = fn }

// OnRejectApplication mounts POST /api/applications/{id}/reject on this backend.
func (a *Server) OnRejectApplication(fn ActionReasonFunc) { a.rejectApp = fn }

// OnExecutePayment mounts POST /api/payment-orders/{id}/execute on this backend.
func (a *Server) OnExecutePayment(fn ActionFunc) { a.executePayment = fn }

// OnNationalReserve sets the source for GET /api/national-reserve. The Ministry
// backend wires this to its reserve database; without it the handler falls back
// to the in-memory mock fixture (as it did before).
func (a *Server) OnNationalReserve(fn func() (cap, consumed, rem int)) { a.reserveSnapshot = fn }

// OnVerifyFarmerTax mounts POST /api/entitlement-requests/{id}/tax-verification/approve (AADE).
func (a *Server) OnVerifyFarmerTax(fn ActionFunc) { a.verifyFarmerTax = fn }

// OnRejectFarmerTax mounts POST /api/entitlement-requests/{id}/tax-verification/reject (AADE).
func (a *Server) OnRejectFarmerTax(fn ActionReasonFunc) { a.rejectFarmerTax = fn }

// OnRecordRegionalLand mounts POST /api/entitlement-requests/{id}/land-verification (Regional).
func (a *Server) OnRecordRegionalLand(fn ActionFunc) { a.recordRegionalLand = fn }

// OnRegistryReady tells /ready how to check this org's external registry.
// Wired by every connector that has one; euobserver leaves it nil.
func (a *Server) OnRegistryReady(fn func(context.Context) error) { a.registryReady = fn }

// OnResolvePayee lets the Bank backend name the beneficiary on GET /api/payment-orders
// from its own customer registry. Unset on every other org, whose payment lists then
// carry the amount but no IBAN.
func (a *Server) OnResolvePayee(fn PayeeFunc) { a.resolvePayee = fn }

// Register mounts the shared routes onto mux. Reads are always present; the
// write subtrees dispatch to the org's On* hook (or 404 when unset).
func (a *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("/health", a.health)
	mux.HandleFunc("/ready", a.ready)
	mux.HandleFunc("/ready/chain", a.readyChain)
	mux.HandleFunc("/api/farmers", a.listFarmers) // exact: list all
	mux.HandleFunc("/api/farmers/", a.getFarmer)  // subtree: {afm} · {afm}/applications
	mux.HandleFunc("/api/entitlements/", a.getEntitlements)
	mux.HandleFunc("/api/applications", a.queryApplications) // exact: list/query
	mux.HandleFunc("/api/applications/", a.getApplication)   // subtree: GET {id}/… · POST {id}/approve|reject
	mux.HandleFunc("/api/payment-orders", a.listPaymentOrders)
	mux.HandleFunc("/api/payment-orders/", a.paymentOrderAction) // subtree: POST {id}/execute
	mux.HandleFunc("/api/national-reserve", a.nationalReserve)
	mux.HandleFunc("/api/entitlement-requests", a.listEntitlementRequests)   // exact: list
	mux.HandleFunc("/api/entitlement-requests/", a.entitlementRequestAction) // subtree: POST {id}/tax-verification/approve|reject · {id}/land-verification
	// Derived-but-fully-real ledger views (see ledgerviews.go): the EU Observer's
	// blockchain transaction log, the cross-application declared-parcel list and
	// the Ministry's recorded co-endorsements.
	mux.HandleFunc("/api/transactions", a.listTransactions)
	mux.HandleFunc("/api/parcels", a.listParcels)
	mux.HandleFunc("/api/ministry-decisions", a.listMinistryDecisions)
	// Live push: a standing SSE stream of this org's own chaincode events (see
	// svc.Service.Events), so open dashboards can refresh without polling.
	mux.HandleFunc("/api/events", a.sseEvents)
}

// Serve mounts the shared read routes (plus any org-specific `extra` routes) and
// runs the HTTP server on API_PORT (default 8090) until ctx is cancelled.
func (a *Server) Serve(ctx context.Context, extra func(*http.ServeMux)) {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8090"
	}

	mux := http.NewServeMux()
	a.Register(mux)
	if extra != nil {
		extra(mux)
	}

	// OIDC: verify every request's Bearer token (except /health) against this
	// org's Keycloak realm before it reaches any handler.
	auth := newAuthz(a.orgKey, a.log)
	// Per-identity rate limit, AFTER auth so it keys on the verified username, not
	// a claimed one (docs/28 SECURITY FINDINGS #17 — see ratelimit.go). 10 req/s
	// sustained, burst 30: generous for a portal page firing several concurrent
	// list calls, punishing for a scripted loop against the same identity.
	limiter := newRateLimiter(10, 30)
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           logging(a.log, auth.wrap(limiter.wrap(mux))),
		ReadHeaderTimeout: 10 * time.Second,
	}
	// This is the server-lifecycle shutdown goroutine, not a request handler: there
	// is no request-scoped context in scope, and ctx is already cancelled (that's
	// what wakes it), so a fresh context.Background() is required to bound Shutdown.
	go func() { // #nosec G118 -- server-lifecycle goroutine, no request context exists here
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	a.log.Info("REST API listening on :%s (reads → own peer, MSP %s)", port, a.led.MSPID())
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		a.log.Error("REST API stopped: %v", err)
	}
}

// GET /health — LIVENESS. "This process is running." Unconditionally 200.
//
// It deliberately does NOT check the peer or the registry: a liveness probe that
// fails when a dependency is down asks the orchestrator to restart a process that
// has nothing wrong with it, which turns one outage into a crash loop.
func (a *Server) health(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"msp":     a.led.MSPID(),
		"channel": config.ChannelName,
	})
}

// GET /ready — READINESS. "This connector can do its job."
//
//	· its organisation's external registry answers, and
//	· its own peer is reachable.
//
// This is what compose's healthcheck uses, and therefore what a portal's
// depends_on waits for. Until this refactor there was no such endpoint at all:
// /health returned 200 while the peer was unreachable and the database was down,
// so "healthy" meant nothing and every ordering decision rested on a sleep.
func (a *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	out := map[string]any{"msp": a.led.MSPID(), "registry": "n/a", "peer": "ok"}

	if a.registryReady != nil {
		if err := a.registryReady(ctx); err != nil {
			out["status"] = "not ready"
			out["registry"] = err.Error()
			WriteJSON(w, http.StatusServiceUnavailable, out)
			return
		}
		out["registry"] = "ok"
	}
	if err := a.led.Ping(ctx); err != nil {
		out["status"] = "not ready"
		out["peer"] = err.Error()
		WriteJSON(w, http.StatusServiceUnavailable, out)
		return
	}
	out["status"] = "ready"
	WriteJSON(w, http.StatusOK, out)
}

// GET /ready/chain — /ready PLUS "the channel answers a query".
//
// Kept separate from /ready on purpose, and the reason is a real failure mode
// rather than tidiness. On a REBOOT of a perfectly healthy machine the connector
// races its own peer's ledger replay. If the compose healthcheck demanded chain
// readiness, the container would sit permanently unhealthy — and a failing
// healthcheck alone never restarts anything, so `restart: unless-stopped` would
// not help — while doctor.sh reported a red stack that was entirely fine.
//
// So: compose gates on /ready. The phase 5→6 bootstrap gate and the on-chain
// seeding gate on /ready/chain, because those genuinely need the ledger.
func (a *Server) readyChain(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if a.registryReady != nil {
		if err := a.registryReady(ctx); err != nil {
			WriteJSON(w, http.StatusServiceUnavailable,
				map[string]any{"status": "not ready", "registry": err.Error()})
			return
		}
	}
	// Ask a committed contract something. What matters is that the round trip
	// COMPLETES — peer reached, endorsement policy satisfied, chaincode invoked —
	// not what the answer is.
	//
	// A business error from the chaincode ("no active policy found") is therefore
	// SUCCESS for this probe: the request travelled the whole path and came back.
	// Treating it as failure made this endpoint circular, because the very thing
	// that creates the active policy is the seeding step that waits on this gate.
	// The channel being usable and the ledger having content are two different
	// questions, and only the first one is readiness.
	if _, err := a.led.Evaluate(config.PolicyCC, "PolicyContract:GetActivePolicy"); err != nil {
		if !chaincodeAnswered(err) {
			WriteJSON(w, http.StatusServiceUnavailable,
				map[string]any{"status": "not ready", "chain": CleanChainErr(err)})
			return
		}
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"status": "ready", "msp": a.led.MSPID(), "channel": config.ChannelName,
	})
}

// chaincodeAnswered reports whether the chaincode itself produced this error.
//
// "chaincode response 500, no active policy found" means the peer endorsed, the
// contract ran and rejected the request — the channel is demonstrably working.
// A transport failure, an unknown channel, or an uncommitted definition produce
// errors that never reach a contract, and those are the ones that mean not ready.
func chaincodeAnswered(err error) bool {
	msg := err.Error()
	if strings.Contains(msg, "chaincode definition") || strings.Contains(msg, "could not find") {
		return false // committed? no. That is a genuine not-ready.
	}
	return strings.Contains(msg, "chaincode response")
}

// CleanChainErr shortens a gRPC/chaincode error for a readiness payload — the
// full endorsement detail belongs in the log, not in a probe response.
func CleanChainErr(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, "desc = "); i >= 0 {
		msg = msg[i+len("desc = "):]
	}
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return msg
}

// sseEvents streams this org's chaincode events (see svc.Service.Events) to
// one connected browser tab as they happen, so an open dashboard can refresh
// live instead of on a poll timer. Requires the same Bearer auth as every
// other route (mounted through Register, wrapped by authz.wrap in Serve).
func (a *Server) sseEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		WriteErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	// Register/Unregister first, before any header is written, so every exit
	// path below (including a future edit that adds an early return) releases
	// the client slot — an unreleased slot leaks forever in the Hub.
	ch := a.events.Register()
	defer a.events.Unregister(ch)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // belt-and-suspenders vs proxy buffering
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.Event, msg.Data) // #nosec G705 -- framed as text/event-stream, not rendered as HTML
			flusher.Flush()
		case <-keepalive.C:
			fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

// GET /api/farmers/{afm}  ·  GET /api/farmers/{afm}/applications
func (a *Server) getFarmer(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/farmers/")
	if rest == "" {
		WriteErr(w, http.StatusBadRequest, "missing ΑΦΜ")
		return
	}
	// {afm}/applications → this farmer's applications
	if afm, ok := strings.CutSuffix(rest, "/applications"); ok {
		raw, err := a.led.Evaluate(config.SubsidyCC, "AuditContract:QueryByFarmer", afm)
		a.respond(w, raw, err)
		return
	}
	raw, err := a.led.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", rest)
	a.respond(w, raw, err)
}

// GET /api/farmers — list every farmer. The entitlement chaincode has no "list all"
// query, so we derive the roster from the application ledger (unique farmerIds) and
// resolve each. Farmers registered only in the CA (self-custody, not yet on-chain)
// are skipped silently.
func (a *Server) listFarmers(w http.ResponseWriter, _ *http.Request) {
	ids, err := a.allFarmerIDs()
	if err != nil {
		WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]json.RawMessage, 0, len(ids))
	for _, id := range ids {
		raw, err := a.led.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", id)
		if err == nil && len(raw) > 0 {
			out = append(out, raw)
		}
	}
	WriteJSON(w, http.StatusOK, out)
}

// GET /api/entitlements/{afm}?period=2023-2027
func (a *Server) getEntitlements(w http.ResponseWriter, r *http.Request) {
	afm := strings.TrimPrefix(r.URL.Path, "/api/entitlements/")
	if afm == "" {
		WriteErr(w, http.StatusBadRequest, "missing ΑΦΜ")
		return
	}
	period := r.URL.Query().Get("period")
	if period == "" {
		period = config.DefaultKAPPeriod
	}
	raw, err := a.led.Evaluate(config.EntitlementCC,
		"EntitlementQueryContract:GetFarmerEntitlements", afm, period)
	a.respond(w, raw, err)
}

// GET /api/applications/{id}  ·  /{id}/history  ·  /{id}/validations
// POST /api/applications/{id}/approve  ·  /{id}/reject   (write — OPEKEPE only)
func (a *Server) getApplication(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/applications/")
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing application id")
		return
	}

	// Write actions are POST. They are only reachable on the backend that owns
	// the decision (OPEKEPE) — elsewhere the hook is nil and the route 404s.
	if r.Method == http.MethodPost {
		switch {
		case strings.HasSuffix(id, "/approve"):
			a.doApprove(w, r, strings.TrimSuffix(id, "/approve"))
		case strings.HasSuffix(id, "/reject"):
			a.doReject(w, r, strings.TrimSuffix(id, "/reject"))
		default:
			WriteErr(w, http.StatusNotFound, "unknown application action")
		}
		return
	}
	if r.Method != http.MethodGet {
		WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch {
	case strings.HasSuffix(id, "/history"):
		id = strings.TrimSuffix(id, "/history")
		raw, err := a.led.Evaluate(config.SubsidyCC, "AuditContract:GetApplicationHistory", id)
		a.respond(w, raw, err)
	case strings.HasSuffix(id, "/validations"):
		id = strings.TrimSuffix(id, "/validations")
		raw, err := a.led.Evaluate(config.SubsidyCC, "AuditContract:GetValidationAuditTrail", id)
		a.respond(w, raw, err)
	case strings.HasSuffix(id, "/escalation-status"):
		a.getEscalationStatus(w, strings.TrimSuffix(id, "/escalation-status"))
	default:
		raw, err := a.led.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", id)
		a.respond(w, raw, err)
	}
}

// GET /api/applications/{id}/escalation-status — whether this application requires
// Ministry co-endorsement and, if so, whether the Ministry has already recorded its
// decision. Both the OPEKEPE and Ministry portals use this to gate their finalize
// buttons: OPEKEPE cannot act before the Ministry decides (chaincode-enforced), so
// showing that here lets the UI reflect the true order instead of both portals
// appearing actionable at once.
func (a *Server) getEscalationStatus(w http.ResponseWriter, id string) {
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	raw, err := a.led.Evaluate(config.SubsidyCC, "ApprovalContract:EvaluateApprovalPolicy", id)
	if err != nil {
		WriteErr(w, http.StatusNotFound, err.Error())
		return
	}
	requiresEscalation := strings.TrimSpace(string(raw)) == "true"

	result := map[string]any{"requiresEscalation": requiresEscalation, "ministryDecision": nil}
	if requiresEscalation {
		if mdRaw, mdErr := a.led.Evaluate(config.SubsidyCC, "ApprovalContract:GetMinistryDecision", id); mdErr == nil && len(mdRaw) > 0 {
			var md json.RawMessage = mdRaw
			result["ministryDecision"] = md
		}
	}
	WriteJSON(w, http.StatusOK, result)
}

// POST /api/applications/{id}/approve — OPEKEPE finalises the approval decision.
func (a *Server) doApprove(w http.ResponseWriter, r *http.Request, id string) {
	if a.approveApp == nil {
		WriteErr(w, http.StatusNotFound, "approval is not available on this backend")
		return
	}
	if !requireActor(w, r) {
		return
	}
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	runAction(w, "approved", func() (map[string]any, error) { return a.approveApp(id) })
}

// POST /api/applications/{id}/reject — body {"reason":"…"} (audit context).
func (a *Server) doReject(w http.ResponseWriter, r *http.Request, id string) {
	if a.rejectApp == nil {
		WriteErr(w, http.StatusNotFound, "rejection is not available on this backend")
		return
	}
	if !requireActor(w, r) {
		return
	}
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if raw, err := ReadBody(r); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	runAction(w, "rejected", func() (map[string]any, error) { return a.rejectApp(id, body.Reason) })
}

// POST /api/payment-orders/{id}/execute — the Bank executes a pending order.
func (a *Server) paymentOrderAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/payment-orders/")
	id, ok := strings.CutSuffix(rest, "/execute")
	if !ok {
		WriteErr(w, http.StatusNotFound, "unknown payment-order action")
		return
	}
	if r.Method != http.MethodPost {
		WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if a.executePayment == nil {
		WriteErr(w, http.StatusNotFound, "payment execution is not available on this backend")
		return
	}
	if !requireActor(w, r) {
		return
	}
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	runAction(w, "executed", func() (map[string]any, error) { return a.executePayment(id) })
}

// entitlementRequestAction dispatches the manual entitlement-verification writes:
//
//	POST /api/entitlement-requests/{id}/tax-verification/approve   (AADE)
//	POST /api/entitlement-requests/{id}/tax-verification/reject    (AADE, body {"reason"})
//	POST /api/entitlement-requests/{id}/land-verification          (Regional)
//
// Each dispatches to the org's On* hook (nil → 404), the same suffix-dispatch style
// as getApplication. These re-run the same registry lookup + chaincode submit the
// automatic event listeners do, but with the staff-chosen outcome — a human-in-the-
// loop confirm/override over the automatic screening, on real registry data.
func (a *Server) entitlementRequestAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/entitlement-requests/")
	if r.Method != http.MethodPost {
		WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	switch {
	case strings.HasSuffix(rest, "/tax-verification/approve"):
		id := strings.TrimSuffix(rest, "/tax-verification/approve")
		a.dispatchAction(w, r, id, "verified", a.verifyFarmerTax)
	case strings.HasSuffix(rest, "/tax-verification/reject"):
		id := strings.TrimSuffix(rest, "/tax-verification/reject")
		a.dispatchReasonAction(w, r, id, "rejected", a.rejectFarmerTax)
	case strings.HasSuffix(rest, "/land-verification"):
		id := strings.TrimSuffix(rest, "/land-verification")
		a.dispatchAction(w, r, id, "recorded", a.recordRegionalLand)
	default:
		WriteErr(w, http.StatusNotFound, "unknown entitlement-request action")
	}
}

// dispatchAction is the shared guard+run for a no-reason write hook.
func (a *Server) dispatchAction(w http.ResponseWriter, r *http.Request, id, verb string, hook ActionFunc) {
	if hook == nil {
		WriteErr(w, http.StatusNotFound, "action is not available on this backend")
		return
	}
	if !requireActor(w, r) {
		return
	}
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing request id")
		return
	}
	runAction(w, verb, func() (map[string]any, error) { return hook(id) })
}

// dispatchReasonAction is dispatchAction for a hook that also takes a reason body.
func (a *Server) dispatchReasonAction(w http.ResponseWriter, r *http.Request, id, verb string, hook ActionReasonFunc) {
	if hook == nil {
		WriteErr(w, http.StatusNotFound, "action is not available on this backend")
		return
	}
	if !requireActor(w, r) {
		return
	}
	if id == "" {
		WriteErr(w, http.StatusBadRequest, "missing request id")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if raw, err := ReadBody(r); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	runAction(w, verb, func() (map[string]any, error) { return hook(id, body.Reason) })
}

// runAction executes a write hook and writes a uniform JSON response: the hook's
// result payload plus {"result": verb} on success, or a status-mapped error.
func runAction(w http.ResponseWriter, verb string, fn func() (map[string]any, error)) {
	res, err := fn()
	if err != nil {
		WriteErr(w, actionErrStatus(err), err.Error())
		return
	}
	if res == nil {
		res = map[string]any{}
	}
	res["result"] = verb
	WriteJSON(w, http.StatusOK, res)
}

// RequireActor is the exported form of requireActor, for org-specific write
// routes mounted through Serve's `extra` hook (e.g. AADE's provisioning
// endpoint) that need the same acting-staff gate as the shared write actions.
func RequireActor(w http.ResponseWriter, r *http.Request) bool { return requireActor(w, r) }

// requireActor enforces that the caller holds an acting staff role. Read-only
// auditors (and any token without an acting role) are refused. When auth is
// disabled there are no claims on the request, so the call is allowed.
func requireActor(w http.ResponseWriter, r *http.Request) bool {
	c := ClaimsFrom(r)
	if c == nil || c.HasRole("ADMIN", "SUPERVISOR", "OFFICER") {
		return true
	}
	WriteErr(w, http.StatusForbidden,
		"insufficient role: an acting staff role (ADMIN/SUPERVISOR/OFFICER) is required")
	return false
}

// actionErrStatus maps a chaincode/gateway error to an HTTP status: 404 when the
// target is absent, 409 for a state/authorisation guard the caller can't satisfy
// yet (e.g. wrong lifecycle state), and 502 for an unexpected infrastructure error.
func actionErrStatus(err error) int {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "not found"), strings.Contains(msg, "does not exist"):
		return http.StatusNotFound
	case strings.Contains(msg, "must be"), strings.Contains(msg, "cannot"),
		strings.Contains(msg, "is required"), strings.Contains(msg, "not PENDING"),
		strings.Contains(msg, "only "), strings.Contains(msg, "not APPROVED"),
		strings.Contains(msg, "excluded"), strings.Contains(msg, "payment failed"),
		// entitlement-verification / registration business-rule guards: a request
		// already in a terminal state, a duplicate, or an identity/afm mismatch is a
		// client-side conflict (409), NOT an infrastructure failure (502).
		strings.Contains(msg, "terminal status"), strings.Contains(msg, "already "),
		strings.Contains(msg, "mismatch"), strings.Contains(msg, "not active"),
		strings.Contains(msg, "must not be"), strings.Contains(msg, "at least one"):
		return http.StatusConflict
	default:
		return http.StatusBadGateway
	}
}

// GET /api/applications                       → all applications (aggregated)
// GET /api/applications?status=SUBMITTED       → by status
// GET /api/applications?farmer=800123456       → by farmer
func (a *Server) queryApplications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch {
	case q.Get("farmer") != "":
		raw, err := a.led.Evaluate(config.SubsidyCC, "AuditContract:QueryByFarmer", q.Get("farmer"))
		a.respond(w, raw, err)
	case q.Get("status") != "":
		raw, err := a.led.Evaluate(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", q.Get("status"))
		a.respond(w, raw, err)
	default:
		a.respondJSONList(w, a.aggregateByStatus(allApplicationStatuses))
	}
}

// GET /api/payment-orders — applications in a payment-carrying state, enriched with
// what a payment order actually needs: the amount and the beneficiary.
//
// The rich query returns subsidy_application documents, which carry neither the
// approved amount (it lives on the eligibility assessment) nor the payee (the IBAN is
// private to the Bank by design). Without this enrichment every order rendered as
// 0,00 € with a blank beneficiary — a display defect only, since execution already
// reads the real amount from the ledger.
func (a *Server) listPaymentOrders(w http.ResponseWriter, _ *http.Request) {
	rows := a.aggregateByStatus(paymentStatuses)
	out := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		out = append(out, a.enrichPaymentOrder(row))
	}
	a.respondJSONList(w, out)
}

// enrichPaymentOrder binds the ledger amount lookup and this org's payee resolver
// to the pure row-enrichment below.
func (a *Server) enrichPaymentOrder(row json.RawMessage) json.RawMessage {
	amount := func(appID string) (float64, bool) {
		if a.led == nil {
			return 0, false
		}
		raw, err := a.led.Evaluate(config.SubsidyCC,
			"EligibilityContract:CalculateEligibleAmount", appID)
		if err != nil {
			return 0, false
		}
		v, perr := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
		return v, perr == nil
	}
	return enrichPaymentOrderRow(row, amount, a.resolvePayee)
}

// enrichPaymentOrderRow adds netAmount and, where resolvable, farmerName/iban to one
// rich-query row. Any row it cannot decode or enrich is passed through untouched
// rather than dropped, so a single bad document never empties the orders list.
func enrichPaymentOrderRow(row json.RawMessage, amount func(appID string) (float64, bool), payee PayeeFunc) json.RawMessage {
	var wrap struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	body := row
	wrapped := json.Unmarshal(row, &wrap) == nil && len(wrap.Value) > 0
	if wrapped {
		body = wrap.Value
	}

	var app struct {
		ApplicationID string `json:"applicationId"`
		FarmerID      string `json:"farmerId"`
	}
	if json.Unmarshal(body, &app) != nil || app.ApplicationID == "" {
		return row
	}

	fields := map[string]any{}
	if amount != nil {
		if v, ok := amount(app.ApplicationID); ok {
			fields["netAmount"] = v
		}
	}
	if payee != nil && app.FarmerID != "" {
		if holder, iban, ok := payee(app.FarmerID); ok {
			fields["farmerName"] = holder
			fields["iban"] = iban
		}
	}
	if len(fields) == 0 {
		return row
	}

	merged, err := mergeJSONFields(body, fields)
	if err != nil {
		return row
	}
	if !wrapped {
		return merged
	}
	out, err := json.Marshal(struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}{wrap.Key, merged})
	if err != nil {
		return row
	}
	return out
}

// mergeJSONFields overlays extra fields onto a JSON object without disturbing the
// fields already there (the ledger document stays the source of truth for its own).
func mergeJSONFields(body json.RawMessage, extra map[string]any) (json.RawMessage, error) {
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	for k, v := range extra {
		obj[k] = v
	}
	return json.Marshal(obj)
}

// GET /api/national-reserve — the Ministry's live reserve view.
//
// Only the Ministry wires OnNationalReserve, because only the Ministry owns the
// national reserve. Every other org's portal asking this question gets 503, not a
// number: this used to fall back to an in-memory fixture whose capacity was a
// compile-time constant, so five portals confidently displayed a national budget
// that no authority had ever reported. An unanswerable question must look
// unanswered.
func (a *Server) nationalReserve(w http.ResponseWriter, _ *http.Request) {
	if a.reserveSnapshot == nil {
		WriteErr(w, http.StatusServiceUnavailable,
			"the national reserve is reported only by the Ministry")
		return
	}
	capacity, consumed, remaining := a.reserveSnapshot()
	util := 0.0
	if capacity > 0 {
		util = float64(consumed) / float64(capacity) * 100
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"kapPeriod":             config.DefaultKAPPeriod,
		"totalEntitlements":     capacity,
		"availableEntitlements": remaining,
		"allocatedEntitlements": consumed,
		"utilizationPercent":    util,
	})
}

// GET /api/entitlement-requests — the entitlement chaincode exposes no rich query
// for requests, so this returns an empty list for now (proper GetAll is a chaincode
// upgrade). Kept so the portal gets a valid [] instead of a 404.
// GET /api/entitlement-requests[?status=SUBMITTED] — lists entitlement requests
// from the ledger (rich query), mapped to the portal shape so the aade/regional
// tax/land-verification screens have data to act on. (Previously a hardcoded empty
// stub, which left those screens permanently blank.)
func (a *Server) listEntitlementRequests(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	raw, err := a.led.Evaluate(config.EntitlementCC,
		"EntitlementQueryContract:QueryEntitlementRequests", status)
	if err != nil {
		WriteErr(w, http.StatusBadGateway, err.Error())
		return
	}
	// The chaincode uses its own field names (totalDeclaredHa, no farmerName); map to
	// the portal EntitlementRequest shape so components never hit undefined .toFixed().
	var reqs []struct {
		RequestID       string  `json:"requestId"`
		FarmerID        string  `json:"farmerId"`
		KAPPeriod       string  `json:"kapPeriod"`
		Status          string  `json:"status"`
		SubmittedAt     string  `json:"submittedAt"`
		UpdatedAt       string  `json:"updatedAt"`
		TotalDeclaredHa float64 `json:"totalDeclaredHa"`
		FarmerCategory  string  `json:"farmerCategory"`
		DeclaredParcels []struct {
			ParcelID    string  `json:"parcelId"`
			Hectares    float64 `json:"hectares"`
			LandUseCode string  `json:"landUseCode"`
		} `json:"declaredParcels"`
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &reqs)
	}
	out := make([]map[string]any, 0, len(reqs))
	for _, rq := range reqs {
		// Pass the REAL declared parcels through (portal shows them instead of a mock list).
		parcels := make([]map[string]any, 0, len(rq.DeclaredParcels))
		for _, p := range rq.DeclaredParcels {
			parcels = append(parcels, map[string]any{
				"parcelId":    p.ParcelID,
				"hectares":    p.Hectares,
				"landUseCode": p.LandUseCode,
			})
		}
		out = append(out, map[string]any{
			"requestId":        rq.RequestID,
			"farmerId":         rq.FarmerID,
			"afm":              rq.FarmerID,
			"farmerName":       a.farmerFullName(rq.FarmerID),
			"kapPeriod":        rq.KAPPeriod,
			"status":           rq.Status,
			"submittedAt":      rq.SubmittedAt,
			"updatedAt":        rq.UpdatedAt,
			"declaredHectares": rq.TotalDeclaredHa,
			"farmerCategory":   rq.FarmerCategory,
			"declaredParcels":  parcels,
		})
	}
	WriteJSON(w, http.StatusOK, out)
}

// farmerFullName looks up a farmer's registered name for display; falls back
// to the ΑΦΜ itself if the ledger has no record (e.g. seeded/test farmerIds).
func (a *Server) farmerFullName(farmerID string) string {
	raw, err := a.led.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", farmerID)
	return decodeFarmerName(raw, err, farmerID)
}

// decodeFarmerName extracts FullName from a GetFarmer chaincode response,
// falling back to farmerID on any error/not-found/empty-name case. Split out
// from farmerFullName so this decoding logic is unit-testable without a live
// Fabric Conn.
func decodeFarmerName(raw []byte, err error, farmerID string) string {
	if err != nil || len(raw) == 0 {
		return farmerID
	}
	var f chain.FarmerView
	if json.Unmarshal(raw, &f) != nil || f.FullName == "" {
		return farmerID
	}
	return f.FullName
}

// ── aggregation helpers ───────────────────────────────────────────────────────

// aggregateByStatus merges the rich-query results of several statuses into one
// flat list of the raw application objects (rich-query {key,value} pairs).
func (a *Server) aggregateByStatus(statuses []string) []json.RawMessage {
	out := []json.RawMessage{}
	for _, st := range statuses {
		raw, err := a.led.Evaluate(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", st)
		if err != nil || len(raw) == 0 {
			continue
		}
		var rows []json.RawMessage
		if json.Unmarshal(raw, &rows) == nil {
			out = append(out, rows...)
		}
	}
	return out
}

// allFarmerIDs collects the distinct farmerIds seen across all applications.
func (a *Server) allFarmerIDs() ([]string, error) {
	rows := a.aggregateByStatus(allApplicationStatuses)
	seen := map[string]bool{}
	ids := []string{}
	for _, row := range rows {
		var wrap struct {
			Value struct {
				FarmerID string `json:"farmerId"`
			} `json:"value"`
			FarmerID string `json:"farmerId"`
		}
		if json.Unmarshal(row, &wrap) != nil {
			continue
		}
		id := wrap.Value.FarmerID
		if id == "" {
			id = wrap.FarmerID
		}
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// respondJSONList writes a slice of already-encoded JSON objects as a JSON array.
func (a *Server) respondJSONList(w http.ResponseWriter, items []json.RawMessage) {
	if items == nil {
		items = []json.RawMessage{}
	}
	WriteJSON(w, http.StatusOK, items)
}

// respond writes a chaincode query result (already JSON) or maps the error.
func (a *Server) respond(w http.ResponseWriter, raw []byte, err error) {
	if err != nil {
		WriteErr(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if len(raw) == 0 {
		raw = []byte("null")
	}
	_, _ = w.Write(raw) // #nosec G705 -- served as application/json above, not renderable as HTML
}

// ── shared helpers (exported so org-specific handlers reuse the conventions) ──

// WriteJSON writes v as a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteErr writes a {"error": msg} JSON body with the given status.
func WriteErr(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg})
}

// ReadBody reads a request body, capped at 1 MB.
func ReadBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 1<<20))
}

// logging is a tiny access-log middleware.
func logging(log *logx.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		log.Debug("HTTP %s %s", r.Method, r.URL.Path)
	})
}
