package contracts

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// EntitlementAllocationContract διαχειρίζεται την κατανομή δικαιωμάτων από το Υπουργείο.
// Endorsement: MinistryMSP μόνο.
type EntitlementAllocationContract struct {
	contractapi.Contract
}

// ApproveNationalAllocation το Υπουργείο οριστικοποιεί τις επαληθεύσεις ΚΑΙ εγκρίνει
// κατανομή δικαιωμάτων. Είναι ο ΜΟΝΟΣ (serial) writer του ENT_REQ key σε αυτή τη φάση:
// διαβάζει και τα δύο verification records (FARMER + LAND) — που γράφτηκαν ανεξάρτητα
// και παράλληλα από ΑΑΔΕ/Περιφέρεια-ΟΠΕΚΕΠΕ — και αποφασίζει. Έτσι αποφεύγεται το
// MVCC_READ_CONFLICT που προέκυπτε όταν οι παράλληλες επαληθεύσεις έγραφαν όλες το ENT_REQ.
//
// Συμπεριφορά (idempotent, ασφαλές να κληθεί και στα δύο events FARMER_VERIFIED/LAND_VERIFIED):
//   - αν λείπει κάποια επαλήθευση → benign error (θα ξανακληθεί στο επόμενο event)
//   - αν κάποια επαλήθευση είναι REJECTED → request → REJECTED, καμία κατανομή
//   - αλλιώς → βάση = min(δηλωμένα, επίσημα εκτάρια), ποινή/αποκλεισμός στην υπερδήλωση
//     μέσω policy.PenaltyRules (ασύμμετρα — η υποδήλωση δεν τιμωρείται), μετά
//     BaseCount = floor(βάση × (1−ποινή)), BonusCount = floor(base × bonus) αν YOUNG
//
// Επιστρέφει το πλήθος των κατανεμημένων δικαιωμάτων (0 αν rejected/no-op).
// State: ENT_ALLOC::{requestId} + ENT_REQ status. Event: NATIONAL_ALLOCATION_APPROVED
func (c *EntitlementAllocationContract) ApproveNationalAllocation(ctx contractapi.TransactionContextInterface, requestID string) (int, error) {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return 0, fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "MinistryMSP" {
		return 0, fmt.Errorf("only MinistryMSP can approve national allocation, got %s", mspID)
	}
	if requestID == "" {
		return 0, fmt.Errorf("requestId is required")
	}

	farmerId, kapPeriod, err := parseRequestID(requestID)
	if err != nil {
		return 0, err
	}

	req, reqKey, err := getEntitlementRequest(ctx, farmerId, kapPeriod)
	if err != nil {
		return 0, err
	}
	// Idempotency guards — benign on event replay / double-trigger.
	if req.Status == localmodels.RequestRejected {
		return 0, fmt.Errorf("request %s is in terminal status REJECTED", requestID)
	}
	if req.Status == localmodels.RequestAllocated || req.Status == localmodels.RequestCompleted {
		return 0, fmt.Errorf("request %s already allocated (status %s)", requestID, req.Status)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return 0, fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	// ── Finalize: διάβασε ΚΑΙ τις δύο επαληθεύσεις (single serial writer) ──────────
	farmerVerif, err := getFarmerVerification(ctx, requestID)
	if err != nil {
		return 0, err
	}
	landVerif, err := getFinalLandVerification(ctx, requestID)
	if err != nil {
		return 0, err
	}
	if farmerVerif == nil || landVerif == nil {
		// Μία τουλάχιστον επαλήθευση δεν έχει γραφτεί ακόμη — benign, θα ξανακληθεί.
		return 0, fmt.Errorf("request %s: both verifications not yet recorded before allocation", requestID)
	}
	// Αν οποιαδήποτε επαλήθευση απορρίφθηκε → request REJECTED, καμία κατανομή. Ο λόγος
	// (κωδικός + αιτία) αντιγράφεται στο ίδιο το αίτημα ώστε να είναι ορατός στον αγρότη.
	if farmerVerif.Status == localmodels.VerificationRejected || landVerif.Status == localmodels.VerificationRejected {
		req.RejectionCode, req.RejectionReason = rejectionDetail(farmerVerif, landVerif)
		if err := updateRequestStatus(ctx, req, reqKey, localmodels.RequestRejected, now); err != nil {
			return 0, err
		}
		return 0, nil
	}

	// Διάβασε την ενεργή policy
	policy, err := getActivePolicy(ctx)
	if err != nil {
		return 0, err
	}

	// Βάση κατανομής: min(δηλωμένα, επίσημα επαληθευμένα εκτάρια) — ασύμμετρη ποινή
	// κατά Καν. (ΕΕ) 640/2014 άρ. 19. Η υποδήλωση δεν τιμωρείται: ο αγρότης παίρνει
	// δικαιώματα για όσα ο ίδιος δήλωσε, όχι για τα (μεγαλύτερα) επίσημα εκτάρια. Η
	// υπερδήλωση τιμωρείται αναλογικά — ή αποκλείεται πλήρως αν η απόκλιση είναι πολύ
	// μεγάλη — μέσω των PenaltyRules της ενεργής policy (ίδιος μηχανισμός με το
	// subsidy-chaincode's AssessEligibility, για συνέπεια μεταξύ των δύο chaincodes).
	eligibleHa := math.Min(req.TotalDeclaredHa, landVerif.EligibleHa)
	diffPct := hectareDiffPct(req.TotalDeclaredHa, landVerif.EligibleHa)
	penaltyFraction, excluded := applyPenaltyRules(policy, diffPct)

	// ΛΠ-09 — όρια έκτασης της ενεργής πολιτικής, ίδιος κανόνας με το subsidy-chaincode:
	// κάτω από το ελάχιστο → αποκλεισμός, πάνω από το μέγιστο → πλαφόν.
	//
	// Το κάτω όριο επιβαλλόταν ήδη κατά λάθος: το baseCount είναι ακέραιο, οπότε κάθε
	// έκταση μικρότερη του 1 ha έδινε ούτως ή άλλως μηδέν δικαιώματα. Το αποτέλεσμα δεν
	// αλλάζει· αυτό που αλλάζει είναι ότι ο λόγος καταγράφεται ρητά αντί να προκύπτει
	// σιωπηλά από τη στρογγυλοποίηση.
	exclusionCode := ""
	if excluded {
		exclusionCode = localmodels.AllocExclusionAreaDifference
	}
	if !excluded && policy.Eligibility.MinHectares > 0 && eligibleHa < policy.Eligibility.MinHectares {
		excluded = true
		exclusionCode = localmodels.AllocExclusionBelowMinArea
	}
	cappedByMax := false
	if !excluded && policy.Eligibility.MaxHectares > 0 && eligibleHa > policy.Eligibility.MaxHectares {
		cappedByMax = true
		eligibleHa = policy.Eligibility.MaxHectares
	}

	// ── ΛΠ-04 · η ηλικία ξαναρωτιέται ΕΔΩ, σε κάθε κατανομή ────────────────────
	//
	// Η κατηγορία ΝΕΟΣ ΓΕΩΡΓΟΣ γράφεται μία φορά στην εγγραφή και δεν λήγει ποτέ από
	// μόνη της. Χωρίς αυτόν τον έλεγχο, όποιος γράφτηκε στα 39 συνέχιζε να παίρνει
	// +25% δικαιώματα και δεκαετίες αργότερα — ενώ η ΕΑΕ του τα έκοβε στα 40. Δύο
	// αλυσίδες, δύο απαντήσεις για τον ίδιο αγρότη.
	//
	// ΤΟ ΕΤΟΣ ΕΡΧΕΤΑΙ ΑΠΟ ΤΟ TIMESTAMP ΤΗΣ ΣΥΝΑΛΛΑΓΗΣ, ΠΟΤΕ ΑΠΟ time.Now(): το
	// timestamp είναι ίδιο για κάθε endorser, ενώ δύο peers εκατέρωθεν μιας αλλαγής
	// έτους θα υπολόγιζαν διαφορετική ηλικία και το endorsement θα αποτύγχανε.
	// Το `ts` έχει ήδη διαβαστεί παραπάνω για το `now`.
	//
	// Η ανάγνωση του αγρότη γίνεται ΜΟΝΟ για YOUNG: ένας PROFESSIONAL δεν παίρνει
	// προσαύξηση ούτως ή άλλως, και μια περιττή ανάγνωση world state θα μεγάλωνε
	// άσκοπα το read-set κάθε κατανομής.
	//
	// Χάνει ΜΟΝΟ την προσαύξηση: τα βασικά δικαιώματα ανά εκτάριο μένουν ακέραια. Η
	// υπέρβαση ηλικίας δεν είναι παράβαση, είναι λήξη ευνοϊκού καθεστώτος
	// (Καν. (ΕΕ) 2021/2115, CIS for Young Farmers) — δεν τιμωρείται, απλώς παύει.
	ageExceeded := false
	if req.Category == localmodels.FarmerYoung {
		farmer, ferr := getFarmerRecord(ctx, req.FarmerID)
		if ferr != nil {
			return 0, ferr
		}
		_, ageExceeded = youngFarmerAgeEligible(farmer.BirthYear, ts.AsTime().UTC().Year(), policy)
	}

	// Υπολογισμός κατανομής
	var baseCount, bonusCount int
	var bonusFactor float64
	// ΛΠ-02 — true όταν η βάση της προσαύξησης κόπηκε στο youngFarmerBonus.maxHectares.
	// Ρητό πεδίο και όχι συμπέρασμα από τα νούμερα: ο αγρότης πρέπει να δει ΓΙΑΤΙ πήρε
	// λιγότερα bonus δικαιώματα από όσα υπαγόρευε το ποσοστό επί της έκτασής του.
	cappedBonusByMaxHa := false
	if !excluded {
		baseCount = int(eligibleHa * (1 - penaltyFraction)) // floor — 1 δικαίωμα ανά εκτάριο
		if req.Category == localmodels.FarmerYoung && !ageExceeded {
			bonusFactor = policy.EntitlementRules.YoungFarmerBonusFactor
			// ΛΠ-02 — το ίδιο πλαφόν εκταρίων με την ΕΑΕ.
			//
			// Η προσαύξηση νέου γεωργού είναι ΕΝΑΣ κανόνας που εμφανίζεται σε δύο
			// σημεία: εδώ ως επιπλέον δικαιώματα, και στο subsidy-chaincode ως επιπλέον
			// ευρώ. Το subsidy έκοβε ήδη στα youngFarmerBonus.maxHectares (90 ha)· εδώ
			// το ποσοστό εφαρμοζόταν σε ΟΛΟΚΛΗΡΗ τη βάση, όσο μεγάλη κι αν ήταν.
			//
			// Αποτέλεσμα: αγρότης με 466 ha έπαιρνε προσαύξηση υπολογισμένη σε 466 ha
			// στα δικαιώματα, ενώ η πληρωμή του την υπολόγιζε σε 90. Δύο απαντήσεις για
			// τον ίδιο κανόνα, με τα δικαιώματα να υπόσχονται ό,τι η ΕΑΕ δεν πλήρωνε.
			//
			// Το maxEntitlementsPerFarmer παρακάτω είναι ΑΛΛΟ όριο (απόλυτο ταβάνι ανά
			// αγρότη) και δεν υποκαθιστά αυτό: έκοβε μόνο όσους έφταναν τα 500 συνολικά,
			// αφήνοντας ανέγγιχτη κάθε ενδιάμεση περίπτωση.
			bonusBaseHa := float64(baseCount)
			if maxHa := policy.YoungFarmerBonus.MaxHectares; maxHa > 0 && bonusBaseHa > maxHa {
				bonusBaseHa = maxHa
				cappedBonusByMaxHa = true
			}
			bonusCount = int(bonusBaseHa * bonusFactor)
		}
	}
	allocatedCount := baseCount + bonusCount

	// Εφαρμογή ανώτατου ορίου από την policy
	if policy.EntitlementRules.MaxEntitlementsPerFarmer > 0 && allocatedCount > policy.EntitlementRules.MaxEntitlementsPerFarmer {
		allocatedCount = policy.EntitlementRules.MaxEntitlementsPerFarmer
		bonusCount = allocatedCount - baseCount
		if bonusCount < 0 {
			bonusCount = 0
			baseCount = allocatedCount
		}
	}

	alloc := localmodels.NationalAllocation{
		DocType:          "national_allocation",
		AllocationID:     requestID,
		RequestID:        requestID,
		FarmerID:         farmerId,
		KAPPeriod:        kapPeriod,
		AllocatedCount:   allocatedCount,
		BaseCount:        baseCount,
		BonusCount:       bonusCount,
		EntitlementValue: policy.EntitlementRules.BaseValuePerHectare,
		BonusFactor:      bonusFactor,
		DeclaredHa:       req.TotalDeclaredHa,
		OfficialHa:       landVerif.EligibleHa,
		HectareDiffPct:   diffPct,
		PenaltyFraction:  penaltyFraction,
		Excluded:         excluded,

		ExclusionCode:       exclusionCode,
		CappedByMaxHectares: cappedByMax,

		// ΛΠ-04 — ο λόγος που δεν δόθηκε προσαύξηση, ρητά καταγεγραμμένος.
		YoungFarmerAgeExceeded: ageExceeded,
		// ΛΠ-02 — η βάση της προσαύξησης κόπηκε στο πλαφόν εκταρίων της πολιτικής.
		CappedBonusByMaxHectares: cappedBonusByMaxHa,

		PolicyVersion: policy.Version,
		AllocatedBy:   mspID,
		AllocatedAt:   now,
	}

	allocBytes, err := json.Marshal(alloc)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal allocation: %w", err)
	}
	allocKey := localmodels.PrefixAllocation + "::" + requestID
	if err := ctx.GetStub().PutState(allocKey, allocBytes); err != nil {
		return 0, fmt.Errorf("failed to store allocation: %w", err)
	}

	req.AllocationID = requestID
	if err := updateRequestStatus(ctx, req, reqKey, localmodels.RequestAllocated, now); err != nil {
		return 0, err
	}

	payload, _ := json.Marshal(localmodels.NationalAllocationApprovedPayload{
		RequestID:      requestID,
		FarmerID:       farmerId,
		KAPPeriod:      kapPeriod,
		AllocatedCount: allocatedCount,
	})
	if err := ctx.GetStub().SetEvent(localmodels.EventNationalAllocationApproved, payload); err != nil {
		return 0, err
	}
	return allocatedCount, nil
}
