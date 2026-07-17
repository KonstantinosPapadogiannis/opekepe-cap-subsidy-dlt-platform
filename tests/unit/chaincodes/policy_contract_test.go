// Centralized (non-colocated) unit test for chaincodes/policy-chaincode/contracts.
// Lives in tests/ per project policy — imports the exported contracts package as
// an ordinary dependency (via the replace directive in go.mod) and drives it
// through contractapi.TransactionContext + the hand-rolled mocks in ./mocks,
// exactly like a real Invoke would, instead of colocating a _test.go file next
// to the contract (see tests/unit/README.md for why some tests can't do this).
package chaincodes_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/policy-chaincode/contracts"

	"opekepe-tests/unit/chaincodes/mocks"
)

func newCtx(mspID string) *contractapi.TransactionContext {
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(mocks.NewStub())
	ctx.SetClientIdentity(mocks.NewClientIdentity(mspID))
	return ctx
}

// basePolicy returns a policy that passes CreatePolicy's validation unmodified —
// every case below clones it and breaks exactly one field.
func basePolicy(version string) models.EligibilityPolicy {
	return models.EligibilityPolicy{
		Version:       version,
		EffectiveDate: "2026-01-01T00:00:00Z",
		ExpiryDate:    "2027-01-01T00:00:00Z",
		Eligibility: models.EligibilityRules{
			MinHectares:             0.3,
			MaxHectares:             0,
			MinAge:                  18,
			AllowedFarmerCategories: []string{"PROFESSIONAL", "YOUNG"},
		},
		YoungFarmerBonus: models.YoungFarmerBonusConfig{BonusFactor: 0.25, MaxHectares: 25},
		PenaltyRules: []models.PenaltyRule{
			{MaxDiffPercent: 0.03, PenaltyFactor: 0},
			{MaxDiffPercent: 0.2, PenaltyFactor: 0.5},
			{MaxDiffPercent: 1, PenaltyFactor: -1},
		},
		PaymentSchemes: map[string]models.PaymentScheme{
			"BISS": {Name: "BISS", BaseValuePerHectare: 150, MaxPaymentEuros: 5000},
		},
		EntitlementRules: models.EntitlementRulesConfig{
			BaseValuePerHectare:      150,
			YoungFarmerBonusFactor:   0.25,
			MaxEntitlementsPerFarmer: 100,
		},
		Escalation: models.EscalationConfig{ThresholdEuros: 5000},
	}
}

func marshal(t *testing.T, p models.EligibilityPolicy) string {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	return string(b)
}

func TestCreatePolicy_Valid(t *testing.T) {
	c := &contracts.PolicyContract{}
	ctx := newCtx("OpekepeMSP")

	if err := c.CreatePolicy(ctx, marshal(t, basePolicy("CAP-2026-v1"))); err != nil {
		t.Fatalf("CreatePolicy() unexpected error: %v", err)
	}

	got, err := c.GetActivePolicy(ctx)
	if err != nil {
		t.Fatalf("GetActivePolicy() unexpected error: %v", err)
	}
	if got.Version != "CAP-2026-v1" {
		t.Errorf("active version = %q, want CAP-2026-v1", got.Version)
	}
	if got.UpdatedBy != "OpekepeMSP" {
		t.Errorf("UpdatedBy = %q, want OpekepeMSP (sourced from the ClientIdentity mock)", got.UpdatedBy)
	}
}

func TestCreatePolicy_DuplicateVersionRejected(t *testing.T) {
	c := &contracts.PolicyContract{}
	ctx := newCtx("OpekepeMSP")

	if err := c.CreatePolicy(ctx, marshal(t, basePolicy("CAP-2026-v1"))); err != nil {
		t.Fatalf("first CreatePolicy() unexpected error: %v", err)
	}
	err := c.CreatePolicy(ctx, marshal(t, basePolicy("CAP-2026-v1")))
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate CreatePolicy() error = %v, want substring %q", err, "already exists")
	}
}

