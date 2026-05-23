package models

const (
	// Policy keys (shared με policy-chaincode στο ίδιο channel/World State)
	// Reads γίνονται απευθείας μέσω GetState() — χωρίς cross-chaincode call.
	KeyPolicyActive = "POLICY::ACTIVE" // → string του τρέχοντος version
	PrefixPolicy    = "POLICY"         // POLICY::{version} → EligibilityPolicy JSON

	// Primary key prefixes
	PrefixEntitlementRequest = "ENT_REQ"     // ENT_REQ::{farmerId}::{kapPeriod}
	PrefixVerification       = "ENT_VERIFY"  // ENT_VERIFY::{requestId}::FARMER | LAND
	PrefixAllocation         = "ENT_ALLOC"   // ENT_ALLOC::{requestId}
	PrefixEntitlement        = "ENT"         // ENT::{farmerId}::{kapPeriod}::{index}
	PrefixEntitlementSummary = "ENT_SUMMARY" // ENT_SUMMARY::{farmerId}::{kapPeriod}

	// Verification subtypes (suffix στο key)
	VerifSuffixFarmer = "FARMER"
	VerifSuffixLand   = "LAND"

	// Composite key object types (secondary indexes)
	// Χρησιμοποιούνται με CreateCompositeKey() / GetStateByPartialCompositeKey()
	IndexRequestByStatus    = "reqByStatus"    // attrs: (status, kapPeriod, requestId)
	IndexEntitlementByOwner = "entByOwner"     // attrs: (currentOwner, kapPeriod, entitlementId)
	IndexEntitlementStatus  = "entByStatus"    // attrs: (status, kapPeriod, entitlementId)

	// Farmer identity keys
	PrefixFarmer       = "FARMER"        // FARMER::{farmerId} → Farmer JSON
	PrefixFarmerFabric = "FARMER_FABRIC" // FARMER_FABRIC::{fabricId} → farmerId string

	// PDC collection names
	CollectionAADE     = "entitlement-opekepe-aade-collection"
	CollectionRegional = "entitlement-opekepe-regional-collection"
)
