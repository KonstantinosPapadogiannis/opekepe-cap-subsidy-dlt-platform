package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/regclient"
	"opekepe/backends/internal/svc"
)

// API adds the OPEKEPE-only admin/seed routes on top of the shared
// read-only surface (internal/httpapi). Reads are the shared surface; writes stay
// here, as they are the orchestrator's job.
type API struct {
	s  *svc.Service
	bo backoffice // ΟΠΕΚΕΠΕ's own ΛΠΙΣ + registration records
	fa *farmerAPI // self-custody αγρότες (FarmersMSP): enroll proxy + offline signing
	rs *registrationService
}

// NewAPI builds the OPEKEPE REST extras. The farmer self-custody surface is
// best-effort: if its gateway can't initialise (e.g. FarmersMSP crypto not yet
// generated) the rest of the API still serves and those routes are simply absent.
func NewAPI(s *svc.Service, bo backoffice) *API {
	a := &API{s: s, bo: bo, rs: newRegistrationService(s, bo)}
	// onEnrolled runs immediately after a certificate is issued, and it is what
	// CLOSES the enrolment window: approved → enrolled (onboarding_guard.go). Every
	// early return below must still reach markEnrolled, or the window stays open and
	// the same email code issues a second identity later.
	onEnrolled := func(afm string) {
		if a.rs == nil {
			return
		}
		ctx := context.Background()
		reg, err := a.rs.bo.registrationByAFM(ctx, afm)
		// Πρώτη εγγραφή ή ανάκτηση χαμένου wallet;
		//
		// Η διάκριση ΔΕΝ γίνεται πια από το status. Παλιότερα «status == enrolled»
		// σήμαινε ανάκτηση — αλλά τώρα το enrolled είναι ακριβώς η κατάσταση στην
		// οποία ΔΕΝ εκδίδεται πιστοποιητικό, οπότε αυτό το branch δεν θα ξαναγινόταν
		// ποτέ αληθές. Η ανάκτηση ξαναφέρνει τη γραμμή σε `approved` (recovery.go),
		// και το μόνο ίχνος που ξεχωρίζει τις δύο περιπτώσεις είναι το enrolled_at:
		// συμπληρωμένο σημαίνει «αυτό το ΑΦΜ έχει ξαναβγάλει ταυτότητα», που είναι
		// ακριβώς ο ορισμός της ανάκτησης.
		if err == nil && reg != nil && reg.EnrolledAt != nil {
			if _, err := s.Conn.Submit(config.EntitlementCC, "FarmerContract:ReactivateFarmer", afm); err != nil &&
				!strings.Contains(err.Error(), "already active") {
				s.Log.Warn("reactivate-on-recovery failed for %s: %v", afm, err)
			}
		}
		// Το κλείσιμο του παραθύρου δεν είναι πια «τακτοποίηση κατάστασης» αλλά μέτρο
		// ασφαλείας, οπότε η αποτυχία του πρέπει να ΦΑΙΝΕΤΑΙ: αν δεν κλείσει, ο
		// κωδικός του email παραμένει εκδοτικός.
		if err := a.rs.bo.markEnrolled(ctx, afm); err != nil {
			s.Log.Error("ΤΟ ΠΑΡΑΘΥΡΟ ΕΓΓΡΑΦΗΣ ΤΟΥ ΑΦΜ %s ΔΕΝ ΕΚΛΕΙΣΕ: %v", afm, err)
			s.Log.Error("  ο κωδικός του email παραμένει εκδοτικός μέχρι να διορθωθεί η κατάσταση στο μητρώο")
		}
	}
	if fa, err := newFarmerAPIWithCallback(s, registryEnrolmentGuard{bo: bo}, onEnrolled); err != nil {
		s.Log.Error("farmer self-custody gateway disabled: %v", err)
	} else {
		a.fa = fa
	}
	return a
}

