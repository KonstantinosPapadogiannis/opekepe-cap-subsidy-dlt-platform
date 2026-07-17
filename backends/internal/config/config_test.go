package config

import (
	"testing"
)

func TestOrg(t *testing.T) {
	// Known org, resolved case-insensitively.
	for _, key := range []string{"opekepe", "OPEKEPE", "Opekepe"} {
		c, err := Org(key)
		if err != nil {
			t.Fatalf("Org(%q) unexpected error: %v", key, err)
		}
		if c.MSPID != "OpekepeMSP" || c.OrgDir != "opekepeMSP" {
			t.Errorf("Org(%q) = %+v, want MSPID OpekepeMSP / OrgDir opekepeMSP", key, c)
		}
	}

	// AADE's org dir is deliberately the triple-a "aaadeMSP" — guard the mapping.
	if c, err := Org("aade"); err != nil || c.MSPID != "AAADEMSP" || c.OrgDir != "aaadeMSP" {
		t.Errorf("Org(aade) = %+v, err %v; want AAADEMSP / aaadeMSP", c, err)
	}

	// Unknown org is an error, not a zero-value success.
	if _, err := Org("atlantis"); err == nil {
		t.Error("Org(atlantis) err = nil, want unknown-organisation error")
	}
}

func TestOrgPeerEndpointOverride(t *testing.T) {
	// The <ORG>_PEER_ENDPOINT env var overrides the compiled-in endpoint (used to
	// point a backend at a remote peer under Model Y).
	t.Setenv("OPEKEPE_PEER_ENDPOINT", "peer0.opekepe.remote:7051")
	c, err := Org("opekepe")
	if err != nil {
		t.Fatalf("Org() error: %v", err)
	}
	if c.PeerEndpoint != "peer0.opekepe.remote:7051" {
		t.Errorf("PeerEndpoint = %q, want the env override", c.PeerEndpoint)
	}
}
