package models

// FarmerCategory τοπικός ορισμός — οι τιμές πρέπει να ταυτίζονται με αυτές
// του policy-chaincode (string ισότητα μέσω JSON).
type FarmerCategory string

const (
	FarmerProfessional FarmerCategory = "PROFESSIONAL"
	FarmerYoung        FarmerCategory = "YOUNG"
)

// FarmerProfile embedded struct — δεν αποθηκεύεται ως ξεχωριστό state.
// Χρησιμοποιείται μέσα στο SubsidyApplication και τα Validation records.
// Τα ευαίσθητα στοιχεία (ΑΦΜ, ΑΜΚΑ) πάνε στα PDC structs.
type FarmerProfile struct {
	FarmerID string         `json:"farmerId"`
	Category FarmerCategory `json:"category"`
}
