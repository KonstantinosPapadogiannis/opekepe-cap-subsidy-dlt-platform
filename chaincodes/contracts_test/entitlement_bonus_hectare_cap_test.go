package chaincodes_test

import (
	"testing"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
	"OPEKEPE-HLF/chaincode/models"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// ΛΠ-02 — ΤΟ ΠΛΑΦΟΝ ΕΚΤΑΡΙΩΝ ΤΗΣ ΠΡΟΣΑΥΞΗΣΗΣ ΙΣΧΥΕ ΣΤΑ ΧΡΗΜΑΤΑ, ΟΧΙ ΣΤΑ ΔΙΚΑΙΩΜΑΤΑ.
//
// Η προσαύξηση νέου γεωργού είναι ΕΝΑΣ κανόνας που εμφανίζεται σε δύο σημεία:
//
//	subsidy-chaincode  → επιπλέον ΕΥΡΩ,      με πλαφόν youngFarmerBonus.maxHectares
//	entitlement-chain. → επιπλέον ΔΙΚΑΙΩΜΑΤΑ, ΧΩΡΙΣ κανένα πλαφόν εκταρίων
//
// Το ποσοστό εφαρμοζόταν εδώ σε ΟΛΟΚΛΗΡΗ τη βάση, όσο μεγάλη κι αν ήταν: αγρότης με
// 466 ha έπαιρνε προσαύξηση υπολογισμένη σε 466 ha στα δικαιώματα, ενώ η πληρωμή του
// την υπολόγιζε σε 90. Τα δικαιώματα υπόσχονταν ό,τι η ΕΑΕ δεν πλήρωνε.
//
// Το maxEntitlementsPerFarmer ΔΕΝ κάλυπτε το κενό: είναι απόλυτο ταβάνι ανά αγρότη
// (fixture: 100) και έκοβε μόνο όσους το έφταναν συνολικά, αφήνοντας ανέγγιχτη κάθε
// ενδιάμεση περίπτωση.
//
// Το fixture ορίζει youngFarmerBonus.maxHectares = 25 (βλ. basePolicy).

const bonusCapHa = 25.0 // το πλαφόν του fixture

// requestOfHa αίτημα με δηλωμένα ΑΚΡΙΒΩΣ όσα θα επιβεβαιώσει το ΛΠΙΣ → μηδέν ποινή,
// ώστε κάθε διαφορά στα δικαιώματα να οφείλεται αποκλειστικά στο πλαφόν της προσαύξησης.
func requestOfHa(afm string, ha float64) localmodels.EntitlementRequest {
	return localmodels.EntitlementRequest{
		FarmerID:  afm,
		KAPPeriod: "2023-2027",
		DeclaredParcels: []localmodels.DeclaredParcel{
			{ParcelID: "GR-1", Hectares: ha / 2, LandUseCode: "ARABLE"},
			{ParcelID: "GR-2", Hectares: ha / 2, LandUseCode: "PASTURE"},
		},
	}
}

// seedYoungRequestOfHa στήνει τη διαδρομή μέχρι την κατανομή για νέο γεωργό εντός
// ηλικίας (36 ετών το 2026), με τη δοσμένη έκταση.
func seedYoungRequestOfHa(t *testing.T, ha float64) (*contractapi.TransactionContext, *mocks.Stub) {
	t.Helper()
	ctx, stub := ctxStub("OpekepeMSP")

	stub.State[models.PrefixFarmer+"::800000001"] = []byte(toJSON(t, youngFarmerAged("800000001", 1990)))

	openEntCampaign(t, ctx)
	if err := (&contracts.EntitlementRequestContract{}).SubmitEntitlementRequest(ctx, toJSON(t, requestOfHa("800000001", ha))); err != nil {
		t.Fatalf("SubmitEntitlementRequest: %v", err)
	}
	closeEntCampaign(t, ctx)
	verifyBothAt(t, ctx, ha)
	stubActivePolicy(t, stub)
	return ctx, stub
}

// TestApproveNationalAllocation_BonusCappedByMaxHectares η βάση της προσαύξησης κόβεται
// στο ίδιο πλαφόν με την ΕΑΕ.
func TestApproveNationalAllocation_BonusCappedByMaxHectares(t *testing.T) {
	cases := []struct {
		name        string
		ha          float64
		wantBase    int
		wantBonus   int
		wantCapped  bool
		oldBehavior string
	}{
		{
			// 60 ha: και οι δύο υπολογισμοί μένουν κάτω από το ταβάνι των 100
			// δικαιωμάτων, ώστε η διαφορά να είναι ορατή και να μην τη σκεπάζει
			// το maxEntitlementsPerFarmer.
			name: "60 ha — η βάση κόβεται στα 25", ha: 60,
			wantBase: 60, wantBonus: 6, wantCapped: true,
			oldBehavior: "floor(60 × 0,25) = 15 δικαιώματα προσαύξησης",
		},
		{
			name: "8 ha — κάτω από το πλαφόν, τίποτα δεν αλλάζει", ha: 8,
			wantBase: 8, wantBonus: 2, wantCapped: false,
			oldBehavior: "ίδιο: floor(8 × 0,25) = 2",
		},
		{
			// Ακριβώς στο πλαφόν: δεν θεωρείται περικοπή.
			name: "25 ha — ΑΚΡΙΒΩΣ στο πλαφόν", ha: 25,
			wantBase: 25, wantBonus: 6, wantCapped: false,
			oldBehavior: "ίδιο: floor(25 × 0,25) = 6",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, stub := seedYoungRequestOfHa(t, tc.ha)

			if _, err := (&contracts.EntitlementAllocationContract{}).
				ApproveNationalAllocation(mustCtxFrom(ctx, "MinistryMSP"), reqID); err != nil {
				t.Fatalf("ApproveNationalAllocation: %v", err)
			}
			alloc := readAllocation(t, stub)

			if alloc.BaseCount != tc.wantBase {
				t.Errorf("BaseCount = %d, want %d — τα ΒΑΣΙΚΑ δικαιώματα δεν αγγίζονται", alloc.BaseCount, tc.wantBase)
			}
			if alloc.BonusCount != tc.wantBonus {
				t.Errorf("BonusCount = %d, want %d (παλιά: %s)", alloc.BonusCount, tc.wantBonus, tc.oldBehavior)
			}
			if alloc.CappedBonusByMaxHectares != tc.wantCapped {
				t.Errorf("CappedBonusByMaxHectares = %v, want %v", alloc.CappedBonusByMaxHectares, tc.wantCapped)
			}
			if alloc.AllocatedCount != tc.wantBase+tc.wantBonus {
				t.Errorf("AllocatedCount = %d, want %d", alloc.AllocatedCount, tc.wantBase+tc.wantBonus)
			}
			// Η περικοπή της προσαύξησης δεν είναι ποινή και δεν αποκλείει ποτέ.
			if alloc.Excluded || alloc.PenaltyFraction != 0 {
				t.Errorf("excluded=%v penalty=%.2f — το πλαφόν δεν είναι ποινή", alloc.Excluded, alloc.PenaltyFraction)
			}
		})
	}
}

