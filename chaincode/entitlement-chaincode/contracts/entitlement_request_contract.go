package contracts

import (
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// EntitlementRequestContract διαχειρίζεται την υποβολή αιτημάτων δικαιωμάτων.
// Endorsement: OPEKEPE μόνο.
type EntitlementRequestContract struct {
	contractapi.Contract
}

// SubmitEntitlementRequest αγρότης υποβάλλει αίτηση δικαιωμάτων ενίσχυσης.
// State: ENT_REQ::{farmerId}::{kapPeriod}
// Event: ENTITLEMENT_REQUEST_SUBMITTED
func (c *EntitlementRequestContract) SubmitEntitlementRequest(ctx contractapi.TransactionContextInterface, requestJSON string) error {
	// TODO: Plan 4 — full implementation
	return nil
}
