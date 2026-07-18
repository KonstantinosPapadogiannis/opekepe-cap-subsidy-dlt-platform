package models

// FarmerVerification εκδίδεται από AADE — επαλήθευση ταυτότητας & φορολογικής ενημερότητας.
// State key: ENT_VERIFY::{requestId}::FARMER
type FarmerVerification struct {
	DocType   string `json:"docType"` // "farmer_verification"
	RequestID string `json:"requestId"`
	FarmerID  string `json:"farmerId"`

	Status            VerificationStatus `json:"status"`
	ConfirmedCategory FarmerCategory     `json:"confirmedCategory"` // AADE επιβεβαιώνει
	TaxCompliant      bool                  `json:"taxCompliant"`
	InsuranceActive   bool                  `json:"insuranceActive"`

	VerifiedBy    string `json:"verifiedBy"` // "AADEMSP"
	VerifiedAt    string `json:"verifiedAt"`
	RejectionCode string `json:"rejectionCode,omitempty"`
	// Λεπτομέρειες ΑΦΜ, εισοδήματα → PDC CollectionAADE
}

// LandVerification εκδίδεται από Περιφέρεια — επαλήθευση αγροτεμαχίων μέσω LPIS.
// State key: ENT_VERIFY::{requestId}::LAND
type LandVerification struct {
	DocType   string `json:"docType"` // "land_verification"
	RequestID string `json:"requestId"`
	FarmerID  string `json:"farmerId"`

	Status      VerificationStatus `json:"status"`
	EligibleHa  float64            `json:"eligibleHa"`  // επαληθευμένα εκτάρια
	ParcelCount int                `json:"parcelCount"` // αριθμός αγροτεμαχίων

	VerifiedBy    string `json:"verifiedBy"` // "RegionalMSP"
	VerifiedAt    string `json:"verifiedAt"`
	RejectionCode string `json:"rejectionCode,omitempty"`
	// Coordinates, overlap data → PDC CollectionRegional
}

// --- Private Data Collection structs ---

// TaxVerificationPrivate αποθηκεύεται ΜΟΝΟ στο entitlement-opekepe-aade-collection.
// PDC key: ENT_PRIVATE::{requestId}::TAX
type TaxVerificationPrivate struct {
	RequestID       string  `json:"requestId"`
	TaxID           string  `json:"taxId"`   // ΑΦΜ
	AMKA            string  `json:"amka"`    // ΑΜΚΑ
	AnnualIncome    float64 `json:"annualIncome"`
	FarmerSinceYear int     `json:"farmerSinceYear"`
	InsuranceClass  string  `json:"insuranceClass"`
}

// LandVerificationPrivate αποθηκεύεται ΜΟΝΟ στο entitlement-opekepe-regional-collection.
// PDC key: ENT_PRIVATE::{requestId}::LAND
type LandVerificationPrivate struct {
	RequestID        string           `json:"requestId"`
	ValidatedParcels []VerifiedParcel `json:"validatedParcels"`
}

// VerifiedParcel αποτέλεσμα επαλήθευσης ενός αγροτεμαχίου.
type VerifiedParcel struct {
	ParcelID        string      `json:"parcelId"`
	EligibleHa      float64     `json:"eligibleHa"`
	Coordinates     [][]float64 `json:"coordinates"`      // GeoJSON polygon points [lon, lat]
	LandCategory    string      `json:"landCategory"`
	Municipality    string      `json:"municipality,omitempty"` // δήμος του αγροτεμαχίου
	OverlapDetected bool        `json:"overlapDetected"`  // σύγκρουση με άλλο αγρότη
}
