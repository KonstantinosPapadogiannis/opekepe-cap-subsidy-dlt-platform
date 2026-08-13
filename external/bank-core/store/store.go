// Package store is the paying bank's Core Banking data layer — accounts keyed by
// ΑΦΜ and the transfer execution that reads them.
//
// It belongs to the Bank and to nobody else: no other organisation connects to
// this database, and this package has no idea a blockchain exists. That is the
// point of the external plane — the Bank's core banking system would exist,
// unchanged, if the consortium were switched off tomorrow.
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

// Store is the Bank's Core Banking registry.
type Store struct {
	db *pg.DB
}

// New wraps an open pool.
func New(db *pg.DB) *Store { return &Store{db: db} }

// Migrate applies the Bank's own schema. Idempotent.
func (s *Store) Migrate(ctx context.Context) error {
	return s.db.Migrate(ctx, migrations, "schema")
}

// Ready reports whether the registry can answer. "Ready" means the schema is
// applied, not merely that the database accepted a TCP connection — a connector
// that starts querying a freshly-created empty database would otherwise get
// "account not found" for every farmer and record real rejections on the ledger.
func (s *Store) Ready(ctx context.Context) error {
	if err := s.db.Ready(ctx); err != nil {
		return err
	}
	ok, err := s.db.TableExists(ctx, "bank_accounts")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("schema not applied (bank_accounts missing)")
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
