package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	models "OPEKEPE-HLF/chaincode/models"
)

// FarmerContract διαχειρίζεται την εγγραφή και διαχείριση αγροτών on-chain.
// RegisterFarmer/DeactivateFarmer: μόνο OpekepeMSP.
// GetFarmer/GetFarmerByFabricID: ανοιχτό σε όλα τα endorsed peers.
type FarmerContract struct {
	contractapi.Contract
}

// RegisterFarmer καταχωρεί νέο αγρότη on-chain.
// Πρέπει να έχει προηγηθεί CA registration (farmer.sh register-ca).
// State: FARMER::{farmerId}, pointer FARMER_FABRIC::{fabricId} → farmerId.
func (c *FarmerContract) RegisterFarmer(ctx contractapi.TransactionContextInterface, farmerJSON string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can register farmers, got %s", mspID)
	}

	var farmer models.Farmer
	if err := json.Unmarshal([]byte(farmerJSON), &farmer); err != nil {
		return fmt.Errorf("invalid farmer JSON: %w", err)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}

	// ΛΠ-09: τα ηλικιακά όρια και οι επιτρεπόμενες κατηγορίες προέρχονται από την ενεργή
	// πολιτική αντί να είναι σταθερές στον κώδικα.
	//
	// Το σφάλμα αγνοείται σκόπιμα: η εγγραφή στο μητρώο είναι διοικητική πράξη, όχι
	// οικονομική απόφαση. Αν η πολιτική δεν διαβάζεται (δεν έχει σπαρθεί ακόμη, ή έχει
	// λήξει και το ΛΠ-10 την μπλοκάρει) ο έλεγχος πέφτει στις προεπιλογές — τις ίδιες
	// ακριβώς τιμές που ίσχυαν πριν από αυτή την αλλαγή, άρα καμία μεταβολή αποτελέσματος.
	// Τα χρηματικά chaincodes (δικαιώματα, ενίσχυση) παραμένουν αυστηρά fail-closed.
	policy, _ := getActivePolicy(ctx) //nolint:errcheck

	if err := validateFarmer(&farmer, policy, ts.AsTime().UTC().Year()); err != nil {
		return err
	}

	key := models.PrefixFarmer + "::" + farmer.FarmerID
	existing, err := ctx.GetStub().GetState(key)
	if err != nil {
		return fmt.Errorf("failed to read state: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("farmer %s already registered", farmer.FarmerID)
	}

	farmer.DocType = "farmer"
	farmer.Active = true
	farmer.RegisteredBy = mspID
	farmer.RegisteredAt = ts.AsTime().UTC().Format(time.RFC3339)
	farmer.TxID = ctx.GetStub().GetTxID()

	bytes, err := json.Marshal(farmer)
	if err != nil {
		return fmt.Errorf("failed to marshal farmer: %w", err)
	}
	if err := ctx.GetStub().PutState(key, bytes); err != nil {
		return fmt.Errorf("failed to store farmer: %w", err)
	}

	// Pointer FabricID → FarmerID: επιτρέπει lookup by X.509 CN σε κάθε invoke.
	fabricKey := models.PrefixFarmerFabric + "::" + farmer.FabricID
	if err := ctx.GetStub().PutState(fabricKey, []byte(farmer.FarmerID)); err != nil {
		return fmt.Errorf("failed to store fabric pointer: %w", err)
	}

	payload, _ := json.Marshal(models.FarmerRegisteredPayload{
		FarmerID: farmer.FarmerID,
		FabricID: farmer.FabricID,
		Category: string(farmer.Category),
		TxID:     farmer.TxID,
	})
	return ctx.GetStub().SetEvent(models.EventFarmerRegistered, payload)
}

// GetFarmer επιστρέφει farmer profile με βάση το ΑΦΜ.
func (c *FarmerContract) GetFarmer(ctx contractapi.TransactionContextInterface, farmerId string) (*models.Farmer, error) {
	if farmerId == "" {
		return nil, fmt.Errorf("farmerId is required")
	}
	return getFarmerByID(ctx, farmerId)
}

