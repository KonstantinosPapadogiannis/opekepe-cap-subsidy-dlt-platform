package models

import sharedmodels "OPEKEPE-HLF/chaincode/models"

// FarmerCategory είναι type alias του shared package.
type FarmerCategory = sharedmodels.FarmerCategory

const (
	FarmerProfessional = sharedmodels.FarmerProfessional
	FarmerYoung        = sharedmodels.FarmerYoung
)

// FarmerProfile embedded struct — δεν αποθηκεύεται ως ξεχωριστό state.
// Χρησιμοποιείται μέσα στο SubsidyApplication και τα Validation records.
// Τα ευαίσθητα στοιχεία (ΑΦΜ, ΑΜΚΑ) πάνε στα PDC structs.
type FarmerProfile struct {
	FarmerID string         `json:"farmerId"`
	Category FarmerCategory `json:"category"`
}
