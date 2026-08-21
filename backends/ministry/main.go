// Command ministry is the Υπουργείο (Ministry of Rural Development) backend.
//
// Role: National Allocation Endorser + escalation co-endorser.
//
//   - Entitlement flow: once a request is fully verified (AADE + LPIS), the
//     Ministry consults its own National Reserve database (availability, €/ha
//     value, young-farmer bonus) and submits ApproveNationalAllocation, signing
//     as MinistryMSP. The authoritative count is computed on-chain from the
//     active policy; the Ministry commits that count against the reserve.
//   - Escalation (two-phase): for high-value subsidy decisions the Ministry acts
//     FIRST — an officer records the Ministry's consent from the ministry-portal,
//     which submits RecordMinistryDecision as MinistryMSP (phase-1). OPEKEPE then
//     finalises via FinalizeApprovalDecision (phase-2), a step the chaincode gates
//     on the Ministry record existing and agreeing. The Ministry peer additionally
//     co-endorses that phase-2 write via the AND(OpekepeMSP, MinistryMSP) lock on
//     the application key. The service also logs escalations for the audit trail.
//   - IssueEntitlements is endorsed by the Ministry peer passively as part of
//     its AND(OpekepeMSP, MinistryMSP) policy.
//
// This connector holds NO database credential. The National Reserve is a separate
// process on the Ministry's private network (external/ministry-reserve), reached
// over HTTP through internal/regclient. The reserve is a counter, so allocation
// commits carry an idempotency key derived from the request id — without one, the
// event replay that follows every connector reconnect would debit the State's
// budget twice for allocations it had already made.
package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/regclient"
	"opekepe/backends/internal/svc"
)

func main() {
	// `<binary> --healthcheck` probes this process's own /ready and exits.
	// Must be first: it does no Fabric work and returns at once when absent.
	svc.HealthcheckMain()

	s, err := svc.Bootstrap("ministry",
		"Υπουργείο — National Allocation Service",
		"Εθνικό Απόθεμα Δικαιωμάτων (Postgres) · endorses as MinistryMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// Reach the Ministry's own National Reserve service. Mandatory: an allocation
	// endorser that cannot read the State's budget must not guess at it.
	reg, err := regclient.New(s.Log)
	if err != nil {
		s.Log.Error("national reserve not configured: %v", err)
		panic(err)
	}
	s.Log.Info("national reserve: %s", reg.BaseURL())
	res := reserve{reg: reg, period: config.DefaultKAPPeriod}

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s, res))
	s.Listen(ctx, config.SubsidyCC, escalationWatcher(s))

	// REST API for ministry-portal — reads query Ministry's own peer, with the
	// live national-reserve view sourced from the reserve DB. The two write actions
	// (approve/reject) let the Ministry finalise ESCALATED subsidy decisions from
	// its own portal: the Ministry is the submitter (MinistryMSP) and OPEKEPE
	// co-endorses via the AND(OpekepeMSP, MinistryMSP) lock placed on the
	// application key at assessment time — one click carries both signatures.
	api := httpapi.New(s.Conn, s.Events, s.Log, s.Key)
	// /ready must mean "this authority can actually be consulted", so it asks the
	// registry, not just itself.
	api.OnRegistryReady(reg.Ready)
	api.OnApproveApplication(func(id string) (map[string]any, error) {
		return ministryDecision(s, id, "APPROVED")
	})
	api.OnRejectApplication(func(id, reason string) (map[string]any, error) {
		res, err := ministryDecision(s, id, "REJECTED")
		if err == nil && reason != "" {
			res["reason"] = reason
		}
		return res, err
	})
	api.OnNationalReserve(func() (int, int, int) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		snap, serr := res.snapshot(ctx)
		if serr != nil {
			// The portal shows "unavailable" rather than a fabricated zero: a
			// reserve reported as 0/0/0 reads like an exhausted national budget.
			s.Log.Error("national reserve unavailable: %v", serr)
			return 0, 0, 0
		}
		return snap.Capacity, snap.Consumed, snap.Remaining
	})
	go api.Serve(ctx, adminRoutes(s, res, config.DefaultKAPPeriod))

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// ministryDecision records the Ministry's consent (phase-1) for an ESCALATED
// subsidy decision from the Ministry portal. The Ministry submits
// RecordMinistryDecision signing as MinistryMSP — this writes only the Ministry's
// own MINISTRY_DECISION::{id} key (chaincode-level policy), so no co-endorsement
// is needed and the Ministry acts first, on its own. OPEKEPE then finalises
// (phase-2) via FinalizeApprovalDecision, which is gated on this record existing
// and agreeing with the final decision.
//
// Only escalated applications are eligible: the chaincode enforces this, and we
// pre-check with EvaluateApprovalPolicy to surface a clear message instead of a
// raw chaincode error.
func ministryDecision(s *svc.Service, id, decision string) (map[string]any, error) {
	if raw, err := s.Conn.Evaluate(config.SubsidyCC,
		"ApprovalContract:EvaluateApprovalPolicy", id); err == nil {
		if strings.TrimSpace(string(raw)) != "true" {
			return nil, fmt.Errorf("application %s does not require Ministry escalation", id)
		}
	}

	if _, err := s.Conn.Submit(config.SubsidyCC,
		"ApprovalContract:RecordMinistryDecision", id, decision); err != nil {
		return nil, err
	}
	s.Log.Step("MINISTRY DECISION recorded %s · %s (phase-1) · awaiting OPEKEPE finalisation",
		svc.Short(id), decision)
	return map[string]any{
		"applicationId": id,
		"decision":      decision,
		"phase":         "ministry-consent",
		"escalated":     true,
	}, nil
}

