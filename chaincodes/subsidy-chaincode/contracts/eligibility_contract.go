package contracts

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/hyperledger/fabric-chaincode-go/v2/pkg/statebased"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
	sharedmodels "OPEKEPE-HLF/chaincode/models"
)

// EligibilityContract αξιολογεί επιλεξιμότητα αγρότη και υπολογίζει ποσό ενίσχυσης.
// Endorsement: OPEKEPE (+Ministry αν escalation — διαχειρίζεται από την endorsement policy του network).
type EligibilityContract struct {
	contractapi.Contract
}

// AssessEligibility αξιολογεί αν ο αγρότης πληροί τα κριτήρια ΚΑΠ.
// Βήματα:
//  1. Διαβάζει application + validations
//  2. Cross-chaincode call → entitlement-chaincode για active entitlements
//  3. Cross-chaincode call → policy-chaincode για active policy
//  4. Εφαρμόζει KAP penalty rules → υπολογίζει BES
//  5. Αποθηκεύει ELIGIBILITY::{applicationId}
//  6. Εκπέμπει ELIGIBILITY_ASSESSED event
//
// State: ELIGIBILITY::{applicationId}
// Event: ELIGIBILITY_ASSESSED
func (c *EligibilityContract) AssessEligibility(ctx contractapi.TransactionContextInterface, applicationID string) (*models.EligibilityAssessment, error) {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return nil, fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return nil, fmt.Errorf("only OpekepeMSP can assess eligibility, got %s", mspID)
	}
	if applicationID == "" {
		return nil, fmt.Errorf("applicationId is required")
	}

	app, appKey, err := getApplication(ctx, applicationID)
	if err != nil {
		return nil, err
	}
	if app.Status != models.AppValidationComplete {
		return nil, fmt.Errorf("application %s must be VALIDATION_COMPLETE for eligibility assessment, got %s", applicationID, app.Status)
	}

	taxVal, err := getTaxValidation(ctx, applicationID)
	if err != nil {
		return nil, err
	}
	if taxVal == nil {
		return nil, fmt.Errorf("tax validation not found for application %s", applicationID)
	}

	landVal, err := getLandValidation(ctx, applicationID)
	if err != nil {
		return nil, err
	}
	if landVal == nil {
		return nil, fmt.Errorf("land validation not found for application %s", applicationID)
	}

	// Cross-chaincode call → policy-chaincode
	policy, err := getActivePolicy(ctx)
	if err != nil {
		return nil, err
	}

	// Cross-chaincode call → entitlement-chaincode
	entSummary, err := getEntitlementSummary(ctx, app.FarmerID, app.KAPPeriod)
	if err != nil {
		return nil, err
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	// ΛΠ-04 — το έτος της συναλλαγής, για τον επανέλεγχο ηλικίας του νέου γεωργού
	// στο βήμα 9. Από το ίδιο (ντετερμινιστικό) timestamp με το `now`.
	currentYear, err := yearFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	assessment := &models.EligibilityAssessment{
		DocType:       "eligibility_assessment",
		AssessmentID:  applicationID,
		ApplicationID: applicationID,
		FarmerID:      app.FarmerID,
		PolicyVersion: policy.Version,
		DeclaredHa:    app.TotalDeclaredHa,
		ValidatedHa:   landVal.ValidatedHa,
		AssessedBy:    mspID,
		AssessedAt:    now,
	}

	// ── Αξιολόγηση επιλεξιμότητας ────────────────────────────────────────────

	// 1. Φορολογικός έλεγχος: αν REJECTED → exclusion
	if taxVal.Status == models.VerificationRejected {
		return c.excludeAndStore(ctx, app, appKey, assessment, policy,
			models.RejectionTaxNonCompliant, "farmer is not tax compliant")
	}

	// 2. Έλεγχος γης: αν REJECTED → exclusion
	if landVal.Status == models.VerificationRejected {
		return c.excludeAndStore(ctx, app, appKey, assessment, policy,
			models.RejectionLandIneligible, "declared land parcels are not eligible")
	}

	// 3. ΛΠ-09 — κάτω όριο έκτασης της πολιτικής.
	//
	// Ο έλεγχος μπαίνει ΠΡΙΝ από τα δικαιώματα επίτηδες. Μέχρι τώρα το όριο επιβαλλόταν
	// κατά λάθος και με λάθος τιμή: τα δικαιώματα είναι ακέραια (1 δικαίωμα ανά εκτάριο),
	// οπότε όποιος δήλωνε κάτω από 1 ha έπαιρνε μηδέν δικαιώματα και αποκλειόταν στο
	// βήμα 4 με την αιτιολογία «δεν υπάρχουν δικαιώματα». Το πραγματικό κατώφλι ήταν
	// δηλαδή 1 ha αντί για το 0,5 ha της πολιτικής, και ο λόγος που έβλεπε ο αγρότης ήταν
	// παραπλανητικός. Εδώ ο αποκλεισμός γίνεται ρητός, με το όριο της πολιτικής και με τη
	// σωστή αιτιολογία.
	basisHa := math.Min(app.TotalDeclaredHa, landVal.ValidatedHa)
	// Γράφεται εδώ ώστε ένας αποκλεισμός σε αυτό ή στο επόμενο βήμα να φέρει το πραγματικό
	// νούμερο και όχι μηδέν — η πύλη το χρειάζεται για να πει «έχετε X, χρειάζονται Y».
	assessment.EligibleHa = basisHa
	if policy.Eligibility.MinHectares > 0 && basisHa < policy.Eligibility.MinHectares {
		return c.excludeAndStore(ctx, app, appKey, assessment, policy,
			models.RejectionBelowMinArea,
			fmt.Sprintf("eligible area %.2f ha is below the policy minimum of %.2f ha",
				basisHa, policy.Eligibility.MinHectares))
	}

	// 4. Δικαιώματα: αν δεν υπάρχουν → exclusion
	if entSummary == nil || entSummary.ActiveCount == 0 {
		return c.excludeAndStore(ctx, app, appKey, assessment, policy,
			models.RejectionNoEntitlements, "farmer has no active entitlements for this KAP period")
	}

	assessment.ActiveEntitlements = entSummary.ActiveCount
	assessment.EntitlementValue = entitlementValuePerHa(entSummary)

	// 5. ΛΠ-09 — άνω όριο έκτασης: πλαφόν, όχι αποκλεισμός.
	//
	// Ο αγρότης πληρώνεται μέχρι το όριο της πολιτικής αντί να χάνει τα πάντα, ίδια
	// συμπεριφορά με κάθε άλλο ανώτατο όριο της ΚΑΠ (maxHectares/maxPaymentEuros ανά
	// καθεστώς, όριο δικαιωμάτων). Σημ.: σήμερα το maxEntitlementsPerFarmer κόβει
	// νωρίτερα (500 < 1000), οπότε το πλαφόν αυτό είναι το εξωτερικό — θα ενεργοποιηθεί
	// αν κάποτε αλλάξει η σχέση των δύο ορίων.
	if policy.Eligibility.MaxHectares > 0 && basisHa > policy.Eligibility.MaxHectares {
		assessment.CappedByMaxHectares = true
		basisHa = policy.Eligibility.MaxHectares
	}

	// 6. Βάση εκταρίων = min(declared, validated), με πλαφόν τα ενεργά δικαιώματα
	// (1 entitlement = 1 ha). Αυτή είναι η έκταση που θα πληρωνόταν ΧΩΡΙΣ ποινή.
	activeHa := float64(entSummary.ActiveCount)
	grossHa := math.Min(basisHa, activeHa)
	assessment.EligibleHa = grossHa

	// 7. Penalty logic (από policy.PenaltyRules)
	diffPct := hectareDiffPct(app.TotalDeclaredHa, landVal.ValidatedHa)
	assessment.HectareDiffPct = diffPct
	penaltyFrac, excluded := applyPenaltyRules(policy, diffPct)
	assessment.PenaltyFraction = penaltyFrac

	if excluded {
		return c.excludeAndStore(ctx, app, appKey, assessment, policy,
			models.RejectionExcluded,
			fmt.Sprintf("area difference %.1f%% exceeds maximum allowed threshold", diffPct*100))
	}

	// 8. BES calculation
	//
	// Η ποινή εφαρμόζεται στη ΒΑΣΗ ΕΚΤΑΡΙΩΝ και μόνο μετά μπαίνει το πλαφόν των ενεργών
	// δικαιωμάτων — ποτέ το αντίστροφο. Ο λόγος: το entitlement-chaincode έχει ήδη κόψει
	// τον αριθμό των δικαιωμάτων με την ΙΔΙΑ ποινή για την ΙΔΙΑ υπερ-δήλωση
	// (ApproveNationalAllocation). Αν κόβαμε πρώτα στα δικαιώματα και μετά
	// ξαναπολλαπλασιάζαμε με (1−ποινή), ο αγρότης θα τιμωρούνταν δύο φορές για το ίδιο
	// γεγονός: 20 ha με απόκλιση 4% → 10 δικαιώματα → 2.100 € → ξανά ×0,5 → 1.050 €.
	//
	// Με τη σωστή σειρά το min() είναι ταυτοδύναμο: όταν η ίδια ποινή έχει ήδη περάσει
	// στα δικαιώματα, τα δύο μεγέθη συμπίπτουν και η μείωση μετράει μία φορά. Όταν όμως
	// η υπερ-δήλωση γίνεται ΜΟΝΟ στην ΕΑΕ (τα δικαιώματα είχαν δηλωθεί σωστά), η ποινή
	// εξακολουθεί να εφαρμόζεται κανονικά — δεν ανοίγει κερκόπορτα ατιμωρησίας.
	eligibleHa := math.Min(basisHa*(1-penaltyFrac), activeHa)
	assessment.EligibleHa = eligibleHa

	// Η διαφορά grossHa−eligibleHa είναι ακριβώς η μείωση που επιβάλλει ΑΥΤΟ το στάδιο,
	// ώστε να ισχύει πάντα η ταυτότητα net = gross − penalty.
	grossAmount := grossHa * assessment.EntitlementValue
	netAmount := eligibleHa * assessment.EntitlementValue
	penaltyAmount := grossAmount - netAmount

	assessment.GrossAmount = grossAmount
	assessment.PenaltyAmount = penaltyAmount
	assessment.NetEligibleAmount = netAmount

	// 9. Young farmer supplement (CIS-YF, Καν. (ΕΕ) 2021/2115 άρ. 30)
	//
	// Απαιτούνται ΚΑΙ ΤΑ ΔΥΟ: η ΑΑΔΕ να επιβεβαιώνει την ιδιότητα, ΚΑΙ το μητρώο να έχει
	// τον αγρότη καταχωρημένο ως νέο γεωργό με σύνδεσμο πτυχίου. Παλαιότερα αρκούσε μόνο
	// η κατηγορία της ΑΑΔΕ, οπότε αγρότης καταχωρημένος ως επαγγελματίας —που δεν έδωσε
	// ποτέ πτυχίο και δεν τον έλεγξε ποτέ άνθρωπος— έπαιρνε την προσαύξηση 25%.
	//
	// Η αναζήτηση στο μητρώο γίνεται ΜΕΣΑ στη συνθήκη: η διαδρομή του επαγγελματία δεν
	// αποκτά καμία νέα cross-chaincode κλήση ούτε νέα αιτία αποτυχίας. Ο έλεγχος είναι
	// αυστηρά πιο περιοριστικός — δεν μπορεί να δημιουργήσει καμία νέα πληρωμή.
	//
	// Γνωστή συνέπεια: αν οι δύο αρχές διαφωνούν (ΑΑΔΕ «επαγγελματίας» ενώ το μητρώο λέει
	// «νέος γεωργός»), η προσαύξηση δεν δίνεται. Σε πραγματική διαφωνία αρχών η αναστολή
	// είναι το ορθό — η διαφορά επιλύεται διοικητικά, όχι με σιωπηλή πληρωμή.
	var supplement float64
	if taxVal.ConfirmedCategory == sharedmodels.FarmerYoung && policy.YoungFarmerBonus.BonusFactor > 0 {
		reg, err := getFarmerRegistration(ctx, app.FarmerID)
		if err != nil {
			return nil, err
		}
		// ΛΠ-04 — η ηλικία επανελέγχεται ΕΔΩ, σε κάθε αξιολόγηση, όχι μόνο κατά την
		// εγγραφή στο μητρώο. Η κατηγορία ΝΕΟΣ ΓΕΩΡΓΟΣ δεν λήγει ποτέ από μόνη της:
		// όποιος γράφτηκε στα 39 συνέχιζε να εισπράττει την προσαύξηση 25% και δεκαετίες
		// αργότερα, επειδή κανείς δεν ξαναρωτούσε πόσων ετών είναι.
		//
		// Το έτος έρχεται από το transaction timestamp (ίδιο για κάθε endorser) και ΠΟΤΕ
		// από time.Now(): δύο peers εκατέρωθεν μιας αλλαγής έτους θα υπολόγιζαν
		// διαφορετική ηλικία για την ίδια αίτηση και το endorsement θα αποτύγχανε.
		ageOK, exceeded := youngFarmerAgeEligible(reg.BirthYear, currentYear, policy)
		assessment.YoungFarmerAgeExceeded = exceeded

		if reg.Category == string(sharedmodels.FarmerYoung) && reg.DegreeIPFS != "" && ageOK {
			maxHa := policy.YoungFarmerBonus.MaxHectares
			bonusHa := eligibleHa
			if maxHa > 0 && bonusHa > maxHa {
				bonusHa = maxHa
			}
			supplement = bonusHa * assessment.EntitlementValue * policy.YoungFarmerBonus.BonusFactor
			assessment.YoungFarmerSupplement = supplement
		}
	}

	// 10. Έλεγχος συμβατότητας προγράμματος–αγροτεμαχίου. Κρατάμε μόνο τα καθεστώτα που
	// η Περιφέρεια πιστοποίησε ως επιλέξιμα σε ≥1 αγροτεμάχιο του αγρότη· τα υπόλοιπα
	// αφαιρούνται (μερική έγκριση) και καταγράφονται ώστε να ενημερωθεί ο αγρότης.
	eligibleSchemes, ineligibleSchemes := filterSchemesByParcelEligibility(app.RequestedSchemes, landVal.CertifiedSchemes)
	assessment.IneligibleSchemes = ineligibleSchemes

	// 11. Συμπληρωματικές ενισχύσεις των υπόλοιπων καθεστώτων της policy (CRISS,
	// οικολογικά, συνδεδεμένες, ΑΝΓ, βιολογικά). Κάθε ένα πληρώνει τη δική του
	// τιμή ανά εκτάριο με τα δικά του όρια — δεν είναι πλέον διακοσμητικό (ΛΠ-06).
	supplements, supplementsTotal := buildSchemeSupplements(eligibleSchemes, policy, eligibleHa)
	assessment.SchemeSupplementTotal = supplementsTotal

	// 12. Ανάλυση + τελικό ποσό. Το FinalAmount είναι εξ ορισμού το άθροισμα της
	// ανάλυσης, ώστε ο αγρότης να μπορεί πάντα να επαληθεύσει τι πλήρωσε τι.
	assessment.SchemeAmounts = buildSchemeBreakdown(netAmount, supplement, supplements)
	finalAmount := sumAmounts(assessment.SchemeAmounts)
	assessment.FinalAmount = finalAmount

	// 13. ΛΠ-13 — μηδενικό πληρωτέο δεν προχωράει ως «εγκεκριμένη» αίτηση.
	//
	// Η ποινή του κλιμακίου 20–50% είναι 100%: δεν αποκλείει (penaltyFactor = 1,0, όχι
	// −1), οπότε η αξιολόγηση συνέχιζε κανονικά με Excluded = false και FinalAmount = 0.
	// Η αίτηση περνούσε τότε ΟΛΟΚΛΗΡΗ τη διαδρομή — έγκριση, εντολή πληρωμής, εκτέλεση
	// από την Τράπεζα — για ποσό μηδέν: μια «εγκεκριμένη» αίτηση που δεν πληρώνει
	// τίποτα, ένα έμβασμα 0 € στο μητρώο, και ένας αγρότης που βλέπει «Εγκρίθηκε» και
	// περιμένει χρήματα που δεν θα έρθουν ποτέ.
	//
	// Ο τερματισμός γίνεται ΕΔΩ και όχι με αλλαγή του penaltyFactor σε −1: τα δύο
	// κλιμάκια παραμένουν διακριτά στην πολιτική και στο audit trail (ποινή που
	// απορρόφησε το ποσό ≠ αποκλεισμός λόγω απόκλισης), απλώς καταλήγουν στην ίδια,
	// ειλικρινή έκβαση — απόρριψη με ρητή αιτία.
	//
	// Ελέγχεται το ΤΕΛΙΚΟ ποσό, μετά τα συμπληρώματα: αν κάποιο καθεστώς απέδωσε έστω
	// και ένα ευρώ, υπάρχει πραγματική πληρωμή και η αίτηση προχωράει κανονικά.
	if finalAmount <= 0 {
		return c.excludeAndStore(ctx, app, appKey, assessment, policy,
			models.RejectionFullyPenalised,
			fmt.Sprintf("penalty of %.0f%% absorbed the entire entitlement — nothing remains payable",
				penaltyFrac*100))
	}

	// Η κλιμάκωση κρίνεται πάνω στο ΠΡΑΓΜΑΤΙΚΟ πληρωτέο — άρα και οι συμπληρωματικές
	// ενισχύσεις μπορούν να σπρώξουν μια αίτηση πάνω από το όριο του Υπουργείου.
	assessment.EscalationThreshold = policy.Escalation.ThresholdEuros
	assessment.RequiresEscalation = finalAmount > policy.Escalation.ThresholdEuros && policy.Escalation.ThresholdEuros > 0

	return c.storeAndEmit(ctx, app, appKey, assessment)
}

