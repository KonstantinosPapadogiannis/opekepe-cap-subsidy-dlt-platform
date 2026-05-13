package contracts

import (
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// ApplicationContract διαχειρίζεται τον κύκλο ζωής αιτήσεων ΕΑΕ.
// Endorsement: OPEKEPE μόνο.
type ApplicationContract struct {
	contractapi.Contract
}

// RegisterApplication ο αγρότης υποβάλλει Ενιαία Αίτηση Ενίσχυσης (ΕΑΕ).
// ApplicationID = ctx.GetStub().GetTxID() — deterministic, unique.
// State: APPLICATION::{applicationId}
// Event: APPLICATION_SUBMITTED
func (c *ApplicationContract) RegisterApplication(ctx contractapi.TransactionContextInterface, applicationJSON string) error {
	// TODO: Plan 5 — full implementation
	return nil
}

// ValidateCompleteness ο ΟΠΕΚΕΠΕ ελέγχει πληρότητα αίτησης.
// State: ενημερώνει APPLICATION::{applicationId} → status = UNDER_VALIDATION
// Event: APPLICATION_COMPLETE
func (c *ApplicationContract) ValidateCompleteness(ctx contractapi.TransactionContextInterface, applicationID string) error {
	// TODO: Plan 5 — full implementation
	return nil
}

// CancelApplication ο ΟΠΕΚΕΠΕ ακυρώνει αίτηση (κατόπιν αιτήματος αγρότη).
// State: ενημερώνει APPLICATION::{applicationId} → status = CANCELLED
// Event: APPLICATION_CANCELLED
func (c *ApplicationContract) CancelApplication(ctx contractapi.TransactionContextInterface, applicationID string, reason string) error {
	// TODO: Plan 5 — full implementation
	return nil
}

// GetApplicationStatus επιστρέφει την τρέχουσα κατάσταση αίτησης.
// Query only — δεν γράφει στο state.
func (c *ApplicationContract) GetApplicationStatus(ctx contractapi.TransactionContextInterface, applicationID string) (string, error) {
	// TODO: Plan 5 — full implementation
	return "", nil
}
