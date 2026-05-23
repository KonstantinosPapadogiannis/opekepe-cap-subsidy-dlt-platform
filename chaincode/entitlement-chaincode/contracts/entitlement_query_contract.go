package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// EntitlementQueryContract read-only queries — δεν γράφει στο state.
// Δεν απαιτεί endorsement (evaluate, όχι submit).
type EntitlementQueryContract struct {
	contractapi.Contract
}

// GetFarmerEntitlements επιστρέφει τη σύνοψη δικαιωμάτων αγρότη για μια ΚΑΠ περίοδο.
// Χρησιμοποιείται και ως cross-chaincode call από το subsidy-chaincode (AssessEligibility).
// Reads: ENT_SUMMARY::{farmerId}::{kapPeriod}
func (c *EntitlementQueryContract) GetFarmerEntitlements(ctx contractapi.TransactionContextInterface, farmerID string, kapPeriod string) (*localmodels.EntitlementSummary, error) {
	if farmerID == "" || kapPeriod == "" {
		return nil, fmt.Errorf("farmerID and kapPeriod are required")
	}
	summaryKey := localmodels.PrefixEntitlementSummary + "::" + farmerID + "::" + kapPeriod
	bytes, err := ctx.GetStub().GetState(summaryKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read entitlement summary: %w", err)
	}
	if bytes == nil {
		return nil, fmt.Errorf("no entitlements found for farmer %s, period %s", farmerID, kapPeriod)
	}
	var summary localmodels.EntitlementSummary
	if err := json.Unmarshal(bytes, &summary); err != nil {
		return nil, fmt.Errorf("failed to unmarshal summary: %w", err)
	}
	return &summary, nil
}

// GetEntitlementHistory επιστρέφει το ιστορικό αλλαγών ενός δικαιώματος (blockchain history).
// Reads: GetHistoryForKey(ENT::{entitlementID})
// Επιστρέφει JSON array με TxID, timestamp, isDelete, value.
func (c *EntitlementQueryContract) GetEntitlementHistory(ctx contractapi.TransactionContextInterface, entitlementID string) (string, error) {
	if entitlementID == "" {
		return "", fmt.Errorf("entitlementID is required")
	}

	entKey := localmodels.PrefixEntitlement + "::" + entitlementID
	iterator, err := ctx.GetStub().GetHistoryForKey(entKey)
	if err != nil {
		return "", fmt.Errorf("failed to get history for entitlement %s: %w", entitlementID, err)
	}
	defer iterator.Close()

	type HistoryEntry struct {
		TxID      string      `json:"txId"`
		Timestamp string      `json:"timestamp"`
		IsDelete  bool        `json:"isDelete"`
		Value     interface{} `json:"value"`
	}

	var entries []HistoryEntry
	for iterator.HasNext() {
		mod, err := iterator.Next()
		if err != nil {
			return "", fmt.Errorf("history iterator error: %w", err)
		}
		entry := HistoryEntry{
			TxID:      mod.TxId,
			Timestamp: time.Unix(mod.Timestamp.Seconds, 0).UTC().Format(time.RFC3339),
			IsDelete:  mod.IsDelete,
		}
		if !mod.IsDelete && len(mod.Value) > 0 {
			var val interface{}
			json.Unmarshal(mod.Value, &val) //nolint:errcheck
			entry.Value = val
		}
		entries = append(entries, entry)
	}

	if entries == nil {
		entries = []HistoryEntry{} // επιστρέφει [] αντί null
	}

	result, err := json.Marshal(entries)
	if err != nil {
		return "", fmt.Errorf("failed to marshal history: %w", err)
	}
	return string(result), nil
}
