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

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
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
		KapPeriod:     "2023-2027", // απαιτούμενο από το CreatePolicy — χωρίς αυτό η validation κόβει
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

// seedActivePolicy creates the first policy so UpdatePolicy has an ACTIVE pointer
// to build on, returning the same ctx (shared stub) for the follow-up call.
func seedActivePolicy(t *testing.T, ctx *contractapi.TransactionContext, c *contracts.PolicyContract, version string) {
	t.Helper()
	if err := c.CreatePolicy(ctx, marshal(t, basePolicy(version))); err != nil {
		t.Fatalf("seed CreatePolicy(%s): %v", version, err)
	}
}

func TestUpdatePolicy_Valid(t *testing.T) {
	c := &contracts.PolicyContract{}
	ctx := newCtx("OpekepeMSP")
	seedActivePolicy(t, ctx, c, "CAP-2026-v1")

	if err := c.UpdatePolicy(ctx, marshal(t, basePolicy("CAP-2026-v2"))); err != nil {
		t.Fatalf("UpdatePolicy() unexpected error: %v", err)
	}
	got, err := c.GetActivePolicy(ctx)
	if err != nil {
		t.Fatalf("GetActivePolicy() unexpected error: %v", err)
	}
	if got.Version != "CAP-2026-v2" {
		t.Errorf("active version after update = %q, want CAP-2026-v2", got.Version)
	}
}

func TestUpdatePolicy_NoActiveRejected(t *testing.T) {
	// UpdatePolicy on a virgin ledger (no CreatePolicy first) must refuse and
	// point the caller at CreatePolicy, rather than silently seeding the first one.
	c := &contracts.PolicyContract{}
	err := c.UpdatePolicy(newCtx("OpekepeMSP"), marshal(t, basePolicy("CAP-2026-v1")))
	if err == nil || !strings.Contains(err.Error(), "no active policy found") {
		t.Fatalf("UpdatePolicy() error = %v, want substring %q", err, "no active policy found")
	}
}

func TestUpdatePolicy_DuplicateVersionRejected(t *testing.T) {
	c := &contracts.PolicyContract{}
	ctx := newCtx("OpekepeMSP")
	seedActivePolicy(t, ctx, c, "CAP-2026-v1")

	// Re-submitting the already-active version string must be rejected (a new
	// version requires a new id, never an in-place overwrite of history).
	err := c.UpdatePolicy(ctx, marshal(t, basePolicy("CAP-2026-v1")))
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("UpdatePolicy() dup error = %v, want substring %q", err, "already exists")
	}
}

func TestUpdatePolicy_InvalidJSONAndValidation(t *testing.T) {
	c := &contracts.PolicyContract{}
	ctx := newCtx("OpekepeMSP")
	seedActivePolicy(t, ctx, c, "CAP-2026-v1")

	if err := c.UpdatePolicy(ctx, "{broken"); err == nil || !strings.Contains(err.Error(), "invalid policy JSON") {
		t.Fatalf("UpdatePolicy() bad json error = %v, want substring %q", err, "invalid policy JSON")
	}
	// A validation failure must be caught before any state write, same as CreatePolicy.
	bad := basePolicy("CAP-2026-v2")
	bad.Eligibility.MinHectares = -1
	if err := c.UpdatePolicy(ctx, marshal(t, bad)); err == nil || !strings.Contains(err.Error(), "minHectares must be >= 0") {
		t.Fatalf("UpdatePolicy() validation error = %v, want substring %q", err, "minHectares must be >= 0")
	}
}

