// Shared test helpers for the centralized chaincode contract tests. All test
// files here are package chaincodes_test, so these helpers (and the ones in
// policy_contract_test.go) are visible across the whole suite.
package chaincodes_test

import (
	"encoding/json"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"opekepe-tests/unit/chaincodes/mocks"
)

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
