package main

import (
	"context"
	"net/url"

	"opekepe/backends/internal/regclient"
)

// This file is the Ministry connector's view of the National Reserve.
//
// Every method returns an error, and that is the substance of the change: the
// in-process version could not fail, so a reserve database that was down became
// "the reserve says yes" via an in-memory fixture whose capacity was a compile-
// time constant. The State's budget is not something to guess at.

// ReserveSnapshot is the reserve's full position for a ΚΑΠ period.
type ReserveSnapshot struct {
	KAPPeriod        string  `json:"kapPeriod"`
	Capacity         int     `json:"capacity"`
	Consumed         int     `json:"consumed"`
	Remaining        int     `json:"remaining"`
	EntitlementValue float64 `json:"entitlementValue"`
	BonusRate        float64 `json:"bonusRate"`
}

// reserve is the connector's gateway to the Ministry's own reserve service.
type reserve struct {
	reg    *regclient.Client
	period string
}

// snapshot returns capacity/consumed/remaining plus the policy figures.
func (r reserve) snapshot(ctx context.Context) (ReserveSnapshot, error) {
	var out ReserveSnapshot
	if err := r.reg.Get(ctx, "/v1/reserve/"+url.PathEscape(r.period), &out); err != nil {
		return ReserveSnapshot{}, err
	}
	return out, nil
}

// commit draws n entitlements from the reserve for one entitlement request.
//
// The idempotency key is the request id, so a replay of the same chaincode event
// — which happens on every connector reconnect, because svc.listenLoop restarts
// from block 0 when checkpointing is off — debits the reserve exactly once. Before
// this key existed, a Ministry restart silently double-spent the national budget
// for every allocation it had ever seen.
func (r reserve) commit(ctx context.Context, requestID string, n int) (ReserveSnapshot, error) {
	var out ReserveSnapshot
	path := "/v1/reserve/" + url.PathEscape(r.period) + "/commit"
	if err := r.reg.Post(ctx, path, "res:"+requestID, map[string]any{"count": n}, &out); err != nil {
		return ReserveSnapshot{}, err
	}
	return out, nil
}

// configure sets the reserve's parameters on behalf of Ministry staff.
func (r reserve) configure(ctx context.Context, period string, cfg map[string]any) (map[string]any, error) {
	if period == "" {
		period = r.period
	}
	var out map[string]any
	if err := r.reg.Put(ctx, "/v1/reserve/"+url.PathEscape(period), cfg, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ReserveConfig is the Ministry's configuration payload, unchanged from what the
// ministry-portal already posts to /api/admin/reserve.
type ReserveConfig struct {
	KAPPeriod        string  `json:"kapPeriod"`
	Capacity         int     `json:"capacity"`
	EntitlementValue float64 `json:"entitlementValue"`
	BonusRate        float64 `json:"bonusRate"`
	ResetConsumed    bool    `json:"resetConsumed"`
}
