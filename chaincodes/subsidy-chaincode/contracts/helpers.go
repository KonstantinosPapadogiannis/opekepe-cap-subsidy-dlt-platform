package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	sharedmodels "OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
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

// yearFromCtx returns the calendar year of the transaction timestamp.
//
// Ίδια αυστηρότητα με το nowFromCtx: ΠΟΤΕ time.Now(). Δύο endorsers που αξιολογούν
// εκατέρωθεν μιας πρωτοχρονιάς θα υπολόγιζαν διαφορετική ηλικία για τον ίδιο αγρότη,
// θα κατέληγαν σε διαφορετικό ποσό, και το endorsement θα αποτύγχανε.
func yearFromCtx(ctx contractapi.TransactionContextInterface) (int, error) {
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return 0, fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	return ts.AsTime().UTC().Year(), nil
}

// defaultYoungMaxAge είναι το ανώτατο ηλικιακό όριο νέου γεωργού όταν η ενεργή πολιτική
// δεν το ορίζει. Ίδια τιμή με την ενσωματωμένη προεπιλογή του entitlement-chaincode
// (farmer_contract.go), ώστε τα δύο chaincodes να μη διαφωνούν ποτέ για το ποιος είναι
// νέος γεωργός — η εγγραφή θα δεχόταν κάποιον που η πληρωμή θα απέρριπτε, ή αντίστροφα.
const defaultYoungMaxAge = 40

// youngFarmerAgeEligible κρίνει αν ο αγρότης είναι ΑΚΟΜΗ μέσα στο ηλικιακό όριο του
// νέου γεωργού (ΛΠ-04). Επιστρέφει (δικαιούται, ξεπέρασε-το-όριο).
//
// Τα δύο δεν είναι απλώς αντίθετα: όταν το έτος γέννησης λείπει, ο αγρότης δεν χάνει την
// προσαύξηση ΟΥΤΕ σημαδεύεται ως υπερήλικας — δεν ξέρουμε. Το birthYear είναι υποχρεωτικό
// και επικυρωμένο κατά την εγγραφή, οπότε το 0 σημαίνει αναντιστοιχία εκδόσεων σε rolling
// deploy, όχι πραγματικό δεδομένο· fail-open κρατά ακριβώς την προηγούμενη συμπεριφορά
// αντί να στερήσει ποσό από δικαιούχο εξαιτίας πεδίου που δεν έφτασε ακόμη.
func youngFarmerAgeEligible(birthYear, currentYear int, policy *sharedmodels.EligibilityPolicy) (eligible, exceeded bool) {
	if birthYear <= 0 || currentYear <= 0 {
		return true, false
	}
	maxAge := defaultYoungMaxAge
	if policy != nil && policy.YoungFarmerBonus.MaxAge > 0 {
		maxAge = policy.YoungFarmerBonus.MaxAge
	}
	if currentYear-birthYear > maxAge {
		return false, true
	}
	return true, false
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

// getSubsidyCampaign reads SUB_CAMPAIGN::{year} (nil if absent).
func getSubsidyCampaign(ctx contractapi.TransactionContextInterface, year int) (*models.SubsidyCampaign, string, error) {
	key := models.PrefixSubsidyCampaign + "::" + fmt.Sprintf("%d", year)
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read subsidy campaign: %w", err)
	}
	if bytes == nil {
		return nil, key, nil
	}
	var camp models.SubsidyCampaign
	if err := json.Unmarshal(bytes, &camp); err != nil {
		return nil, "", fmt.Errorf("failed to unmarshal subsidy campaign: %w", err)
	}
	return &camp, key, nil
}

