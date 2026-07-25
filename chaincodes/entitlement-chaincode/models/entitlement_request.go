package models

// EntitlementRequest υποβάλλεται από αγρότη μία φορά ανά ΚΑΠ περίοδο.
// State key: ENT_REQ::{farmerId}::{kapPeriod}
// RequestID = farmerId + "_" + kapPeriod — deterministic, αποτρέπει duplicates.
type EntitlementRequest struct {
	DocType   string `json:"docType"`   // "entitlement_request"
	RequestID string `json:"requestId"` // "{farmerId}_{kapPeriod}"
	FarmerID  string `json:"farmerId"`  // ΑΦΜ αγρότη
	KAPPeriod string `json:"kapPeriod"` // "2023-2027"

	Status   RequestStatus  `json:"status"`
	Category FarmerCategory `json:"farmerCategory"` // PROFESSIONAL | YOUNG

	// Δηλωμένα αγροτεμάχια — θα συγκριθούν με Regional validation
	DeclaredParcels []DeclaredParcel `json:"declaredParcels"`
	TotalDeclaredHa float64          `json:"totalDeclaredHa"`

	// IPFS document hashes — ποτέ τα ίδια τα αρχεία
	Documents EntitlementDocuments `json:"documents"`

	SubmittedAt string `json:"submittedAt"` // RFC3339
	UpdatedAt   string `json:"updatedAt"`

	// Forward references — συμπληρώνονται καθώς προχωρά η ροή
	AllocationID string `json:"allocationId,omitempty"`

	// Λόγος απόρριψης — συμπληρώνεται ΜΟΝΟ όταν Status == REJECTED, αντιγράφοντας τον
	// κωδικό της απορριφθείσας επαλήθευσης (ΑΑΔΕ ή Περιφέρειας) ώστε ο αγρότης να δει
	// γιατί. Γνήσια optional (κενά για κάθε μη-απορριφθέν αίτημα) → omitempty +
	// metadata:",optional" (schema-gotcha: το GetEntitlementRequest επιστρέφει typed struct).
	RejectionCode   string `json:"rejectionCode,omitempty" metadata:",optional"`
	RejectionReason string `json:"rejectionReason,omitempty" metadata:",optional"`
}

// DeclaredParcel ένα αγροτεμάχιο όπως το δηλώνει ο αγρότης.
type DeclaredParcel struct {
	ParcelID    string  `json:"parcelId"`    // LPIS parcel reference
	Hectares    float64 `json:"hectares"`
	LandUseCode string  `json:"landUseCode"` // EU LPIS land use classification
}

// EntitlementDocuments IPFS hashes για κάθε απαιτούμενο έγγραφο.
type EntitlementDocuments struct {
	IdentityIPFS       string   `json:"identityIpfs"`
	MAAIPFSHashes      []string `json:"maaIpfsHashes"`       // Μητρώο Αγροτών & Αγροτικών Εκμεταλλεύσεων
	TaxDeclarationIPFS string   `json:"taxDeclarationIpfs"`
	InsuranceCertIPFS  string   `json:"insuranceCertIpfs"`
	TitleDeedIPFS      []string `json:"titleDeedIpfsHashes"`
	TopographicIPFS    []string `json:"topographicIpfsHashes"`
	DegreeIPFS         string   `json:"degreeIpfs,omitempty"` // μόνο για YOUNG farmers
}
