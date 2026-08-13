package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/mail"
	"opekepe/backends/internal/regclient"
	"opekepe/backends/internal/svc"
)

// Orchestrator is OPEKEPE's coordination service. As the consortium orchestrator
// and ΛΠΙΣ owner, it drives both flows end to end: it runs the LPIS cross-check,
// issues entitlements (dual-control with the Ministry), collects validations,
// assesses eligibility, finalises approval decisions (escalating high-value
// cases to the Ministry), and issues payment orders.
type Orchestrator struct {
	s                    *svc.Service
	bo                   backoffice // ΟΠΕΚΕΠΕ's own ΛΠΙΣ + registration records
	coord                *Coordinator
	entWait              time.Duration
	dualEndorse          []string // orgs for AND(OpekepeMSP, MinistryMSP) transactions
	autoApproveEscalated bool     // when false, escalated cases wait for a MANUAL portal decision
	mail                 mail.Config
	portal               string // farmer-portal URL (for links in outbound email)
}

// NewOrchestrator builds the orchestrator with config from the environment.
func NewOrchestrator(s *svc.Service, bo backoffice) *Orchestrator {
	wait := 120 * time.Second
	if v := os.Getenv("OPEKEPE_ENT_WAIT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			wait = time.Duration(n) * time.Second
		}
	}
	dual := []string{"OpekepeMSP", "MinistryMSP"}
	if os.Getenv("OPEKEPE_DUAL_ENDORSE") == "0" {
		dual = nil // fall back to single-org endorsement (OR policy)
	}
	// By default, high-value (escalation) cases are NOT auto-approved: they wait
	// at ELIGIBILITY_ASSESSED for a manual OPEKEPE+Ministry decision in the portal
	// ("Εκκρεμότητες"). Set OPEKEPE_AUTO_APPROVE_ESCALATED=1 to restore the fully
	// automatic end-to-end flow (orchestrator finalises escalated cases too).
	autoEsc := isTruthy(os.Getenv("OPEKEPE_AUTO_APPROVE_ESCALATED"))
	portal := os.Getenv("FARMER_PORTAL_URL")
	if portal == "" {
		portal = "http://localhost:8181"
	}
	return &Orchestrator{
		s: s, bo: bo, coord: NewCoordinator(), entWait: wait, dualEndorse: dual,
		autoApproveEscalated: autoEsc, mail: mail.LoadConfig(), portal: strings.TrimRight(portal, "/"),
	}
}

// farmerEmail resolves a farmer's email from the registration records. Returns ""
// when there is no registration on file — an outbound notification is a courtesy,
// so an unreachable registry costs the farmer an email, never a decision.
func (o *Orchestrator) farmerEmail(afm string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reg, err := o.bo.registrationByAFM(ctx, afm)
	if err != nil || reg == nil {
		return ""
	}
	return reg.Email
}

// crossCheck runs the national ΛΠΙΣ cross-check in the requested view.
//
// An error is returned rather than swallowed. The ΛΠΙΣ is the authority the
// Region's independent measurement is checked against, so a cross-check that
// could not be performed is not a cross-check that failed — and only one of those
// belongs on the ledger.
func (o *Orchestrator) crossCheck(afm, view string) (LPISResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := o.bo.crossCheck(ctx, afm, view)
	switch {
	case errors.Is(err, regclient.ErrNotFound):
		// The register answered: no holding for this ΑΦΜ. A verified fact.
		return notInLPIS(), nil
	case err != nil:
		return LPISResult{}, err
	}
	return res, nil
}

func (o *Orchestrator) crossCheckEntitlement(afm string) (LPISResult, error) {
	return o.crossCheck(afm, "entitlement")
}

func (o *Orchestrator) crossCheckSubsidy(afm string) (LPISResult, error) {
	return o.crossCheck(afm, "subsidy")
}

// isTruthy reports whether an env flag is set to an affirmative value.
func isTruthy(v string) bool {
	switch v {
	case "1", "true", "TRUE", "yes", "on":
		return true
	default:
		return false
	}
}

