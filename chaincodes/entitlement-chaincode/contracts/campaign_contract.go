package contracts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	localmodels "OPEKEPE-HLF/chaincode/entitlement-chaincode/models"
)

// EntitlementCampaignContract διαχειρίζεται το παράθυρο υποβολής αιτήσεων δικαιωμάτων
// (submission window) ανά ΚΑΠ περίοδο. Το άνοιγμα είναι θεσμική πράξη (dual-control
// ΟΠΕΚΕΠΕ+Υπουργείο μέσω endorsement policy)· το κλείσιμο το κάνει ο ΟΠΕΚΕΠΕ (auto
// cron ή χειροκίνητα από το portal), αλλά ΜΟΝΟ αφού παρέλθει η προθεσμία — ο έλεγχος
// χρόνου γίνεται on-chain με το ντετερμινιστικό TxTimestamp.
type EntitlementCampaignContract struct {
	contractapi.Contract
}

// OpenEntitlementCampaign ανοίγει το παράθυρο υποβολής για μια ΚΑΠ περίοδο.
// Endorsement: dual-control AND(OpekepeMSP, MinistryMSP) — επιβάλλεται στο submit.
// On-chain guard: μόνο consortium orgs, deadline στο μέλλον, κανένα ήδη-OPEN campaign.
// State: ENT_CAMPAIGN::{kapPeriod}. Event: ENT_CAMPAIGN_OPENED.
func (c *EntitlementCampaignContract) OpenEntitlementCampaign(ctx contractapi.TransactionContextInterface, kapPeriod string, deadlineRFC3339 string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" && mspID != "MinistryMSP" {
		return fmt.Errorf("only OpekepeMSP or MinistryMSP can open an entitlement campaign, got %s", mspID)
	}
	if kapPeriod == "" {
		return fmt.Errorf("kapPeriod is required")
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

	existing, key, err := getEntitlementCampaign(ctx, kapPeriod)
	if err != nil {
		return err
	}
	if existing != nil && existing.Status == localmodels.CampaignOpen {
		return fmt.Errorf("an OPEN campaign already exists for period %s", kapPeriod)
	}

	camp := localmodels.EntitlementCampaign{
		DocType:   "entitlement_campaign",
		KAPPeriod: kapPeriod,
		Status:    localmodels.CampaignOpen,
		Deadline:  deadline.UTC().Format(time.RFC3339),
		OpenedAt:  now,
		OpenedBy:  mspID,
	}
	if err := saveCampaign(ctx, &camp, key); err != nil {
		return err
	}

	payload, _ := json.Marshal(localmodels.EntitlementCampaignPayload{
		KAPPeriod: kapPeriod, Status: string(camp.Status), Deadline: camp.Deadline,
	})
	return ctx.GetStub().SetEvent(localmodels.EventEntitlementCampaignOpened, payload)
}

// CloseEntitlementCampaign κλείνει το παράθυρο υποβολής και σκανδαλίζει τις επαληθεύσεις.
// Endorsement: OpekepeMSP (auto cron ή χειροκίνητο κουμπί portal).
// On-chain guard: TxTimestamp >= deadline — ο caller (cron/officer) ΔΕΝ μπορεί να κλείσει
// νωρίς. Idempotent: αν είναι ήδη CLOSED, benign no-op error.
// State: ENT_CAMPAIGN::{kapPeriod} → CLOSED. Event: ENT_CAMPAIGN_CLOSED.
func (c *EntitlementCampaignContract) CloseEntitlementCampaign(ctx contractapi.TransactionContextInterface, kapPeriod string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" {
		return fmt.Errorf("only OpekepeMSP can close an entitlement campaign, got %s", mspID)
	}
	if kapPeriod == "" {
		return fmt.Errorf("kapPeriod is required")
	}

	camp, key, err := getEntitlementCampaign(ctx, kapPeriod)
	if err != nil {
		return err
	}
	if camp == nil {
		return fmt.Errorf("no campaign found for period %s", kapPeriod)
	}
	if camp.Status == localmodels.CampaignClosed {
		return fmt.Errorf("campaign for period %s is already CLOSED", kapPeriod)
	}

	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	now := ts.AsTime().UTC().Format(time.RFC3339)

	// Time-authority: το chaincode είναι ο κριτής — δεν κλείνει πριν το deadline.
	if !afterDeadline(now, camp.Deadline) {
		return fmt.Errorf("cannot close period %s before its deadline %s (now %s)", kapPeriod, camp.Deadline, now)
	}

	camp.Status = localmodels.CampaignClosed
	camp.ClosedAt = now
	camp.ClosedBy = mspID
	if err := saveCampaign(ctx, camp, key); err != nil {
		return err
	}

	payload, _ := json.Marshal(localmodels.EntitlementCampaignPayload{
		KAPPeriod: kapPeriod, Status: string(camp.Status), Deadline: camp.Deadline,
	})
	return ctx.GetStub().SetEvent(localmodels.EventEntitlementCampaignClosed, payload)
}

