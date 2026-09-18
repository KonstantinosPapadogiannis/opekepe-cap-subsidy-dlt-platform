// ee5_amount_oracle_test.go — ΕΕ-5: ΑΝΕΞΑΡΤΗΤΗ ΕΠΑΛΗΘΕΥΣΗ ΤΟΥ ΠΟΣΟΥ
//
// ΤΟ ΠΡΟΒΛΗΜΑ ΠΟΥ ΛΥΝΕΙ
// ─────────────────────
// Σε ένα σύστημα πληρωμών η αστοχία σπάνια είναι κατάρρευση. Είναι ένα ποσό που
// βγαίνει λάθος και πληρώνεται κανονικά. Τα υπόλοιπα tests του πακέτου ελέγχουν
// το ποσό συγκρίνοντάς το με αριθμούς που γράφτηκαν διαβάζοντας τον ίδιο κώδικα
// που τους παράγει — αν ο κώδικας κάνει συστηματικό λάθος, το λάθος περνά και
// στις προσδοκίες.
//
// Εδώ το ποσό ελέγχεται από ΔΕΥΤΕΡΗ, ΑΝΕΞΑΡΤΗΤΗ πηγή. Η ανεξαρτησία δεν είναι
// δήλωση· είναι τέσσερις συγκεκριμένες διαφορές:
//
//  1. ΠΗΓΗ. Ο oracle διαβάζει το γραπτό κείμενο της πολιτικής,
//     deploy/policies/cap-2026-v1.json, το ίδιο αρχείο που σπέρνεται στο δίκτυο.
//     Δεν καλεί, δεν εισάγει και δεν αντιγράφει το eligibility_contract.go.
//  2. ΤΥΠΟΙ. Δικές του δομές (capSpec), όχι το models.EligibilityPolicy της
//     παραγωγής. Αν αλλάξει το ένα, το άλλο δεν ακολουθεί σιωπηλά.
//  3. ΑΡΙΘΜΗΤΙΚΗ. Ακέραια λεπτά του ευρώ από άκρη σε άκρη. Η παραγωγή δουλεύει
//     σε float64 και στρογγυλοποιεί ανά γραμμή· ο oracle όχι.
//  4. ΣΕΙΡΑ. Κάθε καθεστώς υπολογίζεται αυτοτελώς από τον πίνακα της πολιτικής
//     και αθροίζεται στο τέλος, χωρίς την αλληλουχία βημάτων της παραγωγής.
//
// Τρίτο σκέλος: κάθε περίπτωση φέρει ΧΕΙΡΟΚΙΝΗΤΑ υπολογισμένο ποσό, με την
// αριθμητική γραμμένη στο σχόλιο. Έτσι συγκρίνονται τρία ανεξάρτητα μεγέθη —
// χειροκίνητο, oracle, chaincode. Δύο από αυτά δεν μπορούν να συμφωνήσουν κατά
// λάθος.
//
// ΤΙ ΔΕΝ ΕΙΝΑΙ
// ───────────
// Ο oracle είναι ερευνητικός μηχανισμός ελέγχου. ΔΕΝ τρέχει στην παραγωγή και
// ΔΕΝ προστατεύει καμία πληρωμή σε πραγματικό χρόνο. Ελέγχει τον υπολογισμό του
// ποσού, όχι την εκτέλεση της πληρωμής: το RecordPaymentExecution δεν συγκρίνει
// το εκτελεσθέν ποσό με το ποσό της εντολής, και αυτό παραμένει ανοιχτός
// περιορισμός (TestEE5_ExecutedAmountIsNotVerified παρακάτω το δείχνει).
package chaincodes_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// ── 1. Το γραπτό κείμενο της πολιτικής, σε δικούς μας τύπους ──────────────────

type specScheme struct {
	Name                string  `json:"name"`
	BaseValuePerHectare float64 `json:"baseValuePerHectare"`
	MaxPaymentEuros     float64 `json:"maxPaymentEuros"`
	MaxHectares         float64 `json:"maxHectares"`
}

type specPenalty struct {
	MaxDiffPercent float64 `json:"maxDiffPercent"`
	PenaltyFactor  float64 `json:"penaltyFactor"`
}

type capSpec struct {
	Version     string `json:"version"`
	Eligibility struct {
		MinHectares float64 `json:"minHectares"`
		MaxHectares float64 `json:"maxHectares"`
	} `json:"eligibility"`
	YoungFarmerBonus struct {
		BonusFactor float64 `json:"bonusFactor"`
		MaxHectares float64 `json:"maxHectares"`
	} `json:"youngFarmerBonus"`
	PenaltyRules     []specPenalty         `json:"penaltyRules"`
	PaymentSchemes   map[string]specScheme `json:"paymentSchemes"`
	EntitlementRules struct {
		BaseValuePerHectare float64 `json:"baseValuePerHectare"`
	} `json:"entitlementRules"`
	Escalation struct {
		ThresholdEuros float64 `json:"thresholdEuros"`
	} `json:"escalation"`
}

