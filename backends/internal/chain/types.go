// Package chain holds Go types that mirror the on-chain JSON contracts of the
// three chaincodes (entitlement, subsidy, policy). The backends marshal these
// to drive transactions and unmarshal them to interpret chaincode events and
// query results. Field tags match the chaincode models byte-for-byte.
package chain

// ── Shared enums ─────────────────────────────────────────────────────────────

const (
	StatusApproved = "APPROVED"
	StatusRejected = "REJECTED"

	CategoryProfessional = "PROFESSIONAL"
	CategoryYoung        = "YOUNG"

	PaymentExecuted = "EXECUTED"
	PaymentFailed   = "FAILED"
)

// Application lifecycle states (subsidy-chaincode).
const (
	AppSubmitted           = "SUBMITTED"
	AppUnderValidation     = "UNDER_VALIDATION"
	AppValidationComplete  = "VALIDATION_COMPLETE"
	AppEligibilityAssessed = "ELIGIBILITY_ASSESSED"
	AppApproved            = "APPROVED"
	AppRejected            = "REJECTED"
	AppPaymentOrdered      = "PAYMENT_ORDERED"
	AppPaymentComplete     = "PAYMENT_COMPLETE"
	AppPaymentFailed       = "PAYMENT_FAILED"
	AppCancelled           = "CANCELLED"
)

// Chaincode event names (mirrors models/events.go in each chaincode).
const (
	// entitlement-chaincode
	EvEntitlementRequestSubmitted = "ENTITLEMENT_REQUEST_SUBMITTED"
	EvEntitlementRequestUpdated   = "ENTITLEMENT_REQUEST_UPDATED"
	EvEntCampaignOpened           = "ENT_CAMPAIGN_OPENED"
	EvEntCampaignClosed           = "ENT_CAMPAIGN_CLOSED"
	EvFarmerVerified              = "FARMER_VERIFIED"
	EvRegionalLandRecorded        = "REGIONAL_LAND_RECORDED"
	EvLandVerified                = "LAND_VERIFIED"
	EvNationalAllocationApproved  = "NATIONAL_ALLOCATION_APPROVED"
	EvEntitlementsIssued          = "ENTITLEMENTS_ISSUED"

	// subsidy-chaincode
	EvSubCampaignOpened      = "SUB_CAMPAIGN_OPENED"
	EvSubCampaignClosed      = "SUB_CAMPAIGN_CLOSED"
	EvApplicationSubmitted   = "APPLICATION_SUBMITTED"
	EvApplicationComplete    = "APPLICATION_COMPLETE"
	EvApplicationCancelled   = "APPLICATION_CANCELLED"
	EvTaxValidated           = "TAX_VALIDATED"
	EvRegionalLandValidated  = "REGIONAL_LAND_VALIDATED"
	EvLandValidated          = "LAND_VALIDATED"
	EvAllValidationsComplete = "ALL_VALIDATIONS_COMPLETE"
	EvEligibilityAssessed    = "ELIGIBILITY_ASSESSED"
	EvApplicationApproved    = "APPLICATION_APPROVED"
	EvApplicationRejected    = "APPLICATION_REJECTED"
	EvPaymentOrderIssued     = "PAYMENT_ORDER_ISSUED"
	EvPaymentCompleted       = "PAYMENT_COMPLETED"
	EvPaymentFailed          = "PAYMENT_FAILED"
)

// ── Campaign (submission window) payloads & views ────────────────────────────

// EntitlementCampaignEvent is the payload of ENT_CAMPAIGN_OPENED / ENT_CAMPAIGN_CLOSED.
// aade/regional react to the CLOSED event to sweep SUBMITTED requests into verification.
type EntitlementCampaignEvent struct {
	KAPPeriod string `json:"kapPeriod"`
	Status    string `json:"status"`
	Deadline  string `json:"deadline"`
}

// SubsidyCampaignEvent is the payload of SUB_CAMPAIGN_OPENED / SUB_CAMPAIGN_CLOSED.
type SubsidyCampaignEvent struct {
	Year     int    `json:"year"`
	Status   string `json:"status"`
	Deadline string `json:"deadline"`
}