// ForceCloseEntitlementCampaign κλείνει το παράθυρο ΑΝΕΞΑΡΤΗΤΑ από το deadline —
// governance override για διορθωτικό/έκτακτο κλείσιμο (π.χ. λάθος deadline, ανάγκη
// επανεκκίνησης). Endorsement: dual-control AND(OpekepeMSP, MinistryMSP) — επιβάλλεται
// στο submit· ΔΕΝ γίνεται από το auto-close cron (μόνο θεσμική απόφαση). Idempotent.
// State: ENT_CAMPAIGN::{kapPeriod} → CLOSED. Event: ENT_CAMPAIGN_CLOSED.
func (c *EntitlementCampaignContract) ForceCloseEntitlementCampaign(ctx contractapi.TransactionContextInterface, kapPeriod string) error {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get MSP ID: %w", err)
	}
	if mspID != "OpekepeMSP" && mspID != "MinistryMSP" {
		return fmt.Errorf("only OpekepeMSP or MinistryMSP can force-close an entitlement campaign, got %s", mspID)
	}
	if kapPeriod == "" {
		return fmt.Errorf("kapPeriod is required")
	}
	camp, key, err := getEntitlementCampaign(ctx, kapPeriod)
	if err != nil {
		return err
	}
	if camp == nil {
		return fmt.Errorf("no campaign found for period %s", kapPeriod)
	}
	if camp.Status == localmodels.CampaignClosed {
		return fmt.Errorf("campaign for period %s is already CLOSED", kapPeriod)
	}
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	camp.Status = localmodels.CampaignClosed
	camp.ClosedAt = ts.AsTime().UTC().Format(time.RFC3339)
	camp.ClosedBy = mspID + " (force)"
	if err := saveCampaign(ctx, camp, key); err != nil {
		return err
	}
	payload, _ := json.Marshal(localmodels.EntitlementCampaignPayload{
		KAPPeriod: kapPeriod, Status: string(camp.Status), Deadline: camp.Deadline,
	})
	return ctx.GetStub().SetEvent(localmodels.EventEntitlementCampaignClosed, payload)
}

// GetEntitlementCampaign επιστρέφει το campaign μιας περιόδου ως JSON string (query-only).
// Επιστρέφουμε string (όχι *struct) ώστε τα optional πεδία (closedAt/closedBy) να ΜΗΝ
// απαιτούνται από το auto-generated contractapi return schema όταν το campaign είναι OPEN.
func (c *EntitlementCampaignContract) GetEntitlementCampaign(ctx contractapi.TransactionContextInterface, kapPeriod string) (string, error) {
	if kapPeriod == "" {
		return "", fmt.Errorf("kapPeriod is required")
	}
	camp, _, err := getEntitlementCampaign(ctx, kapPeriod)
	if err != nil {
		return "", err
	}
	if camp == nil {
		return "", fmt.Errorf("no campaign found for period %s", kapPeriod)
	}
	b, err := json.Marshal(camp)
	if err != nil {
		return "", fmt.Errorf("failed to marshal campaign: %w", err)
	}
	return string(b), nil
}

// saveCampaign marshals and stores an EntitlementCampaign.
func saveCampaign(ctx contractapi.TransactionContextInterface, camp *localmodels.EntitlementCampaign, key string) error {
	bytes, err := json.Marshal(camp)
	if err != nil {
		return fmt.Errorf("failed to marshal campaign: %w", err)
	}
	if err := ctx.GetStub().PutState(key, bytes); err != nil {
		return fmt.Errorf("failed to store campaign: %w", err)
	}
	return nil
}
