package contracts

import (
	"encoding/json"
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// AuditContract read-only queries — δεν γράφει στο state.
// Χρησιμοποιεί CouchDB rich queries (QueryApplicationsByStatus, QueryByFarmer, QueryByScheme).
// Δεν απαιτεί endorsement (evaluate, όχι submit).
type AuditContract struct {
	contractapi.Contract
}

// GetApplicationHistory επιστρέφει πλήρες ιστορικό αίτησης (blockchain history).
// Reads: GetHistoryForKey(APPLICATION::{applicationId})
// Επιστρέφει JSON array: [{txId, timestamp, isDelete, value}, ...]
func (c *AuditContract) GetApplicationHistory(ctx contractapi.TransactionContextInterface, applicationID string) (string, error) {
	if applicationID == "" {
		return "", fmt.Errorf("applicationId is required")
	}

	key := models.PrefixApplication + "::" + applicationID
	return historyToJSON(ctx, key)
}

// GetValidationAuditTrail επιστρέφει snapshot TAX + LAND validation records αίτησης.
// Reads: VALIDATION::{applicationId}::TAX, VALIDATION::{applicationId}::LAND
// Επιστρέφει JSON object: {tax: TaxValidation|null, land: LandValidation|null}
func (c *AuditContract) GetValidationAuditTrail(ctx contractapi.TransactionContextInterface, applicationID string) (string, error) {
	if applicationID == "" {
		return "", fmt.Errorf("applicationId is required")
	}

	taxVal, err := getTaxValidation(ctx, applicationID)
	if err != nil {
		return "", err
	}

	landVal, err := getLandValidation(ctx, applicationID)
	if err != nil {
		return "", err
	}

	type auditTrail struct {
		Tax  *models.TaxValidation  `json:"tax"`
		Land *models.LandValidation `json:"land"`
	}
	trail := auditTrail{Tax: taxVal, Land: landVal}

	out, err := json.Marshal(trail)
	if err != nil {
		return "", fmt.Errorf("failed to marshal audit trail: %w", err)
	}
	return string(out), nil
}

// QueryApplicationsByStatus CouchDB rich query — βρίσκει αιτήσεις βάσει status.
// Selector: {"docType": "subsidy_application", "status": status}
// Απαιτεί CouchDB (δεν λειτουργεί με LevelDB).
func (c *AuditContract) QueryApplicationsByStatus(ctx contractapi.TransactionContextInterface, status string) (string, error) {
	if status == "" {
		return "", fmt.Errorf("status is required")
	}

	// Επιβεβαίωση valid status
	validStatuses := map[string]bool{
		string(models.AppSubmitted):           true,
		string(models.AppUnderValidation):     true,
		string(models.AppValidationComplete):  true,
		string(models.AppEligibilityAssessed): true,
		string(models.AppApproved):            true,
		string(models.AppRejected):            true,
		string(models.AppPaymentOrdered):      true,
		string(models.AppPaymentComplete):     true,
		string(models.AppPaymentFailed):       true,
		string(models.AppCancelled):           true,
	}
	if !validStatuses[status] {
		return "", fmt.Errorf("invalid status %q", status)
	}

	query := fmt.Sprintf(`{"selector":{"docType":"subsidy_application","status":"%s"}}`, status)
	return richQuery(ctx, query)
}

// QueryByFarmer CouchDB rich query — βρίσκει όλες τις αιτήσεις ενός αγρότη.
// Selector: {"docType": "subsidy_application", "farmerId": farmerID}
func (c *AuditContract) QueryByFarmer(ctx contractapi.TransactionContextInterface, farmerID string) (string, error) {
	if farmerID == "" {
		return "", fmt.Errorf("farmerID is required")
	}

	query := fmt.Sprintf(`{"selector":{"docType":"subsidy_application","farmerId":"%s"}}`, farmerID)
	return richQuery(ctx, query)
}

// QueryByScheme CouchDB rich query — βρίσκει αιτήσεις που ζητούν συγκεκριμένο καθεστώς.
// Selector: {"docType": "subsidy_application", "requestedSchemes": {"$elemMatch": {"$eq": scheme}}}
func (c *AuditContract) QueryByScheme(ctx contractapi.TransactionContextInterface, scheme string) (string, error) {
	if scheme == "" {
		return "", fmt.Errorf("scheme is required")
	}

	query := fmt.Sprintf(
		`{"selector":{"docType":"subsidy_application","requestedSchemes":{"$elemMatch":{"$eq":"%s"}}}}`,
		scheme,
	)
	return richQuery(ctx, query)
}