// excludeAndStore κλείνει την αξιολόγηση με μηδενικό ποσό, καταγράφοντας ΡΗΤΑ τον λόγο.
//
// Κάθε αποκλεισμός περνά από εδώ, ώστε ο κωδικός που θα δει ο αγρότης να προέρχεται από
// το σημείο που πήρε την απόφαση και όχι από μεταγενέστερη εικασία (βλ. ExclusionCode).
func (c *EligibilityContract) excludeAndStore(
	ctx contractapi.TransactionContextInterface,
	app *models.SubsidyApplication,
	appKey string,
	assessment *models.EligibilityAssessment,
	policy *sharedmodels.EligibilityPolicy,
	code, reason string,
) (*models.EligibilityAssessment, error) {
	assessment.Excluded = true
	assessment.ExclusionCode = code
	assessment.ExclusionReason = reason
	assessment.FinalAmount = 0
	assessment.SchemeAmounts = map[string]float64{}
	assessment.EscalationThreshold = policy.Escalation.ThresholdEuros
	return c.storeAndEmit(ctx, app, appKey, assessment)
}

// storeAndEmit αποθηκεύει το EligibilityAssessment, ενημερώνει το status της αίτησης
// σε ELIGIBILITY_ASSESSED, και εκπέμπει το ELIGIBILITY_ASSESSED event.
func (c *EligibilityContract) storeAndEmit(
	ctx contractapi.TransactionContextInterface,
	app *models.SubsidyApplication,
	appKey string,
	assessment *models.EligibilityAssessment,
) (*models.EligibilityAssessment, error) {
	// Αποθήκευση ELIGIBILITY::{applicationId}
	eligKey := models.PrefixEligibility + "::" + assessment.ApplicationID
	eligBytes, err := json.Marshal(assessment)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal eligibility assessment: %w", err)
	}
	if err := ctx.GetStub().PutState(eligKey, eligBytes); err != nil {
		return nil, fmt.Errorf("failed to store eligibility assessment: %w", err)
	}

	// Ενημέρωση application
	app.EligibilityID = assessment.AssessmentID
	// Denormalize το αποτέλεσμα του υπολογισμού πάνω στην ίδια την αίτηση, ώστε τα
	// status-list queries (Τράπεζα «Εντολές Πληρωμής» / Αγρότης «Οι αιτήσεις μου»)
	// να δείχνουν το ποσό απευθείας — διαφορετικά η αίτηση δεν φέρει ποσό και το UI
	// πέφτει στο 0/«—». Πηγή αλήθειας παραμένει το EligibilityAssessment.
	app.EligibleAmount = assessment.GrossAmount
	app.PenaltyPercent = assessment.PenaltyFraction * 100
	app.NetAmount = assessment.FinalAmount
	// Η μείωση της ποινής περνάει ΑΥΘΕΝΤΙΚΑ (όχι ως αφαίρεση μικτού−καθαρού στο UI):
	// από τη στιγμή που το NetAmount περιέχει συμπληρωματικές ενισχύσεις καθεστώτων,
	// η αφαίρεση δεν αποδίδει πια τη μείωση.
	app.PenaltyAmount = assessment.PenaltyAmount
	app.SupplementAmount = round2(assessment.YoungFarmerSupplement + assessment.SchemeSupplementTotal)
	app.SchemeAmounts = assessment.SchemeAmounts
	app.IneligibleSchemes = assessment.IneligibleSchemes
	// ΛΠ-09 — τα δύο νούμερα που εξηγούν ΓΙΑΤΙ η ενίσχυση αφορά λιγότερα εκτάρια από
	// όσα δηλώθηκαν: η επιλέξιμη έκταση που τελικά μέτρησε, και αν κόπηκε στο πλαφόν.
	app.EligibleHectares = assessment.EligibleHa
	app.CappedByMaxHectares = assessment.CappedByMaxHectares
	// Η επιβεβαιωμένη από το ΛΠΙΣ έκταση, ώστε η πύλη να μπορεί να αντιπαραβάλει
	// δηλωθέντα/επιβεβαιωμένα και να εξηγήσει την υπο-δήλωση (καμία ποινή, αλλά και
	// λιγότερα χρήματα από όσα ο αγρότης δικαιούταν).
	app.ValidatedHectares = assessment.ValidatedHa
	app.YoungFarmerAgeExceeded = assessment.YoungFarmerAgeExceeded
	if err := updateAppStatus(ctx, app, appKey, models.AppEligibilityAssessed, assessment.AssessedAt); err != nil {
		return nil, err
	}

	// Escalation enforcement: αν η αίτηση απαιτεί κλιμάκωση, "κλειδώνουμε" το
	// APPLICATION::{applicationId} με key-level (state-based) endorsement
	// AND(OpekepeMSP, MinistryMSP). Έτσι το επόμενο write στο application key
	// (δηλ. το FinalizeApprovalDecision που το μεταφέρει σε APPROVED/REJECTED)
	// γίνεται έγκυρο ΜΟΝΟ αν υπογράψουν ΚΑΙ οι δύο orgs. Το ξεκλείδωμα γίνεται
	// μέσα στο FinalizeApprovalDecision. Σημείωση: το SBE επιβάλλεται μόνο σε
	// κλειδιά που ΥΠΑΡΧΟΥΝ — γι' αυτό κλειδώνουμε το application key (υπάρχει),
	// όχι το DECISION key (δημιουργείται αργότερα).
	if assessment.RequiresEscalation {
		if err := setKeyEndorsementAND(ctx, appKey); err != nil {
			return nil, err
		}
	}

	payload, _ := json.Marshal(models.EligibilityAssessedPayload{
		ApplicationID:      assessment.ApplicationID,
		FarmerID:           assessment.FarmerID,
		FinalAmount:        assessment.FinalAmount,
		Excluded:           assessment.Excluded,
		RequiresEscalation: assessment.RequiresEscalation,
	})
	if err := ctx.GetStub().SetEvent(models.EventEligibilityAssessed, payload); err != nil {
		return nil, err
	}

	return assessment, nil
}

