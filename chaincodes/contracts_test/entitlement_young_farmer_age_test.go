package chaincodes_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
	"OPEKEPE-HLF/chaincode/models"
	subcontracts "OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// ΛΠ-04 (ΔΕΥΤΕΡΟ ΜΙΣΟ) — Η ΠΡΟΣΑΥΞΗΣΗ ΕΛΗΓΕ ΣΤΗΝ ΕΑΕ, ΟΧΙ ΣΤΑ ΔΙΚΑΙΩΜΑΤΑ.
//
// Το `subsidy_young_farmer_age_test.go` κλείδωσε τη λήξη στην ΕΑΕ. Η κατανομή
// δικαιωμάτων όμως εξακολουθούσε να ρωτά ΜΟΝΟ «είναι YOUNG;» και να δίνει +25%:
//
//	if req.Category == localmodels.FarmerYoung {
//	    bonusCount = int(float64(baseCount) * bonusFactor)   // καμία ηλικία
//	}
//
// Ο ΙΔΙΟΣ αγρότης κρινόταν «υπερήλικας» από τη μία αλυσίδα και «νέος» από την άλλη.
//
// ΠΩΣ ΠΡΟΚΥΠΤΕΙ ΣΤΗΝ ΠΡΑΓΜΑΤΙΚΟΤΗΤΑ — ΚΑΙ ΓΙΑΤΙ ΤΟ TEST ΠΑΡΑΚΑΜΠΤΕΙ ΤΗΝ ΕΓΓΡΑΦΗ
//
// Το `RegisterFarmer` ΗΔΗ απορρίπτει YOUNG άνω των 40 (`validateFarmer`). Άρα ένας
// υπερήλικας νέος γεωργός ΔΕΝ μπορεί να γραφτεί — προκύπτει μόνο από κάποιον που
// γράφτηκε νόμιμα στα 38 και **γέρασε**. Η κατηγορία δεν λήγει ποτέ από μόνη της,
// και κανείς δεν ξαναρωτούσε.
//
// Γι' αυτό οι υπερήλικες περιπτώσεις γράφονται ΑΠΕΥΘΕΙΑΣ στο world state: είναι
// ακριβώς η εγγραφή που άφησε μια νόμιμη εγγραφή πριν από χρόνια.
//
// Το mock ξεκινά στο 2026-01-01, οπότε currentYear = 2026.

// Η βάση επιλέγεται ΩΣΤΕ Η ΠΡΟΣΑΥΞΗΣΗ ΝΑ ΕΙΝΑΙ ΟΡΑΤΗ.
//
// Με δηλωμένα == επίσημα δεν υπάρχει ποινή, οπότε base = floor(8.0) = 8 και
// bonus = floor(8 × 0.25) = 2. Το προηγούμενο fixture (base 2) έδινε
// floor(2 × 0.25) = 0 — δηλαδή «με προσαύξηση» και «χωρίς» κατέληγαν στον ΙΔΙΟ
// αριθμό και το test δεν μπορούσε να αποδείξει τίποτα.
const (
	youngBaseHa    = 8.0
	youngBaseCount = 8
	youngBonusCnt  = 2
)

// youngFarmerAged επιστρέφει ΝΕΟ ΓΕΩΡΓΟ με το δοσμένο έτος γέννησης.
// Το `degreeIpfs` είναι υποχρεωτικό για YOUNG (βλ. validateFarmer).
func youngFarmerAged(afm string, birthYear int) models.Farmer {
	f := baseFarmer(afm)
	f.DocType = "farmer"
	f.Category = models.FarmerYoung
	f.BirthYear = birthYear
	f.DegreeIPFS = "QmDiplomaCID"
	f.Active = true
	return f
}

// youngRequest αίτημα με δηλωμένα ΑΚΡΙΒΩΣ όσα θα επιβεβαιώσει το ΛΠΙΣ → μηδέν ποινή.
func youngRequest(afm string) localmodels.EntitlementRequest {
	return localmodels.EntitlementRequest{
		FarmerID:  afm,
		KAPPeriod: "2023-2027",
		DeclaredParcels: []localmodels.DeclaredParcel{
			{ParcelID: "GR-1", Hectares: 4.0, LandUseCode: "ARABLE"},
			{ParcelID: "GR-2", Hectares: 4.0, LandUseCode: "PASTURE"},
		},
	}
}

