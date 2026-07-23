package models

// NationalAllocation απόφαση Υπουργείου για τον αριθμό δικαιωμάτων που παραχωρούνται.
// State key: ENT_ALLOC::{requestId}
//
// AllocatedCount = BaseCount + BonusCount
// BaseCount      = floor(min(DeclaredHa, OfficialHa) × (1 − PenaltyFraction))
// BonusCount     = floor(BaseCount × BonusFactor) αν YOUNG farmer (από active policy)
//
// Η βάση χρησιμοποιεί min(δηλωμένα, επίσημα) — ασύμμετρη ποινή κατά Καν. (ΕΕ) 640/2014
// άρ. 19: η υποδήλωση δεν τιμωρείται (ο αγρότης παίρνει όσα δήλωσε), η υπερδήλωση
// τιμωρείται αναλογικά (ή αποκλείεται πλήρως) μέσω των PenaltyRules της ενεργής policy.
type NationalAllocation struct {
	DocType      string `json:"docType"`      // "national_allocation"
	AllocationID string `json:"allocationId"` // = requestId
	RequestID    string `json:"requestId"`
	FarmerID     string `json:"farmerId"`
	KAPPeriod    string `json:"kapPeriod"`

	AllocatedCount   int     `json:"allocatedCount"`   // τελικός αριθμός δικαιωμάτων
	BaseCount        int     `json:"baseCount"`        // floor(eligibleHa μετά την ποινή)
	BonusCount       int     `json:"bonusCount"`       // bonus για YOUNG (0 αν PROFESSIONAL)
	EntitlementValue float64 `json:"entitlementValue"` // €/ha — από active policy
	BonusFactor      float64 `json:"bonusFactor"`      // 0.25 ή 0.0

	// Audit: δηλωμένα vs επίσημα εκτάρια + ποινή που εφαρμόστηκε
	DeclaredHa      float64 `json:"declaredHa"`      // req.TotalDeclaredHa
	OfficialHa      float64 `json:"officialHa"`      // landVerif.EligibleHa
	HectareDiffPct  float64 `json:"hectareDiffPct"`  // |declared-official| / official
	PenaltyFraction float64 `json:"penaltyFraction"` // 0..1 κλάσμα μείωσης
	Excluded        bool    `json:"excluded"`        // true = πλήρης αποκλεισμός (υπερβολική απόκλιση)

	// Audit: ποια policy εφαρμόστηκε
	PolicyVersion string `json:"policyVersion"` // π.χ. "CAP-2026-v1"

	AllocatedBy string `json:"allocatedBy"` // "MinistryMSP"
	AllocatedAt string `json:"allocatedAt"` // RFC3339
}