func TestCreatePolicy_InvalidJSON(t *testing.T) {
	c := &contracts.PolicyContract{}
	err := c.CreatePolicy(newCtx("OpekepeMSP"), "{not json")
	if err == nil || !strings.Contains(err.Error(), "invalid policy JSON") {
		t.Fatalf("CreatePolicy() error = %v, want substring %q", err, "invalid policy JSON")
	}
}

func TestCreatePolicy_ValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*models.EligibilityPolicy)
		wantErr string
	}{
		{"missing version", func(p *models.EligibilityPolicy) { p.Version = "" }, "version is required"},
		{"missing dates", func(p *models.EligibilityPolicy) { p.EffectiveDate = "" }, "effectiveDate and expiryDate are required"},
		{"non-RFC3339 effective date", func(p *models.EligibilityPolicy) { p.EffectiveDate = "2026-01-01" }, "invalid effectiveDate"},
		{"expiry before effective", func(p *models.EligibilityPolicy) { p.ExpiryDate = "2025-01-01T00:00:00Z" }, "effectiveDate must be before expiryDate"},
		{"negative minHectares", func(p *models.EligibilityPolicy) { p.Eligibility.MinHectares = -1 }, "minHectares must be >= 0"},
		{"maxHectares below min", func(p *models.EligibilityPolicy) {
			p.Eligibility.MinHectares = 5
			p.Eligibility.MaxHectares = 3
		}, "maxHectares must be greater than minHectares"},
		{"negative minAge", func(p *models.EligibilityPolicy) { p.Eligibility.MinAge = -1 }, "minAge must be >= 0"},
		{"empty allowed categories", func(p *models.EligibilityPolicy) { p.Eligibility.AllowedFarmerCategories = nil }, "allowedFarmerCategories must not be empty"},
		{"invalid farmer category", func(p *models.EligibilityPolicy) { p.Eligibility.AllowedFarmerCategories = []string{"ROBOT"} }, "invalid farmer category"},
		{"empty penalty rules", func(p *models.EligibilityPolicy) { p.PenaltyRules = nil }, "penaltyRules must not be empty"},
		{"unsorted penalty rules", func(p *models.EligibilityPolicy) {
			p.PenaltyRules = []models.PenaltyRule{{MaxDiffPercent: 0.5, PenaltyFactor: 0}, {MaxDiffPercent: 0.2, PenaltyFactor: 0.1}}
		}, "must be strictly greater than previous"},
		{"penalty factor out of range", func(p *models.EligibilityPolicy) {
			p.PenaltyRules = []models.PenaltyRule{{MaxDiffPercent: 0.5, PenaltyFactor: 2}}
		}, "penaltyFactor must be in [0,1]"},
		{"empty payment schemes", func(p *models.EligibilityPolicy) { p.PaymentSchemes = nil }, "paymentSchemes must not be empty"},
		{"negative bonus factor", func(p *models.EligibilityPolicy) { p.YoungFarmerBonus.BonusFactor = -1 }, "bonusFactor must be >= 0"},
		{"negative base value", func(p *models.EligibilityPolicy) { p.EntitlementRules.BaseValuePerHectare = -1 }, "baseValuePerHectare must be >= 0"},
		{"negative entitlement bonus", func(p *models.EligibilityPolicy) { p.EntitlementRules.YoungFarmerBonusFactor = -1 }, "youngFarmerBonusFactor must be >= 0"},
		{"negative max entitlements", func(p *models.EligibilityPolicy) { p.EntitlementRules.MaxEntitlementsPerFarmer = -1 }, "maxEntitlementsPerFarmer must be >= 0"},
		{"negative escalation threshold", func(p *models.EligibilityPolicy) { p.Escalation.ThresholdEuros = -1 }, "thresholdEuros must be >= 0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := basePolicy("CAP-2026-" + tc.name)
			tc.mutate(&p)

			c := &contracts.PolicyContract{}
			err := c.CreatePolicy(newCtx("OpekepeMSP"), marshal(t, p))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("CreatePolicy() error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}
