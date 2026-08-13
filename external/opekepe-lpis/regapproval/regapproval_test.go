package regapproval_test

import (
	"errors"
	"testing"

	"opekepe/external/opekepe-lpis/regapproval"
)

// TestCheckApprovable proves the fix for the registration-approval
// idempotency bug: only a pending_review registration may proceed to
// (re-)approval. Approving anything else must be rejected up front, since a
// second approval call would otherwise silently reset a farmer's
// already-emailed CA enrollment secret.
func TestCheckApprovable(t *testing.T) {
	for _, status := range []string{"approved", "rejected", "enrolled", ""} {
		if err := regapproval.CheckApprovable(status); !errors.Is(err, regapproval.ErrNotPending) {
			t.Errorf("status=%q: expected ErrNotPending, got %v", status, err)
		}
	}
	if err := regapproval.CheckApprovable(regapproval.PendingReview); err != nil {
		t.Errorf("pending_review must be approvable, got %v", err)
	}
}