// verifyBothAt καταγράφει τις δύο επαληθεύσεις με τα δοσμένα επίσημα εκτάρια.
// Αντίγραφο του `recordBothVerifications` με παραμετρικό `eligibleHa` — εκείνο το
// έχει σταθερό στο 5.5, που παράγει ποινή και μηδενική προσαύξηση.
func verifyBothAt(t *testing.T, base *contractapi.TransactionContext, ha float64) {
	t.Helper()
	vc := &contracts.EntitlementVerificationContract{}
	if err := vc.RecordFarmerVerification(mustCtxFrom(base, "AAADEMSP"), toJSON(t, farmerVerif(localmodels.VerificationApproved))); err != nil {
		t.Fatalf("record farmer verif: %v", err)
	}
	land := map[string]any{"requestId": reqID, "farmerId": "800000001", "eligibleHa": ha, "parcelCount": 2}
	if err := vc.RecordRegionalLandData(mustCtxFrom(base, "RegionalMSP"), toJSON(t, land)); err != nil {
		t.Fatalf("record regional land: %v", err)
	}
	lpis := map[string]any{"requestId": reqID, "farmerId": "800000001", "status": string(localmodels.VerificationApproved), "eligibleHa": ha, "parcelCount": 2}
	if err := vc.RecordLPISConfirmation(mustCtxFrom(base, "OpekepeMSP"), toJSON(t, lpis)); err != nil {
		t.Fatalf("record LPIS: %v", err)
	}
}

// seedAgedYoungRequest στήνει τη διαδρομή μέχρι την κατανομή, με τον αγρότη
// γραμμένο ΑΠΕΥΘΕΙΑΣ στο state ώστε να μπορεί να είναι υπερήλικας.
func seedAgedYoungRequest(t *testing.T, birthYear int) (*contractapi.TransactionContext, *mocks.Stub) {
	t.Helper()
	ctx, stub := ctxStub("OpekepeMSP")

	stub.State[models.PrefixFarmer+"::800000001"] = []byte(toJSON(t, youngFarmerAged("800000001", birthYear)))

	openEntCampaign(t, ctx)
	if err := (&contracts.EntitlementRequestContract{}).SubmitEntitlementRequest(ctx, toJSON(t, youngRequest("800000001"))); err != nil {
		t.Fatalf("SubmitEntitlementRequest: %v", err)
	}
	closeEntCampaign(t, ctx)
	verifyBothAt(t, ctx, youngBaseHa)
	stubActivePolicy(t, stub)
	return ctx, stub
}

func readAllocation(t *testing.T, stub *mocks.Stub) localmodels.NationalAllocation {
	t.Helper()
	raw := stub.State[localmodels.PrefixAllocation+"::"+reqID]
	if raw == nil {
		t.Fatal("δεν γράφτηκε εγγραφή κατανομής")
	}
	var alloc localmodels.NationalAllocation
	if err := json.Unmarshal(raw, &alloc); err != nil {
		t.Fatalf("unmarshal allocation: %v", err)
	}
	return alloc
}

// TestApproveNationalAllocation_YoungFarmerAgeLimit η ηλικία κρίνεται σε ΚΑΘΕ κατανομή.
func TestApproveNationalAllocation_YoungFarmerAgeLimit(t *testing.T) {
	cases := []struct {
		name       string
		birthYear  int
		wantTotal  int
		wantExceed bool
		why        string
	}{
		{
			name: "36 ετών — άνετα εντός ορίου", birthYear: 1990,
			wantTotal: youngBaseCount + youngBonusCnt, wantExceed: false,
		},
		{
			name: "40 ετών — ΑΚΡΙΒΩΣ στο όριο, δικαιούται", birthYear: 1986,
			wantTotal: youngBaseCount + youngBonusCnt, wantExceed: false,
			why: "το όριο είναι «έως 40», όχι «κάτω από 40» — ίδια ερμηνεία με την ΕΑΕ",
		},
		{
			name: "41 ετών — μόλις εκτός, χάνει ΜΟΝΟ την προσαύξηση", birthYear: 1985,
			wantTotal: youngBaseCount, wantExceed: true,
			why: "παλιά: έπαιρνε κανονικά το +25%",
		},
		{
			name: "60 ετών — γράφτηκε νέος πριν από δεκαετίες", birthYear: 1966,
			wantTotal: youngBaseCount, wantExceed: true,
			why: "η ακραία περίπτωση που έκανε το κενό ορατό",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, stub := seedAgedYoungRequest(t, tc.birthYear)

			n, err := (&contracts.EntitlementAllocationContract{}).
				ApproveNationalAllocation(mustCtxFrom(ctx, "MinistryMSP"), reqID)
			if err != nil {
				t.Fatalf("ApproveNationalAllocation: %v", err)
			}
			if n != tc.wantTotal {
				t.Errorf("κατανεμήθηκαν %d δικαιώματα, αναμενόταν %d — %s", n, tc.wantTotal, tc.why)
			}

			alloc := readAllocation(t, stub)
			if alloc.YoungFarmerAgeExceeded != tc.wantExceed {
				t.Errorf("YoungFarmerAgeExceeded = %v, αναμενόταν %v", alloc.YoungFarmerAgeExceeded, tc.wantExceed)
			}
			// Η ΒΑΣΗ ΔΕΝ ΘΙΓΕΤΑΙ ΠΟΤΕ: η υπέρβαση ηλικίας δεν είναι παράβαση, ο
			// αγρότης απλώς παύει να δικαιούται ευνοϊκό καθεστώς.
			if alloc.BaseCount != youngBaseCount {
				t.Errorf("BaseCount = %d, αναμενόταν %d — η ηλικία δεν επιτρέπεται να αγγίξει τη βάση",
					alloc.BaseCount, youngBaseCount)
			}
		})
	}
}

