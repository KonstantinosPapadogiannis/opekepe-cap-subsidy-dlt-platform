package models

// RequestStatus παρακολουθεί την πορεία του αιτήματος δικαιωμάτων.
type RequestStatus string

const (
	RequestSubmitted         RequestStatus = "SUBMITTED"
	RequestUnderVerification RequestStatus = "UNDER_VERIFICATION"
	RequestVerified          RequestStatus = "VERIFIED"  // και τα δύο verifications ολοκληρώθηκαν
	RequestAllocated         RequestStatus = "ALLOCATED" // Ministry ενέκρινε
	RequestCompleted         RequestStatus = "COMPLETED" // δικαιώματα εκδόθηκαν
	RequestRejected          RequestStatus = "REJECTED"
)

// VerificationStatus κατάσταση επιμέρους επαλήθευσης (FARMER ή LAND).
type VerificationStatus string

const (
	VerificationPending  VerificationStatus = "PENDING"
	VerificationApproved VerificationStatus = "APPROVED"
	VerificationRejected VerificationStatus = "REJECTED"
)

// CampaignStatus κατάσταση του παραθύρου υποβολής αιτήσεων δικαιωμάτων ανά ΚΑΠ.
// OPEN: δέχεται υποβολές/επεξεργασίες έως το deadline. CLOSED: η προθεσμία έκλεισε —
// ξεκινούν οι επαληθεύσεις, καμία νέα υποβολή/επεξεργασία.
type CampaignStatus string

const (
	CampaignOpen   CampaignStatus = "OPEN"
	CampaignClosed CampaignStatus = "CLOSED"
)

// EntitlementStatus κατάσταση μεμονωμένου δικαιώματος.
type EntitlementStatus string

const (
	EntitlementActive      EntitlementStatus = "ACTIVE"
	EntitlementTransferred EntitlementStatus = "TRANSFERRED"
	EntitlementExpired     EntitlementStatus = "EXPIRED"
)
