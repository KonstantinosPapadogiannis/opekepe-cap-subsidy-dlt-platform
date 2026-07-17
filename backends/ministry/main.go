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
// The reserve is a real Postgres database (DATABASE_URL), seeded from the mock
// fixture parameters on first boot. With no DATABASE_URL it falls back to the
// in-memory fixture.
package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mock"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

func main() {
	s, err := svc.Bootstrap("ministry",
		"Υπουργείο — National Allocation Service",
		"Εθνικό Απόθεμα Δικαιωμάτων (Postgres) · endorses as MinistryMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// Open the Ministry's own National Reserve (nil ⇒ fall back to the fixture).
	st, err := store.Open(ctx, s.Log)
	if err != nil {
		s.Log.Warn("national reserve DB unavailable (%v) — falling back to fixtures", err)
		st = nil
	}
	if st != nil {
		defer st.Close()
		if err := st.Migrate(ctx, "ministry"); err != nil {
			s.Log.Error("national reserve schema migration failed: %v", err)
		} else if err := st.SeedReserve(ctx, config.DefaultKAPPeriod); err != nil {
			s.Log.Error("national reserve seed failed: %v", err)
		}
	}
	res := reserve{s: s, st: st, period: config.DefaultKAPPeriod}

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s, res))
	s.Listen(ctx, config.SubsidyCC, escalationWatcher(s))

	// REST API for ministry-portal — reads query Ministry's own peer, with the
	// live national-reserve view sourced from the reserve DB. The two write actions
	// (approve/reject) let the Ministry finalise ESCALATED subsidy decisions from
	// its own portal: the Ministry is the submitter (MinistryMSP) and OPEKEPE
	// co-endorses via the AND(OpekepeMSP, MinistryMSP) lock placed on the
	// application key at assessment time — one click carries both signatures.
	api := httpapi.New(s)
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
	if st != nil {
		api.OnNationalReserve(func() (int, int, int) {
			c, consumed, remaining, serr := st.ReserveSnapshot(context.Background(), config.DefaultKAPPeriod)
			if serr != nil {
				return 0, 0, 0
			}
			return c, consumed, remaining
		})
	}
	go api.Serve(ctx, adminRoutes(s, st, config.DefaultKAPPeriod))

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

// reserve resolves National Reserve operations against the Ministry's database
// when configured, or the in-memory mock fixture otherwise.
type reserve struct {
	s      *svc.Service
	st     *store.Store
	period string
}

func (r reserve) checkAvailability(ctx context.Context, requested int) (bool, int) {
	if r.st != nil {
		if ok, remaining, err := r.st.ReserveCheckAvailability(ctx, r.period, requested); err == nil {
			return ok, remaining
		}
		r.s.Log.Warn("reserve DB availability check failed — using fixtures")
	}
	return mock.Reserve.CheckAvailability(requested)
}

func (r reserve) commit(ctx context.Context, n int) {
	if r.st != nil {
		if err := r.st.ReserveCommit(ctx, r.period, n); err == nil {
			return
		}
		r.s.Log.Warn("reserve DB commit failed — using fixtures")
	}
	mock.Reserve.Commit(n)
}

func (r reserve) entitlementValue(ctx context.Context) float64 {
	if r.st != nil {
		if v, err := r.st.ReserveEntitlementValue(ctx, r.period); err == nil {
			return v
		}
	}
	return mock.Reserve.GetEntitlementValue()
}

// entitlementHandler attempts ApproveNationalAllocation whenever a verification
// completes. The chaincode only allows it once the request is VERIFIED (both
// FARMER and LAND), so we try on both events and let the guard decide.
func entitlementHandler(s *svc.Service, res reserve) svc.Handler {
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

		// Estimate the allocation (cross-org land/category figures are a soft gate
		// + log only; the authoritative count is computed on-chain). Availability
		// and the €/ha value come from the Ministry's own reserve.
		ha := mock.GetEligibleHectares(farmerID, mock.ViewEntitlement)
		base, bonus, total := mock.EstimateAllocation(ha, mock.GetFarmerCategory(farmerID))
		available, remaining := res.checkAvailability(ctx, total)
		if !available {
			s.Log.Warn("national reserve exhausted: cannot allocate %d entitlements for %s (remaining %d)", total, requestID, remaining)
			return
		}
		s.Log.Step("%s · national reserve: %d entitlements (base %d + young-bonus %d) @ €%.0f/ha · reserve remaining %d",
			ev.EventName, total, base, bonus, res.entitlementValue(ctx), remaining)

		// ApproveNationalAllocation είναι πλέον ο on-chain finalizer: διαβάζει ΚΑΙ τις δύο
		// επαληθεύσεις, κάνει benign no-op μέχρι να υπάρχουν και οι δύο, και επιστρέφει το
		// authoritative πλήθος κατανεμημένων δικαιωμάτων (0 αν το request απορρίφθηκε).
		// Δεσμεύουμε το εθνικό απόθεμα για ΑΥΤΟ το πλήθος, όχι για την εκτίμηση.
		result, err := s.Conn.Submit(config.EntitlementCC,
			"EntitlementAllocationContract:ApproveNationalAllocation", requestID)
		if err == nil {
			if n, perr := strconv.Atoi(strings.TrimSpace(string(result))); perr == nil && n > 0 {
				res.commit(ctx, n)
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
