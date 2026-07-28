package models

// Event names για SetEvent() — backends τα ακούνε μέσω fabric-gateway.
const (
	EventApplicationSubmitted     = "APPLICATION_SUBMITTED"
	EventApplicationUpdated       = "APPLICATION_UPDATED"
	EventApplicationComplete      = "APPLICATION_COMPLETE"
	EventApplicationCancelled     = "APPLICATION_CANCELLED"
	EventSubsidyCampaignOpened    = "SUB_CAMPAIGN_OPENED"
	EventSubsidyCampaignClosed    = "SUB_CAMPAIGN_CLOSED"
	EventTaxValidated             = "TAX_VALIDATED"
	EventLandValidated            = "LAND_VALIDATED"
	EventAllValidationsComplete   = "ALL_VALIDATIONS_COMPLETE"
	EventEligibilityAssessed      = "ELIGIBILITY_ASSESSED"
	EventMinistryDecisionRecorded = "MINISTRY_DECISION_RECORDED"
	EventApplicationApproved      = "APPLICATION_APPROVED"
	EventApplicationRejected      = "APPLICATION_REJECTED"
	EventPaymentOrderIssued       = "PAYMENT_ORDER_ISSUED"
	EventPaymentCompleted         = "PAYMENT_COMPLETED"
	EventPaymentFailed            = "PAYMENT_FAILED"
	EventPolicyUpdated            = "POLICY_UPDATED"
)

// ApplicationSubmittedPayload payload του APPLICATION_SUBMITTED event.
// AADE και Regional backends ακούνε αυτό για parallel validation.
type ApplicationSubmittedPayload struct {
	ApplicationID   string  `json:"applicationId"`
	FarmerID        string  `json:"farmerId"`
	SubmissionYear  int     `json:"submissionYear"`
	TotalDeclaredHa float64 `json:"totalDeclaredHa"`
	SubmittedAt     string  `json:"submittedAt"`
}

// SubsidyCampaignPayload payload των SUB_CAMPAIGN_OPENED / SUB_CAMPAIGN_CLOSED events.
type SubsidyCampaignPayload struct {
	Year     int    `json:"year"`
	Status   string `json:"status"`
	Deadline string `json:"deadline"`
}

// TaxValidatedPayload payload του TAX_VALIDATED event.
type TaxValidatedPayload struct {
	ApplicationID     string `json:"applicationId"`
	FarmerID          string `json:"farmerId"`
	Status            string `json:"status"` // APPROVED | REJECTED
	ConfirmedCategory string `json:"confirmedCategory,omitempty"`
	RejectionCode     string `json:"rejectionCode,omitempty"`
}

// LandValidatedPayload payload του LAND_VALIDATED event.
type LandValidatedPayload struct {
	ApplicationID  string  `json:"applicationId"`
	FarmerID       string  `json:"farmerId"`
	Status         string  `json:"status"`
	ValidatedHa    float64 `json:"validatedHa,omitempty"`
	HectareDiffPct float64 `json:"hectareDiffPct,omitempty"`
	RejectionCode  string  `json:"rejectionCode,omitempty"`
}

// EligibilityAssessedPayload payload του ELIGIBILITY_ASSESSED event.
// ApprovalContract ακούει αυτό.
type EligibilityAssessedPayload struct {
	ApplicationID      string  `json:"applicationId"`
	FarmerID           string  `json:"farmerId"`
	FinalAmount        float64 `json:"finalAmount"`
	Excluded           bool    `json:"excluded"`
	RequiresEscalation bool    `json:"requiresEscalation"`
}

// MinistryDecisionRecordedPayload payload του MINISTRY_DECISION_RECORDED event.
// Εκπέμπεται όταν το Υπουργείο καταγράφει τη σύμφωνη γνώμη του (phase-1) για μια
// escalated αίτηση. Ο OPEKEPE orchestrator/officer το χρησιμοποιεί ως προϋπόθεση
// για το FinalizeApprovalDecision (phase-2).
type MinistryDecisionRecordedPayload struct {
	ApplicationID string `json:"applicationId"`
	FarmerID      string `json:"farmerId"`
	Decision      string `json:"decision"` // "APPROVED" | "REJECTED"
}

// ApplicationApprovedPayload payload του APPLICATION_APPROVED event.
// dApp ακούει αυτό για να ενημερώσει τον αγρότη.
type ApplicationApprovedPayload struct {
	ApplicationID  string  `json:"applicationId"`
	FarmerID       string  `json:"farmerId"`
	ApprovedAmount float64 `json:"approvedAmount"`
	WasEscalated   bool    `json:"wasEscalated"`
}

// ApplicationRejectedPayload payload του APPLICATION_REJECTED event.
type ApplicationRejectedPayload struct {
	ApplicationID   string `json:"applicationId"`
	FarmerID        string `json:"farmerId"`
	RejectionCode   string `json:"rejectionCode"`
	RejectionReason string `json:"rejectionReason"`
}

// PaymentOrderIssuedPayload payload του PAYMENT_ORDER_ISSUED event.
// Bank backend ακούει αυτό για να εκτελέσει την πληρωμή.
type PaymentOrderIssuedPayload struct {
	ApplicationID string  `json:"applicationId"`
	FarmerID      string  `json:"farmerId"`
	OrderID       string  `json:"orderId"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
}

// PaymentCompletedPayload payload του PAYMENT_COMPLETED event.
type PaymentCompletedPayload struct {
	ApplicationID  string  `json:"applicationId"`
	FarmerID       string  `json:"farmerId"`
	ExecutedAmount float64 `json:"executedAmount"`
	TransactionRef string  `json:"transactionRef"`
}

// PaymentFailedPayload payload του PAYMENT_FAILED event.
type PaymentFailedPayload struct {
	ApplicationID string `json:"applicationId"`
	FarmerID      string `json:"farmerId"`
	FailureCode   string `json:"failureCode"`
}

// PolicyUpdatedPayload payload του POLICY_UPDATED event.
type PolicyUpdatedPayload struct {
	Version       string `json:"version"`
	EffectiveDate string `json:"effectiveDate"`
	UpdatedBy     string `json:"updatedBy"`
}
