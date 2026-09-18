// ee4_authorization_matrix_test.go — ΕΕ-4: ΡΟΛΟΙ ΚΑΙ ΕΠΙΤΡΕΠΤΕΣ ΜΕΤΑΒΑΣΕΙΣ
//
// Τα υπόλοιπα tests του πακέτου ελέγχουν σημειακά «ο λάθος φορέας απορρίπτεται
// εδώ». Αυτό το αρχείο κάνει κάτι διαφορετικό: σαρώνει ΟΛΟΚΛΗΡΗ τη διαδρομή της
// αίτησης, από την υποβολή ως την εντολή πληρωμής, δοκιμάζοντας κάθε λειτουργία
// από κάθε MSP και από κάθε κατάσταση που η ίδια η διαδρομή παράγει. Το
// αποτέλεσμα δεν είναι «πέρασε/δεν πέρασε» αλλά ένας ΜΕΤΡΗΜΕΝΟΣ πίνακας, που
// γράφεται σε artifact και τεκμηριώνει την απάντηση στο ΕΕ-4.
//
// ΤΙ ΜΠΟΡΕΙ ΝΑ ΑΠΟΔΕΙΞΕΙ ΚΑΙ ΤΙ ΟΧΙ
// ─────────────────────────────────
// Το mock stub είναι ένα map. Δεν αποτιμά endorsement policy, δεν τρέχει
// lifecycle, δεν ξέρει από οργανισμούς. Επομένως εδώ ελέγχεται ΜΟΝΟ το πρώτο
// στρώμα: οι έλεγχοι ταυτότητας που κάνει ο ίδιος ο κώδικας του συμβολαίου μέσω
// GetClientIdentity().GetMSPID(), και οι έλεγχοι κατάστασης πάνω στο ledger.
//
// Το δεύτερο στρώμα — η endorsement policy του Fabric — ΔΕΝ ελέγχεται εδώ και
// δεν θα μπορούσε. Τεκμηριώνεται χωριστά, από τον πραγματικό ορισμό του
// chaincode στο ζωντανό dev κανάλι (tests/research/ee4-endorsement-inventory.sh).
//
// Η διάκριση δεν είναι λεπτολογία. Υπάρχει τουλάχιστον μία λειτουργία εγγραφής
// (IssueEntitlements) που ΔΕΝ έχει κανέναν έλεγχο MSP στον κώδικα και στηρίζεται
// αποκλειστικά στο δεύτερο στρώμα. Η σάρωση τη βρίσκει και την καταγράφει ως
// κενό, αντί να την παρουσιάσει ως εγγύηση.
package chaincodes_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	subcontracts "OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// Οι επτά οργανισμοί του καναλιού, με τη σειρά του deploy/topology.conf.
var ee4AllMSPs = []string{
	"OpekepeMSP", "AADEMSP", "RegionalMSP", "MinistryMSP",
	"BankMSP", "EUObserverMSP", "FarmersMSP",
}

// ee4Outcome ταξινομεί το τι επέστρεψε η κλήση. Η ταξινόμηση γίνεται από το
// μήνυμα σφάλματος του ίδιου του συμβολαίου, όχι από πρόβλεψη του test.
const (
	outAccepted   = "accepted"      // η κλήση έγινε δεκτή
	outMSPGuard   = "denied-msp"    // απόρριψη από έλεγχο ταυτότητας στον κώδικα
	outStateGuard = "denied-state"  // απόρριψη από έλεγχο κατάστασης στο ledger
	outOther      = "denied-other"  // απόρριψη για άλλον λόγο (καταγράφεται αυτούσιος)
)

func ee4Classify(err error) (string, string) {
	if err == nil {
		return outAccepted, ""
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "only ") && strings.Contains(msg, "MSP"):
		return outMSPGuard, msg
	case strings.Contains(msg, "must be") || strings.Contains(msg, "status"):
		return outStateGuard, msg
	default:
		return outOther, msg
	}
}

