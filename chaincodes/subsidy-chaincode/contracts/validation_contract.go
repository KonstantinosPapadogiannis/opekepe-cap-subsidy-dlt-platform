package contracts

import (
	"encoding/json"
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// ValidationContract διαχειρίζεται τις επαληθεύσεις αίτησης ΕΑΕ.
// Τρεις endorsers + ένας orchestrator.
type ValidationContract struct {
	contractapi.Contract
}

// RecordTaxValidation η ΑΑΔΕ καταγράφει αποτέλεσμα φορολογικού ελέγχου.
// Endorsement: AADE μόνο.
// State: VALIDATION::{applicationId}::TAX
// PDC (transient "taxPrivate"): TAX_PRIVATE::{applicationId} → opekepe-aade-collection
// Event: TAX_VALIDATED
func (c *ValidationContract) RecordTaxValidation(ctx contractapi.TransactionContextInterface, validationJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "AAADEMSP" {
		return fmt.Errorf("only AAADEMSP can record tax validation, got %s", mspID)
	}

	var v models.TaxValidation
	if err := json.Unmarshal([]byte(validationJSON), &v); err != nil {
		return fmt.Errorf("invalid tax validation JSON: %w", err)
	}
	if v.ApplicationID == "" {
		return fmt.Errorf("applicationId is required")
	}
	if v.FarmerID == "" {
		return fmt.Errorf("farmerId is required")
	}

	app, _, err := getApplication(ctx, v.ApplicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppUnderValidation {
		return fmt.Errorf("application %s must be UNDER_VALIDATION for tax validation, got %s", v.ApplicationID, app.Status)
	}
	if app.FarmerID != v.FarmerID {
		return fmt.Errorf("farmerId mismatch: application has %s, validation has %s", app.FarmerID, v.FarmerID)
	}

	// Άμυνα σε βάθος: μια αίτηση δεν φτάνει σε UNDER_VALIDATION πριν κλείσει η προθεσμία
	// (βλ. ValidateCompleteness), αλλά ο έλεγχος επαναλαμβάνεται ρητά εδώ — ίδια σύμβαση
	// με τις τρεις RecordX συναρτήσεις του entitlement-chaincode.
	if err := requireClosedSubsidyCampaign(ctx, app.SubmissionYear); err != nil {
		return err
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	v.DocType = "tax_validation"
	v.ValidationID = v.ApplicationID + "_TAX"
	v.ValidatedBy = mspID
	v.ValidatedAt = now

	taxKey := models.PrefixValidation + "::" + v.ApplicationID + "::" + models.ValidationSuffixTax
	taxBytes, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("failed to marshal tax validation: %w", err)
	}
	if err := ctx.GetStub().PutState(taxKey, taxBytes); err != nil {
		return fmt.Errorf("failed to store tax validation: %w", err)
	}

	// Ευαίσθητα φορολογικά στοιχεία → PDC (transient map)
	transient, err := ctx.GetStub().GetTransient()
	if err == nil {
		if privateBytes, ok := transient["taxPrivate"]; ok {
			pdcKey := "TAX_PRIVATE::" + v.ApplicationID
			if pdcErr := ctx.GetStub().PutPrivateData(models.CollectionAADE, pdcKey, privateBytes); pdcErr != nil {
				return fmt.Errorf("failed to store tax private data: %w", pdcErr)
			}
		}
	}

	// NOTE: ΔΕΝ γράφουμε forward-reference στο APPLICATION key εδώ. Το RecordTaxValidation
	// (ΑΑΔΕ) και το RecordLPISValidation (ΟΠΕΚΕΠΕ) τρέχουν παράλληλα· αν και τα δύο έκαναν
	// saveApplication, η δεύτερη συναλλαγή ακυρωνόταν με MVCC_READ_CONFLICT και έχανε το
	// validation record της. Η μετάβαση status → VALIDATION_COMPLETE γίνεται από ΕΝΑΝ serial
	// writer (CollectAuthorityValidations/ΟΠΕΚΕΠΕ), που διαβάζει απευθείας τα TAX/LAND keys.

	payload, _ := json.Marshal(models.TaxValidatedPayload{
		ApplicationID:     v.ApplicationID,
		FarmerID:          v.FarmerID,
		Status:            string(v.Status),
		ConfirmedCategory: string(v.ConfirmedCategory),
		RejectionCode:     v.RejectionCode,
	})
	return ctx.GetStub().SetEvent(models.EventTaxValidated, payload)
}

// RecordRegionalLandValidation η Περιφέρεια καταγράφει αποτέλεσμα ελέγχου αγροτεμαχίων.
// Endorsement: Regional μόνο.
// State: VALIDATION::{applicationId}::LAND_REGIONAL (ενδιάμεσο)
// PDC (transient "landPrivate"): LAND_PRIVATE::{applicationId} → opekepe-regional-collection
// Event: REGIONAL_LAND_VALIDATED (ακούει ο OPEKEPE backend → τρέχει LPIS cross-check)
func (c *ValidationContract) RecordRegionalLandValidation(ctx contractapi.TransactionContextInterface, validationJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "RegionalMSP" {
		return fmt.Errorf("only RegionalMSP can record regional land validation, got %s", mspID)
	}

	var v models.LandValidation
	if err := json.Unmarshal([]byte(validationJSON), &v); err != nil {
		return fmt.Errorf("invalid land validation JSON: %w", err)
	}
	if v.ApplicationID == "" {
		return fmt.Errorf("applicationId is required")
	}

	app, _, err := getApplication(ctx, v.ApplicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppUnderValidation {
		return fmt.Errorf("application %s must be UNDER_VALIDATION for land validation, got %s", v.ApplicationID, app.Status)
	}

	// Άμυνα σε βάθος — βλ. σχόλιο στο RecordTaxValidation.
	if err := requireClosedSubsidyCampaign(ctx, app.SubmissionYear); err != nil {
		return err
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	v.DocType = "land_validation_regional"
	v.ValidationID = v.ApplicationID + "_LAND_REGIONAL"
	v.ValidatedBy = mspID
	v.ValidatedAt = now
	v.DeclaredHa = app.TotalDeclaredHa

	// Υπολογισμός HectareDiffPct αν δεν έχει οριστεί
	if v.HectareDiffPct == 0 && v.ValidatedHa > 0 {
		v.HectareDiffPct = hectareDiffPct(v.DeclaredHa, v.ValidatedHa)
	}

	// Ιδιωτικό μέρος (parcels/συντεταγμένες) από το transient — τα ίδια δεδομένα που
	// γράφονται στο PDC. Παράγουμε από αυτά το δημόσιο σύνολο πιστοποιημένων καθεστώτων
	// (union), ώστε η αξιολόγηση επιλεξιμότητας να ελέγχει συμβατότητα προγράμματος–
	// αγροτεμαχίου χωρίς ανάγνωση του PDC. Δεν εκτίθεται καμία συντεταγμένη/λεπτομέρεια.
	var landPrivateBytes []byte
	if transient, terr := ctx.GetStub().GetTransient(); terr == nil {
		if privateBytes, ok := transient["landPrivate"]; ok {
			landPrivateBytes = privateBytes
			var priv models.LandValidationPrivate
			if json.Unmarshal(privateBytes, &priv) == nil {
				v.CertifiedSchemes = unionEligibleSchemes(priv.ValidatedParcels)
			}
		}
	}

	regionalKey := models.PrefixValidation + "::" + v.ApplicationID + "::" + models.ValidationSuffixLandRegional
	vBytes, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("failed to marshal regional land validation: %w", err)
	}
	if err := ctx.GetStub().PutState(regionalKey, vBytes); err != nil {
		return fmt.Errorf("failed to store regional land validation: %w", err)
	}

	// Συντεταγμένες/λεπτομέρειες αγροτεμαχίων → PDC (τα ίδια bytes του transient)
	if landPrivateBytes != nil {
		pdcKey := "LAND_PRIVATE::" + v.ApplicationID
		if pdcErr := ctx.GetStub().PutPrivateData(models.CollectionRegional, pdcKey, landPrivateBytes); pdcErr != nil {
			return fmt.Errorf("failed to store land private data: %w", pdcErr)
		}
	}

	// Event: REGIONAL_LAND_VALIDATED — OPEKEPE backend ακούει και τρέχει LPIS cross-check
	type regionalLandPayload struct {
		ApplicationID  string  `json:"applicationId"`
		FarmerID       string  `json:"farmerId"`
		Status         string  `json:"status"`
		ValidatedHa    float64 `json:"validatedHa"`
		HectareDiffPct float64 `json:"hectareDiffPct"`
		RejectionCode  string  `json:"rejectionCode,omitempty"`
	}
	payload, _ := json.Marshal(regionalLandPayload{
		ApplicationID:  v.ApplicationID,
		FarmerID:       v.FarmerID,
		Status:         string(v.Status),
		ValidatedHa:    v.ValidatedHa,
		HectareDiffPct: v.HectareDiffPct,
		RejectionCode:  v.RejectionCode,
	})
	return ctx.GetStub().SetEvent("REGIONAL_LAND_VALIDATED", payload)
}

// RecordLPISValidation ο ΟΠΕΚΕΠΕ καταγράφει τελικό αποτέλεσμα μετά από LPIS cross-check.
// Endorsement: OPEKEPE μόνο.
// State: VALIDATION::{applicationId}::LAND (τελικό combined)
// Event: LAND_VALIDATED
func (c *ValidationContract) RecordLPISValidation(ctx contractapi.TransactionContextInterface, validationJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can record LPIS validation, got %s", mspID)
	}

	var v models.LandValidation
	if err := json.Unmarshal([]byte(validationJSON), &v); err != nil {
		return fmt.Errorf("invalid LPIS validation JSON: %w", err)
	}
	if v.ApplicationID == "" {
		return fmt.Errorf("applicationId is required")
	}

	app, _, err := getApplication(ctx, v.ApplicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppUnderValidation {
		return fmt.Errorf("application %s must be UNDER_VALIDATION for LPIS validation, got %s", v.ApplicationID, app.Status)
	}

	// Άμυνα σε βάθος — βλ. σχόλιο στο RecordTaxValidation.
	if err := requireClosedSubsidyCampaign(ctx, app.SubmissionYear); err != nil {
		return err
	}

	// Βεβαιωθείτε ότι η Regional εγγραφή υπάρχει
	regionalKey := models.PrefixValidation + "::" + v.ApplicationID + "::" + models.ValidationSuffixLandRegional
	regionalBytes, err := ctx.GetStub().GetState(regionalKey)
	if err != nil {
		return fmt.Errorf("failed to read regional land validation: %w", err)
	}
	if regionalBytes == nil {
		return fmt.Errorf("regional land validation not found for application %s — must be recorded before LPIS", v.ApplicationID)
	}

	// Μεταφορά του δημόσιου συνόλου πιστοποιημένων καθεστώτων από την ενδιάμεση εγγραφή
	// της Περιφέρειας στο τελικό ::LAND record (αυτό διαβάζει η αξιολόγηση επιλεξιμότητας).
	var regional models.LandValidation
	if json.Unmarshal(regionalBytes, &regional) == nil {
		v.CertifiedSchemes = regional.CertifiedSchemes
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	v.DocType = "land_validation"
	v.ValidationID = v.ApplicationID + "_LAND"
	v.ValidatedBy = mspID
	v.ValidatedAt = now
	v.DeclaredHa = app.TotalDeclaredHa

	if v.HectareDiffPct == 0 && v.ValidatedHa > 0 {
		v.HectareDiffPct = hectareDiffPct(v.DeclaredHa, v.ValidatedHa)
	}

	// Γράφουμε στο τελικό LAND key — αυτό διαβάζει το EligibilityContract
	landKey := models.PrefixValidation + "::" + v.ApplicationID + "::" + models.ValidationSuffixLand
	vBytes, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("failed to marshal LPIS validation: %w", err)
	}
	if err := ctx.GetStub().PutState(landKey, vBytes); err != nil {
		return fmt.Errorf("failed to store LPIS validation: %w", err)
	}

	// NOTE: κανένα forward-reference write στο APPLICATION key εδώ — βλ. σχόλιο στο
	// RecordTaxValidation (αποφυγή MVCC_READ_CONFLICT από παράλληλους writers).

	payload, _ := json.Marshal(models.LandValidatedPayload{
		ApplicationID:  v.ApplicationID,
		FarmerID:       v.FarmerID,
		Status:         string(v.Status),
		ValidatedHa:    v.ValidatedHa,
		HectareDiffPct: v.HectareDiffPct,
		RejectionCode:  v.RejectionCode,
	})
	return ctx.GetStub().SetEvent(models.EventLandValidated, payload)
}

// CollectAuthorityValidations ο ΟΠΕΚΕΠΕ συγκεντρώνει TAX + LAND και ελέγχει ότι υπάρχουν.
// Δεν απορρίπτει αν κάποια validation είναι REJECTED — αυτό γίνεται στο AssessEligibility.
// Endorsement: OPEKEPE μόνο.
// State: APPLICATION::{applicationId} → status = VALIDATION_COMPLETE
// Event: ALL_VALIDATIONS_COMPLETE
func (c *ValidationContract) CollectAuthorityValidations(ctx contractapi.TransactionContextInterface, applicationID string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can collect authority validations, got %s", mspID)
	}
	if applicationID == "" {
		return fmt.Errorf("applicationId is required")
	}

	app, appKey, err := getApplication(ctx, applicationID)
	if err != nil {
		return err
	}
	if app.Status != models.AppUnderValidation {
		return fmt.Errorf("application %s must be UNDER_VALIDATION to collect validations, got %s", applicationID, app.Status)
	}

	// Βεβαιωθείτε ότι και τα δύο validations έχουν γραφεί
	taxVal, err := getTaxValidation(ctx, applicationID)
	if err != nil {
		return err
	}
	if taxVal == nil {
		return fmt.Errorf("tax validation not yet recorded for application %s", applicationID)
	}

	landVal, err := getLandValidation(ctx, applicationID)
	if err != nil {
		return err
	}
	if landVal == nil {
		return fmt.Errorf("land validation (LPIS) not yet recorded for application %s", applicationID)
	}

	now, err := nowFromCtx(ctx)
	if err != nil {
		return err
	}

	if err := updateAppStatus(ctx, app, appKey, models.AppValidationComplete, now); err != nil {
		return err
	}

	type allValidationsPayload struct {
		ApplicationID  string `json:"applicationId"`
		FarmerID       string `json:"farmerId"`
		TaxStatus      string `json:"taxStatus"`
		LandStatus     string `json:"landStatus"`
		CollectedAt    string `json:"collectedAt"`
	}
	payload, _ := json.Marshal(allValidationsPayload{
		ApplicationID: applicationID,
		FarmerID:      app.FarmerID,
		TaxStatus:     string(taxVal.Status),
		LandStatus:    string(landVal.Status),
		CollectedAt:   now,
	})
	return ctx.GetStub().SetEvent(models.EventAllValidationsComplete, payload)
}

// unionEligibleSchemes επιστρέφει το σύνολο (χωρίς διπλότυπα, με σταθερή σειρά
// εμφάνισης) όλων των επιλέξιμων καθεστώτων που πιστοποίησε η Περιφέρεια στα
// αγροτεμάχια του αγρότη — η δημόσια βάση για τον έλεγχο συμβατότητας προγράμματος.
func unionEligibleSchemes(parcels []models.ValidatedParcel) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range parcels {
		for _, s := range p.EligibleSchemes {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}