// requireOpenSubsidyCampaign επιβάλλει ανοιχτό παράθυρο υποβολής ΕΑΕ για το έτος
// (status OPEN + now <= deadline). Το deadline είναι η on-chain time-authority.
func requireOpenSubsidyCampaign(ctx contractapi.TransactionContextInterface, year int, now string) error {
	camp, _, err := getSubsidyCampaign(ctx, year)
	if err != nil {
		return err
	}
	if camp == nil {
		return fmt.Errorf("no ΕΑΕ submission campaign is open for year %d", year)
	}
	if camp.Status != models.CampaignOpen {
		return fmt.Errorf("ΕΑΕ submission window for %d is %s — no new applications", year, camp.Status)
	}
	if afterDeadline(now, camp.Deadline) {
		return fmt.Errorf("ΕΑΕ submission deadline for %d has passed (%s)", year, camp.Deadline)
	}
	return nil
}

// requireClosedSubsidyCampaign επιβάλλει ότι το ετήσιο παράθυρο υποβολής ΕΑΕ έχει
// κλείσει — mirroring το entitlement-chaincode: οι validations (ΑΑΔΕ/Περιφέρεια/ΛΠΙΣ)
// και η πληρωμή δεν ξεκινούν όσο η προθεσμία δεν έχει παρέλθει.
func requireClosedSubsidyCampaign(ctx contractapi.TransactionContextInterface, year int) error {
	camp, _, err := getSubsidyCampaign(ctx, year)
	if err != nil {
		return err
	}
	if camp == nil {
		return fmt.Errorf("no ΕΑΕ campaign found for year %d — cannot validate before a campaign exists", year)
	}
	if camp.Status != models.CampaignClosed {
		return fmt.Errorf("ΕΑΕ submission window for %d is still %s — validations start only after the deadline closes", year, camp.Status)
	}
	return nil
}

// afterDeadline reports whether nowRFC3339 is strictly after deadlineRFC3339.
func afterDeadline(nowRFC3339, deadlineRFC3339 string) bool {
	now, err1 := time.Parse(time.RFC3339, nowRFC3339)
	dl, err2 := time.Parse(time.RFC3339, deadlineRFC3339)
	if err1 != nil || err2 != nil {
		return false
	}
	return now.After(dl)
}

// parcelClaimKey returns PARCEL_CLAIM::{year}::{parcelId}.
func parcelClaimKey(year int, parcelID string) string {
	return models.PrefixParcelClaim + "::" + fmt.Sprintf("%d", year) + "::" + parcelID
}

// parcelClaimedBy returns the applicationId that currently holds the claim on a
// parcel for a year, or "" if the parcel is free.
func parcelClaimedBy(ctx contractapi.TransactionContextInterface, year int, parcelID string) (string, error) {
	bytes, err := ctx.GetStub().GetState(parcelClaimKey(year, parcelID))
	if err != nil {
		return "", fmt.Errorf("failed to read parcel claim: %w", err)
	}
	return string(bytes), nil
}

// activeAppKey returns ACTIVE_APP::{farmerId}::{year}.
func activeAppKey(farmerID string, year int) string {
	return models.PrefixActiveApp + "::" + farmerID + "::" + fmt.Sprintf("%d", year)
}