const ee5SpecPath = "../../deploy/policies/cap-2026-v1.json"

func loadCAPSpec(t *testing.T) capSpec {
	t.Helper()
	b, err := os.ReadFile(ee5SpecPath)
	if err != nil {
		t.Fatalf("δεν βρέθηκε το κείμενο της πολιτικής %s: %v", ee5SpecPath, err)
	}
	var s capSpec
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("η πολιτική δεν διαβάζεται: %v", err)
	}
	if s.Version == "" || len(s.PaymentSchemes) == 0 || len(s.PenaltyRules) == 0 {
		t.Fatalf("η πολιτική %s είναι ελλιπής", ee5SpecPath)
	}
	return s
}

// ── 2. Ο oracle ───────────────────────────────────────────────────────────────

type oracleInput struct {
	DeclaredHa      float64
	ValidatedHa     float64
	ActiveCount     int
	ValuePerHectare float64 // €/ha από τα δικαιώματα του γεωργού
	Schemes         []string
	Young           bool
}

type oracleResult struct {
	Excluded   bool
	Reason     string
	Lines      map[string]int64 // λεπτά ανά καθεστώς
	TotalCents int64
}

// euroToCents μετατρέπει ευρώ σε λεπτά με στρογγυλοποίηση στο πλησιέστερο λεπτό.
// Είναι το ΜΟΝΟ σημείο όπου ο oracle αγγίζει δεκαδικά: από εκεί και πέρα όλα τα
// ποσά είναι ακέραια, οπότε καμία πράξη δεν προσθέτει σφάλμα αναπαράστασης.
func euroToCents(v float64) int64 { return int64(math.Round(v * 100)) }

// haToCenti εκφράζει τα εκτάρια σε εκατοστά του εκταρίου και pctToBasisPoints τα
// ποσοστά της πολιτικής σε μονάδες βάσης (0,03 → 300). Και οι δύο υπάρχουν για να
// γίνεται ο έλεγχος του ορίου ποινής με ακέραιους, στη δεκαδική κλίμακα που
// χρησιμοποιεί η ίδια η πολιτική.
func haToCenti(v float64) int64        { return int64(math.Round(v * 100)) }
func pctToBasisPoints(v float64) int64 { return int64(math.Round(v * 10000)) }

// oracleAmount υπολογίζει το πληρωτέο ποσό από το γραπτό κείμενο της πολιτικής.
//
// Η σειρά είναι αυτή που περιγράφει η ίδια η πολιτική, διαβασμένη ως κείμενο:
// πρώτα ποια έκταση αναγνωρίζεται, μετά τι ποινή επισύρει η υπερδήλωση, και
// τέλος τι πληρώνει κάθε καθεστώς πάνω στην έκταση που απέμεινε.
func oracleAmount(s capSpec, in oracleInput) oracleResult {
	res := oracleResult{Lines: map[string]int64{}}

	// (α) Αναγνωρισμένη έκταση: ό,τι μικρότερο ανάμεσα σε δηλωθέν και ελεγμένο.
	basis := math.Min(in.DeclaredHa, in.ValidatedHa)
	if basis < s.Eligibility.MinHectares {
		return oracleResult{Excluded: true, Reason: "BELOW_MIN_AREA", Lines: res.Lines}
	}
	if in.ActiveCount == 0 {
		return oracleResult{Excluded: true, Reason: "NO_ENTITLEMENTS", Lines: res.Lines}
	}
	if s.Eligibility.MaxHectares > 0 && basis > s.Eligibility.MaxHectares {
		basis = s.Eligibility.MaxHectares
	}

	// (β) Ποινή υπερδήλωσης. Η υποδήλωση δεν είναι παράβαση, άρα δεν μετράει.
	//
	// Η σύγκριση γίνεται ΑΚΕΡΑΙΑ, όπως ακριβώς τη διαβάζει κανείς στο κείμενο της
	// πολιτικής: τα εκτάρια σε εκατοστά (1 ha = 100) και τα κατώφλια σε μονάδες
	// βάσης (3% = 300). Έτσι το ερώτημα «ξεπερνά η απόκλιση το 3%;» απαντιέται με
	// δεκαδική ακρίβεια και όχι με δυαδική προσέγγιση. Η επιλογή είναι σκόπιμη:
	// είναι το σημείο όπου ο oracle ΔΕΝ αντιγράφει τον τρόπο του chaincode.
	decl, val := haToCenti(in.DeclaredHa), haToCenti(in.ValidatedHa)
	var overCenti int64
	if val > 0 && decl > val {
		overCenti = decl - val
	}
	factor, matched := 0.0, false
	for _, r := range s.PenaltyRules {
		// overCenti/val <= maxDiffPercent  ⇔  overCenti*10000 <= bp(maxDiff)*val
		if val == 0 || overCenti*10000 <= pctToBasisPoints(r.MaxDiffPercent)*val {
			factor, matched = r.PenaltyFactor, true
			break
		}
	}
	if !matched || factor == -1 {
		return oracleResult{Excluded: true, Reason: "OVER_DECLARATION_EXCLUSION", Lines: res.Lines}
	}

	// (γ) Επιλέξιμη έκταση: η αναγνωρισμένη μετά την ποινή, ποτέ πάνω από τα
	// ενεργά δικαιώματα (ένα δικαίωμα ανά εκτάριο).
	eligible := math.Min(basis*(1-factor), float64(in.ActiveCount))

	// (δ) Κάθε καθεστώς αυτοτελώς, σε λεπτά.
	for _, name := range in.Schemes {
		sc, ok := s.PaymentSchemes[name]
		if !ok {
			continue
		}
		var cents int64
		switch name {
		case "BISS":
			// Η βασική στήριξη πληρώνεται με την αξία των δικαιωμάτων του
			// γεωργού, όχι με σταθερή τιμή του πίνακα.
			cents = euroToCents(eligible * in.ValuePerHectare)
		case "CIS-YF":
			if !in.Young {
				continue
			}
			ha := eligible
			if s.YoungFarmerBonus.MaxHectares > 0 {
				ha = math.Min(ha, s.YoungFarmerBonus.MaxHectares)
			}
			cents = euroToCents(ha * in.ValuePerHectare * s.YoungFarmerBonus.BonusFactor)
		default:
			ha := eligible
			if sc.MaxHectares > 0 {
				ha = math.Min(ha, sc.MaxHectares)
			}
			cents = euroToCents(ha * sc.BaseValuePerHectare)
		}
		// Το ανώτατο ποσό του καθεστώτος, όπως το γράφει η πολιτική.
		if sc.MaxPaymentEuros > 0 {
			if cap := euroToCents(sc.MaxPaymentEuros); cents > cap {
				cents = cap
			}
		}
		if cents > 0 {
			res.Lines[name] = cents
			res.TotalCents += cents
		}
	}

	if res.TotalCents <= 0 {
		return oracleResult{Excluded: true, Reason: "FULLY_PENALISED", Lines: res.Lines}
	}
	return res
}

