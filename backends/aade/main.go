// Command aade is the ΑΑΔΕ (tax authority) backend service.
//
// Role: Tax Validation Endorser. It listens for new entitlement requests and
// subsidy applications, consults the Mock Tax System (φορολογική ενημερότητα,
// κατηγορία αγρότη, ασφαλιστική ικανότητα) and records the result on-chain,
// signing as AAADEMSP. Sensitive figures (ΑΦΜ, ΑΜΚΑ, εισόδημα, οφειλές) are sent
// through the transient field into the OPEKEPE↔AADE Private Data Collection and
// never touch public world state.
package main

import (
	"context"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mock"
	"opekepe/backends/internal/svc"
)

func main() {
	s, err := svc.Bootstrap("aade",
		"ΑΑΔΕ — Tax Validation Service",
		"Mock Φορολογικό Μητρώο · endorses as AAADEMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s))
	s.Listen(ctx, config.SubsidyCC, subsidyHandler(s))

	// Read-only REST API for aade-portal — queries AADE's own peer (AAADEMSP).
	go httpapi.New(s).Serve(ctx, nil)

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// entitlementHandler reacts to ENTITLEMENT_REQUEST_SUBMITTED by recording the
// farmer's tax/identity verification (FARMER step of the entitlement flow).
func entitlementHandler(s *svc.Service) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvEntitlementRequestSubmitted {
			return
		}
		var p chain.EntitlementRequestSubmitted
		if !svc.Unmarshal(ev, &p) {
			s.Log.Warn("could not decode %s payload", ev.EventName)
			return
		}

		res := mock.ScreenTax(p.FarmerID)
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
func subsidyHandler(s *svc.Service) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvApplicationComplete {
			return
		}
		var p chain.ApplicationComplete
		if !svc.Unmarshal(ev, &p) {
			s.Log.Warn("could not decode %s payload", ev.EventName)
			return
		}

		res := mock.ScreenTax(p.FarmerID)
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
