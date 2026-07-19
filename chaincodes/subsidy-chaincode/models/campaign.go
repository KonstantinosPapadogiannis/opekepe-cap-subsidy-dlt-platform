package models

// SubsidyCampaign είναι το ετήσιο παράθυρο υποβολής ΕΑΕ. Ανοίγει ο ΟΠΕΚΕΠΕ (λειτουργικό)
// με προθεσμία· εντός της προθεσμίας ο αγρότης υποβάλλει την ΕΑΕ του. Το κλείσιμο απλώς
// σφραγίζει την υποβολή — οι validations (ΑΑΔΕ/Περιφέρεια/ΛΠΙΣ) τρέχουν per-application
// όπως και σήμερα, ανεξάρτητα από το κλείσιμο του παραθύρου.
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