// EntitlementRequestDoc is the minimal shape of an entitlement request document
// returned by QueryEntitlementRequests — enough to sweep SUBMITTED requests of a
// period into verification on campaign close, and to tell how long a request has
// been sitting in a status the reconciler owes work for (UpdatedAt).
type EntitlementRequestDoc struct {
	RequestID string `json:"requestId"`
	FarmerID  string `json:"farmerId"`
	KAPPeriod string `json:"kapPeriod"`
	Status    string `json:"status"`
	UpdatedAt string `json:"updatedAt"`
}

// EntitlementCampaignView decodes ENT_CAMPAIGN::{kapPeriod} returned by
// GetEntitlementCampaign — used by the scheduler and the portal API.
type EntitlementCampaignView struct {
	KAPPeriod string `json:"kapPeriod"`
	Status    string `json:"status"`
	Deadline  string `json:"deadline"`
	OpenedAt  string `json:"openedAt"`
	OpenedBy  string `json:"openedBy"`
	ClosedAt  string `json:"closedAt,omitempty"`
	ClosedBy  string `json:"closedBy,omitempty"`
}

// SubsidyCampaignView decodes SUB_CAMPAIGN::{year} returned by GetSubsidyCampaign.
type SubsidyCampaignView struct {
	Year     int    `json:"year"`
	Status   string `json:"status"`
	Deadline string `json:"deadline"`
	OpenedAt string `json:"openedAt"`
	OpenedBy string `json:"openedBy"`
	ClosedAt string `json:"closedAt,omitempty"`
	ClosedBy string `json:"closedBy,omitempty"`
}

// ── Entitlement-chaincode event payloads ─────────────────────────────────────

// EntitlementRequestSubmitted is emitted by SubmitEntitlementRequest. RequestID
// has the form "{farmerId}_{kapPeriod}", e.g. "800123456_2023-2027".
type EntitlementRequestSubmitted struct {
	RequestID       string  `json:"requestId"`
	FarmerID        string  `json:"farmerId"`
	KAPPeriod       string  `json:"kapPeriod"`
	FarmerCategory  string  `json:"farmerCategory"`
	TotalDeclaredHa float64 `json:"totalDeclaredHa"`
	SubmittedAt     string  `json:"submittedAt"`
}

// RegionalLandRecorded is the ad-hoc payload of REGIONAL_LAND_RECORDED.
type RegionalLandRecorded struct {
	RequestID  string  `json:"requestId"`
	FarmerID   string  `json:"farmerId"`
	EligibleHa float64 `json:"eligibleHa"`
}

// FarmerVerified is emitted by RecordFarmerVerification.
type FarmerVerified struct {
	RequestID         string `json:"requestId"`
	FarmerID          string `json:"farmerId"`
	Status            string `json:"status"`
	ConfirmedCategory string `json:"confirmedCategory,omitempty"`
	RejectionCode     string `json:"rejectionCode,omitempty"`
}

// LandVerified is emitted by RecordLPISConfirmation.
type LandVerified struct {
	RequestID     string  `json:"requestId"`
	FarmerID      string  `json:"farmerId"`
	Status        string  `json:"status"`
	EligibleHa    float64 `json:"eligibleHa,omitempty"`
	RejectionCode string  `json:"rejectionCode,omitempty"`
}

// NationalAllocationApproved is emitted by ApproveNationalAllocation.
type NationalAllocationApproved struct {
	RequestID      string `json:"requestId"`
	FarmerID       string `json:"farmerId"`
	KAPPeriod      string `json:"kapPeriod"`
	AllocatedCount int    `json:"allocatedCount"`
}

// EntitlementsIssued is emitted by IssueEntitlements.
type EntitlementsIssued struct {
	FarmerID    string  `json:"farmerId"`
	KAPPeriod   string  `json:"kapPeriod"`
	TotalIssued int     `json:"totalIssued"`
	BonusIssued int     `json:"bonusIssued"`
	TotalValue  float64 `json:"totalValue"`
}