// setKeyEndorsementAND ορίζει key-level (state-based) endorsement policy
// AND(OpekepeMSP, MinistryMSP) στο δοσμένο κλειδί.
//
// Σημείωση Fabric: το SBE επιβάλλεται μόνο σε κλειδιά που ΥΠΑΡΧΟΥΝ ήδη. Η μεταβολή
// του validation parameter επικυρώνεται με το ΤΡΕΧΟΝ policy του κλειδιού (εδώ ακόμη
// chaincode-level OR), οπότε η AssessEligibility (OPEKEPE) επιτρέπεται να το θέσει.
// Από εκεί κι έπειτα κάθε write στο κλειδί απαιτεί AND(OpekepeMSP, MinistryMSP).
func setKeyEndorsementAND(ctx contractapi.TransactionContextInterface, key string) error {
	ep, err := statebased.NewStateEP(nil)
	if err != nil {
		return fmt.Errorf("failed to create state endorsement policy: %w", err)
	}
	if err := ep.AddOrgs(statebased.RoleTypePeer, "OpekepeMSP", "MinistryMSP"); err != nil {
		return fmt.Errorf("failed to add orgs to endorsement policy: %w", err)
	}
	epBytes, err := ep.Policy()
	if err != nil {
		return fmt.Errorf("failed to marshal endorsement policy: %w", err)
	}
	if err := ctx.GetStub().SetStateValidationParameter(key, epBytes); err != nil {
		return fmt.Errorf("failed to set state-based endorsement on %s: %w", key, err)
	}
	return nil
}

