package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/policy-chaincode/models"
)

// PolicyContract διαχειρίζεται κανόνες επιλεξιμότητας ΚΑΠ on-chain.
// Endorsement policy: AND(OpekepeMSP.peer, MinistryMSP.peer) για writes.
// Query functions δεν απαιτούν endorsement.
type PolicyContract struct {
	contractapi.Contract
}

// CreatePolicy αποθηκεύει μια νέα EligibilityPolicy on-chain και την ορίζει ως ενεργή.
// Απαιτεί: η version δεν πρέπει να υπάρχει ήδη.
// State: POLICY::{version} → JSON, POLICY::ACTIVE → version string.
func (c *PolicyContract) CreatePolicy(ctx contractapi.TransactionContextInterface, policyJSON string) error {
	var policy models.EligibilityPolicy
	if err := json.Unmarshal([]byte(policyJSON), &policy); err != nil {
		return fmt.Errorf("invalid policy JSON: %w", err)
	}

	if policy.Version == "" {
		return fmt.Errorf("policy version is required")
	}

	versionKey := models.PrefixPolicy + "::" + policy.Version

	existing, err := ctx.GetStub().GetState(versionKey)
	if err != nil {
		return fmt.Errorf("failed to read state: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("policy version %s already exists — use UpdatePolicy for a new version", policy.Version)
	}

	if err := setMetadata(ctx, &policy); err != nil {
		return err
	}
	policy.DocType = "eligibility_policy"

	bytes, err := json.Marshal(policy)
	if err != nil {
		return fmt.Errorf("failed to marshal policy: %w", err)
	}

	if err := ctx.GetStub().PutState(versionKey, bytes); err != nil {
		return fmt.Errorf("failed to store policy: %w", err)
	}
	if err := ctx.GetStub().PutState(models.KeyPolicyActive, []byte(policy.Version)); err != nil {
		return fmt.Errorf("failed to update active pointer: %w", err)
	}

	payload := models.PolicyCreatedPayload{
		Version:       policy.Version,
		EffectiveDate: policy.EffectiveDate,
		ExpiryDate:    policy.ExpiryDate,
		CreatedBy:     policy.UpdatedBy,
		TxID:          policy.TxID,
	}
	payloadBytes, _ := json.Marshal(payload)
	return ctx.GetStub().SetEvent(models.EventPolicyCreated, payloadBytes)
}

// UpdatePolicy δημιουργεί νέα έκδοση policy και την ορίζει ως ενεργή.
// Απαιτεί: τουλάχιστον μία policy να υπάρχει ήδη (POLICY::ACTIVE πρέπει να υπάρχει).
// Η νέα version δεν πρέπει να υπάρχει ήδη.
func (c *PolicyContract) UpdatePolicy(ctx contractapi.TransactionContextInterface, policyJSON string) error {
	var policy models.EligibilityPolicy
	if err := json.Unmarshal([]byte(policyJSON), &policy); err != nil {
		return fmt.Errorf("invalid policy JSON: %w", err)
	}

	if policy.Version == "" {
		return fmt.Errorf("policy version is required")
	}

	// Ελέγχουμε ότι υπάρχει ήδη τουλάχιστον μία ενεργή policy.
	activeBytes, err := ctx.GetStub().GetState(models.KeyPolicyActive)
	if err != nil {
		return fmt.Errorf("failed to read active policy pointer: %w", err)
	}
	if activeBytes == nil {
		return fmt.Errorf("no active policy found — use CreatePolicy for the first policy")
	}
	previousActive := string(activeBytes)

	// Νέα version δεν πρέπει να υπάρχει.
	versionKey := models.PrefixPolicy + "::" + policy.Version
	existing, err := ctx.GetStub().GetState(versionKey)
	if err != nil {
		return fmt.Errorf("failed to read state: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("policy version %s already exists — provide a new version string", policy.Version)
	}

	if err := setMetadata(ctx, &policy); err != nil {
		return err
	}
	policy.DocType = "eligibility_policy"

	bytes, err := json.Marshal(policy)
	if err != nil {
		return fmt.Errorf("failed to marshal policy: %w", err)
	}

	if err := ctx.GetStub().PutState(versionKey, bytes); err != nil {
		return fmt.Errorf("failed to store policy: %w", err)
	}
	if err := ctx.GetStub().PutState(models.KeyPolicyActive, []byte(policy.Version)); err != nil {
		return fmt.Errorf("failed to update active pointer: %w", err)
	}

	payload := models.PolicyUpdatedPayload{
		Version:        policy.Version,
		PreviousActive: previousActive,
		EffectiveDate:  policy.EffectiveDate,
		ExpiryDate:     policy.ExpiryDate,
		UpdatedBy:      policy.UpdatedBy,
		TxID:           policy.TxID,
	}
	payloadBytes, _ := json.Marshal(payload)
	return ctx.GetStub().SetEvent(models.EventPolicyUpdated, payloadBytes)
}

// GetActivePolicy επιστρέφει την τρέχουσα ενεργή EligibilityPolicy.
// Διαβάζει POLICY::ACTIVE → version → POLICY::{version}.
func (c *PolicyContract) GetActivePolicy(ctx contractapi.TransactionContextInterface) (*models.EligibilityPolicy, error) {
	activeBytes, err := ctx.GetStub().GetState(models.KeyPolicyActive)
	if err != nil {
		return nil, fmt.Errorf("failed to read active policy pointer: %w", err)
	}
	if activeBytes == nil {
		return nil, fmt.Errorf("no active policy found")
	}

	return getPolicyByVersion(ctx, string(activeBytes))
}

// GetPolicyByVersion επιστρέφει μια συγκεκριμένη έκδοση EligibilityPolicy.
func (c *PolicyContract) GetPolicyByVersion(ctx contractapi.TransactionContextInterface, version string) (*models.EligibilityPolicy, error) {
	if version == "" {
		return nil, fmt.Errorf("version is required")
	}
	return getPolicyByVersion(ctx, version)
}

// getPolicyByVersion εσωτερική συνάρτηση ανάγνωσης policy από World State.
func getPolicyByVersion(ctx contractapi.TransactionContextInterface, version string) (*models.EligibilityPolicy, error) {
	key := models.PrefixPolicy + "::" + version
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read policy %s: %w", version, err)
	}
	if bytes == nil {
		return nil, fmt.Errorf("policy version %s not found", version)
	}

	var policy models.EligibilityPolicy
	if err := json.Unmarshal(bytes, &policy); err != nil {
		return nil, fmt.Errorf("failed to unmarshal policy %s: %w", version, err)
	}
	return &policy, nil
}

// setMetadata συμπληρώνει TxID, UpdatedBy (MSP ID) και UpdatedAt από το transaction context.
func setMetadata(ctx contractapi.TransactionContextInterface, policy *models.EligibilityPolicy) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}

	policy.TxID = ctx.GetStub().GetTxID()
	policy.UpdatedBy = mspID
	policy.UpdatedAt = ts.AsTime().UTC().Format(time.RFC3339)
	return nil
}
