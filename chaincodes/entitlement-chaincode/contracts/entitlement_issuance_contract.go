package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// EntitlementIssuanceContract εκδίδει τα τελικά δικαιώματα ενίσχυσης.
// Endorsement policy: AND(OpekepeMSP, MinistryMSP) — δεν χρειάζεται επιπλέον MSP check στον κώδικα.
type EntitlementIssuanceContract struct {
	contractapi.Contract
}

// IssueEntitlements δημιουργεί τα μεμονωμένα Entitlement αντικείμενα και το EntitlementSummary.
// entitlementID format: "{farmerId}::{kapPeriod}::{index:04d}"
// State: ENT::{entitlementID} × N  +  ENT_SUMMARY::{farmerId}::{kapPeriod}
// Event: ENTITLEMENTS_ISSUED
func (c *EntitlementIssuanceContract) IssueEntitlements(ctx contractapi.TransactionContextInterface, requestID string) error {
	if requestID == "" {
		return fmt.Errorf("requestId is required")
	}

	farmerId, kapPeriod, err := parseRequestID(requestID)
	if err != nil {
		return err
	}

	req, reqKey, err := getEntitlementRequest(ctx, farmerId, kapPeriod)
	if err != nil {
		return err
	}
	if req.Status != localmodels.RequestAllocated {
		return fmt.Errorf("request %s must be ALLOCATED before issuance, got %s", requestID, req.Status)
	}

	// Διάβασε την κατανομή
	allocKey := localmodels.PrefixAllocation + "::" + requestID
	allocBytes, err := ctx.GetStub().GetState(allocKey)
	if err != nil {
		return fmt.Errorf("failed to read allocation: %w", err)
	}
	if allocBytes == nil {
		return fmt.Errorf("allocation not found for request %s", requestID)
	}
	var alloc localmodels.NationalAllocation
	if err := json.Unmarshal(allocBytes, &alloc); err != nil {
		return fmt.Errorf("failed to unmarshal allocation: %w", err)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)
	expiresAt := kapPeriodExpiry(kapPeriod)

	// Έκδοση ξεχωριστών Entitlement objects
	// Indexes 0..BaseCount-1 = base, BaseCount..AllocatedCount-1 = bonus (YOUNG)
	var totalValue, baseValue float64
	for i := 0; i < alloc.AllocatedCount; i++ {
		isBonus := i >= alloc.BaseCount
		entID := fmt.Sprintf("%s::%s::%04d", farmerId, kapPeriod, i)

		ent := localmodels.Entitlement{
			DocType:       "entitlement",
			EntitlementID: entID,
			FarmerID:      farmerId,
			KAPPeriod:     kapPeriod,
			Index:         i,
			Status:        localmodels.EntitlementActive,
			Value:         alloc.EntitlementValue,
			IsBonus:       isBonus,
			OriginalOwner: farmerId,
			CurrentOwner:  farmerId,
			IssuedAt:      now,
			ExpiresAt:     expiresAt,
		}

		entKey := localmodels.PrefixEntitlement + "::" + entID
		entBytes, err := json.Marshal(ent)
		if err != nil {
			return fmt.Errorf("failed to marshal entitlement %d: %w", i, err)
		}
		if err := ctx.GetStub().PutState(entKey, entBytes); err != nil {
			return fmt.Errorf("failed to store entitlement %d: %w", i, err)
		}

		// Index: (currentOwner, kapPeriod, entitlementId) — για lookup "δικαιώματα αγρότη"
		ownerIdx, _ := ctx.GetStub().CreateCompositeKey(localmodels.IndexEntitlementByOwner,
			[]string{farmerId, kapPeriod, entID})
		ctx.GetStub().PutState(ownerIdx, []byte{0x00}) //nolint:errcheck

		// Index: (status, kapPeriod, entitlementId) — για lookup "active δικαιώματα περιόδου"
		statusIdx, _ := ctx.GetStub().CreateCompositeKey(localmodels.IndexEntitlementStatus,
			[]string{string(localmodels.EntitlementActive), kapPeriod, entID})
		ctx.GetStub().PutState(statusIdx, []byte{0x00}) //nolint:errcheck

		totalValue += alloc.EntitlementValue
		if !isBonus {
			baseValue += alloc.EntitlementValue
		}
	}

	// EntitlementSummary — aggregate view για γρήγορα queries
	summary := localmodels.EntitlementSummary{
		DocType:     "entitlement_summary",
		FarmerID:    farmerId,
		KAPPeriod:   kapPeriod,
		TotalCount:  alloc.AllocatedCount,
		ActiveCount: alloc.AllocatedCount,
		BonusCount:  alloc.BonusCount,
		TotalValue:  totalValue,
		BaseValue:   baseValue,
		LastUpdated: now,
	}
	summaryKey := localmodels.PrefixEntitlementSummary + "::" + farmerId + "::" + kapPeriod
	summaryBytes, err := json.Marshal(summary)
	if err != nil {
		return fmt.Errorf("failed to marshal summary: %w", err)
	}
	if err := ctx.GetStub().PutState(summaryKey, summaryBytes); err != nil {
		return fmt.Errorf("failed to store summary: %w", err)
	}

	// Ενημέρωση request status → COMPLETED
	if err := updateRequestStatus(ctx, req, reqKey, localmodels.RequestCompleted, now); err != nil {
		return err
	}

	payload, _ := json.Marshal(localmodels.EntitlementsIssuedPayload{
		FarmerID:    farmerId,
		KAPPeriod:   kapPeriod,
		TotalIssued: alloc.AllocatedCount,
		BonusIssued: alloc.BonusCount,
		TotalValue:  totalValue,
	})
	return ctx.GetStub().SetEvent(localmodels.EventEntitlementsIssued, payload)
}
