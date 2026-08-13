// Package regclient is the connector's side of the connector↔registry boundary:
// a small JSON/HTTP client for this organisation's own external registry
// (its tax database, cadastre, core banking, national reserve, ΛΠΙΣ).
//
// It is transport plumbing only — the analogue of internal/fabric for the other
// direction — and contains no per-organisation business logic, which is why it
// is shared while the registries themselves are not.
//
// # The distinction this package exists to make
//
// The code it replaces could not fail. `screen(ctx, afm) store.TaxResult` either
// answered from Postgres or, on ANY error, silently answered from the in-memory
// fixtures — and those fixtures are empty, so "the tax database is unreachable"
// and "this ΑΦΜ is not a taxpayer" produced the same answer: a rejection, signed
// and written to the ledger as if the authority had actually checked.
//
// Here the two are different types:
//
//	ErrNotFound     — the registry answered, and the record does not exist.
//	                  A legitimate business fact. Endorse the rejection.
//	ErrUnavailable  — the registry did not answer. NOT a fact about the farmer.
//	                  Endorse nothing; let /ready go red and the event be replayed.
//
// An authority that cannot consult its own registry has not verified anything,
// and must not sign as though it had.
package regclient

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"opekepe/backends/internal/logx"
)

// ErrNotFound means the registry answered 404: the record genuinely does not
// exist. Callers should translate this into their domain's "not in the registry"
// outcome and proceed — it is an answer, not a failure.
var ErrNotFound = errors.New("registry: record not found")

// ErrUnavailable means the registry could not be consulted at all — connection
// refused, timeout, 5xx. Callers MUST NOT endorse or submit anything on this
// path; there is no verified fact to record.
var ErrUnavailable = errors.New("registry: unreachable")

// APIError is a 4xx other than 404 — a bug in the caller (bad payload, reused
// idempotency key). Retrying will not help.
type APIError struct {
	Status  int
	Message string
	Path    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("registry %s: %d %s", e.Path, e.Status, e.Message)
}

// Client talks to one organisation's registry over its private org-net.
type Client struct {
	base  string
	token string
	hc    *http.Client
	log   *logx.Logger
}

// New builds a client from REGISTRY_URL and REGISTRY_TOKEN.
//
// Both are mandatory and there is deliberately no "no registry configured" mode:
// that was store.Open's (nil, nil) contract, and it is precisely what let a
// misconfigured deployment run happily while answering from nothing. A connector
// that cannot reach its authority's registry should fail to start, loudly.
func New(log *logx.Logger) (*Client, error) {
	base := strings.TrimRight(os.Getenv("REGISTRY_URL"), "/")
	if base == "" {
		return nil, errors.New("REGISTRY_URL is not set — the connector cannot reach its organisation's registry")
	}
	if _, err := url.Parse(base); err != nil {
		return nil, fmt.Errorf("REGISTRY_URL is not a valid URL: %w", err)
	}
	token := os.Getenv("REGISTRY_TOKEN")
	if token == "" {
		return nil, errors.New("REGISTRY_TOKEN is not set — refusing to call the registry unauthenticated")
	}
	return &Client{
		base:  base,
		token: token,
		log:   log,
		hc: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				MaxIdleConnsPerHost: 8,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}, nil
}

// BaseURL is the configured registry address, for start-up banners.
func (c *Client) BaseURL() string { return c.base }

// Get performs a read. Reads are safe to repeat, so a connection-level failure
// or a 502/503/504 is retried up to three times with a short backoff — long
// enough to ride out a registry restart, short enough not to stall an event
// handler.
func (c *Client) Get(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, "", nil, out, true)
}

// Post performs a write.
//
// A write is retried ONLY when the caller supplies an idempotency key: without
// one, a timeout is genuinely ambiguous (the registry may have committed before
// the connection dropped) and a blind retry could pay a farmer twice. With one,
// the registry replays its stored response instead of re-executing, so the retry
// is safe by construction. Pass "" for naturally idempotent upserts.
func (c *Client) Post(ctx context.Context, path, idemKey string, in, out any) error {
	return c.do(ctx, http.MethodPost, path, idemKey, in, out, idemKey != "")
}

// Put performs an idempotent replace. Safe to retry by definition.
func (c *Client) Put(ctx context.Context, path string, in, out any) error {
	return c.do(ctx, http.MethodPut, path, "", in, out, true)
}

// Patch performs a partial update. Retried only with an idempotency key, for the
// same reason as Post.
func (c *Client) Patch(ctx context.Context, path, idemKey string, in, out any) error {
	return c.do(ctx, http.MethodPatch, path, idemKey, in, out, idemKey != "")
}

// Ready reports whether the registry is serving. Backs the connector's own
// /ready probe, so "this connector is ready" transitively means "its authority
// can actually be consulted".
func (c *Client) Ready(ctx context.Context) error {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, c.base+"/v1/ready", nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer drain(resp)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: /v1/ready returned %d", ErrUnavailable, resp.StatusCode)
	}
	return nil
}

const maxAttempts = 3

func (c *Client) do(ctx context.Context, method, path, idemKey string, in, out any, retry bool) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return fmt.Errorf("encode request for %s: %w", path, err)
		}
	}
	rid := newRequestID()

	attempts := 1
	if retry {
		attempts = maxAttempts
	}

	var last error
	for attempt := 1; attempt <= attempts; attempt++ {
		err := c.attempt(ctx, method, path, idemKey, rid, body, out)
		if err == nil {
			return nil
		}
		last = err
		// Only an unreachable registry is worth another try. A 404 is an answer,
		// a 4xx is our bug, and a decoding failure will fail identically.
		if !errors.Is(err, ErrUnavailable) || attempt == attempts {
			return err
		}
		wait := time.Duration(attempt*attempt) * 100 * time.Millisecond
		c.log.Debug("registry %s %s failed (%v) — retry %d/%d in %s [rid=%s]",
			method, path, err, attempt, attempts-1, wait, rid)
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %v", ErrUnavailable, ctx.Err())
		case <-time.After(wait):
		}
	}
	return last
}

func (c *Client) attempt(ctx context.Context, method, path, idemKey, rid string, body []byte, out any) error {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return fmt.Errorf("build request for %s: %w", path, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-Request-Id", rid)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}

	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer drain(resp)

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: %s %s returned %d", ErrUnavailable, method, path, resp.StatusCode)
	case resp.StatusCode >= 400:
		return &APIError{Status: resp.StatusCode, Message: errMessage(resp), Path: path}
	}

	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		// A malformed body from our own registry is a contract break, not a
		// transient failure — do not retry it.
		return fmt.Errorf("decode %s response: %w", path, err)
	}
	return nil
}

// errMessage pulls the {"error": …} field the registry always sends, falling
// back to the raw body so a proxy's HTML error page is still readable in a log.
func errMessage(resp *http.Response) string {
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if err != nil || len(b) == 0 {
		return resp.Status
	}
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(b, &e) == nil && e.Error != "" {
		return e.Error
	}
	return strings.TrimSpace(string(b))
}

// drain reads and closes the body so the connection can return to the pool.
func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
}

func newRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("t%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
