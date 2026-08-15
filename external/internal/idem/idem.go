// Package idem gives the registries at-most-once semantics for the writes where
// a repeat would be wrong rather than merely wasteful.
//
// Why it is needed: the connectors drive registry writes from chaincode events,
// and svc.listenLoop replays from block 0 on every reconnect when checkpointing
// is off (the default). Before this package, a connector restart re-ran every
// past event — which for the Ministry meant debiting the national reserve a
// second time for allocations it had already committed. Upserts keyed by a
// natural primary key were always safe; counters and state transitions were not.
//
// Contract: same key + same body → the stored response is replayed verbatim with
// its original status. Same key + different body → 409, because that is a caller
// bug (two different requests claiming to be the same operation) and guessing
// which one wins would be worse than refusing.
package idem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"opekepe/external/internal/httpsrv"
	"opekepe/external/internal/pg"
)

// HeaderKey is the request header carrying the caller's idempotency key.
// The connector derives it from data it already has (pay:{applicationID}:{attempt},
// res:{requestID}, reg-approve:{registrationID}) so the same logical operation
// produces the same key across restarts without any shared state.
const HeaderKey = "Idempotency-Key"

// ReplayedHeader marks a response that was served from the log rather than
// re-executed, so an operator reading a connector log can tell the difference.
const ReplayedHeader = "Idempotency-Replayed"

// Schema is applied by every registry on boot, next to its own migration.
// Kept here rather than copied into five migration files so the five copies
// cannot drift.
const Schema = `
CREATE TABLE IF NOT EXISTS idem_keys (
  key          text PRIMARY KEY,
  endpoint     text        NOT NULL,
  request_hash text        NOT NULL,
  status       int         NOT NULL,
  response     jsonb       NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idem_keys_created_idx ON idem_keys (created_at);
`

// retention bounds the log. Keys are derived from application/request ids that
// never recur, so anything this old can only be dead weight.
const retention = 30 * 24 * time.Hour

// Guard wraps handlers with the replay log.
type Guard struct {
	db *pg.DB
}

// New applies the schema and prunes expired keys. Called once at boot.
func New(ctx context.Context, db *pg.DB) (*Guard, error) {
	if _, err := db.Pool.Exec(ctx, Schema); err != nil {
		return nil, err
	}
	if _, err := db.Pool.Exec(ctx,
		`DELETE FROM idem_keys WHERE created_at < now() - $1::interval`,
		retention.String()); err != nil && db.Log != nil {
		db.Log.Warn("idempotency log prune failed: %v", err)
	}
	return &Guard{db: db}, nil
}

// Wrap makes h idempotent for callers that send an Idempotency-Key. A request
// without the header runs straight through: the caller is asserting the
// operation is naturally safe to repeat (every upsert in these registries is,
// being keyed by ΑΦΜ), and forcing a key on those would only add ceremony.
func (g *Guard) Wrap(endpoint string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(HeaderKey)
		if key == "" {
			h(w, r)
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		r.Body.Close()
		if err != nil {
			httpsrv.WriteErr(w, http.StatusBadRequest, "read body: "+err.Error())
			return
		}
		// The handler still needs to read the body it was denied above.
		r.Body = io.NopCloser(bytes.NewReader(body))
		sum := sha256.Sum256(body)
		hash := hex.EncodeToString(sum[:])

		var (
			prevHash     string
			prevEndpoint string
			prevStatus   int
			prevBody     []byte
		)
		err = g.db.Pool.QueryRow(r.Context(),
			`SELECT request_hash, endpoint, status, response FROM idem_keys WHERE key = $1`, key,
		).Scan(&prevHash, &prevEndpoint, &prevStatus, &prevBody)

		switch {
		case err == nil && prevHash == hash && prevEndpoint == endpoint:
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set(ReplayedHeader, "true")
			w.WriteHeader(prevStatus)
			_, _ = w.Write(prevBody)
			g.db.Log.Info("idempotent replay of %s key=%s (rid=%s)", endpoint, key, httpsrv.RequestID(r.Context()))
			return
		case err == nil:
			g.db.Log.Warn("idempotency key %s reused for a different request (%s vs %s)", key, prevEndpoint, endpoint)
			httpsrv.WriteErr(w, http.StatusConflict,
				"idempotency key already used for a different request")
			return
		case !errors.Is(err, pgx.ErrNoRows):
			httpsrv.WriteErr(w, http.StatusServiceUnavailable, "idempotency log unavailable: "+err.Error())
			return
		}

		rec := &capture{ResponseWriter: w, status: http.StatusOK}
		h(rec, r)

		// Only successful outcomes are worth replaying. A 4xx/5xx is either the
		// caller's bug (which a retry should hit again) or a transient failure
		// (which a retry SHOULD be allowed to re-attempt) — recording either
		// would freeze a bad answer in place.
		if rec.status >= 200 && rec.status < 300 {
			payload := rec.buf.Bytes()
			if !json.Valid(payload) {
				payload = []byte(`{}`)
			}
			if _, err := g.db.Pool.Exec(r.Context(),
				`INSERT INTO idem_keys (key, endpoint, request_hash, status, response)
				 VALUES ($1,$2,$3,$4,$5) ON CONFLICT (key) DO NOTHING`,
				key, endpoint, hash, rec.status, payload); err != nil {
				// The operation itself succeeded and the response is already
				// being written; failing here would report a false error to the
				// caller. Log loudly instead — the worst case is one repeated
				// execution on a retry, which is what we had before this package.
				g.db.Log.Error("could not record idempotency key %s: %v", key, err)
			}
		}
	}
}

// capture buffers the handler's response so it can be stored for replay.
type capture struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (c *capture) WriteHeader(code int) {
	c.status = code
	c.ResponseWriter.WriteHeader(code)
}

func (c *capture) Write(b []byte) (int, error) {
	c.buf.Write(b)
	return c.ResponseWriter.Write(b)
}
