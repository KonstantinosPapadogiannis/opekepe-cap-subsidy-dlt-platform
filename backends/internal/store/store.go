// Package store is the per-organisation external-registry layer: the real
// database each authority consults before it endorses a transaction, replacing
// the compiled-in mock.Dataset. Each backend opens ONLY its own database (its
// own sovereign registry — AADE's tax DB, Regional's cadastre, the Bank's core
// banking) from the DATABASE_URL environment variable, so no org can read
// another's records. The result types mirror the ones the handlers already
// consume, so swapping mock.* for store.* is mechanical.
//
// A nil *Store is valid and means "no database configured": callers fall back to
// the mock fixtures, so a dev host without Postgres still runs the seeded
// scenarios. The migrations and seed are idempotent, so boot is safe to repeat.
package store

import (
	"context"
	"embed"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"opekepe/backends/internal/logx"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store is one organisation's connection to its own external registry.
type Store struct {
	pool *pgxpool.Pool
	log  *logx.Logger
}

// Open connects to the database named by DATABASE_URL. It returns (nil, nil)
// when the variable is unset, signalling "no external DB configured" so the
// caller can fall back to the mock fixtures.
func Open(ctx context.Context, log *logx.Logger) (*Store, error) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return nil, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(cctx, url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// Ping with a short retry loop — the DB container may still be starting.
	if err := ping(cctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database not reachable: %w", err)
	}
	return &Store{pool: pool, log: log}, nil
}

func ping(ctx context.Context, pool *pgxpool.Pool) error {
	var last error
	for i := 0; i < 10; i++ {
		if err := pool.Ping(ctx); err == nil {
			return nil
		} else {
			last = err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return last
}

// Close releases the connection pool. Safe on a nil Store.
func (s *Store) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

// Migrate applies the embedded DDL for the given schema name (e.g. "aade").
// The SQL is written to be idempotent (CREATE TABLE IF NOT EXISTS …).
func (s *Store) Migrate(ctx context.Context, name string) error {
	sql, err := migrations.ReadFile("migrations/" + name + ".sql")
	if err != nil {
		return fmt.Errorf("read migration %q: %w", name, err)
	}
	if _, err := s.pool.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("apply migration %q: %w", name, err)
	}
	if s.log != nil {
		s.log.Info("schema %q applied", name)
	}
	return nil
}
