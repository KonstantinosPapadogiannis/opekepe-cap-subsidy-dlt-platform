package mock

// Mock Regional Land DB — the Περιφέρεια's own parcel registry, independent of
// the national ΛΠΙΣ (Decision #9). It establishes the regionally-eligible area
// per farmer; the national LPIS cross-check (lpis.go) is applied afterwards by
// OPEKEPE.

// View selects the entitlement-period view or the annual ΕΑΕ view.
type View int

const (
	ViewEntitlement View = iota
	ViewSubsidy
)

// VerifyParcel checks a single parcel against the regional registry.
func VerifyParcel(afm, parcelID string, view View) (found bool, eligibleHa float64, overlap bool) {
	p, ok := Dataset[afm]
	if !ok {
		return false, 0, false
	}
	parcels := p.Land.EntParcels
	if view == ViewSubsidy {
		parcels = p.Land.SubParcels
	}
	for _, pc := range parcels {
		if pc.ParcelID == parcelID {
			ha := pc.EligibleHa
			if view == ViewSubsidy {
				ha = pc.ValidatedHa
			}
			return true, ha, pc.OverlapDetected
		}
	}
	return false, 0, false
}

// GetEligibleHectares returns the regionally-eligible total for the view.
func GetEligibleHectares(afm string, view View) float64 {
	p, ok := Dataset[afm]
	if !ok {
		return 0
	}
	if view == ViewEntitlement {
		return p.Land.EntEligibleHa
	}
	return p.Land.SubValidatedHa
}

// GetLandCategory returns the dominant land category for the farmer.
func GetLandCategory(afm string) string {
	p, ok := Dataset[afm]
	if !ok || len(p.Land.EntParcels) == 0 {
		return ""
	}
	return p.Land.EntParcels[0].LandCategory
}

// CheckOverlaps reports whether any parcel overlaps a neighbouring holding.
func CheckOverlaps(afm string, view View) bool {
	p, ok := Dataset[afm]
	if !ok {
		return false
	}
	parcels := p.Land.EntParcels
	if view == ViewSubsidy {
		parcels = p.Land.SubParcels
	}
	for _, pc := range parcels {
		if pc.OverlapDetected {
			return true
		}
	}
	return false
}

// RegionalResult is the composite outcome the Regional backend records on-chain
// (and feeds, in part, into the regional PDC).
type RegionalResult struct {
	Found          bool
	Status         string // APPROVED | REJECTED
	RejectionCode  string
	EligibleHa     float64 // entitlement view
	ParcelCount    int
	DeclaredHa     float64 // subsidy view
	ValidatedHa    float64 // subsidy view
	HectareDiffPct float64
	Parcels        []LandParcel
}

// QueryRegionalEntitlement runs the regional land check for the ΚΑΠ-period
// entitlement request.
func QueryRegionalEntitlement(afm string) RegionalResult {
	p, ok := Dataset[afm]
	if !ok {
		return RegionalResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_REGIONAL_REGISTRY"}
	}
	return RegionalResult{
		Found:       true,
		Status:      normStatus(p.Land.EntStatus),
		EligibleHa:  p.Land.EntEligibleHa,
		ParcelCount: p.Land.EntParcelCount,
		Parcels:     p.Land.EntParcels,
	}
}

// normStatus maps the mock data's land labels to the chaincode VerificationStatus
// enum: anything other than an explicit "REJECTED" means the parcels passed.
func normStatus(s string) string {
	if s == "REJECTED" {
		return "REJECTED"
	}
	return "APPROVED"
}

// QueryRegionalSubsidy runs the regional land check for the annual ΕΑΕ.
func QueryRegionalSubsidy(afm string) RegionalResult {
	p, ok := Dataset[afm]
	if !ok {
		return RegionalResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_REGIONAL_REGISTRY"}
	}
	return RegionalResult{
		Found:          true,
		Status:         normStatus(p.Land.SubStatus),
		DeclaredHa:     p.Land.SubDeclaredHa,
		ValidatedHa:    p.Land.SubValidatedHa,
		HectareDiffPct: p.Land.SubDiffPct,
		ParcelCount:    len(p.Land.SubParcels),
		Parcels:        p.Land.SubParcels,
	}
}
