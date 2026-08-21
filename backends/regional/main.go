// Command regional is the Περιφέρεια (Regional Authority) backend service.
//
// Role: Land Validation Endorser backed by the Regional Land DB — the region's
// own parcel registry (Postgres), independent of the national ΛΠΙΣ (Decision
// #9). It records the regionally-eligible area for entitlement requests and ΕΑΕ
// applications, signing as RegionalMSP. Parcel geometry (GeoJSON coordinates,
// overlap flags) is sent via the transient field into the OPEKEPE↔Regional
// Private Data Collection. OPEKEPE later cross-checks these figures against the
// national ΛΠΙΣ before the final LAND record is written.
//
// This connector holds NO database credential. The cadastre is a separate process
// on the Region's private network (external/regional-cadastre), reached over HTTP
// through internal/regclient. A farmer with no parcels on record yields
// regclient.ErrNotFound — a fact worth endorsing as
// PARCELS_NOT_IN_REGIONAL_REGISTRY — while an unreachable cadastre yields
// ErrUnavailable, on which the Region endorses nothing at all.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/regclient"
	"opekepe/backends/internal/svc"
)

// landQuery resolves an ΑΦΜ to a regional land result. It returns an error
// because consulting the cadastre is now a network call that can genuinely fail —
// the previous in-process signature could not fail, so a broken database silently
// became "this farmer owns no land".
type landQuery func(ctx context.Context, afm string) (RegionalResult, error)

func main() {
	// `<binary> --healthcheck` probes this process's own /ready and exits.
	// Must be first: it does no Fabric work and returns at once when absent.
	svc.HealthcheckMain()

	s, err := svc.Bootstrap("regional",
		"Περιφέρεια — Land Validation Service",
		"Regional Land DB (Postgres) · endorses as RegionalMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// Reach the Region's own cadastre. Mandatory: a land endorser that cannot
	// consult the parcel registry has nothing to endorse.
	reg, err := regclient.New(s.Log)
	if err != nil {
		s.Log.Error("regional cadastre not configured: %v", err)
		panic(err)
	}
	s.Log.Info("regional cadastre: %s", reg.BaseURL())
	cad := cadastre{reg: reg}

	entitlement, subsidy := queriers(cad)

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s, entitlement))
	s.Listen(ctx, config.SubsidyCC, subsidyHandler(s, subsidy))

	// REST API for regional-portal (own peer) + land provisioning, plus the manual
	// land-measurement write hook the portal's "Καταγραφή Μέτρησης Γης" button calls.
	// Regional's chaincode write has no approve/reject — it records measured area — so
	// there is a single action, not two (no fabricated "reject").
	api := httpapi.New(s.Conn, s.Events, s.Log, s.Key)
	// /ready must mean "this authority can actually be consulted", so it asks the
	// registry, not just itself.
	api.OnRegistryReady(reg.Ready)
	api.OnRecordRegionalLand(func(id string) (map[string]any, error) {
		return recordRegionalLandData(context.Background(), s, entitlement, id)
	})
	go api.Serve(ctx, adminRoutes(s, cad))

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// queriers binds the two CAP views to the cadastre. Which view a flow asks for is
// the connector's decision; the cadastre only answers.
func queriers(cad cadastre) (entitlement, subsidy landQuery) {
	entitlement = func(ctx context.Context, afm string) (RegionalResult, error) {
		return cad.land(ctx, afm, "entitlement")
	}
	subsidy = func(ctx context.Context, afm string) (RegionalResult, error) {
		return cad.land(ctx, afm, "subsidy")
	}
	return
}

// notInRegistry is the outcome the Region endorses when the cadastre answers that
// it holds nothing for this ΑΦΜ. It is a real verification result, and the same
// one the in-process query used to build — the difference is that it is now
// reached ONLY on a definite answer, never on a failure to ask.
func notInRegistry() RegionalResult {
	return RegionalResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_REGIONAL_REGISTRY"}
}

