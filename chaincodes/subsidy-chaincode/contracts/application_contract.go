package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// ApplicationContract διαχειρίζεται τον κύκλο ζωής αιτήσεων ΕΑΕ.
// Endorsement: OPEKEPE μόνο.
type ApplicationContract struct {
	contractapi.Contract
}

// RegisterApplication ο αγρότης υποβάλλει Ενιαία Αίτηση Ενίσχυσης (ΕΑΕ).
// ApplicationID = ctx.GetStub().GetTxID() — deterministic, unique.
// State: APPLICATION::{applicationId}
// Event: APPLICATION_SUBMITTED
func (c *ApplicationContract) RegisterApplication(ctx contractapi.TransactionContextInterface, applicationJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	// Two submitters are allowed for ΕΑΕ registration:
	//   • OpekepeMSP — staff/seeding path (ο ΟΠΕΚΕΠΕ υποβάλλει εκ μέρους αγρότη).
	//   • FarmersMSP — self-custody (Γ2/A3.2): ο αγρότης υπογράφει ο ΙΔΙΟΣ το tx.
	// Οι υπόλοιπες μεταβάσεις (ValidateCompleteness/CancelApplication) παραμένουν
	// αποκλειστικά OpekepeMSP — μόνο η ΑΡΧΙΚΗ υποβολή ανοίγει στον αγρότη.
	if mspID != "OpekepeMSP" && mspID != "FarmersMSP" {
		return fmt.Errorf("only OpekepeMSP or FarmersMSP can register applications, got %s", mspID)
	}

	var app models.SubsidyApplication
	if err := json.Unmarshal([]byte(applicationJSON), &app); err != nil {
		return fmt.Errorf("invalid application JSON: %w", err)
	}

	if app.FarmerID == "" {
		return fmt.Errorf("farmerId is required")
	}

	// Self-custody binding: όταν υποβάλλει ΟΙΔΙΟΣ ο αγρότης (FarmersMSP), το X.509
	// cert του φέρει το ΑΦΜ ως attribute (`afm`, embedded :ecert κατά το enroll) και
	// πρέπει να ταιριάζει με app.FarmerID — ώστε αγρότης να ΜΗΝ μπορεί ποτέ να
	// υποβάλει αίτηση για ΑΦΜ τρίτου. Η δέσμευση επιβάλλεται on-chain, όχι στο backend.
	if mspID == "FarmersMSP" {
		afm, found, aerr := ctx.GetClientIdentity().GetAttributeValue("afm")
		if aerr != nil {
			return fmt.Errorf("failed to read 'afm' identity attribute: %w", aerr)
		}
		if !found || afm == "" {
			return fmt.Errorf("farmer identity is missing the required 'afm' attribute")
		}
		if app.FarmerID != afm {
			return fmt.Errorf("identity/application mismatch: cert afm=%s cannot submit for farmerId=%s", afm, app.FarmerID)
		}

		// Active-status gate: a deactivated farmer (e.g. mid wallet-recovery, old key
		// revoked via DeactivateFarmer) cannot self-submit an ΕΑΕ with the old key,
		// even if the key itself is still technically valid X.509-wise.
		active, aerr := getFarmerActiveStatus(ctx, afm)
		if aerr != nil {
			return aerr
		}
		if !active {
			return fmt.Errorf("farmer %s is deactivated and cannot submit applications — complete wallet recovery first", afm)
		}
	}
	if app.KAPPeriod == "" {
		return fmt.Errorf("kapPeriod is required")
	}
	if app.SubmissionYear <= 0 {
		return fmt.Errorf("submissionYear is required")
	}
	if len(app.DeclaredParcels) == 0 {
		return fmt.Errorf("at least one declared parcel is required")
	}
	if len(app.RequestedSchemes) == 0 {
		return fmt.Errorf("at least one requested scheme is required")
	}

	// Field validation + TotalDeclaredHa (before any window/claim check, so malformed
	// input fails with a precise message regardless of campaign state).
	var totalHa float64
	for _, p := range app.DeclaredParcels {
		if p.ParcelID == "" {
			return fmt.Errorf("parcelId is required for each declared parcel")
		}
		if p.DeclaredHa <= 0 {
			return fmt.Errorf("declaredHa must be > 0 for parcel %s", p.ParcelID)
		}
		totalHa += p.DeclaredHa
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	// Window gate: υποβολή ΕΑΕ μόνο όσο το ετήσιο παράθυρο είναι ανοιχτό (πριν το deadline).
	if err := requireOpenSubsidyCampaign(ctx, app.SubmissionYear, now); err != nil {
		return err
	}

	// Farmer+year μοναδικότητα: μία ενεργή ΕΑΕ ανά αγρότη ανά έτος. Αν ο αγρότης ξέχασε
	// ένα τεμάχιο, το προσθέτει μέσω UpdateApplication στην ΥΠΑΡΧΟΥΣΑ αίτηση — δεν ανοίγει
	// δεύτερη. Χωρίς αυτόν τον έλεγχο, δύο ξεχωριστές αιτήσεις (μία ανά τεμάχιο) περνούν η
	// καθεμία ξεχωριστά από την κλιμάκωση ποινής/απόκλισης, αντί να αθροίζονται μαζί όπως θα
	// έπρεπε — τρύπα που επέτρεπε de facto διαμοιρασμό μιας δήλωσης σε πολλαπλές αιτήσεις
	// για να αποφευχθεί υψηλότερο κλιμάκιο ποινής.
	activeID, aerr := getActiveApp(ctx, app.FarmerID, app.SubmissionYear)
	if aerr != nil {
		return aerr
	}
	if activeID != "" {
		return fmt.Errorf("farmer %s already has an active ΕΑΕ application for year %d (application %s) — edit it or cancel it before submitting a new one", app.FarmerID, app.SubmissionYear, activeID)
	}

	// Per-parcel μοναδικότητα ανά έτος (ανεξάρτητος έλεγχος): ένα τεμάχιο δεν μπορεί να το
	// διεκδικήσουν ΔΥΟ ΔΙΑΦΟΡΕΤΙΚΟΙ αγρότες το ίδιο έτος. Ο έλεγχος είναι direct GetState ανά
	// τεμάχιο· η καταχώρηση ξεχωριστού PARCEL_CLAIM key ανά τεμάχιο πιάνει και ταυτόχρονη
	// διπλή διεκδίκηση του ίδιου τεμαχίου μέσω MVCC στο commit.
	for _, p := range app.DeclaredParcels {
		holder, cerr := parcelClaimedBy(ctx, app.SubmissionYear, p.ParcelID)
		if cerr != nil {
			return cerr
		}
		if holder != "" {
			return fmt.Errorf("parcel %s is already claimed for year %d by application %s", p.ParcelID, app.SubmissionYear, holder)
		}
	}

	// ApplicationID = TxID — deterministic, unique per submission
	app.ApplicationID = ctx.GetStub().GetTxID()
	app.DocType = "subsidy_application"
	app.Status = models.AppSubmitted
	app.SubmittedAt = now
	app.UpdatedAt = now
	app.TotalDeclaredHa = totalHa

	appKey := models.PrefixApplication + "::" + app.ApplicationID
	if err := saveApplication(ctx, &app, appKey); err != nil {
		return err
	}

	// Καταχώρηση των per-parcel claims (μετά το save της αίτησης) — releaseται στο CancelApplication.
	for _, p := range app.DeclaredParcels {
		if err := ctx.GetStub().PutState(parcelClaimKey(app.SubmissionYear, p.ParcelID), []byte(app.ApplicationID)); err != nil {
			return fmt.Errorf("failed to write parcel claim for %s: %w", p.ParcelID, err)
		}
	}

	// Καταχώρηση του farmer+year marker — releaseται στο CancelApplication.
	if err := ctx.GetStub().PutState(activeAppKey(app.FarmerID, app.SubmissionYear), []byte(app.ApplicationID)); err != nil {
		return fmt.Errorf("failed to write active application marker: %w", err)
	}

	// Secondary index: (farmerId, submissionYear, applicationId) → για QueryByFarmer
	farmerIdx, _ := ctx.GetStub().CreateCompositeKey(models.IndexAppByFarmer,
		[]string{app.FarmerID, fmt.Sprintf("%d", app.SubmissionYear), app.ApplicationID})
	ctx.GetStub().PutState(farmerIdx, []byte{0x00}) //nolint:errcheck

	// Secondary index: (status, submissionYear, applicationId) → για QueryApplicationsByStatus
	statusIdx, _ := ctx.GetStub().CreateCompositeKey(models.IndexAppByStatus,
		[]string{string(models.AppSubmitted), fmt.Sprintf("%d", app.SubmissionYear), app.ApplicationID})
	ctx.GetStub().PutState(statusIdx, []byte{0x00}) //nolint:errcheck

	payload, _ := json.Marshal(models.ApplicationSubmittedPayload{
		ApplicationID:   app.ApplicationID,
		FarmerID:        app.FarmerID,
		SubmissionYear:  app.SubmissionYear,
		TotalDeclaredHa: app.TotalDeclaredHa,
		SubmittedAt:     now,
	})
	return ctx.GetStub().SetEvent(models.EventApplicationSubmitted, payload)
}

// UpdateApplication ο αγρότης επεξεργάζεται την ΥΠΑΡΧΟΥΣΑ ΕΑΕ του (π.χ. πρόσθεσε ένα
// ξεχασμένο αγροτεμάχιο) όσο είναι ακόμη SUBMITTED — αντί να ανοίγει δεύτερη αίτηση, κάτι
// που πλέον αποκλείεται από τον farmer+year gate στο RegisterApplication.
// ApplicationID ΔΕΝ αλλάζει — μένει το ίδιο TxID από την αρχική υποβολή.
// State: αντικαθιστά APPLICATION::{applicationId} (DeclaredParcels/RequestedSchemes/TotalDeclaredHa)
// Event: APPLICATION_UPDATED
func (c *ApplicationContract) UpdateApplication(ctx contractapi.TransactionContextInterface, applicationJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" && mspID != "FarmersMSP" {
		return fmt.Errorf("only OpekepeMSP or FarmersMSP can update applications, got %s", mspID)
	}

	var in models.SubsidyApplication
	if err := json.Unmarshal([]byte(applicationJSON), &in); err != nil {
		return fmt.Errorf("invalid application JSON: %w", err)
	}
	if in.ApplicationID == "" {
		return fmt.Errorf("applicationId is required")
	}
	if len(in.DeclaredParcels) == 0 {
		return fmt.Errorf("at least one declared parcel is required")
	}
	if len(in.RequestedSchemes) == 0 {
		return fmt.Errorf("at least one requested scheme is required")
	}

	app, appKey, err := getApplication(ctx, in.ApplicationID)
	if err != nil {
		return err
	}

	// Self-custody binding: ελέγχεται έναντι του ΦΟΡΤΩΜΕΝΟΥ farmerId (του ρεκόρ), όχι του
	// farmerId στο request body — εδώ το applicationId είναι το κλειδί αναζήτησης, όχι το
	// farmerId, άρα η αρχή του ρεκόρ είναι η μόνη αξιόπιστη πηγή.
	if mspID == "FarmersMSP" {
		afm, found, aerr := ctx.GetClientIdentity().GetAttributeValue("afm")
		if aerr != nil {
			return fmt.Errorf("failed to read 'afm' identity attribute: %w", aerr)
		}
		if !found || afm == "" {
			return fmt.Errorf("farmer identity is missing the required 'afm' attribute")
		}
		if app.FarmerID != afm {
			return fmt.Errorf("identity/application mismatch: cert afm=%s cannot edit application for farmerId=%s", afm, app.FarmerID)
		}
	}

	// Επεξεργασία επιτρέπεται μόνο όσο η αίτηση είναι ακόμη SUBMITTED.
	if app.Status != models.AppSubmitted {
		return fmt.Errorf("application %s is %s and can no longer be edited", app.ApplicationID, app.Status)
	}

	// Field validation του νέου parcel set (ίδιοι κανόνες με RegisterApplication).
	var totalHa float64
	for _, p := range in.DeclaredParcels {
		if p.ParcelID == "" {
			return fmt.Errorf("parcelId is required for each declared parcel")
		}
		if p.DeclaredHa <= 0 {
			return fmt.Errorf("declaredHa must be > 0 for parcel %s", p.ParcelID)
		}
		totalHa += p.DeclaredHa
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	// Window gate: επεξεργασία μόνο όσο το ετήσιο παράθυρο είναι ακόμη ανοιχτό.
	if err := requireOpenSubsidyCampaign(ctx, app.SubmissionYear, now); err != nil {
		return err
	}

	// Per-parcel μοναδικότητα του ΝΕΟΥ set: ένα τεμάχιο που η αίτηση διεκδικεί ήδη η ίδια
	// δεν μπλοκάρει τον εαυτό του· ένα τεμάχιο που διεκδικεί ΑΛΛΗ αίτηση παραμένει απαγορευμένο.
	for _, p := range in.DeclaredParcels {
		holder, cerr := parcelClaimedBy(ctx, app.SubmissionYear, p.ParcelID)
		if cerr != nil {
			return cerr
		}
		if holder != "" && holder != app.ApplicationID {
			return fmt.Errorf("parcel %s is already claimed for year %d by application %s", p.ParcelID, app.SubmissionYear, holder)
		}
	}

	// Release τα claims των τεμαχίων που ΔΕΝ δηλώνονται πια, καταχώρηση των νέων.
	newSet := make(map[string]bool, len(in.DeclaredParcels))
	for _, p := range in.DeclaredParcels {
		newSet[p.ParcelID] = true
	}
	for _, p := range app.DeclaredParcels {
		if !newSet[p.ParcelID] {
			if err := ctx.GetStub().DelState(parcelClaimKey(app.SubmissionYear, p.ParcelID)); err != nil {
				return fmt.Errorf("failed to release parcel claim for %s: %w", p.ParcelID, err)
			}
		}
	}
	for _, p := range in.DeclaredParcels {
		if err := ctx.GetStub().PutState(parcelClaimKey(app.SubmissionYear, p.ParcelID), []byte(app.ApplicationID)); err != nil {
			return fmt.Errorf("failed to write parcel claim for %s: %w", p.ParcelID, err)
		}
	}

	app.DeclaredParcels = in.DeclaredParcels
	app.RequestedSchemes = in.RequestedSchemes
	app.TotalDeclaredHa = totalHa
	app.UpdatedAt = now
	if err := saveApplication(ctx, app, appKey); err != nil {
		return err
	}

	payload, _ := json.Marshal(models.ApplicationSubmittedPayload{
		ApplicationID:   app.ApplicationID,
		FarmerID:        app.FarmerID,
		SubmissionYear:  app.SubmissionYear,
		TotalDeclaredHa: totalHa,
		SubmittedAt:     now,
	})
	return ctx.GetStub().SetEvent(models.EventApplicationUpdated, payload)
}

// ValidateCompleteness ο ΟΠΕΚΕΠΕ ελέγχει πληρότητα αίτησης.
// State: ενημερώνει APPLICATION::{applicationId} → status = UNDER_VALIDATION
// Event: APPLICATION_COMPLETE
func (c *ApplicationContract) ValidateCompleteness(ctx contractapi.TransactionContextInterface, applicationID string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can validate completeness, got %s", mspID)
	}
	if applicationID == "" {
		return fmt.Errorf("applicationId is required")
	}

	app, appKey, err := getApplication(ctx, applicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppSubmitted {
		return fmt.Errorf("application %s must be SUBMITTED to validate completeness, got %s", applicationID, app.Status)
	}

	// Η πληρότητα ελέγχεται —άρα ξεκινούν οι επαληθεύσεις ΑΑΔΕ/Περιφέρειας/ΛΠΙΣ— ΜΟΝΟ
	// αφού κλείσει η προθεσμία υποβολής ΕΑΕ. Όσο το παράθυρο είναι ανοιχτό, ο αγρότης
	// επεξεργάζεται ελεύθερα την αίτησή του (UpdateApplication) χωρίς καμία κούρσα με
	// μια ήδη τρέχουσα αξιολόγηση — ίδια σύμβαση με το entitlement-chaincode.
	if err := requireClosedSubsidyCampaign(ctx, app.SubmissionYear); err != nil {
		return err
	}

	// Completeness checks
	if app.TotalDeclaredHa <= 0 {
		return fmt.Errorf("application has no declared hectares")
	}
	if len(app.RequestedSchemes) == 0 {
		return fmt.Errorf("application has no requested schemes")
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	if err := updateAppStatus(ctx, app, appKey, models.AppUnderValidation, now); err != nil {
		return err
	}

	type completedPayload struct {
		ApplicationID string `json:"applicationId"`
		FarmerID      string `json:"farmerId"`
		ValidatedAt   string `json:"validatedAt"`
	}
	payload, _ := json.Marshal(completedPayload{
		ApplicationID: applicationID,
		FarmerID:      app.FarmerID,
		ValidatedAt:   now,
	})
	return ctx.GetStub().SetEvent(models.EventApplicationComplete, payload)
}

// CancelApplication ο ΟΠΕΚΕΠΕ ακυρώνει αίτηση (κατόπιν αιτήματος αγρότη).
// State: ενημερώνει APPLICATION::{applicationId} → status = CANCELLED
// Event: APPLICATION_CANCELLED
func (c *ApplicationContract) CancelApplication(ctx contractapi.TransactionContextInterface, applicationID string, reason string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can cancel applications, got %s", mspID)
	}
	if applicationID == "" {
		return fmt.Errorf("applicationId is required")
	}

	app, appKey, err := getApplication(ctx, applicationID)
	if err != nil {
		return err
	}

	// Μόνο SUBMITTED ή UNDER_VALIDATION μπορούν να ακυρωθούν
	if app.Status != models.AppSubmitted && app.Status != models.AppUnderValidation {
		return fmt.Errorf("application %s cannot be cancelled in status %s", applicationID, app.Status)
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	if err := updateAppStatus(ctx, app, appKey, models.AppCancelled, now); err != nil {
		return err
	}

	// Release των per-parcel claims ώστε τα αγροτεμάχια να ξαναδηλωθούν φέτος. Διαγράφουμε
	// μόνο τα claims που δείχνουν σε ΑΥΤΗ την αίτηση (defensive — δεν πειράζουμε άλλης ΕΑΕ).
	for _, p := range app.DeclaredParcels {
		key := parcelClaimKey(app.SubmissionYear, p.ParcelID)
		holder, cerr := parcelClaimedBy(ctx, app.SubmissionYear, p.ParcelID)
		if cerr != nil {
			return cerr
		}
		if holder == app.ApplicationID {
			if err := ctx.GetStub().DelState(key); err != nil {
				return fmt.Errorf("failed to release parcel claim for %s: %w", p.ParcelID, err)
			}
		}
	}

	// Release του farmer+year marker ώστε ο αγρότης να μπορεί να υποβάλει νέα ΕΑΕ φέτος.
	// Defensive όπως και τα per-parcel claims: διαγράφουμε μόνο αν δείχνει σε ΑΥΤΗ την αίτηση.
	activeID, aerr := getActiveApp(ctx, app.FarmerID, app.SubmissionYear)
	if aerr != nil {
		return aerr
	}
	if activeID == app.ApplicationID {
		if err := ctx.GetStub().DelState(activeAppKey(app.FarmerID, app.SubmissionYear)); err != nil {
			return fmt.Errorf("failed to release active application marker: %w", err)
		}
	}

	type cancelledPayload struct {
		ApplicationID string `json:"applicationId"`
		FarmerID      string `json:"farmerId"`
		Reason        string `json:"reason,omitempty"`
		CancelledAt   string `json:"cancelledAt"`
	}
	payload, _ := json.Marshal(cancelledPayload{
		ApplicationID: applicationID,
		FarmerID:      app.FarmerID,
		Reason:        reason,
		CancelledAt:   now,
	})
	return ctx.GetStub().SetEvent(models.EventApplicationCancelled, payload)
}

// GetApplicationStatus επιστρέφει την τρέχουσα κατάσταση αίτησης (full JSON).
// Query only — δεν γράφει στο state.
func (c *ApplicationContract) GetApplicationStatus(ctx contractapi.TransactionContextInterface, applicationID string) (string, error) {
	if applicationID == "" {
		return "", fmt.Errorf("applicationId is required")
	}

	app, _, err := getApplication(ctx, applicationID)
	if err != nil {
		return "", err
	}

	// Enrich (read-only): αν η αίτηση απορρίφθηκε, φέρε τον λόγο από το DECISION record
	// ώστε ο αγρότης να δει ΓΙΑΤΙ (ο λόγος ζει στο ApprovalDecision, όχι στο application).
	if app.Status == models.AppRejected {
		if decBytes, _ := ctx.GetStub().GetState(models.PrefixDecision + "::" + applicationID); decBytes != nil {
			var dec models.ApprovalDecision
			if json.Unmarshal(decBytes, &dec) == nil {
				app.RejectionCode = dec.RejectionCode
				app.RejectionReason = dec.RejectionReason
			}
		}
	}

	// Δεν χρησιμοποιούμε fmt.Sprintf("%d", app.SubmissionYear) εδώ —
	// επιστρέφουμε τον πλήρη struct για να έχει ο caller όλα τα πεδία.
	_ = time.RFC3339 // suppress "imported and not used" in minimal builds
	bytes, err := json.Marshal(app)
	if err != nil {
		return "", fmt.Errorf("failed to marshal application: %w", err)
	}
	return string(bytes), nil
}
