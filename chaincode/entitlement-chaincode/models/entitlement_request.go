package models

import shared "OPEKEPE-HLF/chaincode/policy-chaincode/models"

// EntitlementRequest υποβάλλεται από αγρότη μία φορά ανά ΚΑΠ περίοδο.
// State key: ENT_REQ::{farmerId}::{kapPeriod}
// RequestID = farmerId + "_" + kapPeriod — deterministic, αποτρέπει duplicates.
type EntitlementRequest struct {
	DocType  string `json:"docType"`  // "entitlement_request"
	RequestID string `json:"requestId"` // "{farmerId}_{kapPeriod}"
	FarmerID  string `json:"farmerId"`  // ΑΦΜ αγρότη
	KAPPeriod string `json:"kapPeriod"` // "2023-2027"

	Status   RequestStatus          `json:"status"`
	Category shared.FarmerCategory  `json:"farmerCategory"` // PROFESSIONAL | YOUNG

	// Δηλωμένα αγροτεμάχια — θα συγκριθούν με Regional validation
	DeclaredParcels []DeclaredParcel `json:"declaredParcels"`
	TotalDeclaredHa float64          `json:"totalDeclaredHa"`

	// IPFS document hashes — ποτέ τα ίδια τα αρχεία
	Documents EntitlementDocuments `json:"documents"`

	SubmittedAt string `json:"submittedAt"` // RFC3339
	UpdatedAt   string `json:"updatedAt"`

	// Forward references — συμπληρώνονται καθώς προχωρά η ροή
	AllocationID string `json:"allocationId,omitempty"`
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
