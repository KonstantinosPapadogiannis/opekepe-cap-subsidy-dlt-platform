package contracts

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// AuditContract read-only queries — δεν γράφει στο state.
// Χρησιμοποιεί CouchDB rich queries (QueryApplicationsByStatus, QueryByFarmer, QueryByScheme).
// Δεν απαιτεί endorsement (evaluate, όχι submit).
type AuditContract struct {
	contractapi.Contract
}

// GetApplicationHistory επιστρέφει πλήρες ιστορικό αίτησης (blockchain history).
// Reads: GetHistoryForKey(APPLICATION::{applicationId})
// Επιστρέφει JSON array: [{txId, timestamp, isDelete, value, event?, org?}, ...]
//
// Escalated αιτήσεις: το RecordMinistryDecision (phase-1) γράφει στο δικό του key
// MINISTRY_DECISION::{applicationId}, ΟΧΙ στο APPLICATION key — άρα η ιστορία του
// APPLICATION key από μόνη της δεν δείχνει τη σύμφωνη γνώμη του Υπουργείου πριν
// ο ΟΠΕΚΕΠΕ οριστικοποιήσει (phase-2). Τη συγχωνεύουμε εδώ, ώστε ο αγρότης να
// βλέπει σε πραγματικό χρόνο ότι το Υπουργείο αποφάσισε ενώ εκκρεμεί ΟΠΕΚΕΠΕ.
func (c *AuditContract) GetApplicationHistory(ctx contractapi.TransactionContextInterface, applicationID string) (string, error) {
	if applicationID == "" {
		return "", fmt.Errorf("applicationId is required")
	}

	entries, err := historyEntries(ctx, models.PrefixApplication+"::"+applicationID)
	if err != nil {
		return "", err
	}
	markApplicationEdits(entries)

	mdEntries, err := historyEntries(ctx, models.PrefixMinistryDecision+"::"+applicationID)
	if err != nil {
		return "", err
	}
	for i := range mdEntries {
		mdEntries[i].Event = models.EventMinistryDecisionRecorded
		mdEntries[i].Org = "ministry"
	}
	entries = append(entries, mdEntries...)
	// SliceStable: GetHistoryForKey already returns each key's own entries in true
	// chronological (commit) order — a plain sort.Slice would let equal-timestamp
	// entries (two merged keys committed within the same nanosecond, or truncated
	// timestamps before the historyEntries precision fix) land in arbitrary order.
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Timestamp < entries[j].Timestamp })

	out, err := json.Marshal(entries)
	if err != nil {
		return "", fmt.Errorf("failed to marshal history: %w", err)
	}
	return string(out), nil
}

// markApplicationEdits ξεχωρίζει την ΑΡΧΙΚΗ υποβολή από τις μετέπειτα επεξεργασίες του
// αγρότη μέσα στο ιστορικό του APPLICATION key.
//
// Το ιστορικό είναι στιγμιότυπα ΚΑΤΑΣΤΑΣΗΣ, όχι events: το APPLICATION_UPDATED που
// εκπέμπει το UpdateApplication δεν αποθηκεύεται στο GetHistoryForKey, και η επεξεργασία
// αφήνει το status στο SUBMITTED — οπότε ο καταναλωτής που παράγει ετικέτα από το status
// έβλεπε δύο πανομοιότυπες «Υποβολή αίτησης».
//
// Η διάκριση προκύπτει από τα ίδια τα δεδομένα, χωρίς εικασίες σειράς: το
// RegisterApplication γράφει submittedAt == updatedAt, ενώ το UpdateApplication αγγίζει
// ΜΟΝΟ το updatedAt. Άρα SUBMITTED με updatedAt != submittedAt είναι επεξεργασία.
//
// Καθαρά read-only εμπλουτισμός της απάντησης (ίδιο μοτίβο με το MINISTRY_DECISION
// merge από πάνω) — δεν γράφεται τίποτα στο ledger.
func markApplicationEdits(entries []histEntry) {
	for i := range entries {
		if entries[i].IsDelete || len(entries[i].Value) == 0 {
			continue
		}
		var snap struct {
			Status      string `json:"status"`
			SubmittedAt string `json:"submittedAt"`
			UpdatedAt   string `json:"updatedAt"`
		}
		if err := json.Unmarshal(entries[i].Value, &snap); err != nil {
			continue
		}
		if snap.Status != string(models.AppSubmitted) {
			continue
		}
		if snap.SubmittedAt == "" || snap.UpdatedAt == "" || snap.UpdatedAt == snap.SubmittedAt {
			continue
		}
		entries[i].Event = models.EventApplicationUpdated
	}
}

