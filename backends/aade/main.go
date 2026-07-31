// Command aade is the ΑΑΔΕ (tax authority) backend service.
//
// Role: Tax Validation Endorser. It listens for new entitlement requests and
// subsidy applications, consults its own Tax Registry database (φορολογική
// ενημερότητα, κατηγορία αγρότη, ασφαλιστική ικανότητα) and records the result
// on-chain, signing as AAADEMSP. Sensitive figures (ΑΦΜ, ΑΜΚΑ, εισόδημα,
// οφειλές) are sent through the transient field into the OPEKEPE↔AADE Private
// Data Collection and never touch public world state.
//
// The registry is a real Postgres database (DATABASE_URL), seeded from the mock
// fixtures on first boot and extended at farmer onboarding via the provisioning
// endpoint. If no DATABASE_URL is set the service falls back to the in-memory
// fixtures, so a bare dev host still runs the seeded scenarios.
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mock"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

// taxScreener resolves an ΑΦΜ to a tax screening outcome — backed by the AADE
// database when configured, or the mock fixtures otherwise.
type taxScreener func(ctx context.Context, afm string) store.TaxResult

func main() {
	s, err := svc.Bootstrap("aade",
		"ΑΑΔΕ — Tax Validation Service",
		"Tax Registry (Postgres) · endorses as AAADEMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// Open AADE's own tax registry. A nil store means "no DB configured" → the
	// screener falls back to the mock fixtures.
	st, err := store.Open(ctx, s.Log)
	if err != nil {
		s.Log.Warn("tax DB unavailable (%v) — falling back to fixtures", err)
		st = nil
	}
	if st != nil {
		defer st.Close()
		if err := st.Migrate(ctx, "aade"); err != nil {
			s.Log.Error("tax schema migration failed: %v", err)
		} else if err := st.SeedTax(ctx); err != nil {
			s.Log.Error("tax registry seed failed: %v", err)
		}
	}

	// ΛΠ-08 — το κατώφλι οφειλών έρχεται από την ενεργή πολιτική ΚΑΠ, όχι από τον κώδικα.
	debtLimit := policyDebtLimiter(s)
	screen := screener(s, st, debtLimit)

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s, screen))
	s.Listen(ctx, config.SubsidyCC, subsidyHandler(s, screen))

	// REST API for aade-portal (own peer) + tax provisioning + Taxisnet OAuth, plus
	// the manual tax-verification write hooks the portal's Verify/Reject buttons call.
	api := httpapi.New(s)
	api.OnVerifyFarmerTax(func(id string) (map[string]any, error) {
		return recordFarmerVerification(context.Background(), s, screen, id, "APPROVED", "")
	})
	api.OnRejectFarmerTax(func(id, reason string) (map[string]any, error) {
		return recordFarmerVerification(context.Background(), s, screen, id, "REJECTED", reason)
	})
	go api.Serve(ctx, func(mux *http.ServeMux) {
		if fn := adminRoutes(s, st); fn != nil {
			fn(mux)
		}
		if fn := oauthRoutes(s, st, debtLimit); fn != nil {
			fn(mux)
		}
	})

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// screener returns a taxScreener bound to the DB when present, else the fixtures.
// Το κατώφλι οφειλών της ενεργής πολιτικής (ΛΠ-08) εφαρμόζεται μόνο στη διαδρομή της
// βάσης: τα fixtures είναι στατικά δεδομένα επίδειξης για host χωρίς DATABASE_URL.
func screener(s *svc.Service, st *store.Store, debtLimit debtLimiter) taxScreener {
	return func(ctx context.Context, afm string) store.TaxResult {
		if st != nil {
			if res, err := st.ScreenTax(ctx, afm, debtLimit()); err == nil {
				return res
			} else {
				s.Log.Warn("tax DB query for ΑΦΜ %s failed (%v) — using fixtures", afm, err)
			}
		}
		return store.FromMockTax(mock.ScreenTax(afm))
	}
}

// entitlementHandler reacts to ENT_CAMPAIGN_CLOSED: once the submission window closes,
// it sweeps every SUBMITTED entitlement request of that period and records the farmer's
// tax/identity verification (FARMER step) for each. Verifications now start ONLY after the
// deadline — never on submit — so farmers can freely edit their request while it is open.
func entitlementHandler(s *svc.Service, screen taxScreener) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvEntCampaignClosed {
			return
		}
		var camp chain.EntitlementCampaignEvent
		if !svc.Unmarshal(ev, &camp) {
			s.Log.Warn("could not decode %s payload", ev.EventName)
			return
		}
		reqs := sweepSubmittedRequests(s, camp.KAPPeriod)
		s.Log.Step("ENT_CAMPAIGN_CLOSED %s · auto tax screening of %d submitted requests", camp.KAPPeriod, len(reqs))
		for _, rq := range reqs {
			// "" statusOverride → use the screened status (the automatic path).
			if _, err := recordFarmerVerification(ctx, s, screen, rq.RequestID, "", ""); err != nil {
				s.Log.Debug("auto RecordFarmerVerification %s: %v", rq.RequestID, err)
			}
		}
	}
}