// ── Οδήγηση της αίτησης σε κάθε κατάσταση που παράγει η πραγματική διαδρομή ────

// ee4States: οι καταστάσεις με τη σειρά που τις περνά μια αίτηση. Δεν είναι
// δήλωση — κάθε μία παράγεται εκτελώντας τα πραγματικά συμβόλαια.
var ee4States = []submodels.ApplicationStatus{
	submodels.AppSubmitted,
	submodels.AppUnderValidation,
	submodels.AppValidationComplete,
	submodels.AppEligibilityAssessed,
	submodels.AppApproved,
	submodels.AppPaymentOrdered,
	submodels.AppPaymentComplete,
	submodels.AppCancelled,
}

// ee4DriveTo χτίζει καθαρό ledger και οδηγεί μία αίτηση ως την target κατάσταση,
// εκτελώντας τα ίδια συμβόλαια που εκτελεί και η παραγωγή. Επιστρέφει και τον
// αριθμό κλήσεων που χρειάστηκαν, ώστε το artifact να δείχνει το βάθος.
func ee4DriveTo(t *testing.T, target submodels.ApplicationStatus, escalated bool) (*contractapi.TransactionContext, *mocks.Stub, string) {
	t.Helper()

	if target == submodels.AppCancelled {
		ctx, stub := ctxStub("OpekepeMSP")
		appID := registerApp(t, ctx, "800000001", 2026)
		if err := (&subcontracts.ApplicationContract{}).CancelApplication(ctx, appID, "test"); err != nil {
			t.Fatalf("driveTo CANCELLED: %v", err)
		}
		return ctx, stub, appID
	}

	if target == submodels.AppSubmitted {
		ctx, stub := ctxStub("OpekepeMSP")
		return ctx, stub, registerApp(t, ctx, "800000001", 2026)
	}

	if target == submodels.AppUnderValidation {
		ctx, stub := ctxStub("OpekepeMSP")
		appID := registerApp(t, ctx, "800000001", 2026)
		closeSubCampaign(t, ctx, 2026)
		if err := (&subcontracts.ApplicationContract{}).ValidateCompleteness(ctx, appID); err != nil {
			t.Fatalf("driveTo UNDER_VALIDATION: %v", err)
		}
		return ctx, stub, appID
	}

	// Από VALIDATION_COMPLETE και πέρα, οι ίδιοι seeders που χρησιμοποιεί όλο
	// το υπόλοιπο suite — ώστε η σάρωση να μη φτιάχνει δική της, διαφορετική
	// αλήθεια για το πώς φτάνει μια αίτηση εκεί.
	declared, validated := 4.0, 3.9
	if escalated {
		declared, validated = 50.0, 50.0
	}
	base, stub, appID := seedAssessableApp(t, declared, validated, submodels.VerificationApproved, submodels.VerificationApproved)
	if target == submodels.AppValidationComplete {
		return base, stub, appID
	}

	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)
	if _, err := (&subcontracts.EligibilityContract{}).AssessEligibility(base, appID); err != nil {
		t.Fatalf("driveTo ELIGIBILITY_ASSESSED: %v", err)
	}
	if target == submodels.AppEligibilityAssessed {
		return base, stub, appID
	}

	// Κλιμακούμενη αίτηση: η οριστικοποίηση απαιτεί πρώτα απόφαση Υπουργείου.
	if escalated {
		if err := (&subcontracts.ApprovalContract{}).RecordMinistryDecision(mustCtxFrom(base, "MinistryMSP"), appID, "APPROVED"); err != nil {
			t.Fatalf("driveTo ministry decision: %v", err)
		}
	}
	if err := (&subcontracts.ApprovalContract{}).FinalizeApprovalDecision(base, appID, "APPROVED"); err != nil {
		t.Fatalf("driveTo APPROVED: %v", err)
	}
	if target == submodels.AppApproved {
		return base, stub, appID
	}

	if err := (&subcontracts.PaymentContract{}).IssuePaymentOrder(base, appID); err != nil {
		t.Fatalf("driveTo PAYMENT_ORDERED: %v", err)
	}
	if target == submodels.AppPaymentOrdered {
		return base, stub, appID
	}

	rec := submodels.PaymentRecord{ApplicationID: appID, Status: submodels.PaymentExecuted, ExecutedAmount: 585, TransactionRef: "BANK-REF-1"}
	if err := (&subcontracts.PaymentContract{}).RecordPaymentExecution(mustCtxFrom(base, "BankMSP"), toJSON(t, rec)); err != nil {
		t.Fatalf("driveTo PAYMENT_COMPLETE: %v", err)
	}
	return base, stub, appID
}

