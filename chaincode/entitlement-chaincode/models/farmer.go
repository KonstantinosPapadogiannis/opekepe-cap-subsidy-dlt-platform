package models

// Farmer αντιπροσωπεύει εγγεγραμμένο αγρότη στο σύστημα.
// State key: FARMER::{farmerId}
// Lookup pointer: FARMER_FABRIC::{fabricId} → farmerId
type Farmer struct {
	DocType   string         `json:"docType"`   // "farmer"
	FarmerID  string         `json:"farmerId"`  // ΑΦΜ — primary key
	FabricID  string         `json:"fabricId"`  // X.509 CN (π.χ. "farmer_123456789")
	FullName  string         `json:"fullName"`
	Category  FarmerCategory `json:"category"`  // PROFESSIONAL | YOUNG
	BirthYear int            `json:"birthYear"` // π.χ. 1985
	Active    bool           `json:"active"`

	RegisteredBy string `json:"registeredBy"` // MSP ID (OpekepeMSP)
	RegisteredAt string `json:"registeredAt"` // RFC3339
	UpdatedAt    string `json:"updatedAt"`
	TxID         string `json:"txId"`
}
