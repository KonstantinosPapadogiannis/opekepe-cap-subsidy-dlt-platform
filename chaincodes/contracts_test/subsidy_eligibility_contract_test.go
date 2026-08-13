// Adversarial + happy-path coverage for subsidy-chaincode EligibilityContract
// (AssessEligibility, CalculateEligibleAmount). AssessEligibility is the cross-
// chaincode heart of the flow: it reads policy (policy-chaincode) and entitlements
// (entitlement-chaincode) via InvokeChaincode, applies exclusion/penalty logic, and
// — critically — locks the application key with AND(OpekepeMSP,MinistryMSP) state-
// based endorsement when the amount crosses the escalation threshold. The escalation
// test asserts that lock is actually set (the anti-"escalation bypass" guarantee).
package chaincodes_test

import (
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
	submodels "OPEKEPE-HLF/chaincode/subsidy-chaincode/models"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// crossChaincode wires InvokeChaincode to return the shared basePolicy for
// policy-chaincode and the given entitlement summary (status 200) — or a 500
// "no entitlements" when summaryJSON is empty — for entitlement-chaincode.
func crossChaincode(t *testing.T, stub *mocks.Stub, summaryJSON string) {
	t.Helper()
	policyJSON := marshal(t, basePolicy("CAP-2026-v1"))
	stub.InvokeChaincodeFunc = func(name string, args [][]byte, channel string) *peer.Response {
		switch name {
		case "policy-chaincode":
			return &peer.Response{Status: 200, Payload: []byte(policyJSON)}
		case "entitlement-chaincode":
			if summaryJSON == "" {
				return &peer.Response{Status: 500, Message: "no entitlements found"}
			}
			return &peer.Response{Status: 200, Payload: []byte(summaryJSON)}
		}
		return &peer.Response{Status: 500, Message: "unexpected chaincode " + name}
	}
}

// crossChaincodeWithFarmer is crossChaincode plus the farmer-registration lookup the
// CIS-YF supplement now performs. entitlement-chaincode answers TWO different calls in
// this flow, so dispatching on the chaincode name alone is no longer enough — the
// function name in args[0] decides which payload comes back. An empty farmerJSON
// simulates a registration lookup that fails outright.
func crossChaincodeWithFarmer(t *testing.T, stub *mocks.Stub, summaryJSON, farmerJSON string) {
	t.Helper()
	policyJSON := marshal(t, basePolicy("CAP-2026-v1"))
	stub.InvokeChaincodeFunc = func(name string, args [][]byte, channel string) *peer.Response {
		switch name {
		case "policy-chaincode":
			return &peer.Response{Status: 200, Payload: []byte(policyJSON)}
		case "entitlement-chaincode":
			if len(args) > 0 && strings.HasPrefix(string(args[0]), "FarmerContract:") {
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

// seedAssessableApp builds an application declaring declaredHa, drives it through
// completeness + tax/land validations (at the given statuses, land confirming
// validatedHa) to VALIDATION_COMPLETE, and returns it ready for assessment.
func seedAssessableApp(t *testing.T, declaredHa, validatedHa float64, taxStatus, landStatus submodels.VerificationStatus) (*contractapi.TransactionContext, *mocks.Stub, string) {
	t.Helper()
	return seedAssessableAppAs(t, declaredHa, validatedHa, taxStatus, landStatus, "")
}

// seedAssessableAppAs is seedAssessableApp with the category the tax authority confirms
// made explicit — the precondition that opens the CIS-YF supplement branch. The empty
// string reproduces the previous behaviour exactly (TaxValidation.ConfirmedCategory's
// zero value), so every existing caller is unaffected.
func seedAssessableAppAs(t *testing.T, declaredHa, validatedHa float64, taxStatus, landStatus submodels.VerificationStatus, confirmedCategory submodels.FarmerCategory) (*contractapi.TransactionContext, *mocks.Stub, string) {
	t.Helper()
	ctx, stub := ctxStub("OpekepeMSP")
	openSubCampaign(t, ctx, 2026)
	app := baseSubsidyApp("800000001", 2026)
	app.DeclaredParcels[0].DeclaredHa = declaredHa
	ac := &contracts.ApplicationContract{}
	appID := stub.TxID
	if err := ac.RegisterApplication(ctx, toJSON(t, app)); err != nil {
		t.Fatalf("register: %v", err)
	}
	closeSubCampaign(t, ctx, 2026)
	if err := ac.ValidateCompleteness(ctx, appID); err != nil {
		t.Fatalf("validate completeness: %v", err)
	}
	vc := &contracts.ValidationContract{}
	tax := taxValidation(appID, taxStatus)
	tax.ConfirmedCategory = confirmedCategory
	if err := vc.RecordTaxValidation(mustCtxFrom(ctx, "AAADEMSP"), toJSON(t, tax)); err != nil {
		t.Fatalf("tax: %v", err)
	}
	land := submodels.LandValidation{ApplicationID: appID, FarmerID: "800000001", Status: landStatus, ValidatedHa: validatedHa}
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

func TestAssessEligibility_WrongMSPAndStatus(t *testing.T) {
	c := &contracts.EligibilityContract{}

	// IMPERSONATION.
	base, _, appID := seedAssessableApp(t, 4, 3.9, submodels.VerificationApproved, submodels.VerificationApproved)
	if _, err := c.AssessEligibility(mustCtxFrom(base, "MinistryMSP"), appID); err == nil || !strings.Contains(err.Error(), "only OpekepeMSP") {
		t.Fatalf("wrong-MSP error = %v, want substring %q", err, "only OpekepeMSP")
	}

	// STATE: an application that isn't VALIDATION_COMPLETE can't be assessed.
	ctx, _ := ctxStub("OpekepeMSP")
	freshID := registerApp(t, ctx, "800000002", 2026)
	if _, err := c.AssessEligibility(ctx, freshID); err == nil || !strings.Contains(err.Error(), "must be VALIDATION_COMPLETE") {
		t.Fatalf("wrong-status error = %v, want substring %q", err, "must be VALIDATION_COMPLETE")
	}
}

func TestAssessEligibility_RejectedValidationExcludes(t *testing.T) {
	// NEGATIVE PATH: a REJECTED tax validation yields an excluded, zero-amount
	// assessment — the money path can't be reached past a failed authority check.
	base, stub, appID := seedAssessableApp(t, 4, 3.9, submodels.VerificationRejected, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if !got.Excluded || got.FinalAmount != 0 {
		t.Errorf("assessment = excluded %v/amount %.2f, want excluded=true/amount=0", got.Excluded, got.FinalAmount)
	}
}

func TestAssessEligibility_NoEntitlementsExcludes(t *testing.T) {
	// NEGATIVE PATH: no active entitlements → excluded (can't pay a farmer with zero
	// entitlements even if the validations passed).
	base, stub, appID := seedAssessableApp(t, 4, 3.9, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, "") // entitlement-chaincode returns "no entitlements"

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if !got.Excluded {
		t.Errorf("assessment excluded = %v, want true for zero entitlements", got.Excluded)
	}
}

func TestAssessEligibility_HappyNoEscalation(t *testing.T) {
	// Small amount (≈ 3.9ha × 150 €/ha ≈ 585 €) stays below the 5000 € escalation
	// threshold: assessed, not excluded, and NOT locked.
	base, stub, appID := seedAssessableApp(t, 4, 3.9, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if got.Excluded || got.FinalAmount <= 0 {
		t.Errorf("assessment = excluded %v/amount %.2f, want not-excluded/positive", got.Excluded, got.FinalAmount)
	}
	if got.RequiresEscalation {
		t.Error("small amount must not require escalation")
	}
	if stub.Endorsements[submodels.PrefixApplication+"::"+appID] != nil {
		t.Error("application key must NOT be SBE-locked when no escalation is required")
	}
}

func TestAssessEligibility_YoungFarmerSupplementRequiresRegistry(t *testing.T) {
	// CIS-YF DOUBLE KEY: the 25% supplement needs BOTH authorities to agree — the tax
	// authority confirming the category AND the registry holding a YOUNG record with a
	// diploma link an OPEKEPE officer already reviewed. Before this, the tax authority's
	// category alone was enough, so a farmer registered as a professional — who never
	// uploaded a degree and whom no human ever checked — collected the supplement.
	//
	// 3.9 ha × 150 €/ha × 0.25 = 146.25 €, well under the 25 ha bonus cap.
	const wantSupplement = 146.25

	cases := []struct {
		name       string
		farmerJSON string
		want       float64
	}{
		{
			// Both authorities agree and the diploma is on file — the supplement is due.
			name:       "registry YOUNG with diploma",
			farmerJSON: `{"category":"YOUNG","degreeIpfs":"QmDiplomaCID"}`,
			want:       wantSupplement,
		},
		{
			// The exact bug this guards: registry says professional, so no supplement,
			// even though the tax authority derived YOUNG from the farmer's age.
			name:       "registry PROFESSIONAL",
			farmerJSON: `{"category":"PROFESSIONAL"}`,
			want:       0,
		},
		{
			// Registered YOUNG but with no diploma link: no officer ever saw a degree,
			// so the qualification half of CIS-YF is unproven — no supplement.
			name:       "registry YOUNG without diploma",
			farmerJSON: `{"category":"YOUNG","degreeIpfs":""}`,
			want:       0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base, stub, appID := seedAssessableAppAs(t, 4, 3.9,
				submodels.VerificationApproved, submodels.VerificationApproved, submodels.FarmerYoung)
			crossChaincodeWithFarmer(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`, tc.farmerJSON)

			got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
			if err != nil {
				t.Fatalf("AssessEligibility(): %v", err)
			}
			if got.YoungFarmerSupplement != tc.want {
				t.Errorf("YoungFarmerSupplement = %.2f, want %.2f", got.YoungFarmerSupplement, tc.want)
			}
			// Withholding the supplement must never exclude the application: the base
			// payment the farmer is entitled to as a professional still goes through.
			if got.Excluded || got.FinalAmount <= 0 {
				t.Errorf("assessment = excluded %v/amount %.2f, want not-excluded/positive", got.Excluded, got.FinalAmount)
			}
		})
	}
}

func TestAssessEligibility_RegistryLookupFailureIsHardError(t *testing.T) {
	// A failed registry lookup must NOT be read as "qualifies" — nor silently as "does
	// not qualify". The assessment fails loudly so the case is resolved administratively
	// instead of a wrong amount being written to the ledger.
	base, stub, appID := seedAssessableAppAs(t, 4, 3.9,
		submodels.VerificationApproved, submodels.VerificationApproved, submodels.FarmerYoung)
	crossChaincodeWithFarmer(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`, "")

	if _, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID); err == nil ||
		!strings.Contains(err.Error(), "registration") {
		t.Fatalf("AssessEligibility() error = %v, want a registration-lookup failure", err)
	}
}

func TestAssessEligibility_ProfessionalSkipsRegistryLookup(t *testing.T) {
	// The registry call lives INSIDE the young-farmer condition on purpose: the ordinary
	// professional path must not gain a new cross-chaincode call, and therefore not a new
	// way to fail. Here the registry would error if consulted — the assessment must still
	// succeed, proving it was never consulted.
	base, stub, appID := seedAssessableApp(t, 4, 3.9, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincodeWithFarmer(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`, "")

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(professional) unexpected error: %v", err)
	}
	if got.YoungFarmerSupplement != 0 {
		t.Errorf("YoungFarmerSupplement = %.2f, want 0 for a professional", got.YoungFarmerSupplement)
	}
}

func TestAssessEligibility_EscalationLocksApplicationKey(t *testing.T) {
	// ESCALATION-BYPASS GUARD: a large amount (50ha × 150 €/ha = 7500 € > 5000 €)
	// must both flag RequiresEscalation AND set an AND(OpekepeMSP,MinistryMSP)
	// state-based endorsement on the application key, so no single org can finalize.
	base, stub, appID := seedAssessableApp(t, 50, 50, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if !got.RequiresEscalation {
		t.Fatalf("amount %.2f should require escalation (threshold 5000)", got.FinalAmount)
	}
	if stub.Endorsements[submodels.PrefixApplication+"::"+appID] == nil {
		t.Error("escalated application key was not SBE-locked (SetStateValidationParameter not called)")
	}
}

func TestCalculateEligibleAmount(t *testing.T) {
	c := &contracts.EligibilityContract{}
	base, stub, appID := seedAssessableApp(t, 4, 3.9, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)

	if _, err := c.CalculateEligibleAmount(base, ""); err == nil || !strings.Contains(err.Error(), "applicationId is required") {
		t.Fatalf("empty-id error = %v, want substring %q", err, "applicationId is required")
	}
	if _, err := c.CalculateEligibleAmount(base, appID); err == nil || !strings.Contains(err.Error(), "run AssessEligibility first") {
		t.Fatalf("pre-assessment error = %v, want substring %q", err, "run AssessEligibility first")
	}

	if _, err := c.AssessEligibility(base, appID); err != nil {
		t.Fatalf("assess: %v", err)
	}
	amt, err := c.CalculateEligibleAmount(base, appID)
	if err != nil {
		t.Fatalf("CalculateEligibleAmount(): %v", err)
	}
	if amt <= 0 {
		t.Errorf("calculated amount = %.2f, want positive", amt)
	}
}

func TestAssessEligibility_SchemeCompatibilityFilter(t *testing.T) {
	// Έλεγχος συμβατότητας προγράμματος–αγροτεμαχίου: ζητούνται BISS+CIS-COTTON+ANC,
	// αλλά η Περιφέρεια πιστοποιεί μόνο BISS+ANC (το βαμβάκι δεν σηκώνεται στα αγροτεμάχια
	// του αγρότη). Το CIS-COTTON πρέπει να αφαιρεθεί (μερική έγκριση), ΟΧΙ να απορριφθεί.
	ctx, stub := ctxStub("OpekepeMSP")
	openSubCampaign(t, ctx, 2026)
	app := baseSubsidyApp("800000001", 2026)
	app.RequestedSchemes = []string{"BISS", "CIS-COTTON", "ANC"}
	app.DeclaredParcels[0].EligibleSchemes = []string{"BISS", "CIS-COTTON", "ANC"}
	ac := &contracts.ApplicationContract{}
	appID := stub.TxID
	if err := ac.RegisterApplication(ctx, toJSON(t, app)); err != nil {
		t.Fatalf("register: %v", err)
	}
	closeSubCampaign(t, ctx, 2026)
	if err := ac.ValidateCompleteness(ctx, appID); err != nil {
		t.Fatalf("completeness: %v", err)
	}
	vc := &contracts.ValidationContract{}
	if err := vc.RecordTaxValidation(mustCtxFrom(ctx, "AAADEMSP"), toJSON(t, taxValidation(appID, submodels.VerificationApproved))); err != nil {
		t.Fatalf("tax: %v", err)
	}
	// Η Περιφέρεια πιστοποιεί μόνο BISS + ANC (όχι CIS-COTTON).
	land := submodels.LandValidation{ApplicationID: appID, FarmerID: "800000001", Status: submodels.VerificationApproved, ValidatedHa: 3.9, CertifiedSchemes: []string{"BISS", "ANC"}}
	if err := vc.RecordRegionalLandValidation(mustCtxFrom(ctx, "RegionalMSP"), toJSON(t, land)); err != nil {
		t.Fatalf("regional: %v", err)
	}
	if err := vc.RecordLPISValidation(mustCtxFrom(ctx, "OpekepeMSP"), toJSON(t, land)); err != nil {
		t.Fatalf("lpis: %v", err)
	}
	if err := vc.CollectAuthorityValidations(mustCtxFrom(ctx, "OpekepeMSP"), appID); err != nil {
		t.Fatalf("collect: %v", err)
	}
	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(ctx, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if len(got.IneligibleSchemes) != 1 || got.IneligibleSchemes[0] != "CIS-COTTON" {
		t.Errorf("IneligibleSchemes = %v, want [CIS-COTTON]", got.IneligibleSchemes)
	}
	if _, bad := got.SchemeAmounts["CIS-COTTON"]; bad {
		t.Error("SchemeAmounts must not contain the ineligible CIS-COTTON")
	}
	if _, ok := got.SchemeAmounts["BISS"]; !ok {
		t.Error("SchemeAmounts must keep the compatible BISS")
	}
	if got.Excluded || got.FinalAmount <= 0 {
		t.Errorf("assessment excluded=%v amount=%.2f, want partial-approval/positive", got.Excluded, got.FinalAmount)
	}
}

func TestAssessEligibility_NoCertifiedSchemesFailOpen(t *testing.T) {
	// Fail-open: αν η Περιφέρεια δεν έστειλε CertifiedSchemes (κενό), δεν αφαιρείται
	// κανένα καθεστώς — δεν υπάρχει βάση για κρίση συμβατότητας.
	base, stub, appID := seedAssessableApp(t, 4, 3.9, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":100,"activeCount":100,"totalValue":15000}`)
	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if len(got.IneligibleSchemes) != 0 {
		t.Errorf("IneligibleSchemes = %v, want empty (fail-open)", got.IneligibleSchemes)
	}
}

// ── Ποινή υπερ-δήλωσης: εφαρμόζεται ΑΚΡΙΒΩΣ ΜΙΑ ΦΟΡΑ ────────────────────────────
//
// Η ίδια υπερ-δήλωση τιμωρείται σε δύο στάδια που τρέχουν σε διαφορετικά chaincodes:
// το entitlement-chaincode κόβει τον ΑΡΙΘΜΟ των δικαιωμάτων (ApproveNationalAllocation)
// και η ΕΑΕ κόβει το ΠΟΣΟ. Επειδή το ποσό υπολογίζεται πάνω στα ήδη κομμένα δικαιώματα,
// μια αφελής δεύτερη εφαρμογή του (1−ποινή) τιμωρούσε τον αγρότη δύο φορές:
// 20 ha με 4% απόκλιση → 10 δικαιώματα → 2.100 € → ξανά ×0,5 → 1.050 €.
//
// Τα τρία tests κλειδώνουν και τις τρεις πλευρές: καμία διπλή ποινή, καμία κερκόπορτα
// ατιμωρησίας, και καμία μεταβολή στην καθαρή διαδρομή χωρίς απόκλιση.

func TestAssessEligibility_PenaltyNotAppliedTwice(t *testing.T) {
	// Τα δικαιώματα έχουν ΗΔΗ κοπεί στο μισό (10 αντί 20) από το entitlement-chaincode
	// για την ίδια 4% υπερ-δήλωση. Η ΕΑΕ δεν επιτρέπεται να ξανακόψει το ίδιο ποσό.
	base, stub, appID := seedAssessableApp(t, 20.8, 20, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":10,"activeCount":10,"totalValue":1500}`) // 150 €/ha

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if got.PenaltyFraction != 0.5 {
		t.Fatalf("PenaltyFraction = %.2f, want 0.5 (η ποινή πρέπει να ΚΑΤΑΓΡΑΦΕΤΑΙ κανονικά)", got.PenaltyFraction)
	}
	// min(20.8, 20) = 20 · ×(1−0.5) = 10 · πλαφόν 10 δικαιώματα → 10 ha × 150 = 1500 €
	if got.FinalAmount != 1500 {
		t.Errorf("FinalAmount = %.2f, want 1500 (διπλή ποινή θα έδινε 750)", got.FinalAmount)
	}
	if got.EligibleHa != 10 {
		t.Errorf("EligibleHa = %.2f, want 10", got.EligibleHa)
	}
}

func TestAssessEligibility_PenaltyStillAppliesWhenEntitlementsWereNotCut(t *testing.T) {
	// Η ΚΕΡΚΟΠΟΡΤΑ: ο αγρότης δήλωσε σωστά στα δικαιώματα (20 ακέραια, ακόμη ενεργά)
	// και υπερ-δηλώνει ΜΟΝΟ στην ΕΑΕ. Εδώ καμία ποινή δεν έχει προηγηθεί, άρα η ΕΑΕ
	// ΠΡΕΠΕΙ να κόψει κανονικά — αλλιώς η υπερ-δήλωση μένει ατιμώρητη.
	base, stub, appID := seedAssessableApp(t, 22, 20, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":20,"activeCount":20,"totalValue":3000}`) // 150 €/ha

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	// min(22, 20) = 20 · ×(1−0.5) = 10 · πλαφόν 20 δικαιώματα → 10 ha × 150 = 1500 €
	if got.FinalAmount != 1500 {
		t.Errorf("FinalAmount = %.2f, want 1500 (χωρίς ποινή θα έδινε 3000 — ατιμωρησία)", got.FinalAmount)
	}
	if got.PenaltyAmount != 1500 {
		t.Errorf("PenaltyAmount = %.2f, want 1500", got.PenaltyAmount)
	}
	if got.GrossAmount-got.PenaltyAmount != got.NetEligibleAmount {
		t.Errorf("η ταυτότητα net = gross − penalty έσπασε: %.2f − %.2f ≠ %.2f",
			got.GrossAmount, got.PenaltyAmount, got.NetEligibleAmount)
	}
}

func TestAssessEligibility_NoDeviationIsUntouched(t *testing.T) {
	// Η καθαρή διαδρομή (απόκλιση 1%, εντός του 3% ανεκτού) πρέπει να μένει
	// ΑΠΑΡΑΛΛΑΚΤΗ: καμία ποινή, πλήρες ποσό επί των δικαιωμάτων.
	base, stub, appID := seedAssessableApp(t, 20.2, 20, submodels.VerificationApproved, submodels.VerificationApproved)
	crossChaincode(t, stub, `{"totalCount":20,"activeCount":20,"totalValue":3000}`) // 150 €/ha

	got, err := (&contracts.EligibilityContract{}).AssessEligibility(base, appID)
	if err != nil {
		t.Fatalf("AssessEligibility(): %v", err)
	}
	if got.PenaltyFraction != 0 || got.PenaltyAmount != 0 {
		t.Errorf("penalty = %.2f/%.2f, want 0/0 για απόκλιση εντός ανοχής", got.PenaltyFraction, got.PenaltyAmount)
	}
	if got.FinalAmount != 3000 {
		t.Errorf("FinalAmount = %.2f, want 3000 (20 ha × 150)", got.FinalAmount)
	}
}