// ── 3. Οι περιπτώσεις, με χειροκίνητη αριθμητική ──────────────────────────────

type ee5Case struct {
	Name        string
	DeclaredHa  float64
	ValidatedHa float64
	ActiveCount int
	Schemes     []string
	Young       bool
	BirthYear   int
	// HandCents: το ποσό όπως προκύπτει με το χέρι από το κείμενο της πολιτικής.
	// Η πράξη γράφεται στο Arithmetic ώστε να ελέγχεται χωρίς να τρέξει τίποτα.
	HandCents  int64
	Excluded   bool
	Arithmetic string
}

// Στα δικαιώματα του γεωργού η αξία ανά εκτάριο είναι 210 €, όση ορίζει το
// entitlementRules.baseValuePerHectare της ενεργής ΚΑΠ.
const ee5ValuePerHa = 210.0

func ee5Summary(active int) string {
	return fmt.Sprintf(`{"totalCount":%d,"activeCount":%d,"totalValue":%d}`,
		active, active, int(float64(active)*ee5ValuePerHa))
}

func ee5Cases() []ee5Case {
	return []ee5Case{
		{
			Name: "καμία απόκλιση", DeclaredHa: 10, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS"}, HandCents: 210000,
			Arithmetic: "βάση min(10;10)=10 ha· απόκλιση 0 ⇒ ποινή 0· 10 × 210 € = 2.100,00 €",
		},
		{
			Name: "όριο 3% ακριβώς — καμία ποινή", DeclaredHa: 10.3, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS"}, HandCents: 210000,
			Arithmetic: "απόκλιση (10,3−10)/10 = 3,00% ⇒ πρώτος κανόνας (≤3%) ⇒ ποινή 0· βάση min(10,3;10)=10 ha· 10 × 210 € = 2.100,00 €",
		},
		{
			Name: "μόλις πάνω από 3% — ποινή 50%", DeclaredHa: 10.4, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS"}, HandCents: 105000,
			Arithmetic: "απόκλιση 4,00% ⇒ κανόνας ≤20% ⇒ ποινή 0,5· επιλέξιμα 10 × 0,5 = 5 ha· 5 × 210 € = 1.050,00 €",
		},
		{
			Name: "όριο 20% ακριβώς — ποινή 50%", DeclaredHa: 12, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS"}, HandCents: 105000,
			Arithmetic: "απόκλιση (12−10)/10 = 20,00% ⇒ κανόνας ≤20% ⇒ ποινή 0,5· 10 × 0,5 = 5 ha· 5 × 210 € = 1.050,00 €",
		},
		{
			Name: "όριο 50% ακριβώς — ποινή 100%, μηδέν πληρωτέο", DeclaredHa: 15, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS"}, Excluded: true, HandCents: 0,
			Arithmetic: "απόκλιση 50,00% ⇒ κανόνας ≤50% ⇒ ποινή 1,0· επιλέξιμα 10 × 0 = 0 ha· 0 € ⇒ μηδέν πληρωτέο",
		},
		{
			Name: "μόλις πάνω από 50% — αποκλεισμός", DeclaredHa: 15.1, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS"}, Excluded: true, HandCents: 0,
			Arithmetic: "απόκλιση 51,00% ⇒ κανόνας ≤100% με συντελεστή −1 ⇒ αποκλεισμός",
		},
		{
			Name: "όριο 100% ακριβώς — αποκλεισμός", DeclaredHa: 20, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS"}, Excluded: true, HandCents: 0,
			Arithmetic: "απόκλιση (20−10)/10 = 100,00% ⇒ κανόνας ≤100% με συντελεστή −1 ⇒ αποκλεισμός",
		},
		{
			Name: "πάνω από κάθε κανόνα — αποκλεισμός", DeclaredHa: 25, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS"}, Excluded: true, HandCents: 0,
			Arithmetic: "απόκλιση 150,00% ⇒ κανένας κανόνας δεν ταιριάζει ⇒ αποκλεισμός",
		},
		{
			Name: "τα δικαιώματα κόβουν την έκταση", DeclaredHa: 100, ValidatedHa: 100, ActiveCount: 40,
			Schemes: []string{"BISS"}, HandCents: 840000,
			Arithmetic: "βάση 100 ha αλλά ενεργά δικαιώματα 40 ⇒ επιλέξιμα min(100;40)=40 ha· 40 × 210 € = 8.400,00 €",
		},
		{
			Name: "κάτω από την ελάχιστη έκταση", DeclaredHa: 0.4, ValidatedHa: 0.4, ActiveCount: 100,
			Schemes: []string{"BISS"}, Excluded: true, HandCents: 0,
			Arithmetic: "βάση 0,4 ha < ελάχιστο 0,5 ha ⇒ αποκλεισμός",
		},
		{
			Name: "στρογγυλοποίηση στο μισό λεπτό", DeclaredHa: 3.5, ValidatedHa: 3.333, ActiveCount: 100,
			Schemes: []string{"BISS"}, HandCents: 34997,
			Arithmetic: "απόκλιση (3,5−3,333)/3,333 = 5,01% ⇒ ποινή 0,5· επιλέξιμα 3,333 × 0,5 = 1,6665 ha· 1,6665 × 210 € = 349,965 € ⇒ 349,97 €",
		},
		{
			Name: "όριο εκταρίων καθεστώτος", DeclaredHa: 80, ValidatedHa: 80, ActiveCount: 100,
			Schemes: []string{"BISS", "CRISS"}, HandCents: 1680000 + 250000,
			Arithmetic: "BISS 80 × 210 € = 16.800,00 €· CRISS: έκταση min(80;50)=50 ha × 50 € = 2.500,00 € (και ίσο με το πλαφόν του)· σύνολο 19.300,00 €",
		},
		{
			Name: "προσθετικότητα τριών καθεστώτων", DeclaredHa: 10, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS", "ECO-ORGANIC", "ANC"}, HandCents: 210000 + 120000 + 150000,
			Arithmetic: "BISS 10 × 210 € = 2.100,00 €· ECO-ORGANIC 10 × 120 € = 1.200,00 €· ANC 10 × 150 € = 1.500,00 €· σύνολο 4.800,00 €",
		},
		{
			Name: "η ποινή περνά και στα συμπληρώματα", DeclaredHa: 12, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS", "ECO-ORGANIC"}, HandCents: 105000 + 60000,
			Arithmetic: "ποινή 0,5 ⇒ επιλέξιμα 5 ha· BISS 5 × 210 € = 1.050,00 €· ECO-ORGANIC 5 × 120 € = 600,00 €· σύνολο 1.650,00 €",
		},
		{
			Name: "πλαφόν ευρώ καθεστώτος που δαγκώνει", DeclaredHa: 600, ValidatedHa: 600, ActiveCount: 600,
			Schemes: []string{"BISS", "ECO-PRECISION"}, HandCents: 10000000 + 2500000,
			Arithmetic: "επιλέξιμα 600 ha· BISS 600 × 210 € = 126.000,00 € αλλά πλαφόν 100.000,00 € ⇒ 100.000,00 €· ECO-PRECISION 600 × 50 € = 30.000,00 € αλλά πλαφόν 25.000,00 € ⇒ 25.000,00 €· σύνολο 125.000,00 €",
		},
		{
			Name: "προσαύξηση νέου γεωργού", DeclaredHa: 10, ValidatedHa: 10, ActiveCount: 100,
			Schemes: []string{"BISS", "CIS-YF"}, Young: true, BirthYear: 1995,
			HandCents:  210000 + 52500,
			Arithmetic: "BISS 10 × 210 € = 2.100,00 €· προσαύξηση min(10;90)=10 ha × 210 € × 0,25 = 525,00 €· σύνολο 2.625,00 €",
		},
		{
			Name: "όριο 90 εκταρίων της προσαύξησης", DeclaredHa: 120, ValidatedHa: 120, ActiveCount: 200,
			Schemes: []string{"BISS", "CIS-YF"}, Young: true, BirthYear: 1995,
			HandCents:  2520000 + 472500,
			Arithmetic: "BISS 120 × 210 € = 25.200,00 €· προσαύξηση min(120;90)=90 ha × 210 € × 0,25 = 4.725,00 €· σύνολο 29.925,00 €",
		},
	}
}