// Serve starts the shared read API plus OPEKEPE's admin extras and its two write
// actions (approve/reject) on the same port. These write hooks are mounted ONLY
// here — the chaincode enforces that only OpekepeMSP may finalise a decision, and
// only OPEKEPE's portal exposes the buttons.
func (a *API) Serve(ctx context.Context) {
	srv := httpapi.New(a.s.Conn, a.s.Events, a.s.Log, a.s.Key)
	// /ready must mean "this authority can actually be consulted", not merely
	// "the process is alive" — so it asks the ΛΠΙΣ/registration registry too.
	srv.OnRegistryReady(a.bo.reg.Ready)
	srv.OnApproveApplication(a.approveApplication)
	srv.OnRejectApplication(a.rejectApplication)
	srv.Serve(ctx, a.registerAdmin)
}

// approveApplication finalises an APPROVED decision for an application that is
// waiting at ELIGIBILITY_ASSESSED (the "Εκκρεμότητες" queue). It mirrors the
// orchestrator's endorsement logic: high-value cases were locked with
// AND(OpekepeMSP, MinistryMSP) at assessment time, so the write is submitted with
// Ministry co-endorsement gathered automatically by the gateway.
func (a *API) approveApplication(id string) (map[string]any, error) {
	return a.finalizeDecision(id, "APPROVED")
}

// rejectApplication finalises a REJECTED decision. The caller-supplied reason is
// audit context only — the formal rejection code is derived on-chain from the
// validations + eligibility assessment.
func (a *API) rejectApplication(id, reason string) (map[string]any, error) {
	res, err := a.finalizeDecision(id, "REJECTED")
	if err == nil && reason != "" {
		res["reason"] = reason
	}
	return res, err
}

// finalizeDecision submits ApprovalContract:FinalizeApprovalDecision, choosing
// dual (OPEKEPE+Ministry) endorsement when the application requires escalation.
func (a *API) finalizeDecision(id, decision string) (map[string]any, error) {
	var endorsers []string
	escalated := false
	// EvaluateApprovalPolicy is query-only; a non-nil error here just means the
	// eligibility assessment is absent, in which case FinalizeApprovalDecision
	// will return the precise state error to the caller.
	if raw, err := a.s.Conn.Evaluate(config.SubsidyCC,
		"ApprovalContract:EvaluateApprovalPolicy", id); err == nil {
		if strings.TrimSpace(string(raw)) == "true" {
			escalated = true
			endorsers = []string{"OpekepeMSP", "MinistryMSP"}
		}
	}

	if _, err := a.s.Conn.SubmitOpts(config.SubsidyCC,
		"ApprovalContract:FinalizeApprovalDecision", nil, endorsers, id, decision); err != nil {
		return nil, err
	}
	a.s.Log.Step("MANUAL DECISION %s · %s · endorsement=%s",
		svc.Short(id), decision, endorsementTag(escalated))
	return map[string]any{
		"applicationId": id,
		"decision":      decision,
		"escalated":     escalated,
	}, nil
}

func endorsementTag(escalated bool) string {
	if escalated {
		return "OPEKEPE+Ministry (escalated)"
	}
	return "OPEKEPE only"
}

// registerAdmin mounts the OPEKEPE-specific (write / orchestrator) routes.
func (a *API) registerAdmin(mux *http.ServeMux) {
	mux.HandleFunc("/api/policy", a.getPolicy)
	mux.HandleFunc("/api/admin/policy/update", a.updatePolicy)
	mux.HandleFunc("/api/admin/seed/policy", a.seedPolicy)
	mux.HandleFunc("/api/admin/seed/farmer", a.seedFarmer)
	mux.HandleFunc("/api/admin/seed/entitlement-request", a.seedEntitlementRequest)
	mux.HandleFunc("/api/admin/seed/application", a.seedApplication)
	// Campaign (submission window) controls — opekepe-portal + seed.
	mux.HandleFunc("/api/admin/campaign/entitlement/open", a.openEntitlementCampaign)
	mux.HandleFunc("/api/admin/campaign/entitlement/close", a.closeEntitlementCampaign)
	mux.HandleFunc("/api/admin/campaign/entitlement/force-close", a.forceCloseEntitlementCampaign)
	mux.HandleFunc("/api/admin/campaign/subsidy/open", a.openSubsidyCampaign)
	mux.HandleFunc("/api/admin/campaign/subsidy/close", a.closeSubsidyCampaign)
	mux.HandleFunc("/api/admin/campaign/subsidy/force-close", a.forceCloseSubsidyCampaign)
	mux.HandleFunc("/api/admin/lpis-registry", a.provisionLPIS)
	if a.fa != nil {
		a.fa.register(mux)
	}
	if a.rs != nil {
		a.rs.register(mux)
		a.rs.registerAdmin(mux)
	}
}

