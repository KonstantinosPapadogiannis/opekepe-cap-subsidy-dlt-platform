package contracts

import (
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// EntitlementQueryContract read-only queries — δεν γράφει στο state.
// Δεν απαιτεί endorsement (evaluate, όχι submit).
type EntitlementQueryContract struct {
	contractapi.Contract
}

// GetFarmerEntitlements επιστρέφει τη σύνοψη δικαιωμάτων αγρότη για μια ΚΑΠ περίοδο.
// Χρησιμοποιείται και ως cross-chaincode call από το subsidy-chaincode (AssessEligibility).
// Reads: ENT_SUMMARY::{farmerId}::{kapPeriod}
func (c *EntitlementQueryContract) GetFarmerEntitlements(ctx contractapi.TransactionContextInterface, farmerID string, kapPeriod string) (*models.EntitlementSummary, error) {
	// TODO: Plan 4 — full implementation
	return nil, nil
}

// GetEntitlementHistory επιστρέφει το ιστορικό αλλαγών ενός δικαιώματος (blockchain history).
// Reads: GetHistoryForKey(ENT::{farmerId}::{kapPeriod}::{index})
func (c *EntitlementQueryContract) GetEntitlementHistory(ctx contractapi.TransactionContextInterface, entitlementID string) (string, error) {
	// TODO: Plan 4 — full implementation
	return "[]", nil
}
