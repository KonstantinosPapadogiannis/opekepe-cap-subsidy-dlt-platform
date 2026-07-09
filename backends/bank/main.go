// Command bank is the Τράπεζα (paying bank) backend service.
//
// Role: Payment Endorser. It listens for payment orders issued by OPEKEPE,
// runs the Mock Core Banking transfer (IBAN validation + execution) and records
// the result on-chain, signing as BankMSP.
//
// The PAYMENT_FAILURE scenario (Κωνσταντίνου) returns PAYMENT_EXECUTION_TIMEOUT
// on the first attempt. A core-banking timeout is an *unknown* outcome, not a
// definitive failure, so by default the bank reconciles by retrying internally
// before recording a terminal state on-chain (mode "auto"). Set
// OPEKEPE_BANK_MODE=record-failure to instead record the PAYMENT_FAILED state
// after the first attempt (note: the deployed chaincode has no reprocess
// entrypoint, so the application then remains PAYMENT_FAILED).
package main

import (
	"context"
	"os"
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
		mode = "auto"
	}
	s.Log.Info("payment mode: %s", mode)

	ctx, cancel := svc.SignalContext()
	defer cancel()

	s.Listen(ctx, config.SubsidyCC, paymentHandler(s, mode))

	// Read-only REST API for bank-portal — queries Bank's own peer (BankMSP).
	go httpapi.New(s).Serve(ctx, nil)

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
	_, err := s.Conn.Submit(config.SubsidyCC,
		"PaymentContract:RecordPaymentExecution", svc.JSONString(input))
	s.Report("RecordPaymentExecution "+svc.Short(p.ApplicationID), "EXECUTED ref="+res.BankReference, err)
}

func recordFailed(s *svc.Service, p chain.PaymentOrderIssued, res mock.PaymentResult) {
	input := chain.PaymentRecordInput{
		ApplicationID: p.ApplicationID,
		Status:        chain.PaymentFailed,
		FailureCode:   res.ErrorCode,
		FailureReason: res.ErrorMessage,
	}
	_, err := s.Conn.Submit(config.SubsidyCC,
		"PaymentContract:RecordPaymentExecution", svc.JSONString(input))
	s.Report("RecordPaymentExecution "+svc.Short(p.ApplicationID), "FAILED "+res.ErrorCode, err)
}
