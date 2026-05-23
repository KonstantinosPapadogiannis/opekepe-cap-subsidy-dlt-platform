package models

// Τα event names χρησιμοποιούνται στο ctx.GetStub().SetEvent().
// Τα backends τα ακούνε μέσω fabric-gateway event listener.
const (
	EventFarmerRegistered             = "FARMER_REGISTERED"
	EventEntitlementRequestSubmitted  = "ENTITLEMENT_REQUEST_SUBMITTED"
	EventFarmerVerified               = "FARMER_VERIFIED"
	EventLandVerified                 = "LAND_VERIFIED"
	EventNationalAllocationApproved   = "NATIONAL_ALLOCATION_APPROVED"
	EventEntitlementsIssued           = "ENTITLEMENTS_ISSUED"
	EventEntitlementTransferred       = "ENTITLEMENT_TRANSFERRED"
)

// FarmerRegisteredPayload payload του FARMER_REGISTERED event.
type FarmerRegisteredPayload struct {
	FarmerID string `json:"farmerId"`
	FabricID string `json:"fabricId"`
	Category string `json:"category"`
	TxID     string `json:"txId"`
}

// EntitlementRequestSubmittedPayload payload του ENTITLEMENT_REQUEST_SUBMITTED event.
// Το AADE και Regional backend ακούνε αυτό για να ξεκινήσουν parallel verification.
type EntitlementRequestSubmittedPayload struct {
	RequestID      string `json:"requestId"`
	FarmerID       string `json:"farmerId"`
	KAPPeriod      string `json:"kapPeriod"`
	FarmerCategory string `json:"farmerCategory"`
	TotalDeclaredHa float64 `json:"totalDeclaredHa"`
	SubmittedAt    string `json:"submittedAt"`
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
	RequestID  string  `json:"requestId"`
	FarmerID   string  `json:"farmerId"`
	Status     string  `json:"status"`
	EligibleHa float64 `json:"eligibleHa,omitempty"`
	RejectionCode string `json:"rejectionCode,omitempty"`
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
	FarmerID     string  `json:"farmerId"`
	KAPPeriod    string  `json:"kapPeriod"`
	TotalIssued  int     `json:"totalIssued"`
	BonusIssued  int     `json:"bonusIssued"`
	TotalValue   float64 `json:"totalValue"`
}

// EntitlementTransferredPayload payload του ENTITLEMENT_TRANSFERRED event.
type EntitlementTransferredPayload struct {
	EntitlementID string `json:"entitlementId"`
	FromFarmer    string `json:"fromFarmer"`
	ToFarmer      string `json:"toFarmer"`
}
