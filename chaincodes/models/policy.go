package models

import (
	"fmt"
	"time"
)

// FarmerCategory χρησιμοποιείται και στα 3 chaincodes μέσω import αυτού του package.
type FarmerCategory string

const (
	FarmerProfessional FarmerCategory = "PROFESSIONAL"
	FarmerYoung        FarmerCategory = "YOUNG"
)

// Τιμές του EligibilityPolicy.TimeValidity — υπολογίζονται κατά την ανάγνωση.
const (
	PolicyTimeActive          = "ACTIVE"
	PolicyTimeNotYetEffective = "NOT_YET_EFFECTIVE"
	PolicyTimeExpired         = "EXPIRED"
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

	// TimeValidity ΔΕΝ αποθηκεύεται ποτέ στο ledger — υπολογίζεται κάθε φορά που το
	// policy-chaincode διαβάζει την πολιτική, από το GetTxTimestamp() (ντετερμινιστικό
	// σε όλους τους endorsers· ΠΟΤΕ time.Now()). Τιμές: PolicyTimeActive /
	// PolicyTimeNotYetEffective / PolicyTimeExpired.
	TimeValidity string `json:"timeValidity,omitempty" metadata:",optional"`
}

// EvaluateTimeValidity συμπληρώνει το TimeValidity συγκρίνοντας το παράθυρο ισχύος
// [EffectiveDate, ExpiryDate] με τον χρόνο της συναλλαγής. Αν οι ημερομηνίες είναι
// κακοσχηματισμένες (αδύνατο μετά το validatePolicy) η πολιτική θεωρείται ενεργή,
// ώστε ένα σφάλμα parse να μην μπλοκάρει ολόκληρο το σύστημα.
func (p *EligibilityPolicy) EvaluateTimeValidity(now time.Time) {
	p.TimeValidity = PolicyTimeActive

	if effective, err := time.Parse(time.RFC3339, p.EffectiveDate); err == nil && now.Before(effective) {
		p.TimeValidity = PolicyTimeNotYetEffective
		return
	}
	if expiry, err := time.Parse(time.RFC3339, p.ExpiryDate); err == nil && now.After(expiry) {
		p.TimeValidity = PolicyTimeExpired
	}
}

// TimeValidityError επιστρέφει σφάλμα όταν η πολιτική δεν είναι χρονικά σε ισχύ, ώστε
// καμία αξιολόγηση/απόδοση να μη γίνει με ληγμένους ή μελλοντικούς κανόνες (fail-closed).
//
// Κενό TimeValidity σημαίνει ότι το policy-chaincode είναι παλαιότερης έκδοσης και δεν
// υπολογίζει ακόμη το πεδίο — γίνεται δεκτό ώστε ένα rolling deploy να μην παγώσει το
// σύστημα. Δεν είναι περίπτωση λήξης πολιτικής, είναι αναντιστοιχία εκδόσεων.
func (p *EligibilityPolicy) TimeValidityError() error {
	switch p.TimeValidity {
	case PolicyTimeExpired:
		return fmt.Errorf(
			"η ενεργή πολιτική %s έληξε στις %s — καμία αξιολόγηση δεν επιτρέπεται μέχρι να τεθεί σε ισχύ νέα πολιτική",
			p.Version, formatGreekDate(p.ExpiryDate))
	case PolicyTimeNotYetEffective:
		return fmt.Errorf(
			"η ενεργή πολιτική %s τίθεται σε ισχύ στις %s — καμία αξιολόγηση δεν επιτρέπεται πριν από αυτή την ημερομηνία",
			p.Version, formatGreekDate(p.EffectiveDate))
	default:
		return nil
	}
}

// formatGreekDate μετατρέπει RFC3339 → ΗΗ/ΜΜ/ΕΕΕΕ για μηνύματα προς τον χρήστη.
func formatGreekDate(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return rfc3339
	}
	return t.UTC().Format("02/01/2006")
}

// EligibilityRules ορίζει ποιος αγρότης δικαιούται επιδότηση.
type EligibilityRules struct {
	MinHectares             float64  `json:"minHectares"`
	MaxHectares             float64  `json:"maxHectares"`
	MinAge                  int      `json:"minAge"`
	AllowedFarmerCategories []string `json:"allowedFarmerCategories"` // ["PROFESSIONAL","YOUNG"]
	ExclusionCriteria       []string `json:"exclusionCriteria"`

	// MaxDebtEuros ανώτατη ληξιπρόθεσμη οφειλή προς το Δημόσιο που ΔΕΝ αποκλείει τον
	// αγρότη (ΛΠ-08). Το exclusionCriteria περιέγραφε ήδη το όριο ως ελεύθερο κείμενο
	// ("OUTSTANDING_TAX_DEBT_OVER_5000_EUR") — αναγνώσιμο από άνθρωπο, αόρατο στον
	// κώδικα. Εδώ γίνεται αριθμός ώστε η ΑΑΔΕ να κρίνει με βάση την πολιτική και όχι
	// με βάση ένα boolean του δικού της μητρώου.
	//
	// Additive πεδίο — 0/απόν σημαίνει «κανένα κατώφλι», δηλαδή ακριβώς η προηγούμενη
	// συμπεριφορά (μετράει μόνο το taxCompliant του μητρώου).
	MaxDebtEuros float64 `json:"maxDebtEuros,omitempty" metadata:",optional"`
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

	// MaxAge ανώτατη ηλικία για την κατηγορία YOUNG (Καν. (ΕΕ) 2021/2115: 40 ετών).
	// Additive πεδίο — 0/απόν σημαίνει «κράτα την ενσωματωμένη προεπιλογή», ώστε
	// πολιτικές που γράφτηκαν πριν από αυτό το πεδίο να συνεχίζουν να διαβάζονται.
	MaxAge int `json:"maxAge,omitempty" metadata:",optional"`
}

// PaymentScheme περιγράφει ένα καθεστώς πληρωμής ΚΑΠ.
// Σημ.: ΟΧΙ omitempty — το fabric-contract-api-go schema validation
// τα θεωρεί required ανεξάρτητα από το JSON tag. Tα missing fields
// μένουν 0 (default float64), επιτρεπτό από το business logic.
//
// Δεν υπάρχει πεδίο BonusFactor: η μοναδική προσαύξηση της ΚΑΠ μας είναι του νέου
// γεωργού και ζει στο YoungFarmerBonus. Ένα δεύτερο αντίγραφο στο CIS-YF ήταν νεκρό
// (κανείς δεν το διάβαζε) και αντέφασκε με το ζωντανό — αφαιρέθηκε ώστε να μην
// υπάρχει αριθμός που δείχνει σαν κανόνας χωρίς να είναι.
type PaymentScheme struct {
	Name                string  `json:"name"`
	BaseValuePerHectare float64 `json:"baseValuePerHectare"`
	MaxPaymentEuros     float64 `json:"maxPaymentEuros"`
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
