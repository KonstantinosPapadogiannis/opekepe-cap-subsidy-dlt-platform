// Package store is the Regional Authority's own parcel registry — the region's
// κτηματολόγιο, deliberately independent of the national ΛΠΙΣ that OPEKEPE keeps
// (Decision #9). Two authorities measuring the same land independently is what
// makes the cross-check at OPEKEPE meaningful; a shared database would make it
// theatre.
//
// This package belongs to the Region and to nobody else. It has no idea a
// blockchain exists, and the module it lives in cannot import the Fabric SDK.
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

// Store is the Regional cadastre.
type Store struct {
	db *pg.DB
}

// New wraps an open pool.
func New(db *pg.DB) *Store { return &Store{db: db} }

// Migrate applies the cadastre's own schema. Idempotent.
func (s *Store) Migrate(ctx context.Context) error {
	return s.db.Migrate(ctx, migrations, "schema")
}

// Ready reports whether the cadastre can answer — database reachable AND schema
// applied. Anything less would let the connector start recording
// PARCELS_NOT_IN_REGIONAL_REGISTRY for farmers whose parcels are merely not
// loaded yet, and those rejections go on an immutable ledger.
func (s *Store) Ready(ctx context.Context) error {
	if err := s.db.Ready(ctx); err != nil {
		return err
	}
	ok, err := s.db.TableExists(ctx, "land_holdings")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("schema not applied (land_holdings missing)")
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
