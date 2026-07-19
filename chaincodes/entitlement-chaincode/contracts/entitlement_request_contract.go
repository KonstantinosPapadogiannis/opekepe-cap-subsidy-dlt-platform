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
// Endorsement: OpekepeMSP (staff/seed) ή FarmersMSP (self-custody Γ2/A3.2 — ο
// αγρότης υπογράφει ΟΙΔΙΟΣ την αίτηση δικαιωμάτων με το wallet του, όπως ακριβώς
// και την ΕΑΕ). Η endorsement policy δεν αλλάζει: ο peer0.opekepe endorse-άρει.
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
	// Two submitters allowed (mirror ΕΑΕ RegisterApplication):
	//   • OpekepeMSP — staff/seeding path (ο ΟΠΕΚΕΠΕ υποβάλλει εκ μέρους αγρότη).
	//   • FarmersMSP — self-custody: ο αγρότης υπογράφει ΟΙΔΙΟΣ το tx.
	if mspID != "OpekepeMSP" && mspID != "FarmersMSP" {
		return fmt.Errorf("only OpekepeMSP or FarmersMSP can submit entitlement requests, got %s", mspID)
	}

	var req localmodels.EntitlementRequest
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return fmt.Errorf("invalid request JSON: %w", err)
	}
	if req.FarmerID == "" || req.KAPPeriod == "" {
		return fmt.Errorf("farmerId and kapPeriod are required")
	}

	// Self-custody binding: όταν υποβάλλει ΟΙΔΙΟΣ ο αγρότης (FarmersMSP), το X.509
	// cert του φέρει το ΑΦΜ ως attribute (`afm`, embedded :ecert κατά το enroll) και
	// πρέπει να ταιριάζει με req.FarmerID — ώστε αγρότης να ΜΗΝ μπορεί ποτέ να
	// υποβάλει αίτηση δικαιωμάτων για ΑΦΜ τρίτου. Επιβάλλεται on-chain.
	if mspID == "FarmersMSP" {
		afm, found, aerr := ctx.GetClientIdentity().GetAttributeValue("afm")
		if aerr != nil {
			return fmt.Errorf("failed to read 'afm' identity attribute: %w", aerr)
		}
		if !found || afm == "" {
			return fmt.Errorf("farmer identity is missing the required 'afm' attribute")
		}
		if req.FarmerID != afm {
			return fmt.Errorf("identity/request mismatch: cert afm=%s cannot submit for farmerId=%s", afm, req.FarmerID)
		}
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

	// Window gate: υποβολή μόνο όσο το παράθυρο της περιόδου είναι ανοιχτό και δεν
	// έχει παρέλθει η προθεσμία (on-chain time-authority).
	if err := requireOpenCampaign(ctx, req.KAPPeriod, now); err != nil {
		return err
	}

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

// UpdateEntitlementRequest επιτρέπει στον αγρότη να επεξεργαστεί τα δηλωμένα αγροτεμάχια
// μιας ήδη υποβεβλημένης αίτησης ΟΣΟ το παράθυρο της περιόδου είναι ανοιχτό (πριν το
// deadline). Αντικαθιστά ολόκληρη τη λίστα DeclaredParcels (replace-all — το portal κρατά
// το πλήρες array) και ξαναϋπολογίζει το TotalDeclaredHa. Δεν αλλάζει status/index.
// Endorsement: OpekepeMSP ή FarmersMSP (self-custody, ίδιο afm-binding με το Submit).
// Event: ENTITLEMENT_REQUEST_UPDATED.
func (c *EntitlementRequestContract) UpdateEntitlementRequest(ctx contractapi.TransactionContextInterface, requestJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" && mspID != "FarmersMSP" {
		return fmt.Errorf("only OpekepeMSP or FarmersMSP can update entitlement requests, got %s", mspID)
	}

	var in localmodels.EntitlementRequest
	if err := json.Unmarshal([]byte(requestJSON), &in); err != nil {
		return fmt.Errorf("invalid request JSON: %w", err)
	}
	if in.FarmerID == "" || in.KAPPeriod == "" {
		return fmt.Errorf("farmerId and kapPeriod are required")
	}
	if len(in.DeclaredParcels) == 0 {
		return fmt.Errorf("at least one declared parcel is required")
	}

	// Self-custody binding — ο αγρότης επεξεργάζεται μόνο τη ΔΙΚΗ του αίτηση.
	if mspID == "FarmersMSP" {
		afm, found, aerr := ctx.GetClientIdentity().GetAttributeValue("afm")
		if aerr != nil {
			return fmt.Errorf("failed to read 'afm' identity attribute: %w", aerr)
		}
		if !found || afm == "" {
			return fmt.Errorf("farmer identity is missing the required 'afm' attribute")
		}
		if in.FarmerID != afm {
			return fmt.Errorf("identity/request mismatch: cert afm=%s cannot edit request for farmerId=%s", afm, in.FarmerID)
		}
	}

	req, reqKey, err := getEntitlementRequest(ctx, in.FarmerID, in.KAPPeriod)
	if err != nil {
		return err
	}
	// Επεξεργασία επιτρέπεται μόνο σε μη-οριστικές, μη-υπό-επαλήθευση αιτήσεις.
	if req.Status != localmodels.RequestSubmitted {
		return fmt.Errorf("request %s is %s and can no longer be edited", req.RequestID, req.Status)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	// Window gate: επεξεργασία μόνο όσο το παράθυρο είναι ανοιχτό (πριν το deadline).
	if err := requireOpenCampaign(ctx, req.KAPPeriod, now); err != nil {
		return err
	}

	var totalHa float64
	for _, p := range in.DeclaredParcels {
		totalHa += p.Hectares
	}

	req.DeclaredParcels = in.DeclaredParcels
	req.TotalDeclaredHa = totalHa
	req.UpdatedAt = now
	if err := saveRequest(ctx, req, reqKey); err != nil {
		return err
	}

	payload, _ := json.Marshal(localmodels.EntitlementRequestSubmittedPayload{
		RequestID:       req.RequestID,
		FarmerID:        req.FarmerID,
		KAPPeriod:       req.KAPPeriod,
		FarmerCategory:  string(req.Category),
		TotalDeclaredHa: totalHa,
		SubmittedAt:     now,
	})
	return ctx.GetStub().SetEvent(localmodels.EventEntitlementRequestUpdated, payload)
}
