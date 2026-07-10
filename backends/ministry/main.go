// Command ministry is the Υπουργείο (Ministry of Rural Development) backend.
//
// Role: National Allocation Endorser + escalation co-endorser.
//
//   - Entitlement flow: once a request is fully verified (AADE + LPIS), the
//     Ministry consults the Mock National Reserve (availability, €/ha value,
//     young-farmer bonus) and submits ApproveNationalAllocation, signing as
//     MinistryMSP. The authoritative count is computed on-chain from the active
//     policy.
//   - Escalation: for high-value subsidy decisions the Ministry's *peer*
//     co-endorses FinalizeApprovalDecision automatically (state-based
//     endorsement gathered by OPEKEPE's gateway) — no active submission is
//     needed here, but the service logs the escalation for the audit trail.
//   - IssueEntitlements is endorsed by the Ministry peer passively as part of
//     its AND(OpekepeMSP, MinistryMSP) policy.
package main

import (
	"context"
	"strconv"
	"strings"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mock"
	"opekepe/backends/internal/svc"
)

func main() {
	s, err := svc.Bootstrap("ministry",
		"Υπουργείο — National Allocation Service",
		"Mock Εθνικό Απόθεμα Δικαιωμάτων · endorses as MinistryMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s))
	s.Listen(ctx, config.SubsidyCC, escalationWatcher(s))

	// Read-only REST API for ministry-portal — queries Ministry's own peer.
	go httpapi.New(s).Serve(ctx, nil)

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// entitlementHandler attempts ApproveNationalAllocation whenever a verification
// completes. The chaincode only allows it once the request is VERIFIED (both
// FARMER and LAND), so we try on both events and let the guard decide.
func entitlementHandler(s *svc.Service) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		var requestID, farmerID string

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
			requestID, farmerID = p.RequestID, p.FarmerID

		case chain.EvLandVerified:
			var p chain.LandVerified
			if !svc.Unmarshal(ev, &p) {
				return
			}
			if p.Status == chain.StatusRejected {
				s.Log.Info("allocation skipped for %s · land verification REJECTED (%s)", p.RequestID, p.RejectionCode)
				return
			}
			requestID, farmerID = p.RequestID, p.FarmerID

		default:
			return
		}

		// Consult the Mock National Reserve for availability + parameters.
		ha := mock.GetEligibleHectares(farmerID, mock.ViewEntitlement)
		base, bonus, total := mock.EstimateAllocation(ha, mock.GetFarmerCategory(farmerID))
		available, remaining := mock.Reserve.CheckAvailability(total)
		if !available {
			s.Log.Warn("national reserve exhausted: cannot allocate %d entitlements for %s (remaining %d)", total, requestID, remaining)
			return
		}
		s.Log.Step("%s · national reserve: %d entitlements (base %d + young-bonus %d) @ €%.0f/ha · reserve remaining %d",
			ev.EventName, total, base, bonus, mock.Reserve.GetEntitlementValue(), remaining)

		// ApproveNationalAllocation είναι πλέον ο on-chain finalizer: διαβάζει ΚΑΙ τις δύο
		// επαληθεύσεις, κάνει benign no-op μέχρι να υπάρχουν και οι δύο, και επιστρέφει το
		// authoritative πλήθος κατανεμημένων δικαιωμάτων (0 αν το request απορρίφθηκε).
		// Δεσμεύουμε το εθνικό απόθεμα για ΑΥΤΟ το πλήθος, όχι για την εκτίμηση.
		res, err := s.Conn.Submit(config.EntitlementCC,
			"EntitlementAllocationContract:ApproveNationalAllocation", requestID)
		if err == nil {
			if n, perr := strconv.Atoi(strings.TrimSpace(string(res))); perr == nil && n > 0 {
				mock.Reserve.Commit(n)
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
