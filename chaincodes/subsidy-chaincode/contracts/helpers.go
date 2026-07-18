package contracts

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
	sharedmodels "OPEKEPE-HLF/chaincode/models"
)

// entitlementSummaryResult minimal representation of EntitlementSummary
// returned by entitlement-chaincode:GetFarmerEntitlements cross-chaincode call.
// Defined locally to avoid a cross-package dependency on entitlement-chaincode.
type entitlementSummaryResult struct {
	TotalCount  int     `json:"totalCount"`
	ActiveCount int     `json:"activeCount"`
	TotalValue  float64 `json:"totalValue"`
}

// nowFromCtx returns the transaction timestamp as RFC3339 string.
func nowFromCtx(ctx contractapi.TransactionContextInterface) (string, error) {
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return "", fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	return ts.AsTime().UTC().Format(time.RFC3339), nil
}

// getApplication reads APPLICATION::{id} from world state.
func getApplication(ctx contractapi.TransactionContextInterface, applicationID string) (*models.SubsidyApplication, string, error) {
	key := models.PrefixApplication + "::" + applicationID
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read application: %w", err)
	}
	if bytes == nil {
		return nil, "", fmt.Errorf("application %s not found", applicationID)
	}
	var app models.SubsidyApplication
	if err := json.Unmarshal(bytes, &app); err != nil {
		return nil, "", fmt.Errorf("failed to unmarshal application: %w", err)
	}
	return &app, key, nil
}

// findActiveApplicationForYear σαρώνει το secondary index (farmerId, submissionYear)
// και επιστρέφει το id οποιασδήποτε ΥΠΑΡΧΟΥΣΑΣ αίτησης του αγρότη για το ίδιο έτος
// που ΔΕΝ είναι CANCELLED. Επιβάλλει τον κανόνα «μία ενεργή ΕΑΕ ανά αγρότη ανά έτος»:
// ο αγρότης μπορεί να ξαναϋποβάλει για το ίδιο έτος ΜΟΝΟ αφού ακυρωθεί η προηγούμενη
// — αλλιώς θα διεκδικούσε τα ίδια δικαιώματα ενίσχυσης δύο φορές.
//
// Χρησιμοποιεί partial-composite-key range read, οπότε μια ταυτόχρονη διπλή υποβολή
// (που θα πρόσθετε νέο κλειδί index στο ίδιο range) πιάνεται από τον phantom-read
// (MVCC) έλεγχο του Fabric κατά το commit — δεν αρκεί ένας απλός GetState έλεγχος.
func findActiveApplicationForYear(ctx contractapi.TransactionContextInterface, farmerID string, year int) (string, error) {
	iter, err := ctx.GetStub().GetStateByPartialCompositeKey(models.IndexAppByFarmer,
		[]string{farmerID, fmt.Sprintf("%d", year)})
	if err != nil {
		return "", fmt.Errorf("failed to scan farmer applications: %w", err)
	}
	defer iter.Close()

	for iter.HasNext() {
		kv, err := iter.Next()
		if err != nil {
			return "", fmt.Errorf("iterator error: %w", err)
		}
		_, parts, err := ctx.GetStub().SplitCompositeKey(kv.Key)
		if err != nil || len(parts) < 3 {
			continue
		}
		existing, _, err := getApplication(ctx, parts[2])
		if err != nil {
			// index χωρίς αναγνώσιμη αίτηση → αγνόησέ το (defensive)
			continue
		}
		if existing.Status != models.AppCancelled {
			return existing.ApplicationID, nil
		}
	}
	return "", nil
}

// saveApplication marshals and stores a SubsidyApplication.
func saveApplication(ctx contractapi.TransactionContextInterface, app *models.SubsidyApplication, key string) error {
	bytes, err := json.Marshal(app)
	if err != nil {
		return fmt.Errorf("failed to marshal application: %w", err)
	}
	if err := ctx.GetStub().PutState(key, bytes); err != nil {
		return fmt.Errorf("failed to store application: %w", err)
	}
	return nil
}

