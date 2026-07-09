package models

// Entitlement ένα μεμονωμένο δικαίωμα βασικής ενίσχυσης.
// State key: ENT::{farmerId}::{kapPeriod}::{index}
//
// Γιατί ξεχωριστό key ανά unit και όχι array:
// - Κάθε unit μπορεί να μεταβιβαστεί ανεξάρτητα (TransferEntitlement)
// - GetHistoryForKey() παρακολουθεί κάθε unit χωριστά
// - GetStateByRange("ENT::farmer1::2023-2027::", ...) επιστρέφει όλα τα units
type Entitlement struct {
	DocType       string            `json:"docType"` // "entitlement"
	EntitlementID string            `json:"entitlementId"` // "{farmerId}_{kapPeriod}_{index}"
	FarmerID      string            `json:"farmerId"`
	KAPPeriod     string            `json:"kapPeriod"`
	Index         int               `json:"index"` // 0-based
	Status        EntitlementStatus `json:"status"`

	Value   float64 `json:"value"`   // €/ha — από policy κατά την έκδοση (immutable)
	IsBonus bool    `json:"isBonus"` // true = young farmer bonus unit

	// Ownership — αλλάζει μόνο με TransferEntitlement
	OriginalOwner string `json:"originalOwner"`
	CurrentOwner  string `json:"currentOwner"`

	IssuedAt  string `json:"issuedAt"`
	ExpiresAt string `json:"expiresAt"` // τέλος ΚΑΠ περιόδου

	TransferHistory []TransferRecord `json:"transferHistory,omitempty"`
}

// TransferRecord ένα βήμα στο ιστορικό μεταβίβασης.
type TransferRecord struct {
	FromFarmer    string `json:"fromFarmer"`
	ToFarmer      string `json:"toFarmer"`
	TransferredAt string `json:"transferredAt"`
	TxID          string `json:"txId"` // blockchain transaction ID
}

// EntitlementSummary aggregate view ανά (farmer, KAP period).
// State key: ENT_SUMMARY::{farmerId}::{kapPeriod}
//
// Αποφεύγει range scan όλων των ENT:: keys για κάθε query.
// Ενημερώνεται με κάθε IssueEntitlements() και TransferEntitlement().
type EntitlementSummary struct {
	DocType     string `json:"docType"` // "entitlement_summary"
	FarmerID    string `json:"farmerId"`
	KAPPeriod   string `json:"kapPeriod"`

	TotalCount  int     `json:"totalCount"`
	ActiveCount int     `json:"activeCount"`
	BonusCount  int     `json:"bonusCount"`
	TotalValue  float64 `json:"totalValue"` // sum όλων των unit values (€/ha aggregate)
	BaseValue   float64 `json:"baseValue"`  // non-bonus value

	LastUpdated string `json:"lastUpdated"`
}
