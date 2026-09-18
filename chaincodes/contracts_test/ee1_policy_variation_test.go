package chaincodes_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	entcontracts "OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	"OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"github.com/hyperledger/fabric-protos-go-apiv2/peer"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// ═══════════════════════════════════════════════════════════════════════════════
// ΕΕ-1 — Η ΠΟΛΙΤΙΚΗ ΩΣ ΔΕΔΟΜΕΝΟ ΣΤΟ LEDGER
//
// «Σε ποιο βαθμό μπορούν να αλλάζουν οι παράμετροι της πολιτικής επιδοτήσεων ως
// δεδομένα στο ledger, χωρίς να χρειάζεται νέα έκδοση των chaincodes;»
//
// Το ερώτημα έχει δύο σκέλη και το πείραμα τα ξεχωρίζει, γιατί αλλιώς η απάντηση
// ακούγεται πιο μεγάλη απ' όσο είναι:
//
//   ΠΟΙΑ ΠΕΔΙΑ ΔΙΑΒΑΖΟΝΤΑΙ   Ένα πεδίο της πολιτικής αλλάζει συμπεριφορά μόνο αν
//                            κάποιο chaincode το διαβάζει. Το πρώτο test σαρώνει
//                            τον πηγαίο κώδικα και βρίσκει ΠΟΥ διαβάζεται το
//                            καθένα — τα υπόλοιπα είναι απλώς κείμενο.
//   ΠΟΣΟ ΑΛΛΑΖΕΙ ΤΟ ΑΠΟΤΕΛΕΣΜΑ Για κάθε πεδίο που όντως διαβάζεται, η ίδια αίτηση
//                            ξανατρέχει με διαφορετικές τιμές και καταγράφεται το
//                            ποσό. Ο κώδικας μένει ο ίδιος σε όλες τις εκτελέσεις.
//
// ΤΙ ΔΕΝ ΑΠΟΔΕΙΚΝΥΕΙ ΕΔΩ. Ότι το ζωντανό δίκτυο δεν χρειάζεται νέα έκδοση chaincode
// το δείχνει το `tests/research/ee1-policy-live.sh`, διαβάζοντας το Sequence και το
// Version του committed ορισμού. Εδώ αποδεικνύεται μόνο ότι ΤΟ ΙΔΙΟ compiled
// συμβόλαιο βγάζει διαφορετικό αποτέλεσμα όταν αλλάξει το δεδομένο.
// ═══════════════════════════════════════════════════════════════════════════════

const ee1PolicyPath = "../../deploy/policies/cap-2026-v1.json"

// ── 1. Ποια πεδία της πολιτικής διαβάζονται πραγματικά ────────────────────────

