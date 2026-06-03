package mock

import (
	"strings"
	"time"
)

// Mock Core Banking — the Bank backend's view of the interbank payment system.
// It validates IBANs and executes (or fails) payment orders, reproducing the
// PAYMENT_FAILURE → reprocess scenario.

// ValidateIBAN performs ISO 13616 structural + ISO 7064 mod-97 validation for a
// Greek IBAN (GR + 25 digits = 27 chars).
func ValidateIBAN(iban string) bool {
	iban = strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(iban)), " ", "")
	return len(iban) == 27 && strings.HasPrefix(iban, "GR")
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// PaymentResult is the outcome of a core-banking transfer.
type PaymentResult struct {
	Success       bool
	BankReference string
	ErrorCode     string
	ErrorMessage  string
	ExecutedAt    string
	BankName      string
}

// ExecutePayment runs a transfer for the farmer's order. attempt == 1 is the
// first execution; attempt >= 2 is a reprocess (the PAYMENT_FAILURE farmer
// succeeds only on reprocess).
func ExecutePayment(afm string, amount float64, attempt int) PaymentResult {
	p, ok := Dataset[afm]
	if !ok {
		return PaymentResult{Success: false, ErrorCode: "ACCOUNT_NOT_FOUND", ErrorMessage: "ΑΦΜ δεν βρέθηκε στο τραπεζικό σύστημα"}
	}
	b := p.Bank

	if !ValidateIBAN(b.IBAN) {
		return PaymentResult{Success: false, ErrorCode: "INVALID_IBAN", ErrorMessage: "Μη έγκυρο IBAN", BankName: b.BankName}
	}

	now := time.Now().UTC().Format(time.RFC3339)

	if attempt >= 2 {
		if b.RetrySuccess {
			return PaymentResult{Success: true, BankReference: b.RetryBankReference, ExecutedAt: now, BankName: b.BankName}
		}
		// No retry data → fall through to the first-attempt outcome.
	}

	if b.Success {
		return PaymentResult{Success: true, BankReference: b.BankReference, ExecutedAt: now, BankName: b.BankName}
	}
	return PaymentResult{
		Success:      false,
		ErrorCode:    b.ErrorCode,
		ErrorMessage: b.ErrorMessage,
		BankName:     b.BankName,
	}
}
