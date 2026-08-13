package contracts

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/models"
)

// kapPeriodPattern επιβάλλει τη μορφή μιας περιόδου ΚΑΠ ΕΕ (π.χ. "2023-2027").
var kapPeriodPattern = regexp.MustCompile(`^\d{4}-\d{4}$`)

// PolicyContract διαχειρίζεται κανόνες επιλεξιμότητας ΚΑΠ on-chain.
// Endorsement policy: AND(OpekepeMSP.peer, MinistryMSP.peer) για writes.
// Query functions δεν απαιτούν endorsement.
type PolicyContract struct {
	contractapi.Contract
}

// CreatePolicy αποθηκεύει μια νέα EligibilityPolicy on-chain και την ορίζει ως ενεργή.
// Απαιτεί: η version δεν πρέπει να υπάρχει ήδη.
// State: POLICY::{version} → JSON, POLICY::ACTIVE → version string.
func (c *PolicyContract) CreatePolicy(ctx contractapi.TransactionContextInterface, policyJSON string) error {
	var policy models.EligibilityPolicy
	if err := json.Unmarshal([]byte(policyJSON), &policy); err != nil {
		return fmt.Errorf("invalid policy JSON: %w", err)
	}

	if err := validatePolicy(&policy); err != nil {
		return err
	}

	versionKey := models.PrefixPolicy + "::" + policy.Version

	existing, err := ctx.GetStub().GetState(versionKey)
	if err != nil {
		return fmt.Errorf("failed to read state: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("policy version %s already exists — use UpdatePolicy for a new version", policy.Version)
	}

	if err := setMetadata(ctx, &policy); err != nil {
		return err
	}
	policy.DocType = "eligibility_policy"

	bytes, err := json.Marshal(policy)
	if err != nil {
		return fmt.Errorf("failed to marshal policy: %w", err)
	}

	if err := ctx.GetStub().PutState(versionKey, bytes); err != nil {
		return fmt.Errorf("failed to store policy: %w", err)
	}
	if err := ctx.GetStub().PutState(models.KeyPolicyActive, []byte(policy.Version)); err != nil {
		return fmt.Errorf("failed to update active pointer: %w", err)
	}

	payload := models.PolicyCreatedPayload{
		Version:       policy.Version,
		EffectiveDate: policy.EffectiveDate,
		ExpiryDate:    policy.ExpiryDate,
		CreatedBy:     policy.UpdatedBy,
		TxID:          policy.TxID,
	}
	payloadBytes, _ := json.Marshal(payload)
	return ctx.GetStub().SetEvent(models.EventPolicyCreated, payloadBytes)
}

// UpdatePolicy δημιουργεί νέα έκδοση policy και την ορίζει ως ενεργή.
// Απαιτεί: τουλάχιστον μία policy να υπάρχει ήδη (POLICY::ACTIVE πρέπει να υπάρχει).
// Η νέα version δεν πρέπει να υπάρχει ήδη.
func (c *PolicyContract) UpdatePolicy(ctx contractapi.TransactionContextInterface, policyJSON string) error {
	var policy models.EligibilityPolicy
	if err := json.Unmarshal([]byte(policyJSON), &policy); err != nil {
		return fmt.Errorf("invalid policy JSON: %w", err)
	}

	if err := validatePolicy(&policy); err != nil {
		return err
	}

	activeBytes, err := ctx.GetStub().GetState(models.KeyPolicyActive)
	if err != nil {
		return fmt.Errorf("failed to read active policy pointer: %w", err)
	}
	if activeBytes == nil {
		return fmt.Errorf("no active policy found — use CreatePolicy for the first policy")
	}
	previousActive := string(activeBytes)

	versionKey := models.PrefixPolicy + "::" + policy.Version
	existing, err := ctx.GetStub().GetState(versionKey)
	if err != nil {
		return fmt.Errorf("failed to read state: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("policy version %s already exists — provide a new version string", policy.Version)
	}

	if err := setMetadata(ctx, &policy); err != nil {
		return err
	}
	policy.DocType = "eligibility_policy"

	bytes, err := json.Marshal(policy)
	if err != nil {
		return fmt.Errorf("failed to marshal policy: %w", err)
	}

	if err := ctx.GetStub().PutState(versionKey, bytes); err != nil {
		return fmt.Errorf("failed to store policy: %w", err)
	}
	if err := ctx.GetStub().PutState(models.KeyPolicyActive, []byte(policy.Version)); err != nil {
		return fmt.Errorf("failed to update active pointer: %w", err)
	}

	payload := models.PolicyUpdatedPayload{
		Version:        policy.Version,
		PreviousActive: previousActive,
		EffectiveDate:  policy.EffectiveDate,
		ExpiryDate:     policy.ExpiryDate,
		UpdatedBy:      policy.UpdatedBy,
		TxID:           policy.TxID,
	}
	payloadBytes, _ := json.Marshal(payload)
	return ctx.GetStub().SetEvent(models.EventPolicyUpdated, payloadBytes)
}

// GetActivePolicy επιστρέφει την τρέχουσα ενεργή EligibilityPolicy.
// Διαβάζει POLICY::ACTIVE → version → POLICY::{version}.
//
// Η πολιτική επιστρέφεται ΠΑΝΤΑ, ακόμη κι αν έχει λήξει ή δεν έχει τεθεί ακόμη σε ισχύ —
// έτσι οι πύλες μπορούν να τη δείξουν και να εξηγήσουν τι συμβαίνει. Το πεδίο TimeValidity
// λέει ποια είναι η κατάσταση· η άρνηση εκτέλεσης γίνεται στους καταναλωτές (subsidy/
// entitlement chaincode) μέσω TimeValidityError().
func (c *PolicyContract) GetActivePolicy(ctx contractapi.TransactionContextInterface) (*models.EligibilityPolicy, error) {
	activeBytes, err := ctx.GetStub().GetState(models.KeyPolicyActive)
	if err != nil {
		return nil, fmt.Errorf("failed to read active policy pointer: %w", err)
	}
	if activeBytes == nil {
		return nil, fmt.Errorf("no active policy found")
	}

	policy, err := getPolicyByVersion(ctx, string(activeBytes))
	if err != nil {
		return nil, err
	}
	if err := stampTimeValidity(ctx, policy); err != nil {
		return nil, err
	}
	return policy, nil
}

// GetPolicyByVersion επιστρέφει μια συγκεκριμένη έκδοση EligibilityPolicy.
func (c *PolicyContract) GetPolicyByVersion(ctx contractapi.TransactionContextInterface, version string) (*models.EligibilityPolicy, error) {
	if version == "" {
		return nil, fmt.Errorf("version is required")
	}
	policy, err := getPolicyByVersion(ctx, version)
	if err != nil {
		return nil, err
	}
	if err := stampTimeValidity(ctx, policy); err != nil {
		return nil, err
	}
	return policy, nil
}

// ListPolicyVersions επιστρέφει όλες τις αποθηκευμένες policy versions στο World State.
// Φιλτράρει το POLICY::ACTIVE pointer key.
func (c *PolicyContract) ListPolicyVersions(ctx contractapi.TransactionContextInterface) ([]*models.EligibilityPolicy, error) {
	// Range scan: ':' = 0x3A, ';' = 0x3B → πιάνει όλα τα "POLICY::*" keys.
	iter, err := ctx.GetStub().GetStateByRange(models.PrefixPolicy+"::", models.PrefixPolicy+":;")
	if err != nil {
		return nil, fmt.Errorf("failed to range policy keys: %w", err)
	}
	defer iter.Close()

	policies := make([]*models.EligibilityPolicy, 0)
	for iter.HasNext() {
		kv, err := iter.Next()
		if err != nil {
			return nil, fmt.Errorf("failed to iterate policy keys: %w", err)
		}
		if kv.Key == models.KeyPolicyActive {
			continue
		}
		var policy models.EligibilityPolicy
		if err := json.Unmarshal(kv.Value, &policy); err != nil {
			return nil, fmt.Errorf("failed to unmarshal policy at key %s: %w", kv.Key, err)
		}
		policies = append(policies, &policy)
	}
	return policies, nil
}

// GetPolicyHistory επιστρέφει το audit trail (όλες οι αλλαγές) μιας συγκεκριμένης policy version.
// Χρησιμοποιεί GetHistoryForKey, οπότε δουλεύει μόνο σε peers με history database (default).
func (c *PolicyContract) GetPolicyHistory(ctx contractapi.TransactionContextInterface, version string) ([]*models.PolicyHistoryEntry, error) {
	if version == "" {
		return nil, fmt.Errorf("version is required")
	}

	key := models.PrefixPolicy + "::" + version
	iter, err := ctx.GetStub().GetHistoryForKey(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read history for %s: %w", version, err)
	}
	defer iter.Close()

	entries := make([]*models.PolicyHistoryEntry, 0)
	for iter.HasNext() {
		mod, err := iter.Next()
		if err != nil {
			return nil, fmt.Errorf("failed to iterate history for %s: %w", version, err)
		}

		entry := &models.PolicyHistoryEntry{
			TxID:      mod.TxId,
			Timestamp: mod.Timestamp.AsTime().UTC().Format(time.RFC3339),
			IsDelete:  mod.IsDelete,
		}
		if !mod.IsDelete && len(mod.Value) > 0 {
			var policy models.EligibilityPolicy
			if err := json.Unmarshal(mod.Value, &policy); err != nil {
				return nil, fmt.Errorf("failed to unmarshal historical policy %s: %w", version, err)
			}
			entry.Policy = &policy
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// getPolicyByVersion εσωτερική συνάρτηση ανάγνωσης policy από World State.
func getPolicyByVersion(ctx contractapi.TransactionContextInterface, version string) (*models.EligibilityPolicy, error) {
	key := models.PrefixPolicy + "::" + version
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read policy %s: %w", version, err)
	}
	if bytes == nil {
		return nil, fmt.Errorf("policy version %s not found", version)
	}

	var policy models.EligibilityPolicy
	if err := json.Unmarshal(bytes, &policy); err != nil {
		return nil, fmt.Errorf("failed to unmarshal policy %s: %w", version, err)
	}
	return &policy, nil
}

// stampTimeValidity συμπληρώνει το υπολογιζόμενο πεδίο TimeValidity χρησιμοποιώντας τον
// χρόνο της συναλλαγής. ΠΟΤΕ time.Now(): κάθε endorser θα έβγαζε διαφορετικό read-write set
// κοντά στα όρια ισχύος και το endorsement θα αποτύγχανε.
func stampTimeValidity(ctx contractapi.TransactionContextInterface, policy *models.EligibilityPolicy) error {
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	policy.EvaluateTimeValidity(ts.AsTime().UTC())
	return nil
}

// setMetadata συμπληρώνει TxID, UpdatedBy (MSP ID) και UpdatedAt από το transaction context.
func setMetadata(ctx contractapi.TransactionContextInterface, policy *models.EligibilityPolicy) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}

	policy.TxID = ctx.GetStub().GetTxID()
	policy.UpdatedBy = mspID
	policy.UpdatedAt = ts.AsTime().UTC().Format(time.RFC3339)
	// Το TimeValidity είναι υπολογιζόμενο κατά την ανάγνωση — δεν αποθηκεύεται ποτέ,
	// ακόμη κι αν ο καλών το συμπεριέλαβε στο JSON της πολιτικής.
	policy.TimeValidity = ""
	return nil
}

// validatePolicy εκτελεί business validation πέρα από JSON parse.
// Αποτρέπει corrupt policies on-chain.
func validatePolicy(p *models.EligibilityPolicy) error {
	if p.Version == "" {
		return fmt.Errorf("policy version is required")
	}

	if !kapPeriodPattern.MatchString(p.KapPeriod) {
		return fmt.Errorf("kapPeriod is required and must match YYYY-YYYY (π.χ. 2023-2027)")
	}

	if p.EffectiveDate == "" || p.ExpiryDate == "" {
		return fmt.Errorf("effectiveDate and expiryDate are required (RFC3339)")
	}
	effective, err := time.Parse(time.RFC3339, p.EffectiveDate)
	if err != nil {
		return fmt.Errorf("invalid effectiveDate (expected RFC3339): %w", err)
	}
	expiry, err := time.Parse(time.RFC3339, p.ExpiryDate)
	if err != nil {
		return fmt.Errorf("invalid expiryDate (expected RFC3339): %w", err)
	}
	if !effective.Before(expiry) {
		return fmt.Errorf("effectiveDate must be before expiryDate")
	}

	if p.Eligibility.MinHectares < 0 {
		return fmt.Errorf("eligibility.minHectares must be >= 0")
	}
	if p.Eligibility.MaxHectares > 0 && p.Eligibility.MaxHectares <= p.Eligibility.MinHectares {
		return fmt.Errorf("eligibility.maxHectares must be greater than minHectares")
	}
	if p.Eligibility.MinAge < 0 {
		return fmt.Errorf("eligibility.minAge must be >= 0")
	}
	// ΛΠ-08: το κατώφλι οφειλής είναι ο κανόνας που ΑΠΟΡΡΙΠΤΕΙ αγρότες — η ΑΑΔΕ τον
	// διαβάζει από εδώ και συγκρίνει με το πραγματικό χρέος. Αρνητικό κατώφλι θα
	// σήμαινε «κάθε οφειλή, ακόμη και μηδενική, αποκλείει», δηλαδή καθολικός
	// αποκλεισμός από ένα τυπογραφικό λάθος. Και επειδή το ledger δεν σβήνει, η λάθος
	// τιμή θα έμενε καταγεγραμμένη για πάντα.
	if p.Eligibility.MaxDebtEuros < 0 {
		return fmt.Errorf("eligibility.maxDebtEuros must be >= 0 (0 ή απόν = κανένα κατώφλι οφειλής)")
	}
	if len(p.Eligibility.AllowedFarmerCategories) == 0 {
		return fmt.Errorf("eligibility.allowedFarmerCategories must not be empty")
	}
	for _, cat := range p.Eligibility.AllowedFarmerCategories {
		if models.FarmerCategory(cat) != models.FarmerProfessional && models.FarmerCategory(cat) != models.FarmerYoung {
			return fmt.Errorf("invalid farmer category %q (expected PROFESSIONAL or YOUNG)", cat)
		}
	}

	if len(p.PenaltyRules) == 0 {
		return fmt.Errorf("penaltyRules must not be empty")
	}
	var prev float64 = -1
	for i, rule := range p.PenaltyRules {
		if rule.MaxDiffPercent <= prev {
			return fmt.Errorf("penaltyRules[%d].maxDiffPercent (%f) must be strictly greater than previous (%f) — rules must be sorted ascending", i, rule.MaxDiffPercent, prev)
		}
		if rule.PenaltyFactor != -1 && (rule.PenaltyFactor < 0 || rule.PenaltyFactor > 1) {
			return fmt.Errorf("penaltyRules[%d].penaltyFactor must be in [0,1] or -1 for exclusion, got %f", i, rule.PenaltyFactor)
		}
		prev = rule.MaxDiffPercent
	}

	if len(p.PaymentSchemes) == 0 {
		return fmt.Errorf("paymentSchemes must not be empty")
	}

	if p.YoungFarmerBonus.BonusFactor < 0 {
		return fmt.Errorf("youngFarmerBonus.bonusFactor must be >= 0")
	}
	// ΛΠ-09: το ανώτατο ηλικιακό όριο νέου γεωργού. 0/απόν σημαίνει «καμία ρητή τιμή —
	// ισχύει η ενσωματωμένη προεπιλογή του entitlement-chaincode», γι' αυτό ελέγχεται
	// μόνο όταν έχει τεθεί.
	if p.YoungFarmerBonus.MaxAge < 0 {
		return fmt.Errorf("youngFarmerBonus.maxAge must be >= 0 (0 ή απόν = ενσωματωμένη προεπιλογή)")
	}
	// Δύο ηλικιακά όρια που δεν τέμνονται κάνουν την κατηγορία ΝΕΟΣ ΓΕΩΡΓΟΣ αδύνατη:
	// καμία χρονιά γέννησης δεν ικανοποιεί ταυτόχρονα «τουλάχιστον minAge» και «το πολύ
	// maxAge». Η εγγραφή θα αποτύγχανε για κάθε υποψήφιο, με μήνυμα που θα έδειχνε προς
	// τον αγρότη αντί προς την πολιτική που τον απέκλεισε.
	if p.YoungFarmerBonus.MaxAge > 0 && p.YoungFarmerBonus.MaxAge <= p.Eligibility.MinAge {
		return fmt.Errorf(
			"youngFarmerBonus.maxAge (%d) must be greater than eligibility.minAge (%d) — αλλιώς καμία ηλικία δεν είναι έγκυρη για την κατηγορία YOUNG",
			p.YoungFarmerBonus.MaxAge, p.Eligibility.MinAge)
	}
	if p.EntitlementRules.BaseValuePerHectare < 0 {
		return fmt.Errorf("entitlementRules.baseValuePerHectare must be >= 0")
	}
	if p.EntitlementRules.YoungFarmerBonusFactor < 0 {
		return fmt.Errorf("entitlementRules.youngFarmerBonusFactor must be >= 0")
	}
	if p.EntitlementRules.MaxEntitlementsPerFarmer < 0 {
		return fmt.Errorf("entitlementRules.maxEntitlementsPerFarmer must be >= 0")
	}
	if p.Escalation.ThresholdEuros < 0 {
		return fmt.Errorf("escalation.thresholdEuros must be >= 0")
	}

	return nil
}
