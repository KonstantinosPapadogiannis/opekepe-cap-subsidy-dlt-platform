package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// EntitlementQueryContract read-only queries — δεν γράφει στο state.
// Δεν απαιτεί endorsement (evaluate, όχι submit).
type EntitlementQueryContract struct {
	contractapi.Contract
}

// QueryEntitlementRequests επιστρέφει entitlement requests μέσω CouchDB rich query.
// Χωρίς status → όλες οι αιτήσεις· με status → φιλτραρισμένες. Επιστρέφει JSON array
// από τα request documents (unwrapped από το {key,value} του rich query, ώστε το
// portal να λαμβάνει καθαρά EntitlementRequest objects). Query-only, καμία εγγραφή.
func (c *EntitlementQueryContract) QueryEntitlementRequests(ctx contractapi.TransactionContextInterface, status string) (string, error) {
	query := `{"selector":{"docType":"entitlement_request"}}`
	if status != "" {
		query = fmt.Sprintf(`{"selector":{"docType":"entitlement_request","status":"%s"}}`, status)
	}
	iter, err := ctx.GetStub().GetQueryResult(query)
	if err != nil {
		return "", fmt.Errorf("failed to query entitlement requests: %w", err)
	}
	defer iter.Close()

	results := make([]json.RawMessage, 0)
	for iter.HasNext() {
		kv, err := iter.Next()
		if err != nil {
			return "", fmt.Errorf("iterator error: %w", err)
		}
		results = append(results, json.RawMessage(kv.Value))
	}
	out, err := json.Marshal(results)
	if err != nil {
		return "", fmt.Errorf("failed to marshal requests: %w", err)
	}
	return string(out), nil
}

// GetFarmerEntitlements επιστρέφει τη σύνοψη δικαιωμάτων αγρότη για μια ΚΑΠ περίοδο.
// Χρησιμοποιείται και ως cross-chaincode call από το subsidy-chaincode (AssessEligibility).
// Reads: ENT_SUMMARY::{farmerId}::{kapPeriod}
func (c *EntitlementQueryContract) GetFarmerEntitlements(ctx contractapi.TransactionContextInterface, farmerID string, kapPeriod string) (*localmodels.EntitlementSummary, error) {
	if farmerID == "" || kapPeriod == "" {
		return nil, fmt.Errorf("farmerID and kapPeriod are required")
	}
	summaryKey := localmodels.PrefixEntitlementSummary + "::" + farmerID + "::" + kapPeriod
	bytes, err := ctx.GetStub().GetState(summaryKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read entitlement summary: %w", err)
	}
	if bytes == nil {
		return nil, fmt.Errorf("no entitlements found for farmer %s, period %s", farmerID, kapPeriod)
	}
	var summary localmodels.EntitlementSummary
	if err := json.Unmarshal(bytes, &summary); err != nil {
		return nil, fmt.Errorf("failed to unmarshal summary: %w", err)
	}
	return &summary, nil
}

// GetEntitlementRequest επιστρέφει την αίτηση δικαιωμάτων ενός αγρότη για μια ΚΑΠ
// περίοδο ως JSON string (query-only). Το portal το χρησιμοποιεί για prefill/επεξεργασία
// όσο το παράθυρο είναι ανοιχτό· το regional backend για να περιορίσει την επαλήθευση
// στα δηλωμένα parcels. Επιστρέφουμε string (όχι *struct) ώστε τα optional/omitempty
// πεδία (π.χ. Documents.degreeIpfs, null slices) να ΜΗΝ σπάνε το contractapi return-schema.
// Reads: ENT_REQ::{farmerId}::{kapPeriod}.
func (c *EntitlementQueryContract) GetEntitlementRequest(ctx contractapi.TransactionContextInterface, farmerID string, kapPeriod string) (string, error) {
	if farmerID == "" || kapPeriod == "" {
		return "", fmt.Errorf("farmerID and kapPeriod are required")
	}
	req, _, err := getEntitlementRequest(ctx, farmerID, kapPeriod)
	if err != nil {
		return "", err
	}
	// Enrich (read-only): αν το αίτημα απορρίφθηκε αλλά ο λόγος δεν είναι αποθηκευμένος
	// (π.χ. αιτήματα από πριν προστεθεί το πεδίο), άντλησέ τον από την απορριφθείσα
	// επαλήθευση — δεν γράφεται στο ledger, μόνο εμπλουτίζει την απάντηση.
	if req.Status == localmodels.RequestRejected && req.RejectionCode == "" {
		fv, _ := getFarmerVerification(ctx, req.RequestID)
		lv, _ := getFinalLandVerification(ctx, req.RequestID)
		req.RejectionCode, req.RejectionReason = rejectionDetail(fv, lv)
	}
	// Enrich (read-only) με το αποτέλεσμα κατανομής (ποινή / αποκλεισμός λόγω
	// υπερ-δήλωσης) ώστε ο αγρότης να δει ΓΙΑΤΙ πήρε λιγότερα / καθόλου δικαιώματα.
	if allocBytes, _ := ctx.GetStub().GetState(localmodels.PrefixAllocation + "::" + req.RequestID); allocBytes != nil {
		var alloc localmodels.NationalAllocation
		if json.Unmarshal(allocBytes, &alloc) == nil {
			req.AllocatedCount = alloc.AllocatedCount
			req.OfficialHa = alloc.OfficialHa
			req.HectareDiffPct = alloc.HectareDiffPct
			req.PenaltyFraction = alloc.PenaltyFraction
			req.Excluded = alloc.Excluded
			req.ExclusionCode = alloc.ExclusionCode
			req.CappedByMaxHectares = alloc.CappedByMaxHectares
			// ΛΠ-04 — ο λόγος ταξιδεύει μαζί με το αίτημα, ώστε η πύλη να μπορεί να
			// εξηγήσει γιατί λείπει η προσαύξηση χωρίς δεύτερη κλήση.
			req.YoungFarmerAgeExceeded = alloc.YoungFarmerAgeExceeded
		}
	}
	b, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}
	return string(b), nil
}

