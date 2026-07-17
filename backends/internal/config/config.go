// Package config resolves the Fabric connection parameters (peer endpoint, MSP
// identity, TLS material) for each consortium organisation, plus channel-wide
// constants shared by every backend service.
//
// Every organisation runs its own backend that enrols as the dedicated
// `backend@<org>` client identity in its own CA (Decision #8 in memory.md), so
// that, e.g., the AADE service can only sign transactions as AAADEMSP.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Channel-wide constants (see network/.env and configtx.yaml).
const (
	ChannelName        = "subsidychannel"
	EntitlementCC      = "entitlement-chaincode"
	SubsidyCC          = "subsidy-chaincode"
	PolicyCC           = "policy-chaincode"
	DefaultKAPPeriod   = "2023-2027"
	DefaultEAEYear     = 2026
	PaymentCurrencyEUR = "EUR"
)

// OrgConfig holds everything required to open a Fabric Gateway connection as a
// particular organisation's backend identity.
type OrgConfig struct {
	Key          string // short key: "opekepe", "aade", ...
	MSPID        string // e.g. "OpekepeMSP"
	OrgDir       string // organisations sub-dir, e.g. "opekepeMSP" (note: AADE → "aaadeMSP")
	PeerName     string // TLS server name / gossip endpoint, e.g. "peer0.opekepe"
	PeerEndpoint string // host:port reachable from the backend, e.g. "localhost:7051"
}

// orgRegistry is the canonical mapping of the six consortium members. Ports come
// from network/.env. All six run a backend: the five endorsers plus EU Observer,
// which is committer-only and runs a READ-ONLY (audit) backend — no event writer.
var orgRegistry = map[string]OrgConfig{
	"opekepe":    {Key: "opekepe", MSPID: "OpekepeMSP", OrgDir: "opekepeMSP", PeerName: "peer0.opekepe", PeerEndpoint: "localhost:7051"},
	"aade":       {Key: "aade", MSPID: "AAADEMSP", OrgDir: "aaadeMSP", PeerName: "peer0.aade", PeerEndpoint: "localhost:8051"},
	"regional":   {Key: "regional", MSPID: "RegionalMSP", OrgDir: "regionalMSP", PeerName: "peer0.regional", PeerEndpoint: "localhost:9051"},
	"ministry":   {Key: "ministry", MSPID: "MinistryMSP", OrgDir: "ministryMSP", PeerName: "peer0.ministry", PeerEndpoint: "localhost:10051"},
	"bank":       {Key: "bank", MSPID: "BankMSP", OrgDir: "bankMSP", PeerName: "peer0.bank", PeerEndpoint: "localhost:11051"},
	"euobserver": {Key: "euobserver", MSPID: "EUObserverMSP", OrgDir: "euobserverMSP", PeerName: "peer0.euobserver", PeerEndpoint: "localhost:12051"},
}

// Org returns the configuration for the given organisation key, applying any
// environment overrides (e.g. OPEKEPE_PEER_ENDPOINT for the opekepe org).
func Org(key string) (OrgConfig, error) {
	c, ok := orgRegistry[strings.ToLower(key)]
	if !ok {
		return OrgConfig{}, fmt.Errorf("unknown organisation %q", key)
	}
	envPrefix := strings.ToUpper(key)
	if v := os.Getenv(envPrefix + "_PEER_ENDPOINT"); v != "" {
		c.PeerEndpoint = v
	}
	return c, nil
}

// NetworkDir resolves the absolute path to the network dir (which contains
// organizations/, mock-data/, etc.) for a specific organisation. Under the
// multi-host (Model Y) deployment each VM holds ONLY its own org's MSP material,
// so a valid network dir is one that contains organizations/<orgDir> — the
// caller's OWN MSP — rather than a hard-coded one. Resolution order:
//  1. $OPEKEPE_NETWORK_DIR
//  2. walk up from the current working directory looking for
//     deploy/organizations/<orgDir> (the unified deploy tree).
func NetworkDir(orgDir string) (string, error) {
	if v := os.Getenv("OPEKEPE_NETWORK_DIR"); v != "" {
		if isNetworkDir(v, orgDir) {
			return v, nil
		}
		return "", fmt.Errorf("OPEKEPE_NETWORK_DIR=%q does not look like a network dir (missing organizations/%s)", v, orgDir)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := cwd
	for i := 0; i < 8; i++ {
		candidate := filepath.Join(dir, "deploy")
		if isNetworkDir(candidate, orgDir) {
			return candidate, nil
		}
		// also allow being launched from inside the deploy dir itself
		if isNetworkDir(dir, orgDir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("could not locate a network dir containing organizations/%s; set OPEKEPE_NETWORK_DIR (cwd=%s)", orgDir, cwd)
}

// isNetworkDir reports whether dir holds THIS org's MSP material, i.e. the path
// organizations/<orgDir> exists and is a directory. The org-specific check lets a
// member VM (which carries only its own MSP under Model Y) validate correctly,
// while still asserting the mounted crypto belongs to this backend's org.
func isNetworkDir(dir, orgDir string) bool {
	// orgDir always originates from the hardcoded Orgs map literal above (one of
	// six known org keys), never from request/user input — gosec's taint analysis
	// can't see that boundary from this call site.
	info, err := os.Stat(filepath.Join(dir, "organizations", orgDir)) // #nosec G703 -- orgDir is a compile-time constant from the Orgs map, not user input
	return err == nil && info.IsDir()
}

// Identity bundles the on-disk paths to a backend's X.509 credential and the
// peer TLS root needed to dial the gateway over mutual TLS.
type Identity struct {
	MSPID       string
	CertPath    string // signcerts/cert.pem
	KeyPath     string // keystore/<hash>_sk (resolved by globbing)
	TLSCertPath string // peer tls/ca.crt
}

// ResolveIdentity returns the credential file locations for an org's
// `backend@<org>` user under the given network directory.
func (c OrgConfig) ResolveIdentity(networkDir string) (Identity, error) {
	base := filepath.Join(networkDir, "organizations", c.OrgDir)
	userMSP := filepath.Join(base, "users", "backend@"+c.Key, "msp")

	certPath := filepath.Join(userMSP, "signcerts", "cert.pem")
	if _, err := os.Stat(certPath); err != nil {
		return Identity{}, fmt.Errorf("signcert not found for backend@%s: %w", c.Key, err)
	}

	keyPath, err := firstFile(filepath.Join(userMSP, "keystore"))
	if err != nil {
		return Identity{}, fmt.Errorf("private key not found for backend@%s: %w", c.Key, err)
	}

	tlsCert := filepath.Join(base, "peers", c.PeerName, "tls", "ca.crt")
	if _, err := os.Stat(tlsCert); err != nil {
		return Identity{}, fmt.Errorf("peer TLS cert not found for %s: %w", c.PeerName, err)
	}

	return Identity{
		MSPID:       c.MSPID,
		CertPath:    certPath,
		KeyPath:     keyPath,
		TLSCertPath: tlsCert,
	}, nil
}

// firstFile returns the path of the first regular file inside dir. Fabric CA
// writes the private key under a hashed `<...>_sk` filename, so callers cannot
// know it ahead of time.
func firstFile(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if !e.IsDir() {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", fmt.Errorf("no files in %s", dir)
}