// sweepSubmittedRequests lists all SUBMITTED entitlement requests for a KAP period,
// via the entitlement-chaincode rich query. Shared by the campaign-close handler.
func sweepSubmittedRequests(s *svc.Service, period string) []chain.EntitlementRequestDoc {
	raw, err := s.Conn.Evaluate(config.EntitlementCC,
		"EntitlementQueryContract:QueryEntitlementRequests", "SUBMITTED")
	if err != nil {
		s.Log.Warn("sweep: list SUBMITTED requests failed: %v", err)
		return nil
	}
	var docs []chain.EntitlementRequestDoc
	if err := json.Unmarshal(raw, &docs); err != nil {
		s.Log.Warn("sweep: decode requests failed: %v", err)
		return nil
	}
	out := make([]chain.EntitlementRequestDoc, 0, len(docs))
	for _, d := range docs {
		if d.KAPPeriod == period {
			out = append(out, d)
		}
	}
	return out
}

// recordFarmerVerification screens ΑΦΜ against the real tax registry and submits
// RecordFarmerVerification on-chain, signing as AAADEMSP. It backs BOTH the
// automatic event handler (statusOverride "") and the portal's manual Verify/Reject
// buttons (statusOverride "APPROVED"/"REJECTED"): the registry lookup is always
// real; the manual path is a human confirm/override of the automatic screening.
// requestID is "{farmerId}_{kapPeriod}", so the ΑΦΜ is its leading segment.
func recordFarmerVerification(ctx context.Context, s *svc.Service, screen taxScreener, requestID, statusOverride, rejectionCode string) (map[string]any, error) {
	farmerID := requestID
	if i := strings.Index(requestID, "_"); i >= 0 {
		farmerID = requestID[:i]
	}
	res := screen(ctx, farmerID)

	status := res.Status
	code := res.RejectionCode
	if statusOverride != "" {
		status = statusOverride
	}
	if status == "REJECTED" {
		if rejectionCode != "" {
			code = rejectionCode
		} else if code == "" {
			code = "MANUAL_TAX_REJECTION"
		}
	}
	if status == "APPROVED" {
		code = "" // an approval carries no rejection code
	}

	input := chain.FarmerVerificationInput{
		RequestID:         requestID,
		FarmerID:          farmerID,
		Status:            status,
		ConfirmedCategory: res.ConfirmedCategory,
		TaxCompliant:      res.TaxCompliant,
		InsuranceActive:   res.InsuranceActive,
		RejectionCode:     code,
	}
	priv := chain.TaxVerificationPrivate{
		RequestID:       requestID,
		TaxID:           res.Private.TaxID,
		AMKA:            res.Private.AMKA,
		AnnualIncome:    res.Private.AnnualIncome,
		FarmerSinceYear: res.Private.FarmerSinceYear,
		InsuranceClass:  res.Private.InsuranceClass,
	}
	transient := map[string][]byte{"tax_private": svc.JSON(priv)}

	_, err := s.Conn.SubmitTransient(config.EntitlementCC,
		"EntitlementVerificationContract:RecordFarmerVerification", transient, svc.JSONString(input))
	s.Report("RecordFarmerVerification "+requestID, status, err)
	if err != nil {
		return nil, err
	}
	return map[string]any{"requestId": requestID, "status": status, "rejectionCode": code}, nil
}

// subsidyHandler reacts to APPLICATION_COMPLETE (application is now
// UNDER_VALIDATION) by recording the annual tax validation for the ΕΑΕ.
func subsidyHandler(s *svc.Service, screen taxScreener) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvApplicationComplete {
			return
		}
		var p chain.ApplicationComplete
		if !svc.Unmarshal(ev, &p) {
			s.Log.Warn("could not decode %s payload", ev.EventName)
			return
		}

		res := screen(ctx, p.FarmerID)
		s.Log.Step("APPLICATION_COMPLETE %s · tax validation ΑΦΜ %s → %s",
			svc.Short(p.ApplicationID), p.FarmerID, res.Status)

		input := chain.TaxValidationInput{
			ApplicationID:     p.ApplicationID,
			FarmerID:          p.FarmerID,
			Status:            res.Status,
			ConfirmedCategory: res.ConfirmedCategory,
			TaxCompliant:      res.TaxCompliant,
			InsuranceActive:   res.InsuranceActive,
			RejectionCode:     res.RejectionCode,
		}
		priv := chain.TaxValidationPrivate{
			ApplicationID: p.ApplicationID,
			TaxID:         res.Private.TaxID,
			DebtAmount:    res.Private.DebtAmount,
			ClearanceDate: res.Private.ClearanceDate,
		}
		transient := map[string][]byte{"taxPrivate": svc.JSON(priv)}

		_, err := s.Conn.SubmitTransient(config.SubsidyCC,
			"ValidationContract:RecordTaxValidation", transient, svc.JSONString(input))
		s.Report("RecordTaxValidation "+svc.Short(p.ApplicationID), res.Status, err)
	}
}
