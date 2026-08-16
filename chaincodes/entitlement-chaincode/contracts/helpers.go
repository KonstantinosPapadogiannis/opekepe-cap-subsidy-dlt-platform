package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
	sharedmodels "OPEKEPE-HLF/chaincode/models"
)

// parseRequestID splits requestId = "{farmerId}_{kapPeriod}" into components.
// ΑΦΜ (farmerId) δεν περιέχει "_", οπότε το split είναι unambiguous.
func parseRequestID(requestID string) (farmerId, kapPeriod string, err error) {
	idx := strings.Index(requestID, "_")
	if idx < 0 {
		return "", "", fmt.Errorf("invalid requestId %q: expected {farmerId}_{kapPeriod}", requestID)
	}
	return requestID[:idx], requestID[idx+1:], nil
}

// getEntitlementRequest reads and parses an EntitlementRequest from world state.
// Returns the request, its state key, and any error.
func getEntitlementRequest(ctx contractapi.TransactionContextInterface, farmerId, kapPeriod string) (*localmodels.EntitlementRequest, string, error) {
	key := localmodels.PrefixEntitlementRequest + "::" + farmerId + "::" + kapPeriod
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read request: %w", err)
	}
	if bytes == nil {
		return nil, "", fmt.Errorf("request not found for farmer %s, period %s", farmerId, kapPeriod)
	}
	var req localmodels.EntitlementRequest
	if err := json.Unmarshal(bytes, &req); err != nil {
		return nil, "", fmt.Errorf("failed to unmarshal request: %w", err)
	}
	return &req, key, nil
}

// saveRequest marshals and stores an EntitlementRequest.
func saveRequest(ctx contractapi.TransactionContextInterface, req *localmodels.EntitlementRequest, key string) error {
	bytes, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}
	if err := ctx.GetStub().PutState(key, bytes); err != nil {
		return fmt.Errorf("failed to store request: %w", err)
	}
	return nil
}

// updateRequestStatus ενημερώνει status + composite index + UpdatedAt.
func updateRequestStatus(ctx contractapi.TransactionContextInterface, req *localmodels.EntitlementRequest, reqKey string, newStatus localmodels.RequestStatus, now string) error {
	// Remove old composite index entry
	oldIdx, _ := ctx.GetStub().CreateCompositeKey(localmodels.IndexRequestByStatus,
		[]string{string(req.Status), req.KAPPeriod, req.RequestID})
	ctx.GetStub().DelState(oldIdx) //nolint:errcheck

	req.Status = newStatus
	req.UpdatedAt = now

	// Add new composite index entry
	newIdx, _ := ctx.GetStub().CreateCompositeKey(localmodels.IndexRequestByStatus,
		[]string{string(newStatus), req.KAPPeriod, req.RequestID})
	ctx.GetStub().PutState(newIdx, []byte{0x00}) //nolint:errcheck

	return saveRequest(ctx, req, reqKey)
}

// rejectionDetail επιστρέφει (κωδικός, αιτία) από όποια επαλήθευση απορρίφθηκε, ώστε ο
// λόγος να αποθηκευτεί στο ίδιο το αίτημα και να τον δει ο αγρότης. Η ΑΑΔΕ προηγείται
// (αν και οι δύο απορρίφθηκαν, εμφανίζεται πρώτα ο φορολογικός/ασφαλιστικός λόγος).
func rejectionDetail(farmerVerif *localmodels.FarmerVerification, landVerif *localmodels.LandVerification) (code, reason string) {
	if farmerVerif != nil && farmerVerif.Status == localmodels.VerificationRejected {
		return farmerVerif.RejectionCode, "Απόρριψη στον έλεγχο της ΑΑΔΕ (φορολογικά / ασφαλιστική ικανότητα)"
	}
	if landVerif != nil && landVerif.Status == localmodels.VerificationRejected {
		return landVerif.RejectionCode, "Απόρριψη στον έλεγχο αγροτεμαχίων (Περιφέρεια / ΛΠΙΣ)"
	}
	return "", ""
}

// getActivePolicy fetches the active EligibilityPolicy via cross-chaincode call to
// policy-chaincode. Each chaincode has its own world-state namespace, so a direct
// GetState("POLICY::ACTIVE") from here would always return nil.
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
		return nil, fmt.Errorf("failed to unmarshal policy from policy-chaincode: %w", err)
	}
	// ΛΠ-10: καμία απόδοση δικαιωμάτων με ληγμένη ή μη ενεργοποιημένη ακόμη πολιτική (fail-closed).
	if err := policy.TimeValidityError(); err != nil {
		return nil, err
	}
	return &policy, nil
}

// getFarmerVerification reads ENT_VERIFY::{requestId}::FARMER (nil if absent).
func getFarmerVerification(ctx contractapi.TransactionContextInterface, requestID string) (*localmodels.FarmerVerification, error) {
	key := localmodels.PrefixVerification + "::" + requestID + "::" + localmodels.VerifSuffixFarmer
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read farmer verification: %w", err)
	}
	if bytes == nil {
		return nil, nil
	}
	var v localmodels.FarmerVerification
	if err := json.Unmarshal(bytes, &v); err != nil {
		return nil, fmt.Errorf("failed to unmarshal farmer verification: %w", err)
	}
	return &v, nil
}

