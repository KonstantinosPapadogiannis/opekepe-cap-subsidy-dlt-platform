// Package store is ΟΠΕΚΕΠΕ's own back-office data:
//
//   - the national ΛΠΙΣ (Land Parcel Identification System) — an EU-mandated
//     register that every member state keeps whether or not it runs a ledger, and
//     the authority against which the Region's measurements are cross-checked;
//   - the registration workbench — farmer applications waiting for a case officer
//     to approve or reject them, and the diploma CID for the young-farmer gate.
//
// What is NOT here is just as deliberate. ΟΠΕΚΕΠΕ's ORCHESTRATION — the campaign
// scheduler, the farmer self-custody gateway, the two-phase escalation with the
// Ministry — stays in the connector. That is consortium work, not a fact about a
// register, and moving it here would have made this "the OPEKEPE service" rather
// than "OPEKEPE's records".
//
// Two schemas, because they are two registers with two lifecycles that merely
// happen to be operated by the same agency.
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

// Store is ΟΠΕΚΕΠΕ's ΛΠΙΣ and registration back-office.
type Store struct {
	db *pg.DB
}

// New wraps an open pool.
func New(db *pg.DB) *Store { return &Store{db: db} }

// Migrate applies both schemas. Idempotent.
func (s *Store) Migrate(ctx context.Context) error {
	for _, name := range []string{"lpis", "registration"} {
		if err := s.db.Migrate(ctx, migrations, name); err != nil {
			return err
		}
	}
	return nil
}

// Ready reports whether the registry can answer — database reachable AND both
// schemas applied.
func (s *Store) Ready(ctx context.Context) error {
	if err := s.db.Ready(ctx); err != nil {
		return err
	}
	for _, t := range []string{"lpis_holdings", "registration_requests"} {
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
