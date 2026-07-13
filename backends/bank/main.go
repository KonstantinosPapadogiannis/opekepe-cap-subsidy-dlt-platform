// Command bank is the Τράπεζα (paying bank) backend service.
//
// Role: Payment Endorser. It listens for payment orders issued by OPEKEPE,
// runs the Mock Core Banking transfer (IBAN validation + execution) and records
// the result on-chain, signing as BankMSP.
//
// Modes (OPEKEPE_BANK_MODE):
//   - "manual"  (default): payment orders are NOT executed automatically. Each
//     order waits at PAYMENT_ORDERED for a bank officer to press «Εκτέλεση» in
//     bank-portal, which calls POST /api/payment-orders/{id}/execute. The manual
//     execution runs the same core-banking transfer (with internal reconcile).
//   - "auto": the bank executes every order as soon as it is issued (fully
//     automatic end-to-end flow).
//   - "record-failure": like auto, but records PAYMENT_FAILED after the first
//     failed attempt instead of reconciling.
//
// The PAYMENT_FAILURE scenario (Κωνσταντίνου) returns PAYMENT_EXECUTION_TIMEOUT
// on the first attempt. A core-banking timeout is an *unknown* outcome, not a
// definitive failure, so both the manual and "auto" paths reconcile by retrying
// internally before recording a terminal state on-chain.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/chain"
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mock"
	"opekepe/backends/internal/svc"
)

