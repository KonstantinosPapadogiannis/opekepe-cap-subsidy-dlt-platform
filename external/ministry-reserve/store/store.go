// Package store is the Ministry's National Reserve (Εθνικό Απόθεμα Δικαιωμάτων)
// — the ledger of how many payment entitlements the State may still allocate for
// a ΚΑΠ period, and how many are already committed.
//
// This is the Ministry's own instrument of national policy. It exists
// independently of any consortium; the blockchain merely asks it whether an
// allocation fits before recording one.
//
// The reserve is a COUNTER, which makes it the one registry where repeat delivery
// is not merely wasteful but wrong. Commits therefore go through the idempotency
// guard: a connector restart replays chaincode events from block 0, and without a
// key that would debit the reserve a second time for allocations already made.
package store

import (
	"context"
	"embed"
	"fmt"
	"os"
	"strconv"

	"opekepe/external/internal/logx"
	"opekepe/external/internal/pg"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store is the national reserve.
type Store struct {
	db *pg.DB
}

// New wraps an open pool.
func New(db *pg.DB) *Store { return &Store{db: db} }

// Migrate applies the reserve's own schema. Idempotent.
func (s *Store) Migrate(ctx context.Context) error {
	return s.db.Migrate(ctx, migrations, "schema")
}

// Ready reports whether the reserve can answer.
func (s *Store) Ready(ctx context.Context) error {
	if err := s.db.Ready(ctx); err != nil {
		return err
	}
	ok, err := s.db.TableExists(ctx, "national_reserve")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("schema not applied (national_reserve missing)")
	}
	return nil
}

// Params are the reserve's opening parameters for a ΚΑΠ period.
//
// These used to be compile-time constants inside the mock package, which meant
// changing national policy required rebuilding a Go binary. They are policy
// figures owned by the Ministry, so they belong in the Ministry's own
// configuration — where an official can change them for the next period without
// touching code. Defaults mirror CAP-2026-v1.entitlementRules.
type Params struct {
	Capacity         int
	EntitlementValue float64
	BonusRate        float64
}

// ParamsFromEnv reads the opening parameters, falling back to the CAP-2026-v1
// figures the system has always used.
func ParamsFromEnv() Params {
	return Params{
		Capacity:         envInt("RESERVE_CAPACITY", 1_000_000),
		EntitlementValue: envFloat("RESERVE_ENTITLEMENT_VALUE", 210.0),
		BonusRate:        envFloat("RESERVE_YOUNG_BONUS", 0.25),
	}
}

// Initialise opens the reserve for a period if it has never been opened.
// Deliberately never resets a consumed counter: re-running boot must not hand
// the State a fresh budget it has already spent.
func (s *Store) Initialise(ctx context.Context, kapPeriod string, p Params) (bool, error) {
	ct, err := s.db.Pool.Exec(ctx, `
		INSERT INTO national_reserve (kap_period, capacity, consumed, entitlement_value, bonus_rate)
		VALUES ($1, $2, 0, $3, $4)
		ON CONFLICT (kap_period) DO NOTHING`, kapPeriod, p.Capacity, p.EntitlementValue, p.BonusRate)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}

// BonusRate returns the young-farmer bonus factor recorded for a period.
func (s *Store) BonusRate(ctx context.Context, kapPeriod string) (float64, error) {
	var v float64
	err := s.db.Pool.QueryRow(ctx,
		`SELECT bonus_rate FROM national_reserve WHERE kap_period = $1`, kapPeriod).Scan(&v)
	return v, err
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envFloat(k string, def float64) float64 {
	if v := os.Getenv(k); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

// Open connects and returns a ready Store. A convenience for tests and one-off
// tools; the service itself opens the pool separately because it also hands the
// same pool to the idempotency log.
func Open(ctx context.Context, log *logx.Logger) (*Store, error) {
	db, err := pg.Open(ctx, log)
	if err != nil {
		return nil, err
	}
	return New(db), nil
}

// Close releases the connection pool.
func (s *Store) Close() {
	if s != nil {
		s.db.Close()
	}
}
