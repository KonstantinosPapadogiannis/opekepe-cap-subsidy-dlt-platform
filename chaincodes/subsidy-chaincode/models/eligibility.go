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

	// ΛΠ-09: ο λόγος αποκλεισμού όπως τον δηλώνει το σημείο που τον επέβαλε.
	//
	// Πριν από αυτά τα πεδία ο κωδικός ανακατασκευαζόταν εκ των υστέρων στο
	// deriveRejectionReason κοιτάζοντας ξανά την κατάσταση. Λειτουργούσε όσο υπήρχαν
	// τρεις λόγοι· κάθε νέος λόγος κατέληγε σιωπηλά στο πλησιέστερο παλιό μήνυμα
	// (π.χ. έκταση κάτω από το ελάχιστο → «δεν υπάρχουν δικαιώματα»).
	// Κενό = αξιολόγηση προγενέστερη του πεδίου· ο κωδικός εξάγεται όπως πριν.
	ExclusionCode   string `json:"exclusionCode,omitempty" metadata:",optional"`
	ExclusionReason string `json:"exclusionReason,omitempty" metadata:",optional"`

	// ΛΠ-09: true όταν η έκταση κόπηκε στο eligibility.maxHectares της πολιτικής, ώστε ο
	// αγρότης να μπορεί να δει ΓΙΑΤΙ πληρώνεται για λιγότερα εκτάρια από όσα δήλωσε.
	CappedByMaxHectares bool `json:"cappedByMaxHectares,omitempty" metadata:",optional"`

	// Υπολογισμός BES
	GrossAmount       float64 `json:"grossAmount"`       // eligibleHa × entitlementValue
	PenaltyAmount     float64 `json:"penaltyAmount"`     // grossAmount × penaltyFraction
	NetEligibleAmount float64 `json:"netEligibleAmount"` // grossAmount - penaltyAmount

	// Young farmer supplement (αν category == YOUNG και policy το ορίζει)
	YoungFarmerSupplement float64 `json:"youngFarmerSupplement"`

	// ΛΠ-04 — true όταν ο αγρότης είναι μεν καταχωρημένος ως ΝΕΟΣ ΓΕΩΡΓΟΣ (με πτυχίο,
	// επιβεβαιωμένος και από την ΑΑΔΕ) αλλά έχει πλέον ξεπεράσει το ηλικιακό όριο της
	// πολιτικής, οπότε η προσαύξηση ΔΕΝ δίνεται. Η αίτηση εγκρίνεται κανονικά — χάνεται
	// μόνο το επιπλέον ποσοστό.
	//
	// Χρειάζεται ρητό πεδίο και δεν αρκεί το YoungFarmerSupplement == 0: το μηδέν
	// προκύπτει και από εντελώς άλλες αιτίες (επαγγελματίας αγρότης, μηδενική επιλέξιμη
	// έκταση, bonusFactor 0 στην πολιτική) και η πύλη δεν θα μπορούσε να ξεχωρίσει ποια
	// ισχύει — άρα ούτε να εξηγήσει στον αγρότη γιατί φέτος πήρε λιγότερα από πέρσι.
	// Additive.
	YoungFarmerAgeExceeded bool `json:"youngFarmerAgeExceeded,omitempty" metadata:",optional"`

	// Άθροισμα των συμπληρωματικών ενισχύσεων από τα υπόλοιπα καθεστώτα της policy
	// (CRISS, οικολογικά, συνδεδεμένες, ΑΝΓ, βιολογικά) — ό,τι προσθέτει το καθένα
	// πάνω από τη βασική εισοδηματική στήριξη. ΔΕΝ περιλαμβάνει BISS/CIS-YF, που
	// καταγράφονται στα NetEligibleAmount / YoungFarmerSupplement αντίστοιχα.
	SchemeSupplementTotal float64 `json:"schemeSupplementTotal"`

	// Τελικό ποσό που πηγαίνει στο PaymentOrder
	FinalAmount float64 `json:"finalAmount"`

	// Ανάλυση ανά καθεστώς — χρησιμοποιείται στο PaymentOrder και στην πύλη του αγρότη.
	//
	// ΣΥΜΒΟΛΑΙΟ: τα ποσά είναι ΠΡΑΓΜΑΤΙΚΑ (τι απέδωσε κάθε καθεστώς) και το άθροισμά
	// τους ισούται ΑΚΡΙΒΩΣ με το FinalAmount. Κλειδιά:
	//   "BISS"   → NetEligibleAmount (η βάση, μετά την ποινή και το πλαφόν δικαιωμάτων)
	//   "CIS-YF" → YoungFarmerSupplement (προσαύξηση νέου γεωργού)
	//   λοιπά    → η δική τους συμπληρωματική ενίσχυση από buildSchemeSupplements
	// Έως και τη σειρά 2 του chaincode το πεδίο ήταν αναλογική κατανομή ενός ήδη
	// κλειδωμένου συνόλου (ΛΠ-06) — δηλαδή τα καθεστώτα ήταν διακοσμητικά.
	SchemeAmounts map[string]float64 `json:"schemeAmounts"` // {"BISS": 3150, "ECO-ORGANIC": 1800}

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