// CalculateEligibleAmount επιστρέφει το FinalAmount από αποθηκευμένο EligibilityAssessment.
// Καλείται αφού ολοκληρωθεί το AssessEligibility. Query-safe.
func (c *EligibilityContract) CalculateEligibleAmount(ctx contractapi.TransactionContextInterface, applicationID string) (float64, error) {
	if applicationID == "" {
		return 0, fmt.Errorf("applicationId is required")
	}

	eligKey := models.PrefixEligibility + "::" + applicationID
	bytes, err := ctx.GetStub().GetState(eligKey)
	if err != nil {
		return 0, fmt.Errorf("failed to read eligibility assessment: %w", err)
	}
	if bytes == nil {
		return 0, fmt.Errorf("eligibility assessment not found for application %s — run AssessEligibility first", applicationID)
	}

	var assessment models.EligibilityAssessment
	if err := json.Unmarshal(bytes, &assessment); err != nil {
		return 0, fmt.Errorf("failed to unmarshal eligibility assessment: %w", err)
	}
	return assessment.FinalAmount, nil
}

// filterSchemesByParcelEligibility χωρίζει τα ζητούμενα καθεστώτα σε (α) όσα η
// Περιφέρεια πιστοποίησε ως επιλέξιμα σε τουλάχιστον ένα αγροτεμάχιο του αγρότη και
// (β) όσα σε κανένα (ασύμβατα με τα δηλωμένα αγροτεμάχια — π.χ. βαμβάκι σε βοσκότοπο).
//
// Τα «οριζόντια» καθεστώτα BISS (βασική εισοδηματική στήριξη) και CIS-YF (προσαύξηση
// νέου γεωργού) δεν εξαρτώνται από τη χρήση γης και διατηρούνται πάντα. Fail-open: αν
// κανένα validated αγροτεμάχιο δεν φέρει πληροφορία επιλέξιμων καθεστώτων, δεν
// αφαιρείται τίποτα — δεν υπάρχει βάση για να κριθεί συμβατότητα.
func filterSchemesByParcelEligibility(requested, certifiedList []string) (eligible, ineligible []string) {
	certified := map[string]bool{}
	for _, s := range certifiedList {
		certified[s] = true
	}
	if len(certified) == 0 {
		return requested, nil
	}
	for _, s := range requested {
		if s == "BISS" || s == "CIS-YF" || certified[s] {
			eligible = append(eligible, s)
		} else {
			ineligible = append(ineligible, s)
		}
	}
	return eligible, ineligible
}

