// Package pg is the Postgres plumbing shared by every external-registry service:
// open a pool, wait for the database to actually answer, apply that registry's
// embedded schema. It holds NO business logic — each registry owns its own
// tables, its own queries and its own migration file, and this package never
// learns what any of them contain.
//
// The contract deliberately differs from the code it replaces
// (backends/internal/store.Open, which returned (nil, nil) when DATABASE_URL was
// unset so callers could silently fall back to in-memory fixtures). A registry
// service with no database has nothing to serve: Open fails, the process refuses
// to start, and the connector sees an unreachable registry instead of a
// confidently wrong answer.
package pg

import (
	"context"
	"embed"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"opekepe/external/internal/logx"
)

// DB is one registry's connection to its own database.
type DB struct {
	Pool *pgxpool.Pool
	Log  *logx.Logger
}

// Open connects to the database named by DATABASE_URL and blocks until it
// answers a ping. Unlike the store.Open it replaces, an empty DATABASE_URL is a
// fatal configuration error, not a "run without a database" mode.
func Open(ctx context.Context, log *logx.Logger) (*DB, error) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return nil, fmt.Errorf("DATABASE_URL is not set — a registry service cannot run without its database")
	}
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	pool, err := pgxpool.New(cctx, url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// The db container may still be starting even behind compose's
	// `depends_on: service_healthy` — pg_isready answers before Postgres has
	// finished its recovery pass on a cold volume.
	if err := ping(cctx, pool, log); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database not reachable: %w", err)
	}
	return &DB{Pool: pool, Log: log}, nil
}

func ping(ctx context.Context, pool *pgxpool.Pool, log *logx.Logger) error {
	var last error
	for i := 0; i < 30; i++ {
		if err := pool.Ping(ctx); err == nil {
			return nil
		} else {
			last = err
		}
		if i == 4 && log != nil {
			log.Warn("database not answering yet (%v) — still retrying", last)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return last
}

// Close releases the connection pool. Safe on a nil DB.
func (d *DB) Close() {
	if d != nil && d.Pool != nil {
		d.Pool.Close()
	}
}

// Migrate applies one embedded DDL file. The SQL is written to be idempotent
// (CREATE TABLE IF NOT EXISTS …) so boot is safe to repeat, which is what lets a
// registry and a not-yet-migrated connector share a database during rollout.
func (d *DB) Migrate(ctx context.Context, fs embed.FS, name string) error {
	sql, err := fs.ReadFile("migrations/" + name + ".sql")
	if err != nil {
		return fmt.Errorf("read migration %q: %w", name, err)
	}
	if _, err := d.Pool.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("apply migration %q: %w", name, err)
	}
	if d.Log != nil {
		d.Log.Info("schema %q applied", name)
	}
	return nil
}

// Ready reports whether the database still answers. Backs the /v1/ready probe,
// which is in turn the compose healthcheck the connector's depends_on waits on.
func (d *DB) Ready(ctx context.Context) error {
	if d == nil || d.Pool == nil {
		return fmt.Errorf("no database")
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return d.Pool.Ping(cctx)
}

// TableExists reports whether a relation is present. Registries use it in their
// readiness probe so "ready" means "schema applied", not merely "TCP answered" —
// otherwise a connector can start querying a freshly-created empty database.
func (d *DB) TableExists(ctx context.Context, table string) (bool, error) {
	var ok bool
	err := d.Pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&ok)
	return ok, err
}
