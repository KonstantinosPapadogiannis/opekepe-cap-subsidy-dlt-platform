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
// The registry is a real Postgres database (DATABASE_URL), seeded from the mock
// fixtures on first boot and extended at farmer onboarding via the provisioning
// endpoint. With no DATABASE_URL the service falls back to the mock fixtures.
package main

import (
	"context"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mock"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

// landQuery resolves an ΑΦΜ to a regional land result — backed by the Regional
// database when configured, or the mock fixtures otherwise.
type landQuery func(ctx context.Context, afm string) store.RegionalResult

func main() {
	s, err := svc.Bootstrap("regional",
		"Περιφέρεια — Land Validation Service",
		"Regional Land DB (Postgres) · endorses as RegionalMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	st, err := store.Open(ctx, s.Log)
	if err != nil {
		s.Log.Warn("land DB unavailable (%v) — falling back to fixtures", err)
		st = nil
	}
	if st != nil {
		defer st.Close()
		if err := st.Migrate(ctx, "regional"); err != nil {
			s.Log.Error("land schema migration failed: %v", err)
		} else if err := st.SeedLand(ctx); err != nil {
			s.Log.Error("land registry seed failed: %v", err)
		}
	}

	entitlement, subsidy := queriers(s, st)

	s.Listen(ctx, config.EntitlementCC, entitlementHandler(s, entitlement))
	s.Listen(ctx, config.SubsidyCC, subsidyHandler(s, subsidy))

	// Read-only REST API for regional-portal (own peer) + land provisioning.
	go httpapi.New(s).Serve(ctx, adminRoutes(s, st))

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

// queriers returns the two land queries bound to the DB when present, else the
// mock fixtures.
func queriers(s *svc.Service, st *store.Store) (entitlement, subsidy landQuery) {
	entitlement = func(ctx context.Context, afm string) store.RegionalResult {
		if st != nil {
			if r, err := st.QueryRegionalEntitlement(ctx, afm); err == nil {
				return r
			} else {
				s.Log.Warn("land DB query (entitlement) for ΑΦΜ %s failed (%v) — using fixtures", afm, err)
			}
		}
		return store.FromMockRegional(mock.QueryRegionalEntitlement(afm))
	}
	subsidy = func(ctx context.Context, afm string) store.RegionalResult {
		if st != nil {
			if r, err := st.QueryRegionalSubsidy(ctx, afm); err == nil {
				return r
			} else {
				s.Log.Warn("land DB query (subsidy) for ΑΦΜ %s failed (%v) — using fixtures", afm, err)
			}
		}
		return store.FromMockRegional(mock.QueryRegionalSubsidy(afm))
	}
	return
}

// entitlementHandler reacts to ENTITLEMENT_REQUEST_SUBMITTED by recording the
// region's parcel data (the intermediate LAND_REGIONAL record).
func entitlementHandler(s *svc.Service, query landQuery) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvEntitlementRequestSubmitted {
			return
		}
		var p chain.EntitlementRequestSubmitted
		if !svc.Unmarshal(ev, &p) {
			s.Log.Warn("could not decode %s payload", ev.EventName)
			return
		}

		res := query(ctx, p.FarmerID)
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

		res := query(ctx, p.FarmerID)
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

func toVerifiedParcels(in []store.LandParcel) []chain.VerifiedParcel {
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

func toSubsidyParcels(in []store.LandParcel) []chain.SubsidyValidatedParcel {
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
