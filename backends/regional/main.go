// Command regional is the Περιφέρεια (Regional Authority) backend service.
//
// Role: Land Validation Endorser backed by the Mock Regional Land DB — the
// region's own parcel registry, independent of the national ΛΠΙΣ (Decision #9).
// It records the regionally-eligible area for entitlement requests and ΕΑΕ
// applications, signing as RegionalMSP. Parcel geometry (GeoJSON coordinates,
// overlap flags) is sent via the transient field into the OPEKEPE↔Regional
// Private Data Collection. OPEKEPE later cross-checks these figures against the
// national ΛΠΙΣ before the final LAND record is written.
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
	s, err := svc.Bootstrap("regional",
		"Περιφέρεια — Land Validation Service",
		"Mock Regional Land DB · endorses as RegionalMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s))
	s.Listen(ctx, config.SubsidyCC, subsidyHandler(s))

	// Read-only REST API for regional-portal — queries Regional's own peer.
	go httpapi.New(s).Serve(ctx, nil)

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// entitlementHandler reacts to ENTITLEMENT_REQUEST_SUBMITTED by recording the
// region's parcel data (the intermediate LAND_REGIONAL record).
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

		res := mock.QueryRegionalEntitlement(p.FarmerID)
		s.Log.Step("ENTITLEMENT_REQUEST_SUBMITTED %s · regional land check → %.2f ha across %d parcels",
			p.RequestID, res.EligibleHa, res.ParcelCount)

		input := chain.RegionalLandDataInput{
			RequestID:   p.RequestID,
			FarmerID:    p.FarmerID,
			EligibleHa:  res.EligibleHa,
			ParcelCount: res.ParcelCount,
		}
		priv := chain.LandVerificationPrivate{
			RequestID:        p.RequestID,
			ValidatedParcels: toVerifiedParcels(res.Parcels),
		}
		transient := map[string][]byte{"land_private": svc.JSON(priv)}

		_, err := s.Conn.SubmitTransient(config.EntitlementCC,
			"EntitlementVerificationContract:RecordRegionalLandData", transient, svc.JSONString(input))
		s.Report("RecordRegionalLandData "+p.RequestID, "", err)
	}
}

// subsidyHandler reacts to APPLICATION_COMPLETE by recording the regional land
// validation for the ΕΑΕ (the intermediate LAND_REGIONAL record).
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

		res := mock.QueryRegionalSubsidy(p.FarmerID)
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

		_, err := s.Conn.SubmitTransient(config.SubsidyCC,
			"ValidationContract:RecordRegionalLandValidation", transient, svc.JSONString(input))
		s.Report("RecordRegionalLandValidation "+svc.Short(p.ApplicationID), res.Status, err)
	}
}

func toVerifiedParcels(in []mock.LandParcel) []chain.VerifiedParcel {
	out := make([]chain.VerifiedParcel, 0, len(in))
	for _, p := range in {
		out = append(out, chain.VerifiedParcel{
			ParcelID:        p.ParcelID,
			EligibleHa:      p.EligibleHa,
			Coordinates:     p.Coordinates,
			LandCategory:    p.LandCategory,
			OverlapDetected: p.OverlapDetected,
		})
	}
	return out
}

func toSubsidyParcels(in []mock.LandParcel) []chain.SubsidyValidatedParcel {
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