// TestApproveNationalAllocation_ProfessionalUnaffected μη-παλινδρόμηση: ο
// επαγγελματίας δεν έπαιρνε ποτέ προσαύξηση και δεν βλέπει καμία αλλαγή.
func TestApproveNationalAllocation_ProfessionalUnaffected(t *testing.T) {
	ctx, stub := seedSubmittedRequest(t)
	recordBothVerifications(t, ctx, localmodels.VerificationApproved, localmodels.VerificationApproved)
	stubActivePolicy(t, stub)

	n, err := (&contracts.EntitlementAllocationContract{}).
		ApproveNationalAllocation(mustCtxFrom(ctx, "MinistryMSP"), reqID)
	if err != nil {
		t.Fatalf("ApproveNationalAllocation: %v", err)
	}
	if n != 2 {
		t.Errorf("κατανεμήθηκαν %d, αναμενόταν 2 — ο PROFESSIONAL δεν επηρεάζεται από το ΛΠ-04", n)
	}
	if alloc := readAllocation(t, stub); alloc.YoungFarmerAgeExceeded {
		t.Error("YoungFarmerAgeExceeded=true σε PROFESSIONAL — η σημαία αφορά μόνο νέους γεωργούς")
	}
}

// TestApproveNationalAllocation_MissingBirthYearFailsOpen άγνωστη ηλικία δεν στερεί
// δικαιώματα.
//
// Το `birthYear` είναι υποχρεωτικό και επικυρωμένο στην εγγραφή, οπότε το μηδέν
// προδίδει παλιά εγγραφή από rolling deploy — όχι πραγματικό δεδομένο. Fail-open
// κρατά ΑΚΡΙΒΩΣ την προηγούμενη συμπεριφορά αντί να τιμωρήσει δικαιούχο για πεδίο
// που δεν πρόλαβε να γραφτεί. Ίδια επιλογή με την ΕΑΕ.
func TestApproveNationalAllocation_MissingBirthYearFailsOpen(t *testing.T) {
	ctx, stub := seedAgedYoungRequest(t, 0)

	n, err := (&contracts.EntitlementAllocationContract{}).
		ApproveNationalAllocation(mustCtxFrom(ctx, "MinistryMSP"), reqID)
	if err != nil {
		t.Fatalf("ApproveNationalAllocation: %v", err)
	}
	if n != youngBaseCount+youngBonusCnt {
		t.Errorf("κατανεμήθηκαν %d, αναμενόταν %d — «δεν ξέρω» δεν σημαίνει «υπερήλικας»",
			n, youngBaseCount+youngBonusCnt)
	}
	if alloc := readAllocation(t, stub); alloc.YoungFarmerAgeExceeded {
		t.Error("YoungFarmerAgeExceeded=true με άγνωστο έτος — fail-open σημαίνει καμία σημαία")
	}
}

