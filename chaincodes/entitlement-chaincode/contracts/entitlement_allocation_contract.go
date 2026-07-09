package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// EntitlementAllocationContract διαχειρίζεται την κατανομή δικαιωμάτων από το Υπουργείο.
// Endorsement: MinistryMSP μόνο.
type EntitlementAllocationContract struct {
	contractapi.Contract
}

// ApproveNationalAllocation το Υπουργείο εγκρίνει κατανομή δικαιωμάτων.
// Διαβάζει LandVerification για eligibleHa και active policy για τους συντελεστές.
// BaseCount = floor(eligibleHa), BonusCount = floor(base × youngBonusFactor) αν YOUNG.
// State: ENT_ALLOC::{requestId}
// Event: NATIONAL_ALLOCATION_APPROVED
func (c *EntitlementAllocationContract) ApproveNationalAllocation(ctx contractapi.TransactionContextInterface, requestID string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "MinistryMSP" {
		return fmt.Errorf("only MinistryMSP can approve national allocation, got %s", mspID)
	}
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
	if req.Status != localmodels.RequestVerified {
		return fmt.Errorf("request %s must be VERIFIED before allocation, got %s", requestID, req.Status)
	}

	// Διάβασε την τελική LandVerification για να πάρεις eligibleHa
	landVerifKey := localmodels.PrefixVerification + "::" + requestID + "::" + localmodels.VerifSuffixLand
	landVerifBytes, err := ctx.GetStub().GetState(landVerifKey)
	if err != nil {
		return fmt.Errorf("failed to read land verification: %w", err)
	}
	if landVerifBytes == nil {
		return fmt.Errorf("land verification not found for request %s", requestID)
	}
	var landVerif localmodels.LandVerification
	if err := json.Unmarshal(landVerifBytes, &landVerif); err != nil {
		return fmt.Errorf("failed to unmarshal land verification: %w", err)
	}

	// Διάβασε την ενεργή policy
	policy, err := getActivePolicy(ctx)
	if err != nil {
		return err
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	// Υπολογισμός κατανομής
	baseCount := int(landVerif.EligibleHa) // floor — 1 δικαίωμα ανά εκτάριο
	var bonusCount int
	var bonusFactor float64
	if req.Category == localmodels.FarmerYoung {
		bonusFactor = policy.EntitlementRules.YoungFarmerBonusFactor
		bonusCount = int(float64(baseCount) * bonusFactor)
	}
	allocatedCount := baseCount + bonusCount

	// Εφαρμογή ανώτατου ορίου από την policy
	if policy.EntitlementRules.MaxEntitlementsPerFarmer > 0 && allocatedCount > policy.EntitlementRules.MaxEntitlementsPerFarmer {
		allocatedCount = policy.EntitlementRules.MaxEntitlementsPerFarmer
		bonusCount = allocatedCount - baseCount
		if bonusCount < 0 {
			bonusCount = 0
			baseCount = allocatedCount
		}
	}

	alloc := localmodels.NationalAllocation{
		DocType:          "national_allocation",
		AllocationID:     requestID,
		RequestID:        requestID,
		FarmerID:         farmerId,
		KAPPeriod:        kapPeriod,
		AllocatedCount:   allocatedCount,
		BaseCount:        baseCount,
		BonusCount:       bonusCount,
		EntitlementValue: policy.EntitlementRules.BaseValuePerHectare,
		BonusFactor:      bonusFactor,
		PolicyVersion:    policy.Version,
		AllocatedBy:      mspID,
		AllocatedAt:      now,
	}

	allocBytes, err := json.Marshal(alloc)
	if err != nil {
		return fmt.Errorf("failed to marshal allocation: %w", err)
	}
	allocKey := localmodels.PrefixAllocation + "::" + requestID
	if err := ctx.GetStub().PutState(allocKey, allocBytes); err != nil {
		return fmt.Errorf("failed to store allocation: %w", err)
	}

	req.AllocationID = requestID
	if err := updateRequestStatus(ctx, req, reqKey, localmodels.RequestAllocated, now); err != nil {
		return err
	}

	payload, _ := json.Marshal(localmodels.NationalAllocationApprovedPayload{
		RequestID:      requestID,
		FarmerID:       farmerId,
		KAPPeriod:      kapPeriod,
		AllocatedCount: allocatedCount,
	})
	return ctx.GetStub().SetEvent(localmodels.EventNationalAllocationApproved, payload)
}
