package ipfs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeKubo stands in for a Kubo daemon's RPC API, recording the arg of every call
// so a test can assert what was actually put ON THE WIRE. Deliberately a real HTTP
// server rather than a mocked Client: the bug this file exists for lived entirely
// in the string handed to swarm/connect, which no in-process fake would have seen.
type fakeKubo struct {
	srv      *httptest.Server
	peerID   string
	connects []string // multiaddrs passed to /api/v0/swarm/connect
	pins     []string // CIDs passed to /api/v0/pin/add
}

func newFakeKubo(t *testing.T, peerID string) *fakeKubo {
	t.Helper()
	k := &fakeKubo{peerID: peerID}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v0/id", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ID":"` + k.peerID + `","Addresses":["/ip4/127.0.0.1/tcp/4001"]}`))
	})
	mux.HandleFunc("/api/v0/swarm/connect", func(w http.ResponseWriter, r *http.Request) {
		k.connects = append(k.connects, r.URL.Query().Get("arg"))
		_, _ = w.Write([]byte(`{"Strings":["connect success"]}`))
	})
	mux.HandleFunc("/api/v0/pin/add", func(w http.ResponseWriter, r *http.Request) {
		k.pins = append(k.pins, r.URL.Query().Get("arg"))
		_, _ = w.Write([]byte(`{"Pins":["` + r.URL.Query().Get("arg") + `"]}`))
	})
	k.srv = httptest.NewServer(mux)
	t.Cleanup(k.srv.Close)
	return k
}

// Replicate is what makes a diploma survive the loss of the OPEKEPE node, and its
// two halves must BOTH land: the source has to dial the replica (no discovery
// exists between two swarm-key'd nodes), and the replica has to be told to pin.
func TestReplicateDialsThenPins(t *testing.T) {
	src := newFakeKubo(t, "12D3KooWSource")
	rep := newFakeKubo(t, "12D3KooWReplica")

	source := New(src.srv.URL)
	replica := New(rep.srv.URL)
	const cid = "bafkreigukajnlyybgpzoy4jgxgt7jm6f3qyxoqibdphugxj3vkl44h6an4"

	if err := source.Replicate(context.Background(), replica, cid); err != nil {
		t.Fatalf("Replicate: %v", err)
	}

	if len(src.connects) != 1 {
		t.Fatalf("source dialled %d times, want exactly 1: %v", len(src.connects), src.connects)
	}
	// httptest listens on 127.0.0.1, so the replica's host is an ADDRESS — the prod
	// shape. /dns4 here would send the daemon to a resolver for a name that does not
	// exist, which is precisely how the replica stayed empty in production while both
	// nodes ran and neither logged an error worth reading.
	got := src.connects[0]
	if !strings.HasPrefix(got, "/ip4/127.0.0.1/tcp/4001/p2p/12D3KooWReplica") {
		t.Errorf("dialled %q, want /ip4/…/tcp/4001/p2p/<replica peer id>", got)
	}
	// The API port is NOT the swarm port: the replica answers RPC on an ephemeral
	// httptest port here, and libp2p must still be dialled on 4001.
	if strings.Contains(got, strings.TrimPrefix(rep.srv.URL, "http://127.0.0.1:")) {
		t.Errorf("dialled the RPC port instead of the swarm port: %q", got)
	}
	if len(rep.pins) != 1 || rep.pins[0] != cid {
		t.Errorf("replica pinned %v, want [%s]", rep.pins, cid)
	}
	if len(src.pins) != 0 {
		t.Errorf("source re-pinned %v — it already holds the CID", src.pins)
	}
}

// Both address shapes are real: a container alias in dev, a mesh address in prod.
func TestMultiaddrNet(t *testing.T) {
	for host, want := range map[string]string{
		"ipfs.ministry": "dns4", // dev: docker network alias
		"10.10.0.40":    "ip4",  // prod: this machine's address on the mesh
		"127.0.0.1":     "ip4",
		"fd00::40":      "ip6",
		"":              "dns4", // never reached (Replicate rejects it), still must not panic
	} {
		if got := multiaddrNet(host); got != want {
			t.Errorf("multiaddrNet(%q) = %q, want %q", host, got, want)
		}
	}
}

// A replica that is not configured is a supported deployment (one custodian), not
// an error to discover halfway through an upload.
func TestReplicateRefusesDisabledReplica(t *testing.T) {
	src := newFakeKubo(t, "12D3KooWSource")
	if err := New(src.srv.URL).Replicate(context.Background(), New(""), "bafkrei..."); err == nil {
		t.Fatal("Replicate to a disabled replica returned nil error")
	}
	if len(src.connects) != 0 {
		t.Errorf("dialled %v before checking the replica was configured", src.connects)
	}
}
