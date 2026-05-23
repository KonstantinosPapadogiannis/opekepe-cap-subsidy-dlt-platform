package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
	sharedmodels "OPEKEPE-HLF/chaincode/models"
)

// parseRequestID splits requestId = "{farmerId}_{kapPeriod}" into components.
// ΑΦΜ (farmerId) δεν περιέχει "_", οπότε το split είναι unambiguous.
func parseRequestID(requestID string) (farmerId, kapPeriod string, err error) {
	idx := strings.Index(requestID, "_")
	if idx < 0 {
		return "", "", fmt.Errorf("invalid requestId %q: expected {farmerId}_{kapPeriod}", requestID)
	}
	return requestID[:idx], requestID[idx+1:], nil
}

// getEntitlementRequest reads and parses an EntitlementRequest from world state.
// Returns the request, its state key, and any error.
func getEntitlementRequest(ctx contractapi.TransactionContextInterface, farmerId, kapPeriod string) (*localmodels.EntitlementRequest, string, error) {
	key := localmodels.PrefixEntitlementRequest + "::" + farmerId + "::" + kapPeriod
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read request: %w", err)
	}
	if bytes == nil {
		return nil, "", fmt.Errorf("request not found for farmer %s, period %s", farmerId, kapPeriod)
	}
	var req localmodels.EntitlementRequest
	if err := json.Unmarshal(bytes, &req); err != nil {
		return nil, "", fmt.Errorf("failed to unmarshal request: %w", err)
	}
	return &req, key, nil
}

// getEntitlementRequestByID is a convenience wrapper around getEntitlementRequest.
func getEntitlementRequestByID(ctx contractapi.TransactionContextInterface, requestID string) (*localmodels.EntitlementRequest, string, error) {
	farmerId, kapPeriod, err := parseRequestID(requestID)
	if err != nil {
		return nil, "", err
	}
	return getEntitlementRequest(ctx, farmerId, kapPeriod)
}

// saveRequest marshals and stores an EntitlementRequest.
func saveRequest(ctx contractapi.TransactionContextInterface, req *localmodels.EntitlementRequest, key string) error {
	bytes, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}
	if err := ctx.GetStub().PutState(key, bytes); err != nil {
		return fmt.Errorf("failed to store request: %w", err)
	}
	return nil
}

// updateRequestStatus ενημερώνει status + composite index + UpdatedAt.
func updateRequestStatus(ctx contractapi.TransactionContextInterface, req *localmodels.EntitlementRequest, reqKey string, newStatus localmodels.RequestStatus, now string) error {
	// Remove old composite index entry
	oldIdx, _ := ctx.GetStub().CreateCompositeKey(localmodels.IndexRequestByStatus,
		[]string{string(req.Status), req.KAPPeriod, req.RequestID})
	ctx.GetStub().DelState(oldIdx) //nolint:errcheck

	req.Status = newStatus
	req.UpdatedAt = now

	// Add new composite index entry
	newIdx, _ := ctx.GetStub().CreateCompositeKey(localmodels.IndexRequestByStatus,
		[]string{string(newStatus), req.KAPPeriod, req.RequestID})
	ctx.GetStub().PutState(newIdx, []byte{0x00}) //nolint:errcheck

	return saveRequest(ctx, req, reqKey)
}

// getActivePolicy reads POLICY::ACTIVE → POLICY::{version} and returns the policy.
func getActivePolicy(ctx contractapi.TransactionContextInterface) (*sharedmodels.EligibilityPolicy, error) {
	versionBytes, err := ctx.GetStub().GetState(localmodels.KeyPolicyActive)
	if err != nil {
		return nil, fmt.Errorf("failed to read active policy pointer: %w", err)
	}
	if versionBytes == nil {
		return nil, fmt.Errorf("no active policy configured")
	}
	policyKey := localmodels.PrefixPolicy + "::" + string(versionBytes)
	policyBytes, err := ctx.GetStub().GetState(policyKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read policy %s: %w", string(versionBytes), err)
	}
	if policyBytes == nil {
		return nil, fmt.Errorf("policy %s not found in state", string(versionBytes))
	}
	var policy sharedmodels.EligibilityPolicy
	if err := json.Unmarshal(policyBytes, &policy); err != nil {
		return nil, fmt.Errorf("failed to unmarshal policy: %w", err)
	}
	return &policy, nil
}

