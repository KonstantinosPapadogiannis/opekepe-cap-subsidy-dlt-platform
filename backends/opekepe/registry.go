package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"time"

	"opekepe/backends/internal/regclient"
)

// This file is the ΟΠΕΚΕΠΕ connector's view of ΟΠΕΚΕΠΕ's own back-office: the
// national ΛΠΙΣ and the farmer-registration workbench (external/opekepe-lpis).
//
// ΟΠΕΚΕΠΕ was excluded from the original split plan as too risky, and including
// it was the one scope decision taken against that advice. The reason is that
// leaving it out would have made the invariant "no connector holds a database
// credential EXCEPT one", which is not an invariant — it is a habit with a
// footnote, and footnotes erode. What stayed behind is everything that is
// genuinely consortium work: the orchestrator, the campaign scheduler, the farmer
// self-custody gateway, CA enrolment, the escalation with the Ministry, and the
// email carrying a farmer's one-time enrolment secret.

// Registration status constants — the wire values the registry uses.
const (
	RegPendingReview = "pending_review"
	RegApproved      = "approved"
	RegRejected      = "rejected"
	RegEnrolled      = "enrolled"
)

// RegistrationRequest is a farmer onboarding application as the registry holds it.
type RegistrationRequest struct {
	ID              string     `json:"id"`
	AFM             string     `json:"afm"`
	FullName        string     `json:"fullName"`
	Email           string     `json:"email"`
	Phone           string     `json:"phone"`
	Category        string     `json:"category"`
	BirthYear       int        `json:"birthYear"`
	DegreeIPFSCID   string     `json:"degreeIpfsCid,omitempty"`
	TaxisnetSub     string     `json:"taxisnetSub,omitempty"`
	Status          string     `json:"status"`
	RejectionReason string     `json:"rejectionReason,omitempty"`
	ApprovedBy      string     `json:"approvedBy,omitempty"`
	ApprovedAt      *time.Time `json:"approvedAt,omitempty"`
	SecretSentAt    *time.Time `json:"secretSentAt,omitempty"`
	EnrolledAt      *time.Time `json:"enrolledAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// CreateRegistrationInput is the payload for a new registration request.
type CreateRegistrationInput struct {
	AFM         string `json:"afm"`
	FullName    string `json:"fullName"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Category    string `json:"category"`
	BirthYear   int    `json:"birthYear"`
	TaxisnetSub string `json:"taxisnetSub"`
}

// LPISResult is the national land register's cross-check outcome.
type LPISResult struct {
	Found          bool    `json:"found"`
	Status         string  `json:"status"` // APPROVED | REJECTED
	RejectionCode  string  `json:"rejectionCode"`
	OfficialHa     float64 `json:"officialHa"`
	ParcelCount    int     `json:"parcelCount"`
	HectareDiffPct float64 `json:"hectareDiffPct"` // subsidy only
}

// LPISRecord is the ΛΠΙΣ provisioning payload.
type LPISRecord struct {
	AFM         string  `json:"afm"`
	OfficialHa  float64 `json:"officialHa"`
	ParcelCount int     `json:"parcelCount"`
	DiffPct     float64 `json:"diffPct"`
}

