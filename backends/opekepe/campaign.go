package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"time"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
)

// ── Auto-close scheduler (the off-chain "waker" of the hybrid deadline model) ──
//
// Fabric chaincode has no timer: it only runs when a transaction is submitted. This
// ticker is that trigger — every OPEKEPE_CAMPAIGN_POLL seconds it checks the active
// campaigns and, when the wall clock has passed a deadline, submits Close*. The cron
// has NO authority: the chaincode re-validates TxTimestamp >= deadline, so it can never
// close early. Idempotent (an already-CLOSED campaign returns a benign error).
//
// The same ticker drives the reconciler (reconcile.go), for the same reason: a
// ledger step that no event will ever re-trigger needs a clock behind it.

// RunCampaignScheduler blocks until ctx is cancelled, auto-closing due campaigns
// and re-driving ledger steps that are owed but did not happen.
func (o *Orchestrator) RunCampaignScheduler(ctx context.Context) {
	interval := 60 * time.Second
	if v := os.Getenv("OPEKEPE_CAMPAIGN_POLL"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			interval = time.Duration(n) * time.Second
		}
	}
	kap := config.DefaultKAPPeriod
	if v := os.Getenv("OPEKEPE_KAP_PERIOD"); v != "" {
		kap = v
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	o.s.Log.Info("campaign auto-close scheduler + reconciler running · poll %s · kap %s · grace %s",
		interval, kap, reconcileGraceFromEnv())
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			o.sweepEntitlementCampaign(kap)
			o.sweepSubsidyCampaign(time.Now().UTC().Year())
			o.reconcile(kap, time.Now().UTC().Year())
		}
	}
}

func (o *Orchestrator) sweepEntitlementCampaign(kap string) {
	raw, err := o.s.Conn.Evaluate(config.EntitlementCC, "EntitlementCampaignContract:GetEntitlementCampaign", kap)
	if err != nil {
		return // no campaign open yet — nothing to close
	}
	var camp chain.EntitlementCampaignView
	if err := json.Unmarshal(raw, &camp); err != nil {
		return
	}
	if camp.Status != "OPEN" || !deadlinePassed(camp.Deadline) {
		return
	}
	if _, err := o.s.Conn.Submit(config.EntitlementCC, "EntitlementCampaignContract:CloseEntitlementCampaign", kap); err != nil {
		o.s.Log.Debug("auto-close entitlement campaign %s: %v", kap, err) // benign on race/already-closed
		return
	}
	o.s.Log.Step("⏰ entitlement campaign %s auto-closed (deadline %s passed) → verifications begin", kap, camp.Deadline)
}

func (o *Orchestrator) sweepSubsidyCampaign(year int) {
	ys := strconv.Itoa(year)
	raw, err := o.s.Conn.Evaluate(config.SubsidyCC, "SubsidyCampaignContract:GetSubsidyCampaign", ys)
	if err != nil {
		return
	}
	var camp chain.SubsidyCampaignView
	if err := json.Unmarshal(raw, &camp); err != nil {
		return
	}
	if camp.Status != "OPEN" || !deadlinePassed(camp.Deadline) {
		return
	}
	if _, err := o.s.Conn.Submit(config.SubsidyCC, "SubsidyCampaignContract:CloseSubsidyCampaign", ys); err != nil {
		o.s.Log.Debug("auto-close subsidy campaign %d: %v", year, err)
		return
	}
	o.s.Log.Step("⏰ ΕΑΕ campaign %d auto-closed (deadline %s passed)", year, camp.Deadline)
}

// deadlinePassed reports whether wall-clock now is past an RFC3339 deadline. Only a
// hint for whether to ATTEMPT the close — the chaincode is the authority.
func deadlinePassed(deadlineRFC3339 string) bool {
	dl, err := time.Parse(time.RFC3339, deadlineRFC3339)
	if err != nil {
		return false
	}
	return time.Now().UTC().After(dl)
}

// ── Admin campaign controls (opekepe-portal + seed) ───────────────────────────

// campaignReq is the shared body for the open endpoints. Deadline resolution order:
// explicit RFC3339 `deadline` → now+`seconds` (short showcase windows) → now+`days`
// (default 21 = ~3 weeks).
type campaignReq struct {
	KAPPeriod string `json:"kapPeriod,omitempty"`
	Year      int    `json:"year,omitempty"`
	Deadline  string `json:"deadline,omitempty"`
	Seconds   int    `json:"seconds,omitempty"`
	Days      int    `json:"days,omitempty"`
}

// resolveDeadline computes the RFC3339 deadline from the request.
func (c campaignReq) resolveDeadline() string {
	if c.Deadline != "" {
		return c.Deadline
	}
	now := time.Now().UTC()
	switch {
	case c.Seconds > 0:
		return now.Add(time.Duration(c.Seconds) * time.Second).Format(time.RFC3339)
	case c.Days > 0:
		return now.Add(time.Duration(c.Days) * 24 * time.Hour).Format(time.RFC3339)
	default:
		return now.Add(21 * 24 * time.Hour).Format(time.RFC3339) // 3 εβδομάδες
	}
}

