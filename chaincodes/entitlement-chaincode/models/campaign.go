package models

// EntitlementCampaign είναι το παράθυρο υποβολής αιτήσεων δικαιωμάτων για μία ΚΑΠ
// περίοδο. Ανοίγει με dual-control (ΟΠΕΚΕΠΕ + Υπουργείο) και ορίζει προθεσμία·
// εντός της προθεσμίας ο αγρότης υποβάλλει/επεξεργάζεται την αίτησή του. Μετά το
// κλείσιμο (auto από cron ή χειροκίνητα από τον ΟΠΕΚΕΠΕ) ξεκινούν οι επαληθεύσεις.
// State key: ENT_CAMPAIGN::{kapPeriod}
type EntitlementCampaign struct {
	DocType   string         `json:"docType"`   // "entitlement_campaign"
	KAPPeriod string         `json:"kapPeriod"` // "2023-2027"
	Status    CampaignStatus `json:"status"`    // OPEN | CLOSED

	Deadline string `json:"deadline"` // RFC3339 — λήξη υποβολών/επεξεργασιών
	OpenedAt string `json:"openedAt"`
	OpenedBy string `json:"openedBy"` // MSP που άνοιξε (dual-control)
	ClosedAt string `json:"closedAt,omitempty"`
	ClosedBy string `json:"closedBy,omitempty"`
}
