// Package mock implements the five mock external systems that the consortium
// backends consult before endorsing a transaction:
//
//   - AADE      → Mock Tax System (Φορολογικό Μητρώο / ΑΑΔΕ)
//   - Regional  → Mock Regional Land DB (Περιφερειακά αρχεία γης)
//   - OPEKEPE   → Mock LPIS / ΛΠΙΣ (national Land Parcel Identification System)
//   - Ministry  → Mock National Reserve (Εθνικό Απόθεμα Δικαιωμάτων)
//   - Bank      → Mock Core Banking (Σύστημα πληρωμών τράπεζας)
//
// The dataset below is keyed by ΑΦΜ and mirrors network/mock-data/*.json, so the
// behaviour of the backends matches the seeded scenarios exactly.
package mock

// TaxProfile is the AADE record for one farmer.
type TaxProfile struct {
	TaxCompliant      bool
	ConfirmedCategory string
	InsuranceActive   bool
	RejectionCode     string
	// Private (→ PDC, never public state)
	TaxID           string
	AMKA            string
	AnnualIncome    float64
	DebtAmount      float64
	ClearanceDate   string
	FarmerSinceYear int
	InsuranceClass  string
	TaxOffice       string
}

// LandParcel is one verified/validated parcel.
type LandParcel struct {
	ParcelID        string
	EligibleHa      float64 // entitlement view
	DeclaredHa      float64 // subsidy view
	ValidatedHa     float64 // subsidy view
	LandCategory    string
	OverlapDetected bool
	Coordinates     [][]float64
	EligibleSchemes []string
}

// LandProfile is the Regional Land DB record for one farmer, split into the
// entitlement-period view and the annual ΕΑΕ (subsidy) view.
type LandProfile struct {
	// Entitlement (ΚΑΠ period 2023-2027)
	EntEligibleHa  float64
	EntParcelCount int
	EntStatus      string
	EntRejection   string
	EntParcels     []LandParcel
	// Subsidy (ΕΑΕ year)
	SubDeclaredHa  float64
	SubValidatedHa float64
	SubDiffPct     float64
	SubStatus      string
	SubRejection   string
	SubParcels     []LandParcel
}

// BankProfile is the Core Banking record for one farmer.
type BankProfile struct {
	IBAN          string
	BankName      string
	SWIFT         string
	AccountHolder string
	// First execution attempt
	Success       bool
	BankReference string
	ErrorCode     string
	ErrorMessage  string
	// Retry (only meaningful for the PAYMENT_FAILURE scenario)
	RetrySuccess       bool
	RetryBankReference string
}

// FarmerProfile bundles every mock system's record for one farmer.
type FarmerProfile struct {
	FarmerID string
	FullName string
	Category string
	Scenario string
	Region   string
	Tax      TaxProfile
	Land     LandProfile
	Bank     BankProfile
}

// Dataset is the compiled-in mock data, keyed by ΑΦΜ. It is now EMPTY by design:
// the old 7 curated demo farmers (that were auto-seeded into each backend's
// Postgres on first boot and served as the no-DB fallback) have been removed.
// Test data now comes exclusively from the external-registry seed scripts
// (seed-all.sh), which starts from a real Taxisnet
// identity per farmer. The type definitions and Lookup below are kept so the
// mock consumers still compile; with an empty Dataset they simply report
// "not found", which is the correct behaviour for a DB-backed deployment.
var Dataset = map[string]FarmerProfile{}

// Lookup returns the farmer profile for an ΑΦΜ and whether it exists.
func Lookup(afm string) (FarmerProfile, bool) {
	p, ok := Dataset[afm]
	return p, ok
}