// ── Subsidy-chaincode event payloads ─────────────────────────────────────────

// ApplicationSubmitted is emitted by RegisterApplication. ApplicationID is the
// submitting transaction's TxID.
type ApplicationSubmitted struct {
	ApplicationID   string  `json:"applicationId"`
	FarmerID        string  `json:"farmerId"`
	SubmissionYear  int     `json:"submissionYear"`
	TotalDeclaredHa float64 `json:"totalDeclaredHa"`
	SubmittedAt     string  `json:"submittedAt"`
}

// ApplicationComplete is the ad-hoc payload of APPLICATION_COMPLETE.
type ApplicationComplete struct {
	ApplicationID string `json:"applicationId"`
	FarmerID      string `json:"farmerId"`
	ValidatedAt   string `json:"validatedAt"`
}

// RegionalLandValidated is the ad-hoc payload of REGIONAL_LAND_VALIDATED.
type RegionalLandValidated struct {
	ApplicationID  string  `json:"applicationId"`
	FarmerID       string  `json:"farmerId"`
	Status         string  `json:"status"`
	ValidatedHa    float64 `json:"validatedHa"`
	HectareDiffPct float64 `json:"hectareDiffPct"`
	RejectionCode  string  `json:"rejectionCode,omitempty"`
}

// TaxValidated is emitted by RecordTaxValidation.
type TaxValidated struct {
	ApplicationID     string `json:"applicationId"`
	FarmerID          string `json:"farmerId"`
	Status            string `json:"status"`
	ConfirmedCategory string `json:"confirmedCategory,omitempty"`
	RejectionCode     string `json:"rejectionCode,omitempty"`
}

// LandValidated is emitted by RecordLPISValidation.
type LandValidated struct {
	ApplicationID  string  `json:"applicationId"`
	FarmerID       string  `json:"farmerId"`
	Status         string  `json:"status"`
	ValidatedHa    float64 `json:"validatedHa,omitempty"`
	HectareDiffPct float64 `json:"hectareDiffPct,omitempty"`
	RejectionCode  string  `json:"rejectionCode,omitempty"`
}

// EligibilityAssessed is emitted by AssessEligibility.
type EligibilityAssessed struct {
	ApplicationID      string  `json:"applicationId"`
	FarmerID           string  `json:"farmerId"`
	FinalAmount        float64 `json:"finalAmount"`
	Excluded           bool    `json:"excluded"`
	RequiresEscalation bool    `json:"requiresEscalation"`
}

// ApplicationApproved is emitted by FinalizeApprovalDecision (APPROVED).
type ApplicationApproved struct {
	ApplicationID  string  `json:"applicationId"`
	FarmerID       string  `json:"farmerId"`
	ApprovedAmount float64 `json:"approvedAmount"`
	WasEscalated   bool    `json:"wasEscalated"`
}

// ApplicationRejected is emitted by FinalizeApprovalDecision (REJECTED).
type ApplicationRejected struct {
	ApplicationID   string `json:"applicationId"`
	FarmerID        string `json:"farmerId"`
	RejectionCode   string `json:"rejectionCode"`
	RejectionReason string `json:"rejectionReason"`
}

