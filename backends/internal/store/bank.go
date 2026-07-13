package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// BankAccount is one farmer's Core Banking record — the account details plus the
// execution scenario (mirrors mock.BankProfile). JSON tags let it double as the
// provisioning payload.
type BankAccount struct {
	AFM                string `json:"afm"`
	IBAN               string `json:"iban"`
	BankName           string `json:"bankName"`
	SWIFT              string `json:"swift"`
	AccountHolder      string `json:"accountHolder"`
	Success            bool   `json:"success"`
	BankReference      string `json:"bankReference"`
	ErrorCode          string `json:"errorCode"`
	ErrorMessage       string `json:"errorMessage"`
	RetrySuccess       bool   `json:"retrySuccess"`
	RetryBankReference string `json:"retryBankReference"`
}

// PaymentResult is the outcome of a core-banking transfer, mirroring
// mock.PaymentResult so the Bank handlers are a drop-in.
type PaymentResult struct {
	Success       bool
	BankReference string
	ErrorCode     string
	ErrorMessage  string
	ExecutedAt    string
	BankName      string
}

// ValidateIBAN performs a structural check for a Greek IBAN (GR + 25 chars).
func ValidateIBAN(iban string) bool {
	iban = strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(iban)), " ", "")
	return len(iban) == 27 && strings.HasPrefix(iban, "GR")
}

// GetBankAccount returns a farmer's account and whether it exists.
func (s *Store) GetBankAccount(ctx context.Context, afm string) (BankAccount, bool, error) {
	var a BankAccount
	err := s.pool.QueryRow(ctx, `
		SELECT afm, iban, bank_name, swift, account_holder,
		       success, bank_reference, error_code, error_message,
		       retry_success, retry_bank_reference
		  FROM bank_accounts WHERE afm = $1`, afm).
		Scan(&a.AFM, &a.IBAN, &a.BankName, &a.SWIFT, &a.AccountHolder,
			&a.Success, &a.BankReference, &a.ErrorCode, &a.ErrorMessage,
			&a.RetrySuccess, &a.RetryBankReference)
	if errors.Is(err, pgx.ErrNoRows) {
		return BankAccount{}, false, nil
	}
	if err != nil {
		return BankAccount{}, false, err
	}
	return a, true, nil
}

// ExecutePayment runs a transfer for the farmer's order against Core Banking.
// attempt == 1 is the first execution; attempt >= 2 is a reprocess (the
// PAYMENT_FAILURE farmer succeeds only on reprocess). Reproduces
// mock.ExecutePayment exactly, sourced from the database.
func (s *Store) ExecutePayment(ctx context.Context, afm string, amount float64, attempt int) (PaymentResult, error) {
	acct, found, err := s.GetBankAccount(ctx, afm)
	if err != nil {
		return PaymentResult{}, err
	}
	if !found {
		return PaymentResult{Success: false, ErrorCode: "ACCOUNT_NOT_FOUND", ErrorMessage: "ΑΦΜ δεν βρέθηκε στο τραπεζικό σύστημα"}, nil
	}
	if !ValidateIBAN(acct.IBAN) {
		return PaymentResult{Success: false, ErrorCode: "INVALID_IBAN", ErrorMessage: "Μη έγκυρο IBAN", BankName: acct.BankName}, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if attempt >= 2 && acct.RetrySuccess {
		return PaymentResult{Success: true, BankReference: acct.RetryBankReference, ExecutedAt: now, BankName: acct.BankName}, nil
	}
	if acct.Success {
		return PaymentResult{Success: true, BankReference: acct.BankReference, ExecutedAt: now, BankName: acct.BankName}, nil
	}
	return PaymentResult{Success: false, ErrorCode: acct.ErrorCode, ErrorMessage: acct.ErrorMessage, BankName: acct.BankName}, nil
}

// UpsertBankAccount writes (inserts or updates) a farmer's account.
func (s *Store) UpsertBankAccount(ctx context.Context, a BankAccount, source string) error {
	a.AFM = strings.TrimSpace(a.AFM)
	if a.AFM == "" {
		return errors.New("afm is required")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO bank_accounts (
			afm, iban, bank_name, swift, account_holder,
			success, bank_reference, error_code, error_message,
			retry_success, retry_bank_reference, source, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12, now())
		ON CONFLICT (afm) DO UPDATE SET
			iban=EXCLUDED.iban, bank_name=EXCLUDED.bank_name, swift=EXCLUDED.swift,
			account_holder=EXCLUDED.account_holder, success=EXCLUDED.success,
			bank_reference=EXCLUDED.bank_reference, error_code=EXCLUDED.error_code,
			error_message=EXCLUDED.error_message, retry_success=EXCLUDED.retry_success,
			retry_bank_reference=EXCLUDED.retry_bank_reference, source=EXCLUDED.source,
			updated_at=now()`,
		a.AFM, a.IBAN, a.BankName, a.SWIFT, a.AccountHolder,
		a.Success, a.BankReference, a.ErrorCode, a.ErrorMessage,
		a.RetrySuccess, a.RetryBankReference, source)
	return err
}

// seedBankIfEmpty populates an empty accounts registry. A no-op once any row
// exists, so provisioned accounts survive later boots.
func (s *Store) seedBankIfEmpty(ctx context.Context, fixtures []BankAccount) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM bank_accounts`).Scan(&n); err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, nil
	}
	for _, a := range fixtures {
		if err := s.UpsertBankAccount(ctx, a, "seed"); err != nil {
			return 0, err
		}
	}
	return len(fixtures), nil
}
