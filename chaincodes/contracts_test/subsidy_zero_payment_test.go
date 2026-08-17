package chaincodes_test

import (
	"strings"
	"testing"

	"OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// ΛΠ-13 — «ΕΓΚΡΙΘΗΚΕ» ΓΙΑ ΜΗΔΕΝ ΕΥΡΩ.
//
// Η κλίμακα ποινών έχει δύο ΔΙΑΦΟΡΕΤΙΚΟΥΣ τρόπους να καταλήξει στο μηδέν:
//
//	απόκλιση 20–50%  → penaltyFactor  1,0  → ποινή 100%, ΧΩΡΙΣ αποκλεισμό
//	απόκλιση >50%    → penaltyFactor −1,0  → πλήρης αποκλεισμός
//
// Ο δεύτερος τερμάτιζε την αίτηση αμέσως. Ο πρώτος όμως άφηνε Excluded = false, οπότε
// η αίτηση συνέχιζε ΟΛΟΚΛΗΡΗ τη διαδρομή: έγκριση → εντολή πληρωμής → εκτέλεση από την
// Τράπεζα, για ποσό μηδέν. Αποτέλεσμα: αγρότης που βλέπει «Εγκρίθηκε» και περιμένει
// χρήματα που δεν θα έρθουν, και ένα έμβασμα 0 € καταγεγραμμένο ως πραγματική πληρωμή.
//
// Η διόρθωση τερματίζει τη μηδενική αίτηση ως απορριφθείσα, ΚΡΑΤΩΝΤΑΣ τα δύο κλιμάκια
// διακριτά στο audit trail με ξεχωριστούς κωδικούς.

// penaltyScaleWithFullBand η κλίμακα της ενεργής ΚΑΠ, που έχει βαθμίδα «ποινή 100%
// χωρίς αποκλεισμό» — το κοινό fixture δεν την έχει.
func penaltyScaleWithFullBand() []models.PenaltyRule {
	return []models.PenaltyRule{
		{MaxDiffPercent: 0.03, PenaltyFactor: 0},
		{MaxDiffPercent: 0.2, PenaltyFactor: 0.5},
		{MaxDiffPercent: 0.5, PenaltyFactor: 1},
		{MaxDiffPercent: 1, PenaltyFactor: -1},
	}
}

// TestAssessEligibility_ZeroPayableIsRejected η ποινή που απορροφά ολόκληρο το ποσό
// τερματίζει την αίτηση αντί να την περνά για έγκριση.
func TestAssessEligibility_ZeroPayableIsRejected(t *testing.T) {
	policy := schemePolicy()
	policy.PenaltyRules = penaltyScaleWithFullBand()

	// Απόκλιση 22% → κλιμάκιο «ποινή 100%», ΧΩΡΙΣ αποκλεισμό.
	got := assessWithPolicy(t, policy, 24.4, 20,
		[]string{"BISS", "CRISS"}, []string{"BISS", "CRISS"}, entitlements20, "", "")

	if got.FinalAmount != 0 {
		t.Fatalf("FinalAmount = %.2f, want 0", got.FinalAmount)
	}
	if !got.Excluded {
		t.Error("Excluded = false — μηδενικό πληρωτέο δεν προχωράει ως εγκεκριμένη αίτηση")
	}
	if got.ExclusionCode != submodels.RejectionFullyPenalised {
		t.Errorf("ExclusionCode = %q, want %q", got.ExclusionCode, submodels.RejectionFullyPenalised)
	}
	// Το κλιμάκιο μένει ορατό: ο ελεγκτής πρέπει να ξεχωρίζει «ποινή που απορρόφησε το
	// ποσό» από «αποκλεισμό λόγω απόκλισης» — αλλάζει τι μπορεί να κάνει ο αγρότης.
	if got.PenaltyFraction != 1 {
		t.Errorf("PenaltyFraction = %.2f, want 1", got.PenaltyFraction)
	}
}

// TestAssessEligibility_ExclusionKeepsItsOwnCode ο αποκλεισμός >50% διατηρεί τον ΔΙΚΟ
// του κωδικό — τα δύο μονοπάτια δεν συγχωνεύονται.
func TestAssessEligibility_ExclusionKeepsItsOwnCode(t *testing.T) {
	policy := schemePolicy()
	policy.PenaltyRules = penaltyScaleWithFullBand()

	// Απόκλιση 60% → πλήρης αποκλεισμός.
	got := assessWithPolicy(t, policy, 32, 20,
		[]string{"BISS"}, []string{"BISS"}, entitlements20, "", "")

	if !got.Excluded || got.FinalAmount != 0 {
		t.Fatalf("excluded=%v amount=%.2f, want true/0", got.Excluded, got.FinalAmount)
	}
	if got.ExclusionCode != submodels.RejectionExcluded {
		t.Errorf("ExclusionCode = %q, want %q — ο αποκλεισμός δεν είναι «ποινή που απορρόφησε το ποσό»",
			got.ExclusionCode, submodels.RejectionExcluded)
	}
}

// TestAssessEligibility_PositiveAmountUnaffected μια κανονική αίτηση με ποινή 50%
// εξακολουθεί να εγκρίνεται — ο έλεγχος πιάνει ΜΟΝΟ το μηδέν.
func TestAssessEligibility_PositiveAmountUnaffected(t *testing.T) {
	policy := schemePolicy()
	policy.PenaltyRules = penaltyScaleWithFullBand()

	// Απόκλιση 4% → ποινή 50%, απομένει πραγματικό ποσό.
	got := assessWithPolicy(t, policy, 20.8, 20,
		[]string{"BISS", "CRISS"}, []string{"BISS", "CRISS"}, entitlements20, "", "")

	if got.Excluded {
		t.Fatalf("Excluded = true (%s) — αίτηση με θετικό ποσό δεν απορρίπτεται", got.ExclusionCode)
	}
	if got.FinalAmount <= 0 {
		t.Errorf("FinalAmount = %.2f, want > 0", got.FinalAmount)
	}
	if got.PenaltyFraction != 0.5 {
		t.Errorf("PenaltyFraction = %.2f, want 0.5", got.PenaltyFraction)
	}
}

// TestIssuePaymentOrder_RejectsZeroAmount η δεύτερη γραμμή άμυνας: ακόμη κι αν μια
// μηδενική έγκριση υπάρχει ήδη στο ledger (γραμμένη πριν τη διόρθωση — το ledger δεν
// ξαναϋπολογίζει), καμία εντολή πληρωμής δεν εκδίδεται.
func TestIssuePaymentOrder_RejectsZeroAmount(t *testing.T) {
	ctx, stub := ctxStub("OpekepeMSP")
	appID := "APP-ZERO"

	// Αίτηση σε κατάσταση APPROVED με απόφαση μηδενικού ποσού — ακριβώς ό,τι άφηνε
	// πίσω της η παλιά συμπεριφορά.
	app := submodels.SubsidyApplication{
		DocType: "subsidy_application", ApplicationID: appID, FarmerID: "800000001",
		SubmissionYear: 2026, Status: submodels.AppApproved,
	}
	stub.State[submodels.PrefixApplication+"::"+appID] = []byte(toJSON(t, app))
	stub.State[submodels.PrefixDecision+"::"+appID] = []byte(toJSON(t, submodels.ApprovalDecision{
		DocType: "approval_decision", DecisionID: appID, ApplicationID: appID,
		FarmerID: "800000001", Decision: "APPROVED", ApprovedAmount: 0,
	}))
	stub.State[submodels.PrefixEligibility+"::"+appID] = []byte(toJSON(t, submodels.EligibilityAssessment{
		DocType: "eligibility_assessment", AssessmentID: appID, ApplicationID: appID,
		FarmerID: "800000001", FinalAmount: 0,
	}))

	err := (&contracts.PaymentContract{}).IssuePaymentOrder(ctx, appID)
	if err == nil {
		t.Fatal("IssuePaymentOrder() = nil, want error — δεν εκδίδεται εντολή για 0 €")
	}
	if !strings.Contains(err.Error(), "zero amount") {
		t.Errorf("error = %v, want substring %q", err, "zero amount")
	}
	if stub.State[submodels.PrefixPaymentOrder+"::"+appID] != nil {
		t.Error("γράφτηκε PAYMENT_ORDER για μηδενικό ποσό")
	}
}
