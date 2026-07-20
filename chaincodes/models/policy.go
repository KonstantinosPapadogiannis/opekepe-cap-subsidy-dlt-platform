package models

// FarmerCategory χρησιμοποιείται και στα 3 chaincodes μέσω import αυτού του package.
type FarmerCategory string

const (
	FarmerProfessional FarmerCategory = "PROFESSIONAL"
	FarmerYoung        FarmerCategory = "YOUNG"
)

// EligibilityPolicy αποθηκεύεται on-chain μετά από parse του YAML off-chain.
// State key: POLICY::{Version}
// Pointer στην ενεργή έκδοση: POLICY::ACTIVE → string του version.
type EligibilityPolicy struct {
	DocType          string                   `json:"docType"` // "eligibility_policy"
	Version          string                   `json:"version"` // π.χ. "CAP-2026-v1"
	KapPeriod        string                   `json:"kapPeriod"` // περίοδος ΚΑΠ ΕΕ, π.χ. "2023-2027" — μόνο display, ΔΕΝ είναι το partition key του entitlement-chaincode
	EffectiveDate    string                   `json:"effectiveDate"`
	ExpiryDate       string                   `json:"expiryDate"`
	Eligibility      EligibilityRules         `json:"eligibility"`
	YoungFarmerBonus YoungFarmerBonusConfig   `json:"youngFarmerBonus"`
	PenaltyRules     []PenaltyRule            `json:"penaltyRules"`
	PaymentSchemes   map[string]PaymentScheme `json:"paymentSchemes"`
	EntitlementRules EntitlementRulesConfig   `json:"entitlementRules"`
	Escalation       EscalationConfig         `json:"escalation"`
	UpdatedBy        string                   `json:"updatedBy"` // MSP ID
	UpdatedAt        string                   `json:"updatedAt"` // RFC3339
	TxID             string                   `json:"txId"`
}

// EligibilityRules ορίζει ποιος αγρότης δικαιούται επιδότηση.
type EligibilityRules struct {
	MinHectares             float64  `json:"minHectares"`
	MaxHectares             float64  `json:"maxHectares"`
	MinAge                  int      `json:"minAge"`
	AllowedFarmerCategories []string `json:"allowedFarmerCategories"` // ["PROFESSIONAL","YOUNG"]
	ExclusionCriteria       []string `json:"exclusionCriteria"`
}

// PenaltyRule ένας κανόνας ποινής — εφαρμόζεται ο πρώτος που ικανοποιείται.
// Τα rules πρέπει να είναι ταξινομημένα ascending ως προς MaxDiffPercent.
// PenaltyFactor == -1 σημαίνει αποκλεισμός.
type PenaltyRule struct {
	MaxDiffPercent float64 `json:"maxDiffPercent"` // π.χ. 0.03 = 3%
	PenaltyFactor  float64 `json:"penaltyFactor"`  // -1 = exclusion
}

// YoungFarmerBonusConfig επιπλέον δικαιώματα για νέους αγρότες.
type YoungFarmerBonusConfig struct {
	BonusFactor float64 `json:"bonusFactor"` // 0.25 = +25%
	MaxHectares float64 `json:"maxHectares"` // max εκτάρια για bonus
}

// PaymentScheme περιγράφει ένα καθεστώς πληρωμής ΚΑΠ.
// Σημ.: ΟΧΙ omitempty — το fabric-contract-api-go schema validation
// τα θεωρεί required ανεξάρτητα από το JSON tag. Tα missing fields
// μένουν 0 (default float64), επιτρεπτό από το business logic.
type PaymentScheme struct {
	Name                string  `json:"name"`
	BaseValuePerHectare float64 `json:"baseValuePerHectare"`
	MaxPaymentEuros     float64 `json:"maxPaymentEuros"`
	BonusFactor         float64 `json:"bonusFactor"`
	MaxHectares         float64 `json:"maxHectares"`
}

// EntitlementRulesConfig κανόνες απόδοσης δικαιωμάτων (χρησιμοποιείται στο entitlement-chaincode).
type EntitlementRulesConfig struct {
	BaseValuePerHectare      float64 `json:"baseValuePerHectare"`
	YoungFarmerBonusFactor   float64 `json:"youngFarmerBonusFactor"`
	MaxEntitlementsPerFarmer int     `json:"maxEntitlementsPerFarmer"`
}

// EscalationConfig ορίζει πότε μια αίτηση χρειάζεται Ministry endorsement.
type EscalationConfig struct {
	ThresholdEuros float64 `json:"thresholdEuros"`
}
