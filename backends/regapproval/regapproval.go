// Package regapproval holds the pure status guard used before a farmer
// registration is (re-)approved. It lives outside backends/internal/ (and
// outside any org's package main) specifically so it is a plain importable
// Go package: tests/ can exercise it directly instead of relying on the
// documented backends/internal/*_test.go colocation exception.
package regapproval

import "errors"

// PendingReview mirrors store.RegPendingReview. Duplicated here rather than
// imported (backends/internal/store is compiler-blocked from import by
// sibling modules like tests/) so this package stays free of the internal/
// visibility barrier.
const PendingReview = "pending_review"

// ErrNotPending is returned by CheckApprovable for any status other than
// PendingReview.
var ErrNotPending = errors.New("registration is not pending review")

// CheckApprovable reports whether a registration in the given status may
// proceed through approval. Only a pending_review registration may be
// (re-)approved; approving anything else must be rejected before the
// caller touches the CA/ledger, because a second approval call silently
// resets the farmer's already-emailed CA enrollment secret (FarmerCARegister
// falls back to "identity modify" on an already-registered ΑΦΜ instead of
// erroring).
func CheckApprovable(status string) error {
	if status != PendingReview {
		return ErrNotPending
	}
	return nil
}