// ── Entitlement-chaincode events ─────────────────────────────────────────────

func (o *Orchestrator) EntitlementHandler() svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		switch ev.EventName {
		case chain.EvRegionalLandRecorded:
			o.onRegionalLandRecorded(ev)
		case chain.EvNationalAllocationApproved:
			o.onNationalAllocationApproved(ev)
		case chain.EvFarmerVerified:
			o.onFarmerVerified(ev)
		case chain.EvEntitlementsIssued:
			o.onEntitlementsIssued(ev)
		}
	}
}

// onRegionalLandRecorded runs the ΛΠΙΣ cross-check after the Region records its
// parcel data, then writes the final LAND verification (LAND_VERIFIED).
func (o *Orchestrator) onRegionalLandRecorded(ev *client.ChaincodeEvent) {
	var p chain.RegionalLandRecorded
	if !svc.Unmarshal(ev, &p) {
		return
	}
	res, err := o.crossCheckEntitlement(p.FarmerID)
	if err != nil {
		// The national register could not be consulted, so no cross-check has
		// happened. Writing a LAND verification now would assert that ΟΠΕΚΕΠΕ
		// confirmed the Region's figures against the ΛΠΙΣ when it did not.
		o.s.Log.Error("ΛΠΙΣ unreachable for ΑΦΜ %s: %v — NOT confirming land for %s",
			p.FarmerID, err, p.RequestID)
		return
	}
	// The eligible area is the DECLARED, regionally-verified parcels (p.EligibleHa),
	// NOT every parcel the farmer owns in the national ΛΠΙΣ (res.OfficialHa). The ΛΠΙΣ
	// cross-check still provides the authoritative APPROVED/REJECTED (are the parcels
	// registered nationally?), but the hectares — hence the entitlement count — follow
	// what the farmer declared and the Region measured.
	o.s.Log.Step("REGIONAL_LAND_RECORDED %s · ΛΠΙΣ cross-check → %s · declared/verified %.2f ha",
		p.RequestID, res.Status, p.EligibleHa)

	input := chain.LPISConfirmationInput{
		RequestID:     p.RequestID,
		FarmerID:      p.FarmerID,
		Status:        res.Status,
		EligibleHa:    p.EligibleHa,
		RejectionCode: res.RejectionCode,
	}
	_, err = o.s.Conn.Submit(config.EntitlementCC,
		"EntitlementVerificationContract:RecordLPISConfirmation", svc.JSONString(input))
	o.s.Report("RecordLPISConfirmation "+p.RequestID, res.Status, err)
}

// onNationalAllocationApproved issues the individual entitlements once the
// Ministry has approved the national allocation. IssueEntitlements is dual-control
// (AND OpekepeMSP, MinistryMSP).
func (o *Orchestrator) onNationalAllocationApproved(ev *client.ChaincodeEvent) {
	var p chain.NationalAllocationApproved
	if !svc.Unmarshal(ev, &p) {
		return
	}
	o.s.Log.Step("NATIONAL_ALLOCATION_APPROVED %s · issuing %d entitlements (OPEKEPE+Ministry)",
		p.RequestID, p.AllocatedCount)

	_, err := o.s.Conn.SubmitOpts(config.EntitlementCC,
		"EntitlementIssuanceContract:IssueEntitlements", nil, o.dualEndorse, p.RequestID)
	o.s.Report("IssueEntitlements "+p.RequestID, "", err)
}