// getActiveApp returns the applicationId currently marked active for a farmer/year,
// or "" if none. Same direct-GetState idiom as parcelClaimedBy — a single key read
// lands correctly in Fabric's read-write set for MVCC conflict detection, unlike a
// composite-key range scan or rich query (both subject to a phantom-read race).
func getActiveApp(ctx contractapi.TransactionContextInterface, farmerID string, year int) (string, error) {
	bytes, err := ctx.GetStub().GetState(activeAppKey(farmerID, year))
	if err != nil {
		return "", fmt.Errorf("failed to read active application marker: %w", err)
	}
	return string(bytes), nil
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
	// ΛΠ-10: καμία αξιολόγηση με ληγμένη ή μη ενεργοποιημένη ακόμη πολιτική (fail-closed).
	if err := policy.TimeValidityError(); err != nil {
		return nil, err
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

// farmerRegistrationResult minimal local mirror of entitlement-chaincode's Farmer —
// only the two fields the young-farmer supplement needs. Same local-mirror convention
// as farmerActiveResult / entitlementSummaryResult above.
type farmerRegistrationResult struct {
	Category   string `json:"category"`
	DegreeIPFS string `json:"degreeIpfs"`
	// ΛΠ-04: το ηλικιακό όριο του νέου γεωργού ελεγχόταν ΜΟΝΟ κατά την εγγραφή στο
	// μητρώο. Η κατηγορία όμως δεν λήγει ποτέ, οπότε ένας αγρότης που γράφτηκε στα 39
	// συνέχιζε να εισπράττει την προσαύξηση 25% και στα 45 και στα 60. Το έτος γέννησης
	// έρχεται τώρα μαζί, ώστε η ηλικία να επανελέγχεται σε ΚΑΘΕ αξιολόγηση.
	BirthYear int `json:"birthYear"`
}

// getFarmerRegistration fetches the farmer's REGISTERED category and diploma link via
// cross-chaincode call to entitlement-chaincode. The registration is written by OPEKEPE
// only after a human reviewed the young-farmer diploma, which makes it — not the tax
// authority's derived category — the authority on CIS-YF qualification.
// Like getFarmerActiveStatus, a non-200 response is a hard error: a failed lookup must
// never be silently treated as "qualifies for the supplement".
func getFarmerRegistration(ctx contractapi.TransactionContextInterface, farmerID string) (*farmerRegistrationResult, error) {
	resp := ctx.GetStub().InvokeChaincode(
		"entitlement-chaincode",
		[][]byte{[]byte("FarmerContract:GetFarmer"), []byte(farmerID)},
		ctx.GetStub().GetChannelID(),
	)
	if resp.Status != 200 {
		return nil, fmt.Errorf("failed to look up farmer %s registration: %s", farmerID, resp.Message)
	}
	var farmer farmerRegistrationResult
	if err := json.Unmarshal(resp.Payload, &farmer); err != nil {
		return nil, fmt.Errorf("failed to unmarshal farmer registration: %w", err)
	}
	return &farmer, nil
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

// hectareDiffPct υπολογίζει το ποσοστό ΥΠΕΡ-δήλωσης (declared−validated)/validated.
//
// Σκόπιμα ΚΑΤΕΥΘΥΝΤΙΚΟ, όχι απόλυτη τιμή: όταν declared <= validated (ο αγρότης δήλωσε
// όσα ή λιγότερα από όσα επιβεβαίωσε το ΛΠΙΣ) επιστρέφει 0 — καμία απόκλιση δεν μετράει
// για ποινή. Ο Καν. (ΕΕ) 640/2014 άρ. 19 τιμωρεί τη δήλωση έκτασης που ΔΕΝ υπάρχει·
// η υποδήλωση δεν είναι παράβαση, ο αγρότης απλώς ζητά λιγότερα από όσα δικαιούται
// (και ήδη πληρώνεται μόνο για όσα δήλωσε, μέσω του min(declared, validated) στο
// AssessEligibility).
//
// Μέχρι τώρα εδώ υπολογιζόταν με math.Abs, δηλαδή η υποδήλωση τιμωρούνταν σαν υπερδήλωση
// ίδιου μεγέθους: αγρότης που δήλωνε 1 από 3 αγροτεμάχια έβγαζε απόκλιση 67% και
// αποκλειόταν ολοσχερώς για κάτι που δεν είναι παράβαση. Δεν είχε φανεί επειδή κανένα
// σπαρμένο σενάριο δεν υποδηλώνει — και τα 44 σενάρια ποινής δηλώνουν ΠΑΝΩ από το ΛΠΙΣ.
//
// Το entitlement-chaincode έκανε ήδη τον σωστό, κατευθυντικό υπολογισμό. Οι δύο
// συναρτήσεις τρέφουν το ΙΔΙΟ policy.PenaltyRules, οπότε η ασυμμετρία σήμαινε ότι ο ίδιος
// κανόνας πολιτικής έκρινε διαφορετικά στα δικαιώματα και στην ΕΑΕ.
func hectareDiffPct(declared, validated float64) float64 {
	if validated == 0 || declared <= validated {
		return 0
	}
	return (declared - validated) / validated
}
