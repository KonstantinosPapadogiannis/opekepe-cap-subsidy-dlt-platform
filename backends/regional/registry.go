package main

import (
	"context"
	"net/url"

	"opekepe/backends/internal/regclient"
)

// This file is the Regional connector's view of the Region's own cadastre.
//
// The types mirror external/regional-cadastre/store's JSON shapes field for
// field and are deliberately NOT shared: importing the cadastre's types here
// would make the connector recompile whenever the Region changes its internal
// representation, which is precisely the coupling the split removes.

// LandParcel is one parcel as the cadastre records it.
type LandParcel struct {
	ParcelID        string      `json:"parcelId"`
	EligibleHa      float64     `json:"eligibleHa"`
	DeclaredHa      float64     `json:"declaredHa"`
	ValidatedHa     float64     `json:"validatedHa"`
	LandCategory    string      `json:"landCategory"`
	Municipality    string      `json:"municipality"`
	OverlapDetected bool        `json:"overlapDetected"`
	Coordinates     [][]float64 `json:"coordinates"`
	EligibleSchemes []string    `json:"eligibleSchemes"`
}

// RegionalResult is the cadastre's answer for one farmer, in one view.
type RegionalResult struct {
	Found          bool         `json:"found"`
	Status         string       `json:"status"` // APPROVED | REJECTED
	RejectionCode  string       `json:"rejectionCode"`
	EligibleHa     float64      `json:"eligibleHa"`
	ParcelCount    int          `json:"parcelCount"`
	DeclaredHa     float64      `json:"declaredHa"`
	ValidatedHa    float64      `json:"validatedHa"`
	HectareDiffPct float64      `json:"hectareDiffPct"`
	Parcels        []LandParcel `json:"parcels"`
}

// LandRecord is the provisioning payload, unchanged from what the portal and
// deploy/scripts/gen-external.sh already send.
type LandRecord struct {
	AFM          string   `json:"afm"`
	EligibleHa   float64  `json:"eligibleHa"`
	DeclaredHa   float64  `json:"declaredHa"`
	ValidatedHa  float64  `json:"validatedHa"`
	DiffPct      float64  `json:"diffPct"`
	LandCategory string   `json:"landCategory"`
	Schemes      []string `json:"schemes"`
	ParcelID     string   `json:"parcelId"`
	ParcelCount  int      `json:"parcelCount"`
	Region       string   `json:"region"`
}

// cadastre is the connector's gateway to the Region's parcel registry.
type cadastre struct {
	reg *regclient.Client
}

// land runs the regional check for one ΑΦΜ in the requested view.
//
// Which view to ask for is the CONNECTOR's decision — the entitlement flow asks
// "how much eligible land does this farmer hold?", the ΕΑΕ flow asks "how does
// the declared area compare with what we measured?". The cadastre answers the
// question; it does not know what an entitlement is.
//
// regclient.ErrNotFound means the farmer holds nothing on record — a fact, which
// the caller turns into PARCELS_NOT_IN_REGIONAL_REGISTRY. Any other error means
// the cadastre could not be consulted, and nothing may be endorsed.
func (c cadastre) land(ctx context.Context, afm, view string) (RegionalResult, error) {
	var out RegionalResult
	path := "/v1/land/" + url.PathEscape(afm) + "?view=" + view
	if err := c.reg.Get(ctx, path, &out); err != nil {
		return RegionalResult{}, err
	}
	return out, nil
}

// listParcels returns the whole registry for the portal's parcel table.
func (c cadastre) listParcels(ctx context.Context) ([]map[string]any, error) {
	var out []map[string]any
	if err := c.reg.Get(ctx, "/v1/land/parcels", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// provision writes a farmer's holding into the cadastre on behalf of regional
// staff. Naturally idempotent (keyed by ΑΦΜ), so no idempotency key is needed.
func (c cadastre) provision(ctx context.Context, rec LandRecord) (map[string]any, error) {
	var out map[string]any
	if err := c.reg.Post(ctx, "/v1/land/parcels", "", rec, &out); err != nil {
		return nil, err
	}
	return out, nil
}
