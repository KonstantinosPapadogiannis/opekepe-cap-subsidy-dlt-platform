package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// EntitlementVerificationContract διαχειρίζεται τις επαληθεύσεις αγρότη και γης.
// Τρεις ξεχωριστές λειτουργίες με διαφορετικούς endorsers.
type EntitlementVerificationContract struct {
	contractapi.Contract
}

// RecordFarmerVerification η ΑΑΔΕ καταγράφει αποτέλεσμα φορολογικής επαλήθευσης.
// Endorsement: AAADEMSP μόνο.
// Public state: ENT_VERIFY::{requestId}::FARMER
// PDC (transient key "tax_private"): entitlement-opekepe-aade-collection
// Event: FARMER_VERIFIED
func (c *EntitlementVerificationContract) RecordFarmerVerification(ctx contractapi.TransactionContextInterface, verificationJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "AAADEMSP" {
		return fmt.Errorf("only AAADEMSP can record farmer verification, got %s", mspID)
	}

	var verif localmodels.FarmerVerification
	if err := json.Unmarshal([]byte(verificationJSON), &verif); err != nil {
		return fmt.Errorf("invalid verification JSON: %w", err)
	}
	if verif.RequestID == "" || verif.FarmerID == "" {
		return fmt.Errorf("requestId and farmerId are required")
	}
	if verif.Status != localmodels.VerificationApproved && verif.Status != localmodels.VerificationRejected {
		return fmt.Errorf("status must be APPROVED or REJECTED, got %q", verif.Status)
	}

	farmerId, kapPeriod, err := parseRequestID(verif.RequestID)
	if err != nil {
		return err
	}
	req, _, err := getEntitlementRequest(ctx, farmerId, kapPeriod)
	if err != nil {
		return err
	}
	if req.Status == localmodels.RequestRejected || req.Status == localmodels.RequestCompleted {
		return fmt.Errorf("request %s is in terminal status %s", verif.RequestID, req.Status)
	}
	// Οι επαληθεύσεις τρέχουν ΜΟΝΟ αφού κλείσει η προθεσμία της περιόδου.
	if err := requireClosedCampaign(ctx, kapPeriod); err != nil {
		return err
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	verif.DocType = "farmer_verification"
	verif.VerifiedBy = mspID
	verif.VerifiedAt = now

	verifKey := localmodels.PrefixVerification + "::" + verif.RequestID + "::" + localmodels.VerifSuffixFarmer
	verifBytes, err := json.Marshal(verif)
	if err != nil {
		return fmt.Errorf("failed to marshal verification: %w", err)
	}
	if err := ctx.GetStub().PutState(verifKey, verifBytes); err != nil {
		return fmt.Errorf("failed to store verification: %w", err)
	}

	// PDC: ευαίσθητα φορολογικά στοιχεία (ΑΦΜ, ΑΜΚΑ, εισόδημα) — μόνο OPEKEPE + AADE
	transient, _ := ctx.GetStub().GetTransient()
	if taxPrivate, ok := transient["tax_private"]; ok && len(taxPrivate) > 0 {
		pdcKey := "ENT_PRIVATE::" + verif.RequestID + "::TAX"
		if err := ctx.GetStub().PutPrivateData(localmodels.CollectionAADE, pdcKey, taxPrivate); err != nil {
			return fmt.Errorf("failed to store private tax data: %w", err)
		}
	}

	// NOTE: Το ENT_REQ status transition ΔΕΝ γίνεται εδώ. Οι επαληθεύσεις FARMER
	// (ΑΑΔΕ) και LAND (Περιφέρεια→ΟΠΕΚΕΠΕ) τρέχουν ΠΑΡΑΛΛΗΛΑ· αν και οι δύο έκαναν
	// read-modify-write στο ίδιο ENT_REQ key, η δεύτερη που commit-άρει ακυρωνόταν
	// με MVCC_READ_CONFLICT και έχανε ΟΛΟ το write-set της (μαζί με το verification
	// record). Η οριστικοποίηση (VERIFIED/REJECTED/ALLOCATED) γίνεται πλέον από ΕΝΑΝ
	// serial writer: το ApproveNationalAllocation (Υπουργείο), που διαβάζει και τα
	// δύο verification keys. Εδώ γράφουμε ΜΟΝΟ το δικό μας FARMER key.

	payload, _ := json.Marshal(localmodels.FarmerVerifiedPayload{
		RequestID:         verif.RequestID,
		FarmerID:          verif.FarmerID,
		Status:            string(verif.Status),
		ConfirmedCategory: string(verif.ConfirmedCategory),
		RejectionCode:     verif.RejectionCode,
	})
	return ctx.GetStub().SetEvent(localmodels.EventFarmerVerified, payload)
}

// RecordRegionalLandData η Περιφέρεια καταγράφει ενδιάμεσα δεδομένα γης (Regional Land DB).
// Endorsement: RegionalMSP μόνο.
// Public state: ENT_VERIFY::{requestId}::LAND_REGIONAL (ενδιάμεσο — OPEKEPE το διαβάζει για LPIS)
// PDC (transient key "land_private"): entitlement-opekepe-regional-collection
// Event: REGIONAL_LAND_RECORDED
func (c *EntitlementVerificationContract) RecordRegionalLandData(ctx contractapi.TransactionContextInterface, landDataJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "RegionalMSP" {
		return fmt.Errorf("only RegionalMSP can record land data, got %s", mspID)
	}

	var input struct {
		RequestID   string  `json:"requestId"`
		FarmerID    string  `json:"farmerId"`
		EligibleHa  float64 `json:"eligibleHa"`
		ParcelCount int     `json:"parcelCount"`
	}
	if err := json.Unmarshal([]byte(landDataJSON), &input); err != nil {
		return fmt.Errorf("invalid land data JSON: %w", err)
	}
	if input.RequestID == "" {
		return fmt.Errorf("requestId is required")
	}

	farmerId, kapPeriod, err := parseRequestID(input.RequestID)
	if err != nil {
		return err
	}
	req, _, err := getEntitlementRequest(ctx, farmerId, kapPeriod)
	if err != nil {
		return err
	}
	if req.Status == localmodels.RequestRejected || req.Status == localmodels.RequestCompleted {
		return fmt.Errorf("request %s is in terminal status", input.RequestID)
	}
	// Οι επαληθεύσεις τρέχουν ΜΟΝΟ αφού κλείσει η προθεσμία της περιόδου.
	if err := requireClosedCampaign(ctx, kapPeriod); err != nil {
		return err
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	// Ενδιάμεση εγγραφή — OPEKEPE θα κάνει cross-check με ΛΠΙΣ και θα γράψει το τελικό LAND
	intermediate := map[string]interface{}{
		"docType":     "land_regional_data",
		"requestId":   input.RequestID,
		"farmerId":    input.FarmerID,
		"eligibleHa":  input.EligibleHa,
		"parcelCount": input.ParcelCount,
		"recordedBy":  mspID,
		"recordedAt":  now,
	}
	intermediateBytes, _ := json.Marshal(intermediate)
	regionalKey := localmodels.PrefixVerification + "::" + input.RequestID + "::" + localmodels.VerifSuffixLandRegional
	if err := ctx.GetStub().PutState(regionalKey, intermediateBytes); err != nil {
		return fmt.Errorf("failed to store regional land data: %w", err)
	}

	// PDC: GeoJSON coordinates, overlap data — μόνο OPEKEPE + Regional
	transient, _ := ctx.GetStub().GetTransient()
	if landPrivate, ok := transient["land_private"]; ok && len(landPrivate) > 0 {
		pdcKey := "ENT_PRIVATE::" + input.RequestID + "::LAND"
		if err := ctx.GetStub().PutPrivateData(localmodels.CollectionRegional, pdcKey, landPrivate); err != nil {
			return fmt.Errorf("failed to store private land data: %w", err)
		}
	}

	// NOTE: κανένα ENT_REQ status write εδώ — βλ. σχόλιο στο RecordFarmerVerification
	// (αποφυγή MVCC_READ_CONFLICT από παράλληλους writers στο ίδιο request key).

	payload, _ := json.Marshal(map[string]interface{}{
		"requestId":  input.RequestID,
		"farmerId":   input.FarmerID,
		"eligibleHa": input.EligibleHa,
	})
	return ctx.GetStub().SetEvent("REGIONAL_LAND_RECORDED", payload)
}

// RecordLPISConfirmation ο ΟΠΕΚΕΠΕ καταγράφει αποτέλεσμα cross-check με ΛΠΙΣ.
// Καλείται αφού η Περιφέρεια έχει ήδη γράψει LAND_REGIONAL.
// Endorsement: OpekepeMSP μόνο.
// Public state: ENT_VERIFY::{requestId}::LAND (τελικό)
// Event: LAND_VERIFIED
func (c *EntitlementVerificationContract) RecordLPISConfirmation(ctx contractapi.TransactionContextInterface, lpisJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can record LPIS confirmation, got %s", mspID)
	}

	var input struct {
		RequestID     string                         `json:"requestId"`
		FarmerID      string                         `json:"farmerId"`
		Status        localmodels.VerificationStatus `json:"status"`
		EligibleHa    float64                        `json:"eligibleHa"`
		ParcelCount   int                            `json:"parcelCount"`
		RejectionCode string                         `json:"rejectionCode"`
	}
	if err := json.Unmarshal([]byte(lpisJSON), &input); err != nil {
		return fmt.Errorf("invalid LPIS JSON: %w", err)
	}
	if input.RequestID == "" {
		return fmt.Errorf("requestId is required")
	}
	if input.Status != localmodels.VerificationApproved && input.Status != localmodels.VerificationRejected {
		return fmt.Errorf("status must be APPROVED or REJECTED")
	}

	// Βεβαιώσου ότι η Περιφέρεια έχει ήδη καταγράψει τα δεδομένα γης
	regionalKey := localmodels.PrefixVerification + "::" + input.RequestID + "::" + localmodels.VerifSuffixLandRegional
	regionalBytes, err := ctx.GetStub().GetState(regionalKey)
	if err != nil {
		return fmt.Errorf("failed to read regional land data: %w", err)
	}
	if regionalBytes == nil {
		return fmt.Errorf("regional land data not found for %s — RecordRegionalLandData must be called first", input.RequestID)
	}

	farmerId, kapPeriod, err := parseRequestID(input.RequestID)
	if err != nil {
		return err
	}
	req, _, err := getEntitlementRequest(ctx, farmerId, kapPeriod)
	if err != nil {
		return err
	}
	if req.Status == localmodels.RequestRejected || req.Status == localmodels.RequestCompleted {
		return fmt.Errorf("request %s is in terminal status", input.RequestID)
	}
	// Οι επαληθεύσεις τρέχουν ΜΟΝΟ αφού κλείσει η προθεσμία της περιόδου.
	if err := requireClosedCampaign(ctx, kapPeriod); err != nil {
		return err
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	// Τελική LandVerification — authoritative
	landVerif := localmodels.LandVerification{
		DocType:       "land_verification",
		RequestID:     input.RequestID,
		FarmerID:      input.FarmerID,
		Status:        input.Status,
		EligibleHa:    input.EligibleHa,
		ParcelCount:   input.ParcelCount,
		VerifiedBy:    mspID,
		VerifiedAt:    now,
		RejectionCode: input.RejectionCode,
	}
	landVerifBytes, err := json.Marshal(landVerif)
	if err != nil {
		return fmt.Errorf("failed to marshal land verification: %w", err)
	}
	landVerifKey := localmodels.PrefixVerification + "::" + input.RequestID + "::" + localmodels.VerifSuffixLand
	if err := ctx.GetStub().PutState(landVerifKey, landVerifBytes); err != nil {
		return fmt.Errorf("failed to store land verification: %w", err)
	}

	// NOTE: κανένα ENT_REQ status write / finalize εδώ — η οριστικοποίηση γίνεται
	// από τον serial writer ApproveNationalAllocation (βλ. RecordFarmerVerification).

	payload, _ := json.Marshal(localmodels.LandVerifiedPayload{
		RequestID:     input.RequestID,
		FarmerID:      input.FarmerID,
		Status:        string(input.Status),
		EligibleHa:    input.EligibleHa,
		RejectionCode: input.RejectionCode,
	})
	return ctx.GetStub().SetEvent(localmodels.EventLandVerified, payload)
}
