package models

// Τα event names χρησιμοποιούνται στο ctx.GetStub().SetEvent().
// Τα backends τα ακούνε μέσω fabric-gateway event listener.
// EventFarmerRegistered ορίζεται στο shared package (OPEKEPE-HLF/chaincode/models).
const (
	EventEntitlementRequestSubmitted = "ENTITLEMENT_REQUEST_SUBMITTED"
	EventEntitlementRequestUpdated   = "ENTITLEMENT_REQUEST_UPDATED"
	EventEntitlementCampaignOpened   = "ENT_CAMPAIGN_OPENED"
	EventEntitlementCampaignClosed   = "ENT_CAMPAIGN_CLOSED"
	EventFarmerVerified              = "FARMER_VERIFIED"
	EventLandVerified                = "LAND_VERIFIED"
	EventNationalAllocationApproved  = "NATIONAL_ALLOCATION_APPROVED"
	EventEntitlementsIssued          = "ENTITLEMENTS_ISSUED"
	EventEntitlementTransferred      = "ENTITLEMENT_TRANSFERRED"
)

// EntitlementCampaignPayload payload των ENT_CAMPAIGN_OPENED / ENT_CAMPAIGN_CLOSED events.
// Τα aade/regional backends ακούνε το CLOSED για να σαρώσουν τις SUBMITTED αιτήσεις
// της περιόδου και να ξεκινήσουν τις επαληθεύσεις σε batch.
type EntitlementCampaignPayload struct {
	KAPPeriod string `json:"kapPeriod"`
	Status    string `json:"status"`
	Deadline  string `json:"deadline"`
}

// EntitlementRequestSubmittedPayload payload του ENTITLEMENT_REQUEST_SUBMITTED event.
// Το AADE και Regional backend ακούνε αυτό για να ξεκινήσουν parallel verification.
type EntitlementRequestSubmittedPayload struct {
	RequestID       string  `json:"requestId"`
	FarmerID        string  `json:"farmerId"`
	KAPPeriod       string  `json:"kapPeriod"`
	FarmerCategory  string  `json:"farmerCategory"`
	TotalDeclaredHa float64 `json:"totalDeclaredHa"`
	SubmittedAt     string  `json:"submittedAt"`
}

// FarmerVerifiedPayload payload του FARMER_VERIFIED event.
type FarmerVerifiedPayload struct {
	RequestID         string `json:"requestId"`
	FarmerID          string `json:"farmerId"`
	Status            string `json:"status"` // APPROVED | REJECTED
	ConfirmedCategory string `json:"confirmedCategory,omitempty"`
	RejectionCode     string `json:"rejectionCode,omitempty"`
}

// LandVerifiedPayload payload του LAND_VERIFIED event.
// Ministry ακούει αυτό (μαζί με FarmerVerified) για ApproveNationalAllocation.
type LandVerifiedPayload struct {
	RequestID     string  `json:"requestId"`
	FarmerID      string  `json:"farmerId"`
	Status        string  `json:"status"`
	EligibleHa    float64 `json:"eligibleHa,omitempty"`
	RejectionCode string  `json:"rejectionCode,omitempty"`
}

// NationalAllocationApprovedPayload payload του NATIONAL_ALLOCATION_APPROVED event.
// OPEKEPE backend ακούει αυτό για IssueEntitlements.
type NationalAllocationApprovedPayload struct {
	RequestID      string `json:"requestId"`
	FarmerID       string `json:"farmerId"`
	KAPPeriod      string `json:"kapPeriod"`
	AllocatedCount int    `json:"allocatedCount"`
}

// EntitlementsIssuedPayload payload του ENTITLEMENTS_ISSUED event.
// Mail service ακούει αυτό για ενημέρωση αγρότη.
type EntitlementsIssuedPayload struct {
	FarmerID    string  `json:"farmerId"`
	KAPPeriod   string  `json:"kapPeriod"`
	TotalIssued int     `json:"totalIssued"`
	BonusIssued int     `json:"bonusIssued"`
	TotalValue  float64 `json:"totalValue"`
}

// EntitlementTransferredPayload payload του ENTITLEMENT_TRANSFERRED event.
type EntitlementTransferredPayload struct {
	EntitlementID string `json:"entitlementId"`
	FromFarmer    string `json:"fromFarmer"`
	ToFarmer      string `json:"toFarmer"`
}
