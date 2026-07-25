package models

// Farmer αντιπροσωπεύει εγγεγραμμένο αγρότη στο σύστημα.
// State key: FARMER::{farmerId}
// Lookup pointer: FARMER_FABRIC::{fabricId} → farmerId
//
// ΟΧΙ omitempty — fabric-contract-api-go schema validation τα θεωρεί required
// ανεξάρτητα από το JSON tag.
type Farmer struct {
	DocType   string         `json:"docType"`   // "farmer"
	FarmerID  string         `json:"farmerId"`  // ΑΦΜ — primary key
	FabricID  string         `json:"fabricId"`  // X.509 CN (π.χ. "farmer_123456789")
	FullName  string         `json:"fullName"`
	Category  FarmerCategory `json:"category"`  // PROFESSIONAL | YOUNG
	BirthYear int            `json:"birthYear"` // π.χ. 1985
	Active    bool           `json:"active"`

	// DegreeIPFS: CID του πτυχίου νέου γεωργού στο private IPFS/Kubo — μόνο για YOUNG,
	// γράφεται στην έγκριση της εγγραφής ως αμετάβλητο audit link.
	//
	// ΜΟΝΑΔΙΚΗ εξαίρεση στο «ΟΧΙ omitempty» παραπάνω: το πεδίο είναι γνήσια optional
	// (κενό για PROFESSIONAL + κάθε υπάρχοντα farmer). Χρειάζεται ΚΑΙ metadata:",optional"
	// (αλλιώς το auto-schema το κάνει required → 500 σε παλιές εγγραφές μέσω GetFarmer)
	// ΚΑΙ json omitempty (ώστε το κενό string να παραλείπεται τελείως από το payload).
	DegreeIPFS string `json:"degreeIpfs,omitempty" metadata:",optional"`

	RegisteredBy string `json:"registeredBy"` // MSP ID (OpekepeMSP)
	RegisteredAt string `json:"registeredAt"` // RFC3339
	UpdatedAt    string `json:"updatedAt"`
	TxID         string `json:"txId"`
}

const EventFarmerRegistered = "FARMER_REGISTERED"

// FarmerRegisteredPayload payload του FARMER_REGISTERED event.
type FarmerRegisteredPayload struct {
	FarmerID string `json:"farmerId"`
	FabricID string `json:"fabricId"`
	Category string `json:"category"`
	TxID     string `json:"txId"`
}

const EventFarmerReactivated = "FARMER_REACTIVATED"

// FarmerReactivatedPayload payload του FARMER_REACTIVATED event
// (π.χ. μετά από ανάκτηση χαμένου wallet — recovery-request flow).
type FarmerReactivatedPayload struct {
	FarmerID string `json:"farmerId"`
	FabricID string `json:"fabricId"`
	TxID     string `json:"txId"`
}
