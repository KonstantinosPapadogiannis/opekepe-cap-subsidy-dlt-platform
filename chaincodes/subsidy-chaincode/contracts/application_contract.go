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
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can register applications, got %s", mspID)
	}

	var app models.SubsidyApplication
	if err := json.Unmarshal([]byte(applicationJSON), &app); err != nil {
		return fmt.Errorf("invalid application JSON: %w", err)
	}

	if app.FarmerID == "" {
		return fmt.Errorf("farmerId is required")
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

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	// ApplicationID = TxID — deterministic, unique per submission
	app.ApplicationID = ctx.GetStub().GetTxID()
	app.DocType = "subsidy_application"
	app.Status = models.AppSubmitted
	app.SubmittedAt = now
	app.UpdatedAt = now

	// Υπολογισμός TotalDeclaredHa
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
	app.TotalDeclaredHa = totalHa

	appKey := models.PrefixApplication + "::" + app.ApplicationID
	if err := saveApplication(ctx, &app, appKey); err != nil {
		return err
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

	// Δεν χρησιμοποιούμε fmt.Sprintf("%d", app.SubmissionYear) εδώ —
	// επιστρέφουμε τον πλήρη struct για να έχει ο caller όλα τα πεδία.
	_ = time.RFC3339 // suppress "imported and not used" in minimal builds
	bytes, err := json.Marshal(app)
	if err != nil {
		return "", fmt.Errorf("failed to marshal application: %w", err)
	}
	return string(bytes), nil
}