// updateAppStatus updates ApplicationStatus, maintains composite indexes, and saves.
func updateAppStatus(ctx contractapi.TransactionContextInterface, app *models.SubsidyApplication, appKey string, newStatus models.ApplicationStatus, now string) error {
	// Remove old composite index
	oldIdx, _ := ctx.GetStub().CreateCompositeKey(models.IndexAppByStatus,
		[]string{string(app.Status), fmt.Sprintf("%d", app.SubmissionYear), app.ApplicationID})
	ctx.GetStub().DelState(oldIdx) //nolint:errcheck

	app.Status = newStatus
	app.UpdatedAt = now

	// Add new composite index
	newIdx, _ := ctx.GetStub().CreateCompositeKey(models.IndexAppByStatus,
		[]string{string(newStatus), fmt.Sprintf("%d", app.SubmissionYear), app.ApplicationID})
	ctx.GetStub().PutState(newIdx, []byte{0x00}) //nolint:errcheck

	return saveApplication(ctx, app, appKey)
}

// getActivePolicy fetches the active EligibilityPolicy via cross-chaincode call to
// policy-chaincode. Each chaincode has its own world-state namespace, so a direct
// GetState("POLICY::ACTIVE") would always return nil.
func getActivePolicy(ctx contractapi.TransactionContextInterface) (*sharedmodels.EligibilityPolicy, error) {
	resp := ctx.GetStub().InvokeChaincode(
		"policy-chaincode",
		[][]byte{[]byte("PolicyContract:GetActivePolicy")},
		ctx.GetStub().GetChannelID(),
	)
	if resp.Status != 200 {
		return nil, fmt.Errorf("no active policy configured: %s", resp.Message)
	}
	var policy sharedmodels.EligibilityPolicy
	if err := json.Unmarshal(resp.Payload, &policy); err != nil {
		return nil, fmt.Errorf("failed to unmarshal policy: %w", err)
	}
	return &policy, nil
}

// getEntitlementSummary fetches EntitlementSummary via cross-chaincode call to
// entitlement-chaincode. Returns nil summary (not error) if farmer has no entitlements.
func getEntitlementSummary(ctx contractapi.TransactionContextInterface, farmerID, kapPeriod string) (*entitlementSummaryResult, error) {
	resp := ctx.GetStub().InvokeChaincode(
		"entitlement-chaincode",
		[][]byte{
			[]byte("EntitlementQueryContract:GetFarmerEntitlements"),
			[]byte(farmerID),
			[]byte(kapPeriod),
		},
		ctx.GetStub().GetChannelID(),
	)
	if resp.Status != 200 {
		// Status 500 with "no entitlements found" is a legitimate empty state
		return nil, nil
	}
	var summary entitlementSummaryResult
	if err := json.Unmarshal(resp.Payload, &summary); err != nil {
		return nil, fmt.Errorf("failed to unmarshal entitlement summary: %w", err)
	}
	return &summary, nil
}

// farmerActiveResult minimal local mirror of entitlement-chaincode's Farmer
// (only the field this helper needs). Defined locally to avoid a cross-package
// dependency on entitlement-chaincode — same convention as entitlementSummaryResult.
type farmerActiveResult struct {
	Active bool `json:"active"`
}

// getFarmerActiveStatus fetches the farmer's Active flag via cross-chaincode call to
// entitlement-chaincode. Used to gate self-custody RegisterApplication submissions: a
// deactivated farmer (e.g. mid wallet-recovery, old key revoked) cannot submit ΕΑΕ.
// Unlike getEntitlementSummary, a non-200 response is treated as a hard error — an
// unreachable or failing farmer lookup must never be silently treated as "active".
func getFarmerActiveStatus(ctx contractapi.TransactionContextInterface, farmerID string) (bool, error) {
	resp := ctx.GetStub().InvokeChaincode(
		"entitlement-chaincode",
		[][]byte{[]byte("FarmerContract:GetFarmer"), []byte(farmerID)},
		ctx.GetStub().GetChannelID(),
	)
	if resp.Status != 200 {
		return false, fmt.Errorf("failed to look up farmer %s status: %s", farmerID, resp.Message)
	}
	var farmer farmerActiveResult
	if err := json.Unmarshal(resp.Payload, &farmer); err != nil {
		return false, fmt.Errorf("failed to unmarshal farmer status: %w", err)
	}
	return farmer.Active, nil
}

// getTaxValidation reads VALIDATION::{applicationId}::TAX from world state.
func getTaxValidation(ctx contractapi.TransactionContextInterface, applicationID string) (*models.TaxValidation, error) {
	key := models.PrefixValidation + "::" + applicationID + "::" + models.ValidationSuffixTax
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read tax validation: %w", err)
	}
	if bytes == nil {
		return nil, nil
	}
	var v models.TaxValidation
	if err := json.Unmarshal(bytes, &v); err != nil {
		return nil, fmt.Errorf("failed to unmarshal tax validation: %w", err)
	}
	return &v, nil
}

