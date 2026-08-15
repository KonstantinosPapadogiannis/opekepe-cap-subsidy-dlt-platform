package store

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

// Taxisnet account policy. These mirror what a real citizen IdP enforces:
// a minimum password length, a bcrypt work factor, and an account lockout that
// throttles online brute-force attempts.
const (
	taxisnetMaxFailedAttempts = 5
	taxisnetLockoutDuration   = 15 * time.Minute
	taxisnetMinPasswordLen    = 8
	taxisnetDefaultBcryptCost = 12
)

// Auth errors surfaced to the login/activation UI (Greek, user-facing).
var (
	ErrTaxisnetBadPassword  = errors.New("λάθος ΑΦΜ ή κωδικός Taxisnet")
	ErrTaxisnetLocked       = errors.New("ο λογαριασμός κλειδώθηκε προσωρινά λόγω αποτυχημένων προσπαθειών — δοκιμάστε σε λίγο")
	ErrTaxisnetNotActivated = errors.New("ο λογαριασμός δεν έχει ενεργοποιηθεί — ενεργοποιήστε τον με ΑΦΜ + νέο κωδικό")
	ErrTaxisnetWeakPassword = errors.New("ο κωδικός πρέπει να έχει τουλάχιστον 8 χαρακτήρες")
	ErrTaxisnetExists       = errors.New("υπάρχει ήδη ενεργός λογαριασμός Taxisnet για αυτό το ΑΦΜ — κάντε είσοδο")
	ErrTaxisnetNoTaxRecord  = errors.New("το ΑΦΜ δεν βρέθηκε στο φορολογικό μητρώο της ΑΑΔΕ")
)

// TaxisnetAccount is a citizen identity record (without the password hash).
type TaxisnetAccount struct {
	AFM                string
	FullName           string
	Email              string
	Status             string
	MustChangePassword bool
	HasPassword        bool
}

func bcryptCost() int {
	if v := os.Getenv("TAXISNET_BCRYPT_COST"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= bcrypt.MinCost && n <= bcrypt.MaxCost {
			return n
		}
	}
	return taxisnetDefaultBcryptCost
}

