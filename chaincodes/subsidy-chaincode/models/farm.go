package models

// Σταθερές για EU land use types (LPIS classification).
const (
	LandUseArable       = "AC"  // Arable Crops
	LandUsePermanentCrop = "PC" // Permanent Crops (αμπέλια, ελαιώνες κλπ)
	LandUsePermanentGrass = "PG" // Permanent Grassland
	LandUseFallow       = "FA"  // Fallow
)

// DeclaredSubsidyParcel ένα αγροτεμάχιο στην ΕΑΕ.
// Embedded στο SubsidyApplication — δεν αποθηκεύεται ξεχωριστά.
type DeclaredSubsidyParcel struct {
	ParcelID        string   `json:"parcelId"`        // LPIS reference
	DeclaredHa      float64  `json:"declaredHa"`
	CropCode        string   `json:"cropCode"`        // EU crop code
	LandUseType     string   `json:"landUseType"`     // AC | PC | PG | FA
	Municipality    string   `json:"municipality"`    // δήμος/κοινότητα όπως στο ΛΠΙΣ
	EligibleSchemes []string `json:"eligibleSchemes"` // καθεστώτα που ζητά ο αγρότης
}

// ValidatedParcel αποτέλεσμα επαλήθευσης ενός αγροτεμαχίου από την Περιφέρεια.
// Αποθηκεύεται στο PDC (LandValidationPrivate) — ποτέ στο public state.
type ValidatedParcel struct {
	ParcelID        string      `json:"parcelId"`
	DeclaredHa      float64     `json:"declaredHa"`
	ValidatedHa     float64     `json:"validatedHa"`
	Coordinates     [][]float64 `json:"coordinates"`     // GeoJSON polygon [lon, lat]
	OverlapDetected bool        `json:"overlapDetected"` // σύγκρουση με άλλο αγρότη
	EligibleSchemes []string    `json:"eligibleSchemes"` // όπως επιβεβαιώθηκε
}