// ── Οι λειτουργίες γραφής της διαδρομής ───────────────────────────────────────

type ee4Op struct {
	Name string
	// Chaincode στο οποίο ανήκει η λειτουργία.
	Chaincode string
	// Η κατάσταση από την οποία η λειτουργία υποτίθεται ότι εκτελείται σωστά.
	From submodels.ApplicationStatus
	// Ποιοι φορείς επιτρέπονται σύμφωνα με τον κώδικα του συμβολαίου. Είναι
	// αναμενόμενο, όχι μέτρηση: αν η σάρωση μετρήσει άλλο σύνολο, το test
	// αποτυγχάνει και το artifact καταγράφει την απόκλιση.
	ExpectAuthorized []string
	// Escalated: η λειτουργία υπάρχει μόνο σε αίτηση που ξεπερνά το όριο
	// κλιμάκωσης των 100.000 €.
	Escalated bool
	// Prepare τακτοποιεί ό,τι απαιτεί η λειτουργία πέρα από την κατάσταση της
	// αίτησης: κλείσιμο του παραθύρου υποβολής, προηγούμενες επαληθεύσεις κ.λπ.
	// Εκτελείται με τον εξουσιοδοτημένο φορέα κάθε βήματος και είναι ανεκτικό:
	// στη σάρωση μεταβάσεων πολλά βήματα ΔΕΝ γίνονται από λάθος κατάσταση, και
	// αυτό είναι μέρος του μετρούμενου φαινομένου, όχι σφάλμα του πειράματος.
	Prepare func(t *testing.T, base *contractapi.TransactionContext, stub *mocks.Stub, appID string)
	// Invoke εκτελεί τη λειτουργία με τα ελάχιστα έγκυρα ορίσματα.
	Invoke func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error
}

// ee4CloseWindow κλείνει το παράθυρο υποβολής της ΕΑΕ, που είναι προϋπόθεση για
// να ξεκινήσουν οι έλεγχοι. Ανεκτικό: αν είναι ήδη κλειστό, δεν πειράζει.
func ee4CloseWindow(t *testing.T, base *contractapi.TransactionContext, stub *mocks.Stub) {
	stub.SetTimestamp(time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC))
	_ = (&subcontracts.SubsidyCampaignContract{}).CloseSubsidyCampaign(mustCtxFrom(base, "OpekepeMSP"), 2026)
}

// ee4RecordLand καταγράφει την περιφερειακή επαλήθευση γης, που προηγείται του
// ελέγχου LPIS.
func ee4RecordLand(t *testing.T, base *contractapi.TransactionContext, appID string) {
	land := submodels.LandValidation{ApplicationID: appID, FarmerID: "800000001", Status: submodels.VerificationApproved, ValidatedHa: 3.9}
	_ = (&subcontracts.ValidationContract{}).RecordRegionalLandValidation(mustCtxFrom(base, "RegionalMSP"), toJSON(t, land))
}