// ── 4. Η σύγκριση ─────────────────────────────────────────────────────────────

// ee5Divergence περιγράφει μια γνωστή, τεκμηριωμένη απόκλιση της υλοποίησης από
// το γραπτό κείμενο της πολιτικής. Κάθε εγγραφή είναι συνειδητή απόφαση που
// καταγράφεται και στην πτυχιακή· ό,τι δεν είναι εδώ ρίχνει το test.
var ee5KnownDivergences = map[string]string{
	"όριο 3% ακριβώς — καμία ποινή": "Το κατώφλι ανοχής του 3% ΔΕΝ είναι στην πράξη περιεκτικό. Το chaincode " +
		"υπολογίζει την απόκλιση σε float64: για δηλωθέντα 10,3 ha έναντι 10 ha επαληθευμένων η πράξη " +
		"(10,3−10)/10 δίνει 0,030000000000000072, δηλαδή οριακά ΜΕΓΑΛΥΤΕΡΟ από το 0,03 της πολιτικής, και " +
		"εφαρμόζεται ποινή 50% αντί για καμία. Η αιτία είναι η δυαδική αναπαράσταση του 10,3, όχι η " +
		"σύγκριση καθαυτή: στα κατώφλια 20% και 50% οι ίδιες πράξεις βγαίνουν ακριβείς και το όριο " +
		"τηρείται. Ο oracle συγκρίνει ακέραια και απαντά όπως το γραπτό κείμενο της πολιτικής.",
	"πλαφόν ευρώ καθεστώτος που δαγκώνει": "Το maxPaymentEuros της βασικής στήριξης (BISS) ΔΕΝ εφαρμόζεται από το " +
		"chaincode: η βάση υπολογίζεται ως επιλέξιμα εκτάρια × αξία δικαιώματος και δεν περνά από τον πίνακα " +
		"πλαφόν των καθεστώτων. Το πλαφόν των υπόλοιπων καθεστώτων εφαρμόζεται κανονικά.",
}

