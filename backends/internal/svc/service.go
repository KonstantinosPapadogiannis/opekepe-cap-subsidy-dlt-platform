// Package svc is the shared runtime for the five backend services: it boots a
// Fabric Gateway connection for an organisation, subscribes to chaincode event
// streams (with optional file checkpointing and automatic reconnection), and
// provides graceful-shutdown plumbing. Each backend's main() reduces to
// "bootstrap, register handlers, run".
package svc

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/fabric"
	"opekepe/backends/internal/logx"
	"opekepe/backends/internal/sse"
)

// Handler processes a single chaincode event.
type Handler func(ctx context.Context, ev *client.ChaincodeEvent)

// Service is one organisation's running backend.
type Service struct {
	Key        string
	Log        *logx.Logger
	Conn       *fabric.Conn
	NetworkDir string
	// Events fans out every chaincode event this Service subscribes to (see
	// Listen) to any connected SSE client (see httpapi's /api/events route),
	// so open dashboards can refresh live instead of polling.
	Events *sse.Hub

	stateDir      string
	useCheckpoint bool
	startBlock    uint64
	wg            sync.WaitGroup
}

// Bootstrap resolves configuration, connects to the org's gateway peer, and
// prints a start-up banner.
func Bootstrap(orgKey, title, subtitle string) (*Service, error) {
	log := logx.New(orgKey)

	org, err := config.Org(orgKey)
	if err != nil {
		return nil, err
	}
	netDir, err := config.NetworkDir(org.OrgDir)
	if err != nil {
		return nil, err
	}
	conn, err := fabric.Connect(org, netDir)
	if err != nil {
		return nil, err
	}

	repoRoot := filepath.Dir(netDir)
	s := &Service{
		Key:           orgKey,
		Log:           log,
		Conn:          conn,
		NetworkDir:    netDir,
		Events:        sse.NewHub(),
		stateDir:      filepath.Join(repoRoot, ".backend-state", orgKey),
		useCheckpoint: os.Getenv("OPEKEPE_CHECKPOINT") == "1",
		startBlock:    parseStartBlock(),
	}

	log.Banner(title, subtitle)
	log.Info("MSP %s · gateway peer %s · channel %s", org.MSPID, org.PeerEndpoint, config.ChannelName)
	if s.useCheckpoint {
		log.Info("event checkpointing ENABLED (state dir %s)", s.stateDir)
	} else {
		log.Info("replaying events from block %d (checkpointing off)", s.startBlock)
	}
	return s, nil
}

func parseStartBlock() uint64 {
	if v := os.Getenv("OPEKEPE_START_BLOCK"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			return n
		}
	}
	return 0
}

// Listen subscribes to a chaincode's events and dispatches each to h in a
// dedicated goroutine. It reconnects automatically if the stream drops.
func (s *Service) Listen(ctx context.Context, chaincode string, h Handler) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.listenLoop(ctx, chaincode, h)
	}()
}

func (s *Service) listenLoop(ctx context.Context, chaincode string, h Handler) {
	backoff := time.Second
	for ctx.Err() == nil {
		var cp *client.FileCheckpointer
		if s.useCheckpoint {
			if err := os.MkdirAll(s.stateDir, 0o750); err == nil {
				if c, err := fabric.NewCheckpointer(filepath.Join(s.stateDir, chaincode+".json")); err == nil {
					cp = c
				}
			}
		}

		events, err := s.Conn.EventStream(ctx, chaincode, cp, s.startBlock)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.Log.Error("subscribe %s failed: %v (retry in %s)", chaincode, err, backoff)
			sleep(ctx, backoff)
			backoff = nextBackoff(backoff)
			continue
		}
		s.Log.Info("subscribed to %s events", chaincode)
		backoff = time.Second

		for ev := range events {
			h(ctx, ev)
			if sent, dropped := s.Events.Broadcast(ev.EventName, ev.Payload); dropped > 0 {
				s.Log.Warn("sse: dropped %d/%d slow client(s) for %s", dropped, sent+dropped, ev.EventName)
			}
			if cp != nil {
				_ = cp.CheckpointChaincodeEvent(ev)
			}
		}

		if ctx.Err() != nil {
			return
		}
		s.Log.Warn("%s event stream closed; reconnecting in %s", chaincode, backoff)
		sleep(ctx, backoff)
		backoff = nextBackoff(backoff)
	}
}

// Wait blocks until ctx is cancelled and all listener goroutines have stopped.
func (s *Service) Wait() { s.wg.Wait() }

// Close releases the gateway connection.
func (s *Service) Close() {
	if s.Conn != nil {
		s.Conn.Close()
	}
}

// SignalContext returns a context cancelled on SIGINT/SIGTERM.
func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
}

// Unmarshal decodes an event payload into v, returning false on error.
func Unmarshal(ev *client.ChaincodeEvent, v any) bool {
	return json.Unmarshal(ev.Payload, v) == nil
}

// JSON marshals v to bytes (errors are impossible for the plain structs used here).
func JSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// JSONString marshals v to a string, for use as a chaincode argument.
func JSONString(v any) string { return string(JSON(v)) }

// Short truncates a transaction id for compact logging.
func Short(id string) string {
	if len(id) > 12 {
		return id[:12] + "…"
	}
	return id
}

// Report logs the outcome of a submitted transaction: success, a benign replay
// skip (debug), or a genuine failure (error).
func (s *Service) Report(action, outcome string, err error) {
	if err == nil {
		if outcome == "" {
			s.Log.Info("✓ %s committed", action)
		} else {
			s.Log.Info("✓ %s committed (%s)", action, outcome)
		}
		return
	}
	if Benign(err) {
		s.Log.Debug("· %s skipped: %v", action, err)
		return
	}
	s.Log.Error("✗ %s: %v", action, err)
}

// Benign reports whether an error is an expected idempotency/ordering guard from
// the chaincode (e.g. a step replayed after the flow already advanced). Such
// errors are logged at debug level rather than as failures.
func Benign(err error) bool {
	if err == nil {
		return true
	}
	// A cross-org submit whose co-endorser was still behind carries the SAME
	// wording as a replay guard ("must be ALLOCATED before issuance, got
	// SUBMITTED") and used to be filed under it — which is how an entitlement
	// issuance that never happened left no trace above debug level. It is the
	// opposite of benign: the step is owed on the ledger and did not run.
	if fabric.Stale(err) {
		return false
	}
	msg := err.Error()
	for _, sub := range []string{
		"already exists", "already registered", "must be ", "terminal status",
		"is not PENDING", "not yet recorded", "must be recorded before",
		"must be called first", "in terminal status", "already finalized",
		"already allocated", "not yet complete",
	} {
		if strings.Contains(msg, sub) {
			return true
		}
	}
	return false
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func nextBackoff(d time.Duration) time.Duration {
	d *= 2
	if d > 15*time.Second {
		return 15 * time.Second
	}
	return d
}