func ee4Ops() []ee4Op {
	app := &subcontracts.ApplicationContract{}
	val := &subcontracts.ValidationContract{}
	elig := &subcontracts.EligibilityContract{}
	appr := &subcontracts.ApprovalContract{}
	pay := &subcontracts.PaymentContract{}

	return []ee4Op{
		{
			Name: "ApplicationContract.ValidateCompleteness", Chaincode: "subsidy-chaincode",
			From: submodels.AppSubmitted, ExpectAuthorized: []string{"OpekepeMSP"},
			Prepare: func(t *testing.T, base *contractapi.TransactionContext, stub *mocks.Stub, appID string) {
				ee4CloseWindow(t, base, stub)
			},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				return app.ValidateCompleteness(ctx, appID)
			},
		},
		{
			Name: "ValidationContract.RecordTaxValidation", Chaincode: "subsidy-chaincode",
			From: submodels.AppUnderValidation, ExpectAuthorized: []string{"AADEMSP"},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				return val.RecordTaxValidation(ctx, toJSON(t, taxValidation(appID, submodels.VerificationApproved)))
			},
		},
		{
			Name: "ValidationContract.RecordRegionalLandValidation", Chaincode: "subsidy-chaincode",
			From: submodels.AppUnderValidation, ExpectAuthorized: []string{"RegionalMSP"},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				land := submodels.LandValidation{ApplicationID: appID, FarmerID: "800000001", Status: submodels.VerificationApproved, ValidatedHa: 3.9}
				return val.RecordRegionalLandValidation(ctx, toJSON(t, land))
			},
		},
		{
			Name: "ValidationContract.RecordLPISValidation", Chaincode: "subsidy-chaincode",
			From: submodels.AppUnderValidation, ExpectAuthorized: []string{"OpekepeMSP"},
			Prepare: func(t *testing.T, base *contractapi.TransactionContext, stub *mocks.Stub, appID string) {
				ee4RecordLand(t, base, appID)
			},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				land := submodels.LandValidation{ApplicationID: appID, FarmerID: "800000001", Status: submodels.VerificationApproved, ValidatedHa: 3.9}
				return val.RecordLPISValidation(ctx, toJSON(t, land))
			},
		},
		{
			Name: "ValidationContract.CollectAuthorityValidations", Chaincode: "subsidy-chaincode",
			From: submodels.AppUnderValidation, ExpectAuthorized: []string{"OpekepeMSP"},
			Prepare: func(t *testing.T, base *contractapi.TransactionContext, stub *mocks.Stub, appID string) {
				_ = val.RecordTaxValidation(mustCtxFrom(base, "AADEMSP"), toJSON(t, taxValidation(appID, submodels.VerificationApproved)))
				ee4RecordLand(t, base, appID)
				land := submodels.LandValidation{ApplicationID: appID, FarmerID: "800000001", Status: submodels.VerificationApproved, ValidatedHa: 3.9}
				_ = val.RecordLPISValidation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, land))
			},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				return val.CollectAuthorityValidations(ctx, appID)
			},
		},
		{
			Name: "EligibilityContract.AssessEligibility", Chaincode: "subsidy-chaincode",
			From: submodels.AppValidationComplete, ExpectAuthorized: []string{"OpekepeMSP"},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)
				_, err := elig.AssessEligibility(ctx, appID)
				return err
			},
		},
		{
			Name: "ApprovalContract.RecordMinistryDecision", Chaincode: "subsidy-chaincode",
			From: submodels.AppEligibilityAssessed, ExpectAuthorized: []string{"MinistryMSP"}, Escalated: true,
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				return appr.RecordMinistryDecision(ctx, appID, "APPROVED")
			},
		},
		{
			Name: "ApprovalContract.FinalizeApprovalDecision", Chaincode: "subsidy-chaincode",
			From: submodels.AppEligibilityAssessed, ExpectAuthorized: []string{"OpekepeMSP"},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				return appr.FinalizeApprovalDecision(ctx, appID, "APPROVED")
			},
		},
		{
			Name: "PaymentContract.IssuePaymentOrder", Chaincode: "subsidy-chaincode",
			From: submodels.AppApproved, ExpectAuthorized: []string{"OpekepeMSP"},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				return pay.IssuePaymentOrder(ctx, appID)
			},
		},
		{
			Name: "PaymentContract.RecordPaymentExecution", Chaincode: "subsidy-chaincode",
			From: submodels.AppPaymentOrdered, ExpectAuthorized: []string{"BankMSP"},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				rec := submodels.PaymentRecord{ApplicationID: appID, Status: submodels.PaymentExecuted, ExecutedAmount: 585, TransactionRef: "BANK-REF-1"}
				return pay.RecordPaymentExecution(ctx, toJSON(t, rec))
			},
		},
		{
			Name: "ApplicationContract.CancelApplication", Chaincode: "subsidy-chaincode",
			From: submodels.AppSubmitted, ExpectAuthorized: []string{"OpekepeMSP"},
			Invoke: func(t *testing.T, ctx *contractapi.TransactionContext, stub *mocks.Stub, appID string) error {
				return app.CancelApplication(ctx, appID, "test")
			},
		},
	}
}