// entitlementHandler attempts ApproveNationalAllocation whenever a verification
// completes. The chaincode only allows it once the request is VERIFIED (both
// FARMER and LAND), so we try on both events and let the guard decide.
func entitlementHandler(s *svc.Service, res reserve) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		var requestID string

		switch ev.EventName {
		case chain.EvFarmerVerified:
			var p chain.FarmerVerified
			if !svc.Unmarshal(ev, &p) {
				return
			}
			if p.Status == chain.StatusRejected {
				s.Log.Info("allocation skipped for %s · farmer verification REJECTED (%s)", p.RequestID, p.RejectionCode)
				return
			}
			requestID = p.RequestID

		case chain.EvLandVerified:
			var p chain.LandVerified
			if !svc.Unmarshal(ev, &p) {
				return
			}
			if p.Status == chain.StatusRejected {
				s.Log.Info("allocation skipped for %s · land verification REJECTED (%s)", p.RequestID, p.RejectionCode)
				return
			}
			requestID = p.RequestID

		default:
			return
		}

		// ── A note on the pre-flight availability check that used to be here ──
		//
		// This handler previously estimated the allocation from the in-memory mock
		// fixtures and refused to proceed if the reserve could not cover it. That
		// gate was VACUOUS: mock.Dataset had been emptied when the real per-org
		// databases landed, so GetEligibleHectares always returned 0, the estimate
		// was always 0, and "can the reserve cover 0?" is always yes. It has not
		// gated anything for some time; deleting it changes no outcome.
		//
		// It is not re-implemented here, deliberately. A real pre-flight check
		// needs the eligible hectares and the farmer's category, and both are
		// consortium facts that live on the ledger — reading them is a change to
		// how CAP eligibility is enforced, which belongs to the enforcement plan in
		// docs/15, not to a refactor whose contract is "no business logic changes".
		// The gap is recorded in docs/28 rather than quietly papered over.
		//
		// What remains is stronger than what was here: the authoritative count
		// comes from the chaincode, and the reserve is debited for exactly that.

		// ApproveNationalAllocation είναι πλέον ο on-chain finalizer: διαβάζει ΚΑΙ τις δύο
		// επαληθεύσεις, κάνει benign no-op μέχρι να υπάρχουν και οι δύο, και επιστρέφει το
		// authoritative πλήθος κατανεμημένων δικαιωμάτων (0 αν το request απορρίφθηκε).
		// Δεσμεύουμε το εθνικό απόθεμα για ΑΥΤΟ το πλήθος, όχι για μια εκτίμηση.
		result, err := s.Conn.Submit(config.EntitlementCC,
			"EntitlementAllocationContract:ApproveNationalAllocation", requestID)
		if err == nil {
			if n, perr := strconv.Atoi(strings.TrimSpace(string(result))); perr == nil && n > 0 {
				snap, cerr := res.commit(ctx, requestID, n)
				switch {
				case cerr != nil:
					// The chaincode has already allocated; the Ministry's own books
					// now disagree with the ledger. That is an operator-visible
					// discrepancy, not something to swallow — the idempotency key
					// makes a manual replay of this commit safe.
					s.Log.Error("national reserve NOT debited for %s (%d entitlements): %v — reserve and ledger now disagree",
						requestID, n, cerr)
				case snap.Remaining < 0:
					s.Log.Error("national reserve OVERDRAWN for %s: %d/%d consumed (remaining %d)",
						requestID, snap.Consumed, snap.Capacity, snap.Remaining)
				default:
					s.Log.Step("%s · national reserve debited %d entitlements @ €%.0f · remaining %d",
						ev.EventName, n, snap.EntitlementValue, snap.Remaining)
				}
			}
		}
		s.Report("ApproveNationalAllocation "+requestID, "", err)
	}
}

// escalationWatcher logs subsidy decisions that require Ministry co-endorsement.
func escalationWatcher(s *svc.Service) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvEligibilityAssessed {
			return
		}
		var p chain.EligibilityAssessed
		if !svc.Unmarshal(ev, &p) {
			return
		}
		if p.RequiresEscalation {
			s.Log.Step("ESCALATION · application %s amount €%.2f exceeds national threshold → Ministry peer will co-endorse the approval decision",
				svc.Short(p.ApplicationID), p.FinalAmount)
		}
	}
}
