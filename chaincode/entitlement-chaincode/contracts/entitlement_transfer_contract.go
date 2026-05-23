package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
	sharedmodels "OPEKEPE-HLF/chaincode/models"
)

// EntitlementTransferContract διαχειρίζεται τη μεταβίβαση δικαιωμάτων μεταξύ αγροτών.
// Endorsement policy: AND(OpekepeMSP, MinistryMSP).
type EntitlementTransferContract struct {
	contractapi.Contract
}

// TransferEntitlement μεταβιβάζει ένα δικαίωμα από τον τρέχοντα κάτοχο σε νέο αγρότη.
// entitlementID format: "{farmerId}::{kapPeriod}::{index:04d}"
// State: ENT::{entitlementID} (ενημέρωση CurrentOwner + TransferHistory)
//        ENT_SUMMARY::{fromFarmer}::{kapPeriod} (decrement)
//        ENT_SUMMARY::{toFarmer}::{kapPeriod}   (increment)
// Event: ENTITLEMENT_TRANSFERRED
func (c *EntitlementTransferContract) TransferEntitlement(ctx contractapi.TransactionContextInterface, entitlementID string, toFarmerID string) error {
	if entitlementID == "" || toFarmerID == "" {
		return fmt.Errorf("entitlementID and toFarmerID are required")
	}

	// Διάβασε το δικαίωμα
	entKey := localmodels.PrefixEntitlement + "::" + entitlementID
	entBytes, err := ctx.GetStub().GetState(entKey)
	if err != nil {
		return fmt.Errorf("failed to read entitlement: %w", err)
	}
	if entBytes == nil {
		return fmt.Errorf("entitlement %s not found", entitlementID)
	}
	var ent localmodels.Entitlement
	if err := json.Unmarshal(entBytes, &ent); err != nil {
		return fmt.Errorf("failed to unmarshal entitlement: %w", err)
	}
	if ent.Status != localmodels.EntitlementActive {
		return fmt.Errorf("entitlement %s is not active (status: %s)", entitlementID, ent.Status)
	}
	if ent.CurrentOwner == toFarmerID {
		return fmt.Errorf("entitlement %s already owned by farmer %s", entitlementID, toFarmerID)
	}

	// Επαλήθευσε ότι ο δέκτης υπάρχει και είναι active
	toFarmerBytes, err := ctx.GetStub().GetState(sharedmodels.PrefixFarmer + "::" + toFarmerID)
	if err != nil {
		return fmt.Errorf("failed to read destination farmer: %w", err)
	}
	if toFarmerBytes == nil {
		return fmt.Errorf("destination farmer %s not found", toFarmerID)
	}
	var toFarmer sharedmodels.Farmer
	if err := json.Unmarshal(toFarmerBytes, &toFarmer); err != nil {
		return fmt.Errorf("failed to unmarshal destination farmer: %w", err)
	}
	if !toFarmer.Active {
		return fmt.Errorf("destination farmer %s is not active", toFarmerID)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)
	fromFarmerID := ent.CurrentOwner

	// Ενημέρωση δικαιώματος
	ent.TransferHistory = append(ent.TransferHistory, localmodels.TransferRecord{
		FromFarmer:    fromFarmerID,
		ToFarmer:      toFarmerID,
		TransferredAt: now,
		TxID:          ctx.GetStub().GetTxID(),
	})
	ent.CurrentOwner = toFarmerID
	// Status παραμένει ACTIVE — το δικαίωμα μεταβιβάζεται, δεν χάνεται

	updatedEntBytes, err := json.Marshal(ent)
	if err != nil {
		return fmt.Errorf("failed to marshal updated entitlement: %w", err)
	}
	if err := ctx.GetStub().PutState(entKey, updatedEntBytes); err != nil {
		return fmt.Errorf("failed to store entitlement: %w", err)
	}

	// Ενημέρωση composite index entByOwner: αφαίρεση παλιού, προσθήκη νέου
	oldOwnerIdx, _ := ctx.GetStub().CreateCompositeKey(localmodels.IndexEntitlementByOwner,
		[]string{fromFarmerID, ent.KAPPeriod, entitlementID})
	ctx.GetStub().DelState(oldOwnerIdx) //nolint:errcheck

	newOwnerIdx, _ := ctx.GetStub().CreateCompositeKey(localmodels.IndexEntitlementByOwner,
		[]string{toFarmerID, ent.KAPPeriod, entitlementID})
	ctx.GetStub().PutState(newOwnerIdx, []byte{0x00}) //nolint:errcheck

	// Ενημέρωση summary αγροτών
	if err := updateEntitlementSummaryOut(ctx, fromFarmerID, ent.KAPPeriod, ent.Value, now); err != nil {
		return fmt.Errorf("failed to update from-farmer summary: %w", err)
	}
	if err := updateEntitlementSummaryIn(ctx, toFarmerID, ent.KAPPeriod, ent.Value, now); err != nil {
		return fmt.Errorf("failed to update to-farmer summary: %w", err)
	}

	payload, _ := json.Marshal(localmodels.EntitlementTransferredPayload{
		EntitlementID: entitlementID,
		FromFarmer:    fromFarmerID,
		ToFarmer:      toFarmerID,
	})
	return ctx.GetStub().SetEvent(localmodels.EventEntitlementTransferred, payload)
}
