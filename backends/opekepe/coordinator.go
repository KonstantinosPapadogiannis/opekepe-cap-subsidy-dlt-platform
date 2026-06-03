package main

import (
	"strings"
	"sync"
)

// Coordinator bridges the two otherwise-independent flows. The annual ΕΑΕ
// eligibility assessment depends on the farmer's payment entitlements having
// been issued by the (parallel) entitlement flow. Because both flows run
// event-driven and concurrently, the orchestrator must wait at AssessEligibility
// until entitlements are ready — or until it knows they will never come (the
// entitlement request was rejected, e.g. by a failed tax verification).
//
// The coordinator records two signals observed on the entitlement-chaincode
// event stream, keyed by "{farmerId}|{kapPeriod}".
type Coordinator struct {
	mu       sync.Mutex
	ready    map[string]bool
	rejected map[string]bool
}

// NewCoordinator returns an empty coordinator.
func NewCoordinator() *Coordinator {
	return &Coordinator{
		ready:    make(map[string]bool),
		rejected: make(map[string]bool),
	}
}

func coordKey(farmerID, kapPeriod string) string {
	return farmerID + "|" + kapPeriod
}

// periodFromRequestID extracts the kapPeriod from "{farmerId}_{kapPeriod}".
func periodFromRequestID(requestID string) string {
	if i := strings.Index(requestID, "_"); i >= 0 {
		return requestID[i+1:]
	}
	return ""
}

// MarkReady records that entitlements were issued for a farmer/period.
func (c *Coordinator) MarkReady(farmerID, kapPeriod string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ready[coordKey(farmerID, kapPeriod)] = true
}

// MarkRejected records that the entitlement request was rejected (so the
// subsidy flow need not wait for entitlements that will never be issued).
func (c *Coordinator) MarkRejected(farmerID, kapPeriod string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rejected[coordKey(farmerID, kapPeriod)] = true
}

// IsReady reports whether entitlements have been issued.
func (c *Coordinator) IsReady(farmerID, kapPeriod string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready[coordKey(farmerID, kapPeriod)]
}

// IsRejected reports whether the entitlement request was rejected.
func (c *Coordinator) IsRejected(farmerID, kapPeriod string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rejected[coordKey(farmerID, kapPeriod)]
}
