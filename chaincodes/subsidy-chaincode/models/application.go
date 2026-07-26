package models

// SubsidyApplication η κεντρική οντότητα — μία ΕΑΕ ανά αγρότη ανά χρόνο.
// State key: APPLICATION::{applicationId}
//
// ApplicationID = ctx.GetStub().GetTxID() κατά την υποβολή.
// Deterministic, unique, χωρίς εξωτερικό UUID generator.
//
// Σημείωση: ένας αγρότης μπορεί να έχει πολλές αιτήσεις ανά έτος αν
// η προηγούμενη ακυρωθεί (CANCELLED) — γι' αυτό δεν χρησιμοποιούμε
// deterministic key farmerId+year εδώ (σε αντίθεση με το EntitlementRequest).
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
	//   NetAmount      = FinalAmount  (τελικό πληρωτέο == PaymentOrder.Amount)
	//   EligibleAmount = GrossAmount  (επιλέξιμο προ ποινής)
	//   PenaltyPercent = PenaltyFraction × 100
	EligibleAmount float64 `json:"eligibleAmount,omitempty"`
	PenaltyPercent float64 `json:"penaltyPercent,omitempty"`
	NetAmount      float64 `json:"netAmount,omitempty"`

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