// getFinalLandVerification reads ENT_VERIFY::{requestId}::LAND (nil if absent).
func getFinalLandVerification(ctx contractapi.TransactionContextInterface, requestID string) (*localmodels.LandVerification, error) {
	key := localmodels.PrefixVerification + "::" + requestID + "::" + localmodels.VerifSuffixLand
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read land verification: %w", err)
	}
	if bytes == nil {
		return nil, nil
	}
	var v localmodels.LandVerification
	if err := json.Unmarshal(bytes, &v); err != nil {
		return nil, fmt.Errorf("failed to unmarshal land verification: %w", err)
	}
	return &v, nil
}

// getEntitlementCampaign reads ENT_CAMPAIGN::{kapPeriod} (nil if absent).
func getEntitlementCampaign(ctx contractapi.TransactionContextInterface, kapPeriod string) (*localmodels.EntitlementCampaign, string, error) {
	key := localmodels.PrefixEntitlementCampaign + "::" + kapPeriod
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read campaign: %w", err)
	}
	if bytes == nil {
		return nil, key, nil
	}
	var camp localmodels.EntitlementCampaign
	if err := json.Unmarshal(bytes, &camp); err != nil {
		return nil, "", fmt.Errorf("failed to unmarshal campaign: %w", err)
	}
	return &camp, key, nil
}

// requireOpenCampaign επιβάλλει ότι το παράθυρο υποβολής της περιόδου είναι ανοιχτό
// και η προθεσμία δεν έχει παρέλθει (now <= deadline). Χρησιμοποιείται από Submit/Update.
func requireOpenCampaign(ctx contractapi.TransactionContextInterface, kapPeriod, now string) error {
	camp, _, err := getEntitlementCampaign(ctx, kapPeriod)
	if err != nil {
		return err
	}
	if camp == nil {
		return fmt.Errorf("no submission campaign is open for period %s", kapPeriod)
	}
	if camp.Status != localmodels.CampaignOpen {
		return fmt.Errorf("submission period %s is %s — no new submissions or edits", kapPeriod, camp.Status)
	}
	// Time-gate: το deadline είναι η αυθεντία (ντετερμινιστικό TxTimestamp).
	if afterDeadline(now, camp.Deadline) {
		return fmt.Errorf("submission deadline for period %s has passed (%s)", kapPeriod, camp.Deadline)
	}
	return nil
}

// requireClosedCampaign επιβάλλει ότι το παράθυρο έχει κλείσει — οι επαληθεύσεις
// (ΑΑΔΕ/Περιφέρεια/ΟΠΕΚΕΠΕ-ΛΠΙΣ) τρέχουν ΜΟΝΟ μετά τη λήξη της προθεσμίας.
func requireClosedCampaign(ctx contractapi.TransactionContextInterface, kapPeriod string) error {
	camp, _, err := getEntitlementCampaign(ctx, kapPeriod)
	if err != nil {
		return err
	}
	if camp == nil {
		return fmt.Errorf("no campaign found for period %s — cannot verify before a campaign exists", kapPeriod)
	}
	if camp.Status != localmodels.CampaignClosed {
		return fmt.Errorf("submission period %s is still %s — verifications start only after the deadline closes", kapPeriod, camp.Status)
	}
	return nil
}

// afterDeadline reports whether nowRFC3339 is strictly after deadlineRFC3339.
// Αν το deadline δεν είναι έγκυρο RFC3339, θεωρείται μη-παρελθόν (fail-open στο
// parsing, fail-closed στη σύγκριση δεν έχει νόημα εδώ — το deadline γράφεται
// επικυρωμένο στο Open).
func afterDeadline(nowRFC3339, deadlineRFC3339 string) bool {
	now, err1 := time.Parse(time.RFC3339, nowRFC3339)
	dl, err2 := time.Parse(time.RFC3339, deadlineRFC3339)
	if err1 != nil || err2 != nil {
		return false
	}
	return now.After(dl)
}

// kapPeriodExpiry returns the expiry timestamp for a KAP period (e.g. "2023-2027" → "2027-12-31T23:59:59Z").
func kapPeriodExpiry(kapPeriod string) string {
	parts := strings.Split(kapPeriod, "-")
	endYear := parts[len(parts)-1]
	return endYear + "-12-31T23:59:59Z"
}