func TestGetPolicyByVersion(t *testing.T) {
	c := &contracts.PolicyContract{}
	ctx := newCtx("OpekepeMSP")
	seedActivePolicy(t, ctx, c, "CAP-2026-v1")

	got, err := c.GetPolicyByVersion(ctx, "CAP-2026-v1")
	if err != nil {
		t.Fatalf("GetPolicyByVersion() unexpected error: %v", err)
	}
	if got.Version != "CAP-2026-v1" {
		t.Errorf("version = %q, want CAP-2026-v1", got.Version)
	}

	if _, err := c.GetPolicyByVersion(ctx, ""); err == nil || !strings.Contains(err.Error(), "version is required") {
		t.Fatalf("empty version error = %v, want substring %q", err, "version is required")
	}
	if _, err := c.GetPolicyByVersion(ctx, "CAP-9999-vX"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing version error = %v, want substring %q", err, "not found")
	}
}

func TestListPolicyVersions(t *testing.T) {
	c := &contracts.PolicyContract{}
	ctx := newCtx("OpekepeMSP")
	seedActivePolicy(t, ctx, c, "CAP-2026-v1")
	if err := c.UpdatePolicy(ctx, marshal(t, basePolicy("CAP-2026-v2"))); err != nil {
		t.Fatalf("UpdatePolicy(v2): %v", err)
	}

	list, err := c.ListPolicyVersions(ctx)
	if err != nil {
		t.Fatalf("ListPolicyVersions() unexpected error: %v", err)
	}
	// Exactly the two stored versions — the POLICY::ACTIVE pointer key must be
	// filtered out (it holds a bare version string, not a policy document).
	if len(list) != 2 {
		t.Fatalf("ListPolicyVersions() len = %d, want 2 (ACTIVE pointer must be excluded)", len(list))
	}
	seen := map[string]bool{}
	for _, p := range list {
		seen[p.Version] = true
	}
	if !seen["CAP-2026-v1"] || !seen["CAP-2026-v2"] {
		t.Errorf("versions = %v, want both CAP-2026-v1 and CAP-2026-v2", seen)
	}
}

func TestGetPolicyHistory(t *testing.T) {
	c := &contracts.PolicyContract{}
	ctx := newCtx("OpekepeMSP")
	stub := ctx.GetStub().(*mocks.Stub)

	// Two writes to the SAME version key across two distinct transactions →
	// GetHistoryForKey must return both snapshots, oldest-first. CreatePolicy and a
	// re-PutState (simulated here via a direct second CreatePolicy path is blocked by
	// the dup guard, so we drive the version key through the ledger with NextTx).
	seedActivePolicy(t, ctx, c, "CAP-2026-v1")
	stub.NextTx("tx-mock-2")
	// A second write to the same key: reuse CreatePolicy's storage path by writing an
	// amended copy directly, mirroring what a hotfix re-PutState would record.
	amended := basePolicy("CAP-2026-v1")
	amended.YoungFarmerBonus.BonusFactor = 0.30
	stub.State[models.PrefixPolicy+"::CAP-2026-v1"] = []byte(marshal(t, amended))
	_ = stub.PutState(models.PrefixPolicy+"::CAP-2026-v1", []byte(marshal(t, amended)))

	hist, err := c.GetPolicyHistory(ctx, "CAP-2026-v1")
	if err != nil {
		t.Fatalf("GetPolicyHistory() unexpected error: %v", err)
	}
	if len(hist) < 2 {
		t.Fatalf("GetPolicyHistory() len = %d, want >= 2 (create + amend)", len(hist))
	}
	if hist[0].TxID != "tx-mock-1" || hist[len(hist)-1].TxID != "tx-mock-2" {
		t.Errorf("history txIds = [%s..%s], want oldest tx-mock-1 → newest tx-mock-2", hist[0].TxID, hist[len(hist)-1].TxID)
	}
	if hist[0].Policy == nil || hist[0].Policy.Version != "CAP-2026-v1" {
		t.Errorf("oldest history entry policy not decoded: %+v", hist[0])
	}

	if _, err := c.GetPolicyHistory(ctx, ""); err == nil || !strings.Contains(err.Error(), "version is required") {
		t.Fatalf("empty version history error = %v, want substring %q", err, "version is required")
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
