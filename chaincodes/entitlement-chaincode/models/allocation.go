package models

// NationalAllocation απόφαση Υπουργείου για τον αριθμό δικαιωμάτων που παραχωρούνται.
// State key: ENT_ALLOC::{requestId}
//
// AllocatedCount = BaseCount + BonusCount
// BaseCount      = floor(min(DeclaredHa, OfficialHa) × (1 − PenaltyFraction))
// BonusCount     = floor(BaseCount × BonusFactor) αν YOUNG farmer (από active policy)
//
// Η βάση χρησιμοποιεί min(δηλωμένα, επίσημα) — ασύμμετρη ποινή κατά Καν. (ΕΕ) 640/2014
// άρ. 19: η υποδήλωση δεν τιμωρείται (ο αγρότης παίρνει όσα δήλωσε), η υπερδήλωση
// τιμωρείται αναλογικά (ή αποκλείεται πλήρως) μέσω των PenaltyRules της ενεργής policy.
type NationalAllocation struct {
	DocType      string `json:"docType"`      // "national_allocation"
	AllocationID string `json:"allocationId"` // = requestId
	RequestID    string `json:"requestId"`
	FarmerID     string `json:"farmerId"`
	KAPPeriod    string `json:"kapPeriod"`

	AllocatedCount   int     `json:"allocatedCount"`   // τελικός αριθμός δικαιωμάτων
	BaseCount        int     `json:"baseCount"`        // floor(eligibleHa μετά την ποινή)
	BonusCount       int     `json:"bonusCount"`       // bonus για YOUNG (0 αν PROFESSIONAL)
	EntitlementValue float64 `json:"entitlementValue"` // €/ha — από active policy
	BonusFactor      float64 `json:"bonusFactor"`      // 0.25 ή 0.0

	// Audit: δηλωμένα vs επίσημα εκτάρια + ποινή που εφαρμόστηκε
	DeclaredHa      float64 `json:"declaredHa"`      // req.TotalDeclaredHa
	OfficialHa      float64 `json:"officialHa"`      // landVerif.EligibleHa
	HectareDiffPct  float64 `json:"hectareDiffPct"`  // |declared-official| / official
	PenaltyFraction float64 `json:"penaltyFraction"` // 0..1 κλάσμα μείωσης
	Excluded        bool    `json:"excluded"`        // true = πλήρης αποκλεισμός

	// ΛΠ-09 — όρια έκτασης της πολιτικής, ώστε ο αγρότης να ξέρει ΓΙΑΤΙ πήρε λιγότερα
	// (ή καθόλου) δικαιώματα από όσα εκτάρια δήλωσε. Additive πεδία.
	//
	// ExclusionCode διακρίνει τον αποκλεισμό λόγω πολύ μικρής έκτασης από τον αποκλεισμό
	// λόγω υπερβολικής απόκλισης — μέχρι τώρα και τα δύο κατέληγαν σε «0 δικαιώματα»
	// χωρίς καμία διάκριση.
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

	// ΛΠ-02 — η βάση της προσαύξησης κόπηκε στο youngFarmerBonus.maxHectares (90 ha).
	// Ίδιο πλαφόν με την ΕΑΕ: η προσαύξηση νέου γεωργού είναι ΕΝΑΣ κανόνας που
	// εμφανίζεται σε δύο σημεία (επιπλέον δικαιώματα εδώ, επιπλέον ευρώ εκεί) και δεν
	// επιτρέπεται να δίνει δύο διαφορετικές απαντήσεις.
	//
	// Διακριτό από το CappedByMaxHectares, που αφορά το ΣΥΝΟΛΟ της έκτασης
	// (eligibility.maxHectares): εδώ κόβεται μόνο η βάση του bonus, τα βασικά
	// δικαιώματα ανά εκτάριο μένουν ακέραια.
	CappedBonusByMaxHectares bool `json:"cappedBonusByMaxHectares,omitempty" metadata:",optional"`

	// Audit: ποια policy εφαρμόστηκε
	PolicyVersion string `json:"policyVersion"` // π.χ. "CAP-2026-v1"

	AllocatedBy string `json:"allocatedBy"` // "MinistryMSP"
	AllocatedAt string `json:"allocatedAt"` // RFC3339
}

// Κωδικοί αποκλεισμού κατανομής (NationalAllocation.ExclusionCode). Οι ίδιοι κωδικοί με
// το subsidy-chaincode, ώστε η πύλη του αγρότη να έχει ΕΝΑ λεξικό μηνυμάτων για τις δύο
// ροές — δικαιώματα και ενιαία αίτηση ενίσχυσης.
const (
	AllocExclusionAreaDifference = "AREA_DIFFERENCE_EXCEEDED"
	AllocExclusionBelowMinArea   = "AREA_BELOW_MINIMUM"
)
