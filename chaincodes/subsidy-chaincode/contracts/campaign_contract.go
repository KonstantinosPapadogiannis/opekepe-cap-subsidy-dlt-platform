package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/models"
)

// SubsidyCampaignContract διαχειρίζεται το ετήσιο παράθυρο υποβολής ΕΑΕ.
// Το άνοιγμα/κλείσιμο είναι λειτουργική αρμοδιότητα του ΟΠΕΚΕΠΕ· το κλείσιμο περνά
// μόνο αφού παρέλθει το deadline (on-chain time-authority με TxTimestamp).
type SubsidyCampaignContract struct {
	contractapi.Contract
}

// OpenSubsidyCampaign ανοίγει το ετήσιο παράθυρο υποβολής ΕΑΕ.
// Endorsement: OpekepeMSP. State: SUB_CAMPAIGN::{year}. Event: SUB_CAMPAIGN_OPENED.
func (c *SubsidyCampaignContract) OpenSubsidyCampaign(ctx contractapi.TransactionContextInterface, year int, deadlineRFC3339 string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can open a subsidy campaign, got %s", mspID)
	}
	if year <= 0 {
		return fmt.Errorf("year is required")
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	deadline, perr := time.Parse(time.RFC3339, deadlineRFC3339)
	if perr != nil {
		return fmt.Errorf("invalid deadline (expected RFC3339): %w", perr)
	}
	if !deadline.After(ts.AsTime()) {
		return fmt.Errorf("deadline %s must be in the future", deadlineRFC3339)
	}

	existing, key, err := getSubsidyCampaign(ctx, year)
	if err != nil {
		return err
	}
	if existing != nil && existing.Status == models.CampaignOpen {
		return fmt.Errorf("an OPEN ΕΑΕ campaign already exists for year %d", year)
	}

	camp := models.SubsidyCampaign{
		DocType:  "subsidy_campaign",
		Year:     year,
		Status:   models.CampaignOpen,
		Deadline: deadline.UTC().Format(time.RFC3339),
		OpenedAt: now,
		OpenedBy: mspID,
	}
	if err := saveSubsidyCampaign(ctx, &camp, key); err != nil {
		return err
	}

	payload, _ := json.Marshal(models.SubsidyCampaignPayload{Year: year, Status: string(camp.Status), Deadline: camp.Deadline})
	return ctx.GetStub().SetEvent(models.EventSubsidyCampaignOpened, payload)
}

// CloseSubsidyCampaign κλείνει το ετήσιο παράθυρο υποβολής ΕΑΕ.
// Endorsement: OpekepeMSP. On-chain guard: TxTimestamp >= deadline. Idempotent.
// State: SUB_CAMPAIGN::{year} → CLOSED. Event: SUB_CAMPAIGN_CLOSED.
func (c *SubsidyCampaignContract) CloseSubsidyCampaign(ctx contractapi.TransactionContextInterface, year int) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can close a subsidy campaign, got %s", mspID)
	}
	if year <= 0 {
		return fmt.Errorf("year is required")
	}

	camp, key, err := getSubsidyCampaign(ctx, year)
	if err != nil {
		return err
	}
	if camp == nil {
		return fmt.Errorf("no ΕΑΕ campaign found for year %d", year)
	}
	if camp.Status == models.CampaignClosed {
		return fmt.Errorf("ΕΑΕ campaign for year %d is already CLOSED", year)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)
	if !afterDeadline(now, camp.Deadline) {
		return fmt.Errorf("cannot close year %d before its deadline %s (now %s)", year, camp.Deadline, now)
	}

	camp.Status = models.CampaignClosed
	camp.ClosedAt = now
	camp.ClosedBy = mspID
	if err := saveSubsidyCampaign(ctx, camp, key); err != nil {
		return err
	}

	payload, _ := json.Marshal(models.SubsidyCampaignPayload{Year: year, Status: string(camp.Status), Deadline: camp.Deadline})
	return ctx.GetStub().SetEvent(models.EventSubsidyCampaignClosed, payload)
}

// ForceCloseSubsidyCampaign κλείνει το ετήσιο παράθυρο ΑΝΕΞΑΡΤΗΤΑ από το deadline —
// governance override (dual-control AND(OpekepeMSP, MinistryMSP)). Idempotent.
func (c *SubsidyCampaignContract) ForceCloseSubsidyCampaign(ctx contractapi.TransactionContextInterface, year int) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" && mspID != "MinistryMSP" {
		return fmt.Errorf("only OpekepeMSP or MinistryMSP can force-close a subsidy campaign, got %s", mspID)
	}
	if year <= 0 {
		return fmt.Errorf("year is required")
	}
	camp, key, err := getSubsidyCampaign(ctx, year)
	if err != nil {
		return err
	}
	if camp == nil {
		return fmt.Errorf("no ΕΑΕ campaign found for year %d", year)
	}
	if camp.Status == models.CampaignClosed {
		return fmt.Errorf("ΕΑΕ campaign for year %d is already CLOSED", year)
	}
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	camp.Status = models.CampaignClosed
	camp.ClosedAt = ts.AsTime().UTC().Format(time.RFC3339)
	camp.ClosedBy = mspID + " (force)"
	if err := saveSubsidyCampaign(ctx, camp, key); err != nil {
		return err
	}
	payload, _ := json.Marshal(models.SubsidyCampaignPayload{Year: year, Status: string(camp.Status), Deadline: camp.Deadline})
	return ctx.GetStub().SetEvent(models.EventSubsidyCampaignClosed, payload)
}

// GetSubsidyCampaign επιστρέφει το campaign ενός έτους ως JSON string (query-only).
// String (όχι *struct) ώστε τα optional πεδία να μην απαιτούνται από το return schema.
func (c *SubsidyCampaignContract) GetSubsidyCampaign(ctx contractapi.TransactionContextInterface, year int) (string, error) {
	if year <= 0 {
		return "", fmt.Errorf("year is required")
	}
	camp, _, err := getSubsidyCampaign(ctx, year)
	if err != nil {
		return "", err
	}
	if camp == nil {
		return "", fmt.Errorf("no ΕΑΕ campaign found for year %d", year)
	}
	b, err := json.Marshal(camp)
	if err != nil {
		return "", fmt.Errorf("failed to marshal campaign: %w", err)
	}
	return string(b), nil
}

// saveSubsidyCampaign marshals and stores a SubsidyCampaign.
func saveSubsidyCampaign(ctx contractapi.TransactionContextInterface, camp *models.SubsidyCampaign, key string) error {
	bytes, err := json.Marshal(camp)
	if err != nil {
		return fmt.Errorf("failed to marshal subsidy campaign: %w", err)
	}
	if err := ctx.GetStub().PutState(key, bytes); err != nil {
		return fmt.Errorf("failed to store subsidy campaign: %w", err)
	}
	return nil
}