// GetValidationAuditTrail επιστρέφει snapshot TAX + LAND validation records αίτησης.
// Reads: VALIDATION::{applicationId}::TAX, VALIDATION::{applicationId}::LAND
// Επιστρέφει JSON object: {tax: TaxValidation|null, land: LandValidation|null}
func (c *AuditContract) GetValidationAuditTrail(ctx contractapi.TransactionContextInterface, applicationID string) (string, error) {
	if applicationID == "" {
		return "", fmt.Errorf("applicationId is required")
	}

	taxVal, err := getTaxValidation(ctx, applicationID)
	if err != nil {
		return "", err
	}

	landVal, err := getLandValidation(ctx, applicationID)
	if err != nil {
		return "", err
	}

	type auditTrail struct {
		Tax  *models.TaxValidation  `json:"tax"`
		Land *models.LandValidation `json:"land"`
	}
	trail := auditTrail{Tax: taxVal, Land: landVal}

	out, err := json.Marshal(trail)
	if err != nil {
		return "", fmt.Errorf("failed to marshal audit trail: %w", err)
	}
	return string(out), nil
}

// QueryApplicationsByStatus CouchDB rich query — βρίσκει αιτήσεις βάσει status.
// Selector: {"docType": "subsidy_application", "status": status}
// Απαιτεί CouchDB (δεν λειτουργεί με LevelDB).
func (c *AuditContract) QueryApplicationsByStatus(ctx contractapi.TransactionContextInterface, status string) (string, error) {
	if status == "" {
		return "", fmt.Errorf("status is required")
	}

	// Επιβεβαίωση valid status
	validStatuses := map[string]bool{
		string(models.AppSubmitted):           true,
		string(models.AppUnderValidation):     true,
		string(models.AppValidationComplete):  true,
		string(models.AppEligibilityAssessed): true,
		string(models.AppApproved):            true,
		string(models.AppRejected):            true,
		string(models.AppPaymentOrdered):      true,
		string(models.AppPaymentComplete):     true,
		string(models.AppPaymentFailed):       true,
		string(models.AppCancelled):           true,
	}
	if !validStatuses[status] {
		return "", fmt.Errorf("invalid status %q", status)
	}

	query := fmt.Sprintf(`{"selector":{"docType":"subsidy_application","status":"%s"}}`, status)
	return richQuery(ctx, query)
}

// QueryByFarmer CouchDB rich query — βρίσκει όλες τις αιτήσεις ενός αγρότη.
// Selector: {"docType": "subsidy_application", "farmerId": farmerID}
func (c *AuditContract) QueryByFarmer(ctx contractapi.TransactionContextInterface, farmerID string) (string, error) {
	if farmerID == "" {
		return "", fmt.Errorf("farmerID is required")
	}

	query := fmt.Sprintf(`{"selector":{"docType":"subsidy_application","farmerId":"%s"}}`, farmerID)
	return richQuery(ctx, query)
}

// QueryByScheme CouchDB rich query — βρίσκει αιτήσεις που ζητούν συγκεκριμένο καθεστώς.
// Selector: {"docType": "subsidy_application", "requestedSchemes": {"$elemMatch": {"$eq": scheme}}}
func (c *AuditContract) QueryByScheme(ctx contractapi.TransactionContextInterface, scheme string) (string, error) {
	if scheme == "" {
		return "", fmt.Errorf("scheme is required")
	}

	query := fmt.Sprintf(
		`{"selector":{"docType":"subsidy_application","requestedSchemes":{"$elemMatch":{"$eq":"%s"}}}}`,
		scheme,
	)
	return richQuery(ctx, query)
}