type ee5Row struct {
	Case          string           `json:"case"`
	Arithmetic    string           `json:"arithmetic"`
	DeclaredHa    float64          `json:"declaredHa"`
	ValidatedHa   float64          `json:"validatedHa"`
	ActiveCount   int              `json:"activeEntitlements"`
	Schemes       []string         `json:"requestedSchemes"`
	HandCents     int64            `json:"handCents"`
	OracleCents   int64            `json:"oracleCents"`
	ContractCents int64            `json:"contractCents"`
	OracleLines   map[string]int64 `json:"oracleLines"`
	ContractLines map[string]int64 `json:"contractLines"`
	Excluded      bool             `json:"expectedExcluded"`
	Agree         bool             `json:"agree"`
	Divergence    string           `json:"divergence,omitempty"`
}

var ee5Rows []ee5Row

func TestEE5_AmountOracle(t *testing.T) {
	spec := loadCAPSpec(t)
	var policy models.EligibilityPolicy
	b, err := os.ReadFile(ee5SpecPath)
	if err != nil {
		t.Fatalf("read policy: %v", err)
	}
	if err := json.Unmarshal(b, &policy); err != nil {
		t.Fatalf("unmarshal policy: %v", err)
	}

	for _, tc := range ee5Cases() {
		t.Run(tc.Name, func(t *testing.T) {
			in := oracleInput{
				DeclaredHa: tc.DeclaredHa, ValidatedHa: tc.ValidatedHa,
				ActiveCount: tc.ActiveCount, ValuePerHectare: ee5ValuePerHa,
				Schemes: tc.Schemes, Young: tc.Young,
			}
			or := oracleAmount(spec, in)

			// (i) ο oracle ελέγχεται πρώτα από τη χειροκίνητη αριθμητική.
			if or.TotalCents != tc.HandCents {
				t.Errorf("oracle = %d λεπτά, χειροκίνητα %d — %s", or.TotalCents, tc.HandCents, tc.Arithmetic)
			}
			if or.Excluded != tc.Excluded {
				t.Errorf("oracle αποκλεισμός = %v, αναμενόταν %v (%s)", or.Excluded, tc.Excluded, or.Reason)
			}

			// (ii) το chaincode τρέχει στην ίδια περίπτωση.
			category := submodels.FarmerCategory("")
			if tc.Young {
				category = submodels.FarmerYoung
			}
			base, stub, appID := seedAppWithSchemes(t, tc.DeclaredHa, tc.ValidatedHa, tc.Schemes, nil, category)
			farmerJSON := ""
			if tc.Young {
				farmerJSON = fmt.Sprintf(`{"category":"YOUNG","degreeIpfs":"QmDiplomaCID","birthYear":%d}`, tc.BirthYear)
			}
			crossChaincodeWithPolicy(t, stub, policy, ee5Summary(tc.ActiveCount), farmerJSON)

			got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
			if err != nil {
				t.Fatalf("AssessEligibility(): %v", err)
			}
			contractCents := euroToCents(got.FinalAmount)
			lines := map[string]int64{}
			for k, v := range got.SchemeAmounts {
				lines[k] = euroToCents(v)
			}

			row := ee5Row{
				Case: tc.Name, Arithmetic: tc.Arithmetic,
				DeclaredHa: tc.DeclaredHa, ValidatedHa: tc.ValidatedHa, ActiveCount: tc.ActiveCount,
				Schemes: tc.Schemes, HandCents: tc.HandCents, OracleCents: or.TotalCents,
				ContractCents: contractCents, OracleLines: or.Lines, ContractLines: lines,
				Excluded: tc.Excluded,
			}
			row.Agree = contractCents == or.TotalCents
			if !row.Agree {
				row.Divergence = ee5KnownDivergences[tc.Name]
			}
			ee5Rows = append(ee5Rows, row)

			// (iii) η σύγκριση, σε λεπτά.
			if !row.Agree {
				if row.Divergence == "" {
					t.Errorf("ΑΣΥΜΦΩΝΙΑ: chaincode %d λεπτά, oracle %d λεπτά (διαφορά %d)\n    %s\n    ανάλυση chaincode: %v\n    ανάλυση oracle:    %v",
						contractCents, or.TotalCents, contractCents-or.TotalCents, tc.Arithmetic, lines, or.Lines)
				} else {
					t.Logf("γνωστή απόκλιση (%d έναντι %d λεπτών): %s", contractCents, or.TotalCents, row.Divergence)
				}
			}
			// Το άθροισμα της ανάλυσης πρέπει να ισούται με το τελικό ποσό.
			var sum int64
			for _, v := range lines {
				sum += v
			}
			if sum != contractCents {
				t.Errorf("η ανάλυση ανά καθεστώς αθροίζει σε %d λεπτά, το τελικό ποσό είναι %d", sum, contractCents)
			}
		})
	}
}

