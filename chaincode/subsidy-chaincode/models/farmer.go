package models

import shared "OPEKEPE-HLF/chaincode/policy-chaincode/models"

// FarmerCategory alias για χρήση μέσα στο subsidy chaincode χωρίς import alias.
type FarmerCategory = shared.FarmerCategory

const (
	FarmerProfessional = shared.FarmerProfessional
	FarmerYoung        = shared.FarmerYoung
)

// FarmerProfile embedded struct — δεν αποθηκεύεται ως ξεχωριστό state.
// Χρησιμοποιείται μέσα στο SubsidyApplication και τα Validation records.
// Τα ευαίσθητα στοιχεία (ΑΦΜ, ΑΜΚΑ) πάνε στα PDC structs.
type FarmerProfile struct {
	FarmerID string         `json:"farmerId"`
	Category FarmerCategory `json:"category"`
}
