package main

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/svc"
)

// ── Reconciler: the backstop under the event-driven pipeline ──────────────────
//
// Everything after the submission deadline is driven by chaincode events: the
// orchestrator sees NATIONAL_ALLOCATION_APPROVED and issues the entitlements,
// sees APPLICATION_APPROVED and issues the payment order. An event is delivered
// once. If the transaction it triggers does not make it onto the ledger, nothing
// ever tries again — and the farmer's portal sits on "η αίτησή σας εξετάζεται"
// forever, because that screen is simply "no entitlements exist yet".
//
// That is not hypothetical. It is exactly how three farmers with large holdings
// were left stranded: their IssueEntitlements is co-endorsed by the Ministry,
// whose peer had not yet committed the block carrying the allocation, so it
// refused the proposal on state it was about to have (fabric.staleEndorsement
// now retries that, in seconds). But a fast retry only narrows the window — it
// cannot close it, and it does nothing at all for the other ways a step can be
// lost: the backend restarting between the event and the submit, the gateway
// timing out, the orderer being briefly unavailable, an event stream that
// resumes past a checkpoint.
//
// So the ledger itself is the work queue. Both flows have linear status models,
// which makes "owed" a property of the state and not of any message: a request
// at ALLOCATED owes its issuance, an application at APPROVED owes its payment
// order. This sweep re-drives them. The chaincode guards make every re-drive a
// no-op once the step has happened, so it is safe to run forever.

// reconcileGrace is how long a state must have been owed before the sweep acts
// on it. The live event path (with its own retries) owns the first attempt; the
// sweep only picks up what that path demonstrably failed to finish, so the two
// never race for the same transaction.
const reconcileGrace = 90 * time.Second

func reconcileGraceFromEnv() time.Duration {
	if v := os.Getenv("OPEKEPE_RECONCILE_GRACE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	return reconcileGrace
}

// reconcile re-drives every ledger step that is owed but did not happen.
func (o *Orchestrator) reconcile(kap string, year int) {
	grace := reconcileGraceFromEnv()
	o.reconcileEntitlementIssuance(kap, grace)
	o.reconcilePaymentOrders(year, grace)
}

// reconcileEntitlementIssuance issues the entitlements of every request left at
// ALLOCATED. The Ministry has approved the national allocation and the count is
// already on the ledger (ENT_ALLOC::{requestId}); only the issuance transaction
// is missing, and it is the one thing standing between the farmer and their
// δικαιώματα.
func (o *Orchestrator) reconcileEntitlementIssuance(kap string, grace time.Duration) {
	raw, err := o.s.Conn.Evaluate(config.EntitlementCC,
		"EntitlementQueryContract:QueryEntitlementRequests", "ALLOCATED")
	if err != nil {
		o.s.Log.Warn("reconcile: list ALLOCATED entitlement requests failed: %v", err)
		return
	}
	var docs []chain.EntitlementRequestDoc
	if err := json.Unmarshal(raw, &docs); err != nil {
		o.s.Log.Warn("reconcile: decode entitlement requests failed: %v", err)
		return
	}
	for _, d := range docs {
		if d.KAPPeriod != kap || !olderThan(d.UpdatedAt, grace) {
			continue
		}
		o.s.Log.Warn("⟳ reconcile · entitlement request %s stuck at ALLOCATED since %s — re-issuing",
			d.RequestID, d.UpdatedAt)
		_, err := o.s.Conn.SubmitOpts(config.EntitlementCC,
			"EntitlementIssuanceContract:IssueEntitlements", nil, o.dualEndorse, d.RequestID)
		o.s.Report("reconcile IssueEntitlements "+d.RequestID, "", err)
	}
}

// reconcilePaymentOrders issues the payment order of every ΕΑΕ left at APPROVED.
// The decision is final and on the ledger; the money order that follows it is
// what went missing. Escalated applications are the exposed ones — their order
// is co-endorsed by the Ministry, so they carry the same cross-machine race as
// the entitlement issuance above.
func (o *Orchestrator) reconcilePaymentOrders(year int, grace time.Duration) {
	raw, err := o.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", "APPROVED")
	if err != nil {
		o.s.Log.Warn("reconcile: list APPROVED applications failed: %v", err)
		return
	}
	var rows []struct {
		Value chain.SubsidyApplicationView `json:"value"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		o.s.Log.Warn("reconcile: decode applications failed: %v", err)
		return
	}
	for _, r := range rows {
		app := r.Value
		if app.SubmissionYear != year || !olderThan(app.UpdatedAt, grace) {
			continue
		}
		// Ask the ledger whether this application needs the Ministry alongside us,
		// exactly as the manual portal decision does. On a query failure fall back
		// to co-endorsement: an extra endorser satisfies the default OR policy too,
		// so over-asking costs a round trip, while under-asking loses the money order.
		var endorsers []string
		if escalated, qerr := o.requiresEscalation(app.ApplicationID); qerr != nil || escalated {
			endorsers = o.dualEndorse
		}
		o.s.Log.Warn("⟳ reconcile · application %s stuck at APPROVED since %s — re-issuing payment order",
			svc.Short(app.ApplicationID), app.UpdatedAt)
		_, err := o.s.Conn.SubmitOpts(config.SubsidyCC,
			"PaymentContract:IssuePaymentOrder", nil, endorsers, app.ApplicationID)
		o.s.Report("reconcile IssuePaymentOrder "+svc.Short(app.ApplicationID), "", err)
	}
}

// requiresEscalation reports whether an application's eligibility assessment put
// it above the national escalation threshold (query-only, no state written).
func (o *Orchestrator) requiresEscalation(appID string) (bool, error) {
	raw, err := o.s.Conn.Evaluate(config.SubsidyCC, "ApprovalContract:EvaluateApprovalPolicy", appID)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(raw)) == "true", nil
}

// olderThan reports whether an RFC3339 ledger timestamp is at least d in the
// past. An unparseable or absent timestamp counts as old: a record we cannot
// date is one no live handler is plausibly still working on, and leaving it
// stuck forever is the worse failure.
func olderThan(rfc3339 string, d time.Duration) bool {
	ts, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return true
	}
	return time.Since(ts) >= d
}