// TestEE5_ExecutedAmountIsNotVerified δείχνει, χωρίς να το διορθώνει, ότι η
// αλυσίδα ελέγχου σταματά πριν από την εκτέλεση: η τράπεζα μπορεί να δηλώσει ότι
// εκτέλεσε ποσό διαφορετικό από αυτό της εντολής και το chaincode το δέχεται.
//
// Ο oracle ελέγχει το ποσό που ΥΠΟΛΟΓΙΖΕΤΑΙ. Δεν ελέγχει —και δεν μπορεί να
// ελέγξει— το ποσό που ΠΛΗΡΩΝΕΤΑΙ. Το test υπάρχει για να μη διαβαστεί η
// επιτυχία του ΕΕ-5 ως εγγύηση ορθής πληρωμής.
func TestEE5_ExecutedAmountIsNotVerified(t *testing.T) {
	base, stub, appID := seedApprovedApp(t)
	if err := (&contracts.PaymentContract{}).IssuePaymentOrder(base, appID); err != nil {
		t.Fatalf("issue: %v", err)
	}
	var order submodels.PaymentOrder
	if err := json.Unmarshal(stub.State[submodels.PrefixPaymentOrder+"::"+appID], &order); err != nil {
		t.Fatalf("read order: %v", err)
	}

	wrong := submodels.PaymentRecord{
		ApplicationID: appID, Status: submodels.PaymentExecuted,
		ExecutedAmount: order.Amount + 10000, TransactionRef: "BANK-REF-WRONG",
	}
	err := (&contracts.PaymentContract{}).RecordPaymentExecution(mustCtxFrom(base, "BankMSP"), toJSON(t, wrong))
	if err != nil {
		t.Fatalf("απροσδόκητο: το chaincode απέρριψε το ποσό (%v) — αν αυτό ισχύει πλέον, "+
			"ο περιορισμός έχει κλείσει και το κείμενο της πτυχιακής πρέπει να ενημερωθεί", err)
	}
	t.Logf("ΑΝΟΙΧΤΟΣ ΠΕΡΙΟΡΙΣΜΟΣ: εντολή %.2f €, δηλωθείσα εκτέλεση %.2f €, διαφορά %.2f € — έγινε δεκτή",
		order.Amount, wrong.ExecutedAmount, wrong.ExecutedAmount-order.Amount)
}

