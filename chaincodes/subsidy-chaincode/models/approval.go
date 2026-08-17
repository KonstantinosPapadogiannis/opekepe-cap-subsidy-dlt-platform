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
	MinistryDecidedAt string `json:"ministryDecidedAt,omitempty"` // πότε κατέγραψε το Υπουργείο τη σύμφωνη γνώμη (phase-1)

	// Συμπληρώνεται μόνο αν Decision == REJECTED
	RejectionCode   string `json:"rejectionCode,omitempty"`
	RejectionReason string `json:"rejectionReason,omitempty"`

	DecidedAt string `json:"decidedAt"`
}

// MinistryDecision η σύμφωνη γνώμη του Υπουργείου (phase-1) για μια escalated
// αίτηση. State key: MINISTRY_DECISION::{applicationId}. Γράφεται ΜΟΝΟ από
// MinistryMSP (chaincode-level policy — δεν αγγίζει το κλειδωμένο APPLICATION key).
// Είναι προϋπόθεση για το FinalizeApprovalDecision όταν RequiresEscalation=true:
// το OPEKEPE (phase-2) δεν μπορεί να οριστικοποιήσει escalated αίτηση χωρίς αυτή,
// και η τελική απόφαση πρέπει να ΣΥΜΦΩΝΕΙ με τη γνώμη του Υπουργείου.
type MinistryDecision struct {
	DocType       string `json:"docType"` // "ministry_decision"
	ApplicationID string `json:"applicationId"`
	FarmerID      string `json:"farmerId"`
	Decision      string `json:"decision"` // "APPROVED" | "REJECTED"
	Endorser      string `json:"endorser"` // "MinistryMSP"
	DecidedAt     string `json:"decidedAt"`
}

// Rejection codes — σταθερές για consistency
const (
	RejectionTaxNonCompliant    = "TAX_NON_COMPLIANT"
	RejectionLandIneligible     = "LAND_INELIGIBLE"
	RejectionNoEntitlements     = "NO_ENTITLEMENTS"
	RejectionExcluded           = "AREA_DIFFERENCE_EXCEEDED"
	RejectionFarmerNotEligible  = "FARMER_NOT_ELIGIBLE"
	// ΛΠ-09: η επιλέξιμη έκταση είναι κάτω από το eligibility.minHectares της πολιτικής.
	RejectionBelowMinArea = "AREA_BELOW_MINIMUM"
	// ΛΠ-13: η ποινή υπερ-δήλωσης μηδένισε ολόκληρη την ενίσχυση (penaltyFactor = 1,0).
	//
	// Διακριτό από το AREA_DIFFERENCE_EXCEEDED, που σημαίνει ΑΠΟΚΛΕΙΣΜΟ (penaltyFactor
	// = −1): εκεί η αίτηση δεν αξιολογείται καν, εδώ αξιολογείται πλήρως και απλώς δεν
	// απομένει ποσό. Ο αγρότης δικαιούται να ξέρει σε ποια από τις δύο βρίσκεται —
	// αλλάζει τι μπορεί να κάνει την επόμενη χρονιά.
	RejectionFullyPenalised = "PENALTY_ABSORBED_FULL_AMOUNT"
)