// ── Σάρωση Α: ποιος φορέας γίνεται δεκτός σε κάθε λειτουργία ──────────────────

type ee4RoleCell struct {
	Operation string `json:"operation"`
	Chaincode string `json:"chaincode"`
	FromState string `json:"fromState"`
	MSP       string `json:"msp"`
	Outcome   string `json:"outcome"`
	Message   string `json:"message,omitempty"`
}

type ee4TransCell struct {
	Operation string `json:"operation"`
	MSP       string `json:"msp"`
	FromState string `json:"fromState"`
	Outcome   string `json:"outcome"`
	Message   string `json:"message,omitempty"`
}

var (
	ee4Roles       []ee4RoleCell
	ee4Transitions []ee4TransCell
	ee4Mismatches  []string
	ee4Gaps        []map[string]string
)

func TestEE4_RoleMatrix(t *testing.T) {
	for _, op := range ee4Ops() {
		measured := []string{}
		for _, msp := range ee4AllMSPs {
			base, stub, appID := ee4DriveTo(t, op.From, op.Escalated)
			if op.Prepare != nil {
				op.Prepare(t, base, stub, appID)
			}
			err := op.Invoke(t, mustCtxFrom(base, msp), stub, appID)
			outcome, msg := ee4Classify(err)
			ee4Roles = append(ee4Roles, ee4RoleCell{op.Name, op.Chaincode, string(op.From), msp, outcome, msg})
			if outcome == outAccepted {
				measured = append(measured, msp)
			}
		}
		sort.Strings(measured)
		want := append([]string{}, op.ExpectAuthorized...)
		sort.Strings(want)
		if strings.Join(measured, ",") != strings.Join(want, ",") {
			m := fmt.Sprintf("%s: μετρήθηκαν εξουσιοδοτημένοι [%s], αναμένονταν [%s]",
				op.Name, strings.Join(measured, ","), strings.Join(want, ","))
			ee4Mismatches = append(ee4Mismatches, m)
			t.Errorf("%s", m)
		}
	}
}

// TestEE4_TransitionMatrix: για κάθε λειτουργία, από ΚΑΘΕ κατάσταση που παράγει
// η πραγματική διαδρομή, με τον εξουσιοδοτημένο φορέα. Δείχνει ότι ο ρόλος από
// μόνος του δεν αρκεί: η μετάβαση πρέπει να είναι και επιτρεπτή.
func TestEE4_TransitionMatrix(t *testing.T) {
	for _, op := range ee4Ops() {
		msp := op.ExpectAuthorized[0]
		for _, st := range ee4States {
			base, stub, appID := ee4DriveTo(t, st, op.Escalated)
			if op.Prepare != nil {
				op.Prepare(t, base, stub, appID)
			}
			err := op.Invoke(t, mustCtxFrom(base, msp), stub, appID)
			outcome, msg := ee4Classify(err)
			ee4Transitions = append(ee4Transitions, ee4TransCell{op.Name, msp, string(st), outcome, msg})

			if st == op.From && outcome != outAccepted {
				m := fmt.Sprintf("%s από %s: %s (%s) — η επιτρεπτή μετάβαση απορρίφθηκε", op.Name, st, outcome, msg)
				ee4Mismatches = append(ee4Mismatches, m)
				t.Errorf("%s", m)
			}
		}
	}
}