// onFarmerVerified feeds the coordinator: a rejected farmer verification means
// the entitlement request will never produce entitlements.
func (o *Orchestrator) onFarmerVerified(ev *client.ChaincodeEvent) {
	var p chain.FarmerVerified
	if !svc.Unmarshal(ev, &p) {
		return
	}
	if p.Status == chain.StatusRejected {
		period := periodFromRequestID(p.RequestID)
		o.coord.MarkRejected(p.FarmerID, period)
		o.s.Log.Info("entitlement request %s will be rejected (tax) — subsidy flow will not wait", p.RequestID)

		// Notify the farmer their δικαιώματα request was rejected, with the reason.
		if to := o.farmerEmail(p.FarmerID); to != "" {
			reason := "Απορρίφθηκε η φορολογική επαλήθευση από την ΑΑΔΕ."
			if p.RejectionCode != "" {
				reason += " (κωδικός: " + p.RejectionCode + ")"
			}
			if err := mail.SendEntitlementsRejected(o.mail, to, p.FarmerID, period, reason); err != nil {
				o.s.Log.Warn("entitlements-rejected email failed for %s: %v", p.FarmerID, err)
			}
		}
	}
}

// onEntitlementsIssued feeds the coordinator: entitlements are now available for
// the subsidy eligibility assessment.
func (o *Orchestrator) onEntitlementsIssued(ev *client.ChaincodeEvent) {
	var p chain.EntitlementsIssued
	if !svc.Unmarshal(ev, &p) {
		return
	}
	o.coord.MarkReady(p.FarmerID, p.KAPPeriod)
	o.s.Log.Info("✓ ENTITLEMENTS_ISSUED %s/%s · %d units (incl. %d bonus), total €%.2f",
		p.FarmerID, p.KAPPeriod, p.TotalIssued, p.BonusIssued, p.TotalValue)

	// Notify the farmer of the outcome (self-custody δικαιώματα): count + value.
	if to := o.farmerEmail(p.FarmerID); to != "" {
		unit := 0.0
		if p.TotalIssued > 0 {
			unit = p.TotalValue / float64(p.TotalIssued)
		}
		if err := mail.SendEntitlementsIssued(o.mail, to, p.FarmerID, p.KAPPeriod,
			p.TotalIssued, p.BonusIssued, unit, p.TotalValue, o.portal); err != nil {
			o.s.Log.Warn("entitlements-issued email failed for %s: %v", p.FarmerID, err)
		}
	}
}

// ── Subsidy-chaincode events ─────────────────────────────────────────────────

func (o *Orchestrator) SubsidyHandler() svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		switch ev.EventName {
		case chain.EvSubCampaignClosed:
			o.onSubsidyCampaignClosed(ev)
		case chain.EvRegionalLandValidated:
			o.onRegionalLandValidated(ev)
		case chain.EvTaxValidated, chain.EvLandValidated:
			o.tryCollectValidations(ev)
		case chain.EvAllValidationsComplete:
			o.onAllValidationsComplete(ctx, ev)
		case chain.EvEligibilityAssessed:
			o.onEligibilityAssessed(ev)
		case chain.EvApplicationApproved:
			o.onApplicationApproved(ev)
		case chain.EvApplicationRejected:
			o.onApplicationRejected(ev)
		case chain.EvPaymentCompleted:
			o.onPaymentCompleted(ev)
		}
	}
}

// onSubsidyCampaignClosed reacts to SUB_CAMPAIGN_CLOSED: once the ΕΑΕ submission
// window closes, it sweeps every SUBMITTED application of that year and runs the
// completeness check on each, which unblocks the parallel AADE/Regional validations.
// Validations now start ONLY after the deadline — never on submit — so farmers can
// freely edit their ΕΑΕ (UpdateApplication) while the window is open, exactly like
// the entitlement flow (see aade/main.go's entitlementHandler).
func (o *Orchestrator) onSubsidyCampaignClosed(ev *client.ChaincodeEvent) {
	var camp chain.SubsidyCampaignEvent
	if !svc.Unmarshal(ev, &camp) {
		return
	}
	apps := o.sweepSubmittedApplications(camp.Year)
	o.s.Log.Step("SUB_CAMPAIGN_CLOSED %d · validating completeness of %d submitted applications", camp.Year, len(apps))
	for _, appID := range apps {
		_, err := o.s.Conn.Submit(config.SubsidyCC, "ApplicationContract:ValidateCompleteness", appID)
		o.s.Report("ValidateCompleteness "+svc.Short(appID), "", err)
	}
}

