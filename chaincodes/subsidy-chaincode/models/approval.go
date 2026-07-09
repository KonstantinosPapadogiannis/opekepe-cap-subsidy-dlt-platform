package models

// ApprovalDecision τελική απόφαση έγκρισης ή απόρριψης αίτησης.
// State key: DECISION::{applicationId}
//
// Endorsers:
// - Κανονική περίπτωση: OPEKEPE μόνο
// - Escalation (FinalAmount > EscalationThreshold): AND(OPEKEPE, Ministry)
type ApprovalDecision struct {
	DocType       string `json:"docType"` // "approval_decision"
	DecisionID    string `json:"decisionId"` // = applicationId
	ApplicationID string `json:"applicationId"`
	FarmerID      string `json:"farmerId"`

	Decision string `json:"decision"` // "APPROVED" | "REJECTED"

	// Συμπληρώνεται μόνο αν Decision == APPROVED
	ApprovedAmount float64 `json:"approvedAmount,omitempty"`

	// Escalation audit trail
	WasEscalated      bool   `json:"wasEscalated"`
	EscalatedTo       string `json:"escalatedTo,omitempty"`       // "MinistryMSP"
	PrimaryEndorser   string `json:"primaryEndorser"`             // "OpekepeMSP"
	SecondaryEndorser string `json:"secondaryEndorser,omitempty"` // Ministry (αν escalation)

	// Συμπληρώνεται μόνο αν Decision == REJECTED
	RejectionCode   string `json:"rejectionCode,omitempty"`
	RejectionReason string `json:"rejectionReason,omitempty"`

	DecidedAt string `json:"decidedAt"`
}

// Rejection codes — σταθερές για consistency
const (
	RejectionTaxNonCompliant    = "TAX_NON_COMPLIANT"
	RejectionLandIneligible     = "LAND_INELIGIBLE"
	RejectionNoEntitlements     = "NO_ENTITLEMENTS"
	RejectionExcluded           = "AREA_DIFFERENCE_EXCEEDED"
	RejectionFarmerNotEligible  = "FARMER_NOT_ELIGIBLE"
)
