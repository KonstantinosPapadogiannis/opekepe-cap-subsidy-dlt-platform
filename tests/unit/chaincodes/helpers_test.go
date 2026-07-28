// Shared test helpers for the centralized chaincode contract tests. All test
// files here are package chaincodes_test, so these helpers (and the ones in
// policy_contract_test.go) are visible across the whole suite.
package chaincodes_test

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	entcontracts "OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	subcontracts "OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"

	"opekepe-tests/unit/chaincodes/mocks"
)

// ── Campaign (submission window) test helpers ─────────────────────────────────
// The Submit/Register/verification paths are now gated on a submission window. These
// helpers open (and, where verifications are exercised, close) that window so tests
// drive the real time-gate deterministically via the mock stub clock.

const testKAPPeriod = "2023-2027"
const entDeadline = "2026-06-01T00:00:00Z"
const subDeadline = "2026-06-01T00:00:00Z"

// openEntCampaign opens the entitlement submission window for the standard period.
// ctx must sign as OpekepeMSP or MinistryMSP (dual-control is enforced at submit).
func openEntCampaign(t *testing.T, ctx *contractapi.TransactionContext) {
	t.Helper()
	if err := (&entcontracts.EntitlementCampaignContract{}).OpenEntitlementCampaign(ctx, testKAPPeriod, entDeadline); err != nil {
		t.Fatalf("openEntCampaign: %v", err)
	}
}

// closeEntCampaign advances the stub clock past the deadline and closes the window,
// so verification writes (which require a CLOSED campaign) are permitted. ctx must
// sign as OpekepeMSP.
func closeEntCampaign(t *testing.T, ctx *contractapi.TransactionContext) {
	t.Helper()
	ctx.GetStub().(*mocks.Stub).SetTimestamp(time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC))
	if err := (&entcontracts.EntitlementCampaignContract{}).CloseEntitlementCampaign(ctx, testKAPPeriod); err != nil {
		t.Fatalf("closeEntCampaign: %v", err)
	}
}

// openSubCampaign opens the annual ΕΑΕ submission window for a year (OpekepeMSP).
func openSubCampaign(t *testing.T, ctx *contractapi.TransactionContext, year int) {
	t.Helper()
	if err := (&subcontracts.SubsidyCampaignContract{}).OpenSubsidyCampaign(ctx, year, subDeadline); err != nil {
		t.Fatalf("openSubCampaign: %v", err)
	}
}

// ensureSubCampaign opens the ΕΑΕ window for a year only if not already open (so a
// helper that registers multiple apps in one test doesn't double-open).
func ensureSubCampaign(t *testing.T, ctx *contractapi.TransactionContext, year int) {
	t.Helper()
	stub := ctx.GetStub().(*mocks.Stub)
	if stub.State["SUB_CAMPAIGN::"+strconv.Itoa(year)] != nil {
		return
	}
	openSubCampaign(t, ctx, year)
}

// closeSubCampaign advances the stub clock past the deadline and closes the ΕΑΕ
// window for a year, so ValidateCompleteness/RecordXValidation writes (which now
// require a CLOSED campaign) are permitted. ctx must sign as OpekepeMSP.
func closeSubCampaign(t *testing.T, ctx *contractapi.TransactionContext, year int) {
	t.Helper()
	ctx.GetStub().(*mocks.Stub).SetTimestamp(time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC))
	if err := (&subcontracts.SubsidyCampaignContract{}).CloseSubsidyCampaign(ctx, year); err != nil {
		t.Fatalf("closeSubCampaign: %v", err)
	}
}

// toJSON marshals any fixture to a JSON string, failing the test on error.
func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	return string(b)
}

// ctxStub builds a TransactionContext backed by a fresh mock stub for the given
// caller MSP, returning both so a test can assert directly on ledger state.
func ctxStub(mspID string) (*contractapi.TransactionContext, *mocks.Stub) {
	stub := mocks.NewStub()
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	ctx.SetClientIdentity(mocks.NewClientIdentity(mspID))
	return ctx, stub
}

// ctxStubAttr is ctxStub with one certified client-identity attribute set (e.g.
// the "afm" attribute a FarmersMSP self-custody caller carries).
func ctxStubAttr(mspID, attr, val string) (*contractapi.TransactionContext, *mocks.Stub) {
	stub := mocks.NewStub()
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	ctx.SetClientIdentity(mocks.NewClientIdentity(mspID).WithAttr(attr, val))
	return ctx, stub
}

// mustCtx returns just the context for callers that don't need the stub handle.
func mustCtx(mspID string) *contractapi.TransactionContext {
	ctx, _ := ctxStub(mspID)
	return ctx
}

// mustCtxFrom returns a context that shares base's ledger (same stub) but signs as
// a different MSP — used to assert that a second, differently-authorized caller is
// (or isn't) allowed to act on state a first caller created.
func mustCtxFrom(base *contractapi.TransactionContext, mspID string) *contractapi.TransactionContext {
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(base.GetStub())
	ctx.SetClientIdentity(mocks.NewClientIdentity(mspID))
	return ctx
}

// farmerCtx returns a self-custody FarmersMSP context sharing base's ledger, whose
// certificate carries the given ΑΦΜ as its certified "afm" attribute.
func farmerCtx(base *contractapi.TransactionContext, afm string) *contractapi.TransactionContext {
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(base.GetStub())
	ctx.SetClientIdentity(mocks.NewClientIdentity("FarmersMSP").WithAttr("afm", afm))
	return ctx
}
