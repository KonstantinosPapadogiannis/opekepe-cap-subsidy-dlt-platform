package contracts

import (
	"encoding/json"
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// ApprovalContract διαχειρίζεται την τελική απόφαση έγκρισης/απόρριψης.
// Endorsement: για μη-escalated αιτήσεις, OpekepeMSP μόνο (chaincode-level OR).
// Αν RequiresEscalation=true, η AssessEligibility έχει "κλειδώσει" το
// APPLICATION::{appId} με key-level (state-based) endorsement
// AND(OpekepeMSP, MinistryMSP), οπότε αυτό το write (που αλλάζει το status του
// application) απαιτεί υπογραφές ΚΑΙ από τους δύο orgs. Μετά την απόφαση,
// ξεκλειδώνει το key ώστε τα downstream βήματα (payment) να μην μπλοκάρονται.
type ApprovalContract struct {
	contractapi.Contract
}

// EvaluateApprovalPolicy ελέγχει αν η αίτηση απαιτεί Ministry escalation.
// Διαβάζει ELIGIBILITY::{applicationId} και επιστρέφει RequiresEscalation.
// Query-only (δεν γράφει state) — χρησιμοποιείται από τον OPEKEPE backend
// για να αποφασίσει αν θα ζητήσει Ministry co-endorsement.
func (c *ApprovalContract) EvaluateApprovalPolicy(ctx contractapi.TransactionContextInterface, applicationID string) (bool, error) {
	if applicationID == "" {
		return false, fmt.Errorf("applicationId is required")
	}

	eligKey := models.PrefixEligibility + "::" + applicationID
	bytes, err := ctx.GetStub().GetState(eligKey)
	if err != nil {
		return false, fmt.Errorf("failed to read eligibility assessment: %w", err)
	}
	if bytes == nil {
		return false, fmt.Errorf("eligibility assessment not found for application %s", applicationID)
	}

	var assessment models.EligibilityAssessment
	if err := json.Unmarshal(bytes, &assessment); err != nil {
		return false, fmt.Errorf("failed to unmarshal eligibility assessment: %w", err)
	}

	return assessment.RequiresEscalation, nil
}

// FinalizeApprovalDecision καταγράφει την τελική απόφαση APPROVED ή REJECTED.
//
// Παράμετρος decision: "APPROVED" | "REJECTED"
// Παράμετρος rejectionReason: κείμενο αιτίας (μόνο αν REJECTED — μπορεί να είναι κενό)
//
// Επαληθεύσεις:
//   - application πρέπει να είναι ELIGIBILITY_ASSESSED
//   - αν assessment.Excluded == true → decision πρέπει να είναι "REJECTED"
//   - endorser πρέπει να είναι OpekepeMSP
//   - (escalation enforcement γίνεται από network endorsement policy)
//
// State: DECISION::{applicationId}
// Event: APPLICATION_APPROVED ή APPLICATION_REJECTED
func (c *ApprovalContract) FinalizeApprovalDecision(ctx contractapi.TransactionContextInterface, applicationID string, decision string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can finalize approval decisions, got %s", mspID)
	}
	if applicationID == "" {
		return fmt.Errorf("applicationId is required")
	}
	if decision != "APPROVED" && decision != "REJECTED" {
		return fmt.Errorf("decision must be APPROVED or REJECTED, got %s", decision)
	}

	app, appKey, err := getApplication(ctx, applicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppEligibilityAssessed {
		return fmt.Errorf("application %s must be ELIGIBILITY_ASSESSED, got %s", applicationID, app.Status)
	}

	// Διάβασε eligibility assessment για να πάρεις τα στοιχεία
	eligKey := models.PrefixEligibility + "::" + applicationID
	eligBytes, err := ctx.GetStub().GetState(eligKey)
	if err != nil {
		return fmt.Errorf("failed to read eligibility assessment: %w", err)
	}
	if eligBytes == nil {
		return fmt.Errorf("eligibility assessment not found for application %s", applicationID)
	}
	var assessment models.EligibilityAssessment
	if err := json.Unmarshal(eligBytes, &assessment); err != nil {
		return fmt.Errorf("failed to unmarshal eligibility assessment: %w", err)
	}

	// Two-phase escalation gate: για escalated (υψηλής αξίας) αιτήσεις, το Υπουργείο
	// πρέπει να έχει καταγράψει ΠΡΩΤΑ τη σύμφωνη γνώμη του (RecordMinistryDecision,
	// phase-1). Το OPEKEPE (phase-2) δεν μπορεί να οριστικοποιήσει χωρίς αυτή, και η
	// τελική απόφαση πρέπει να ΣΥΜΦΩΝΕΙ με τη γνώμη του Υπουργείου.
	var ministryDec *models.MinistryDecision
	if assessment.RequiresEscalation {
		md, err := getMinistryDecision(ctx, applicationID)
		if err != nil {
			return err
		}
		if md == nil {
			return fmt.Errorf("cannot finalize escalated application %s: awaiting Ministry decision", applicationID)
		}
		if md.Decision != decision {
			return fmt.Errorf("cannot finalize application %s as %s: Ministry decision is %s", applicationID, decision, md.Decision)
		}
		ministryDec = md
	}

	// Επιβολή: αν excluded, το decision πρέπει να είναι REJECTED
	if assessment.Excluded && decision == "APPROVED" {
		return fmt.Errorf("cannot approve application %s: eligibility assessment marks it as excluded", applicationID)
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	d := models.ApprovalDecision{
		DocType:         "approval_decision",
		DecisionID:      applicationID,
		ApplicationID:   applicationID,
		FarmerID:        app.FarmerID,
		Decision:        decision,
		WasEscalated:    assessment.RequiresEscalation,
		PrimaryEndorser: mspID,
		DecidedAt:       now,
	}

	if assessment.RequiresEscalation {
		d.EscalatedTo = "MinistryMSP"
		d.SecondaryEndorser = "MinistryMSP"
		if ministryDec != nil {
			d.MinistryDecidedAt = ministryDec.DecidedAt
		}
	}

	var newStatus models.ApplicationStatus

	if decision == "APPROVED" {
		d.ApprovedAmount = assessment.FinalAmount
		newStatus = models.AppApproved
	} else {
		// Προσδιορισμός rejection code από validations + assessment
		d.RejectionCode, d.RejectionReason = c.deriveRejectionReason(ctx, applicationID, &assessment)
		newStatus = models.AppRejected
	}

	// Αποθήκευση DECISION::{applicationId}
	decKey := models.PrefixDecision + "::" + applicationID
	decBytes, err := json.Marshal(d)
	if err != nil {
		return fmt.Errorf("failed to marshal decision: %w", err)
	}
	if err := ctx.GetStub().PutState(decKey, decBytes); err != nil {
		return fmt.Errorf("failed to store decision: %w", err)
	}

	// Ενημέρωση application
	app.DecisionID = applicationID
	if err := updateAppStatus(ctx, app, appKey, newStatus, now); err != nil {
		return err
	}

	// Ξεκλείδωμα escalation: αν η αίτηση ήταν escalated, το application key είχε
	// κλειδωθεί με AND(OpekepeMSP, MinistryMSP) στην AssessEligibility. Αυτό το
	// write επικυρώθηκε ήδη υπό το AND (άρα έφερε υπογραφές και των δύο). Επαναφέρουμε
	// τώρα το key στο chaincode-level policy (OR), ώστε τα επόμενα βήματα (π.χ.
	// IssuePaymentOrder, endorsed μόνο από OPEKEPE) να μην μπλοκάρονται.
	if assessment.RequiresEscalation {
		if err := ctx.GetStub().SetStateValidationParameter(appKey, nil); err != nil {
			return fmt.Errorf("failed to reset endorsement parameter on %s: %w", appKey, err)
		}
	}

	// Event
	if decision == "APPROVED" {
		payload, _ := json.Marshal(models.ApplicationApprovedPayload{
			ApplicationID:  applicationID,
			FarmerID:       app.FarmerID,
			ApprovedAmount: assessment.FinalAmount,
			WasEscalated:   assessment.RequiresEscalation,
		})
		return ctx.GetStub().SetEvent(models.EventApplicationApproved, payload)
	}

	payload, _ := json.Marshal(models.ApplicationRejectedPayload{
		ApplicationID:   applicationID,
		FarmerID:        app.FarmerID,
		RejectionCode:   d.RejectionCode,
		RejectionReason: d.RejectionReason,
	})
	return ctx.GetStub().SetEvent(models.EventApplicationRejected, payload)
}

// deriveRejectionReason προσδιορίζει τον κωδικό απόρριψης από τα υπάρχοντα records.
func (c *ApprovalContract) deriveRejectionReason(
	ctx contractapi.TransactionContextInterface,
	applicationID string,
	assessment *models.EligibilityAssessment,
) (code, reason string) {
	// ΛΠ-09: αν η αξιολόγηση κατέγραψε ρητά τον λόγο της, αυτός είναι ο αυθεντικός — τον
	// έγραψε το σημείο που πήρε την απόφαση. Η ανακατασκευή παρακάτω μένει για τις
	// αξιολογήσεις που έγιναν πριν υπάρξει το πεδίο.
	if assessment != nil && assessment.ExclusionCode != "" {
		return assessment.ExclusionCode, assessment.ExclusionReason
	}

	// Ελέγχουμε tax validation
	taxVal, _ := getTaxValidation(ctx, applicationID)
	if taxVal != nil && taxVal.Status == models.VerificationRejected {
		return models.RejectionTaxNonCompliant, "farmer is not tax compliant"
	}

	// Ελέγχουμε land validation
	landVal, _ := getLandValidation(ctx, applicationID)
	if landVal != nil && landVal.Status == models.VerificationRejected {
		return models.RejectionLandIneligible, "declared land parcels are not eligible"
	}

	// Έλεγχος για excluded (υπέρβαση ορίου διαφοράς εκταρίων)
	if assessment.Excluded {
		if assessment.ActiveEntitlements == 0 {
			return models.RejectionNoEntitlements, "farmer has no active entitlements for this KAP period"
		}
		return models.RejectionExcluded, fmt.Sprintf("area difference %.1f%% exceeds maximum allowed threshold", assessment.HectareDiffPct*100)
	}

	return models.RejectionFarmerNotEligible, "farmer does not meet eligibility criteria"
}

// RecordMinistryDecision καταγράφει τη σύμφωνη γνώμη του Υπουργείου (phase-1) για
// μια escalated αίτηση. Καλείται από το ministry-portal και υπογράφεται ΜΟΝΟ από
// MinistryMSP. Δεν αγγίζει το κλειδωμένο APPLICATION::{appId} — γράφει το δικό της
// key MINISTRY_DECISION::{appId} (chaincode-level policy), οπότε το Υπουργείο μπορεί
// να το υποβάλει μόνο του. Η τελική οριστικοποίηση (status change) παραμένει στο
// OPEKEPE μέσω FinalizeApprovalDecision (phase-2), το οποίο απαιτεί αυτή την εγγραφή.
//
// Επαληθεύσεις:
//   - endorser πρέπει να είναι MinistryMSP
//   - decision ∈ {APPROVED, REJECTED}
//   - application πρέπει να είναι ELIGIBILITY_ASSESSED
//   - η αίτηση πρέπει να απαιτεί escalation (αλλιώς δεν αφορά το Υπουργείο)
//
// State: MINISTRY_DECISION::{applicationId}
// Event: MINISTRY_DECISION_RECORDED
func (c *ApprovalContract) RecordMinistryDecision(ctx contractapi.TransactionContextInterface, applicationID string, decision string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "MinistryMSP" {
		return fmt.Errorf("only MinistryMSP can record a Ministry decision, got %s", mspID)
	}
	if applicationID == "" {
		return fmt.Errorf("applicationId is required")
	}
	if decision != "APPROVED" && decision != "REJECTED" {
		return fmt.Errorf("decision must be APPROVED or REJECTED, got %s", decision)
	}

	app, _, err := getApplication(ctx, applicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppEligibilityAssessed {
		return fmt.Errorf("application %s must be ELIGIBILITY_ASSESSED, got %s", applicationID, app.Status)
	}

	// Πρέπει όντως να απαιτεί escalation — αλλιώς το Υπουργείο δεν έχει ρόλο εδώ.
	eligKey := models.PrefixEligibility + "::" + applicationID
	eligBytes, err := ctx.GetStub().GetState(eligKey)
	if err != nil {
		return fmt.Errorf("failed to read eligibility assessment: %w", err)
	}
	if eligBytes == nil {
		return fmt.Errorf("eligibility assessment not found for application %s", applicationID)
	}
	var assessment models.EligibilityAssessment
	if err := json.Unmarshal(eligBytes, &assessment); err != nil {
		return fmt.Errorf("failed to unmarshal eligibility assessment: %w", err)
	}
	if !assessment.RequiresEscalation {
		return fmt.Errorf("application %s does not require Ministry escalation", applicationID)
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	md := models.MinistryDecision{
		DocType:       "ministry_decision",
		ApplicationID: applicationID,
		FarmerID:      app.FarmerID,
		Decision:      decision,
		Endorser:      mspID,
		DecidedAt:     now,
	}
	mdKey := models.PrefixMinistryDecision + "::" + applicationID
	mdBytes, err := json.Marshal(md)
	if err != nil {
		return fmt.Errorf("failed to marshal ministry decision: %w", err)
	}
	if err := ctx.GetStub().PutState(mdKey, mdBytes); err != nil {
		return fmt.Errorf("failed to store ministry decision: %w", err)
	}

	payload, _ := json.Marshal(models.MinistryDecisionRecordedPayload{
		ApplicationID: applicationID,
		FarmerID:      app.FarmerID,
		Decision:      decision,
	})
	return ctx.GetStub().SetEvent(models.EventMinistryDecisionRecorded, payload)
}

// GetMinistryDecision επιστρέφει τη σύμφωνη γνώμη του Υπουργείου για μια αίτηση,
// ή σφάλμα αν δεν έχει καταγραφεί ακόμη. Query-only — χρησιμοποιείται από portals
// για να δείξουν αν η escalated αίτηση έχει ήδη λάβει Υπουργική έγκριση.
func (c *ApprovalContract) GetMinistryDecision(ctx contractapi.TransactionContextInterface, applicationID string) (*models.MinistryDecision, error) {
	if applicationID == "" {
		return nil, fmt.Errorf("applicationId is required")
	}
	md, err := getMinistryDecision(ctx, applicationID)
	if err != nil {
		return nil, err
	}
	if md == nil {
		return nil, fmt.Errorf("no Ministry decision recorded for application %s", applicationID)
	}
	return md, nil
}

// getMinistryDecision διαβάζει MINISTRY_DECISION::{appId}. Επιστρέφει (nil, nil)
// όταν δεν υπάρχει εγγραφή (δεν είναι σφάλμα — απλώς phase-1 δεν έχει γίνει).
func getMinistryDecision(ctx contractapi.TransactionContextInterface, applicationID string) (*models.MinistryDecision, error) {
	mdKey := models.PrefixMinistryDecision + "::" + applicationID
	bytes, err := ctx.GetStub().GetState(mdKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read ministry decision: %w", err)
	}
	if bytes == nil {
		return nil, nil
	}
	var md models.MinistryDecision
	if err := json.Unmarshal(bytes, &md); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ministry decision: %w", err)
	}
	return &md, nil
}