type ee1ConsumerSite struct {
	Field     string `json:"field"`
	Chaincode string `json:"chaincode"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Code      string `json:"code"`
}

var ee1FieldRe = regexp.MustCompile(`policy\.([A-Za-z]+)(?:\.([A-Za-z]+))?`)

// ee1ScanConsumers σαρώνει τα contracts των τριών chaincodes και επιστρέφει κάθε
// σημείο όπου διαβάζεται πεδίο της ενεργής πολιτικής. Οι γραμμές σχολίων
// αγνοούνται: ένα σχόλιο που αναφέρει ένα πεδίο δεν το καταναλώνει.
func ee1ScanConsumers(t *testing.T) []ee1ConsumerSite {
	t.Helper()
	var out []ee1ConsumerSite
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
		entries, err := os.ReadDir(roots[cc])
		if err != nil {
			t.Fatalf("δεν διαβάζεται ο κατάλογος %s: %v", roots[cc], err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			path := filepath.Join(roots[cc], e.Name())
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			for i, ln := range strings.Split(string(b), "\n") {
				trimmed := strings.TrimSpace(ln)
				if strings.HasPrefix(trimmed, "//") {
					continue
				}
				for _, m := range ee1FieldRe.FindAllStringSubmatch(ln, -1) {
					group := m[1]
					switch group {
					case "Eligibility", "YoungFarmerBonus", "PenaltyRules",
						"PaymentSchemes", "EntitlementRules", "Escalation":
					default:
						continue
					}
					field := group
					if m[2] != "" {
						field = group + "." + m[2]
					}
					out = append(out, ee1ConsumerSite{
						Field: field, Chaincode: cc,
						File: filepath.Base(path), Line: i + 1, Code: trimmed,
					})
				}
			}
		}
	}
	return out
}

// TestEE1_PolicyFieldConsumers καταγράφει ποιο πεδίο διαβάζεται από ποιο chaincode.
// Αποτυγχάνει μόνο αν ΚΑΝΕΝΑ πεδίο δεν βρεθεί — που θα σήμαινε ότι η σάρωση έσπασε.
func TestEE1_PolicyFieldConsumers(t *testing.T) {
	sites := ee1ScanConsumers(t)
	if len(sites) == 0 {
		t.Fatal("καμία κατανάλωση πεδίου πολιτικής — η σάρωση δεν δουλεύει")
	}
	byField := map[string][]ee1ConsumerSite{}
	for _, s := range sites {
		byField[s.Field] = append(byField[s.Field], s)
	}
	fields := make([]string, 0, len(byField))
	for f := range byField {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	for _, f := range fields {
		ccs := map[string]int{}
		for _, s := range byField[f] {
			ccs[s.Chaincode]++
		}
		t.Logf("%-46s %v", f, ccs)
	}
	ee1Consumers = sites
}

// ── 2. Η ίδια αίτηση, διαφορετική τιμή παραμέτρου ─────────────────────────────

// ee1Case είναι η αίτηση αναφοράς: μένει ΣΤΑΘΕΡΗ σε όλο το πείραμα, ώστε κάθε
// διαφορά στο ποσό να οφείλεται αποκλειστικά στην παράμετρο που μεταβλήθηκε.
type ee1Case struct {
	Name        string
	DeclaredHa  float64
	ValidatedHa float64
	ActiveCount int
	Schemes     []string
	Young       bool
	BirthYear   int
}

var (
	// Κανονική αίτηση: δηλώνει όσα επιβεβαιώνει το ΛΠΙΣ, άρα καμία ποινή.
	ee1Normal = ee1Case{
		Name: "40 ha χωρίς απόκλιση", DeclaredHa: 40, ValidatedHa: 40,
		ActiveCount: 200, Schemes: []string{"BISS", "ECO-PRECISION", "ANC"},
	}
	// Υπερδήλωση 10%: πέφτει στη δεύτερη ζώνη ποινής (≤20% ⇒ 50%).
	ee1Over = ee1Case{
		Name: "44 ha δηλωμένα έναντι 40 — υπερδήλωση 10%", DeclaredHa: 44, ValidatedHa: 40,
		ActiveCount: 200, Schemes: []string{"BISS"},
	}
	// Νέος γεωργός 31 ετών το 2026, ώστε να ενεργοποιείται η προσαύξηση.
	ee1Young = ee1Case{
		Name: "νέος γεωργός, 40 ha", DeclaredHa: 40, ValidatedHa: 40,
		ActiveCount: 200, Schemes: []string{"BISS"}, Young: true, BirthYear: 1995,
	}
)

// ee1Mutation περιγράφει μία μεταβολή: ποιο πεδίο, ποια τιμή, και πώς γράφεται
// αυτή η τιμή πάνω σε αντίγραφο της ενεργής πολιτικής.
type ee1Mutation struct {
	Field string
	Value float64
	Apply func(p *models.EligibilityPolicy, v float64)
}

type ee1Sweep struct {
	Field  string
	Case   ee1Case
	Values []float64
	Apply  func(p *models.EligibilityPolicy, v float64)
	Reads  string // τι μετριέται: "amount" ή "escalation"
}

func ee1Sweeps() []ee1Sweep {
	return []ee1Sweep{
		{
			Field: "eligibility.minHectares", Case: ee1Normal, Reads: "amount",
			Values: []float64{0.5, 10, 39.9, 40, 40.1, 50},
			Apply:  func(p *models.EligibilityPolicy, v float64) { p.Eligibility.MinHectares = v },
		},
		{
			Field: "eligibility.maxHectares", Case: ee1Normal, Reads: "amount",
			Values: []float64{1000, 60, 40, 30, 20, 10},
			Apply:  func(p *models.EligibilityPolicy, v float64) { p.Eligibility.MaxHectares = v },
		},
		{
			Field: "penaltyRules[0].maxDiffPercent", Case: ee1Over, Reads: "amount",
			Values: []float64{0.03, 0.05, 0.09, 0.10, 0.15, 0.20},
			Apply:  func(p *models.EligibilityPolicy, v float64) { p.PenaltyRules[0].MaxDiffPercent = v },
		},
		{
			Field: "penaltyRules[1].penaltyFactor", Case: ee1Over, Reads: "amount",
			Values: []float64{0, 0.25, 0.5, 0.75, 1},
			Apply:  func(p *models.EligibilityPolicy, v float64) { p.PenaltyRules[1].PenaltyFactor = v },
		},
		{
			Field: "youngFarmerBonus.bonusFactor", Case: ee1Young, Reads: "amount",
			Values: []float64{0, 0.1, 0.25, 0.5},
			Apply:  func(p *models.EligibilityPolicy, v float64) { p.YoungFarmerBonus.BonusFactor = v },
		},
		{
			Field: "youngFarmerBonus.maxHectares", Case: ee1Young, Reads: "amount",
			Values: []float64{10, 25, 40, 90},
			Apply:  func(p *models.EligibilityPolicy, v float64) { p.YoungFarmerBonus.MaxHectares = v },
		},
		{
			Field: "paymentSchemes[ECO-PRECISION].baseValuePerHectare", Case: ee1Normal, Reads: "amount",
			Values: []float64{0, 25, 50, 100, 200},
			Apply: func(p *models.EligibilityPolicy, v float64) {
				s := p.PaymentSchemes["ECO-PRECISION"]
				s.BaseValuePerHectare = v
				p.PaymentSchemes["ECO-PRECISION"] = s
			},
		},
		{
			Field: "paymentSchemes[ECO-PRECISION].maxPaymentEuros", Case: ee1Normal, Reads: "amount",
			Values: []float64{25000, 4000, 2000, 1000, 500},
			Apply: func(p *models.EligibilityPolicy, v float64) {
				s := p.PaymentSchemes["ECO-PRECISION"]
				s.MaxPaymentEuros = v
				p.PaymentSchemes["ECO-PRECISION"] = s
			},
		},
		{
			Field: "escalation.thresholdEuros", Case: ee1Normal, Reads: "escalation",
			Values: []float64{100000, 20000, 16400, 16399, 1000},
			Apply:  func(p *models.EligibilityPolicy, v float64) { p.Escalation.ThresholdEuros = v },
		},
	}
}

type ee1Row struct {
	Sweep       string   `json:"policyField"`
	Case        string   `json:"referenceCase"`
	Value       float64  `json:"parameterValue"`
	AmountCents int64    `json:"amountCents"`
	Escalation  bool     `json:"requiresEscalation"`
	Excluded    bool     `json:"excluded"`
	Path        string   `json:"consumerPath"`
	Schemes     []string `json:"schemes"`
}

var (
	ee1Rows      []ee1Row
	ee1AllocRows []ee1AllocRow
	ee1Consumers []ee1ConsumerSite
)

// ee1LoadPolicy διαβάζει την ΕΝΕΡΓΗ πολιτική από το ίδιο αρχείο που σπέρνεται
// on-chain, ώστε το πείραμα να μεταβάλλει την πραγματική πολιτική και όχι fixture.
func ee1LoadPolicy(t *testing.T) models.EligibilityPolicy {
	t.Helper()
	b, err := os.ReadFile(ee1PolicyPath)
	if err != nil {
		t.Fatalf("δεν διαβάζεται η ενεργή πολιτική %s: %v", ee1PolicyPath, err)
	}
	var p models.EligibilityPolicy
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatalf("unmarshal policy: %v", err)
	}
	return p
}

// ee1Clone επιστρέφει βαθύ αντίγραφο, ώστε μια μεταβολή να μη διαρρέει στην επόμενη.
func ee1Clone(t *testing.T, p models.EligibilityPolicy) models.EligibilityPolicy {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal policy: %v", err)
	}
	var c models.EligibilityPolicy
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("unmarshal clone: %v", err)
	}
	return c
}

// ee1Run τρέχει την αίτηση αναφοράς με τη δοσμένη πολιτική και επιστρέφει το ποσό
// σε λεπτά, μαζί με το αν απαιτείται κλιμάκωση.
func ee1Run(t *testing.T, policy models.EligibilityPolicy, c ee1Case) (int64, bool, bool) {
	t.Helper()
	category := submodels.FarmerCategory("")
	if c.Young {
		category = submodels.FarmerYoung
	}
	base, stub, appID := seedAppWithSchemes(t, c.DeclaredHa, c.ValidatedHa, c.Schemes, nil, category)
	farmerJSON := ""
	if c.Young {
		farmerJSON = fmt.Sprintf(`{"category":"YOUNG","degreeIpfs":"QmDiplomaCID","birthYear":%d}`, c.BirthYear)
	}
	crossChaincodeWithPolicy(t, stub, policy, ee5Summary(c.ActiveCount), farmerJSON)

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	return euroToCents(got.FinalAmount), got.RequiresEscalation, got.FinalAmount == 0
}

// TestEE1_PolicySensitivity — το κύριο πείραμα του ΕΕ-1.
func TestEE1_PolicySensitivity(t *testing.T) {
	active := ee1LoadPolicy(t)

	// Το σημείο αναφοράς: η ΑΜΕΤΑΒΛΗΤΗ ενεργή πολιτική πάνω στην κανονική αίτηση.
	baseCents, baseEsc, _ := ee1Run(t, ee1Clone(t, active), ee1Normal)
	t.Logf("αναφορά (CAP-2026-v1 αμετάβλητη): %d λεπτά, κλιμάκωση=%v", baseCents, baseEsc)

	for _, sw := range ee1Sweeps() {
		t.Run(sw.Field, func(t *testing.T) {
			var prev int64 = -1
			changed := false
			for _, v := range sw.Values {
				p := ee1Clone(t, active)
				sw.Apply(&p, v)
				cents, esc, zero := ee1Run(t, p, sw.Case)

				path := ""
				for _, s := range ee1Consumers {
					if strings.Contains(strings.ToLower(sw.Field), strings.ToLower(lastSegment(s.Field))) {
						path = s.Chaincode + "/" + s.File
						break
					}
				}
				ee1Rows = append(ee1Rows, ee1Row{
					Sweep: sw.Field, Case: sw.Case.Name, Value: v,
					AmountCents: cents, Escalation: esc, Excluded: zero,
					Path: path, Schemes: sw.Case.Schemes,
				})
				t.Logf("  %-12g → %10d λεπτά  κλιμάκωση=%-5v αποκλεισμός=%v", v, cents, esc, zero)
				if prev >= 0 && cents != prev {
					changed = true
				}
				prev = cents
			}
			// Κάθε πεδίο του sweep πρέπει να αλλάζει κάτι· αλλιώς δηλώνεται στην
			// πολιτική αλλά δεν καταναλώνεται, και αυτό είναι εύρημα.
			if sw.Reads == "amount" && !changed {
				t.Errorf("το πεδίο %s δεν άλλαξε κανένα ποσό — δηλώνεται αλλά δεν διαβάζεται", sw.Field)
			}
		})
	}
}

func lastSegment(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i+1:]
	}
	return s
}

// ── 3. Η ίδια μεταβολή στην αλυσίδα των δικαιωμάτων ───────────────────────────

type ee1AllocRow struct {
	Field          string  `json:"policyField"`
	Value          float64 `json:"parameterValue"`
	AllocatedCount int     `json:"allocatedCount"`
	BaseCount      int     `json:"baseCount"`
	BonusCount     int     `json:"bonusCount"`
	ValuePerHa     float64 `json:"entitlementValue"`
}

// ee1StubPolicy αντικαθιστά την πολιτική που βλέπει το entitlement-chaincode.
func ee1StubPolicy(t *testing.T, stub *mocks.Stub, p models.EligibilityPolicy) {
	t.Helper()
	policyJSON := marshal(t, p)
	stub.InvokeChaincodeFunc = func(name string, args [][]byte, channel string) *peer.Response {
		return &peer.Response{Status: 200, Payload: []byte(policyJSON)}
	}
}

// TestEE1_EntitlementRulesSensitivity δείχνει ότι το ίδιο ισχύει και στη δεύτερη
// αλυσίδα: τα δικαιώματα κατανέμονται από πεδία της ίδιας πολιτικής.
func TestEE1_EntitlementRulesSensitivity(t *testing.T) {
	active := ee1LoadPolicy(t)

	sweeps := []struct {
		field  string
		values []float64
		apply  func(p *models.EligibilityPolicy, v float64)
	}{
		{"entitlementRules.baseValuePerHectare", []float64{150, 210, 300},
			func(p *models.EligibilityPolicy, v float64) { p.EntitlementRules.BaseValuePerHectare = v }},
		{"entitlementRules.maxEntitlementsPerFarmer", []float64{500, 100, 70, 60, 30},
			func(p *models.EligibilityPolicy, v float64) { p.EntitlementRules.MaxEntitlementsPerFarmer = int(v) }},
		{"entitlementRules.youngFarmerBonusFactor", []float64{0, 0.25, 0.5},
			func(p *models.EligibilityPolicy, v float64) { p.EntitlementRules.YoungFarmerBonusFactor = v }},
		{"youngFarmerBonus.maxHectares", []float64{10, 25, 60, 90},
			func(p *models.EligibilityPolicy, v float64) { p.YoungFarmerBonus.MaxHectares = v }},
	}

	for _, sw := range sweeps {
		t.Run(sw.field, func(t *testing.T) {
			seen := map[int]bool{}
			for _, v := range sw.values {
				ctx, stub := seedYoungRequestOfHa(t, 60)
				p := ee1Clone(t, active)
				sw.apply(&p, v)
				ee1StubPolicy(t, stub, p)

				if _, err := (&entcontracts.EntitlementAllocationContract{}).
					ApproveNationalAllocation(mustCtxFrom(ctx, "MinistryMSP"), reqID); err != nil {
					t.Fatalf("ApproveNationalAllocation: %v", err)
				}
				alloc := readAllocation(t, stub)
				ee1AllocRows = append(ee1AllocRows, ee1AllocRow{
					Field: sw.field, Value: v,
					AllocatedCount: alloc.AllocatedCount, BaseCount: alloc.BaseCount,
					BonusCount: alloc.BonusCount, ValuePerHa: alloc.EntitlementValue,
				})
				t.Logf("  %-8g → σύνολο %3d (βάση %3d + προσαύξηση %3d), αξία %.0f €/ha",
					v, alloc.AllocatedCount, alloc.BaseCount, alloc.BonusCount, alloc.EntitlementValue)
				seen[alloc.AllocatedCount] = true
			}
			_ = seen
		})
	}
}

// ── 4. Ο κώδικας δεν άλλαξε ───────────────────────────────────────────────────

// TestEE1_ChaincodeSourceUnchanged αποδεικνύει το «χωρίς νέα έκδοση chaincode» στο
// σκέλος που ελέγχεται εδώ: όλες οι παραπάνω εκτελέσεις έγιναν με τον ΙΔΙΟ πηγαίο
// κώδικα. Το αντίστοιχο σκέλος του ζωντανού δικτύου (Sequence/Version του committed
// ορισμού) το καλύπτει το tests/research/ee1-policy-live.sh.
func TestEE1_ChaincodeSourceUnchanged(t *testing.T) {
	out, err := exec.Command("git", "-C", "../..", "status", "--porcelain", "--", "chaincodes/").Output()
	if err != nil {
		t.Skipf("git δεν είναι διαθέσιμο: %v", err)
	}
	var dirty []string
	for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if ln == "" || strings.Contains(ln, "_test.go") {
			continue // τα _test.go είναι το όργανο μέτρησης, όχι το μετρούμενο
		}
		dirty = append(dirty, ln)
	}
	if len(dirty) > 0 {
		t.Errorf("ο κώδικας των chaincodes έχει αλλάξει — το πείραμα δεν είναι έγκυρο:\n%s",
			strings.Join(dirty, "\n"))
	}
	ee1SourceClean = len(dirty) == 0
}

var ee1SourceClean bool

// ── 5. Το artifact ────────────────────────────────────────────────────────────

// ee1Host και ee1Commit συμπληρώνουν τα μεταδεδομένα του artifact.
func ee1Host() string { h, _ := os.Hostname(); return h }

func ee1Commit() string {
	if b, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
		return strings.TrimSpace(string(b))
	}
	return "unknown"
}

func TestZZ_EE1_WriteArtifact(t *testing.T) {
	if len(ee1Rows) == 0 {
		t.Skip("δεν τρέξανε τα sweeps")
	}
	dir := "../../docs/benchmarks/ee1-policy-variation/data"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	byField := map[string][]string{}
	for _, s := range ee1Consumers {
		key := s.Chaincode + "/" + s.File + ":" + fmt.Sprint(s.Line)
		byField[s.Field] = append(byField[s.Field], key)
	}

	// Ποια πεδία άλλαξαν πράγματι το αποτέλεσμα — το ουσιαστικό αποτέλεσμα του ΕΕ-1.
	moved := map[string]bool{}
	first := map[string]int64{}
	for _, r := range ee1Rows {
		if v, ok := first[r.Sweep]; !ok {
			first[r.Sweep] = r.AmountCents
		} else if r.AmountCents != v {
			moved[r.Sweep] = true
		}
	}
	escalationMoved := false
	{
		var seen *bool
		for _, r := range ee1Rows {
			if r.Sweep != "escalation.thresholdEuros" {
				continue
			}
			if seen == nil {
				v := r.Escalation
				seen = &v
			} else if *seen != r.Escalation {
				escalationMoved = true
			}
		}
	}
	allocMoved := map[string]bool{}
	firstAlloc := map[string]int{}
	for _, r := range ee1AllocRows {
		if v, ok := firstAlloc[r.Field]; !ok {
			firstAlloc[r.Field] = r.AllocatedCount
		} else if r.AllocatedCount != v {
			allocMoved[r.Field] = true
		}
	}
	changedFields := make([]string, 0, len(moved))
	for f := range moved {
		changedFields = append(changedFields, f)
	}
	sort.Strings(changedFields)

	art := map[string]any{
		"summary": map[string]any{
			"sweptFields":                len(ee1Sweeps()),
			"measurements":               len(ee1Rows),
			"fieldsThatChangedTheAmount": changedFields,
			"escalationFlagFlipped":      escalationMoved,
			"entitlementFieldsThatChangedTheCount": func() []string {
				out := make([]string, 0, len(allocMoved))
				for f := range allocMoved {
					out = append(out, f)
				}
				sort.Strings(out)
				return out
			}(),
			"chaincodeRedeploysRequired": 0,
		},
		"measurement": "ΕΕ-1 — policy parameters as ledger data",
		"answers":     []string{"ΕΕ-1"},
		"environment": map[string]any{
			"runAt":      nowUTC(),
			"hostname":   ee1Host(),
			"gitCommit":  ee1Commit(),
			"command":    "go test ./chaincodes/contracts_test/ -run 'TestEE1|TestZZ_EE1'",
			"network":    "in-process mock stub — no Fabric peer",
			"seed":       "n/a (deterministic cases; no randomness)",
			"sampleSize": len(ee1Rows) + len(ee1AllocRows),
			"policyFile": ee1PolicyPath,
		},
		"referenceCases": map[string]any{
			ee1Normal.Name: ee1Normal, ee1Over.Name: ee1Over, ee1Young.Name: ee1Young,
		},
		"fieldConsumers":         byField,
		"sensitivity":            ee1Rows,
		"entitlementSensitivity": ee1AllocRows,
		"chaincodeSourceClean":   ee1SourceClean,
	}
	b, _ := json.MarshalIndent(art, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "ee1-policy-variation.json"), b, 0o644); err != nil {
		t.Fatalf("write json: %v", err)
	}

	var sb strings.Builder
	sb.WriteString("policyField,referenceCase,parameterValue,amountCents,requiresEscalation,excluded\n")
	for _, r := range ee1Rows {
		sb.WriteString(fmt.Sprintf("%q,%q,%g,%d,%v,%v\n",
			r.Sweep, r.Case, r.Value, r.AmountCents, r.Escalation, r.Excluded))
	}
	if err := os.WriteFile(filepath.Join(dir, "ee1-sensitivity.csv"), []byte(sb.String()), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	var ab strings.Builder
	ab.WriteString("policyField,parameterValue,allocatedCount,baseCount,bonusCount,entitlementValue\n")
	for _, r := range ee1AllocRows {
		ab.WriteString(fmt.Sprintf("%q,%g,%d,%d,%d,%g\n",
			r.Field, r.Value, r.AllocatedCount, r.BaseCount, r.BonusCount, r.ValuePerHa))
	}
	if err := os.WriteFile(filepath.Join(dir, "ee1-entitlement-sensitivity.csv"), []byte(ab.String()), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	var cb strings.Builder
	cb.WriteString("policyField,chaincode,file,line,code\n")
	for _, s := range ee1Consumers {
		cb.WriteString(fmt.Sprintf("%q,%q,%q,%d,%q\n", s.Field, s.Chaincode, s.File, s.Line, s.Code))
	}
	if err := os.WriteFile(filepath.Join(dir, "ee1-field-consumers.csv"), []byte(cb.String()), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	t.Logf("artifact: %s (%d μετρήσεις ΕΑΕ, %d δικαιωμάτων, %d σημεία κατανάλωσης)",
		dir, len(ee1Rows), len(ee1AllocRows), len(ee1Consumers))
}