// hectareDiffPct computes the OVER-declaration percentage (declared-official)/official.
// Σκόπιμα ΚΑΤΕΥΘΥΝΤΙΚΟ, όχι απόλυτη τιμή: όταν declared <= official (καθόλου ή μερική
// δήλωση), επιστρέφει 0 — καμία απόκλιση δεν "μετράει" για ποινή. Μόνο η υπερδήλωση
// (declared > official) παράγει θετικό diffPct. Αυτό είναι σκόπιμα διαφορετικό από το
// symmetric hectareDiffPct του subsidy-chaincode: εκεί δεν παρατηρήθηκε πρόβλημα γιατί
// δεν δοκιμάστηκε ποτέ με μεγάλη υποδήλωση, αλλά εδώ θα ήταν λάθος — ένας αγρότης που
// δηλώνει π.χ. 1 από 3 αγροτεμάχια (μεγάλη αρνητική απόκλιση) δεν πρέπει να αποκλείεται
// σαν να έκανε υπερδήλωση 50%+ (βλ. Καν. (ΕΕ) 640/2014 άρ. 19 — η υποδήλωση δεν τιμωρείται).
func hectareDiffPct(declared, official float64) float64 {
	if official == 0 || declared <= official {
		return 0
	}
	return (declared - official) / official
}

// applyPenaltyRules matches diffPct against policy PenaltyRules (sorted ascending by
// MaxDiffPercent). PenaltyFactor ∈ [0,1] is the fraction deducted from the base count.
// PenaltyFactor == -1 means full exclusion. Returns (penaltyFraction, excluded).
// Ίδια λογική με το subsidy-chaincode's applyPenaltyRules — ίδιο policy.PenaltyRules
// struct (shared models), ώστε η ίδια ενεργή πολιτική να τιμωρεί την υπερδήλωση με τον
// ίδιο τρόπο και στα δύο chaincodes.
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

// ── ΛΠ-04 · η προσαύξηση νέου γεωργού λήγει ────────────────────────────────────
//
// ΚΑΘΡΕΦΤΗΣ του `youngFarmerAgeEligible` του subsidy-chaincode, ΣΚΟΠΙΜΑ ΙΔΙΟΣ:
// ίδια υπογραφή, ίδια προεπιλογή, ίδια υπέρβαση από την ενεργή πολιτική, ίδιο
// fail-open. Ο ίδιος αγρότης δεν επιτρέπεται να κρίνεται «νέος» από τη μία
// αλυσίδα και «υπερήλικας» από την άλλη — αυτή ακριβώς η ασυμφωνία ήταν το
// σφάλμα: η ΕΑΕ έκοβε την προσαύξηση στα 40, τα ΔΙΚΑΙΩΜΑΤΑ τη συνέχιζαν
// εφ' όρου ζωής, επειδή η κατηγορία ΝΕΟΣ ΓΕΩΡΓΟΣ δεν λήγει ποτέ από μόνη της.
//
// ΓΙΑΤΙ ΔΕΝ ΜΟΙΡΑΖΕΤΑΙ Ο ΚΩΔΙΚΑΣ: τα δύο chaincodes είναι ανεξάρτητα deployable
// artifacts με δικά τους go modules (βλ. `docs/22. PER-ORG CODE ISOLATION`). Μια
// κοινή συνάρτηση θα σήμαινε ότι μια αναβάθμιση του ενός επιβάλλει αναβάθμιση του
// άλλου την ίδια στιγμή — που στο Fabric είναι ξεχωριστό ψήφισμα ανά chaincode.
// Το αντίγραφο είναι συνειδητό· η ισοδυναμία επιβάλλεται με tests.
//
// FAIL-OPEN ΟΤΑΝ ΛΕΙΠΕΙ ΤΟ ΕΤΟΣ: `birthYear == 0` δεν σημαίνει «υπερήλικας», σημαίνει
// «δεν ξέρω». Το πεδίο είναι υποχρεωτικό και επικυρωμένο στην εγγραφή (βλ.
// `validateFarmer`), οπότε το μηδέν προδίδει παλιά εγγραφή από rolling deploy, όχι
// πραγματικό δεδομένο. Κρατάμε την προηγούμενη συμπεριφορά αντί να στερήσουμε
// δικαιώματα από δικαιούχο εξαιτίας πεδίου που δεν πρόλαβε να γραφτεί.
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

// getFarmerRecord διαβάζει τον αγρότη από το world state.
//
// Χρειάζεται στην κατανομή επειδή το `EntitlementRequest` κρατά ΜΟΝΟ την κατηγορία,
// όχι το έτος γέννησης — και η κατηγορία από μόνη της δεν αρκεί πια για να δοθεί
// προσαύξηση. Ίδιο μοτίβο ανάγνωσης με το `entitlement_request_contract.go`.
func getFarmerRecord(ctx contractapi.TransactionContextInterface, farmerID string) (*sharedmodels.Farmer, error) {
	bytes, err := ctx.GetStub().GetState(sharedmodels.PrefixFarmer + "::" + farmerID)
	if err != nil {
		return nil, fmt.Errorf("failed to read farmer: %w", err)
	}
	if bytes == nil {
		return nil, fmt.Errorf("farmer %s not found", farmerID)
	}
	var f sharedmodels.Farmer
	if err := json.Unmarshal(bytes, &f); err != nil {
		return nil, fmt.Errorf("failed to unmarshal farmer: %w", err)
	}
	return &f, nil
}