// TestEE4_UnguardedWritePaths εντοπίζει, με σάρωση του ίδιου του κώδικα, ποιες
// λειτουργίες γραφής ΔΕΝ κάνουν κανέναν έλεγχο MSP. Δεν είναι λίστα που
// συντηρείται με το χέρι: προκύπτει από τα αρχεία των συμβολαίων.
//
// Το εύρημα ΔΕΝ σημαίνει ότι η λειτουργία είναι ανοιχτή σε όλους — μπορεί να
// προστατεύεται από endorsement policy. Σημαίνει ότι δεν προστατεύεται από τον
// κώδικα, άρα η εγγύηση ΔΕΝ αποδεικνύεται από unit test.
func TestEE4_UnguardedWritePaths(t *testing.T) {
	roots := map[string]string{
		"subsidy-chaincode":     "../subsidy-chaincode/contracts",
		"entitlement-chaincode": "../entitlement-chaincode/contracts",
		"policy-chaincode":      "../policy-chaincode/contracts",
	}
	names := make([]string, 0, len(roots))
	for k := range roots {
		names = append(names, k)
	}
	sort.Strings(names)

	for _, cc := range names {
		files, _ := filepath.Glob(filepath.Join(roots[cc], "*.go"))
		sort.Strings(files)
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatalf("read %s: %v", f, err)
			}
			for _, fn := range splitGoFuncs(string(src)) {
				if !fn.writes || fn.name == "" {
					continue
				}
				if strings.Contains(fn.body, "GetMSPID()") {
					continue
				}
				ee4Gaps = append(ee4Gaps, map[string]string{
					"chaincode": cc,
					"file":      filepath.Base(f),
					"operation": fn.name,
					"note":      "λειτουργία γραφής χωρίς έλεγχο MSP στον κώδικα του συμβολαίου· η εξουσιοδότηση, αν υπάρχει, στηρίζεται αποκλειστικά στην endorsement policy",
				})
			}
		}
	}
	if len(ee4Gaps) == 0 {
		t.Log("καμία λειτουργία γραφής χωρίς έλεγχο MSP")
	}
	for _, g := range ee4Gaps {
		t.Logf("κενό ελέγχου στον κώδικα: %s/%s.%s", g["chaincode"], g["file"], g["operation"])
	}
}

// nowUTC δίνει τη σφραγίδα χρόνου των artifacts σε UTC.
func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

type goFunc struct {
	name   string
	body   string
	writes bool
}

