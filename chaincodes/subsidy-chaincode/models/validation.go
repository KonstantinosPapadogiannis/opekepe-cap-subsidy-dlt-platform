package models

// TaxValidation αποτέλεσμα φορολογικής επαλήθευσης από AADE.
// State key: VALIDATION::{applicationId}::TAX
type TaxValidation struct {
	DocType       string             `json:"docType"` // "tax_validation"
	ValidationID  string             `json:"validationId"` // "{applicationId}_TAX"
	ApplicationID string             `json:"applicationId"`
	FarmerID      string             `json:"farmerId"`
	Status        VerificationStatus `json:"status"`

	// AADE επιβεβαιώνει category — επηρεάζει Young Farmer bonus logic
	ConfirmedCategory FarmerCategory `json:"confirmedCategory"`
	TaxCompliant      bool           `json:"taxCompliant"`
	InsuranceActive   bool           `json:"insuranceActive"`

	ValidatedBy   string `json:"validatedBy"` // "AADEMSP"
	ValidatedAt   string `json:"validatedAt"`
	RejectionCode string `json:"rejectionCode,omitempty"`
	// ΑΦΜ, οφειλές, λεπτομέρειες → PDC CollectionAADE
}

// LandValidation αποτέλεσμα επαλήθευσης αγροτεμαχίων από Περιφέρεια.
// State key: VALIDATION::{applicationId}::LAND
//
// HectareDiffPct = abs(DeclaredHa - ValidatedHa) / ValidatedHa
// Αυτό χρησιμοποιεί το EligibilityContract για penalty calculation.
type LandValidation struct {
	DocType       string             `json:"docType"` // "land_validation"
	ValidationID  string             `json:"validationId"` // "{applicationId}_LAND"
	ApplicationID string             `json:"applicationId"`
	FarmerID      string             `json:"farmerId"`
	Status        VerificationStatus `json:"status"`

	DeclaredHa     float64 `json:"declaredHa"`     // copy από application (για audit)
	ValidatedHa    float64 `json:"validatedHa"`    // Regional LPIS confirmed
	HectareDiffPct float64 `json:"hectareDiffPct"` // υπολογίζεται από Regional

	ValidatedBy   string `json:"validatedBy"` // "RegionalMSP"
	ValidatedAt   string `json:"validatedAt"`
	RejectionCode string `json:"rejectionCode,omitempty"`
	// Coordinates, parcel details → PDC CollectionRegional

	// Σύνολο των καθεστώτων που η Περιφέρεια πιστοποίησε ως επιλέξιμα σε ≥1 αγροτεμάχιο
	// του αγρότη (union). Δημόσιο (δεν είναι προσωπικό δεδομένο — κατηγοριοποίηση γης),
	// ώστε η αξιολόγηση επιλεξιμότητας να ελέγχει συμβατότητα προγράμματος–αγροτεμαχίου
	// χωρίς ανάγνωση του PDC. Παράγεται από τα ίδια parcels που μπαίνουν στο PDC.
	CertifiedSchemes []string `json:"certifiedSchemes,omitempty" metadata:",optional"`
}

// --- Private Data Collection structs ---

// TaxValidationPrivate αποθηκεύεται ΜΟΝΟ στο opekepe-aade-collection.
// PDC key: TAX_PRIVATE::{applicationId}
type TaxValidationPrivate struct {
	ApplicationID string  `json:"applicationId"`
	TaxID         string  `json:"taxId"` // ΑΦΜ
	DebtAmount    float64 `json:"debtAmount"`
	ClearanceDate string  `json:"clearanceDate,omitempty"`
}

// LandValidationPrivate αποθηκεύεται ΜΟΝΟ στο opekepe-regional-collection.
// PDC key: LAND_PRIVATE::{applicationId}
type LandValidationPrivate struct {
	ApplicationID    string           `json:"applicationId"`
	ValidatedParcels []ValidatedParcel `json:"validatedParcels"`
}
