package httpapi

import (
	"encoding/json"
	"net/http"
	"sort"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
)

// This file exposes two derived-but-fully-real ledger views that the portals need
// and that the chaincode does not offer as a single query:
//
//   GET /api/transactions — a blockchain transaction log for the EU Observer, built
//     by walking the on-chain GetHistoryForKey of every application. Every row is a
//     real committed transaction (real txId + timestamp); the human-readable event
//     name and the acting organisation are *derived* from the application status at
//     that version (the ledger history does not carry the committing MSP).
//
//   GET /api/parcels — every declared agricultural parcel across all applications,
//     read from each application's on-chain DeclaredParcels. Used by the Regional
//     portal instead of the previous hardcoded parcel list.
//
// Both reuse aggregateByStatus, so they read the same rich-query results the rest
// of the API already trusts, through this org's own peer/MSP.

// appEnvelope is the rich-query {key,value} wrapper plus the subset of the
// SubsidyApplication we need. The value may arrive either wrapped ({key,value})
// or bare, so both listTransactions and listParcels unmarshal defensively.
type subsidyApp struct {
	ApplicationID  string           `json:"applicationId"`
	FarmerID       string           `json:"farmerId"`
	Status         string           `json:"status"`
	SubmissionYear int              `json:"submissionYear"`
	KAPPeriod      string           `json:"kapPeriod"`
	SubmittedAt    string           `json:"submittedAt"`
	TotalDeclared  float64          `json:"totalDeclaredHa"`
	Schemes        []string         `json:"requestedSchemes"`
	DeclaredParcel []declaredParcel `json:"declaredParcels"`
	EligibleAmount float64          `json:"eligibleAmount"`
}

type declaredParcel struct {
	ParcelID     string   `json:"parcelId"`
	DeclaredHa   float64  `json:"declaredHa"`
	CropCode     string   `json:"cropCode"`
	LandUseType  string   `json:"landUseType"`
	Municipality string   `json:"municipality"`
	Schemes      []string `json:"eligibleSchemes"`
}

// unwrapApp parses a rich-query row, tolerating both the {key,value} envelope and
// a bare application object.
func unwrapApp(row json.RawMessage) (subsidyApp, bool) {
	var env struct {
		Value json.RawMessage `json:"value"`
	}
	payload := row
	if json.Unmarshal(row, &env) == nil && len(env.Value) > 0 {
		payload = env.Value
	}
	var app subsidyApp
	if json.Unmarshal(payload, &app) != nil || app.ApplicationID == "" {
		return subsidyApp{}, false
	}
	return app, true
}

// txRow is one entry of the derived transaction log.
type txRow struct {
	TxID          string `json:"txId"`
	Timestamp     string `json:"timestamp"`
	Event         string `json:"event"`
	Org           string `json:"org"`
	Status        string `json:"status"`
	ApplicationID string `json:"applicationId"`
	FarmerID      string `json:"farmerId"`
}

// statusEvent maps an application status to the on-chain event name that produced
// it and to the organisation that acts at that step. The txId/timestamp are real;
// this mapping only labels each real transaction for display.
func statusEvent(status string) (event, org string) {
	switch status {
	case chain.AppSubmitted:
		return chain.EvApplicationSubmitted, "opekepe"
	case chain.AppUnderValidation:
		return chain.EvTaxValidated, "aade"
	case chain.AppValidationComplete:
		return chain.EvAllValidationsComplete, "regional"
	case chain.AppEligibilityAssessed:
		return chain.EvEligibilityAssessed, "opekepe"
	case chain.AppApproved:
		return chain.EvApplicationApproved, "ministry"
	case chain.AppRejected:
		return chain.EvApplicationRejected, "opekepe"
	case chain.AppPaymentOrdered:
		return chain.EvPaymentOrderIssued, "opekepe"
	case chain.AppPaymentComplete:
		return chain.EvPaymentCompleted, "bank"
	case chain.AppPaymentFailed:
		return chain.EvPaymentFailed, "bank"
	case chain.AppCancelled:
		return chain.EvApplicationCancelled, "opekepe"
	default:
		return status, "opekepe"
	}
}

// GET /api/transactions — real blockchain transaction log, aggregated from the
// on-chain history of every application. Newest first.
func (a *Server) listTransactions(w http.ResponseWriter, _ *http.Request) {
	apps := a.aggregateByStatus(allApplicationStatuses)
	out := make([]txRow, 0, len(apps))

	for _, row := range apps {
		app, ok := unwrapApp(row)
		if !ok {
			continue
		}
		raw, err := a.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:GetApplicationHistory", app.ApplicationID)
		if err != nil || len(raw) == 0 {
			continue
		}
		var hist []struct {
			TxID      string          `json:"txId"`
			Timestamp string          `json:"timestamp"`
			IsDelete  bool            `json:"isDelete"`
			Value     json.RawMessage `json:"value"`
		}
		if json.Unmarshal(raw, &hist) != nil {
			continue
		}
		for _, h := range hist {
			if h.IsDelete {
				continue
			}
			status := app.Status
			if len(h.Value) > 0 {
				var v struct {
					Status string `json:"status"`
				}
				if json.Unmarshal(h.Value, &v) == nil && v.Status != "" {
					status = v.Status
				}
			}
			event, org := statusEvent(status)
			out = append(out, txRow{
				TxID:          h.TxID,
				Timestamp:     h.Timestamp,
				Event:         event,
				Org:           org,
				Status:        status,
				ApplicationID: app.ApplicationID,
				FarmerID:      app.FarmerID,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Timestamp > out[j].Timestamp })
	WriteJSON(w, http.StatusOK, out)
}

// parcelRow is one declared parcel, flattened with its owning application context.
type parcelRow struct {
	ParcelID       string   `json:"parcelId"`
	FarmerID       string   `json:"farmerId"`
	ApplicationID  string   `json:"applicationId"`
	DeclaredHa     float64  `json:"declaredHa"`
	CropCode       string   `json:"cropCode"`
	LandUseType    string   `json:"landUseType"`
	Municipality   string   `json:"municipality"`
	Schemes        []string `json:"eligibleSchemes"`
	KAPPeriod      string   `json:"kapPeriod"`
	SubmissionYear int      `json:"submissionYear"`
	Status         string   `json:"status"`
}

// GET /api/parcels — every declared parcel across all applications, read from the
// applications' on-chain DeclaredParcels. Real data; no chaincode change needed.
func (a *Server) listParcels(w http.ResponseWriter, _ *http.Request) {
	apps := a.aggregateByStatus(allApplicationStatuses)
	out := make([]parcelRow, 0, len(apps))

	for _, row := range apps {
		app, ok := unwrapApp(row)
		if !ok {
			continue
		}
		for _, p := range app.DeclaredParcel {
			if p.ParcelID == "" {
				continue
			}
			out = append(out, parcelRow{
				ParcelID:       p.ParcelID,
				FarmerID:       app.FarmerID,
				ApplicationID:  app.ApplicationID,
				DeclaredHa:     p.DeclaredHa,
				CropCode:       p.CropCode,
				LandUseType:    p.LandUseType,
				Municipality:   p.Municipality,
				Schemes:        p.Schemes,
				KAPPeriod:      app.KAPPeriod,
				SubmissionYear: app.SubmissionYear,
				Status:         app.Status,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ParcelID < out[j].ParcelID })
	WriteJSON(w, http.StatusOK, out)
}