// sweepSubmittedApplications lists all SUBMITTED ΕΑΕ applications for a submission
// year via the subsidy-chaincode rich query, returning their applicationIds.
func (o *Orchestrator) sweepSubmittedApplications(year int) []string {
	raw, err := o.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", "SUBMITTED")
	if err != nil {
		o.s.Log.Warn("sweep: list SUBMITTED applications failed: %v", err)
		return nil
	}
	var rows []struct {
		Value chain.SubsidyApplicationView `json:"value"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		o.s.Log.Warn("sweep: decode applications failed: %v", err)
		return nil
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Value.SubmissionYear == year {
			out = append(out, r.Value.ApplicationID)
		}
	}
	return out
}

// onRegionalLandValidated runs the ΛΠΙΣ cross-check for the ΕΑΕ and writes the
// final LAND validation (LAND_VALIDATED).
func (o *Orchestrator) onRegionalLandValidated(ev *client.ChaincodeEvent) {
	var p chain.RegionalLandValidated
	if !svc.Unmarshal(ev, &p) {
		return
	}
	res, err := o.crossCheckSubsidy(p.FarmerID)
	if err != nil {
		o.s.Log.Error("ΛΠΙΣ unreachable for ΑΦΜ %s: %v — NOT validating land for %s",
			p.FarmerID, err, svc.Short(p.ApplicationID))
		return
	}
	// Use the DECLARED, regionally-verified area (p.ValidatedHa/p.HectareDiffPct — scoped
	// to the parcels this ΕΑΕ claims) rather than the national ΛΠΙΣ AFM-total. The ΛΠΙΣ
	// cross-check still gives the authoritative APPROVED/REJECTED, but the area & the
	// hectare-difference penalty follow what was declared for this application.
	o.s.Log.Step("REGIONAL_LAND_VALIDATED %s · ΛΠΙΣ cross-check → %s · declared/verified %.2f ha (diff %.1f%%)",
		svc.Short(p.ApplicationID), res.Status, p.ValidatedHa, p.HectareDiffPct*100)

	input := chain.LandValidationInput{
		ApplicationID:  p.ApplicationID,
		FarmerID:       p.FarmerID,
		Status:         res.Status,
		ValidatedHa:    p.ValidatedHa,
		HectareDiffPct: p.HectareDiffPct,
		RejectionCode:  res.RejectionCode,
	}
	_, err = o.s.Conn.Submit(config.SubsidyCC,
		"ValidationContract:RecordLPISValidation", svc.JSONString(input))
	o.s.Report("RecordLPISValidation "+svc.Short(p.ApplicationID), res.Status, err)
}

// tryCollectValidations collects the authority validations once BOTH the tax and
// land validations are present on the application.
func (o *Orchestrator) tryCollectValidations(ev *client.ChaincodeEvent) {
	var appID string
	switch ev.EventName {
	case chain.EvTaxValidated:
		var p chain.TaxValidated
		if !svc.Unmarshal(ev, &p) {
			return
		}
		appID = p.ApplicationID
	case chain.EvLandValidated:
		var p chain.LandValidated
		if !svc.Unmarshal(ev, &p) {
			return
		}
		appID = p.ApplicationID
	default:
		return
	}

	app, err := o.queryApplication(appID)
	if err != nil {
		o.s.Log.Debug("tryCollect: %v", err)
		return
	}
	// Gate only on status: the TAX/LAND validations no longer write forward-references
	// onto the application (that caused an MVCC conflict between the parallel writers).
	// CollectAuthorityValidations reads the TAX/LAND keys directly and self-guards,
	// returning a benign error until both are present.
	if app.Status != chain.AppUnderValidation {
		o.s.Log.Debug("application %s not collectable (status=%s)", svc.Short(appID), app.Status)
		return
	}

	o.s.Log.Step("application %s · %s → attempting to collect authority validations", svc.Short(appID), ev.EventName)
	_, err = o.s.Conn.Submit(config.SubsidyCC,
		"ValidationContract:CollectAuthorityValidations", appID)
	o.s.Report("CollectAuthorityValidations "+svc.Short(appID), "", err)
}

// onAllValidationsComplete waits for the farmer's entitlements to be issued (the
// cross-flow coordination gate), then assesses eligibility.
func (o *Orchestrator) onAllValidationsComplete(ctx context.Context, ev *client.ChaincodeEvent) {
	var raw struct {
		ApplicationID string `json:"applicationId"`
		FarmerID      string `json:"farmerId"`
	}
	if !svc.Unmarshal(ev, &raw) {
		return
	}
	app, err := o.queryApplication(raw.ApplicationID)
	if err != nil {
		o.s.Log.Error("cannot read application %s: %v", svc.Short(raw.ApplicationID), err)
		return
	}

	o.awaitEntitlements(ctx, app.FarmerID, app.KAPPeriod)

	o.s.Log.Step("ALL_VALIDATIONS_COMPLETE %s · assessing eligibility (BES + KAP penalty)", svc.Short(raw.ApplicationID))
	_, err = o.s.Conn.Submit(config.SubsidyCC,
		"EligibilityContract:AssessEligibility", raw.ApplicationID)
	o.s.Report("AssessEligibility "+svc.Short(raw.ApplicationID), "", err)
}

// onEligibilityAssessed finalises the approval decision, escalating to the
// Ministry (dual endorsement) when the assessment requires it.
func (o *Orchestrator) onEligibilityAssessed(ev *client.ChaincodeEvent) {
	var p chain.EligibilityAssessed
	if !svc.Unmarshal(ev, &p) {
		return
	}

	decision := "APPROVED"
	if p.Excluded {
		decision = "REJECTED"
	}

	// Escalated (high-value) cases are a human decision point: unless auto-approval
	// is explicitly enabled, leave the application at ELIGIBILITY_ASSESSED so an
	// OPEKEPE officer approves/rejects it from the portal (Ministry co-endorses).
	// Excluded cases are always REJECTED deterministically, so they are never held.
	if p.RequiresEscalation && !p.Excluded && !o.autoApproveEscalated {
		o.s.Log.Step("ELIGIBILITY_ASSESSED %s · €%.2f · ESCALATED → awaiting MANUAL OPEKEPE+Ministry decision (portal «Εκκρεμότητες»)",
			svc.Short(p.ApplicationID), p.FinalAmount)
		return
	}

	var endorsers []string
	tag := "OPEKEPE only"
	if p.RequiresEscalation {
		endorsers = o.dualEndorse
		tag = "OPEKEPE+Ministry (escalated)"
	}
	o.s.Log.Step("ELIGIBILITY_ASSESSED %s · €%.2f · decision=%s · endorsement=%s",
		svc.Short(p.ApplicationID), p.FinalAmount, decision, tag)

	_, err := o.s.Conn.SubmitOpts(config.SubsidyCC,
		"ApprovalContract:FinalizeApprovalDecision", nil, endorsers, p.ApplicationID, decision)
	o.s.Report("FinalizeApprovalDecision "+svc.Short(p.ApplicationID), decision, err)
}

// onApplicationApproved issues the payment order. The order carries only the ΑΦΜ
// + amount — no IBAN. The Bank resolves the farmer's account from its own Core
// Banking system (bank-db) by ΑΦΜ when it executes, so OPEKEPE never holds or
// forwards bank details (data sovereignty).
func (o *Orchestrator) onApplicationApproved(ev *client.ChaincodeEvent) {
	var p chain.ApplicationApproved
	if !svc.Unmarshal(ev, &p) {
		return
	}
	o.s.Log.Step("APPLICATION_APPROVED %s · €%.2f (escalated=%v) · issuing payment order",
		svc.Short(p.ApplicationID), p.ApprovedAmount, p.WasEscalated)

	// An escalated application's key was locked with AND(OpekepeMSP, MinistryMSP) at
	// AssessEligibility. FinalizeApprovalDecision resets that lock, but the gateway's
	// view of the key-level policy can lag a moment behind the commit — so this
	// immediately-following IssuePaymentOrder must still be co-endorsed by the Ministry
	// to satisfy the (possibly still-active) AND policy. Once the reset has propagated
	// the extra endorser is harmless (the default OR policy is satisfied too).
	var endorsers []string
	if p.WasEscalated {
		endorsers = o.dualEndorse
	}
	_, err := o.s.Conn.SubmitOpts(config.SubsidyCC,
		"PaymentContract:IssuePaymentOrder", nil, endorsers, p.ApplicationID)
	o.s.Report("IssuePaymentOrder "+svc.Short(p.ApplicationID), "", err)
}

func (o *Orchestrator) onApplicationRejected(ev *client.ChaincodeEvent) {
	var p chain.ApplicationRejected
	if !svc.Unmarshal(ev, &p) {
		return
	}
	o.s.Log.Info("✗ APPLICATION_REJECTED %s · ΑΦΜ %s · %s — %s",
		svc.Short(p.ApplicationID), p.FarmerID, p.RejectionCode, p.RejectionReason)
}

// onPaymentCompleted notifies the farmer in real time once the bank has
// recorded a successful transfer (PaymentContract:RecordPaymentExecution).
// The email intentionally omits the amount — see mail.SendPaymentExecuted.
func (o *Orchestrator) onPaymentCompleted(ev *client.ChaincodeEvent) {
	var p chain.PaymentCompleted
	if !svc.Unmarshal(ev, &p) {
		return
	}
	o.s.Log.Step("✓ PAYMENT_COMPLETED %s · ΑΦΜ %s · ref %s",
		svc.Short(p.ApplicationID), p.FarmerID, p.TransactionRef)

	if to := o.farmerEmail(p.FarmerID); to != "" {
		if err := mail.SendPaymentExecuted(o.mail, to, p.FarmerID, p.ApplicationID,
			p.TransactionRef, o.portal); err != nil {
			o.s.Log.Warn("payment-executed email failed for %s: %v", p.FarmerID, err)
		}
	}
}

// ── helpers ──────────────────────────────────────────────────────────────────

// awaitEntitlements blocks until the farmer's entitlements are issued, the
// entitlement request is known-rejected, or the wait budget is exhausted.
func (o *Orchestrator) awaitEntitlements(ctx context.Context, farmerID, kapPeriod string) {
	deadline := time.Now().Add(o.entWait)
	logged := false
	for {
		if o.coord.IsRejected(farmerID, kapPeriod) {
			o.s.Log.Info("entitlements for %s/%s will not be issued (rejected) — assessing anyway", farmerID, kapPeriod)
			return
		}
		if o.coord.IsReady(farmerID, kapPeriod) {
			return
		}
		if sum := o.queryEntitlementSummary(farmerID, kapPeriod); sum != nil && sum.ActiveCount > 0 {
			o.coord.MarkReady(farmerID, kapPeriod)
			return
		}
		if time.Now().After(deadline) {
			o.s.Log.Warn("timed out waiting for entitlements of %s/%s — assessing anyway", farmerID, kapPeriod)
			return
		}
		if !logged {
			o.s.Log.Info("waiting for entitlement issuance of %s/%s before eligibility assessment …", farmerID, kapPeriod)
			logged = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

func (o *Orchestrator) queryApplication(appID string) (*chain.SubsidyApplicationView, error) {
	raw, err := o.s.Conn.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", appID)
	if err != nil {
		return nil, err
	}
	var v chain.SubsidyApplicationView
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func (o *Orchestrator) queryEntitlementSummary(farmerID, kapPeriod string) *chain.EntitlementSummaryView {
	raw, err := o.s.Conn.Evaluate(config.EntitlementCC,
		"EntitlementQueryContract:GetFarmerEntitlements", farmerID, kapPeriod)
	if err != nil {
		return nil // no entitlements yet (chaincode returns an error when absent)
	}
	var v chain.EntitlementSummaryView
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return &v
}