// POST /api/admin/lpis-registry — provision a farmer's national ΛΠΙΣ figures
// (both views). The "real" onboarding path: OPEKEPE staff record the official
// hectares in the ΛΠΙΣ that the cross-check will confirm.
func (a *API) provisionLPIS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !httpapi.RequireActor(w, r) {
		return
	}
	raw, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "could not read body")
		return
	}
	var rec LPISRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "invalid ΛΠΙΣ record: "+err.Error())
		return
	}
	rec.AFM = strings.TrimSpace(rec.AFM)
	if rec.AFM == "" {
		httpapi.WriteErr(w, http.StatusBadRequest, "afm is required")
		return
	}
	out, err := a.bo.provisionLPIS(r.Context(), rec)
	if err != nil {
		status := http.StatusBadGateway
		var apiErr *regclient.APIError
		if errors.As(err, &apiErr) {
			status = apiErr.Status
		}
		httpapi.WriteErr(w, status, "provision failed: "+err.Error())
		return
	}
	a.s.Log.Info("ΛΠΙΣ registry provisioned ΑΦΜ %s (%.2f ha)", rec.AFM, rec.OfficialHa)
	httpapi.WriteJSON(w, http.StatusOK, out)
}

// ── Seed endpoints (POST) ────────────────────────────────────────────────────

// POST /api/admin/seed/policy — body: full policy JSON
func (a *API) seedPolicy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	endorsers := []string{"OpekepeMSP", "MinistryMSP"}
	_, err = a.s.Conn.SubmitOpts(config.PolicyCC,
		"PolicyContract:CreatePolicy", nil, endorsers, string(body))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "policy created"})
}

// GET /api/policy — the currently active ΚΑΠ EligibilityPolicy (read-only query,
// no endorsement). Returns the raw ledger JSON so the portal can render it as-is.
func (a *API) getPolicy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	raw, err := a.s.Conn.Evaluate(config.PolicyCC, "PolicyContract:GetActivePolicy")
	if err != nil {
		// No active policy yet is a valid, non-error state for the UI.
		httpapi.WriteErr(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw) // #nosec G705 -- served as application/json, not HTML
}

// POST /api/admin/policy/update — body: full EligibilityPolicy JSON (new version).
// Creates a new policy version and makes it active. Same dual-control as seeding:
// PolicyContract writes require AND(OpekepeMSP, MinistryMSP), so we submit with both
// endorsers and the gateway collects the Ministry co-signature.
func (a *API) updatePolicy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if !httpapi.RequireActor(w, r) {
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	endorsers := []string{"OpekepeMSP", "MinistryMSP"}
	_, err = a.s.Conn.SubmitOpts(config.PolicyCC,
		"PolicyContract:UpdatePolicy", nil, endorsers, string(body))
	// First-ever policy: UpdatePolicy refuses when there is no active version yet —
	// fall back to CreatePolicy so this one endpoint covers both create and change.
	if err != nil && strings.Contains(err.Error(), "no active policy") {
		_, err = a.s.Conn.SubmitOpts(config.PolicyCC,
			"PolicyContract:CreatePolicy", nil, endorsers, string(body))
	}
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "policy updated"})
}

// POST /api/admin/seed/farmer — body: {"farmerId","fabricId","fullName","category","birthYear"}
func (a *API) seedFarmer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.EntitlementCC,
		"FarmerContract:RegisterFarmer", string(body))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "farmer registered"})
}

// POST /api/admin/seed/entitlement-request — body: full SubmitEntitlementRequest JSON
func (a *API) seedEntitlementRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.EntitlementCC,
		"EntitlementRequestContract:SubmitEntitlementRequest", string(body))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "entitlement request submitted"})
}

// POST /api/admin/seed/application — body: full RegisterApplication JSON
func (a *API) seedApplication(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = a.s.Conn.Submit(config.SubsidyCC,
		"ApplicationContract:RegisterApplication", string(body))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "application registered"})
}