// ── Καμπύλες ποσού ────────────────────────────────────────────────────────────
//
// Οι 17 περιπτώσεις ελέγχουν σημεία. Οι δύο καμπύλες που ακολουθούν δείχνουν το
// ΣΧΗΜΑ της συνάρτησης πληρωμής, και πάνω τους πέφτουν τα σημεία του oracle: αν
// κάπου οι δύο υπολογισμοί χωρίζουν, φαίνεται στο σχήμα και όχι μόνο στον πίνακα.

type ee5CurvePoint struct {
	Curve         string  `json:"curve"`
	X             float64 `json:"x"`
	XUnit         string  `json:"xUnit"`
	ContractCents int64   `json:"contractCents"`
	OracleCents   int64   `json:"oracleCents"`
	Agree         bool    `json:"agree"`
	Divergence    string  `json:"divergence,omitempty"`
}

// ee5ClassifyCurveDivergence αποδίδει κάθε απόκλιση της καμπύλης σε ένα από τα ΔΥΟ
// ήδη τεκμηριωμένα ευρήματα. Ό,τι δεν ταιριάζει σε αυτά είναι νέο και ρίχνει το test.
func ee5ClassifyCurveDivergence(spec capSpec, p ee5CurvePoint) string {
	switch p.Curve {
	case "over-declaration":
		// Το κατώφλι της ζώνης: εκεί ακριβώς χτυπά η δυαδική αναπαράσταση.
		for _, r := range spec.PenaltyRules {
			if math.Abs(p.X-r.MaxDiffPercent*100) < 1e-9 {
				return "όριο 3% ακριβώς — καμία ποινή"
			}
		}
	case "area":
		// Ο oracle σταματά στο πλαφόν ευρώ της BISS, το chaincode το προσπερνά.
		if biss, ok := spec.PaymentSchemes["BISS"]; ok &&
			p.OracleCents == euroToCents(biss.MaxPaymentEuros) && p.ContractCents > p.OracleCents {
			return "πλαφόν ευρώ καθεστώτος που δαγκώνει"
		}
	}
	return ""
}

var ee5Curve []ee5CurvePoint

// TestEE5_AmountCurves σαρώνει δύο άξονες με σταθερά όλα τα υπόλοιπα.
func TestEE5_AmountCurves(t *testing.T) {
	spec := loadCAPSpec(t)
	var policy models.EligibilityPolicy
	b, err := os.ReadFile(ee5SpecPath)
	if err != nil {
		t.Fatalf("read policy: %v", err)
	}
	if err := json.Unmarshal(b, &policy); err != nil {
		t.Fatalf("unmarshal policy: %v", err)
	}

	run := func(curve, unit string, x, declared, validated float64, active int, schemes []string) {
		in := oracleInput{
			DeclaredHa: declared, ValidatedHa: validated, ActiveCount: active,
			ValuePerHectare: ee5ValuePerHa, Schemes: schemes,
		}
		or := oracleAmount(spec, in)
		base, stub, appID := seedAppWithSchemes(t, declared, validated, schemes, nil, submodels.FarmerCategory(""))
		crossChaincodeWithPolicy(t, stub, policy, ee5Summary(active), "")
		got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
		if err != nil {
			t.Fatalf("AssessEligibility(%s=%g): %v", curve, x, err)
		}
		cc := euroToCents(got.FinalAmount)
		pt := ee5CurvePoint{
			Curve: curve, X: x, XUnit: unit,
			ContractCents: cc, OracleCents: or.TotalCents, Agree: cc == or.TotalCents,
		}
		if !pt.Agree {
			pt.Divergence = ee5ClassifyCurveDivergence(spec, pt)
		}
		ee5Curve = append(ee5Curve, pt)
	}

	// (α) Υπερδήλωση 0–60% πάνω σε 40 επαληθευμένα εκτάρια: η σκάλα των ποινών.
	t.Run("υπερδήλωση", func(t *testing.T) {
		const validated = 40.0
		for pct := 0.0; pct <= 60.0+1e-9; pct += 1 {
			declared := validated * (1 + pct/100)
			run("over-declaration", "% υπερδήλωσης", pct, declared, validated, 500, []string{"BISS"})
		}
	})

	// (β) Έκταση 0,2–1.200 ha χωρίς απόκλιση: το ελάχιστο κατώφλι και το πλαφόν.
	t.Run("έκταση", func(t *testing.T) {
		areas := []float64{0.2, 0.4, 0.5, 1, 5, 10, 25, 50, 100, 200, 400, 600, 800, 900, 990, 1000, 1010, 1100, 1200}
		for _, ha := range areas {
			run("area", "εκτάρια", ha, ha, ha, 2000, []string{"BISS"})
		}
	})

	agree, known, unknown := 0, 0, 0
	for _, p := range ee5Curve {
		switch {
		case p.Agree:
			agree++
		case p.Divergence != "":
			known++
		default:
			unknown++
			t.Errorf("ΝΕΑ ΑΣΥΜΦΩΝΙΑ στην καμπύλη %s στο x=%g: chaincode %d, oracle %d λεπτά",
				p.Curve, p.X, p.ContractCents, p.OracleCents)
		}
	}
	t.Logf("καμπύλες: %d σημεία, %d συμφωνίες, %d γνωστές αποκλίσεις, %d νέες",
		len(ee5Curve), agree, known, unknown)
	for _, p := range ee5Curve {
		if p.Divergence != "" {
			t.Logf("  γνωστή απόκλιση %s x=%g → %s", p.Curve, p.X, p.Divergence)
		}
	}
}

