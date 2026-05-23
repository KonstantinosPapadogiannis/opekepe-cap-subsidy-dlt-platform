package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
	sharedmodels "OPEKEPE-HLF/chaincode/models"
)

// EntitlementRequestContract διαχειρίζεται την υποβολή αιτημάτων δικαιωμάτων.
// Endorsement: OpekepeMSP (ο αγρότης υποβάλλει μέσω OPEKEPE portal ή απευθείας
// με το δικό του cert που εκδόθηκε από OPEKEPE CA → MSPID = OpekepeMSP).
type EntitlementRequestContract struct {
	contractapi.Contract
}

// SubmitEntitlementRequest υποβάλλει αίτηση δικαιωμάτων ΚΑΠ.
// State: ENT_REQ::{farmerId}::{kapPeriod}
// Event: ENTITLEMENT_REQUEST_SUBMITTED
func (c *EntitlementRequestContract) SubmitEntitlementRequest(ctx contractapi.TransactionContextInterface, requestJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can submit entitlement requests, got %s", mspID)
	}

	var req localmodels.EntitlementRequest
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return fmt.Errorf("invalid request JSON: %w", err)
	}
	if req.FarmerID == "" || req.KAPPeriod == "" {
		return fmt.Errorf("farmerId and kapPeriod are required")
	}
	if len(req.DeclaredParcels) == 0 {
		return fmt.Errorf("at least one declared parcel is required")
	}

	// Επαλήθευσε ότι ο αγρότης υπάρχει και είναι active
	farmerBytes, err := ctx.GetStub().GetState(sharedmodels.PrefixFarmer + "::" + req.FarmerID)
	if err != nil {
		return fmt.Errorf("failed to read farmer: %w", err)
	}
	if farmerBytes == nil {
		return fmt.Errorf("farmer %s not found — must register first", req.FarmerID)
	}
	var farmer sharedmodels.Farmer
	if err := json.Unmarshal(farmerBytes, &farmer); err != nil {
		return fmt.Errorf("failed to unmarshal farmer: %w", err)
	}
	if !farmer.Active {
		return fmt.Errorf("farmer %s is not active", req.FarmerID)
	}

	// Αποτροπή duplicate request για την ίδια (farmer, kapPeriod) ζεύξη
	reqKey := localmodels.PrefixEntitlementRequest + "::" + req.FarmerID + "::" + req.KAPPeriod
	existing, err := ctx.GetStub().GetState(reqKey)
	if err != nil {
		return fmt.Errorf("failed to read state: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("entitlement request already exists for farmer %s, period %s", req.FarmerID, req.KAPPeriod)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	// Άθροισμα δηλωμένων εκταρίων από τα parcels
	var totalHa float64
	for _, p := range req.DeclaredParcels {
		totalHa += p.Hectares
	}

	requestID := req.FarmerID + "_" + req.KAPPeriod
	req.DocType = "entitlement_request"
	req.RequestID = requestID
	req.Category = farmer.Category // αντιγράφεται από τον εγγεγραμμένο αγρότη
	req.TotalDeclaredHa = totalHa
	req.Status = localmodels.RequestSubmitted
	req.SubmittedAt = now
	req.UpdatedAt = now

	bytes, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}
	if err := ctx.GetStub().PutState(reqKey, bytes); err != nil {
		return fmt.Errorf("failed to store request: %w", err)
	}

	// Composite index: (status, kapPeriod, requestId) για range queries ανά status
	idxKey, err := ctx.GetStub().CreateCompositeKey(localmodels.IndexRequestByStatus,
		[]string{string(req.Status), req.KAPPeriod, requestID})
	if err != nil {
		return fmt.Errorf("failed to create composite key: %w", err)
	}
	if err := ctx.GetStub().PutState(idxKey, []byte{0x00}); err != nil {
		return fmt.Errorf("failed to store index: %w", err)
	}

	payload, _ := json.Marshal(localmodels.EntitlementRequestSubmittedPayload{
		RequestID:       requestID,
		FarmerID:        req.FarmerID,
		KAPPeriod:       req.KAPPeriod,
		FarmerCategory:  string(farmer.Category),
		TotalDeclaredHa: totalHa,
		SubmittedAt:     now,
	})
	return ctx.GetStub().SetEvent(localmodels.EventEntitlementRequestSubmitted, payload)
}
