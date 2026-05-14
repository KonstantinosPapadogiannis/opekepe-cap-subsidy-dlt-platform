package contracts

import (
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// PaymentContract διαχειρίζεται εντολές πληρωμής και καταγραφή εκτέλεσης.
// Δύο endorsers: OPEKEPE (issue) και Bank (execution).
type PaymentContract struct {
	contractapi.Contract
}

// IssuePaymentOrder ο ΟΠΕΚΕΠΕ εκδίδει εντολή πληρωμής.
// Endorsement: OPEKEPE μόνο.
// State: PAYMENT_ORDER::{applicationId}
// PDC:   PAYMENT_PRIVATE::{applicationId} → opekepe-bank-collection (IBAN)
// Event: PAYMENT_ORDER_ISSUED
func (c *PaymentContract) IssuePaymentOrder(ctx contractapi.TransactionContextInterface, applicationID string) error {
	// TODO: Plan 5 — full implementation
	return nil
}

// RecordPaymentExecution η Τράπεζα καταγράφει αποτέλεσμα εκτέλεσης πληρωμής.
// Endorsement: Bank μόνο.
// State: PAYMENT_RECORD::{applicationId}
// Event: PAYMENT_COMPLETED ή PAYMENT_FAILED
func (c *PaymentContract) RecordPaymentExecution(ctx contractapi.TransactionContextInterface, paymentRecordJSON string) error {
	// TODO: Plan 5 — full implementation
	return nil
}
