// Προσθετικότητα καθεστωτων ενίσχυσης (ΛΠ-06).
//
// Μέχρι τη σειρά 2 του subsidy-chaincode μόνο δύο από τα δώδεκα καθεστώτα της ενεργής
// ΚΑΠ επηρέαζαν τα ευρώ: το BISS (η βάση) και το CIS-YF (η προσαύξηση νέου γεωργού).
// Τα υπόλοιπα δέκα έπαιρναν αναλογικό μερίδιο ενός ήδη κλειδωμένου συνόλου, δηλαδή
// ο αγρότης που δήλωνε βιολογική γεωργία έπαιρνε ακριβώς τα ίδια ευρώ με αυτόν που
// δεν τη δήλωνε. Τα tests εδώ κλειδώνουν τη νέα, πραγματική συμπεριφορά:
//
//   - κάθε καθεστώς πληρώνει τη ΔΙΚΗ ΤΟΥ τιμή ανά εκτάριο, με τα δικά του όρια
//   - η ανάλυση SchemeAmounts αθροίζει ΑΚΡΙΒΩΣ στο FinalAmount
//   - η ποινή υπερ-δήλωσης μετράει ΜΙΑ φορά και στα συμπληρώματα (περνούν από τα ίδια
//     eligibleHa) — καμία διπλή ποινή, καμία κερκόπορτα
//   - BISS/CIS-YF δεν πληρώνονται δεύτερη φορά ως συμπληρώματα
//
// Το κοινό fixture basePolicy ορίζει ΜΟΝΟ BISS, ώστε όλα τα προϋπάρχοντα numeric tests
// να μένουν απαράλλακτα· εδώ κλωνοποιείται και εμπλουτίζεται τοπικά.
package chaincodes_test

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"

	"OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// schemePolicy είναι το basePolicy με πρόσθετα καθεστώτα — ίδιες τιμές/όρια με τα
// αντίστοιχα της ενεργής μας ΚΑΠ (deploy/policies/cap-2026-v1.json), ώστε τα νούμερα
// των tests να είναι αναγνωρίσιμα από τα σενάρια του docs/13.
func schemePolicy() models.EligibilityPolicy {
	p := basePolicy("CAP-2026-v1")
	p.PaymentSchemes = map[string]models.PaymentScheme{
		"BISS":  {Name: "BISS", BaseValuePerHectare: 150, MaxPaymentEuros: 5000},
		"CRISS": {Name: "CRISS", BaseValuePerHectare: 50, MaxHectares: 50, MaxPaymentEuros: 2500},
		// Πραγματική προσαύξηση νέου γεωργού: ορίζεται από το youngFarmerBonus, ΟΧΙ εδώ.
		// Τα πεδία του CIS-YF μένουν σκόπιμα ανενεργά (ΛΠ-11) — αν διαβάζονταν, ο νέος
		// γεωργός θα πληρωνόταν δύο φορές. Το διπλότυπο bonusFactor έχει αφαιρεθεί από το
		// PaymentScheme· τα maxHectares/maxPaymentEuros μένουν εδώ ακριβώς για να αποδειχθεί
		// ότι εξακολουθούν να αγνοούνται.
		"CIS-YF":      {Name: "CIS-YF", MaxHectares: 100, MaxPaymentEuros: 5250},
		"ECO-ORGANIC": {Name: "ECO-ORGANIC", BaseValuePerHectare: 120, MaxPaymentEuros: 50000},
		"ANC":         {Name: "ANC", BaseValuePerHectare: 150, MaxPaymentEuros: 30000},
		// Πλαφόν που δαγκώνει: 10 ha × 750 = 7.500 € > 1.000 € ⇒ κόβεται στο 1.000 €.
		"CIS-COTTON": {Name: "CIS-COTTON", BaseValuePerHectare: 750, MaxPaymentEuros: 1000},
		// Καθεστώς χωρίς τιμή ανά εκτάριο — πρέπει να αγνοείται εντελώς.
		"NO-VALUE": {Name: "NO-VALUE"},
	}
	return p
}