// TestApproveNationalAllocation_BonusCapMatchesSubsidy το πλαφόν των δικαιωμάτων και το
// πλαφόν των ευρώ διαβάζουν το ΙΔΙΟ πεδίο πολιτικής — αλλιώς οι δύο αλυσίδες ξαναποκλίνουν.
func TestApproveNationalAllocation_BonusCapMatchesSubsidy(t *testing.T) {
	ctx, stub := seedYoungRequestOfHa(t, 60)

	if _, err := (&contracts.EntitlementAllocationContract{}).
		ApproveNationalAllocation(mustCtxFrom(ctx, "MinistryMSP"), reqID); err != nil {
		t.Fatalf("ApproveNationalAllocation: %v", err)
	}
	alloc := readAllocation(t, stub)

	// Η βάση της προσαύξησης είναι min(έκταση, policy.youngFarmerBonus.maxHectares) —
	// ακριβώς ο τύπος που εφαρμόζει το subsidy-chaincode στο βήμα 9.
	policy := basePolicy("CAP-2026-v1")
	wantBonusBase := policy.YoungFarmerBonus.MaxHectares
	if wantBonusBase != bonusCapHa {
		t.Fatalf("fixture drift: policy.YoungFarmerBonus.MaxHectares = %.0f, το test υποθέτει %.0f", wantBonusBase, bonusCapHa)
	}
	want := int(wantBonusBase * policy.EntitlementRules.YoungFarmerBonusFactor)
	if alloc.BonusCount != want {
		t.Errorf("BonusCount = %d, want %d = floor(%.0f ha × %.2f)",
			alloc.BonusCount, want, wantBonusBase, policy.EntitlementRules.YoungFarmerBonusFactor)
	}
}
