package chaincodes_test

import (
	"strings"
	"testing"

	"OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/policy-chaincode/contracts"
)

// Τα δύο additive πεδία της πολιτικής (eligibility.maxDebtEuros, youngFarmerBonus.maxAge)
// ήταν τα μόνα που η validatePolicy δεν κοίταζε καθόλου, ενώ ελέγχει αυστηρά κάθε παλιό
// πεδίο. Το κενό είναι ουσιαστικό και όχι τυπικό:
//
//   - maxDebtEuros είναι ο κανόνας που ΑΠΟΡΡΙΠΤΕΙ αγρότες (η ΑΑΔΕ τον διαβάζει και τον
//     συγκρίνει με το πραγματικό χρέος). Αρνητικό κατώφλι = «κάθε οφειλή αποκλείει»,
//     δηλαδή καθολικός αποκλεισμός από ένα τυπογραφικό.
//   - maxAge κάτω από το minAge κάνει την κατηγορία YOUNG μαθηματικά αδύνατη: καμία
//     χρονιά γέννησης δεν ικανοποιεί ταυτόχρονα τα δύο όρια.
//
// Και στις δύο περιπτώσεις η λάθος τιμή θα γραφόταν στο ledger — που δεν σβήνει.

// TestValidatePolicy_MaxDebtEuros το κατώφλι οφειλής δεν γίνεται ποτέ αρνητικό.
func TestValidatePolicy_MaxDebtEuros(t *testing.T) {
	c := &contracts.PolicyContract{}

	t.Run("αρνητικό απορρίπτεται", func(t *testing.T) {
		p := basePolicy("CAP-2026-v1")
		p.Eligibility.MaxDebtEuros = -1
		err := c.CreatePolicy(newCtx("OpekepeMSP"), marshal(t, p))
		if err == nil || !strings.Contains(err.Error(), "maxDebtEuros must be >= 0") {
			t.Fatalf("CreatePolicy() error = %v, want substring %q", err, "maxDebtEuros must be >= 0")
		}
	})

	t.Run("θετικό γίνεται δεκτό και αποθηκεύεται", func(t *testing.T) {
		ctx := newCtx("OpekepeMSP")
		p := basePolicy("CAP-2026-v1")
		p.Eligibility.MaxDebtEuros = 5000
		if err := c.CreatePolicy(ctx, marshal(t, p)); err != nil {
			t.Fatalf("CreatePolicy() unexpected error: %v", err)
		}
		got, err := c.GetActivePolicy(ctx)
		if err != nil {
			t.Fatalf("GetActivePolicy() unexpected error: %v", err)
		}
		if got.Eligibility.MaxDebtEuros != 5000 {
			t.Errorf("maxDebtEuros = %v, want 5000", got.Eligibility.MaxDebtEuros)
		}
	})

	t.Run("μηδέν/απόν γίνεται δεκτό — σημαίνει κανένα κατώφλι", func(t *testing.T) {
		p := basePolicy("CAP-2026-v1") // δεν ορίζει καθόλου MaxDebtEuros
		if err := c.CreatePolicy(newCtx("OpekepeMSP"), marshal(t, p)); err != nil {
			t.Fatalf("CreatePolicy() without maxDebtEuros: %v", err)
		}
	})
}

// TestValidatePolicy_YoungFarmerMaxAge το ηλικιακό όριο νέου γεωργού πρέπει να αφήνει
// τουλάχιστον μία έγκυρη χρονιά γέννησης.
func TestValidatePolicy_YoungFarmerMaxAge(t *testing.T) {
	c := &contracts.PolicyContract{}

	t.Run("αρνητικό απορρίπτεται", func(t *testing.T) {
		p := basePolicy("CAP-2026-v1")
		p.YoungFarmerBonus.MaxAge = -1
		err := c.CreatePolicy(newCtx("OpekepeMSP"), marshal(t, p))
		if err == nil || !strings.Contains(err.Error(), "maxAge must be >= 0") {
			t.Fatalf("CreatePolicy() error = %v, want substring %q", err, "maxAge must be >= 0")
		}
	})

	t.Run("ίσο ή μικρότερο από minAge απορρίπτεται", func(t *testing.T) {
		for _, maxAge := range []int{18, 17} { // minAge του fixture = 18
			p := basePolicy("CAP-2026-v1")
			p.YoungFarmerBonus.MaxAge = maxAge
			err := c.CreatePolicy(newCtx("OpekepeMSP"), marshal(t, p))
			if err == nil || !strings.Contains(err.Error(), "must be greater than eligibility.minAge") {
				t.Fatalf("maxAge=%d error = %v, want substring %q", maxAge, err, "must be greater than eligibility.minAge")
			}
		}
	})

	t.Run("έγκυρο όριο γίνεται δεκτό και αποθηκεύεται", func(t *testing.T) {
		ctx := newCtx("OpekepeMSP")
		p := basePolicy("CAP-2026-v1")
		p.YoungFarmerBonus.MaxAge = 40
		if err := c.CreatePolicy(ctx, marshal(t, p)); err != nil {
			t.Fatalf("CreatePolicy() unexpected error: %v", err)
		}
		got, err := c.GetActivePolicy(ctx)
		if err != nil {
			t.Fatalf("GetActivePolicy() unexpected error: %v", err)
		}
		if got.YoungFarmerBonus.MaxAge != 40 {
			t.Errorf("maxAge = %d, want 40", got.YoungFarmerBonus.MaxAge)
		}
	})

	t.Run("μηδέν/απόν γίνεται δεκτό — ισχύει η προεπιλογή του chaincode", func(t *testing.T) {
		p := basePolicy("CAP-2026-v1") // δεν ορίζει καθόλου MaxAge
		if err := c.CreatePolicy(newCtx("OpekepeMSP"), marshal(t, p)); err != nil {
			t.Fatalf("CreatePolicy() without maxAge: %v", err)
		}
	})
}

// TestValidatePolicy_UnchangedFieldsStillValidated τα νέα όρια δεν αντικαθιστούν κανέναν
// προϋπάρχοντα έλεγχο — η ίδια πολιτική εξακολουθεί να κόβεται για τους παλιούς λόγους.
func TestValidatePolicy_UnchangedFieldsStillValidated(t *testing.T) {
	c := &contracts.PolicyContract{}
	cases := []struct {
		name string
		mut  func(*models.EligibilityPolicy)
		want string
	}{
		{"minHectares αρνητικό", func(p *models.EligibilityPolicy) { p.Eligibility.MinHectares = -1 }, "minHectares must be >= 0"},
		{"minAge αρνητικό", func(p *models.EligibilityPolicy) { p.Eligibility.MinAge = -1 }, "minAge must be >= 0"},
		{"καμία κατηγορία", func(p *models.EligibilityPolicy) { p.Eligibility.AllowedFarmerCategories = nil }, "must not be empty"},
		{"κενά penaltyRules", func(p *models.EligibilityPolicy) { p.PenaltyRules = nil }, "penaltyRules must not be empty"},
		{"bonusFactor αρνητικό", func(p *models.EligibilityPolicy) { p.YoungFarmerBonus.BonusFactor = -1 }, "bonusFactor must be >= 0"},
		{"escalation αρνητικό", func(p *models.EligibilityPolicy) { p.Escalation.ThresholdEuros = -1 }, "thresholdEuros must be >= 0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := basePolicy("CAP-2026-v1")
			tc.mut(&p)
			err := c.CreatePolicy(newCtx("OpekepeMSP"), marshal(t, p))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