// Καθεστώτα που ΔΕΝ πληρώνονται ως συμπληρωματική ενίσχυση, γιατί το ποσό τους
// υπολογίζεται αλλού και θα διπλομετρούσε:
//   - BISS: είναι η βάση (eligibleHa × αξία δικαιώματος) — βλ. NetEligibleAmount
//   - CIS-YF: είναι η προσαύξηση νέου γεωργού — υπολογίζεται από το youngFarmerBonus
//     της policy (0,25 / 90 ha), που παραμένει η αυθεντική πηγή· τα δικά του πεδία
//     bonusFactor/maxHectares/maxPaymentEuros μένουν σκόπιμα ανενεργά (ΛΠ-11).
func isBaseScheme(scheme string) bool {
	return scheme == "BISS" || scheme == "CIS-YF"
}

// buildSchemeSupplements υπολογίζει, για κάθε καθεστώς πέρα από τη βάση, τη ΔΙΚΗ ΤΟΥ
// συμπληρωματική ενίσχυση από τους κανόνες της ενεργής policy:
//
//	εκτάρια = maxHectares > 0 ? min(eligibleHa, maxHectares) : eligibleHa
//	ποσό    = min(εκτάρια × baseValuePerHectare, maxPaymentEuros)   // το πλαφόν μόνο αν > 0
//
// Τα εκτάρια είναι τα eligibleHa, δηλαδή ΕΧΟΥΝ ΗΔΗ περάσει και την ποινή υπερ-δήλωσης
// και το πλαφόν των ενεργών δικαιωμάτων. Άρα η ποινή μετράει μία φορά (καμία δεύτερη
// μείωση), και σε ποινή 100% ή αποκλεισμό όλα τα συμπληρώματα βγαίνουν αυτόματα 0.
//
// Καθεστώς που δεν υπάρχει στην policy, ή που δεν ορίζει τιμή ανά εκτάριο, αγνοείται.
// Επιστρέφει τα στρογγυλοποιημένα ποσά και το ακριβές άθροισμά τους.
func buildSchemeSupplements(schemes []string, policy *sharedmodels.EligibilityPolicy, eligibleHa float64) (map[string]float64, float64) {
	result := map[string]float64{}
	total := 0.0
	if eligibleHa <= 0 {
		return result, 0
	}
	for _, scheme := range schemes {
		if isBaseScheme(scheme) {
			continue
		}
		ps, ok := policy.PaymentSchemes[scheme]
		if !ok || ps.BaseValuePerHectare <= 0 {
			continue
		}
		ha := eligibleHa
		if ps.MaxHectares > 0 && ha > ps.MaxHectares {
			ha = ps.MaxHectares
		}
		amount := ha * ps.BaseValuePerHectare
		if ps.MaxPaymentEuros > 0 && amount > ps.MaxPaymentEuros {
			amount = ps.MaxPaymentEuros
		}
		amount = round2(amount)
		if amount <= 0 {
			continue
		}
		result[scheme] = amount
		total += amount
	}
	return result, round2(total)
}

