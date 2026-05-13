package contracts

import (
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// EligibilityContract αξιολογεί επιλεξιμότητα αγρότη και υπολογίζει ποσό ενίσχυσης.
// Endorsement: OPEKEPE (+Ministry αν escalation).
type EligibilityContract struct {
	contractapi.Contract
}

// AssessEligibility αξιολογεί αν ο αγρότης πληροί τα κριτήρια ΚΑΠ.
// Cross-chaincode call → entitlement-chaincode:GetFarmerEntitlements() για active entitlements.
// Reads: active policy (POLICY::ACTIVE), validations (TAX + LAND).
// State: ELIGIBILITY::{applicationId}
// Event: ELIGIBILITY_ASSESSED
func (c *EligibilityContract) AssessEligibility(ctx contractapi.TransactionContextInterface, applicationID string) (*models.EligibilityAssessment, error) {
	// TODO: Plan 5 — full implementation
	// 1. Read application
	// 2. Read tax + land validations
	// 3. Cross-chaincode call for entitlements
	// 4. Read active policy
	// 5. Apply eligibility rules
	// 6. Calculate amount with penalty logic
	// 7. Store ELIGIBILITY::{applicationId}
	// 8. Emit ELIGIBILITY_ASSESSED event
	return nil, nil
}

// CalculateEligibleAmount υπολογίζει BES ποσό με KAP penalty logic.
// Καλείται εσωτερικά από AssessEligibility — δεν εκτίθεται ξεχωριστά ως transaction.
// Penalty logic:
//   ≤3% diff  → no penalty
//   3-20%     → reduction = diff
//   20-50%    → penalty 1× diff
//   >50%      → exclusion
//
// BES = min(declared, validated) × entitlementValue × (1 - penalty)
func (c *EligibilityContract) CalculateEligibleAmount(ctx contractapi.TransactionContextInterface, applicationID string) (float64, error) {
	// TODO: Plan 5 — full implementation
	return 0, nil
}