// getLandValidation reads VALIDATION::{applicationId}::LAND (final combined) from world state.
func getLandValidation(ctx contractapi.TransactionContextInterface, applicationID string) (*models.LandValidation, error) {
	key := models.PrefixValidation + "::" + applicationID + "::" + models.ValidationSuffixLand
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read land validation: %w", err)
	}
	if bytes == nil {
		return nil, nil
	}
	var v models.LandValidation
	if err := json.Unmarshal(bytes, &v); err != nil {
		return nil, fmt.Errorf("failed to unmarshal land validation: %w", err)
	}
	return &v, nil
}

// applyPenaltyRules matches diffPct against policy PenaltyRules (sorted ascending by MaxDiffPercent).
// PenaltyFactor ∈ [0,1] is the fraction of grossAmount that is deducted.
// PenaltyFactor = -1 means full exclusion.
// Returns (penaltyFraction, excluded).
func applyPenaltyRules(policy *sharedmodels.EligibilityPolicy, diffPct float64) (float64, bool) {
	for _, rule := range policy.PenaltyRules {
		if diffPct <= rule.MaxDiffPercent {
			if rule.PenaltyFactor == -1 {
				return 1.0, true
			}
			return rule.PenaltyFactor, false
		}
	}
	// diff exceeds all rules → full exclusion
	return 1.0, true
}

// richQuery executes a CouchDB rich query and marshals the results to a JSON string.
// Used by AuditContract queries.
func richQuery(ctx contractapi.TransactionContextInterface, queryString string) (string, error) {
	iter, err := ctx.GetStub().GetQueryResult(queryString)
	if err != nil {
		return "", fmt.Errorf("rich query failed: %w", err)
	}
	defer iter.Close()

	type resultEntry struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}

	results := make([]resultEntry, 0)
	for iter.HasNext() {
		kv, err := iter.Next()
		if err != nil {
			return "", fmt.Errorf("iterator error: %w", err)
		}
		results = append(results, resultEntry{
			Key:   kv.Key,
			Value: kv.Value,
		})
	}

	out, err := json.Marshal(results)
	if err != nil {
		return "", fmt.Errorf("failed to marshal results: %w", err)
	}
	return string(out), nil
}

// histEntry is one ledger history snapshot for a key. Event is left empty for a
// key's own natural history (the portal derives the label from Value.status);
// callers that merge in a *different* key's history (e.g. GetApplicationHistory
// pulling in MINISTRY_DECISION::{id}) set it explicitly, since that document has
// no `.status` field to derive a label from.
type histEntry struct {
	TxID      string          `json:"txId"`
	Timestamp string          `json:"timestamp"`
	IsDelete  bool            `json:"isDelete"`
	Value     json.RawMessage `json:"value,omitempty"`
	Event     string          `json:"event,omitempty"`
	Org       string          `json:"org,omitempty"`
}

// historyEntries reads GetHistoryForKey and returns the ordered (oldest-first) snapshots.
func historyEntries(ctx contractapi.TransactionContextInterface, key string) ([]histEntry, error) {
	iter, err := ctx.GetStub().GetHistoryForKey(key)
	if err != nil {
		return nil, fmt.Errorf("failed to get history for %s: %w", key, err)
	}
	defer iter.Close()

	entries := make([]histEntry, 0)
	for iter.HasNext() {
		mod, err := iter.Next()
		if err != nil {
			return nil, fmt.Errorf("history iterator error: %w", err)
		}
		e := histEntry{
			TxID:      mod.TxId,
			Timestamp: mod.Timestamp.AsTime().UTC().Format(time.RFC3339Nano),
			IsDelete:  mod.IsDelete,
		}
		if !mod.IsDelete && len(mod.Value) > 0 {
			e.Value = mod.Value
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// entitlementValuePerHa computes the €/ha value from an EntitlementSummary.
func entitlementValuePerHa(summary *entitlementSummaryResult) float64 {
	if summary == nil || summary.TotalCount == 0 {
		return 0
	}
	return summary.TotalValue / float64(summary.TotalCount)
}

// hectareDiffPct computes |declared - validated| / validated (0 if validated == 0).
func hectareDiffPct(declared, validated float64) float64 {
	if validated == 0 {
		return 0
	}
	return math.Abs(declared-validated) / validated
}
