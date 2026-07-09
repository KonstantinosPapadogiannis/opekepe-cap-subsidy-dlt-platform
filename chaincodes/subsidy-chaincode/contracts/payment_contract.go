package contracts

import (
	"encoding/json"
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// PaymentContract διαχειρίζεται εντολές πληρωμής και καταγραφή εκτέλεσης.
// Δύο endorsers: OPEKEPE (issue) και Bank (execution).
type PaymentContract struct {
	contractapi.Contract
}

// IssuePaymentOrder ο ΟΠΕΚΕΠΕ εκδίδει εντολή πληρωμής.
// Το IBAN και τα τραπεζικά στοιχεία λαμβάνονται από το transient map (κλειδί "paymentPrivate")
// και αποθηκεύονται ΑΠΟΚΛΕΙΣΤΙΚΑ στο PDC opekepe-bank-collection.
//
// Endorsement: OPEKEPE μόνο.
// State: PAYMENT_ORDER::{applicationId}
// PDC (transient "paymentPrivate"): PAYMENT_PRIVATE::{applicationId} → opekepe-bank-collection
// Event: PAYMENT_ORDER_ISSUED
func (c *PaymentContract) IssuePaymentOrder(ctx contractapi.TransactionContextInterface, applicationID string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can issue payment orders, got %s", mspID)
	}
	if applicationID == "" {
		return fmt.Errorf("applicationId is required")
	}

	app, appKey, err := getApplication(ctx, applicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppApproved {
		return fmt.Errorf("application %s must be APPROVED to issue a payment order, got %s", applicationID, app.Status)
	}

	// Διάβασε ApprovalDecision για να πάρεις το approved amount
	decKey := models.PrefixDecision + "::" + applicationID
	decBytes, err := ctx.GetStub().GetState(decKey)
	if err != nil {
		return fmt.Errorf("failed to read decision: %w", err)
	}
	if decBytes == nil {
		return fmt.Errorf("approval decision not found for application %s", applicationID)
	}
	var decision models.ApprovalDecision
	if err := json.Unmarshal(decBytes, &decision); err != nil {
		return fmt.Errorf("failed to unmarshal decision: %w", err)
	}
	if decision.Decision != "APPROVED" {
		return fmt.Errorf("application %s decision is %s, not APPROVED", applicationID, decision.Decision)
	}

	// Διάβασε EligibilityAssessment για scheme breakdown
	eligKey := models.PrefixEligibility + "::" + applicationID
	eligBytes, err := ctx.GetStub().GetState(eligKey)
	if err != nil {
		return fmt.Errorf("failed to read eligibility assessment: %w", err)
	}
	if eligBytes == nil {
		return fmt.Errorf("eligibility assessment not found for application %s", applicationID)
	}
	var assessment models.EligibilityAssessment
	if err := json.Unmarshal(eligBytes, &assessment); err != nil {
		return fmt.Errorf("failed to unmarshal eligibility assessment: %w", err)
	}

	// Αποθήκευση ευαίσθητων τραπεζικών στοιχείων από transient map → PDC
	transient, err := ctx.GetStub().GetTransient()
	if err != nil {
		return fmt.Errorf("failed to read transient map: %w", err)
	}
	privateBytes, ok := transient["paymentPrivate"]
	if !ok {
		return fmt.Errorf("transient key 'paymentPrivate' is required (must contain IBAN and bank details)")
	}
	// Επαλήθευση ότι το JSON είναι valid PaymentPrivate
	var payPrivate models.PaymentPrivate
	if err := json.Unmarshal(privateBytes, &payPrivate); err != nil {
		return fmt.Errorf("invalid paymentPrivate JSON: %w", err)
	}
	if payPrivate.IBAN == "" {
		return fmt.Errorf("IBAN is required in paymentPrivate")
	}
	// Προσθήκη OrderID στα private data
	payPrivate.OrderID = applicationID
	updatedPrivate, _ := json.Marshal(payPrivate)

	pdcKey := "PAYMENT_PRIVATE::" + applicationID
	if err := ctx.GetStub().PutPrivateData(models.CollectionBank, pdcKey, updatedPrivate); err != nil {
		return fmt.Errorf("failed to store payment private data: %w", err)
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	order := models.PaymentOrder{
		DocType:         "payment_order",
		OrderID:         applicationID,
		ApplicationID:   applicationID,
		FarmerID:        app.FarmerID,
		Amount:          decision.ApprovedAmount,
		Currency:        "EUR",
		Status:          models.PaymentPending,
		SchemeBreakdown: assessment.SchemeAmounts,
		IssuedBy:        mspID,
		IssuedAt:        now,
	}

	orderKey := models.PrefixPaymentOrder + "::" + applicationID
	orderBytes, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("failed to marshal payment order: %w", err)
	}
	if err := ctx.GetStub().PutState(orderKey, orderBytes); err != nil {
		return fmt.Errorf("failed to store payment order: %w", err)
	}

	// Secondary index για παρακολούθηση status πληρωμής
	payIdx, _ := ctx.GetStub().CreateCompositeKey(models.IndexPayByStatus,
		[]string{string(models.PaymentPending), applicationID})
	ctx.GetStub().PutState(payIdx, []byte{0x00}) //nolint:errcheck

	// Ενημέρωση application
	app.PaymentOrderID = applicationID
	if err := updateAppStatus(ctx, app, appKey, models.AppPaymentOrdered, now); err != nil {
		return err
	}

	payload, _ := json.Marshal(models.PaymentOrderIssuedPayload{
		ApplicationID: applicationID,
		FarmerID:      app.FarmerID,
		OrderID:       applicationID,
		Amount:        decision.ApprovedAmount,
		Currency:      "EUR",
	})
	return ctx.GetStub().SetEvent(models.EventPaymentOrderIssued, payload)
}

// RecordPaymentExecution η Τράπεζα καταγράφει αποτέλεσμα εκτέλεσης πληρωμής.
// Endorsement: BankMSP μόνο.
// State: PAYMENT_RECORD::{applicationId} + ενημέρωση PAYMENT_ORDER status
// Event: PAYMENT_COMPLETED ή PAYMENT_FAILED
func (c *PaymentContract) RecordPaymentExecution(ctx contractapi.TransactionContextInterface, paymentRecordJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "BankMSP" {
		return fmt.Errorf("only BankMSP can record payment execution, got %s", mspID)
	}

	var rec models.PaymentRecord
	if err := json.Unmarshal([]byte(paymentRecordJSON), &rec); err != nil {
		return fmt.Errorf("invalid payment record JSON: %w", err)
	}
	if rec.ApplicationID == "" {
		return fmt.Errorf("applicationId is required")
	}
	if rec.Status != models.PaymentExecuted && rec.Status != models.PaymentFailed {
		return fmt.Errorf("payment status must be EXECUTED or FAILED, got %s", rec.Status)
	}

	// Βεβαιωθείτε ότι η εντολή πληρωμής υπάρχει και είναι PENDING
	orderKey := models.PrefixPaymentOrder + "::" + rec.ApplicationID
	orderBytes, err := ctx.GetStub().GetState(orderKey)
	if err != nil {
		return fmt.Errorf("failed to read payment order: %w", err)
	}
	if orderBytes == nil {
		return fmt.Errorf("payment order not found for application %s", rec.ApplicationID)
	}
	var order models.PaymentOrder
	if err := json.Unmarshal(orderBytes, &order); err != nil {
		return fmt.Errorf("failed to unmarshal payment order: %w", err)
	}
	if order.Status != models.PaymentPending && order.Status != models.PaymentReprocess {
		return fmt.Errorf("payment order for application %s is not PENDING or REPROCESS, got %s", rec.ApplicationID, order.Status)
	}

	app, appKey, err := getApplication(ctx, rec.ApplicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppPaymentOrdered {
		return fmt.Errorf("application %s must be PAYMENT_ORDERED, got %s", rec.ApplicationID, app.Status)
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	rec.DocType = "payment_record"
	rec.RecordID = rec.ApplicationID
	rec.OrderID = rec.ApplicationID
	rec.FarmerID = app.FarmerID
	rec.ExecutedBy = mspID
	rec.ExecutedAt = now

	// Αποθήκευση PAYMENT_RECORD::{applicationId}
	recKey := models.PrefixPaymentRecord + "::" + rec.ApplicationID
	recBytes, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("failed to marshal payment record: %w", err)
	}
	if err := ctx.GetStub().PutState(recKey, recBytes); err != nil {
		return fmt.Errorf("failed to store payment record: %w", err)
	}

	// Ενημέρωση PAYMENT_ORDER status
	oldPayIdx, _ := ctx.GetStub().CreateCompositeKey(models.IndexPayByStatus,
		[]string{string(order.Status), rec.ApplicationID})
	ctx.GetStub().DelState(oldPayIdx) //nolint:errcheck

	if rec.Status == models.PaymentExecuted {
		order.Status = models.PaymentExecuted
	} else {
		order.Status = models.PaymentFailed
	}
	updatedOrder, _ := json.Marshal(order)
	ctx.GetStub().PutState(orderKey, updatedOrder) //nolint:errcheck

	newPayIdx, _ := ctx.GetStub().CreateCompositeKey(models.IndexPayByStatus,
		[]string{string(order.Status), rec.ApplicationID})
	ctx.GetStub().PutState(newPayIdx, []byte{0x00}) //nolint:errcheck

	// Ενημέρωση application status
	var newAppStatus models.ApplicationStatus
	if rec.Status == models.PaymentExecuted {
		newAppStatus = models.AppPaymentComplete
	} else {
		newAppStatus = models.AppPaymentFailed
	}
	if err := updateAppStatus(ctx, app, appKey, newAppStatus, now); err != nil {
		return err
	}

	// Event
	if rec.Status == models.PaymentExecuted {
		payload, _ := json.Marshal(models.PaymentCompletedPayload{
			ApplicationID:  rec.ApplicationID,
			FarmerID:       app.FarmerID,
			ExecutedAmount: rec.ExecutedAmount,
			TransactionRef: rec.TransactionRef,
		})
		return ctx.GetStub().SetEvent(models.EventPaymentCompleted, payload)
	}

	payload, _ := json.Marshal(models.PaymentFailedPayload{
		ApplicationID: rec.ApplicationID,
		FarmerID:      app.FarmerID,
		FailureCode:   rec.FailureCode,
	})
	return ctx.GetStub().SetEvent(models.EventPaymentFailed, payload)
}