// HashSecret returns SHA-256 hex of the enrolment secret.
//
// The connector hashes BEFORE the value leaves this process: only the digest
// crosses to the registry, while the plaintext goes straight to the farmer's
// email. Sending the plaintext to the registry so it could hash it there would
// have put a live credential in an HTTP request body for no gain.
func HashSecret(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// notInLPIS is the outcome ΟΠΕΚΕΠΕ records when the national register answers
// that it holds nothing for this ΑΦΜ — a verified fact, reached only on a
// definite answer.
func notInLPIS() LPISResult {
	return LPISResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_LPIS"}
}

// backoffice is the connector's gateway to ΟΠΕΚΕΠΕ's own records.
type backoffice struct {
	reg *regclient.Client
}

// ── national ΛΠΙΣ ────────────────────────────────────────────────────────────

// crossCheck runs the national land cross-check for one ΑΦΜ in the given view.
func (b backoffice) crossCheck(ctx context.Context, afm, view string) (LPISResult, error) {
	var out LPISResult
	if err := b.reg.Get(ctx, "/v1/lpis/"+url.PathEscape(afm)+"?view="+view, &out); err != nil {
		return LPISResult{}, err
	}
	return out, nil
}

// provisionLPIS writes a farmer's national ΛΠΙΣ figures.
func (b backoffice) provisionLPIS(ctx context.Context, rec LPISRecord) (map[string]any, error) {
	var out map[string]any
	if err := b.reg.Post(ctx, "/v1/lpis", "", rec, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ── registration workbench ───────────────────────────────────────────────────

func (b backoffice) createRegistration(ctx context.Context, in CreateRegistrationInput) (*RegistrationRequest, error) {
	var out RegistrationRequest
	if err := b.reg.Post(ctx, "/v1/registrations", "", in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (b backoffice) registrationByAFM(ctx context.Context, afm string) (*RegistrationRequest, error) {
	var out RegistrationRequest
	if err := b.reg.Get(ctx, "/v1/registrations/by-afm/"+url.PathEscape(afm), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (b backoffice) registrationByID(ctx context.Context, id string) (*RegistrationRequest, error) {
	var out RegistrationRequest
	if err := b.reg.Get(ctx, "/v1/registrations/"+url.PathEscape(id), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (b backoffice) listRegistrations(ctx context.Context, status string) ([]RegistrationRequest, error) {
	var out []RegistrationRequest
	if err := b.reg.Get(ctx, "/v1/registrations?status="+url.QueryEscape(status), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (b backoffice) setDiplomaCID(ctx context.Context, id, cid string) error {
	return b.reg.Patch(ctx, "/v1/registrations/"+url.PathEscape(id)+"/diploma", "",
		map[string]string{"cid": cid}, nil)
}

// approveRegistration marks a registration approved and records the digest of the
// enrolment secret.
//
// The idempotency key is the registration id, so a retry after a network timeout
// replays the stored answer instead of approving twice. A second approval is not
// merely wasteful: FarmerCARegister falls back to "identity modify" on an ΑΦΜ that
// is already registered, so it silently resets an enrolment secret the farmer has
// already been emailed. The registry additionally enforces the pending_review
// guard itself, so the rule cannot be bypassed by any other caller.
func (b backoffice) approveRegistration(ctx context.Context, id, approvedBy, secretHash string) error {
	body := map[string]string{"approvedBy": approvedBy, "secretHash": secretHash}
	return b.reg.Post(ctx, "/v1/registrations/"+url.PathEscape(id)+"/approve", "reg-approve:"+id, body, nil)
}

func (b backoffice) rejectRegistration(ctx context.Context, id, reason, rejectedBy string) error {
	body := map[string]string{"reason": reason, "rejectedBy": rejectedBy}
	return b.reg.Post(ctx, "/v1/registrations/"+url.PathEscape(id)+"/reject", "", body, nil)
}

func (b backoffice) markEnrolled(ctx context.Context, afm string) error {
	return b.reg.Post(ctx, "/v1/registrations/by-afm/"+url.PathEscape(afm)+"/enrolled", "", struct{}{}, nil)
}

// reopenEnrollment ξανανοίγει το παράθυρο έκδοσης πιστοποιητικού για ένα ΑΦΜ που
// είναι ήδη εγγεγραμμένο — αποκλειστικά για ανάκτηση χαμένου wallet (recovery.go).
// Το μητρώο απαντά 409 αν το ΑΦΜ δεν είναι σε κατάσταση `enrolled`, οπότε δεν
// υπάρχει τρόπος να χρησιμοποιηθεί ως πλάγιος δρόμος για πρώτη εγγραφή.
func (b backoffice) reopenEnrollment(ctx context.Context, afm string) error {
	return b.reg.Post(ctx, "/v1/registrations/by-afm/"+url.PathEscape(afm)+"/reopen-enrollment", "", struct{}{}, nil)
}

// errNotPending and checkApprovable are the connector's copy of the approval
// guard the registry ALSO enforces on its own side (external/opekepe-lpis/
// regapproval). Deliberately duplicated, not shared:
//
//   - the registry enforces it because a rule that protects a record must not be
//     bypassable by any caller;
//   - the connector checks it first because it lets the portal show a clean
//     "already approved" instead of a 409 surfaced from a downstream service, and
//     because it avoids minting a CA secret for an approval that will be refused.
//
// Twelve lines on each side is the right price for a rule that must hold even if
// one of the two services is replaced.
var errNotPending = errors.New("registration is not pending review")

// checkApprovable reports whether a registration in the given status may proceed
// through approval. Only a pending_review registration may be (re-)approved:
// a second approval silently resets the farmer's already-emailed CA enrolment
// secret, because FarmerCARegister falls back to "identity modify" on an ΑΦΜ that
// is already registered rather than failing.
func checkApprovable(status string) error {
	if status != RegPendingReview {
		return errNotPending
	}
	return nil
}
