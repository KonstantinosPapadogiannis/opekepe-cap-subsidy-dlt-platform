// Adversarial + happy-path coverage for entitlement-chaincode
// EntitlementRequestContract.SubmitEntitlementRequest. Focus: the self-custody
// afm-binding (a farmer must never submit for someone else's ΑΦΜ), MSP gating,
// dedup, and the farmer-must-exist-and-be-active precondition.
package chaincodes_test

import (
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

func baseRequest(afm string) localmodels.EntitlementRequest {
	return localmodels.EntitlementRequest{
		FarmerID:  afm,
		KAPPeriod: "2023-2027",
		DeclaredParcels: []localmodels.DeclaredParcel{
			{ParcelID: "GR-1", Hectares: 4.2, LandUseCode: "ARABLE"},
			{ParcelID: "GR-2", Hectares: 1.8, LandUseCode: "PASTURE"},
		},
	}
}

// seedFarmer registers an active farmer directly in state so a request has a valid,
// active farmer to reference.
func seedFarmer(t *testing.T, ctx *contractapi.TransactionContext, afm string) {
	t.Helper()
	fc := &contracts.FarmerContract{}
	if err := fc.RegisterFarmer(mustCtxFrom(ctx, "OpekepeMSP"), toJSON(t, baseFarmer(afm))); err != nil {
		t.Fatalf("seedFarmer(%s): %v", afm, err)
	}
}

func TestSubmitEntitlementRequest_OpekepeValid(t *testing.T) {
	c := &contracts.EntitlementRequestContract{}
	ctx, stub := ctxStub("OpekepeMSP")
	seedFarmer(t, ctx, "800000001")
	openEntCampaign(t, ctx)

	if err := c.SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001"))); err != nil {
		t.Fatalf("SubmitEntitlementRequest() unexpected error: %v", err)
	}
	if stub.State[localmodels.PrefixEntitlementRequest+"::800000001::2023-2027"] == nil {
		t.Error("request record not stored")
	}
	if stub.Events[localmodels.EventEntitlementRequestSubmitted] == nil {
		t.Error("ENTITLEMENT_REQUEST_SUBMITTED event not emitted")
	}
}

func TestSubmitEntitlementRequest_FarmersSelfCustodyValid(t *testing.T) {
	// Self-custody happy path: FarmersMSP caller whose cert afm attribute matches the
	// request farmerId is allowed to submit for itself.
	seedCtx, _ := ctxStub("OpekepeMSP")
	seedFarmer(t, seedCtx, "800000001")
	openEntCampaign(t, seedCtx)

	c := &contracts.EntitlementRequestContract{}
	if err := c.SubmitEntitlementRequest(farmerCtx(seedCtx, "800000001"), toJSON(t, baseRequest("800000001"))); err != nil {
		t.Fatalf("self-custody SubmitEntitlementRequest() error: %v", err)
	}
}

func TestSubmitEntitlementRequest_SelfCustodyForeignAFMRejected(t *testing.T) {
	// IMPERSONATION (the critical one): a FarmersMSP caller whose cert afm=800000001
	// must NOT be able to submit a request for a different ΑΦΜ (800000999).
	seedCtx, _ := ctxStub("OpekepeMSP")
	seedFarmer(t, seedCtx, "800000999")

	c := &contracts.EntitlementRequestContract{}
	// cert says 800000001, but the request is for 800000999
	err := c.SubmitEntitlementRequest(farmerCtx(seedCtx, "800000001"), toJSON(t, baseRequest("800000999")))
	if err == nil || !strings.Contains(err.Error(), "identity/request mismatch") {
		t.Fatalf("foreign-afm submit error = %v, want substring %q", err, "identity/request mismatch")
	}
}

func TestSubmitEntitlementRequest_WrongMSPRejected(t *testing.T) {
	// IMPERSONATION: neither AADEMSP nor RegionalMSP may submit entitlement requests.
	for _, msp := range []string{"AADEMSP", "RegionalMSP", "MinistryMSP"} {
		t.Run(msp, func(t *testing.T) {
			c := &contracts.EntitlementRequestContract{}
			ctx, _ := ctxStub(msp)
			err := c.SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001")))
			if err == nil || !strings.Contains(err.Error(), "only OpekepeMSP or FarmersMSP") {
				t.Fatalf("%s submit error = %v, want substring %q", msp, err, "only OpekepeMSP or FarmersMSP")
			}
		})
	}
}

func TestSubmitEntitlementRequest_DuplicateRejected(t *testing.T) {
	// REPLAY: a second request for the same (farmer, period) must be rejected — a
	// farmer can't claim entitlements for the same KAP period twice.
	c := &contracts.EntitlementRequestContract{}
	ctx, _ := ctxStub("OpekepeMSP")
	seedFarmer(t, ctx, "800000001")
	openEntCampaign(t, ctx)
	if err := c.SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001"))); err != nil {
		t.Fatalf("first submit: %v", err)
	}
	err := c.SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001")))
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate submit error = %v, want substring %q", err, "already exists")
	}
}

func TestSubmitEntitlementRequest_PreconditionsRejected(t *testing.T) {
	c := &contracts.EntitlementRequestContract{}

	// TAMPERING: missing required fields / no parcels, checked before any state read.
	t.Run("missing ids", func(t *testing.T) {
		ctx, _ := ctxStub("OpekepeMSP")
		r := baseRequest("800000001")
		r.KAPPeriod = ""
		err := c.SubmitEntitlementRequest(ctx, toJSON(t, r))
		if err == nil || !strings.Contains(err.Error(), "farmerId and kapPeriod are required") {
			t.Fatalf("error = %v, want substring %q", err, "farmerId and kapPeriod are required")
		}
	})
	t.Run("no parcels", func(t *testing.T) {
		ctx, _ := ctxStub("OpekepeMSP")
		r := baseRequest("800000001")
		r.DeclaredParcels = nil
		err := c.SubmitEntitlementRequest(ctx, toJSON(t, r))
		if err == nil || !strings.Contains(err.Error(), "at least one declared parcel") {
			t.Fatalf("error = %v, want substring %q", err, "at least one declared parcel")
		}
	})

	// Farmer must exist and be active.
	t.Run("farmer not registered", func(t *testing.T) {
		ctx, _ := ctxStub("OpekepeMSP")
		err := c.SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001")))
		if err == nil || !strings.Contains(err.Error(), "must register first") {
			t.Fatalf("error = %v, want substring %q", err, "must register first")
		}
	})
	t.Run("farmer inactive", func(t *testing.T) {
		ctx, _ := ctxStub("OpekepeMSP")
		seedFarmer(t, ctx, "800000001")
		if err := (&contracts.FarmerContract{}).DeactivateFarmer(mustCtxFrom(ctx, "OpekepeMSP"), "800000001"); err != nil {
			t.Fatalf("deactivate: %v", err)
		}
		err := c.SubmitEntitlementRequest(ctx, toJSON(t, baseRequest("800000001")))
		if err == nil || !strings.Contains(err.Error(), "not active") {
			t.Fatalf("error = %v, want substring %q", err, "not active")
		}
	})
}