// splitGoFuncs κόβει το αρχείο σε εξαγόμενες μεθόδους συμβολαίου και σημειώνει
// ποιες γράφουν στο ledger. Αρκετά απλό ώστε να είναι ελέγξιμο με το μάτι.
func splitGoFuncs(src string) []goFunc {
	var out []goFunc
	lines := strings.Split(src, "\n")
	var cur *goFunc
	for _, ln := range lines {
		if strings.HasPrefix(ln, "func (") {
			if cur != nil {
				out = append(out, *cur)
			}
			name := ""
			if i := strings.Index(ln, ") "); i >= 0 {
				rest := ln[i+2:]
				if j := strings.Index(rest, "("); j > 0 {
					name = rest[:j]
				}
			}
			if name == "" || name[0] < 'A' || name[0] > 'Z' {
				cur = nil
				continue
			}
			cur = &goFunc{name: name}
			continue
		}
		if cur == nil {
			continue
		}
		if ln == "}" { // τέλος συνάρτησης στο πρώτο επίπεδο
			out = append(out, *cur)
			cur = nil
			continue
		}
		cur.body += ln + "\n"
		if strings.Contains(ln, "PutState(") || strings.Contains(ln, "PutPrivateData(") ||
			strings.Contains(ln, "DelState(") || strings.Contains(ln, "SetStateValidationParameter(") {
			cur.writes = true
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out
}

// TestZZ_EE4_WriteArtifact τρέχει τελευταίο (αλφαβητικά μέσα στο αρχείο δεν
// εγγυάται σειρά, αλλά το go test εκτελεί τα tests με τη σειρά δήλωσης μέσα στο
// ίδιο πακέτο) και αποθηκεύει τον μετρημένο πίνακα.
func TestZZ_EE4_WriteArtifact(t *testing.T) {
	if len(ee4Roles) == 0 {
		t.Skip("η σάρωση δεν έτρεξε (φιλτραρισμένη εκτέλεση) — δεν γράφεται artifact")
	}
	host, _ := os.Hostname()
	commit := "unknown"
	if b, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
		commit = strings.TrimSpace(string(b))
	}

	accepted, denied := 0, 0
	for _, c := range ee4Roles {
		if c.Outcome == outAccepted {
			accepted++
		} else {
			denied++
		}
	}

	art := map[string]any{
		"measurement": "ΕΕ-4 — role and transition control across the application pipeline",
		"answers":     []string{"ΕΕ-4"},
		"environment": map[string]any{
			"runAt":      nowUTC(),
			"hostname":   host,
			"gitCommit":  commit,
			"command":    "go test ./chaincodes/contracts_test/ -run 'TestEE4|TestZZ_EE4'",
			"network":    "in-process mock stub — no Fabric peer, no endorsement evaluation",
			"seed":       "n/a (deterministic; the mock stub clock is set explicitly)",
			"sampleSize": len(ee4Roles) + len(ee4Transitions),
		},
		"layersCovered": map[string]string{
			"contract-code": "ΕΛΕΓΧΕΤΑΙ ΕΔΩ — GetClientIdentity().GetMSPID() guards and ledger status guards inside the contracts",
			"endorsement":   "ΔΕΝ ελέγχεται εδώ — the mock stub does not evaluate Fabric endorsement policy; see tests/research/ee4-endorsement-inventory.sh for the live definition",
		},
		"organizations":       ee4AllMSPs,
		"roleMatrix":          ee4Roles,
		"transitionMatrix":    ee4Transitions,
		"unguardedWritePaths": ee4Gaps,
		"summary": map[string]any{
			"roleProbes":       len(ee4Roles),
			"transitionProbes": len(ee4Transitions),
			"accepted":         accepted,
			"denied":           denied,
			"mismatches":       ee4Mismatches,
			"mismatchCount":    len(ee4Mismatches),
		},
	}

	dir := "../../docs/benchmarks/ee4-authorization/data"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	b, _ := json.MarshalIndent(art, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "ee4-authorization-matrix.json"), append(b, '\n'), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}

	var csv strings.Builder
	csv.WriteString("sweep,operation,chaincode,msp,fromState,outcome,message\n")
	esc := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	for _, c := range ee4Roles {
		fmt.Fprintf(&csv, "role,%s,%s,%s,%s,%s,%s\n", c.Operation, c.Chaincode, c.MSP, c.FromState, c.Outcome, esc(c.Message))
	}
	for _, c := range ee4Transitions {
		fmt.Fprintf(&csv, "transition,%s,,%s,%s,%s,%s\n", c.Operation, c.MSP, c.FromState, c.Outcome, esc(c.Message))
	}
	if err := os.WriteFile(filepath.Join(dir, "ee4-authorization-matrix.csv"), []byte(csv.String()), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	t.Logf("artifact: %s (%d role probes, %d transition probes, %d mismatches, %d unguarded write paths)",
		dir, len(ee4Roles), len(ee4Transitions), len(ee4Mismatches), len(ee4Gaps))
}
