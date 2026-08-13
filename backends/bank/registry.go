package main

import (
	"context"
	"fmt"
	"time"

	"opekepe/backends/internal/regclient"
)

// This file is the Bank connector's view of the Bank's Core Banking system.
//
// The types below mirror external/bank-core/store's JSON shapes field for field.
// They are deliberately NOT shared: a shared type would be a compile-time link
// between the consortium plane and the external plane, and the whole point of
// the split is that the core banking system can be re-implemented, replaced or
// upgraded behind its HTTP contract without the connector noticing.

// BankAccount is one farmer's account as core banking reports it.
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

// PaymentResult is the outcome of a transfer.
type PaymentResult struct {
	Success       bool   `json:"success"`
	BankReference string `json:"bankReference"`
	ErrorCode     string `json:"errorCode"`
	ErrorMessage  string `json:"errorMessage"`
	ExecutedAt    string `json:"executedAt"`
	BankName      string `json:"bankName"`
}

type accountResponse struct {
	Account   BankAccount `json:"account"`
	IBANValid bool        `json:"ibanValid"`
}

// banker is the connector's gateway to core banking. Every method can fail, and
// that is the point: the previous in-process version could not, so an
// unreachable database silently became "this farmer has no account".
type banker struct {
	reg *regclient.Client
}

// account returns the beneficiary's bank and whether their IBAN validates.
// A farmer who is not a customer yields regclient.ErrNotFound — a fact. Anything
// else is a failure to consult core banking at all.
func (b banker) account(ctx context.Context, afm string) (bankName string, ibanValid bool, err error) {
	var out accountResponse
	if err := b.reg.Get(ctx, "/v1/accounts/"+afm, &out); err != nil {
		return "", false, err
	}
	return out.Account.BankName, out.IBANValid, nil
}

// payee names the beneficiary of a payment order for the orders list. The IBAN
// is never public ledger state, so it can only come from the Bank's own
// registry — which is also the realistic source: the executing bank knows its
// own customers.
func (b banker) payee(afm string) (holder, iban string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out accountResponse
	if err := b.reg.Get(ctx, "/v1/accounts/"+afm, &out); err != nil {
		return "", "", false
	}
	return out.Account.AccountHolder, out.Account.IBAN, true
}

// execute runs a transfer (attempt 1 = first try, >= 2 = reprocess).
//
// The idempotency key is derived from data the connector already holds, so the
// same logical transfer produces the same key across a connector restart. This
// closes a real hazard: svc.listenLoop replays from block 0 on reconnect when
// checkpointing is off, so without a key a restart would re-execute every
// payment order it had ever seen.
func (b banker) execute(ctx context.Context, appID, afm string, amount float64, attempt int) (PaymentResult, error) {
	var out PaymentResult
	req := map[string]any{"afm": afm, "amount": amount, "attempt": attempt}
	key := fmt.Sprintf("pay:%s:%d", appID, attempt)
	if err := b.reg.Post(ctx, "/v1/payments", key, req, &out); err != nil {
		return PaymentResult{}, err
	}
	return out, nil
}

// upsertAccount provisions or updates an account on behalf of bank staff. The
// portal still calls POST /api/admin/registry on the connector; the connector is
// now an authenticated proxy in front of core banking rather than a second
// writer into its database.
func (b banker) upsertAccount(ctx context.Context, acct BankAccount) (map[string]any, error) {
	var out map[string]any
	if err := b.reg.Post(ctx, "/v1/accounts", "", acct, &out); err != nil {
		return nil, err
	}
	return out, nil
}