// checkAndFinalizeVerifications: αν και οι δύο επαληθεύσεις (FARMER + LAND) έχουν γραφεί,
// ενημερώνει το request status σε VERIFIED ή REJECTED.
func checkAndFinalizeVerifications(ctx contractapi.TransactionContextInterface, requestID, farmerId, kapPeriod string, ts time.Time) error {
	farmerVerifKey := localmodels.PrefixVerification + "::" + requestID + "::" + localmodels.VerifSuffixFarmer
	landVerifKey := localmodels.PrefixVerification + "::" + requestID + "::" + localmodels.VerifSuffixLand

	farmerBytes, err := ctx.GetStub().GetState(farmerVerifKey)
	if err != nil || farmerBytes == nil {
		return nil // farmer verification not yet written
	}
	landBytes, err := ctx.GetStub().GetState(landVerifKey)
	if err != nil || landBytes == nil {
		return nil // land verification not yet written
	}

	var farmerVerif localmodels.FarmerVerification
	var landVerif localmodels.LandVerification
	json.Unmarshal(farmerBytes, &farmerVerif) //nolint:errcheck
	json.Unmarshal(landBytes, &landVerif)     //nolint:errcheck

	req, reqKey, err := getEntitlementRequest(ctx, farmerId, kapPeriod)
	if err != nil {
		return err
	}
	if req.Status == localmodels.RequestRejected || req.Status == localmodels.RequestCompleted {
		return nil // already finalized
	}

	newStatus := localmodels.RequestVerified
	if farmerVerif.Status == localmodels.VerificationRejected || landVerif.Status == localmodels.VerificationRejected {
		newStatus = localmodels.RequestRejected
	}

	return updateRequestStatus(ctx, req, reqKey, newStatus, ts.UTC().Format(time.RFC3339))
}

// kapPeriodExpiry returns the expiry timestamp for a KAP period (e.g. "2023-2027" → "2027-12-31T23:59:59Z").
func kapPeriodExpiry(kapPeriod string) string {
	parts := strings.Split(kapPeriod, "-")
	endYear := parts[len(parts)-1]
	return endYear + "-12-31T23:59:59Z"
}

// updateEntitlementSummaryOut decrements ActiveCount + TotalValue for a farmer losing an entitlement.
func updateEntitlementSummaryOut(ctx contractapi.TransactionContextInterface, farmerId, kapPeriod string, value float64, now string) error {
	key := localmodels.PrefixEntitlementSummary + "::" + farmerId + "::" + kapPeriod
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil || bytes == nil {
		return nil
	}
	var s localmodels.EntitlementSummary
	if err := json.Unmarshal(bytes, &s); err != nil {
		return err
	}
	if s.ActiveCount > 0 {
		s.ActiveCount--
	}
	s.TotalValue -= value
	s.LastUpdated = now
	updated, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return ctx.GetStub().PutState(key, updated)
}

// updateEntitlementSummaryIn increments ActiveCount + TotalValue for a farmer receiving an entitlement.
func updateEntitlementSummaryIn(ctx contractapi.TransactionContextInterface, farmerId, kapPeriod string, value float64, now string) error {
	key := localmodels.PrefixEntitlementSummary + "::" + farmerId + "::" + kapPeriod
	bytes, _ := ctx.GetStub().GetState(key)
	var s localmodels.EntitlementSummary
	if bytes != nil {
		json.Unmarshal(bytes, &s) //nolint:errcheck
	} else {
		s = localmodels.EntitlementSummary{
			DocType:   "entitlement_summary",
			FarmerID:  farmerId,
			KAPPeriod: kapPeriod,
		}
	}
	s.ActiveCount++
	s.TotalCount++
	s.TotalValue += value
	s.LastUpdated = now
	updated, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return ctx.GetStub().PutState(key, updated)
}
