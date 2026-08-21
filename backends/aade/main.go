// Command aade is the ΑΑΔΕ (tax authority) backend service.
//
// Role: Tax Validation Endorser. It listens for new entitlement requests and
// subsidy applications, consults its own Tax Registry database (φορολογική
// ενημερότητα, κατηγορία αγρότη, ασφαλιστική ικανότητα) and records the result
// on-chain, signing as AADEMSP. Sensitive figures (ΑΦΜ, ΑΜΚΑ, εισόδημα,
// οφειλές) are sent through the transient field into the OPEKEPE↔AADE Private
// Data Collection and never touch public world state.
//
// This connector holds NO database credential. The tax registry and the Taxisnet
// identity provider are a separate process on the ΑΑΔΕ's private network
// (external/aade-taxis), reached over HTTP through internal/regclient; /oauth/*
// is proxied to it verbatim so the citizen-facing origin and redirect allowlist
// are unchanged.
//
// A screening can now fail in two distinguishable ways. regclient.ErrNotFound
// means the ΑΑΔΕ answered and this ΑΦΜ is not a taxpayer — a fact, endorsed as
// NOT_IN_TAX_REGISTRY. Anything else means the ΑΑΔΕ could not be consulted, in
// which case the authority has verified nothing and endorses nothing.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/regclient"
	"opekepe/backends/internal/svc"
)

// taxScreener resolves an ΑΦΜ to a tax screening outcome. It returns an error
// because consulting the ΑΑΔΕ is now a network call that can genuinely fail —
// the previous in-process signature could not, so a broken database silently
// became "this person is not a taxpayer".
type taxScreener func(ctx context.Context, afm string) (TaxResult, error)

func main() {
	// `<binary> --healthcheck` probes this process's own /ready and exits.
	// Must be first: it does no Fabric work and returns at once when absent.
	svc.HealthcheckMain()

	s, err := svc.Bootstrap("aade",
		"ΑΑΔΕ — Tax Validation Service",
		"Tax Registry (Postgres) · endorses as AADEMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// Reach the ΑΑΔΕ's own tax registry. Mandatory: a tax endorser that cannot
	// consult the tax register has nothing to endorse.
	reg, err := regclient.New(s.Log)
	if err != nil {
		s.Log.Error("tax registry not configured: %v", err)
		panic(err)
	}
	s.Log.Info("tax registry: %s", reg.BaseURL())
	tx := taxis{reg: reg}

	// ΛΠ-08 — το κατώφλι οφειλών έρχεται από την ενεργή πολιτική ΚΑΠ, όχι από τον κώδικα.
	debtLimit := policyDebtLimiter(s)
	screen := screener(tx, debtLimit)

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s, screen))
	s.Listen(ctx, config.SubsidyCC, subsidyHandler(s, screen))

	// REST API for aade-portal (own peer) + tax provisioning + Taxisnet OAuth, plus
	// the manual tax-verification write hooks the portal's Verify/Reject buttons call.
	api := httpapi.New(s.Conn, s.Events, s.Log, s.Key)
	// /ready must mean "this authority can actually be consulted", so it asks the
	// registry, not just itself.
	api.OnRegistryReady(reg.Ready)
	api.OnVerifyFarmerTax(func(id string) (map[string]any, error) {
		return recordFarmerVerification(context.Background(), s, screen, id, "APPROVED", "")
	})
	api.OnRejectFarmerTax(func(id, reason string) (map[string]any, error) {
		return recordFarmerVerification(context.Background(), s, screen, id, "REJECTED", reason)
	})
	go api.Serve(ctx, func(mux *http.ServeMux) {
		adminRoutes(s, tx)(mux)
		if fn := taxisnetProxy(s); fn != nil {
			fn(mux)
		}
	})

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// screener binds the tax screening to the ΑΑΔΕ's registry, carrying the active
// policy's debt threshold (ΛΠ-08) with every call.
func screener(tx taxis, debtLimit debtLimiter) taxScreener {
	return func(ctx context.Context, afm string) (TaxResult, error) {
		return tx.screen(ctx, afm, debtLimit())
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
// RecordFarmerVerification on-chain, signing as AADEMSP. It backs BOTH the
// automatic event handler (statusOverride "") and the portal's manual Verify/Reject
// buttons (statusOverride "APPROVED"/"REJECTED"): the registry lookup is always
// real; the manual path is a human confirm/override of the automatic screening.
// requestID is "{farmerId}_{kapPeriod}", so the ΑΦΜ is its leading segment.
func recordFarmerVerification(ctx context.Context, s *svc.Service, screen taxScreener, requestID, statusOverride, rejectionCode string) (map[string]any, error) {
	farmerID := requestID
	if i := strings.Index(requestID, "_"); i >= 0 {
		farmerID = requestID[:i]
	}
	res, err := screen(ctx, farmerID)
	switch {
	case errors.Is(err, regclient.ErrNotFound):
		// The ΑΑΔΕ answered: not a taxpayer. A verified outcome.
		res = notInRegistry()
	case err != nil:
		// The ΑΑΔΕ could not be consulted. Nothing has been verified, so nothing
		// is signed — recording a rejection here would put a false statement on an
		// immutable ledger, and the farmer would have no way to contest it.
		s.Log.Error("tax registry unreachable for ΑΦΜ %s: %v — NOT endorsing", farmerID, err)
		return nil, err
	}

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

	_, err = s.Conn.SubmitTransient(config.EntitlementCC,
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

		res, err := screen(ctx, p.FarmerID)
		switch {
		case errors.Is(err, regclient.ErrNotFound):
			res = notInRegistry()
		case err != nil:
			s.Log.Error("tax registry unreachable for ΑΦΜ %s: %v — NOT endorsing application %s",
				p.FarmerID, err, svc.Short(p.ApplicationID))
			return
		}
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

		_, err = s.Conn.SubmitTransient(config.SubsidyCC,
			"ValidationContract:RecordTaxValidation", transient, svc.JSONString(input))
		s.Report("RecordTaxValidation "+svc.Short(p.ApplicationID), res.Status, err)
	}
}
