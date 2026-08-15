// Package regapproval holds the pure status guard applied before a farmer
// registration is (re-)approved.
//
// It now lives beside the register it guards, and the guard is enforced INSIDE
// the registry's approve handler rather than only in the caller. That is the
// point of the move: a rule that protects a record belongs with the record, so
// there is no path to the data that can skip it.
package regapproval

import "errors"

// PendingReview mirrors store.RegPendingReview.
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
