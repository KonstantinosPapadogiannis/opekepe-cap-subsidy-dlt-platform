package models

// SubsidyApplication η κεντρική οντότητα — μία ΕΝΕΡΓΗ ΕΑΕ ανά αγρότη ανά χρόνο.
// State key: APPLICATION::{applicationId}
//
// ApplicationID = ctx.GetStub().GetTxID() κατά την υποβολή· παραμένει το ίδιο
// για όλη τη ζωή της αίτησης, ακόμη κι όταν επεξεργάζεται (UpdateApplication).
//
// Η μοναδικότητα ανά (farmerId, submissionYear) επιβάλλεται από ξεχωριστό
// deterministic marker key, ACTIVE_APP::{farmerId}::{year} (models.PrefixActiveApp) —
// όχι από το ίδιο το primary key, αφού αυτό παραμένει TxID-based. Όσο υπάρχει
// ενεργό marker για το έτος, νέα RegisterApplication απορρίπτεται· ο αγρότης
// επεξεργάζεται την υπάρχουσα (UpdateApplication) αντί να ανοίγει δεύτερη —
// ακριβώς όπως στο EntitlementRequest, με τη διαφορά ότι εκεί το compound key
// ΕΙΝΑΙ το primary key, ενώ εδώ είναι ένα ξεχωριστό marker πάνω από το TxID.
// Το marker ελευθερώνεται μόνο σε CancelApplication, οπότε ο αγρότης μπορεί να
// υποβάλει ξανά από την αρχή.
type SubsidyApplication struct {
	DocType       string            `json:"docType"` // "subsidy_application"
	ApplicationID string            `json:"applicationId"` // TxID
	FarmerID      string            `json:"farmerId"`
	SubmissionYear int              `json:"submissionYear"` // 2026
	KAPPeriod     string            `json:"kapPeriod"`      // "2023-2027"
	Status        ApplicationStatus `json:"status"`

	// ΕΑΕ — τι δηλώνει ο αγρότης φέτος
	DeclaredParcels  []DeclaredSubsidyParcel `json:"declaredParcels"`
	TotalDeclaredHa  float64                 `json:"totalDeclaredHa"`
	RequestedSchemes []string                `json:"requestedSchemes"` // ["BPS"]

	// IPFS hashes supporting documents
	SupportingDocsIPFS []string `json:"supportingDocsIpfs,omitempty"`

	SubmittedAt string `json:"submittedAt"` // RFC3339 από GetTxTimestamp()
	UpdatedAt   string `json:"updatedAt"`

	// Denormalized snapshot του EligibilityAssessment — τίθεται μία φορά στο
	// AssessEligibility και μεταφέρεται αυτούσιο στα επόμενα status updates. Έτσι τα
	// status-list queries (QueryApplicationsByStatus / QueryByFarmer) που τροφοδοτούν
	// τις πύλες Τράπεζας & Αγρότη φέρουν το ποσό απευθείας, χωρίς δεύτερη ανάγνωση στο
	// ELIGIBILITY::{id}. omitempty ⇒ αιτήσεις πριν την αξιολόγηση (ή απορριφθείσες με
	// μηδενικό ποσό) δεν εκθέτουν το πεδίο και το UI δείχνει «—» αντί για «0 €».
	//   NetAmount        = FinalAmount    (τελικό πληρωτέο == PaymentOrder.Amount)
	//   EligibleAmount   = GrossAmount    (επιλέξιμο προ ποινής, ΜΟΝΟ η βάση BISS)
	//   PenaltyPercent   = PenaltyFraction × 100
	//   PenaltyAmount    = PenaltyAmount  (η μείωση σε ευρώ ΑΥΤΟΥ του σταδίου)
	//   SupplementAmount = YoungFarmerSupplement + SchemeSupplementTotal
	//
	// Το PenaltyAmount είναι απαραίτητο ξεχωριστά: πριν την προσθετικότητα των
	// καθεστώτων το UI έβγαζε τη μείωση με αφαίρεση (EligibleAmount − NetAmount),
	// που παύει να ισχύει από τη στιγμή που το NetAmount περιέχει συμπληρώματα.
	EligibleAmount   float64 `json:"eligibleAmount,omitempty"`
	PenaltyPercent   float64 `json:"penaltyPercent,omitempty"`
	NetAmount        float64 `json:"netAmount,omitempty"`
	PenaltyAmount    float64 `json:"penaltyAmount,omitempty"`
	SupplementAmount float64 `json:"supplementAmount,omitempty"`

	// ΛΠ-09 — τα εκτάρια που πράγματι μέτρησαν, και αν αυτά κόπηκαν στο
	// eligibility.maxHectares της ενεργής πολιτικής. Χωρίς αυτά η πύλη του αγρότη
	// μπορούσε να δείξει μόνο τα ΔΗΛΩΘΕΝΤΑ εκτάρια, οπότε κάθε περικοπή (πλαφόν ή
	// έκταση κάτω από το ελάχιστο) έμοιαζε με ανεξήγητη διαφορά στο ποσό. Additive.
	EligibleHectares    float64 `json:"eligibleHectares,omitempty" metadata:",optional"`
	CappedByMaxHectares bool    `json:"cappedByMaxHectares,omitempty" metadata:",optional"`

	// Η έκταση που επιβεβαίωσε το ΛΠΙΣ. Χρειάζεται για να εξηγηθεί η ΥΠΟ-δήλωση: όταν ο
	// αγρότης δηλώνει λιγότερα από όσα του αναγνωρίζονται, δεν επιβάλλεται καμία ποινή
	// (Καν. (ΕΕ) 640/2014 άρ. 19 — τιμωρείται μόνο η έκταση που δεν υπάρχει) αλλά
	// πληρώνεται για τα ΔΗΛΩΘΕΝΤΑ. Χωρίς αυτό το νούμερο η πύλη δεν μπορεί να πει στον
	// αγρότη ότι άφησε έκταση αδήλωτη — θα έβλεπε μόνο ένα μικρότερο ποσό χωρίς αιτία.
	// Additive, ίδιο pattern με τα δύο παραπάνω.
	ValidatedHectares float64 `json:"validatedHectares,omitempty" metadata:",optional"`

	// ΛΠ-04 — ο αγρότης είναι καταχωρημένος ως ΝΕΟΣ ΓΕΩΡΓΟΣ αλλά ξεπέρασε το ηλικιακό
	// όριο, οπότε η προσαύξηση δεν δόθηκε. Χωρίς αυτό, η μείωση του ποσού σε σχέση με
	// πέρσι δεν έχει καμία ορατή εξήγηση στην πύλη. Additive.
	YoungFarmerAgeExceeded bool `json:"youngFarmerAgeExceeded,omitempty" metadata:",optional"`

	// Ανάλυση του πληρωτέου ανά καθεστώς — αθροίζει ακριβώς στο NetAmount.
	// Βλ. EligibilityAssessment.SchemeAmounts για το συμβόλαιο των κλειδιών.
	SchemeAmounts map[string]float64 `json:"schemeAmounts,omitempty" metadata:",optional"`

	// Καθεστώτα που ζητήθηκαν αλλά αφαιρέθηκαν στην αξιολόγηση επειδή δεν ήταν
	// πιστοποιημένα από την Περιφέρεια σε κανένα αγροτεμάχιο (μερική έγκριση).
	IneligibleSchemes []string `json:"ineligibleSchemes,omitempty" metadata:",optional"`

	// Forward references — συμπληρώνονται καθώς εξελίσσεται η ροή
	TaxValidationID  string `json:"taxValidationId,omitempty"`
	LandValidationID string `json:"landValidationId,omitempty"`
	EligibilityID    string `json:"eligibilityId,omitempty"`
	DecisionID       string `json:"decisionId,omitempty"`
	PaymentOrderID   string `json:"paymentOrderId,omitempty"`

	// Λόγος απόρριψης — in-memory enrichment στο GetApplicationStatus από το DECISION
	// record (όταν status == REJECTED), ώστε ο αγρότης να δει ΓΙΑΤΙ. Optional· δεν
	// persist-άρεται εδώ (ζει στο ApprovalDecision).
	RejectionCode   string `json:"rejectionCode,omitempty" metadata:",optional"`
	RejectionReason string `json:"rejectionReason,omitempty" metadata:",optional"`
}