// GetFarmerParcels επιστρέφει τα επαληθευμένα αγροτεμάχια ενός αγρότη για μια ΚΑΠ
// περίοδο — parcelId, εκτάρια, κατηγορία γης, δήμος και GeoJSON συντεταγμένες κάθε
// τεμαχίου. Πηγή: το PDC entitlement-opekepe-regional-collection (ENT_PRIVATE::{reqId}::LAND),
// που έγραψε η Περιφέρεια κατά την επαλήθευση. Ο ΟΠΕΚΕΠΕ είναι member της collection,
// οπότε το query το διαβάζει· επιστρέφει [] όταν δεν υπάρχει (ακόμη) επαλήθευση γης.
// Reads: PDC ENT_PRIVATE::{farmerId}_{kapPeriod}::LAND. Δεν γράφει στο state.
func (c *EntitlementQueryContract) GetFarmerParcels(ctx contractapi.TransactionContextInterface, farmerID string, kapPeriod string) ([]localmodels.VerifiedParcel, error) {
	if farmerID == "" || kapPeriod == "" {
		return nil, fmt.Errorf("farmerID and kapPeriod are required")
	}
	requestID := farmerID + "_" + kapPeriod
	pdcKey := "ENT_PRIVATE::" + requestID + "::LAND"
	bytes, err := ctx.GetStub().GetPrivateData(localmodels.CollectionRegional, pdcKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read private land data: %w", err)
	}
	if len(bytes) == 0 {
		return []localmodels.VerifiedParcel{}, nil
	}
	var priv localmodels.LandVerificationPrivate
	if err := json.Unmarshal(bytes, &priv); err != nil {
		return nil, fmt.Errorf("failed to unmarshal private land data: %w", err)
	}
	if priv.ValidatedParcels == nil {
		return []localmodels.VerifiedParcel{}, nil
	}
	return priv.ValidatedParcels, nil
}

// GetEntitlementHistory επιστρέφει το ιστορικό αλλαγών ενός δικαιώματος (blockchain history).
// Reads: GetHistoryForKey(ENT::{entitlementID})
// Επιστρέφει JSON array με TxID, timestamp, isDelete, value.
func (c *EntitlementQueryContract) GetEntitlementHistory(ctx contractapi.TransactionContextInterface, entitlementID string) (string, error) {
	if entitlementID == "" {
		return "", fmt.Errorf("entitlementID is required")
	}

	entKey := localmodels.PrefixEntitlement + "::" + entitlementID
	iterator, err := ctx.GetStub().GetHistoryForKey(entKey)
	if err != nil {
		return "", fmt.Errorf("failed to get history for entitlement %s: %w", entitlementID, err)
	}
	defer iterator.Close()

	type HistoryEntry struct {
		TxID      string      `json:"txId"`
		Timestamp string      `json:"timestamp"`
		IsDelete  bool        `json:"isDelete"`
		Value     interface{} `json:"value"`
	}

	var entries []HistoryEntry
	for iterator.HasNext() {
		mod, err := iterator.Next()
		if err != nil {
			return "", fmt.Errorf("history iterator error: %w", err)
		}
		entry := HistoryEntry{
			TxID:      mod.TxId,
			Timestamp: time.Unix(mod.Timestamp.Seconds, 0).UTC().Format(time.RFC3339),
			IsDelete:  mod.IsDelete,
		}
		if !mod.IsDelete && len(mod.Value) > 0 {
			var val interface{}
			json.Unmarshal(mod.Value, &val) //nolint:errcheck
			entry.Value = val
		}
		entries = append(entries, entry)
	}

	if entries == nil {
		entries = []HistoryEntry{} // επιστρέφει [] αντί null
	}

	result, err := json.Marshal(entries)
	if err != nil {
		return "", fmt.Errorf("failed to marshal history: %w", err)
	}
	return string(result), nil
}