// GetFarmerByFabricID επιστρέφει farmer profile με βάση το X.509 CN.
// Χρησιμοποιείται internally για να αντιστοιχήσει transaction signer → ΑΦΜ.
func (c *FarmerContract) GetFarmerByFabricID(ctx contractapi.TransactionContextInterface, fabricId string) (*models.Farmer, error) {
	if fabricId == "" {
		return nil, fmt.Errorf("fabricId is required")
	}
	fabricKey := models.PrefixFarmerFabric + "::" + fabricId
	farmerIDBytes, err := ctx.GetStub().GetState(fabricKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read fabric pointer: %w", err)
	}
	if farmerIDBytes == nil {
		return nil, fmt.Errorf("no farmer found for fabricId %s", fabricId)
	}
	return getFarmerByID(ctx, string(farmerIDBytes))
}

// DeactivateFarmer απενεργοποιεί αγρότη (π.χ. θάνατος, ανάκληση εγγραφής).
// Μόνο OpekepeMSP. Δεν διαγράφει — διατηρεί audit trail.
func (c *FarmerContract) DeactivateFarmer(ctx contractapi.TransactionContextInterface, farmerId string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can deactivate farmers")
	}

	farmer, err := getFarmerByID(ctx, farmerId)
	if err != nil {
		return err
	}
	if !farmer.Active {
		return fmt.Errorf("farmer %s is already inactive", farmerId)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	farmer.Active = false
	farmer.UpdatedAt = ts.AsTime().UTC().Format(time.RFC3339)

	bytes, err := json.Marshal(farmer)
	if err != nil {
		return fmt.Errorf("failed to marshal farmer: %w", err)
	}
	return ctx.GetStub().PutState(models.PrefixFarmer+"::"+farmerId, bytes)
}

// ReactivateFarmer επανενεργοποιεί αγρότη μετά από ανάκτηση χαμένου wallet
// (recovery-request flow) — συμμετρικό στο DeactivateFarmer. Μόνο OpekepeMSP.
func (c *FarmerContract) ReactivateFarmer(ctx contractapi.TransactionContextInterface, farmerId string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can reactivate farmers")
	}

	farmer, err := getFarmerByID(ctx, farmerId)
	if err != nil {
		return err
	}
	if farmer.Active {
		return fmt.Errorf("farmer %s is already active", farmerId)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	farmer.Active = true
	farmer.UpdatedAt = ts.AsTime().UTC().Format(time.RFC3339)

	bytes, err := json.Marshal(farmer)
	if err != nil {
		return fmt.Errorf("failed to marshal farmer: %w", err)
	}
	if err := ctx.GetStub().PutState(models.PrefixFarmer+"::"+farmerId, bytes); err != nil {
		return fmt.Errorf("failed to store farmer: %w", err)
	}

	payload, _ := json.Marshal(models.FarmerReactivatedPayload{
		FarmerID: farmer.FarmerID,
		FabricID: farmer.FabricID,
		TxID:     ctx.GetStub().GetTxID(),
	})
	return ctx.GetStub().SetEvent(models.EventFarmerReactivated, payload)
}

// getFarmerByID εσωτερική ανάγνωση farmer από World State.
// Χρησιμοποιείται και από άλλα contracts (π.χ. EntitlementRequestContract).
func getFarmerByID(ctx contractapi.TransactionContextInterface, farmerId string) (*models.Farmer, error) {
	key := models.PrefixFarmer + "::" + farmerId
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read farmer %s: %w", farmerId, err)
	}
	if bytes == nil {
		return nil, fmt.Errorf("farmer %s not found", farmerId)
	}
	var farmer models.Farmer
	if err := json.Unmarshal(bytes, &farmer); err != nil {
		return nil, fmt.Errorf("failed to unmarshal farmer %s: %w", farmerId, err)
	}
	return &farmer, nil
}

// Προεπιλογές ΛΠ-09 — ισχύουν μόνο όταν η ενεργή πολιτική δεν είναι διαθέσιμη ή δεν
// ορίζει το αντίστοιχο πεδίο. Είναι ακριβώς οι τιμές που ήταν σταθερές στον κώδικα πριν,
// ώστε η απουσία πολιτικής να μη μεταβάλλει ποτέ το αποτέλεσμα ενός ελέγχου.
const (
	defaultMinAge      = 18
	defaultYoungMaxAge = 40
)