func readCampaignReq(w http.ResponseWriter, r *http.Request) (campaignReq, bool) {
	var req campaignReq
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return req, false
	}
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return req, false
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			httpapi.WriteErr(w, http.StatusBadRequest, "invalid body: "+err.Error())
			return req, false
		}
	}
	return req, true
}

// POST /api/admin/campaign/entitlement/open — dual-control (OPEKEPE+Ministry).
func (a *API) openEntitlementCampaign(w http.ResponseWriter, r *http.Request) {
	req, ok := readCampaignReq(w, r)
	if !ok {
		return
	}
	if req.KAPPeriod == "" {
		req.KAPPeriod = config.DefaultKAPPeriod
	}
	endorsers := []string{"OpekepeMSP", "MinistryMSP"}
	if _, err := a.s.Conn.SubmitOpts(config.EntitlementCC,
		"EntitlementCampaignContract:OpenEntitlementCampaign", nil, endorsers, req.KAPPeriod, req.resolveDeadline()); err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"result": "opened", "kapPeriod": req.KAPPeriod, "deadline": req.resolveDeadline()})
}

// POST /api/admin/campaign/entitlement/close — OpekepeMSP (manual override; passes
// only after the deadline, same as the auto-close).
func (a *API) closeEntitlementCampaign(w http.ResponseWriter, r *http.Request) {
	req, ok := readCampaignReq(w, r)
	if !ok {
		return
	}
	if req.KAPPeriod == "" {
		req.KAPPeriod = config.DefaultKAPPeriod
	}
	if _, err := a.s.Conn.Submit(config.EntitlementCC,
		"EntitlementCampaignContract:CloseEntitlementCampaign", req.KAPPeriod); err != nil {
		httpapi.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"result": "closed", "kapPeriod": req.KAPPeriod})
}

// POST /api/admin/campaign/entitlement/force-close — governance override
// (dual-control OPEKEPE+Ministry): close a window regardless of its deadline.
func (a *API) forceCloseEntitlementCampaign(w http.ResponseWriter, r *http.Request) {
	req, ok := readCampaignReq(w, r)
	if !ok {
		return
	}
	if req.KAPPeriod == "" {
		req.KAPPeriod = config.DefaultKAPPeriod
	}
	endorsers := []string{"OpekepeMSP", "MinistryMSP"}
	if _, err := a.s.Conn.SubmitOpts(config.EntitlementCC,
		"EntitlementCampaignContract:ForceCloseEntitlementCampaign", nil, endorsers, req.KAPPeriod); err != nil {
		httpapi.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"result": "force-closed", "kapPeriod": req.KAPPeriod})
}

// POST /api/admin/campaign/subsidy/force-close — governance override.
func (a *API) forceCloseSubsidyCampaign(w http.ResponseWriter, r *http.Request) {
	req, ok := readCampaignReq(w, r)
	if !ok {
		return
	}
	if req.Year <= 0 {
		req.Year = time.Now().UTC().Year()
	}
	endorsers := []string{"OpekepeMSP", "MinistryMSP"}
	if _, err := a.s.Conn.SubmitOpts(config.SubsidyCC,
		"SubsidyCampaignContract:ForceCloseSubsidyCampaign", nil, endorsers, strconv.Itoa(req.Year)); err != nil {
		httpapi.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"result": "force-closed", "year": req.Year})
}

// POST /api/admin/campaign/subsidy/open — OpekepeMSP.
func (a *API) openSubsidyCampaign(w http.ResponseWriter, r *http.Request) {
	req, ok := readCampaignReq(w, r)
	if !ok {
		return
	}
	if req.Year <= 0 {
		req.Year = time.Now().UTC().Year()
	}
	if _, err := a.s.Conn.Submit(config.SubsidyCC,
		"SubsidyCampaignContract:OpenSubsidyCampaign", strconv.Itoa(req.Year), req.resolveDeadline()); err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"result": "opened", "year": req.Year, "deadline": req.resolveDeadline()})
}

// POST /api/admin/campaign/subsidy/close — OpekepeMSP.
func (a *API) closeSubsidyCampaign(w http.ResponseWriter, r *http.Request) {
	req, ok := readCampaignReq(w, r)
	if !ok {
		return
	}
	if req.Year <= 0 {
		req.Year = time.Now().UTC().Year()
	}
	if _, err := a.s.Conn.Submit(config.SubsidyCC,
		"SubsidyCampaignContract:CloseSubsidyCampaign", strconv.Itoa(req.Year)); err != nil {
		httpapi.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"result": "closed", "year": req.Year})
}
