package models

// ApplicationStatus παρακολουθεί την πορεία μιας αίτησης ΕΑΕ.
// Η ακολουθία είναι γραμμική — κανένα backward transition εκτός από CANCELLED.
type ApplicationStatus string

const (
	AppSubmitted            ApplicationStatus = "SUBMITTED"
	AppUnderValidation      ApplicationStatus = "UNDER_VALIDATION"
	AppValidationComplete   ApplicationStatus = "VALIDATION_COMPLETE"
	AppEligibilityAssessed  ApplicationStatus = "ELIGIBILITY_ASSESSED"
	AppApproved             ApplicationStatus = "APPROVED"
	AppRejected             ApplicationStatus = "REJECTED"
	AppPaymentOrdered       ApplicationStatus = "PAYMENT_ORDERED"
	AppPaymentComplete      ApplicationStatus = "PAYMENT_COMPLETE"
	AppPaymentFailed        ApplicationStatus = "PAYMENT_FAILED"
	AppCancelled            ApplicationStatus = "CANCELLED"
)

// PaymentStatus κατάσταση εντολής/εκτέλεσης πληρωμής.
type PaymentStatus string

const (
	PaymentPending   PaymentStatus = "PENDING"
	PaymentExecuted  PaymentStatus = "EXECUTED"
	PaymentFailed    PaymentStatus = "FAILED"
	PaymentReprocess PaymentStatus = "REPROCESS"
)

// VerificationStatus κατάσταση επιμέρους επαλήθευσης (TAX ή LAND).
type VerificationStatus string

const (
	VerificationPending  VerificationStatus = "PENDING"
	VerificationApproved VerificationStatus = "APPROVED"
	VerificationRejected VerificationStatus = "REJECTED"
)
