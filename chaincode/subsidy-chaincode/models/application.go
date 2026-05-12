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

	// Forward references — συμπληρώνονται καθώς εξελίσσεται η ροή
	TaxValidationID  string `json:"taxValidationId,omitempty"`
	LandValidationID string `json:"landValidationId,omitempty"`
	EligibilityID    string `json:"eligibilityId,omitempty"`
	DecisionID       string `json:"decisionId,omitempty"`
	PaymentOrderID   string `json:"paymentOrderId,omitempty"`
}
