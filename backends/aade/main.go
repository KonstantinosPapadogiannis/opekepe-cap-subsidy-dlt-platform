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
	"net/http"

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

	screen := screener(s, st)

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s, screen))
	s.Listen(ctx, config.SubsidyCC, subsidyHandler(s, screen))

	// Read-only REST API for aade-portal (own peer) + tax provisioning + Taxisnet OAuth.
	go httpapi.New(s).Serve(ctx, func(mux *http.ServeMux) {
		if fn := adminRoutes(s, st); fn != nil {
			fn(mux)
		}
		if fn := oauthRoutes(s, st); fn != nil {
			fn(mux)
		}
	})

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// screener returns a taxScreener bound to the DB when present, else the fixtures.
func screener(s *svc.Service, st *store.Store) taxScreener {
	return func(ctx context.Context, afm string) store.TaxResult {
		if st != nil {
			if res, err := st.ScreenTax(ctx, afm); err == nil {
				return res
			} else {
				s.Log.Warn("tax DB query for ΑΦΜ %s failed (%v) — using fixtures", afm, err)
			}
		}
		return store.FromMockTax(mock.ScreenTax(afm))
	}
}

// entitlementHandler reacts to ENTITLEMENT_REQUEST_SUBMITTED by recording the
// farmer's tax/identity verification (FARMER step of the entitlement flow).
func entitlementHandler(s *svc.Service, screen taxScreener) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvEntitlementRequestSubmitted {
			return
		}
		var p chain.EntitlementRequestSubmitted
		if !svc.Unmarshal(ev, &p) {
			s.Log.Warn("could not decode %s payload", ev.EventName)
			return
		}

		res := screen(ctx, p.FarmerID)
		s.Log.Step("ENTITLEMENT_REQUEST_SUBMITTED %s · screening ΑΦΜ %s → compliant=%v category=%s",
			p.RequestID, p.FarmerID, res.TaxCompliant, res.ConfirmedCategory)

		input := chain.FarmerVerificationInput{
			RequestID:         p.RequestID,
			FarmerID:          p.FarmerID,
			Status:            res.Status,
			ConfirmedCategory: res.ConfirmedCategory,
			TaxCompliant:      res.TaxCompliant,
			InsuranceActive:   res.InsuranceActive,
			RejectionCode:     res.RejectionCode,
		}
		priv := chain.TaxVerificationPrivate{
			RequestID:       p.RequestID,
			TaxID:           res.Private.TaxID,
			AMKA:            res.Private.AMKA,
			AnnualIncome:    res.Private.AnnualIncome,
			FarmerSinceYear: res.Private.FarmerSinceYear,
			InsuranceClass:  res.Private.InsuranceClass,
		}
		transient := map[string][]byte{"tax_private": svc.JSON(priv)}

		_, err := s.Conn.SubmitTransient(config.EntitlementCC,
			"EntitlementVerificationContract:RecordFarmerVerification", transient, svc.JSONString(input))
		s.Report("RecordFarmerVerification "+p.RequestID, res.Status, err)
	}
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
