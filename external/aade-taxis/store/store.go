// Package store is the ΑΑΔΕ's own data: the tax registry (φορολογική ενημερότητα,
// κατηγορία αγρότη, ασφαλιστική ικανότητα) and the Taxisnet account store that
// citizens authenticate against.
//
// This is the clearest case in the system for the external plane. The ΑΑΔΕ has
// kept a tax register for decades and would keep it if every blockchain on earth
// were switched off; the consortium is a consumer of its answers, not its owner.
// Accordingly this package has no idea a ledger exists, and the module it lives
// in cannot import the Fabric SDK.
package store

import (
	"context"
	"embed"
	"fmt"

	"opekepe/external/internal/logx"
	"opekepe/external/internal/pg"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store is the ΑΑΔΕ's tax registry and Taxisnet account store.
type Store struct {
	db *pg.DB
}

// New wraps an open pool.
func New(db *pg.DB) *Store { return &Store{db: db} }

// Migrate applies the ΑΑΔΕ's own schema. Idempotent.
func (s *Store) Migrate(ctx context.Context) error {
	return s.db.Migrate(ctx, migrations, "schema")
}

// Ready reports whether the registry can answer — database reachable AND schema
// applied. Without the schema check a connector could start screening taxpayers
// against an empty table and endorse TAXPAYER_NOT_FOUND rejections onto an
// immutable ledger for people who are simply not loaded yet.
func (s *Store) Ready(ctx context.Context) error {
	if err := s.db.Ready(ctx); err != nil {
		return err
	}
	for _, t := range []string{"tax_records", "taxisnet_accounts"} {
		ok, err := s.db.TableExists(ctx, t)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("schema not applied (%s missing)", t)
		}
	}
	return nil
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
