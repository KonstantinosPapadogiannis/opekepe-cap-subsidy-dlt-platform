package models

// EligibilityAssessment αποτέλεσμα αξιολόγησης επιλεξιμότητας και υπολογισμού ποσού.
// State key: ELIGIBILITY::{applicationId}
//
// Αυτός ο struct αποτελεί το πλήρες audit trail του υπολογισμού:
// - Ποια policy χρησιμοποιήθηκε (PolicyVersion)
// - Τι δηλώθηκε vs τι επαληθεύτηκε
// - Πώς υπολογίστηκε η ποινή
// - Το τελικό ποσό ανά καθεστώς
type EligibilityAssessment struct {
	DocType       string `json:"docType"` // "eligibility_assessment"
	AssessmentID  string `json:"assessmentId"` // = applicationId
	ApplicationID string `json:"applicationId"`
	FarmerID      string `json:"farmerId"`

	// Κρίσιμο για audit: ποιοι κανόνες εφαρμόστηκαν
	PolicyVersion string `json:"policyVersion"` // π.χ. "CAP-2026-v1"

	// Από cross-chaincode call → entitlement-chaincode:GetFarmerEntitlements()
	ActiveEntitlements int     `json:"activeEntitlements"`
	EntitlementValue   float64 `json:"entitlementValue"` // €/ha από entitlement

	// Land comparison
	DeclaredHa  float64 `json:"declaredHa"`
	ValidatedHa float64 `json:"validatedHa"`
	EligibleHa  float64 `json:"eligibleHa"` // min(declared, validated)

	// Penalty (dynamic από policy.PenaltyRules — ΟΧΙ hardcoded)
	HectareDiffPct  float64 `json:"hectareDiffPct"`
	PenaltyFraction float64 `json:"penaltyFraction"` // 0.0 έως 1.0
	Excluded        bool    `json:"excluded"`         // true αν penaltyFactor == -1

	// Υπολογισμός BES
	GrossAmount       float64 `json:"grossAmount"`       // eligibleHa × entitlementValue
	PenaltyAmount     float64 `json:"penaltyAmount"`     // grossAmount × penaltyFraction
	NetEligibleAmount float64 `json:"netEligibleAmount"` // grossAmount - penaltyAmount

	// Young farmer supplement (αν category == YOUNG και policy το ορίζει)
	YoungFarmerSupplement float64 `json:"youngFarmerSupplement"`

	// Τελικό ποσό που πηγαίνει στο PaymentOrder
	FinalAmount float64 `json:"finalAmount"`

	// Ανάλυση ανά καθεστώς — χρησιμοποιείται στο PaymentOrder
	SchemeAmounts map[string]float64 `json:"schemeAmounts"` // {"BPS": 1250.0}

	// Καθεστώτα που ζήτησε ο αγρότης αλλά αφαιρέθηκαν επειδή δεν ήταν πιστοποιημένα
	// από την Περιφέρεια σε κανένα αγροτεμάχιό του (έλεγχος συμβατότητας προγράμματος–
	// αγροτεμαχίου). Μερική έγκριση — δεν απορρίπτεται η αίτηση.
	IneligibleSchemes []string `json:"ineligibleSchemes,omitempty" metadata:",optional"`

	// Escalation — threshold από policy.Escalation.ThresholdEuros
	RequiresEscalation  bool    `json:"requiresEscalation"`
	EscalationThreshold float64 `json:"escalationThreshold"`

	AssessedBy string `json:"assessedBy"` // "OpekepeMSP"
	AssessedAt string `json:"assessedAt"`
}