func (s *Store) taxRecordExists(ctx context.Context, afm string) (bool, error) {
	var n int
	if err := s.db.Pool.QueryRow(ctx, `SELECT count(*) FROM tax_records WHERE afm = $1`, afm).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// GetTaxisnetAccount returns the identity record for an ΑΦΜ (nil, nil if absent).
func (s *Store) GetTaxisnetAccount(ctx context.Context, afm string) (*TaxisnetAccount, error) {
	afm = strings.TrimSpace(afm)
	var a TaxisnetAccount
	err := s.db.Pool.QueryRow(ctx, `
		SELECT afm, full_name, email, status, must_change_password, password_hash IS NOT NULL
		  FROM taxisnet_accounts WHERE afm = $1`, afm).
		Scan(&a.AFM, &a.FullName, &a.Email, &a.Status, &a.MustChangePassword, &a.HasPassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// ProvisionTaxisnetAccount creates or updates a citizen account. The ΑΦΜ must
// exist in the tax registry (a real taxpayer). When password is non-empty the
// account is set active with that password (used by seed / staff provisioning);
// when empty the account is left un-activated for the citizen to set their own.
func (s *Store) ProvisionTaxisnetAccount(ctx context.Context, afm, fullName, email, password, source string) error {
	afm = strings.TrimSpace(afm)
	if afm == "" {
		return errors.New("afm is required")
	}
	if source == "" {
		source = "provisioned"
	}
	ok, err := s.taxRecordExists(ctx, afm)
	if err != nil {
		return err
	}
	if !ok {
		return ErrTaxisnetNoTaxRecord
	}
	var hash *string
	status := "provisioned"
	if password != "" {
		if len([]rune(password)) < taxisnetMinPasswordLen {
			return ErrTaxisnetWeakPassword
		}
		h, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost())
		if err != nil {
			return err
		}
		hs := string(h)
		hash = &hs
		status = "active"
	}
	_, err = s.db.Pool.Exec(ctx, `
		INSERT INTO taxisnet_accounts (afm, full_name, email, password_hash, status, source, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6, now())
		ON CONFLICT (afm) DO UPDATE SET
			full_name     = EXCLUDED.full_name,
			email         = EXCLUDED.email,
			password_hash = COALESCE(EXCLUDED.password_hash, taxisnet_accounts.password_hash),
			status        = CASE WHEN EXCLUDED.password_hash IS NOT NULL THEN 'active' ELSE taxisnet_accounts.status END,
			failed_attempts = 0,
			locked_until  = NULL,
			updated_at    = now()`,
		afm, fullName, email, hash, status, source)
	return err
}

// ActivateTaxisnetAccount is the citizen self-service path: an ΑΦΜ that is a known
// taxpayer but has no password yet sets their own. Refuses if already activated.
//
// The pre-check below (GetTaxisnetAccount / HasPassword) is a fast, friendly
// rejection path only — it does NOT by itself prevent two concurrent activation
// requests for the same brand-new ΑΦΜ from both passing the check and racing to
// set the password (whoever wrote last would silently win, letting a second
// caller overwrite a citizen's just-set password). The actual guard is the
// `WHERE taxisnet_accounts.password_hash IS NULL` clause on the upsert below,
// which makes the whole check-and-set atomic: if a concurrent request already
// activated the account, this UPDATE touches zero rows, RETURNING yields no
// row, and we report ErrTaxisnetExists instead of clobbering the winner.
func (s *Store) ActivateTaxisnetAccount(ctx context.Context, afm, fullName, email, password string) error {
	afm = strings.TrimSpace(afm)
	ok, err := s.taxRecordExists(ctx, afm)
	if err != nil {
		return err
	}
	if !ok {
		return ErrTaxisnetNoTaxRecord
	}
	if len([]rune(password)) < taxisnetMinPasswordLen {
		return ErrTaxisnetWeakPassword
	}
	acct, err := s.GetTaxisnetAccount(ctx, afm)
	if err != nil {
		return err
	}
	if acct != nil && acct.HasPassword {
		return ErrTaxisnetExists
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost())
	if err != nil {
		return err
	}
	var activatedAFM string
	err = s.db.Pool.QueryRow(ctx, `
		INSERT INTO taxisnet_accounts (afm, full_name, email, password_hash, status, source, updated_at)
		VALUES ($1,$2,$3,$4,'active','self', now())
		ON CONFLICT (afm) DO UPDATE SET
			full_name     = COALESCE(NULLIF(EXCLUDED.full_name,''), taxisnet_accounts.full_name),
			email         = COALESCE(NULLIF(EXCLUDED.email,''), taxisnet_accounts.email),
			password_hash = EXCLUDED.password_hash,
			status        = 'active',
			must_change_password = false,
			failed_attempts = 0,
			locked_until  = NULL,
			updated_at    = now()
		WHERE taxisnet_accounts.password_hash IS NULL
		RETURNING afm`,
		afm, fullName, email, string(h)).Scan(&activatedAFM)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTaxisnetExists
	}
	return err
}

// VerifyTaxisnetLogin authenticates ΑΦΜ + password against the account store,
// enforcing lockout. On a wrong password it increments the failure counter (and
// locks after the threshold) inside a row-locking transaction so concurrent
// attempts can't race the counter.
func (s *Store) VerifyTaxisnetLogin(ctx context.Context, afm, password string) (*TaxisnetAccount, error) {
	afm = strings.TrimSpace(afm)
	tx, err := s.db.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	// Rollback after a successful Commit returns pgx.ErrTxClosed, which is expected
	// and safe to discard; a genuine rollback failure here can't change the outcome
	// since the transaction is already being abandoned.
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		fullName, email, status string
		hash                    *string
		mustChange              bool
		failed                  int
		lockedUntil             *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT full_name, email, status, password_hash, must_change_password, failed_attempts, locked_until
		  FROM taxisnet_accounts WHERE afm = $1 FOR UPDATE`, afm).
		Scan(&fullName, &email, &status, &hash, &mustChange, &failed, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTaxisnetBadPassword // do not leak whether the ΑΦΜ exists
	}
	if err != nil {
		return nil, err
	}
	if status == "disabled" {
		return nil, ErrTaxisnetBadPassword
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		return nil, ErrTaxisnetLocked
	}
	if hash == nil {
		return nil, ErrTaxisnetNotActivated
	}

	if bcrypt.CompareHashAndPassword([]byte(*hash), []byte(password)) != nil {
		failed++
		var lock *time.Time
		if failed >= taxisnetMaxFailedAttempts {
			t := time.Now().Add(taxisnetLockoutDuration)
			lock = &t
		}
		if _, e := tx.Exec(ctx, `UPDATE taxisnet_accounts SET failed_attempts=$2, locked_until=$3, updated_at=now() WHERE afm=$1`, afm, failed, lock); e != nil {
			return nil, e
		}
		if e := tx.Commit(ctx); e != nil {
			return nil, e
		}
		if lock != nil {
			return nil, ErrTaxisnetLocked
		}
		return nil, ErrTaxisnetBadPassword
	}

	if _, err = tx.Exec(ctx, `UPDATE taxisnet_accounts SET failed_attempts=0, locked_until=NULL, last_login_at=now(), updated_at=now() WHERE afm=$1`, afm); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &TaxisnetAccount{
		AFM: afm, FullName: fullName, Email: email,
		Status: status, MustChangePassword: mustChange, HasPassword: true,
	}, nil
}
