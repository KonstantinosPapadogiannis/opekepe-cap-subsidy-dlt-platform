package chaincodes_test

import (
	"encoding/json"
	"testing"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// ΥΠΟ-ΔΗΛΩΣΗ: ο αγρότης δηλώνει ΛΙΓΟΤΕΡΑ εκτάρια από όσα του αναγνωρίζει το ΛΠΙΣ.
//
// Δεν είναι παράβαση. Ο Καν. (ΕΕ) 640/2014 άρ. 19 τιμωρεί τη δήλωση έκτασης που ΔΕΝ
// υπάρχει — όχι το αντίστροφο. Ο αγρότης που ζητά λιγότερα από όσα δικαιούται δεν
// αφαιρεί τίποτα από το ταμείο· απλώς παίρνει λιγότερα.
//
// Το subsidy-chaincode υπολόγιζε όμως την απόκλιση με απόλυτη τιμή, οπότε η υπο-δήλωση
// έμπαινε στα ΙΔΙΑ κλιμάκια ποινής με την υπερ-δήλωση: 20 ha δηλωμένα έναντι 30
// αναγνωρισμένων έβγαζαν «απόκλιση 33%» → ποινή 100%, και 20 έναντι 45 → «απόκλιση 56%»
// → ΠΛΗΡΗΣ ΑΠΟΚΛΕΙΣΜΟΣ. Το entitlement-chaincode έκανε ήδη τον σωστό, κατευθυντικό
// υπολογισμό — άρα ο ΙΔΙΟΣ κανόνας policy.PenaltyRules έκρινε διαφορετικά στα δικαιώματα
// και στην ΕΑΕ.
//
// Δεν το είχε πιάσει καμία δοκιμή επειδή κανένα σπαρμένο σενάριο δεν υπο-δηλώνει: και τα
// 44 σενάρια ποινής δηλώνουν ΠΑΝΩ από το ΛΠΙΣ.

// TestAssessEligibility_UnderDeclarationIsNotPenalised η υπο-δήλωση δεν επισύρει ποινή,
// σε κανένα μέγεθος — ούτε καν εκεί όπου η ίδια απόλυτη απόκλιση θα σήμαινε αποκλεισμό.
func TestAssessEligibility_UnderDeclarationIsNotPenalised(t *testing.T) {
	cases := []struct {
		name        string
		declared    float64
		validated   float64
		wantEligHa  float64
		wantAmount  float64
		oldBehavior string
	}{
		{
			name: "ήπια υπο-δήλωση 10%", declared: 18, validated: 20,
			wantEligHa: 18, wantAmount: 2700,
			oldBehavior: "απόκλιση 10% → ποινή 50% → 1350 €",
		},
		{
			name: "υπο-δήλωση 33% — παλιά ποινή 100%", declared: 20, validated: 30,
			wantEligHa: 20, wantAmount: 3000,
			oldBehavior: "απόκλιση 33% → ποινή 100% → 0 €",
		},
		{
			name: "υπο-δήλωση 56% — παλιά ΠΛΗΡΗΣ ΑΠΟΚΛΕΙΣΜΟΣ", declared: 20, validated: 45,
			wantEligHa: 20, wantAmount: 3000,
			oldBehavior: "απόκλιση 56% → excluded → 0 € και απόρριψη",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 50 ενεργά δικαιώματα ώστε το πλαφόν δικαιωμάτων να μην κόβει ποτέ — έτσι
			// ό,τι διαφορά προκύψει οφείλεται αποκλειστικά στην ποινή.
			base, stub, appID := seedAssessableApp(t, tc.declared, tc.validated,
				submodels.VerificationApproved, submodels.VerificationApproved)
			crossChaincode(t, stub, `{"totalCount":50,"activeCount":50,"totalValue":7500}`) // 150 €/ha

			got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
			if err != nil {
				t.Fatalf("AssessEligibility(): %v", err)
			}
			if got.HectareDiffPct != 0 {
				t.Errorf("HectareDiffPct = %.4f, want 0 — η υπο-δήλωση δεν είναι απόκλιση προς τιμωρία", got.HectareDiffPct)
			}
			if got.PenaltyFraction != 0 || got.PenaltyAmount != 0 {
				t.Errorf("penalty = %.2f/%.2f, want 0/0 (παλιά συμπεριφορά: %s)", got.PenaltyFraction, got.PenaltyAmount, tc.oldBehavior)
			}
			if got.Excluded {
				t.Errorf("Excluded = true (%s) — η υπο-δήλωση δεν αποκλείει ποτέ", got.ExclusionCode)
			}
			// Πληρώνεται για όσα ΔΗΛΩΣΕ, όχι για όσα του αναγνωρίστηκαν: min(declared, validated).
			if got.EligibleHa != tc.wantEligHa {
				t.Errorf("EligibleHa = %.2f, want %.2f (τα δηλωθέντα)", got.EligibleHa, tc.wantEligHa)
			}
			if got.FinalAmount != tc.wantAmount {
				t.Errorf("FinalAmount = %.2f, want %.2f (παλιά: %s)", got.FinalAmount, tc.wantAmount, tc.oldBehavior)
			}
		})
	}
}

