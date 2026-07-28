package models

// SubsidyCampaign είναι το ετήσιο παράθυρο υποβολής ΕΑΕ. Ανοίγει ο ΟΠΕΚΕΠΕ (λειτουργικό)
// με προθεσμία· εντός της προθεσμίας ο αγρότης υποβάλλει ή επεξεργάζεται ελεύθερα την
// ΕΑΕ του. Οι validations (ΑΑΔΕ/Περιφέρεια/ΛΠΙΣ) και η πληρωμή ΔΕΝ ξεκινούν στην υποβολή —
// ξεκινούν ΜΟΝΟ αφού ο ΟΠΕΚΕΠΕ κλείσει το παράθυρο (CloseSubsidyCampaign), ίδια σύμβαση
// με το entitlement-chaincode. Το κλείσιμο επιτρέπεται μόνο μετά την προθεσμία (on-chain
// time-authority) εκτός από ForceCloseSubsidyCampaign (dual-control override).
// State key: SUB_CAMPAIGN::{year}
type SubsidyCampaign struct {
	DocType string         `json:"docType"` // "subsidy_campaign"
	Year    int            `json:"year"`    // 2026
	Status  CampaignStatus `json:"status"`  // OPEN | CLOSED

	Deadline string `json:"deadline"` // RFC3339 — λήξη υποβολών
	OpenedAt string `json:"openedAt"`
	OpenedBy string `json:"openedBy"`
	ClosedAt string `json:"closedAt,omitempty"`
	ClosedBy string `json:"closedBy,omitempty"`
}
