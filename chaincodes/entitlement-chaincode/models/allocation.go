package models

// NationalAllocation απόφαση Υπουργείου για τον αριθμό δικαιωμάτων που παραχωρούνται.
// State key: ENT_ALLOC::{requestId}
//
// AllocatedCount = BaseCount + BonusCount
// BaseCount      = floor(EligibleHa από LandVerification)
// BonusCount     = floor(BaseCount × BonusFactor) αν YOUNG farmer (από active policy)
type NationalAllocation struct {
	DocType      string `json:"docType"` // "national_allocation"
	AllocationID string `json:"allocationId"` // = requestId
	RequestID    string `json:"requestId"`
	FarmerID     string `json:"farmerId"`
	KAPPeriod    string `json:"kapPeriod"`

	AllocatedCount   int     `json:"allocatedCount"`   // τελικός αριθμός δικαιωμάτων
	BaseCount        int     `json:"baseCount"`        // floor(eligibleHa)
	BonusCount       int     `json:"bonusCount"`       // bonus για YOUNG (0 αν PROFESSIONAL)
	EntitlementValue float64 `json:"entitlementValue"` // €/ha — από active policy
	BonusFactor      float64 `json:"bonusFactor"`      // 0.25 ή 0.0

	// Audit: ποια policy εφαρμόστηκε
	PolicyVersion string `json:"policyVersion"` // π.χ. "CAP-2026-v1"

	AllocatedBy string `json:"allocatedBy"` // "MinistryMSP"
	AllocatedAt string `json:"allocatedAt"` // RFC3339
}