// PaymentOrderIssued is emitted by IssuePaymentOrder.
type PaymentOrderIssued struct {
	ApplicationID string  `json:"applicationId"`
	FarmerID      string  `json:"farmerId"`
	OrderID       string  `json:"orderId"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
}

// PaymentCompleted is emitted by RecordPaymentExecution (EXECUTED).
type PaymentCompleted struct {
	ApplicationID  string  `json:"applicationId"`
	FarmerID       string  `json:"farmerId"`
	ExecutedAmount float64 `json:"executedAmount"`
	TransactionRef string  `json:"transactionRef"`
}

// ── Transaction input structs (entitlement-chaincode) ────────────────────────

// FarmerVerificationInput is the argument to RecordFarmerVerification.
type FarmerVerificationInput struct {
	RequestID         string `json:"requestId"`
	FarmerID          string `json:"farmerId"`
	Status            string `json:"status"`
	ConfirmedCategory string `json:"confirmedCategory"`
	TaxCompliant      bool   `json:"taxCompliant"`
	InsuranceActive   bool   `json:"insuranceActive"`
	RejectionCode     string `json:"rejectionCode,omitempty"`
}

// RegionalLandDataInput is the argument to RecordRegionalLandData.
type RegionalLandDataInput struct {
	RequestID   string  `json:"requestId"`
	FarmerID    string  `json:"farmerId"`
	EligibleHa  float64 `json:"eligibleHa"`
	ParcelCount int     `json:"parcelCount"`
}

// LPISConfirmationInput is the argument to RecordLPISConfirmation.
type LPISConfirmationInput struct {
	RequestID     string  `json:"requestId"`
	FarmerID      string  `json:"farmerId"`
	Status        string  `json:"status"`
	EligibleHa    float64 `json:"eligibleHa"`
	ParcelCount   int     `json:"parcelCount"`
	RejectionCode string  `json:"rejectionCode,omitempty"`
}

// TaxVerificationPrivate is stored in the entitlement-opekepe-aade PDC
// (transient key "tax_private").
type TaxVerificationPrivate struct {
	RequestID       string  `json:"requestId"`
	TaxID           string  `json:"taxId"`
	AMKA            string  `json:"amka"`
	AnnualIncome    float64 `json:"annualIncome"`
	FarmerSinceYear int     `json:"farmerSinceYear"`
	InsuranceClass  string  `json:"insuranceClass"`
}

// LandVerificationPrivate is stored in the entitlement-opekepe-regional PDC
// (transient key "land_private").
type LandVerificationPrivate struct {
	RequestID        string           `json:"requestId"`
	ValidatedParcels []VerifiedParcel `json:"validatedParcels"`
}

// VerifiedParcel is one parcel inside LandVerificationPrivate.
type VerifiedParcel struct {
	ParcelID        string      `json:"parcelId"`
	EligibleHa      float64     `json:"eligibleHa"`
	Coordinates     [][]float64 `json:"coordinates"`
	LandCategory    string      `json:"landCategory"`
	Municipality    string      `json:"municipality,omitempty"`
	OverlapDetected bool        `json:"overlapDetected"`
}

// ── Transaction input structs (subsidy-chaincode) ────────────────────────────

// TaxValidationInput is the argument to RecordTaxValidation.
type TaxValidationInput struct {
	ApplicationID     string `json:"applicationId"`
	FarmerID          string `json:"farmerId"`
	Status            string `json:"status"`
	ConfirmedCategory string `json:"confirmedCategory"`
	TaxCompliant      bool   `json:"taxCompliant"`
	InsuranceActive   bool   `json:"insuranceActive"`
	RejectionCode     string `json:"rejectionCode,omitempty"`
}

// LandValidationInput is the argument to RecordRegionalLandValidation and
// RecordLPISValidation.
type LandValidationInput struct {
	ApplicationID  string  `json:"applicationId"`
	FarmerID       string  `json:"farmerId"`
	Status         string  `json:"status"`
	ValidatedHa    float64 `json:"validatedHa"`
	HectareDiffPct float64 `json:"hectareDiffPct"`
	RejectionCode  string  `json:"rejectionCode,omitempty"`
}

// PaymentRecordInput is the argument to RecordPaymentExecution.
type PaymentRecordInput struct {
	ApplicationID  string  `json:"applicationId"`
	Status         string  `json:"status"`
	ExecutedAmount float64 `json:"executedAmount,omitempty"`
	TransactionRef string  `json:"transactionRef,omitempty"`
	FailureCode    string  `json:"failureCode,omitempty"`
	FailureReason  string  `json:"failureReason,omitempty"`
}

// PaymentPrivate is stored in the opekepe-bank PDC (transient "paymentPrivate").
type PaymentPrivate struct {
	IBAN          string `json:"iban"`
	BankName      string `json:"bankName"`
	AccountHolder string `json:"accountHolder"`
}

// TaxValidationPrivate is stored in the opekepe-aade PDC (transient "taxPrivate").
type TaxValidationPrivate struct {
	ApplicationID string  `json:"applicationId"`
	TaxID         string  `json:"taxId"`
	DebtAmount    float64 `json:"debtAmount"`
	ClearanceDate string  `json:"clearanceDate,omitempty"`
}

// LandValidationPrivate is stored in the opekepe-regional PDC (transient "landPrivate").
type SubsidyLandPrivate struct {
	ApplicationID    string                   `json:"applicationId"`
	ValidatedParcels []SubsidyValidatedParcel `json:"validatedParcels"`
}

// SubsidyValidatedParcel is one parcel inside SubsidyLandPrivate.
type SubsidyValidatedParcel struct {
	ParcelID        string      `json:"parcelId"`
	DeclaredHa      float64     `json:"declaredHa"`
	ValidatedHa     float64     `json:"validatedHa"`
	Coordinates     [][]float64 `json:"coordinates,omitempty"`
	OverlapDetected bool        `json:"overlapDetected"`
	EligibleSchemes []string    `json:"eligibleSchemes"`
}

// ── Query result structs ─────────────────────────────────────────────────────

// SubsidyApplicationView is a partial view of APPLICATION::{id} returned by
// GetApplicationStatus; only the fields the orchestrator needs are decoded.
type SubsidyApplicationView struct {
	ApplicationID    string  `json:"applicationId"`
	FarmerID         string  `json:"farmerId"`
	SubmissionYear   int     `json:"submissionYear"`
	KAPPeriod        string  `json:"kapPeriod"`
	Status           string  `json:"status"`
	TotalDeclaredHa  float64 `json:"totalDeclaredHa"`
	TaxValidationID  string  `json:"taxValidationId"`
	LandValidationID string  `json:"landValidationId"`
	UpdatedAt        string  `json:"updatedAt"`
}

// EligibilityAssessmentView decodes ELIGIBILITY::{id} (the AssessEligibility
// return value) for logging the BES breakdown.
type EligibilityAssessmentView struct {
	ApplicationID         string             `json:"applicationId"`
	FarmerID              string             `json:"farmerId"`
	PolicyVersion         string             `json:"policyVersion"`
	DeclaredHa            float64            `json:"declaredHa"`
	ValidatedHa           float64            `json:"validatedHa"`
	EligibleHa            float64            `json:"eligibleHa"`
	HectareDiffPct        float64            `json:"hectareDiffPct"`
	PenaltyFraction       float64            `json:"penaltyFraction"`
	Excluded              bool               `json:"excluded"`
	GrossAmount           float64            `json:"grossAmount"`
	PenaltyAmount         float64            `json:"penaltyAmount"`
	NetEligibleAmount     float64            `json:"netEligibleAmount"`
	YoungFarmerSupplement float64            `json:"youngFarmerSupplement"`
	FinalAmount           float64            `json:"finalAmount"`
	SchemeAmounts         map[string]float64 `json:"schemeAmounts"`
	RequiresEscalation    bool               `json:"requiresEscalation"`
	EscalationThreshold   float64            `json:"escalationThreshold"`
}

// EntitlementSummaryView decodes ENT_SUMMARY::{farmer}::{period} returned by
// GetFarmerEntitlements.
type EntitlementSummaryView struct {
	FarmerID    string  `json:"farmerId"`
	KAPPeriod   string  `json:"kapPeriod"`
	TotalCount  int     `json:"totalCount"`
	ActiveCount int     `json:"activeCount"`
	BonusCount  int     `json:"bonusCount"`
	TotalValue  float64 `json:"totalValue"`
}

// FarmerView decodes FARMER::{afm} returned by GetFarmer.
type FarmerView struct {
	FarmerID  string `json:"farmerId"`
	FabricID  string `json:"fabricId"`
	FullName  string `json:"fullName"`
	Category  string `json:"category"`
	BirthYear int    `json:"birthYear"`
	Active    bool   `json:"active"`
}
