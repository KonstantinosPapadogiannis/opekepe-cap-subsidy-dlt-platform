package models

const (
	// Primary key prefixes
	PrefixApplication      = "APPLICATION"       // APPLICATION::{applicationId}
	PrefixValidation       = "VALIDATION"        // VALIDATION::{applicationId}::TAX | LAND
	PrefixEligibility      = "ELIGIBILITY"       // ELIGIBILITY::{applicationId}
	PrefixMinistryDecision = "MINISTRY_DECISION" // MINISTRY_DECISION::{applicationId} — Υπουργική σύμφωνη γνώμη (escalation, phase-1)
	PrefixDecision         = "DECISION"          // DECISION::{applicationId}
	PrefixPaymentOrder     = "PAYMENT_ORDER"     // PAYMENT_ORDER::{applicationId}
	PrefixPaymentRecord    = "PAYMENT_RECORD"    // PAYMENT_RECORD::{applicationId}
	PrefixSubsidyCampaign  = "SUB_CAMPAIGN"      // SUB_CAMPAIGN::{year} → ετήσιο παράθυρο υποβολής ΕΑΕ
	PrefixParcelClaim      = "PARCEL_CLAIM"      // PARCEL_CLAIM::{year}::{parcelId} → applicationId (per-parcel μοναδικότητα/έτος)
	PrefixActiveApp        = "ACTIVE_APP"        // ACTIVE_APP::{farmerId}::{year} → applicationId (μία ενεργή ΕΑΕ/αγρότη/έτος· επεξεργάσιμη, όχι πολλαπλή)

	// Policy keys (shared με entitlement-chaincode στο ίδιο channel)
	KeyPolicyActive = "POLICY::ACTIVE" // → string του τρέχοντος version
	PrefixPolicy    = "POLICY"         // POLICY::{version} → JSON blob

	// Validation subtypes (suffix στο key)
	ValidationSuffixTax          = "TAX"
	ValidationSuffixLandRegional = "LAND_REGIONAL" // ενδιάμεση εγγραφή Περιφέρειας
	ValidationSuffixLand         = "LAND"          // τελική επαλήθευση (OPEKEPE μετά LPIS)

	// Composite key object types (secondary indexes)
	IndexAppByFarmer = "appByFarmer" // attrs: (farmerId, submissionYear, applicationId)
	IndexAppByStatus = "appByStatus" // attrs: (status, submissionYear, applicationId)
	IndexPayByStatus = "payByStatus" // attrs: (paymentStatus, applicationId)

	// PDC collection names
	CollectionAADE     = "opekepe-aade-collection"
	CollectionRegional = "opekepe-regional-collection"
	CollectionBank     = "opekepe-bank-collection"
)