// crossChaincodeWithPolicy είναι το crossChaincode με ρητή policy, ώστε ένα test να
// δοκιμάσει εμπλουτισμένο κατάλογο καθεστώτων ΧΩΡΙΣ να αλλάξει το κοινό basePolicy
// (που το μοιράζονται όλα τα υπόλοιπα numeric assertions).
func crossChaincodeWithPolicy(t *testing.T, stub *mocks.Stub, policy models.EligibilityPolicy, summaryJSON, farmerJSON string) {
	t.Helper()
	policyJSON := marshal(t, policy)
	stub.InvokeChaincodeFunc = func(name string, args [][]byte, channel string) *peer.Response {
		switch name {
		case "policy-chaincode":
			return &peer.Response{Status: 200, Payload: []byte(policyJSON)}
		case "entitlement-chaincode":
			if len(args) > 0 && len(string(args[0])) >= 15 && string(args[0])[:15] == "FarmerContract:" {
				if farmerJSON == "" {
					return &peer.Response{Status: 500, Message: "farmer not found"}
				}
				return &peer.Response{Status: 200, Payload: []byte(farmerJSON)}
			}
			if summaryJSON == "" {
				return &peer.Response{Status: 500, Message: "no entitlements found"}
			}
			return &peer.Response{Status: 200, Payload: []byte(summaryJSON)}
		}
		return &peer.Response{Status: 500, Message: "unexpected chaincode " + name}
	}
}

// seedAppWithSchemes οδηγεί μια αίτηση μέχρι VALIDATION_COMPLETE με ρητά ζητούμενα
// καθεστώτα και ρητά πιστοποιημένα από την Περιφέρεια (nil certified ⇒ fail-open).
func seedAppWithSchemes(
	t *testing.T,
	declaredHa, validatedHa float64,
	requested, certified []string,
	confirmedCategory submodels.FarmerCategory,
) (*contractapi.TransactionContext, *mocks.Stub, string) {
	t.Helper()
	ctx, stub := ctxStub("OpekepeMSP")
	openSubCampaign(t, ctx, 2026)
	app := baseSubsidyApp("800000001", 2026)
	app.DeclaredParcels[0].DeclaredHa = declaredHa
	app.DeclaredParcels[0].EligibleSchemes = requested
	app.RequestedSchemes = requested
	appID := stub.TxID
	ac := &contracts.ApplicationContract{}
	if err := ac.RegisterApplication(ctx, toJSON(t, app)); err != nil {
		t.Fatalf("register: %v", err)
	}
	closeSubCampaign(t, ctx, 2026)
	if err := ac.ValidateCompleteness(ctx, appID); err != nil {
		t.Fatalf("completeness: %v", err)
	}
	vc := &contracts.ValidationContract{}
	tax := taxValidation(appID, submodels.VerificationApproved)
	tax.ConfirmedCategory = confirmedCategory
	if err := vc.RecordTaxValidation(mustCtxFrom(ctx, "AAADEMSP"), toJSON(t, tax)); err != nil {
		t.Fatalf("tax: %v", err)
	}
	land := submodels.LandValidation{
		ApplicationID:    appID,
		FarmerID:         "800000001",
		Status:           submodels.VerificationApproved,
		ValidatedHa:      validatedHa,
		CertifiedSchemes: certified,
	}
	if err := vc.RecordRegionalLandValidation(mustCtxFrom(ctx, "RegionalMSP"), toJSON(t, land)); err != nil {
		t.Fatalf("regional: %v", err)
	}
	if err := vc.RecordLPISValidation(mustCtxFrom(ctx, "OpekepeMSP"), toJSON(t, land)); err != nil {
		t.Fatalf("lpis: %v", err)
	}
	if err := vc.CollectAuthorityValidations(mustCtxFrom(ctx, "OpekepeMSP"), appID); err != nil {
		t.Fatalf("collect: %v", err)
	}
	return ctx, stub, appID
}

// assessWith τρέχει την αξιολόγηση με την εμπλουτισμένη policy.
func assessWith(
	t *testing.T,
	declaredHa, validatedHa float64,
	requested, certified []string,
	summaryJSON string,
	category submodels.FarmerCategory,
	farmerJSON string,
) *submodels.EligibilityAssessment {
	t.Helper()
	return assessWithPolicy(t, schemePolicy(), declaredHa, validatedHa, requested, certified, summaryJSON, category, farmerJSON)
}