func main() {
	s, err := svc.Bootstrap("bank",
		"Τράπεζα — Payment Execution Service",
		"Mock Core Banking · endorses as BankMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	mode := os.Getenv("OPEKEPE_BANK_MODE")
	if mode == "" {
		mode = "manual"
	}
	s.Log.Info("payment mode: %s", mode)

	ctx, cancel := svc.SignalContext()
	defer cancel()

	s.Listen(ctx, config.SubsidyCC, paymentHandler(s, mode))

	// REST API for bank-portal — read queries against Bank's own peer, plus the
	// manual payment-execution endpoint (POST /api/payment-orders/{id}/execute).
	api := httpapi.New(s)
	api.OnExecutePayment(executePaymentAction(s))
	go api.Serve(ctx, nil)

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}

func paymentHandler(s *svc.Service, mode string) svc.Handler {
	return func(ctx context.Context, ev *client.ChaincodeEvent) {
		if ev.EventName != chain.EvPaymentOrderIssued {
			return
		}
		var p chain.PaymentOrderIssued
		if !svc.Unmarshal(ev, &p) {
			s.Log.Warn("could not decode %s payload", ev.EventName)
			return
		}

		bankName := ""
		if prof, ok := mock.Lookup(p.FarmerID); ok {
			bankName = prof.Bank.BankName
			if !mock.ValidateIBAN(prof.Bank.IBAN) {
				s.Log.Warn("IBAN %s failed validation for ΑΦΜ %s", prof.Bank.IBAN, p.FarmerID)
			}
		}
		s.Log.Step("PAYMENT_ORDER_ISSUED %s · €%.2f to ΑΦΜ %s via %s",
			svc.Short(p.ApplicationID), p.Amount, p.FarmerID, bankName)

		// Manual mode: leave the order at PAYMENT_ORDERED for a bank officer to
		// execute from the portal. Nothing is written on-chain here.
		if mode == "manual" {
			s.Log.Info("payment order %s awaiting MANUAL execution (bank-portal «Εντολές Πληρωμής»)",
				svc.Short(p.ApplicationID))
			return
		}

		res := mock.ExecutePayment(p.FarmerID, p.Amount, 1)
		if res.Success {
			recordExecuted(s, p, res)
			return
		}

		s.Log.Warn("attempt #1 failed for %s: %s (%s)", p.FarmerID, res.ErrorCode, res.ErrorMessage)

		if mode == "record-failure" {
			recordFailed(s, p, res)
			return
		}

		// auto mode: reconcile a transient timeout by retrying internally.
		s.Log.Info("core banking reconciliation: reprocessing payment for %s …", p.FarmerID)
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		retry := mock.ExecutePayment(p.FarmerID, p.Amount, 2)
		if retry.Success {
			s.Log.Info("reprocess succeeded for %s (ref %s)", p.FarmerID, retry.BankReference)
			recordExecuted(s, p, retry)
			return
		}
		recordFailed(s, p, retry)
	}
}

func recordExecuted(s *svc.Service, p chain.PaymentOrderIssued, res mock.PaymentResult) {
	input := chain.PaymentRecordInput{
		ApplicationID:  p.ApplicationID,
		Status:         chain.PaymentExecuted,
		ExecutedAmount: p.Amount,
		TransactionRef: res.BankReference,
	}
	err := submitPaymentRecord(s, input)
	s.Report("RecordPaymentExecution "+svc.Short(p.ApplicationID), "EXECUTED ref="+res.BankReference, err)
}

func recordFailed(s *svc.Service, p chain.PaymentOrderIssued, res mock.PaymentResult) {
	input := chain.PaymentRecordInput{
		ApplicationID: p.ApplicationID,
		Status:        chain.PaymentFailed,
		FailureCode:   res.ErrorCode,
		FailureReason: res.ErrorMessage,
	}
	err := submitPaymentRecord(s, input)
	s.Report("RecordPaymentExecution "+svc.Short(p.ApplicationID), "FAILED "+res.ErrorCode, err)
}

// submitPaymentRecord records the terminal payment result on-chain as BankMSP.
//
// A high-value application that was ESCALATED had its APPLICATION key locked with
// a key-level AND(OpekepeMSP, MinistryMSP) endorsement policy at eligibility
// assessment. On this Fabric build the chaincode's post-decision reset of that
// policy (SetStateValidationParameter(key, nil)) is a no-op, so the lock persists
// all the way through payment. A single-org BankMSP submit then cannot satisfy the
// key policy, so we detect that specific rejection and retry the SAME transaction
// co-endorsed by OPEKEPE+Ministry — the payment record touches only public state,
// so the Ministry peer can endorse it, and the submitter is still BankMSP (the
// chaincode's BankMSP-only guard holds). Non-escalated applications have no SBE on
// their key and never reach the retry.
func submitPaymentRecord(s *svc.Service, input chain.PaymentRecordInput) error {
	js := svc.JSONString(input)
	_, err := s.Conn.Submit(config.SubsidyCC, "PaymentContract:RecordPaymentExecution", js)
	if err != nil && strings.Contains(err.Error(), "state based endorsement policy cannot be satisfied") {
		s.Log.Info("payment key is escalation-locked (AND OPEKEPE+Ministry) — retrying co-endorsed")
		_, err = s.Conn.SubmitOpts(config.SubsidyCC, "PaymentContract:RecordPaymentExecution",
			nil, []string{"OpekepeMSP", "MinistryMSP"}, js)
	}
	return err
}

// executePaymentAction is the manual execution hook behind
// POST /api/payment-orders/{id}/execute. It resolves the order's farmer and
// amount from the ledger, runs the Mock Core Banking transfer with the same
// internal reconcile as auto mode (a transient first-attempt timeout is retried
// once), and records the terminal result on-chain as BankMSP.
func executePaymentAction(s *svc.Service) httpapi.ActionFunc {
	return func(appID string) (map[string]any, error) {
		raw, err := s.Conn.Evaluate(config.SubsidyCC,
			"ApplicationContract:GetApplicationStatus", appID)
		if err != nil {
			return nil, fmt.Errorf("application %s not found: %w", svc.Short(appID), err)
		}
		var app struct {
			FarmerID string `json:"farmerId"`
			Status   string `json:"status"`
		}
		if err := json.Unmarshal(raw, &app); err != nil {
			return nil, fmt.Errorf("cannot decode application %s: %w", svc.Short(appID), err)
		}
		if app.Status != chain.AppPaymentOrdered {
			return nil, fmt.Errorf("application %s must be PAYMENT_ORDERED to execute payment, got %s",
				svc.Short(appID), app.Status)
		}

		amount := 0.0
		if amtRaw, aerr := s.Conn.Evaluate(config.SubsidyCC,
			"EligibilityContract:CalculateEligibleAmount", appID); aerr == nil {
			amount, _ = strconv.ParseFloat(strings.TrimSpace(string(amtRaw)), 64)
		}

		s.Log.Step("MANUAL EXECUTE %s · €%.2f to ΑΦΜ %s", svc.Short(appID), amount, app.FarmerID)

		res := mock.ExecutePayment(app.FarmerID, amount, 1)
		if !res.Success {
			s.Log.Warn("attempt #1 failed for %s: %s (%s) — reprocessing",
				app.FarmerID, res.ErrorCode, res.ErrorMessage)
			res = mock.ExecutePayment(app.FarmerID, amount, 2)
		}

		if !res.Success {
			input := chain.PaymentRecordInput{
				ApplicationID: appID, Status: chain.PaymentFailed,
				FailureCode: res.ErrorCode, FailureReason: res.ErrorMessage,
			}
			if rerr := submitPaymentRecord(s, input); rerr != nil {
				return nil, rerr
			}
			s.Report("RecordPaymentExecution "+svc.Short(appID), "FAILED "+res.ErrorCode, nil)
			return nil, fmt.Errorf("payment failed: %s (%s)", res.ErrorMessage, res.ErrorCode)
		}

		input := chain.PaymentRecordInput{
			ApplicationID: appID, Status: chain.PaymentExecuted,
			ExecutedAmount: amount, TransactionRef: res.BankReference,
		}
		if err := submitPaymentRecord(s, input); err != nil {
			return nil, err
		}
		s.Report("RecordPaymentExecution "+svc.Short(appID), "EXECUTED ref="+res.BankReference, nil)
		return map[string]any{
			"applicationId": appID,
			"status":        "EXECUTED",
			"amount":        amount,
			"bankReference": res.BankReference,
			"bankName":      res.BankName,
		}, nil
	}
}
