package mock

import "sync"

// Mock National Reserve (Εθνικό Απόθεμα Δικαιωμάτων) — the Ministry backend's
// view of the country-wide entitlement budget. The authoritative allocation
// arithmetic lives in the entitlement-chaincode (ApproveNationalAllocation,
// which reads the active policy); this mock plays the role of the reserve's
// availability check and parameter source.

const (
	// reserveCapacity is the total number of payment entitlements the national
	// reserve can issue for the ΚΑΠ period (illustrative figure).
	reserveCapacity = 1_000_000
	// baseEntitlementValue and youngBonusRate mirror CAP-2026-v1.entitlementRules.
	baseEntitlementValue = 210.0
	youngBonusRate       = 0.25
)

// NationalReserve tracks how many entitlements have been committed.
type NationalReserve struct {
	mu       sync.Mutex
	consumed int
}

// Reserve is the process-wide singleton used by the Ministry backend.
var Reserve = &NationalReserve{}

// CheckAvailability reports whether the reserve can cover requestedCount more
// entitlements, and how many remain.
func (r *NationalReserve) CheckAvailability(requestedCount int) (available bool, remaining int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	remaining = reserveCapacity - r.consumed
	return remaining >= requestedCount, remaining
}

// Commit draws requestedCount entitlements from the reserve (called once an
// allocation is approved on-chain).
func (r *NationalReserve) Commit(requestedCount int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.consumed += requestedCount
}

// Snapshot returns the reserve figures for the read API: total capacity, how many
// have been consumed, and how many remain.
func (r *NationalReserve) Snapshot() (capacity, consumed, remaining int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return reserveCapacity, r.consumed, reserveCapacity - r.consumed
}

// GetEntitlementValue returns the base €/ha value carried by the reserve.
func (r *NationalReserve) GetEntitlementValue() float64 { return baseEntitlementValue }

// GetBonusRate returns the young-farmer bonus factor.
func (r *NationalReserve) GetBonusRate() float64 { return youngBonusRate }

// EstimateAllocation returns the entitlement counts the Ministry expects the
// chaincode to compute for a farmer, for logging and the availability gate:
// base = floor(eligibleHa), bonus = floor(base × bonusRate) for YOUNG farmers.
func EstimateAllocation(eligibleHa float64, category string) (base, bonus, total int) {
	base = int(eligibleHa)
	if category == CategoryYoungReserve {
		bonus = int(float64(base) * youngBonusRate)
	}
	return base, bonus, base + bonus
}

// CategoryYoungReserve is duplicated here to avoid importing the chain package
// from the mock layer.
const CategoryYoungReserve = "YOUNG"
