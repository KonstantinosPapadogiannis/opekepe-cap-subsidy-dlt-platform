package models

const (
	// Policy keys
	KeyPolicyActive = "POLICY::ACTIVE" // → string του τρέχοντος version
	PrefixPolicy    = "POLICY"         // POLICY::{version} → EligibilityPolicy JSON

	// Farmer keys (written by entitlement-chaincode, readable by all chaincodes on the channel)
	PrefixFarmer       = "FARMER"        // FARMER::{farmerId} → Farmer JSON
	PrefixFarmerFabric = "FARMER_FABRIC" // FARMER_FABRIC::{fabricId} → farmerId string

	// Event names
	EventPolicyCreated = "POLICY_CREATED"
	EventPolicyUpdated = "POLICY_UPDATED"
)

// PolicyCreatedPayload payload του POLICY_CREATED event.
type PolicyCreatedPayload struct {
	Version       string `json:"version"`
	EffectiveDate string `json:"effectiveDate"`
	ExpiryDate    string `json:"expiryDate"`
	CreatedBy     string `json:"createdBy"` // MSP ID
	TxID          string `json:"txId"`
}

// PolicyUpdatedPayload payload του POLICY_UPDATED event.
type PolicyUpdatedPayload struct {
	Version        string `json:"version"`
	PreviousActive string `json:"previousActive"`
	EffectiveDate  string `json:"effectiveDate"`
	ExpiryDate     string `json:"expiryDate"`
	UpdatedBy      string `json:"updatedBy"` // MSP ID
	TxID           string `json:"txId"`
}

// PolicyHistoryEntry μία γραμμή στο audit trail μιας policy version.
// Επιστρέφεται από PolicyContract.GetPolicyHistory().
type PolicyHistoryEntry struct {
	TxID      string             `json:"txId"`
	Timestamp string             `json:"timestamp"` // RFC3339
	IsDelete  bool               `json:"isDelete"`
	Policy    *EligibilityPolicy `json:"policy,omitempty"` // nil αν IsDelete
}
