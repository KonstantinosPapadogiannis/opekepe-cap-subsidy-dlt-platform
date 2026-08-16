package models

// EntitlementRequest υποβάλλεται από αγρότη μία φορά ανά ΚΑΠ περίοδο.
// State key: ENT_REQ::{farmerId}::{kapPeriod}
// RequestID = farmerId + "_" + kapPeriod — deterministic, αποτρέπει duplicates.
type EntitlementRequest struct {
	DocType   string `json:"docType"`   // "entitlement_request"
	RequestID string `json:"requestId"` // "{farmerId}_{kapPeriod}"
	FarmerID  string `json:"farmerId"`  // ΑΦΜ αγρότη
	KAPPeriod string `json:"kapPeriod"` // "2023-2027"

	Status   RequestStatus  `json:"status"`
	Category FarmerCategory `json:"farmerCategory"` // PROFESSIONAL | YOUNG

	// Δηλωμένα αγροτεμάχια — θα συγκριθούν με Regional validation
	DeclaredParcels []DeclaredParcel `json:"declaredParcels"`
	TotalDeclaredHa float64          `json:"totalDeclaredHa"`

	// IPFS document hashes — ποτέ τα ίδια τα αρχεία
	Documents EntitlementDocuments `json:"documents"`

	SubmittedAt string `json:"submittedAt"` // RFC3339
	UpdatedAt   string `json:"updatedAt"`

	// Forward references — συμπληρώνονται καθώς προχωρά η ροή
	AllocationID string `json:"allocationId,omitempty"`

	// Λόγος απόρριψης — συμπληρώνεται ΜΟΝΟ όταν Status == REJECTED, αντιγράφοντας τον
	// κωδικό της απορριφθείσας επαλήθευσης (ΑΑΔΕ ή Περιφέρειας) ώστε ο αγρότης να δει
	// γιατί. Γνήσια optional (κενά για κάθε μη-απορριφθέν αίτημα) → omitempty +
	// metadata:",optional" (schema-gotcha: το GetEntitlementRequest επιστρέφει typed struct).
	RejectionCode   string `json:"rejectionCode,omitempty" metadata:",optional"`
	RejectionReason string `json:"rejectionReason,omitempty" metadata:",optional"`

	// Αποτέλεσμα κατανομής — in-memory enrichment στο GetEntitlementRequest από το
	// allocation record (ENT_ALLOC), ώστε ο αγρότης να δει ποινή/αποκλεισμό λόγω
	// υπερ-δήλωσης. Optional (κενά όσο δεν έχει γίνει κατανομή) → δεν persist-άρονται εδώ.
	AllocatedCount  int     `json:"allocatedCount,omitempty" metadata:",optional"`
	OfficialHa      float64 `json:"officialHa,omitempty" metadata:",optional"`
	HectareDiffPct  float64 `json:"hectareDiffPct,omitempty" metadata:",optional"`
	PenaltyFraction float64 `json:"penaltyFraction,omitempty" metadata:",optional"`
	Excluded        bool    `json:"excluded,omitempty" metadata:",optional"`

	// ΛΠ-09 — ΓΙΑΤΙ αποκλείστηκε ή γιατί κόπηκε η έκταση. Χωρίς αυτά κάθε αποκλεισμός
	// έδειχνε στην πύλη το ίδιο μήνυμα υπερ-δήλωσης, ακόμη κι όταν η πραγματική αιτία
	// ήταν έκταση μικρότερη από το ελάχιστο της πολιτικής.
	ExclusionCode       string `json:"exclusionCode,omitempty" metadata:",optional"`
	CappedByMaxHectares bool   `json:"cappedByMaxHectares,omitempty" metadata:",optional"`

	// ΛΠ-04 — ο αγρότης είναι εγγεγραμμένος ως ΝΕΟΣ ΓΕΩΡΓΟΣ αλλά ξεπέρασε το ηλικιακό
	// όριο της ενεργής πολιτικής, οπότε δεν πήρε την προσαύξηση.
	//
	// Καταγράφεται ΡΗΤΑ αντί να συμπεραίνεται από «bonusCount == 0»: το μηδέν μπορεί
	// να προκύψει και από μηδενική βάση ή από μηδενικό συντελεστή στην πολιτική. Ο
	// αγρότης δικαιούται να δει ΓΙΑΤΙ δεν πήρε την προσαύξηση που περίμενε — αλλιώς
	// το μόνο που βλέπει είναι ένας αριθμός μικρότερος από πέρσι, χωρίς εξήγηση.
	YoungFarmerAgeExceeded bool `json:"youngFarmerAgeExceeded,omitempty" metadata:",optional"`
}

// DeclaredParcel ένα αγροτεμάχιο όπως το δηλώνει ο αγρότης.
type DeclaredParcel struct {
	ParcelID    string  `json:"parcelId"` // LPIS parcel reference
	Hectares    float64 `json:"hectares"`
	LandUseCode string  `json:"landUseCode"` // EU LPIS land use classification
}

// EntitlementDocuments IPFS hashes για κάθε απαιτούμενο έγγραφο.
type EntitlementDocuments struct {
	IdentityIPFS       string   `json:"identityIpfs"`
	MAAIPFSHashes      []string `json:"maaIpfsHashes"` // Μητρώο Αγροτών & Αγροτικών Εκμεταλλεύσεων
	TaxDeclarationIPFS string   `json:"taxDeclarationIpfs"`
	InsuranceCertIPFS  string   `json:"insuranceCertIpfs"`
	TitleDeedIPFS      []string `json:"titleDeedIpfsHashes"`
	TopographicIPFS    []string `json:"topographicIpfsHashes"`
	DegreeIPFS         string   `json:"degreeIpfs,omitempty"` // μόνο για YOUNG farmers
}
