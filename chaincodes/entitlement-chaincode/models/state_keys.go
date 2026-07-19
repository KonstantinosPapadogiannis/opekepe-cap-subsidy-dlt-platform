package models

const (
	// Policy keys — ορισμός στο shared package (OPEKEPE-HLF/chaincode/models).
	// Farmer keys (PrefixFarmer, PrefixFarmerFabric) είναι επίσης στο shared package.
	KeyPolicyActive = "POLICY::ACTIVE" // → string τρέχοντος version
	PrefixPolicy    = "POLICY"         // POLICY::{version} → EligibilityPolicy JSON

	// Primary key prefixes
	PrefixEntitlementRequest  = "ENT_REQ"      // ENT_REQ::{farmerId}::{kapPeriod}
	PrefixVerification        = "ENT_VERIFY"   // ENT_VERIFY::{requestId}::FARMER | LAND
	PrefixAllocation          = "ENT_ALLOC"    // ENT_ALLOC::{requestId}
	PrefixEntitlement         = "ENT"          // ENT::{farmerId}::{kapPeriod}::{index}
	PrefixEntitlementSummary  = "ENT_SUMMARY"  // ENT_SUMMARY::{farmerId}::{kapPeriod}
	PrefixEntitlementCampaign = "ENT_CAMPAIGN" // ENT_CAMPAIGN::{kapPeriod} → submission window

	// Verification subtypes (suffix στο key)
	VerifSuffixFarmer       = "FARMER"
	VerifSuffixLand         = "LAND"          // τελική επαλήθευση γης (OPEKEPE μετά LPIS)
	VerifSuffixLandRegional = "LAND_REGIONAL" // ενδιάμεση εγγραφή Περιφέρειας

	// Composite key object types (secondary indexes)
	// Χρησιμοποιούνται με CreateCompositeKey() / GetStateByPartialCompositeKey()
	IndexRequestByStatus    = "reqByStatus" // attrs: (status, kapPeriod, requestId)
	IndexEntitlementByOwner = "entByOwner"  // attrs: (currentOwner, kapPeriod, entitlementId)
	IndexEntitlementStatus  = "entByStatus" // attrs: (status, kapPeriod, entitlementId)

	// PDC collection names
	CollectionAADE     = "entitlement-opekepe-aade-collection"
	CollectionRegional = "entitlement-opekepe-regional-collection"
)