// assessWithPolicy είναι το assessWith με ρητή policy — χρειάζεται όπου δοκιμάζεται
// κλίμακα ποινών διαφορετική από αυτή του κοινού fixture.
func assessWithPolicy(
	t *testing.T,
	policy models.EligibilityPolicy,
	declaredHa, validatedHa float64,
	requested, certified []string,
	summaryJSON string,
	category submodels.FarmerCategory,
	farmerJSON string,
) *submodels.EligibilityAssessment {
	t.Helper()
	ctx, stub, appID := seedAppWithSchemes(t, declaredHa, validatedHa, requested, certified, category)
	crossChaincodeWithPolicy(t, stub, policy, summaryJSON, farmerJSON)
	got, err := (&contracts.EligibilityContract{}).AssessEligibility(ctx, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	return got
}

// assertBreakdownSumsToFinal είναι η ΚΕΝΤΡΙΚΗ ταυτότητα του νέου υπολογισμού: η
// ανάλυση ανά καθεστώς δεν είναι διακοσμητική κατανομή — ΕΙΝΑΙ το τελικό ποσό.
func assertBreakdownSumsToFinal(t *testing.T, a *submodels.EligibilityAssessment) {
	t.Helper()
	sum := 0.0
	for _, v := range a.SchemeAmounts {
		sum += v
	}
	if math.Abs(sum-a.FinalAmount) > 0.01 {
		t.Errorf("Σ SchemeAmounts = %.2f ≠ FinalAmount %.2f (ανάλυση %v)", sum, a.FinalAmount, a.SchemeAmounts)
	}
}

const entitlements20 = `{"totalCount":20,"activeCount":20,"totalValue":3000}` // 150 €/ha

func TestSchemeSupplements_AdditiveAndNotDecorative(t *testing.T) {
	// Ο ΠΥΡΗΝΑΣ ΤΟΥ ΛΠ-06: ο ίδιος αγρότης, με και χωρίς το οικολογικό καθεστώς.
	// Πριν, τα δύο ποσά ήταν ΤΑΥΤΟΣΗΜΑ (3.000 €) — το πρόγραμμα ήταν στολίδι.
	// Τώρα το ECO-ORGANIC προσθέτει 20 ha × 120 = 2.400 €.
	withoutEco := assessWith(t, 20, 20, []string{"BISS"}, []string{"BISS", "ECO-ORGANIC"},
		entitlements20, "", "")
	withEco := assessWith(t, 20, 20, []string{"BISS", "ECO-ORGANIC"}, []string{"BISS", "ECO-ORGANIC"},
		entitlements20, "", "")

	if withoutEco.FinalAmount != 3000 {
		t.Errorf("χωρίς ECO-ORGANIC: FinalAmount = %.2f, want 3000 (20 ha × 150)", withoutEco.FinalAmount)
	}
	if withEco.FinalAmount != 5400 {
		t.Errorf("με ECO-ORGANIC: FinalAmount = %.2f, want 5400 (3000 + 20 ha × 120)", withEco.FinalAmount)
	}
	if withEco.FinalAmount == withoutEco.FinalAmount {
		t.Error("το καθεστώς παραμένει διακοσμητικό — δήλωση και μη-δήλωση δίνουν το ίδιο ποσό")
	}
	if withEco.SchemeSupplementTotal != 2400 {
		t.Errorf("SchemeSupplementTotal = %.2f, want 2400", withEco.SchemeSupplementTotal)
	}
	if got := withEco.SchemeAmounts["BISS"]; got != 3000 {
		t.Errorf("SchemeAmounts[BISS] = %.2f, want 3000 (η βάση, όχι αναλογικό μερίδιο)", got)
	}
	if got := withEco.SchemeAmounts["ECO-ORGANIC"]; got != 2400 {
		t.Errorf("SchemeAmounts[ECO-ORGANIC] = %.2f, want 2400", got)
	}
	assertBreakdownSumsToFinal(t, withEco)
	assertBreakdownSumsToFinal(t, withoutEco)
}

func TestSchemeSupplements_MaxHectaresCap(t *testing.T) {
	// Το CRISS πληρώνει έως 50 ha: 95 ha δηλωμένα → 50 × 50 = 2.500 €, όχι 4.750 €.
	// (Ίδιο πλαφόν με το σενάριο #5 YOUNG_OVER_CAP του docs/13.)
	got := assessWith(t, 95, 95, []string{"BISS", "CRISS"}, []string{"BISS", "CRISS"},
		`{"totalCount":95,"activeCount":95,"totalValue":14250}`, "", "")

	if v := got.SchemeAmounts["CRISS"]; v != 2500 {
		t.Errorf("SchemeAmounts[CRISS] = %.2f, want 2500 (πλαφόν 50 ha × 50 €)", v)
	}
	if got.SchemeAmounts["BISS"] != 14250 {
		t.Errorf("SchemeAmounts[BISS] = %.2f, want 14250 (95 ha × 150)", got.SchemeAmounts["BISS"])
	}
	if got.FinalAmount != 16750 {
		t.Errorf("FinalAmount = %.2f, want 16750", got.FinalAmount)
	}
	assertBreakdownSumsToFinal(t, got)
}

func TestSchemeSupplements_MaxPaymentEurosCap(t *testing.T) {
	// Το πλαφόν σε ευρώ δαγκώνει ανεξάρτητα από τα εκτάρια:
	// 20 ha × 750 €/ha = 15.000 €, κόβεται στο maxPaymentEuros = 1.000 €.
	got := assessWith(t, 20, 20, []string{"BISS", "CIS-COTTON"}, []string{"BISS", "CIS-COTTON"},
		entitlements20, "", "")

	if v := got.SchemeAmounts["CIS-COTTON"]; v != 1000 {
		t.Errorf("SchemeAmounts[CIS-COTTON] = %.2f, want 1000 (πλαφόν ευρώ)", v)
	}
	if got.FinalAmount != 4000 {
		t.Errorf("FinalAmount = %.2f, want 4000 (3000 + 1000)", got.FinalAmount)
	}
	assertBreakdownSumsToFinal(t, got)
}

func TestSchemeSupplements_MultipleSchemesAllCount(t *testing.T) {
	// MULTI_COMBO (#25 docs/13): κάθε καθεστώς προσθέτει το δικό του, κανένα δεν
	// «τρώει» το μερίδιο άλλου — αυτό ήταν αδύνατο με την αναλογική κατανομή.
	got := assessWith(t, 20, 20,
		[]string{"BISS", "CRISS", "ECO-ORGANIC", "ANC"},
		[]string{"BISS", "CRISS", "ECO-ORGANIC", "ANC"},
		entitlements20, "", "")

	want := map[string]float64{
		"BISS":        3000, // 20 × 150
		"CRISS":       1000, // 20 × 50
		"ECO-ORGANIC": 2400, // 20 × 120
		"ANC":         3000, // 20 × 150
	}
	for scheme, w := range want {
		if got.SchemeAmounts[scheme] != w {
			t.Errorf("SchemeAmounts[%s] = %.2f, want %.2f", scheme, got.SchemeAmounts[scheme], w)
		}
	}
	if len(got.SchemeAmounts) != len(want) {
		t.Errorf("SchemeAmounts = %v, want ακριβώς %d καθεστώτα", got.SchemeAmounts, len(want))
	}
	if got.FinalAmount != 9400 {
		t.Errorf("FinalAmount = %.2f, want 9400", got.FinalAmount)
	}
	assertBreakdownSumsToFinal(t, got)
}

func TestSchemeSupplements_BaseSchemesNeverDoubleCounted(t *testing.T) {
	// BISS και CIS-YF δεν είναι συμπληρώματα. Το BISS είναι η βάση και το CIS-YF
	// υπολογίζεται από το youngFarmerBonus — αν διαβάζαμε και τα δικά τους πεδία από
	// τον κατάλογο καθεστώτων, ο νέος γεωργός θα πληρωνόταν δύο φορές.
	//
	// 3.9 ha: βάση 585 € · προσαύξηση ΝΓ 3.9 × 150 × 0,25 = 146,25 €.
	got := assessWith(t, 4, 3.9, []string{"BISS", "CIS-YF"}, []string{"BISS", "CIS-YF"},
		`{"totalCount":100,"activeCount":100,"totalValue":15000}`,
		submodels.FarmerYoung, `{"category":"YOUNG","degreeIpfs":"QmDiplomaCID"}`)

	if got.SchemeSupplementTotal != 0 {
		t.Errorf("SchemeSupplementTotal = %.2f, want 0 (μόνο BISS+CIS-YF δηλώθηκαν)", got.SchemeSupplementTotal)
	}
	if got.YoungFarmerSupplement != 146.25 {
		t.Errorf("YoungFarmerSupplement = %.2f, want 146.25", got.YoungFarmerSupplement)
	}
	if v := got.SchemeAmounts["BISS"]; v != 585 {
		t.Errorf("SchemeAmounts[BISS] = %.2f, want 585", v)
	}
	if v := got.SchemeAmounts["CIS-YF"]; v != 146.25 {
		t.Errorf("SchemeAmounts[CIS-YF] = %.2f, want 146.25 (η προσαύξηση, ΟΧΙ διπλή)", v)
	}
	if got.FinalAmount != 731.25 {
		t.Errorf("FinalAmount = %.2f, want 731.25", got.FinalAmount)
	}
	assertBreakdownSumsToFinal(t, got)
}

func TestSchemeSupplements_IncompatibleSchemePaysNothing(t *testing.T) {
	// Μερική έγκριση: ζητείται CIS-COTTON αλλά η Περιφέρεια δεν το πιστοποίησε σε
	// κανένα αγροτεμάχιο. Δεν πληρώνεται ΤΙΠΟΤΑ για αυτό — και η αίτηση δεν απορρίπτεται.
	got := assessWith(t, 20, 20,
		[]string{"BISS", "CIS-COTTON", "ANC"},
		[]string{"BISS", "ANC"},
		entitlements20, "", "")

	if len(got.IneligibleSchemes) != 1 || got.IneligibleSchemes[0] != "CIS-COTTON" {
		t.Errorf("IneligibleSchemes = %v, want [CIS-COTTON]", got.IneligibleSchemes)
	}
	if _, bad := got.SchemeAmounts["CIS-COTTON"]; bad {
		t.Error("το ασύμβατο CIS-COTTON πληρώθηκε — η μερική έγκριση δεν εφαρμόστηκε στα ευρώ")
	}
	if got.FinalAmount != 6000 {
		t.Errorf("FinalAmount = %.2f, want 6000 (3000 BISS + 3000 ANC, χωρίς βαμβάκι)", got.FinalAmount)
	}
	if got.Excluded {
		t.Error("ασύμβατο καθεστώς δεν πρέπει να αποκλείει την αίτηση")
	}
	assertBreakdownSumsToFinal(t, got)
}

func TestSchemeSupplements_UnknownAndValuelessSchemesIgnored(t *testing.T) {
	// Καθεστώς εκτός policy («GHOST») και καθεστώς χωρίς τιμή ανά εκτάριο («NO-VALUE»)
	// αγνοούνται σιωπηλά στον υπολογισμό — δεν σκάει, δεν πληρώνει, δεν μολύνει την
	// ανάλυση. Και τα δύο είναι πιστοποιημένα, άρα ΔΕΝ είναι «ασύμβατα».
	got := assessWith(t, 20, 20,
		[]string{"BISS", "GHOST", "NO-VALUE"},
		[]string{"BISS", "GHOST", "NO-VALUE"},
		entitlements20, "", "")

	if got.FinalAmount != 3000 {
		t.Errorf("FinalAmount = %.2f, want 3000 (μόνο η βάση)", got.FinalAmount)
	}
	if len(got.SchemeAmounts) != 1 {
		t.Errorf("SchemeAmounts = %v, want μόνο {BISS}", got.SchemeAmounts)
	}
	assertBreakdownSumsToFinal(t, got)
}

func TestSchemeSupplements_PenaltyAppliesOnceToSupplementsToo(t *testing.T) {
	// ΚΡΙΣΙΜΟ ΓΙΑ ΤΗ ΜΗ-ΠΑΛΙΝΔΡΟΜΗΣΗ: τα δικαιώματα έχουν ΗΔΗ κοπεί στο μισό (10 από 20)
	// για την ίδια 4% υπερ-δήλωση. Τα συμπληρώματα υπολογίζονται στα ΙΔΙΑ eligibleHa
	// (=10), άρα η ποινή μετράει μία φορά και στο CRISS: 10 × 50 = 500 €, όχι 250 €.
	// Είναι το σενάριο #9 PENALTY_50 του docs/13.
	got := assessWith(t, 20.8, 20, []string{"BISS", "CRISS"}, []string{"BISS", "CRISS"},
		`{"totalCount":10,"activeCount":10,"totalValue":1500}`, "", "")

	if got.PenaltyFraction != 0.5 {
		t.Fatalf("PenaltyFraction = %.2f, want 0.5", got.PenaltyFraction)
	}
	if got.EligibleHa != 10 {
		t.Fatalf("EligibleHa = %.2f, want 10", got.EligibleHa)
	}
	if v := got.SchemeAmounts["CRISS"]; v != 500 {
		t.Errorf("SchemeAmounts[CRISS] = %.2f, want 500 (διπλή ποινή θα έδινε 250)", v)
	}
	if got.FinalAmount != 2000 {
		t.Errorf("FinalAmount = %.2f, want 2000 (1500 βάση + 500 CRISS)", got.FinalAmount)
	}
	// Η μείωση ΑΥΤΟΥ του σταδίου είναι μηδενική (η ποινή πέρασε στα δικαιώματα) — το
	// μήνυμα «έχει ήδη εφαρμοστεί στα δικαιώματά σας» στην πύλη κρίνεται πάνω σε αυτό.
	if got.PenaltyAmount != 0 {
		t.Errorf("PenaltyAmount = %.2f, want 0 (η ποινή είχε ήδη περάσει στα δικαιώματα)", got.PenaltyAmount)
	}
	assertBreakdownSumsToFinal(t, got)
}

func TestSchemeSupplements_PenaltyOnEAEOnlyCutsSupplementsToo(t *testing.T) {
	// Η ΚΕΡΚΟΠΟΡΤΑ από την άλλη πλευρά: τα δικαιώματα δηλώθηκαν σωστά (20 ενεργά) και
	// η υπερ-δήλωση γίνεται ΜΟΝΟ στην ΕΑΕ. Τότε η ποινή κόβει κανονικά ΚΑΙ τα
	// συμπληρώματα: eligibleHa = 10 → CRISS 500 €, όχι 1.000 €.
	got := assessWith(t, 22, 20, []string{"BISS", "CRISS"}, []string{"BISS", "CRISS"},
		entitlements20, "", "")

	if got.EligibleHa != 10 {
		t.Fatalf("EligibleHa = %.2f, want 10", got.EligibleHa)
	}
	if v := got.SchemeAmounts["CRISS"]; v != 500 {
		t.Errorf("SchemeAmounts[CRISS] = %.2f, want 500 (ατιμωρησία θα έδινε 1000)", v)
	}
	if got.FinalAmount != 2000 {
		t.Errorf("FinalAmount = %.2f, want 2000", got.FinalAmount)
	}
	// Εδώ η μείωση ΥΠΑΡΧΕΙ και μετριέται στη βάση: 3.000 − 1.500 = 1.500 €.
	if got.PenaltyAmount != 1500 {
		t.Errorf("PenaltyAmount = %.2f, want 1500", got.PenaltyAmount)
	}
	if got.GrossAmount-got.PenaltyAmount != got.NetEligibleAmount {
		t.Errorf("η ταυτότητα net = gross − penalty έσπασε: %.2f − %.2f ≠ %.2f",
			got.GrossAmount, got.PenaltyAmount, got.NetEligibleAmount)
	}
	assertBreakdownSumsToFinal(t, got)
}

func TestSchemeSupplements_FullPenaltyZeroesEverything(t *testing.T) {
	// Ποινή 100% ΧΩΡΙΣ αποκλεισμό (σενάριο #10 PENALTY_100): eligibleHa = 0 ⇒ κανένα
	// συμπλήρωμα δεν γεννιέται. Η προσθετικότητα ΔΕΝ ανοίγει διαδρομή πληρωμής σε
	// τιμωρημένο αγρότη — αυτό είναι το πιο επικίνδυνο σενάριο της αλλαγής.
	//
	// Το κοινό fixture δεν έχει βαθμίδα «ποινή 100% χωρίς αποκλεισμό», η ενεργή μας
	// ΚΑΠ όμως έχει (απόκλιση 20–50%) — γι' αυτό μπαίνει εδώ ρητά.
	policy := schemePolicy()
	policy.PenaltyRules = []models.PenaltyRule{
		{MaxDiffPercent: 0.03, PenaltyFactor: 0},
		{MaxDiffPercent: 0.2, PenaltyFactor: 0.5},
		{MaxDiffPercent: 0.5, PenaltyFactor: 1},
		{MaxDiffPercent: 1, PenaltyFactor: -1},
	}
	got := assessWithPolicy(t, policy, 24.4, 20,
		[]string{"BISS", "CRISS", "ECO-ORGANIC"},
		[]string{"BISS", "CRISS", "ECO-ORGANIC"},
		entitlements20, "", "")

	// ΛΠ-13 — η έκβαση άλλαξε ΣΚΟΠΙΜΑ: η αίτηση τερματίζεται πλέον ως απορριφθείσα.
	//
	// Μέχρι τώρα το Excluded έμενε false (ο penaltyFactor είναι 1,0, όχι −1), οπότε η
	// αίτηση προχωρούσε σε έγκριση, εντολή πληρωμής και εκτέλεση — για ποσό μηδέν. Ο
	// αγρότης έβλεπε «Εγκρίθηκε» και περίμενε χρήματα που δεν θα έρχονταν ποτέ.
	//
	// Το ΚΛΙΜΑΚΙΟ παραμένει διακριτό στο audit trail: PenaltyFraction = 1 (ποινή που
	// απορρόφησε το ποσό), με δικό του κωδικό, ξεχωριστό από τον αποκλεισμό λόγω
	// απόκλισης >50% που ελέγχει το TestSchemeSupplements_ExclusionPaysNothing.
	if got.PenaltyFraction != 1 {
		t.Fatalf("PenaltyFraction = %.2f, want 1 (απόκλιση 22%% — το κλιμάκιο πρέπει να καταγράφεται)", got.PenaltyFraction)
	}
	if !got.Excluded {
		t.Fatalf("Excluded = false, want true — μηδενικό πληρωτέο δεν προχωράει ως εγκεκριμένη αίτηση")
	}
	if got.ExclusionCode != submodels.RejectionFullyPenalised {
		t.Errorf("ExclusionCode = %q, want %q — η ποινή που απορρόφησε το ποσό δεν είναι αποκλεισμός απόκλισης",
			got.ExclusionCode, submodels.RejectionFullyPenalised)
	}
	if got.EligibleHa != 0 {
		t.Fatalf("EligibleHa = %.2f, want 0", got.EligibleHa)
	}
	if got.SchemeSupplementTotal != 0 || len(got.SchemeAmounts) != 0 {
		t.Errorf("συμπληρώματα = %.2f / %v, want 0 / κενό", got.SchemeSupplementTotal, got.SchemeAmounts)
	}
	if got.FinalAmount != 0 {
		t.Errorf("FinalAmount = %.2f, want 0", got.FinalAmount)
	}
}

func TestSchemeSupplements_ExclusionPaysNothing(t *testing.T) {
	// Πλήρης αποκλεισμός (>50% απόκλιση, σενάριο #11 EXCLUDED_DIFF): πρόωρη επιστροφή
	// ΠΡΙΝ τον υπολογισμό συμπληρωμάτων.
	got := assessWith(t, 40, 20, []string{"BISS", "ECO-ORGANIC"}, []string{"BISS", "ECO-ORGANIC"},
		entitlements20, "", "")

	if !got.Excluded {
		t.Fatalf("Excluded = false, want true για απόκλιση 100%%")
	}
	if got.FinalAmount != 0 || len(got.SchemeAmounts) != 0 || got.SchemeSupplementTotal != 0 {
		t.Errorf("αποκλεισμένη αίτηση: amount=%.2f schemes=%v supplements=%.2f, want 0/κενό/0",
			got.FinalAmount, got.SchemeAmounts, got.SchemeSupplementTotal)
	}
}

func TestSchemeSupplements_EscalationJudgedOnRealPayable(t *testing.T) {
	// Η κλιμάκωση κρίνεται στο ΠΡΑΓΜΑΤΙΚΟ πληρωτέο: 30 ha × 150 = 4.500 € είναι ΚΑΤΩ
	// από το όριο 5.000 €, αλλά με το ANC (+30 × 150 = 4.500 €) το σύνολο πάει στα
	// 9.000 € και η αίτηση ΠΡΕΠΕΙ να κλιμακωθεί — αλλιώς ένα ποσό διπλάσιο του ορίου
	// θα περνούσε χωρίς τη γνώμη του Υπουργείου.
	ctx, stub, appID := seedAppWithSchemes(t, 30, 30,
		[]string{"BISS", "ANC"}, []string{"BISS", "ANC"}, "")
	crossChaincodeWithPolicy(t, stub, schemePolicy(),
		`{"totalCount":30,"activeCount":30,"totalValue":4500}`, "")

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(ctx, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if got.FinalAmount != 9000 {
		t.Fatalf("FinalAmount = %.2f, want 9000", got.FinalAmount)
	}
	if !got.RequiresEscalation {
		t.Error("η κλιμάκωση κρίθηκε πάνω στη βάση αντί στο πληρωτέο — 9.000 € > 5.000 €")
	}
	if stub.Endorsements[submodels.PrefixApplication+"::"+appID] == nil {
		t.Error("κλιμακωμένη αίτηση χωρίς SBE lock AND(OpekepeMSP,MinistryMSP)")
	}
}

func TestSchemeSupplements_DenormalizedOntoApplication(t *testing.T) {
	// Τα portals διαβάζουν την ΑΙΤΗΣΗ, όχι το assessment. Αν τα πεδία δεν περάσουν
	// εκεί, η ανάλυση δεν φτάνει ποτέ στην οθόνη του αγρότη.
	ctx, stub, appID := seedAppWithSchemes(t, 20, 20,
		[]string{"BISS", "ECO-ORGANIC"}, []string{"BISS", "ECO-ORGANIC"}, "")
	crossChaincodeWithPolicy(t, stub, schemePolicy(), entitlements20, "")

	if _, err := (&contracts.EligibilityContract{}).AssessEligibility(ctx, appID); err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	raw, err := (&contracts.ApplicationContract{}).GetApplicationStatus(ctx, appID)
	if err != nil {
		t.Fatalf("GetApplicationStatus(): %v", err)
	}
	var app submodels.SubsidyApplication
	if err := json.Unmarshal([]byte(raw), &app); err != nil {
		t.Fatalf("unmarshal application: %v", err)
	}
	if app.NetAmount != 5400 {
		t.Errorf("app.NetAmount = %.2f, want 5400", app.NetAmount)
	}
	if app.EligibleAmount != 3000 {
		t.Errorf("app.EligibleAmount = %.2f, want 3000 (μικτή βάση, χωρίς συμπληρώματα)", app.EligibleAmount)
	}
	if app.SupplementAmount != 2400 {
		t.Errorf("app.SupplementAmount = %.2f, want 2400", app.SupplementAmount)
	}
	if app.SchemeAmounts["ECO-ORGANIC"] != 2400 {
		t.Errorf("app.SchemeAmounts = %v, want ECO-ORGANIC 2400", app.SchemeAmounts)
	}
	if app.PenaltyAmount != 0 {
		t.Errorf("app.PenaltyAmount = %.2f, want 0", app.PenaltyAmount)
	}
}