func TestZZ_EE5_WriteArtifact(t *testing.T) {
	if len(ee5Rows) == 0 {
		t.Skip("η σάρωση δεν έτρεξε — δεν γράφεται artifact")
	}
	host, _ := os.Hostname()
	commit := "unknown"
	if b, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
		commit = strings.TrimSpace(string(b))
	}
	agree, diverge := 0, 0
	for _, r := range ee5Rows {
		if r.Agree {
			agree++
		} else {
			diverge++
		}
	}
	known := make([]string, 0, len(ee5KnownDivergences))
	for k := range ee5KnownDivergences {
		known = append(known, k)
	}
	sort.Strings(known)

	art := map[string]any{
		"measurement": "ΕΕ-5 — independent verification of the computed subsidy amount",
		"answers":     []string{"ΕΕ-5"},
		"environment": map[string]any{
			"runAt": nowUTC(), "hostname": host, "gitCommit": commit,
			"command":    "go test ./chaincodes/contracts_test/ -run 'TestEE5|TestZZ_EE5'",
			"network":    "in-process mock stub — no Fabric peer",
			"seed":       "n/a (deterministic cases; no randomness)",
			"sampleSize": len(ee5Rows),
		},
		"oracle": map[string]any{
			"source":       ee5SpecPath,
			"independence": "own types, integer cents, per-scheme decomposition, driven by the written policy file — it does not import or copy eligibility_contract.go",
			"scope":        "verifies the COMPUTED amount only; it is a research instrument and does not run in production",
			"notCovered":   "RecordPaymentExecution does not compare the executed amount against the ordered amount — see TestEE5_ExecutedAmountIsNotVerified",
		},
		"cases":              ee5Rows,
		"knownDivergences":   ee5KnownDivergences,
		"knownDivergenceIDs": known,
		"summary": map[string]any{
			"cases":       len(ee5Rows),
			"agreements":  agree,
			"divergences": diverge,
		},
	}
	dir := "../../docs/benchmarks/ee5-amount-oracle/data"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	b, _ := json.MarshalIndent(art, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "ee5-amount-oracle.json"), append(b, '\n'), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	var csv strings.Builder
	csv.WriteString("case,declaredHa,validatedHa,activeEntitlements,schemes,handCents,oracleCents,contractCents,agree\n")
	for _, r := range ee5Rows {
		fmt.Fprintf(&csv, "%q,%g,%g,%d,%q,%d,%d,%d,%v\n", r.Case, r.DeclaredHa, r.ValidatedHa,
			r.ActiveCount, strings.Join(r.Schemes, "+"), r.HandCents, r.OracleCents, r.ContractCents, r.Agree)
	}
	if err := os.WriteFile(filepath.Join(dir, "ee5-amount-oracle.csv"), []byte(csv.String()), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	if len(ee5Curve) > 0 {
		var cb strings.Builder
		cb.WriteString("curve,x,xUnit,contractCents,oracleCents,agree,divergence\n")
		for _, p := range ee5Curve {
			cb.WriteString(fmt.Sprintf("%q,%g,%q,%d,%d,%v,%q\n",
				p.Curve, p.X, p.XUnit, p.ContractCents, p.OracleCents, p.Agree, p.Divergence))
		}
		if err := os.WriteFile(filepath.Join(dir, "ee5-amount-curves.csv"), []byte(cb.String()), 0o644); err != nil {
			t.Fatalf("write curve csv: %v", err)
		}
	}
	t.Logf("artifact: %s (%d περιπτώσεις, %d συμφωνίες, %d αποκλίσεις)", dir, len(ee5Rows), agree, diverge)
}
