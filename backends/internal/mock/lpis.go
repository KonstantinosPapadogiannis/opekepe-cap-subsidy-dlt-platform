package mock

// Mock LPIS (ΛΠΙΣ) — the national Land Parcel Identification System, owned
// exclusively by OPEKEPE (Decision #9). After the Regional authority records its
// own parcel data, OPEKEPE cross-checks it against the authoritative national
// LPIS. In these scenarios the national figures confirm the regional ones (the
// regional data already accounts for overlaps), but the cross-check is a real,
// independent step that produces the final authoritative hectares.

// VerifyParcelLPIS confirms a parcel is registered in the national ΛΠΙΣ.
func VerifyParcelLPIS(afm, parcelID string, view View) bool {
	found, _, _ := VerifyParcel(afm, parcelID, view)
	return found
}

// GetOfficialHectares returns the ΛΠΙΣ official hectares for the farmer/view.
func GetOfficialHectares(afm string, view View) float64 {
	return GetEligibleHectares(afm, view)
}

// DetectOverlaps runs national-level overlap detection (across all of Greece).
func DetectOverlaps(afm string, view View) bool {
	return CheckOverlaps(afm, view)
}

// LPISResult is the final, authoritative land outcome OPEKEPE records on-chain.
type LPISResult struct {
	Found          bool
	Status         string // APPROVED | REJECTED
	RejectionCode  string
	OfficialHa     float64
	ParcelCount    int
	HectareDiffPct float64 // subsidy only
}

// CrossCheckEntitlement produces the final ENT_VERIFY::{id}::LAND outcome.
func CrossCheckEntitlement(afm string) LPISResult {
	p, ok := Dataset[afm]
	if !ok {
		return LPISResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_LPIS"}
	}
	return LPISResult{
		Found:       true,
		Status:      "APPROVED",
		OfficialHa:  p.Land.EntEligibleHa,
		ParcelCount: p.Land.EntParcelCount,
	}
}

// CrossCheckSubsidy produces the final VALIDATION::{id}::LAND outcome.
func CrossCheckSubsidy(afm string) LPISResult {
	p, ok := Dataset[afm]
	if !ok {
		return LPISResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_LPIS"}
	}
	return LPISResult{
		Found:          true,
		Status:         "APPROVED",
		OfficialHa:     p.Land.SubValidatedHa,
		ParcelCount:    len(p.Land.SubParcels),
		HectareDiffPct: p.Land.SubDiffPct,
	}
}
