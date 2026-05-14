package contracts

import (
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// ApprovalContract διαχειρίζεται την τελική απόφαση έγκρισης/απόρριψης.
// Endorsement: OPEKEPE μόνο, ή AND(OPEKEPE, Ministry) αν escalation.
type ApprovalContract struct {
	contractapi.Contract
}

// EvaluateApprovalPolicy ελέγχει αν απαιτείται escalation στο Υπουργείο.
// Escalation κριτήρια ορίζονται στο active policy (EscalationConfig.ThresholdEuros).
// Δεν γράφει state — μόνο αξιολογεί.
func (c *ApprovalContract) EvaluateApprovalPolicy(ctx contractapi.TransactionContextInterface, applicationID string) (bool, error) {
	// TODO: Plan 5 — full implementation
	// Reads ELIGIBILITY::{applicationID} → FinalAmount
	// Compares with active policy → Escalation.ThresholdEuros
	return false, nil
}

// FinalizeApprovalDecision καταγράφει APPROVED ή REJECTED.
// Αν FinalAmount > threshold: endorsement AND(OPEKEPE, Ministry).
// State: DECISION::{applicationId}
// Event: APPLICATION_APPROVED ή APPLICATION_REJECTED
func (c *ApprovalContract) FinalizeApprovalDecision(ctx contractapi.TransactionContextInterface, applicationID string, decision string) error {
	// TODO: Plan 5 — full implementation
	return nil
}
