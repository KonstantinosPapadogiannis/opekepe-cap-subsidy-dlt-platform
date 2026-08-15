package chaincodes_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// ΛΠ-04 — Η ΠΡΟΣΑΥΞΗΣΗ ΝΕΟΥ ΓΕΩΡΓΟΥ ΔΕΝ ΕΛΗΓΕ ΠΟΤΕ.
//
// Το ηλικιακό όριο ελεγχόταν ΜΟΝΟ κατά την εγγραφή στο μητρώο (RegisterFarmer). Η
// κατηγορία όμως είναι μόνιμη: όποιος γράφτηκε στα 39 συνέχιζε να εισπράττει το +25%
// στα 45, στα 60, επ' αόριστον — η αξιολόγηση ρωτούσε «είναι νέος γεωργός;» και «έχει
// πτυχίο;», ποτέ «πόσων ετών είναι σήμερα;».
//
// Στο ανώτατο όριο των 90 εκταρίων αυτό είναι 4.725 € τον χρόνο σε κάποιον που δεν το
// δικαιούται πλέον.
//
// Το mock ξεκινά στο 2026-01-01, οπότε currentYear = 2026 εκτός αν το test το αλλάξει.

const youngSupplement = 146.25 // 3.9 ha × 150 €/ha × 0.25 — κάτω από το πλαφόν 25 ha

func youngFarmerJSON(birthYear int) string {
	return fmt.Sprintf(`{"category":"YOUNG","degreeIpfs":"QmDiplomaCID","birthYear":%d}`, birthYear)
}

// TestAssessEligibility_YoungFarmerAgeLimit η ηλικία κρίνεται σε ΚΑΘΕ αξιολόγηση.
func TestAssessEligibility_YoungFarmerAgeLimit(t *testing.T) {
	cases := []struct {
		name        string
		birthYear   int
		wantSuppl   float64
		wantExceed  bool
		explanation string
	}{
		{
			name: "36 ετών — άνετα εντός ορίου", birthYear: 1990,
			wantSuppl: youngSupplement, wantExceed: false,
		},
		{
			name: "40 ετών — ΑΚΡΙΒΩΣ στο όριο, δικαιούται", birthYear: 1986,
			wantSuppl: youngSupplement, wantExceed: false,
			explanation: "το όριο είναι «έως 40», όχι «κάτω από 40»",
		},
		{
			name: "41 ετών — μόλις εκτός, χάνει την προσαύξηση", birthYear: 1985,
			wantSuppl: 0, wantExceed: true,
			explanation: "παλιά: εισέπραττε κανονικά το +25%",
		},
		{
			name: "60 ετών — γράφτηκε νέος πριν από δεκαετίες", birthYear: 1966,
			wantSuppl: 0, wantExceed: true,
			explanation: "η ακραία περίπτωση που έκανε το κενό ορατό",
		},
		{
			name: "άγνωστο έτος γέννησης — καμία αλλαγή συμπεριφοράς", birthYear: 0,
			wantSuppl: youngSupplement, wantExceed: false,
			explanation: "fail-open: το πεδίο λείπει σε rolling deploy, δεν στερούμε ποσό",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base, stub, appID := seedAssessableAppAs(t, 4, 3.9,
				submodels.VerificationApproved, submodels.VerificationApproved, submodels.FarmerYoung)
			crossChaincodeWithFarmer(t, stub,
				`{"totalCount":100,"activeCount":100,"totalValue":15000}`, youngFarmerJSON(tc.birthYear))

			got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
			if err != nil {
				t.Fatalf("AssessEligibility(): %v", err)
			}
			if got.YoungFarmerSupplement != tc.wantSuppl {
				t.Errorf("YoungFarmerSupplement = %.2f, want %.2f (%s)", got.YoungFarmerSupplement, tc.wantSuppl, tc.explanation)
			}
			if got.YoungFarmerAgeExceeded != tc.wantExceed {
				t.Errorf("YoungFarmerAgeExceeded = %v, want %v", got.YoungFarmerAgeExceeded, tc.wantExceed)
			}
			// Η στέρηση της προσαύξησης ΔΕΝ απορρίπτει ποτέ την αίτηση: ο αγρότης
			// εισπράττει κανονικά τη βασική ενίσχυση που δικαιούται ως επαγγελματίας.
			if got.Excluded || got.FinalAmount <= 0 {
				t.Errorf("assessment = excluded %v / amount %.2f, want not-excluded & positive",
					got.Excluded, got.FinalAmount)
			}
		})
	}
}

