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

// Dataset is the canonical mock data, keyed by ΑΦΜ.
var Dataset = map[string]FarmerProfile{

	// ── 1. Νικόλαος Παπαδόπουλος — HAPPY_PATH_PROFESSIONAL ──────────────────────
	"800123456": {
		FarmerID: "800123456", FullName: "Νικόλαος Παπαδόπουλος", Category: "PROFESSIONAL",
		Scenario: "HAPPY_PATH_PROFESSIONAL", Region: "Θεσσαλία",
		Tax: TaxProfile{
			TaxCompliant: true, ConfirmedCategory: "PROFESSIONAL", InsuranceActive: true,
			TaxID: "800123456", AMKA: "12051975012345", AnnualIncome: 68450.00, DebtAmount: 0,
			ClearanceDate: "2026-02-15T00:00:00Z", FarmerSinceYear: 2000, InsuranceClass: "ΟΓΑ-Κλάση2",
			TaxOffice: "ΔΟΥ Λάρισας",
		},
		Land: LandProfile{
			EntEligibleHa: 45.20, EntParcelCount: 3, EntStatus: "VERIFIED",
			EntParcels: []LandParcel{
				{ParcelID: "GR_LA_4101_0012_001", EligibleHa: 22.50, LandCategory: "ARABLE_IRRIGATED", Coordinates: [][]float64{{22.3850, 39.6180}, {22.4020, 39.6180}, {22.4020, 39.6080}, {22.3850, 39.6080}, {22.3850, 39.6180}}},
				{ParcelID: "GR_LA_4101_0023_001", EligibleHa: 12.70, LandCategory: "ARABLE_IRRIGATED", Coordinates: [][]float64{{22.4100, 39.6250}, {22.4230, 39.6250}, {22.4230, 39.6180}, {22.4100, 39.6180}, {22.4100, 39.6250}}},
				{ParcelID: "GR_LA_4101_0045_001", EligibleHa: 10.00, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{22.4350, 39.6320}, {22.4480, 39.6320}, {22.4480, 39.6250}, {22.4350, 39.6250}, {22.4350, 39.6320}}},
			},
			SubDeclaredHa: 45.20, SubValidatedHa: 45.20, SubDiffPct: 0.00, SubStatus: "VERIFIED",
			SubParcels: []LandParcel{
				{ParcelID: "GR_LA_4101_0012_001", DeclaredHa: 22.50, ValidatedHa: 22.50, EligibleSchemes: []string{"BISS", "CRISS", "CIS-COTTON"}},
				{ParcelID: "GR_LA_4101_0023_001", DeclaredHa: 12.70, ValidatedHa: 12.70, EligibleSchemes: []string{"BISS", "CIS-COTTON"}},
				{ParcelID: "GR_LA_4101_0045_001", DeclaredHa: 10.00, ValidatedHa: 10.00, EligibleSchemes: []string{"BISS", "CIS-DURUM"}},
			},
		},
		Bank: BankProfile{
			IBAN: "GR1601101290000012980220693", BankName: "Τράπεζα Πειραιώς", SWIFT: "PIRBGRAA",
			AccountHolder: "ΠΑΠΑΔΟΠΟΥΛΟΣ ΝΙΚΟΛΑΟΣ", Success: true, BankReference: "PIRBGRAA20260915001234",
		},
	},

	// ── 2. Δημήτρης Αλεξίου — HAPPY_PATH_YOUNG ──────────────────────────────────
	"600345678": {
		FarmerID: "600345678", FullName: "Δημήτρης Αλεξίου", Category: "YOUNG",
		Scenario: "HAPPY_PATH_YOUNG", Region: "Κεντρική Μακεδονία",
		Tax: TaxProfile{
			TaxCompliant: true, ConfirmedCategory: "YOUNG", InsuranceActive: true,
			TaxID: "600345678", AMKA: "15072001067890", AnnualIncome: 18200.00, DebtAmount: 0,
			ClearanceDate: "2026-03-01T00:00:00Z", FarmerSinceYear: 2022, InsuranceClass: "ΕΦΚΑ-Αγρότες",
			TaxOffice: "ΔΟΥ Κιλκίς",
		},
		Land: LandProfile{
			EntEligibleHa: 18.50, EntParcelCount: 2, EntStatus: "VERIFIED",
			EntParcels: []LandParcel{
				{ParcelID: "GR_KI_5601_0234_001", EligibleHa: 12.00, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{22.8620, 41.0020}, {22.8750, 41.0020}, {22.8750, 40.9940}, {22.8620, 40.9940}, {22.8620, 41.0020}}},
				{ParcelID: "GR_KI_5601_0235_001", EligibleHa: 6.50, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{22.8820, 41.0080}, {22.8920, 41.0080}, {22.8920, 41.0020}, {22.8820, 41.0020}, {22.8820, 41.0080}}},
			},
			SubDeclaredHa: 18.50, SubValidatedHa: 18.50, SubDiffPct: 0.00, SubStatus: "VERIFIED",
			SubParcels: []LandParcel{
				{ParcelID: "GR_KI_5601_0234_001", DeclaredHa: 12.00, ValidatedHa: 12.00, EligibleSchemes: []string{"BISS", "CRISS", "CIS-YF"}},
				{ParcelID: "GR_KI_5601_0235_001", DeclaredHa: 6.50, ValidatedHa: 6.50, EligibleSchemes: []string{"BISS", "CIS-PROTEIN", "CIS-YF"}},
			},
		},
		Bank: BankProfile{
			IBAN: "GR4201101050000010528019125", BankName: "Εθνική Τράπεζα", SWIFT: "ETHNGRAA",
			AccountHolder: "ΑΛΕΞΙΟΥ ΔΗΜΗΤΡΙΟΣ", Success: true, BankReference: "ETHNGRAA20260916002345",
		},
	},

	// ── 3. Ελένη Γεωργίου — PENALTY_15PCT ───────────────────────────────────────
	"700234567": {
		FarmerID: "700234567", FullName: "Ελένη Γεωργίου", Category: "PROFESSIONAL",
		Scenario: "PENALTY_15PCT", Region: "Πελοπόννησος",
		Tax: TaxProfile{
			TaxCompliant: true, ConfirmedCategory: "PROFESSIONAL", InsuranceActive: true,
			TaxID: "700234567", AMKA: "22031982034567", AnnualIncome: 42300.00, DebtAmount: 0,
			ClearanceDate: "2026-01-20T00:00:00Z", FarmerSinceYear: 2005, InsuranceClass: "ΟΓΑ-Κλάση2",
			TaxOffice: "ΔΟΥ Καλαμάτας",
		},
		Land: LandProfile{
			EntEligibleHa: 25.50, EntParcelCount: 4, EntStatus: "VERIFIED",
			EntParcels: []LandParcel{
				{ParcelID: "GR_ME_2901_0078_001", EligibleHa: 8.50, LandCategory: "PERMANENT_CROP_OLIVE", Coordinates: [][]float64{{21.9820, 37.1650}, {21.9940, 37.1650}, {21.9940, 37.1580}, {21.9820, 37.1580}, {21.9820, 37.1650}}},
				{ParcelID: "GR_ME_2901_0079_001", EligibleHa: 10.00, LandCategory: "PERMANENT_CROP_OLIVE", Coordinates: [][]float64{{22.0050, 37.1720}, {22.0190, 37.1720}, {22.0190, 37.1640}, {22.0050, 37.1640}, {22.0050, 37.1720}}},
				{ParcelID: "GR_ME_2901_0080_001", EligibleHa: 7.00, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{22.0250, 37.1800}, {22.0370, 37.1800}, {22.0370, 37.1730}, {22.0250, 37.1730}, {22.0250, 37.1800}}},
				{ParcelID: "GR_ME_2901_0081_001", EligibleHa: 0.00, LandCategory: "PERMANENT_CROP_OLIVE", OverlapDetected: true, Coordinates: [][]float64{{22.0450, 37.1870}, {22.0570, 37.1870}, {22.0570, 37.1800}, {22.0450, 37.1800}, {22.0450, 37.1870}}},
			},
			SubDeclaredHa: 30.00, SubValidatedHa: 25.50, SubDiffPct: 0.15, SubStatus: "VERIFIED",
			SubParcels: []LandParcel{
				{ParcelID: "GR_ME_2901_0078_001", DeclaredHa: 8.50, ValidatedHa: 8.50, EligibleSchemes: []string{"BISS"}},
				{ParcelID: "GR_ME_2901_0079_001", DeclaredHa: 10.00, ValidatedHa: 10.00, EligibleSchemes: []string{"BISS", "CRISS"}},
				{ParcelID: "GR_ME_2901_0080_001", DeclaredHa: 7.00, ValidatedHa: 7.00, EligibleSchemes: []string{"BISS", "CIS-PROTEIN"}},
				{ParcelID: "GR_ME_2901_0081_001", DeclaredHa: 4.50, ValidatedHa: 0.00, OverlapDetected: true, EligibleSchemes: []string{}},
			},
		},
		Bank: BankProfile{
			IBAN: "GR7101101670000016720149653", BankName: "Alpha Bank", SWIFT: "CRBAGRAA",
			AccountHolder: "ΓΕΩΡΓΙΟΥ ΕΛΕΝΗ", Success: true, BankReference: "CRBAGRAA20260917003456",
		},
	},

	// ── 4. Σοφία Χαλκιά — YOUNG_ORGANIC ─────────────────────────────────────────
	"711456789": {
		FarmerID: "711456789", FullName: "Σοφία Χαλκιά", Category: "YOUNG",
		Scenario: "YOUNG_ORGANIC", Region: "Κρήτη",
		Tax: TaxProfile{
			TaxCompliant: true, ConfirmedCategory: "YOUNG", InsuranceActive: true,
			TaxID: "711456789", AMKA: "08091999045678", AnnualIncome: 29750.00, DebtAmount: 0,
			ClearanceDate: "2026-02-28T00:00:00Z", FarmerSinceYear: 2021, InsuranceClass: "ΕΦΚΑ-Αγρότες",
			TaxOffice: "ΔΟΥ Ηρακλείου Α",
		},
		Land: LandProfile{
			EntEligibleHa: 22.00, EntParcelCount: 3, EntStatus: "VERIFIED",
			EntParcels: []LandParcel{
				{ParcelID: "GR_HE_7101_0156_001", EligibleHa: 8.00, LandCategory: "PERMANENT_CROP_OLIVE_ORGANIC", Coordinates: [][]float64{{25.0850, 35.3250}, {25.0980, 35.3250}, {25.0980, 35.3180}, {25.0850, 35.3180}, {25.0850, 35.3250}}},
				{ParcelID: "GR_HE_7101_0157_001", EligibleHa: 7.50, LandCategory: "ARABLE_ORGANIC", Coordinates: [][]float64{{25.1050, 35.3320}, {25.1170, 35.3320}, {25.1170, 35.3250}, {25.1050, 35.3250}, {25.1050, 35.3320}}},
				{ParcelID: "GR_HE_7101_0158_001", EligibleHa: 6.50, LandCategory: "ARABLE_ORGANIC", Coordinates: [][]float64{{25.1250, 35.3400}, {25.1360, 35.3400}, {25.1360, 35.3330}, {25.1250, 35.3330}, {25.1250, 35.3400}}},
			},
			SubDeclaredHa: 22.00, SubValidatedHa: 22.00, SubDiffPct: 0.00, SubStatus: "VERIFIED",
			SubParcels: []LandParcel{
				{ParcelID: "GR_HE_7101_0156_001", DeclaredHa: 8.00, ValidatedHa: 8.00, EligibleSchemes: []string{"BISS", "ECO-ORGANIC", "ORG-MAINTAIN", "CIS-YF"}},
				{ParcelID: "GR_HE_7101_0157_001", DeclaredHa: 7.50, ValidatedHa: 7.50, EligibleSchemes: []string{"BISS", "ECO-ORGANIC", "CIS-YF"}},
				{ParcelID: "GR_HE_7101_0158_001", DeclaredHa: 6.50, ValidatedHa: 6.50, EligibleSchemes: []string{"BISS", "ECO-ORGANIC", "CIS-YF"}},
			},
		},
		Bank: BankProfile{
			IBAN: "GR8701101400000014028093741", BankName: "Εθνική Τράπεζα", SWIFT: "ETHNGRAA",
			AccountHolder: "ΧΑΛΚΙΑ ΣΟΦΙΑ", Success: true, BankReference: "ETHNGRAA20260918004567",
		},
	},

	// ── 5. Γιώργος Μαυρίδης — TAX_REJECTION ─────────────────────────────────────
	"722567890": {
		FarmerID: "722567890", FullName: "Γιώργος Μαυρίδης", Category: "PROFESSIONAL",
		Scenario: "TAX_REJECTION", Region: "Δυτική Ελλάδα",
		Tax: TaxProfile{
			TaxCompliant: false, ConfirmedCategory: "PROFESSIONAL", InsuranceActive: true,
			RejectionCode: "OUTSTANDING_TAX_DEBT_OVER_5000_EUR",
			TaxID:         "722567890", AMKA: "30111969056789", AnnualIncome: 31200.00, DebtAmount: 8500.00,
			ClearanceDate: "", FarmerSinceYear: 1995, InsuranceClass: "ΟΓΑ-Κλάση1",
			TaxOffice: "ΔΟΥ Πατρών",
		},
		Land: LandProfile{
			EntEligibleHa: 12.00, EntParcelCount: 2, EntStatus: "VERIFIED",
			EntParcels: []LandParcel{
				{ParcelID: "GR_AC_1301_0345_001", EligibleHa: 7.00, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{21.7280, 38.2420}, {21.7400, 38.2420}, {21.7400, 38.2350}, {21.7280, 38.2350}, {21.7280, 38.2420}}},
				{ParcelID: "GR_AC_1301_0346_001", EligibleHa: 5.00, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{21.7480, 38.2500}, {21.7580, 38.2500}, {21.7580, 38.2430}, {21.7480, 38.2430}, {21.7480, 38.2500}}},
			},
			SubDeclaredHa: 12.00, SubValidatedHa: 12.00, SubDiffPct: 0.00, SubStatus: "VERIFIED",
			SubParcels: []LandParcel{
				{ParcelID: "GR_AC_1301_0345_001", DeclaredHa: 7.00, ValidatedHa: 7.00, EligibleSchemes: []string{"BISS", "CRISS"}},
				{ParcelID: "GR_AC_1301_0346_001", DeclaredHa: 5.00, ValidatedHa: 5.00, EligibleSchemes: []string{"BISS"}},
			},
		},
		Bank: BankProfile{
			IBAN: "GR2901101260000012620034512", BankName: "Eurobank", SWIFT: "ERBKGRAA",
			AccountHolder: "ΜΑΥΡΙΔΗΣ ΓΕΩΡΓΙΟΣ", Success: false,
			ErrorCode: "APPLICATION_REJECTED_NO_PAYMENT_ORDER",
		},
	},

	// ── 6. Αντώνης Βλαχάκης — ESCALATION_MINISTRY ───────────────────────────────
	"633678901": {
		FarmerID: "633678901", FullName: "Αντώνης Βλαχάκης", Category: "PROFESSIONAL",
		Scenario: "ESCALATION_MINISTRY", Region: "Ανατολική Μακεδονία και Θράκη",
		Tax: TaxProfile{
			TaxCompliant: true, ConfirmedCategory: "PROFESSIONAL", InsuranceActive: true,
			TaxID: "633678901", AMKA: "14031972067890", AnnualIncome: 215400.00, DebtAmount: 0,
			ClearanceDate: "2026-01-10T00:00:00Z", FarmerSinceYear: 1997, InsuranceClass: "ΟΓΑ-Κλάση3",
			TaxOffice: "ΔΟΥ Καβάλας",
		},
		Land: LandProfile{
			EntEligibleHa: 490.00, EntParcelCount: 5, EntStatus: "VERIFIED",
			EntParcels: []LandParcel{
				{ParcelID: "GR_KA_6401_0012_001", EligibleHa: 110.00, LandCategory: "ARABLE_IRRIGATED", Coordinates: [][]float64{{24.3750, 41.0050}, {24.4020, 41.0050}, {24.4020, 40.9820}, {24.3750, 40.9820}, {24.3750, 41.0050}}},
				{ParcelID: "GR_KA_6401_0013_001", EligibleHa: 105.00, LandCategory: "ARABLE_IRRIGATED", Coordinates: [][]float64{{24.4200, 41.0150}, {24.4450, 41.0150}, {24.4450, 40.9970}, {24.4200, 40.9970}, {24.4200, 41.0150}}},
				{ParcelID: "GR_KA_6401_0014_001", EligibleHa: 100.00, LandCategory: "ARABLE_IRRIGATED", Coordinates: [][]float64{{24.4600, 41.0250}, {24.4820, 41.0250}, {24.4820, 41.0080}, {24.4600, 41.0080}, {24.4600, 41.0250}}},
				{ParcelID: "GR_KA_6401_0015_001", EligibleHa: 90.00, LandCategory: "ARABLE_IRRIGATED", Coordinates: [][]float64{{24.4900, 41.0350}, {24.5100, 41.0350}, {24.5100, 41.0200}, {24.4900, 41.0200}, {24.4900, 41.0350}}},
				{ParcelID: "GR_KA_6401_0016_001", EligibleHa: 85.00, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{24.5200, 41.0450}, {24.5380, 41.0450}, {24.5380, 41.0300}, {24.5200, 41.0300}, {24.5200, 41.0450}}},
			},
			SubDeclaredHa: 490.00, SubValidatedHa: 490.00, SubDiffPct: 0.00, SubStatus: "VERIFIED",
			SubParcels: []LandParcel{
				{ParcelID: "GR_KA_6401_0012_001", DeclaredHa: 110.00, ValidatedHa: 110.00, EligibleSchemes: []string{"BISS", "CRISS", "CIS-COTTON"}},
				{ParcelID: "GR_KA_6401_0013_001", DeclaredHa: 105.00, ValidatedHa: 105.00, EligibleSchemes: []string{"BISS", "CIS-COTTON"}},
				{ParcelID: "GR_KA_6401_0014_001", DeclaredHa: 100.00, ValidatedHa: 100.00, EligibleSchemes: []string{"BISS", "CIS-COTTON"}},
				{ParcelID: "GR_KA_6401_0015_001", DeclaredHa: 90.00, ValidatedHa: 90.00, EligibleSchemes: []string{"BISS", "CIS-COTTON"}},
				{ParcelID: "GR_KA_6401_0016_001", DeclaredHa: 85.00, ValidatedHa: 85.00, EligibleSchemes: []string{"BISS", "CIS-DURUM"}},
			},
		},
		Bank: BankProfile{
			IBAN: "GR4901101620000016200189234", BankName: "Τράπεζα Πειραιώς", SWIFT: "PIRBGRAA",
			AccountHolder: "ΒΛΑΧΑΚΗΣ ΑΝΤΩΝΙΟΣ", Success: true, BankReference: "PIRBGRAA20261001005678",
		},
	},

	// ── 7. Μαρία Κωνσταντίνου — PAYMENT_FAILURE ─────────────────────────────────
	"211789012": {
		FarmerID: "211789012", FullName: "Μαρία Κωνσταντίνου", Category: "PROFESSIONAL",
		Scenario: "PAYMENT_FAILURE", Region: "Στερεά Ελλάδα",
		Tax: TaxProfile{
			TaxCompliant: true, ConfirmedCategory: "PROFESSIONAL", InsuranceActive: true,
			TaxID: "211789012", AMKA: "17071985078901", AnnualIncome: 38600.00, DebtAmount: 0,
			ClearanceDate: "2026-02-05T00:00:00Z", FarmerSinceYear: 2009, InsuranceClass: "ΕΦΚΑ-Αγρότες",
			TaxOffice: "ΔΟΥ Χαλκίδας",
		},
		Land: LandProfile{
			EntEligibleHa: 28.30, EntParcelCount: 3, EntStatus: "VERIFIED",
			EntParcels: []LandParcel{
				{ParcelID: "GR_EU_0801_0567_001", EligibleHa: 10.50, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{23.5820, 38.4520}, {23.5950, 38.4520}, {23.5950, 38.4450}, {23.5820, 38.4450}, {23.5820, 38.4520}}},
				{ParcelID: "GR_EU_0801_0568_001", EligibleHa: 9.80, LandCategory: "ARABLE_RAINFED", Coordinates: [][]float64{{23.6020, 38.4600}, {23.6140, 38.4600}, {23.6140, 38.4530}, {23.6020, 38.4530}, {23.6020, 38.4600}}},
				{ParcelID: "GR_EU_0801_0569_001", EligibleHa: 8.00, LandCategory: "PERMANENT_CROP_OLIVE", Coordinates: [][]float64{{23.6200, 38.4680}, {23.6310, 38.4680}, {23.6310, 38.4610}, {23.6200, 38.4610}, {23.6200, 38.4680}}},
			},
			SubDeclaredHa: 28.30, SubValidatedHa: 28.30, SubDiffPct: 0.00, SubStatus: "VERIFIED",
			SubParcels: []LandParcel{
				{ParcelID: "GR_EU_0801_0567_001", DeclaredHa: 10.50, ValidatedHa: 10.50, EligibleSchemes: []string{"BISS", "CRISS", "CIS-DURUM"}},
				{ParcelID: "GR_EU_0801_0568_001", DeclaredHa: 9.80, ValidatedHa: 9.80, EligibleSchemes: []string{"BISS", "CRISS"}},
				{ParcelID: "GR_EU_0801_0569_001", DeclaredHa: 8.00, ValidatedHa: 8.00, EligibleSchemes: []string{"BISS"}},
			},
		},
		Bank: BankProfile{
			IBAN: "GR5501101120000011220097856", BankName: "Alpha Bank", SWIFT: "CRBAGRAA",
			AccountHolder: "ΚΩΝΣΤΑΝΤΙΝΟΥ ΜΑΡΙΑ",
			Success:       false, ErrorCode: "PAYMENT_EXECUTION_TIMEOUT",
			ErrorMessage:       "Η εντολή πληρωμής δεν ολοκληρώθηκε εντός του χρονικού ορίου.",
			RetrySuccess:       true, RetryBankReference: "CRBAGRAA20261005009876",
		},
	},
}

// Lookup returns the farmer profile for an ΑΦΜ and whether it exists.
func Lookup(afm string) (FarmerProfile, bool) {
	p, ok := Dataset[afm]
	return p, ok
}