// TestApproveNationalAllocation_YoungFarmerAgeFromPolicy το όριο ΔΕΝ είναι σταθερό
// στον κώδικα — το ορίζει η ενεργή πολιτική.
//
// Ο ΙΔΙΟΣ αγρότης, η ΙΔΙΑ χρονιά, τρία διαφορετικά αποτελέσματα ανάλογα με το
// `youngFarmerBonus.maxAge`. Το `defaultYoungMaxAge = 40` είναι εφεδρεία για
// πολιτική που δεν το δηλώνει, όχι κανόνας. Ίδια συμπεριφορά με την ΕΑΕ.
func TestApproveNationalAllocation_YoungFarmerAgeFromPolicy(t *testing.T) {
	const birthYear = 1990 // 36 ετών το 2026

	cases := []struct {
		name       string
		maxAge     int
		wantTotal  int
		wantExceed bool
	}{
		{name: "όριο 40 (προεπιλογή) — 36 ετών δικαιούται", maxAge: 0,
			wantTotal: youngBaseCount + youngBonusCnt, wantExceed: false},
		{name: "όριο 35 — ο ΙΔΙΟΣ αγρότης δεν δικαιούται", maxAge: 35,
			wantTotal: youngBaseCount, wantExceed: true},
		{name: "όριο 45 — δικαιούται άνετα", maxAge: 45,
			wantTotal: youngBaseCount + youngBonusCnt, wantExceed: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, stub := seedAgedYoungRequest(t, birthYear)

			// Αντικατάσταση της ενεργής πολιτικής με μία που δηλώνει maxAge.
			p := basePolicy("CAP-2026-v1")
			p.YoungFarmerBonus.MaxAge = tc.maxAge
			policyJSON := marshal(t, p)
			stub.InvokeChaincodeFunc = func(name string, args [][]byte, channel string) *peer.Response {
				return &peer.Response{Status: 200, Payload: []byte(policyJSON)}
			}

			n, err := (&contracts.EntitlementAllocationContract{}).
				ApproveNationalAllocation(mustCtxFrom(ctx, "MinistryMSP"), reqID)
			if err != nil {
				t.Fatalf("ApproveNationalAllocation: %v", err)
			}
			if n != tc.wantTotal {
				t.Errorf("κατανεμήθηκαν %d, αναμενόταν %d με maxAge=%d", n, tc.wantTotal, tc.maxAge)
			}
			if alloc := readAllocation(t, stub); alloc.YoungFarmerAgeExceeded != tc.wantExceed {
				t.Errorf("YoungFarmerAgeExceeded = %v, αναμενόταν %v", alloc.YoungFarmerAgeExceeded, tc.wantExceed)
			}
		})
	}
}

// TestYoungFarmerAgeRule_ConsistentAcrossChaincodes ΤΟ ΑΝΑΛΛΟΙΩΤΟ ΠΟΥ ΕΣΠΑΣΕ.
//
// Το ΛΠ-04 δεν ήταν «λείπει ένας έλεγχος». Ήταν ότι **δύο αλυσίδες έδιναν
// διαφορετική απάντηση για τον ίδιο άνθρωπο την ίδια χρονιά**: η ΕΑΕ έκοβε την
// προσαύξηση στα 41, η κατανομή δικαιωμάτων τη συνέχιζε στα 60.
//
// Οι δύο υλοποιήσεις είναι ΣΚΟΠΙΜΑ χωριστές (ανεξάρτητα deployable chaincodes με
// δικά τους go modules — βλ. σχόλιο στο `youngFarmerAgeEligible`), οπότε τίποτα
// στον compiler δεν τις κρατά συγχρονισμένες. Αυτό το test είναι το μόνο που το
// κάνει: αν κάποιος αλλάξει το όριο, την ερμηνεία («έως» vs «κάτω από») ή το
// fail-open σε ΜΙΑ από τις δύο, σπάει εδώ — όχι σε παραγωγή, όχι σε λεφτά αγροτών.
func TestYoungFarmerAgeRule_ConsistentAcrossChaincodes(t *testing.T) {
	for _, birthYear := range []int{0, 1966, 1985, 1986, 1990, 2000} {
		t.Run(fmtBirthYear(birthYear), func(t *testing.T) {
			// ── Πλευρά ΕΑΕ ──
			subBase, subStub, appID := seedAssessableAppAs(t, 4, 3.9,
				submodels.VerificationApproved, submodels.VerificationApproved, submodels.FarmerYoung)
			crossChaincodeWithFarmer(t, subStub,
				`{"totalCount":100,"activeCount":100,"totalValue":15000}`, youngFarmerJSON(birthYear))
			assessment, err := (&subcontracts.EligibilityContract{}).AssessEligibility(subBase, appID)
			if err != nil {
				t.Fatalf("AssessEligibility: %v", err)
			}

			// ── Πλευρά δικαιωμάτων ──
			entCtx, entStub := seedAgedYoungRequest(t, birthYear)
			if _, err := (&contracts.EntitlementAllocationContract{}).
				ApproveNationalAllocation(mustCtxFrom(entCtx, "MinistryMSP"), reqID); err != nil {
				t.Fatalf("ApproveNationalAllocation: %v", err)
			}
			allocation := readAllocation(t, entStub)

			if assessment.YoungFarmerAgeExceeded != allocation.YoungFarmerAgeExceeded {
				t.Errorf("ΑΣΥΜΦΩΝΙΑ ΑΛΥΣΙΔΩΝ για έτος γέννησης %d: ΕΑΕ exceeded=%v, δικαιώματα exceeded=%v",
					birthYear, assessment.YoungFarmerAgeExceeded, allocation.YoungFarmerAgeExceeded)
			}
		})
	}
}

func fmtBirthYear(y int) string {
	if y == 0 {
		return "άγνωστο έτος"
	}
	return fmt.Sprintf("γεννηθείς %d", y)
}