// TestAssessEligibility_YoungFarmerSupplementExpiresOverTime ο ΙΔΙΟΣ αγρότης, με τα ΙΔΙΑ
// στοιχεία μητρώου, παύει να δικαιούται την προσαύξηση όταν περάσει η χρονιά. Αυτό
// ακριβώς ήταν αδύνατο πριν: η κατηγορία δεν λήγει, άρα ούτε η προσαύξηση.
func TestAssessEligibility_YoungFarmerSupplementExpiresOverTime(t *testing.T) {
	const birthYear = 1986 // 40 ετών το 2026, 41 το 2027

	for _, tc := range []struct {
		year      int
		wantSuppl float64
	}{
		{2026, youngSupplement}, // 40 ετών — δικαιούται
		{2027, 0},               // 41 ετών — δεν δικαιούται πλέον
	} {
		t.Run(fmt.Sprintf("έτος %d", tc.year), func(t *testing.T) {
			base, stub, appID := seedAssessableAppAs(t, 4, 3.9,
				submodels.VerificationApproved, submodels.VerificationApproved, submodels.FarmerYoung)
			crossChaincodeWithFarmer(t, stub,
				`{"totalCount":100,"activeCount":100,"totalValue":15000}`, youngFarmerJSON(birthYear))
			// Ο χρόνος της συναλλαγής είναι η μόνη μεταβλητή που αλλάζει.
			stub.SetTimestamp(time.Date(tc.year, 6, 1, 0, 0, 0, 0, time.UTC))

			got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
			if err != nil {
				t.Fatalf("AssessEligibility(): %v", err)
			}
			if got.YoungFarmerSupplement != tc.wantSuppl {
				t.Errorf("έτος %d: supplement = %.2f, want %.2f", tc.year, got.YoungFarmerSupplement, tc.wantSuppl)
			}
		})
	}
}

// TestAssessEligibility_YoungFarmerAgeFromPolicy το όριο διαβάζεται από την ΠΟΛΙΤΙΚΗ, όχι
// από σταθερά του κώδικα — ο ΟΠΕΚΕΠΕ μπορεί να το αλλάξει και ο έλεγχος ακολουθεί.
func TestAssessEligibility_YoungFarmerAgeFromPolicy(t *testing.T) {
	const birthYear = 1990 // 36 ετών το 2026

	for _, tc := range []struct {
		name      string
		maxAge    int
		wantSuppl float64
	}{
		{"όριο 40 (προεπιλογή) — 36 ετών δικαιούται", 40, youngSupplement},
		{"όριο 35 — ο ΙΔΙΟΣ αγρότης δεν δικαιούται", 35, 0},
		{"όριο 45 — δικαιούται άνετα", 45, youngSupplement},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, stub, appID := seedAssessableAppAs(t, 4, 3.9,
				submodels.VerificationApproved, submodels.VerificationApproved, submodels.FarmerYoung)

			policy := basePolicy("CAP-2026-v1")
			policy.YoungFarmerBonus.MaxAge = tc.maxAge
			crossChaincodeWithPolicy(t, stub, policy,
				`{"totalCount":100,"activeCount":100,"totalValue":15000}`, youngFarmerJSON(birthYear))

			got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
			if err != nil {
				t.Fatalf("AssessEligibility(): %v", err)
			}
			if got.YoungFarmerSupplement != tc.wantSuppl {
				t.Errorf("maxAge=%d: supplement = %.2f, want %.2f", tc.maxAge, got.YoungFarmerSupplement, tc.wantSuppl)
			}
		})
	}
}

// TestAssessEligibility_ProfessionalUnaffectedByAgeCheck η διαδρομή του επαγγελματία δεν
// αγγίζεται: ούτε προσαύξηση έπαιρνε, ούτε σημαδεύεται ως υπερήλικας νέος γεωργός.
func TestAssessEligibility_ProfessionalUnaffectedByAgeCheck(t *testing.T) {
	base, stub, appID := seedAssessableApp(t, 4, 3.9,
		submodels.VerificationApproved, submodels.VerificationApproved) // ConfirmedCategory = PROFESSIONAL
	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if got.YoungFarmerSupplement != 0 {
		t.Errorf("YoungFarmerSupplement = %.2f, want 0", got.YoungFarmerSupplement)
	}
	if got.YoungFarmerAgeExceeded {
		t.Error("YoungFarmerAgeExceeded = true για ΕΠΑΓΓΕΛΜΑΤΙΑ — το μήνυμα ηλικίας δεν τον αφορά")
	}
}

// TestAssessEligibility_AgeExceededDenormalised η σήμανση περνά στην ίδια την αίτηση,
// ώστε η πύλη να εξηγήσει γιατί το ποσό μειώθηκε σε σχέση με πέρσι.
func TestAssessEligibility_AgeExceededDenormalised(t *testing.T) {
	base, stub, appID := seedAssessableAppAs(t, 4, 3.9,
		submodels.VerificationApproved, submodels.VerificationApproved, submodels.FarmerYoung)
	crossChaincodeWithFarmer(t, stub,
		`{"totalCount":100,"activeCount":100,"totalValue":15000}`, youngFarmerJSON(1985)) // 41 ετών

	if _, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID); err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}

	var app submodels.SubsidyApplication
	if err := unmarshalState(t, stub, submodels.PrefixApplication+"::"+appID, &app); err != nil {
		t.Fatalf("read application: %v", err)
	}
	if !app.YoungFarmerAgeExceeded {
		t.Error("app.YoungFarmerAgeExceeded = false, want true")
	}
}

// unmarshalState διαβάζει και αποσειριοποιεί ένα κλειδί του mock world state.
func unmarshalState(t *testing.T, stub *mocks.Stub, key string, out any) error {
	t.Helper()
	return json.Unmarshal(stub.State[key], out)
}

var _ = models.EligibilityPolicy{} // keeps the shared-models import honest for basePolicy