// validateFarmer ελέγχει τα υποχρεωτικά πεδία και τα όρια της ενεργής πολιτικής.
//
// Το currentYear δίνεται από τον καλούντα (από το GetTxTimestamp) και ΠΟΤΕ δεν διαβάζεται
// εδώ με time.Now(): δύο endorsers που αξιολογούν εκατέρωθεν μιας αλλαγής έτους θα έβγαζαν
// διαφορετική κρίση για τον ίδιο αγρότη και το endorsement θα αποτύγχανε.
// Το policy μπορεί να είναι nil — τότε ισχύουν οι προεπιλογές παραπάνω.
func validateFarmer(f *models.Farmer, policy *models.EligibilityPolicy, currentYear int) error {
	if f.FarmerID == "" {
		return fmt.Errorf("farmerId (ΑΦΜ) is required")
	}
	if f.FabricID == "" {
		return fmt.Errorf("fabricId (X.509 CN) is required")
	}
	if f.FullName == "" {
		return fmt.Errorf("fullName is required")
	}
	if f.Category != models.FarmerProfessional && f.Category != models.FarmerYoung {
		return fmt.Errorf("invalid category %q (expected PROFESSIONAL or YOUNG)", f.Category)
	}
	// ΛΠ-09δ: η πολιτική μπορεί να περιορίσει ποιες από τις γνωστές κατηγορίες γίνονται
	// δεκτές. Σήμερα επιτρέπονται και οι δύο, άρα δεν αλλάζει τίποτα — ο έλεγχος υπάρχει
	// ώστε να μη χρειαστεί αλλαγή κώδικα αν αύριο ο ΟΠΕΚΕΠΕ κλείσει μια κατηγορία.
	if !categoryAllowedByPolicy(f.Category, policy) {
		return fmt.Errorf("category %q is not allowed by the active policy %s", f.Category, policy.Version)
	}

	minAge := defaultMinAge
	if policy != nil && policy.Eligibility.MinAge > 0 {
		minAge = policy.Eligibility.MinAge
	}
	if f.BirthYear < 1900 || f.BirthYear > currentYear-minAge {
		return fmt.Errorf("birthYear %d is invalid (farmer must be at least %d)", f.BirthYear, minAge)
	}

	// Νέος Γεωργός (CIS-YF): ανώτατο ηλικιακό όριο — ίδιος ντετερμινιστικός υπολογισμός από
	// το birthYear με τον έλεγχο ελάχιστης ηλικίας, ώστε το bonus 25% να μη δίνεται ποτέ σε
	// αγρότη πάνω από το όριο (Καν. (ΕΕ) 2021/2115, CIS for Young Farmers).
	youngMaxAge := defaultYoungMaxAge
	if policy != nil && policy.YoungFarmerBonus.MaxAge > 0 {
		youngMaxAge = policy.YoungFarmerBonus.MaxAge
	}
	if f.Category == models.FarmerYoung && f.BirthYear < currentYear-youngMaxAge {
		return fmt.Errorf("birthYear %d is invalid for YOUNG category (young farmer must be at most %d)", f.BirthYear, youngMaxAge)
	}
	// Νέος Γεωργός (CIS-YF): η ηλικία ≤40 είναι αναγκαία αλλά ΟΧΙ επαρκής προϋπόθεση — ο
	// Καν. (ΕΕ) 2021/2115 απαιτεί και επαρκή επαγγελματικά προσόντα. Το degreeIpfs είναι
	// ο αμετάβλητος σύνδεσμος προς τον τίτλο σπουδών που ήδη ενέκρινε υπάλληλος του
	// ΟΠΕΚΕΠΕ αφού τον είδε. Χωρίς αυτόν, το μητρώο δεν δέχεται YOUNG: αλλιώς η
	// προσαύξηση 25% μπορεί να δοθεί χωρίς κανείς άνθρωπος να έχει δει πτυχίο.
	if f.Category == models.FarmerYoung && f.DegreeIPFS == "" {
		return fmt.Errorf("degreeIpfs is required for YOUNG category (young-farmer diploma must be reviewed and stored first)")
	}
	return nil
}

// categoryAllowedByPolicy απαντά αν η κατηγορία περνά τη λίστα allowedFarmerCategories.
// Κενή λίστα ή απούσα πολιτική = κανένας περιορισμός (η βασική εγκυρότητα της κατηγορίας
// έχει ήδη ελεγχθεί χωριστά).
func categoryAllowedByPolicy(category models.FarmerCategory, policy *models.EligibilityPolicy) bool {
	if policy == nil || len(policy.Eligibility.AllowedFarmerCategories) == 0 {
		return true
	}
	for _, allowed := range policy.Eligibility.AllowedFarmerCategories {
		if models.FarmerCategory(allowed) == category {
			return true
		}
	}
	return false
}
