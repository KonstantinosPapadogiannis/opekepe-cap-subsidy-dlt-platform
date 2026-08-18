package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Registration status constants.
const (
	RegPendingReview = "pending_review"
	RegApproved      = "approved"
	RegRejected      = "rejected"
	RegEnrolled      = "enrolled"
)

// RegistrationRequest is a farmer onboarding application.
type RegistrationRequest struct {
	ID              string     `json:"id"`
	AFM             string     `json:"afm"`
	FullName        string     `json:"fullName"`
	Email           string     `json:"email"`
	Phone           string     `json:"phone"`
	Category        string     `json:"category"`
	BirthYear       int        `json:"birthYear"`
	DegreeIPFSCID   string     `json:"degreeIpfsCid,omitempty"` // YOUNG diploma CID (IPFS/Kubo); set at upload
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

// CreateRegistrationInput is the payload for a new registration request. The
// JSON tags are the wire shape of POST /v1/registrations.
type CreateRegistrationInput struct {
	AFM         string `json:"afm"`
	FullName    string `json:"fullName"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Category    string `json:"category"`
	BirthYear   int    `json:"birthYear"`
	TaxisnetSub string `json:"taxisnetSub"`
}

// HashSecret returns SHA-256 hex of the enrollment secret (audit only).
func HashSecret(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// CreateRegistration inserts a new registration request.
func (s *Store) CreateRegistration(ctx context.Context, in CreateRegistrationInput) (*RegistrationRequest, error) {
	in.AFM = strings.TrimSpace(in.AFM)
	if in.AFM == "" {
		return nil, errors.New("afm is required")
	}
	var id string
	err := s.db.Pool.QueryRow(ctx, `
		INSERT INTO registration_requests
		  (afm, full_name, email, phone, category, birth_year, taxisnet_sub, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id`,
		in.AFM, in.FullName, in.Email, in.Phone, in.Category, in.BirthYear, in.TaxisnetSub, RegPendingReview).
		Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			return nil, fmt.Errorf("registration already exists for AFM %s", in.AFM)
		}
		return nil, err
	}
	return s.GetRegistrationByID(ctx, id)
}

// SetRegistrationDiplomaCID stores the uploaded diploma's IPFS CID on a pending
// young-farmer registration. Idempotent; a re-upload overwrites the prior CID.
func (s *Store) SetRegistrationDiplomaCID(ctx context.Context, id, cid string) error {
	ct, err := s.db.Pool.Exec(ctx, `
		UPDATE registration_requests SET degree_ipfs_cid = $2, updated_at = now()
		 WHERE id = $1`, id, cid)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return errors.New("registration not found")
	}
	return nil
}

// GetRegistrationByAFM returns the MOST RECENT registration for an AFM. An ΑΦΜ can
// now hold several rows — every rejection stays on file for ever as an audit trail —
// but at most one of them is active (see the registration_requests_afm_active partial
// index). Every caller wants the current state of the farmer's onboarding, which is
// always the newest row: the active one when there is one, otherwise the last rejection.
func (s *Store) GetRegistrationByAFM(ctx context.Context, afm string) (*RegistrationRequest, error) {
	return s.scanRegistration(s.db.Pool.QueryRow(ctx, `
		SELECT id, afm, full_name, email, phone, category, birth_year, degree_ipfs_cid, taxisnet_sub,
		       status, rejection_reason, approved_by, approved_at, secret_sent_at, enrolled_at,
		       created_at, updated_at
		  FROM registration_requests WHERE afm = $1
		 ORDER BY created_at DESC LIMIT 1`, afm))
}

// GetRegistrationByID returns a registration by UUID.
func (s *Store) GetRegistrationByID(ctx context.Context, id string) (*RegistrationRequest, error) {
	return s.scanRegistration(s.db.Pool.QueryRow(ctx, `
		SELECT id, afm, full_name, email, phone, category, birth_year, degree_ipfs_cid, taxisnet_sub,
		       status, rejection_reason, approved_by, approved_at, secret_sent_at, enrolled_at,
		       created_at, updated_at
		  FROM registration_requests WHERE id = $1`, id))
}

// ListRegistrationsByStatus returns registrations filtered by status.
func (s *Store) ListRegistrationsByStatus(ctx context.Context, status string) ([]RegistrationRequest, error) {
	rows, err := s.db.Pool.Query(ctx, `
		SELECT id, afm, full_name, email, phone, category, birth_year, degree_ipfs_cid, taxisnet_sub,
		       status, rejection_reason, approved_by, approved_at, secret_sent_at, enrolled_at,
		       created_at, updated_at
		  FROM registration_requests
		 WHERE status = $1
		 ORDER BY created_at DESC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RegistrationRequest
	for rows.Next() {
		r, err := scanRegistrationRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ApproveRegistration marks approved, stores secret hash, records email sent time.
func (s *Store) ApproveRegistration(ctx context.Context, id, approvedBy, secretHash string) error {
	ct, err := s.db.Pool.Exec(ctx, `
		UPDATE registration_requests SET
		  status = $2, ca_secret_hash = $3, secret_sent_at = now(),
		  approved_by = $4, approved_at = now(), updated_at = now()
		 WHERE id = $1 AND status = $5`,
		id, RegApproved, secretHash, approvedBy, RegPendingReview)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return errors.New("registration not found or not approvable")
	}
	return nil
}

// RejectRegistration marks a request rejected.
func (s *Store) RejectRegistration(ctx context.Context, id, reason, rejectedBy string) error {
	ct, err := s.db.Pool.Exec(ctx, `
		UPDATE registration_requests SET
		  status = $2, rejection_reason = $3, approved_by = $4, approved_at = now(), updated_at = now()
		 WHERE id = $1 AND status = $5`,
		id, RegRejected, reason, rejectedBy, RegPendingReview)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return errors.New("registration not found or not pending")
	}
	return nil
}

// ReopenEnrollment moves an ENROLLED registration back to APPROVED, which is the
// only way a second certificate is ever issued for an ΑΦΜ.
//
// ── ΓΙΑΤΙ Η ΚΑΤΑΣΤΑΣΗ ΕΙΝΑΙ ΤΟ ΠΑΡΑΘΥΡΟ ────────────────────────────────────────
//
// Ο κωδικός εγγραφής που φεύγει με email ΔΕΝ είναι μιας χρήσης στη μεριά της Αρχής
// Πιστοποίησης: το Fabric CA τρέχει με maxenrollments: -1, οπότε το ίδιο ζεύγος
// (farmer_<ΑΦΜ>, secret) εκδίδει καινούριο πιστοποιητικό όσες φορές του ζητηθεί,
// για πάντα. Μιας χρήσης τον κάνει ΑΥΤΗ η γραμμή: enroll επιτρέπεται μόνο όσο η
// αίτηση είναι `approved`, και η πρώτη επιτυχής έκδοση την κλείνει σε `enrolled`
// (MarkEnrolled). Χωρίς αυτό, όποιος έχει κάποτε δει το email μπορεί να κόψει νέα
// ταυτότητα FarmersMSP για ξένο ΑΦΜ όποτε θέλει.
//
// Η ΜΟΝΗ νόμιμη επανέκδοση είναι η ανάκτηση χαμένου wallet (recovery.go), που
// πρώτα απενεργοποιεί on-chain το παλιό κλειδί και μετά καλεί αυτό εδώ. Το
// enrolled_at ΔΕΝ μηδενίζεται: μένει ως απόδειξη ότι το ΑΦΜ έχει ήδη εγγραφεί μία
// φορά — αυτό ακριβώς ξεχωρίζει αργότερα την ανάκτηση από την πρώτη εγγραφή.
func (s *Store) ReopenEnrollment(ctx context.Context, afm string) error {
	ct, err := s.db.Pool.Exec(ctx, `
		UPDATE registration_requests SET status = $2, updated_at = now()
		 WHERE afm = $1 AND status = $3`, afm, RegApproved, RegEnrolled)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return errors.New("no enrolled registration for this ΑΦΜ")
	}
	return nil
}

// MarkEnrolled updates status when farmer completes wallet enroll.
func (s *Store) MarkEnrolled(ctx context.Context, afm string) error {
	_, err := s.db.Pool.Exec(ctx, `
		UPDATE registration_requests SET status = $2, enrolled_at = now(), updated_at = now()
		 WHERE afm = $1 AND status = $3`, afm, RegEnrolled, RegApproved)
	return err
}

func (s *Store) scanRegistration(row interface {
	Scan(dest ...any) error
}) (*RegistrationRequest, error) {
	var r RegistrationRequest
	var rej, appr, cid *string
	var apprAt, sentAt, enrolledAt *time.Time
	err := row.Scan(
		&r.ID, &r.AFM, &r.FullName, &r.Email, &r.Phone, &r.Category, &r.BirthYear, &cid,
		&r.TaxisnetSub, &r.Status, &rej, &appr, &apprAt, &sentAt, &enrolledAt,
		&r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return nil, errors.New("registration not found")
		}
		return nil, err
	}
	if rej != nil {
		r.RejectionReason = *rej
	}
	if appr != nil {
		r.ApprovedBy = *appr
	}
	if cid != nil {
		r.DegreeIPFSCID = *cid
	}
	r.ApprovedAt = apprAt
	r.SecretSentAt = sentAt
	r.EnrolledAt = enrolledAt
	return &r, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRegistrationRow(rows rowScanner) (*RegistrationRequest, error) {
	var r RegistrationRequest
	var rej, appr, cid *string
	var apprAt, sentAt, enrolledAt *time.Time
	err := rows.Scan(
		&r.ID, &r.AFM, &r.FullName, &r.Email, &r.Phone, &r.Category, &r.BirthYear, &cid,
		&r.TaxisnetSub, &r.Status, &rej, &appr, &apprAt, &sentAt, &enrolledAt,
		&r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if rej != nil {
		r.RejectionReason = *rej
	}
	if appr != nil {
		r.ApprovedBy = *appr
	}
	if cid != nil {
		r.DegreeIPFSCID = *cid
	}
	r.ApprovedAt = apprAt
	r.SecretSentAt = sentAt
	r.EnrolledAt = enrolledAt
	return &r, nil
}