// TestAssessEligibility_OverDeclarationUnchanged η υπερ-δήλωση τιμωρείται ΑΚΡΙΒΩΣ όπως
// πριν — η διόρθωση δεν άνοιξε καμία κερκόπορτα ατιμωρησίας.
func TestAssessEligibility_OverDeclarationUnchanged(t *testing.T) {
	// Κλιμάκια του fixture (basePolicy): ≤3% → καμία · ≤20% → 50% · ≤100% → αποκλεισμός.
	// Σκόπιμα ΤΡΙΑ, όχι τα τέσσερα της ενεργής cap-2026-v1 — τα tests κλειδώνουν τη
	// συμπεριφορά της συνάρτησης, όχι τα νούμερα μιας συγκεκριμένης πολιτικής.
	cases := []struct {
		name            string
		declared        float64
		validated       float64
		wantPenaltyFrac float64
		wantExcluded    bool
	}{
		{"εντός ανοχής 1%", 20.2, 20, 0, false},
		{"απόκλιση 4% → ποινή 50%", 20.8, 20, 0.5, false},
		{"απόκλιση 25% → αποκλεισμός", 25, 20, 1.0, true},
		{"απόκλιση 60% → αποκλεισμός", 32, 20, 1.0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base, stub, appID := seedAssessableApp(t, tc.declared, tc.validated,
				submodels.VerificationApproved, submodels.VerificationApproved)
			crossChaincode(t, stub, `{"totalCount":50,"activeCount":50,"totalValue":7500}`)

			got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
			if err != nil {
				t.Fatalf("AssessEligibility(): %v", err)
			}
			if got.PenaltyFraction != tc.wantPenaltyFrac {
				t.Errorf("PenaltyFraction = %.2f, want %.2f", got.PenaltyFraction, tc.wantPenaltyFrac)
			}
			if got.Excluded != tc.wantExcluded {
				t.Errorf("Excluded = %v, want %v", got.Excluded, tc.wantExcluded)
			}
		})
	}
}

// TestAssessEligibility_ValidatedHectaresDenormalised η επιβεβαιωμένη έκταση περνά στην
// ίδια την αίτηση, ώστε η πύλη του αγρότη να μπορεί να εξηγήσει την υπο-δήλωση αντί να
// δείχνει ένα μικρότερο ποσό χωρίς αιτία.
func TestAssessEligibility_ValidatedHectaresDenormalised(t *testing.T) {
	base, stub, appID := seedAssessableApp(t, 18, 20,
		submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":50,"activeCount":50,"totalValue":7500}`)

	if _, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID); err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}

	var app submodels.SubsidyApplication
	if err := json.Unmarshal(stub.State[submodels.PrefixApplication+"::"+appID], &app); err != nil {
		t.Fatalf("unmarshal stored application: %v", err)
	}
	if app.ValidatedHectares != 20 {
		t.Errorf("app.ValidatedHectares = %.2f, want 20", app.ValidatedHectares)
	}
	if app.TotalDeclaredHa != 18 {
		t.Errorf("app.TotalDeclaredHa = %.2f, want 18 (αμετάβλητο)", app.TotalDeclaredHa)
	}
}