// entitlementHandler reacts to ENT_CAMPAIGN_CLOSED: once the submission window closes,
// it sweeps every SUBMITTED entitlement request of that period and records the region's
// parcel data (the intermediate LAND_REGIONAL record) for each. Land checks now start
// ONLY after the deadline — never on submit — so the farmer can edit while it is open.
func entitlementHandler(s *svc.Service, query landQuery) svc.Handler {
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
		s.Log.Step("ENT_CAMPAIGN_CLOSED %s · auto regional land check of %d submitted requests", camp.KAPPeriod, len(reqs))
		for _, rq := range reqs {
			if _, err := recordRegionalLandData(ctx, s, query, rq.RequestID); err != nil {
				s.Log.Debug("auto RecordRegionalLandData %s: %v", rq.RequestID, err)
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

// declaredParcelIDs returns the set of parcel IDs the farmer declared in their
// entitlement request (via the entitlement-chaincode query), so the regional land
// verification can be scoped to exactly what was declared. Empty ⇒ unknown (caller
// falls back to the full registry).
func declaredParcelIDs(s *svc.Service, requestID string) map[string]bool {
	i := strings.Index(requestID, "_")
	if i < 0 {
		return nil
	}
	farmerID, kapPeriod := requestID[:i], requestID[i+1:]
	raw, err := s.Conn.Evaluate(config.EntitlementCC,
		"EntitlementQueryContract:GetEntitlementRequest", farmerID, kapPeriod)
	if err != nil {
		return nil
	}
	var req struct {
		DeclaredParcels []struct {
			ParcelID string `json:"parcelId"`
		} `json:"declaredParcels"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil
	}
	ids := make(map[string]bool, len(req.DeclaredParcels))
	for _, p := range req.DeclaredParcels {
		if p.ParcelID != "" {
			ids[p.ParcelID] = true
		}
	}
	return ids
}

// declaredSubsidyParcelHa returns parcelId → declaredHa for the parcels the farmer
// declared in an ΕΑΕ application, so the regional validation is scoped to them.
func declaredSubsidyParcelHa(s *svc.Service, appID string) map[string]float64 {
	raw, err := s.Conn.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", appID)
	if err != nil {
		return nil
	}
	var app struct {
		DeclaredParcels []struct {
			ParcelID   string  `json:"parcelId"`
			DeclaredHa float64 `json:"declaredHa"`
		} `json:"declaredParcels"`
	}
	if err := json.Unmarshal(raw, &app); err != nil {
		return nil
	}
	m := make(map[string]float64, len(app.DeclaredParcels))
	for _, p := range app.DeclaredParcels {
		if p.ParcelID != "" {
			m[p.ParcelID] = p.DeclaredHa
		}
	}
	return m
}

// recordRegionalLandData queries the real Regional Land DB for the ΑΦΜ and submits
// RecordRegionalLandData on-chain, signing as RegionalMSP. It backs BOTH the
// automatic event handler and the portal's manual "record land measurement" button
// (e.g. after a fresh physical survey updated the Regional DB): same real registry
// read, on-demand instead of event-driven. requestID is "{farmerId}_{kapPeriod}".
func recordRegionalLandData(ctx context.Context, s *svc.Service, query landQuery, requestID string) (map[string]any, error) {
	farmerID := requestID
	if i := strings.Index(requestID, "_"); i >= 0 {
		farmerID = requestID[:i]
	}
	res, err := query(ctx, farmerID)
	switch {
	case errors.Is(err, regclient.ErrNotFound):
		// The cadastre answered: this ΑΦΜ holds nothing here. That is a verified
		// outcome and belongs on the ledger.
		res = notInRegistry()
	case err != nil:
		// The cadastre could not be consulted. The Region has verified nothing, so
		// it endorses nothing — recording a rejection here would put a false
		// statement on an immutable ledger.
		s.Log.Error("regional cadastre unreachable for %s: %v — NOT endorsing", requestID, err)
		return nil, err
	}

	// Scope the verification to the parcels the farmer DECLARED in this request — not
	// every parcel they own in the regional registry. The regional inspects & measures
	// the declared parcels; only those become the verified land for this αίτηση.
	if declared := declaredParcelIDs(s, requestID); len(declared) > 0 {
		matched := make([]LandParcel, 0, len(declared))
		var ha float64
		for _, p := range res.Parcels {
			if declared[p.ParcelID] {
				matched = append(matched, p)
				ha += p.EligibleHa
			}
		}
		if len(matched) == 0 {
			s.Log.Warn("regional: none of the declared parcels of %s exist in the registry — verified area is 0", requestID)
		}
		res.Parcels = matched
		res.EligibleHa = ha
		res.ParcelCount = len(matched)
	}

	input := chain.RegionalLandDataInput{
		RequestID:   requestID,
		FarmerID:    farmerID,
		EligibleHa:  res.EligibleHa,
		ParcelCount: res.ParcelCount,
	}
	priv := chain.LandVerificationPrivate{
		RequestID:        requestID,
		ValidatedParcels: toVerifiedParcels(res.Parcels),
	}
	transient := map[string][]byte{"land_private": svc.JSON(priv)}

	_, err = s.Conn.SubmitTransient(config.EntitlementCC,
		"EntitlementVerificationContract:RecordRegionalLandData", transient, svc.JSONString(input))
	s.Report("RecordRegionalLandData "+requestID, "", err)
	if err != nil {
		return nil, err
	}
	return map[string]any{"requestId": requestID, "eligibleHa": res.EligibleHa, "parcelCount": res.ParcelCount}, nil
}

// subsidyHandler reacts to APPLICATION_COMPLETE by recording the regional land
// validation for the ΕΑΕ (the intermediate LAND_REGIONAL record).
func subsidyHandler(s *svc.Service, query landQuery) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvApplicationComplete {
			return
		}
		var p chain.ApplicationComplete
		if !svc.Unmarshal(ev, &p) {
			s.Log.Warn("could not decode %s payload", ev.EventName)
			return
		}

		res, err := query(ctx, p.FarmerID)
		switch {
		case errors.Is(err, regclient.ErrNotFound):
			res = notInRegistry()
		case err != nil:
			s.Log.Error("regional cadastre unreachable for ΑΦΜ %s: %v — NOT endorsing application %s",
				p.FarmerID, err, svc.Short(p.ApplicationID))
			return
		}

		// Scope the ΕΑΕ land validation to the parcels the farmer DECLARED in THIS
		// application — not every parcel they own. Otherwise a farmer claiming a subset
		// of their land is falsely rejected for a huge area-difference (declared subset
		// vs the whole holding). ValidatedHa/diff are recomputed over the declared set.
		if declared := declaredSubsidyParcelHa(s, p.ApplicationID); len(declared) > 0 {
			matched := make([]LandParcel, 0, len(declared))
			var vHa, dHa float64
			for _, lp := range res.Parcels {
				if d, ok := declared[lp.ParcelID]; ok {
					matched = append(matched, lp)
					vHa += lp.ValidatedHa
					dHa += d
				}
			}
			res.Parcels = matched
			res.ValidatedHa = vHa
			res.DeclaredHa = dHa
			// Κατευθυντικό, όχι απόλυτη τιμή: μετράει ΜΟΝΟ η υπερ-δήλωση. Ο Καν. (ΕΕ)
			// 640/2014 άρ. 19 τιμωρεί τη δήλωση έκτασης που δεν υπάρχει· ο αγρότης που
			// δηλώνει λιγότερα από όσα του αναγνωρίζονται δεν διαπράττει παράβαση.
			//
			// Ίδιος τύπος με το hectareDiffPct των δύο chaincodes. Η τιμή δεν καθορίζει
			// την ποινή — το AssessEligibility υπολογίζει τη δική του — αλλά αποθηκεύεται
			// στο LandValidation και ταξιδεύει στο audit trail· με math.Abs μια αθώα
			// υπο-δήλωση καταγραφόταν ως «απόκλιση 62%» δίπλα σε μηδενική ποινή, εικόνα
			// που δεν βγάζει νόημα σε κανέναν ελεγκτή.
			if vHa > 0 && dHa > vHa {
				res.HectareDiffPct = (dHa - vHa) / vHa
			} else {
				res.HectareDiffPct = 0
			}
		}

		s.Log.Step("APPLICATION_COMPLETE %s · regional validation → declared %.2f / validated %.2f ha (diff %.1f%%)",
			svc.Short(p.ApplicationID), res.DeclaredHa, res.ValidatedHa, res.HectareDiffPct*100)

		input := chain.LandValidationInput{
			ApplicationID:  p.ApplicationID,
			FarmerID:       p.FarmerID,
			Status:         res.Status,
			ValidatedHa:    res.ValidatedHa,
			HectareDiffPct: res.HectareDiffPct,
			RejectionCode:  res.RejectionCode,
		}
		priv := chain.SubsidyLandPrivate{
			ApplicationID:    p.ApplicationID,
			ValidatedParcels: toSubsidyParcels(res.Parcels),
		}
		transient := map[string][]byte{"landPrivate": svc.JSON(priv)}

		_, err = s.Conn.SubmitTransient(config.SubsidyCC,
			"ValidationContract:RecordRegionalLandValidation", transient, svc.JSONString(input))
		s.Report("RecordRegionalLandValidation "+svc.Short(p.ApplicationID), res.Status, err)
	}
}

func toVerifiedParcels(in []LandParcel) []chain.VerifiedParcel {
	out := make([]chain.VerifiedParcel, 0, len(in))
	for _, p := range in {
		out = append(out, chain.VerifiedParcel{
			ParcelID:        p.ParcelID,
			EligibleHa:      p.EligibleHa,
			Coordinates:     p.Coordinates,
			LandCategory:    p.LandCategory,
			Municipality:    p.Municipality,
			OverlapDetected: p.OverlapDetected,
		})
	}
	return out
}

func toSubsidyParcels(in []LandParcel) []chain.SubsidyValidatedParcel {
	out := make([]chain.SubsidyValidatedParcel, 0, len(in))
	for _, p := range in {
		out = append(out, chain.SubsidyValidatedParcel{
			ParcelID:        p.ParcelID,
			DeclaredHa:      p.DeclaredHa,
			ValidatedHa:     p.ValidatedHa,
			Coordinates:     p.Coordinates,
			OverlapDetected: p.OverlapDetected,
			EligibleSchemes: p.EligibleSchemes,
		})
	}
	return out
}
