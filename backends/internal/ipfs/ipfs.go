// Package ipfs is a thin adapter over a private Kubo node's HTTP RPC API
// (/api/v0/*), used to store and retrieve young-farmer diploma PDFs off-chain.
//
// It is deliberately transport-agnostic: it talks to whatever IPFS_API_URL points
// at (a sibling docker container in dev; a node across the mesh in prod), so no app
// code changes between environments. A Client built from an empty URL is DISABLED —
// callers check Enabled() and treat IPFS as absent (the diploma-gate feature flag is
// off), so a host without the Kubo nodes still runs every existing flow untouched.
package ipfs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client targets one Kubo node's RPC API. The Kubo API is POST-only.
type Client struct {
	base string
	hc   *http.Client
}

// New returns a Client for the node at apiURL (e.g. "http://ipfs.opekepe:5001").
// An empty apiURL yields a disabled client (Enabled() == false).
func New(apiURL string) *Client {
	return &Client{
		base: strings.TrimRight(apiURL, "/"),
		hc:   &http.Client{Timeout: 30 * time.Second},
	}
}

// Enabled reports whether an API URL is configured. Nil-safe.
func (c *Client) Enabled() bool { return c != nil && c.base != "" }

// Add pins the reader's bytes on this node and returns the resulting CIDv1.
func (c *Client) Add(ctx context.Context, r io.Reader, filename string) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("ipfs add: form: %w", err)
	}
	if _, err := io.Copy(fw, r); err != nil {
		return "", fmt.Errorf("ipfs add: copy: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("ipfs add: close: %w", err)
	}
	q := url.Values{"cid-version": {"1"}, "pin": {"true"}}
	resp, err := c.post(ctx, "/api/v0/add", q, &buf, mw.FormDataContentType())
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", apiErr("add", resp)
	}
	var out struct {
		Hash string `json:"Hash"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("ipfs add: decode: %w", err)
	}
	if out.Hash == "" {
		return "", fmt.Errorf("ipfs add: empty CID in response")
	}
	return out.Hash, nil
}

// Cat streams the content of cid. The caller MUST close the returned reader.
func (c *Client) Cat(ctx context.Context, cid string) (io.ReadCloser, error) {
	resp, err := c.post(ctx, "/api/v0/cat", url.Values{"arg": {cid}}, nil, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, apiErr("cat", resp)
	}
	return resp.Body, nil
}

// Pin pins cid on this node (fetching it from a connected peer if absent).
func (c *Client) Pin(ctx context.Context, cid string) error {
	resp, err := c.post(ctx, "/api/v0/pin/add", url.Values{"arg": {cid}}, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return apiErr("pin", resp)
	}
	return nil
}

// ID returns this node's PeerID and its advertised swarm multiaddrs.
func (c *Client) ID(ctx context.Context) (id string, addrs []string, err error) {
	resp, err := c.post(ctx, "/api/v0/id", nil, nil, "")
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, apiErr("id", resp)
	}
	var out struct {
		ID        string   `json:"ID"`
		Addresses []string `json:"Addresses"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", nil, fmt.Errorf("ipfs id: decode: %w", err)
	}
	return out.ID, out.Addresses, nil
}

// SwarmConnect dials the given peer multiaddr (…/p2p/<peerid>).
func (c *Client) SwarmConnect(ctx context.Context, multiaddr string) error {
	resp, err := c.post(ctx, "/api/v0/swarm/connect", url.Values{"arg": {multiaddr}}, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return apiErr("swarm connect", resp)
	}
	return nil
}

// Replicate makes a durable SECOND copy of cid on replica: it dials the replica from
// THIS node (over the private swarm) then pins cid there, so the file survives the
// loss of either node. The replica is dialled at its STABLE swarm address — derived
// from its API host + the standard swarm port 4001 — rather than its auto-detected
// addresses (which the API may report as empty or loopback-only early after boot).
func (c *Client) Replicate(ctx context.Context, replica *Client, cid string) error {
	if !c.Enabled() || !replica.Enabled() {
		return fmt.Errorf("replicate: source or replica not configured")
	}
	rid, _, err := replica.ID(ctx)
	if err != nil {
		return fmt.Errorf("replicate: replica id: %w", err)
	}
	host := replica.host()
	if host == "" {
		return fmt.Errorf("replicate: cannot derive replica swarm host from %q", replica.base)
	}
	addr := fmt.Sprintf("/%s/%s/tcp/%d/p2p/%s", multiaddrNet(host), host, swarmPort, rid)
	if err := c.SwarmConnect(ctx, addr); err != nil {
		return fmt.Errorf("replicate: dial replica %s: %w", addr, err)
	}
	if err := replica.Pin(ctx, cid); err != nil {
		return fmt.Errorf("replicate: pin on replica: %w", err)
	}
	return nil
}

// swarmPort is the libp2p port every Kubo node in this deployment listens on
// (role-standard, like every other port here — see deploy/versions.env).
const swarmPort = 4001

// multiaddrNet picks the multiaddr protocol that MATCHES the host, which is not a
// formality: a multiaddr component declares how the bytes after it are read, so
// /dns4/10.10.0.40 sends the daemon to the resolver for a name that does not
// exist and the dial fails before a packet leaves the machine. Both forms occur
// here by design — in dev the replica is a container alias (ipfs.ministry), in
// prod it is that machine's address on the mesh (10.10.0.40).
func multiaddrNet(host string) string {
	ip := net.ParseIP(host)
	switch {
	case ip == nil:
		return "dns4"
	case ip.To4() != nil:
		return "ip4"
	default:
		return "ip6"
	}
}

// host extracts the hostname from the API base URL
// (e.g. "http://ipfs.ministry:5001" → "ipfs.ministry").
func (c *Client) host() string {
	u, err := url.Parse(c.base)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func (c *Client) post(ctx context.Context, path string, q url.Values, body io.Reader, contentType string) (*http.Response, error) {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, body)
	if err != nil {
		return nil, fmt.Errorf("ipfs %s: build request: %w", path, err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ipfs %s: %w", path, err)
	}
	return resp, nil
}

func apiErr(op string, resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("ipfs %s: status %d: %s", op, resp.StatusCode, strings.TrimSpace(string(b)))
}