// buildSchemeBreakdown συνθέτει την ανάλυση του πληρωτέου ανά καθεστώς. Το άθροισμα
// των τιμών ΕΙΝΑΙ το τελικό ποσό (βλ. sumAmounts) — γι' αυτό η στρογγυλοποίηση γίνεται
// εδώ, πριν το άθροισμα, και όχι μετά.
//
// Η βάση καταγράφεται στο "BISS" ακόμη κι αν ο αγρότης δεν το δήλωσε ρητά: η βασική
// εισοδηματική στήριξη πληρώνεται πάνω στα ενεργά δικαιώματα ανεξάρτητα από τη λίστα
// καθεστώτων (αμετάβλητη συμπεριφορά) και το BISS είναι το καθεστώς που την περιγράφει.
func buildSchemeBreakdown(netBase, youngSupplement float64, supplements map[string]float64) map[string]float64 {
	result := map[string]float64{}
	if v := round2(netBase); v > 0 {
		result["BISS"] = v
	}
	if v := round2(youngSupplement); v > 0 {
		result["CIS-YF"] = v
	}
	for scheme, amount := range supplements {
		if amount > 0 {
			result[scheme] = amount
		}
	}
	return result
}

// sumAmounts αθροίζει την ανάλυση σε τελικό ποσό.
func sumAmounts(amounts map[string]float64) float64 {
	total := 0.0
	for _, v := range amounts {
		total += v
	}
	return round2(total)
}

// round2 στρογγυλοποιεί σε λεπτά του ευρώ.
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
