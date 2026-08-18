// Package fabric wraps the Hyperledger Fabric Gateway client SDK with a small,
// purpose-built surface for the OPEKEPE backends: connect as an org's backend
// identity over mutual TLS, submit/evaluate transactions (optionally with a
// transient map or an explicit set of endorsing organisations), and stream
// chaincode events with file-based checkpointing.
package fabric

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	gatewaypb "github.com/hyperledger/fabric-protos-go-apiv2/gateway"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	"opekepe/backends/internal/config"
)

// Conn is a live Gateway connection scoped to one organisation and one channel.
type Conn struct {
	org      config.OrgConfig
	grpcConn *grpc.ClientConn
	gateway  *client.Gateway
	network  *client.Network
}

// Connect opens a Gateway connection as the org's `backend@<org>` identity.
func Connect(org config.OrgConfig, networkDir string) (*Conn, error) {
	id, err := org.ResolveIdentity(networkDir)
	if err != nil {
		return nil, err
	}

	grpcConn, err := newGRPCConnection(org, id.TLSCertPath)
	if err != nil {
		return nil, fmt.Errorf("grpc connection: %w", err)
	}

	signer, err := newIdentity(org.MSPID, id.CertPath, id.KeyPath)
	if err != nil {
		grpcConn.Close()
		return nil, err
	}

	gw, err := client.Connect(
		signer.id,
		client.WithSign(signer.sign),
		client.WithClientConnection(grpcConn),
		client.WithEvaluateTimeout(15*time.Second),
		client.WithEndorseTimeout(30*time.Second),
		client.WithSubmitTimeout(15*time.Second),
		client.WithCommitStatusTimeout(2*time.Minute),
	)
	if err != nil {
		grpcConn.Close()
		return nil, fmt.Errorf("gateway connect: %w", err)
	}

	return &Conn{
		org:      org,
		grpcConn: grpcConn,
		gateway:  gw,
		network:  gw.GetNetwork(config.ChannelName),
	}, nil
}

// Close releases the gateway and the underlying gRPC connection.
func (c *Conn) Close() {
	if c.gateway != nil {
		c.gateway.Close()
	}
	if c.grpcConn != nil {
		c.grpcConn.Close()
	}
}

// MSPID returns the organisation MSP id this connection signs as.
func (c *Conn) MSPID() string { return c.org.MSPID }

// Ping reports whether this org's own peer is reachable.
//
// Needed because grpc.NewClient is LAZY: Connect returns successfully even when
// the peer does not exist yet, and the first Evaluate is what actually discovers
// that. That laziness is useful — it is why a connector can start before its peer
// and recover on its own — but it means "connected" is not a state anyone can
// read, and /ready has to answer the question honestly.
//
// It inspects the gRPC channel state and gives it one chance to leave IDLE
// rather than issuing a chaincode query: a probe must not depend on a contract
// being committed, or readiness and chain-readiness collapse into one thing.
func (c *Conn) Ping(ctx context.Context) error {
	if c.grpcConn == nil {
		return fmt.Errorf("no gRPC connection")
	}
	for {
		st := c.grpcConn.GetState()
		if st == connectivity.Ready || st == connectivity.Idle {
			// Idle is not a fault: a healthy connection parks there when nothing has
			// been sent recently. Nudge it and accept the result.
			c.grpcConn.Connect()
			if st == connectivity.Ready {
				return nil
			}
		}
		if st == connectivity.Shutdown {
			return fmt.Errorf("gRPC connection to %s is shut down", c.org.PeerEndpoint)
		}
		if !c.grpcConn.WaitForStateChange(ctx, st) {
			return fmt.Errorf("peer %s not reachable (%s)", c.org.PeerEndpoint, st)
		}
	}
}

func (c *Conn) contract(cc string) *client.Contract {
	return c.network.GetContract(cc)
}

// Evaluate runs a read-only query on a chaincode (no ordering, no commit).
func (c *Conn) Evaluate(cc, fn string, args ...string) ([]byte, error) {
	res, err := c.contract(cc).Evaluate(fn, client.WithArguments(args...))
	if err != nil {
		return nil, fmt.Errorf("evaluate %s:%s: %s", cc, fn, CleanError(err))
	}
	return res, nil
}

// Submit invokes a transaction and blocks until it is committed. Endorsement is
// gathered by the gateway according to the chaincode policy (single org for the
// OR(...) policies used here).
func (c *Conn) Submit(cc, fn string, args ...string) ([]byte, error) {
	return c.SubmitOpts(cc, fn, nil, nil, args...)
}

// SubmitTransient invokes a transaction passing a transient data map (used to
// feed private data such as tax details or IBANs into Private Data Collections).
func (c *Conn) SubmitTransient(cc, fn string, transient map[string][]byte, args ...string) ([]byte, error) {
	return c.SubmitOpts(cc, fn, transient, nil, args...)
}

// SubmitOpts is the full-control submit: optional transient map and an optional
// explicit set of endorsing organisations (required for AND(...) policies such
// as IssueEntitlements, and for state-based endorsement on escalated decisions).
// Two transient failures are retried up to 3 times with jittered backoff:
// MVCC_READ_CONFLICT commits, and cross-org endorsements refused by a peer whose
// world state is still behind (see staleEndorsement).
func (c *Conn) SubmitOpts(cc, fn string, transient map[string][]byte, endorsingOrgs []string, args ...string) ([]byte, error) {
	const maxRetries = 3
	var res []byte
	var err error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			// Jittered backoff: 400–700ms × attempt — prevents thundering-herd re-conflicts.
			// math/rand is fine here: timing jitter, not a security-sensitive value.
			delay := time.Duration(400+rand.Intn(300)) * time.Millisecond * time.Duration(attempt) // #nosec G404 -- non-cryptographic jitter, not security-sensitive
			time.Sleep(delay)
		}
		res, err = c.submitOnce(cc, fn, transient, endorsingOrgs, args...)
		if !isMVCC(err) && !Stale(err) {
			break
		}
	}
	return res, err
}

func (c *Conn) submitOnce(cc, fn string, transient map[string][]byte, endorsingOrgs []string, args ...string) ([]byte, error) {
	opts := []client.ProposalOption{client.WithArguments(args...)}
	if len(transient) > 0 {
		opts = append(opts, client.WithTransient(transient))
	}
	if len(endorsingOrgs) > 0 {
		opts = append(opts, client.WithEndorsingOrganizations(endorsingOrgs...))
	}
	res, err := c.contract(cc).Submit(fn, opts...)
	if err != nil {
		// The classification is attached to the error rather than re-derived from
		// its text later: only here is the typed gateway error still intact, and
		// only here do we know whether this submit demanded a remote endorser.
		return nil, &submitError{
			msg:   fmt.Sprintf("submit %s:%s: %s", cc, fn, CleanError(err)),
			stale: len(endorsingOrgs) > 0 && staleEndorsement(err, c.org.MSPID),
		}
	}
	return res, nil
}

// submitError carries the retry classification of a failed submit alongside the
// flattened gateway message. Error() returns exactly the text a plain fmt.Errorf
// wrap produced before, so every log line and every message-matching caller
// (svc.Benign) sees an unchanged string.
type submitError struct {
	msg   string
	stale bool
}

func (e *submitError) Error() string { return e.msg }
func (e *submitError) Stale() bool   { return e.stale }

// Stale reports whether err is a cross-org submit that a CO-ENDORSING peer
// refused because its world state was still behind the block that triggered the
// call. Callers need this to tell such a failure apart from a genuine rejection:
// the two are worded identically by the chaincode, but a stale endorsement means
// the step is still owed on the ledger and did NOT happen — never a benign no-op.
//
// The classification travels as a `Stale() bool` method rather than a concrete
// type, the way net.Error carries Timeout(), so it survives wrapping and can be
// recognised across package boundaries.
func Stale(err error) bool {
	var s interface{ Stale() bool }
	return errors.As(err, &s) && s.Stale()
}

// staleEndorsement reports whether an endorsement was refused ONLY by remote
// co-endorsers, while our own peer would have accepted the proposal.
//
// A dual-control transaction is simulated by peers of several organisations,
// each on its own machine across the mesh. The orchestrator acts the instant ITS
// OWN peer commits a block; a co-endorsing peer commits the same block a moment
// later. In that window the co-endorser simulates against the previous state and
// refuses on a precondition the ledger already satisfies — "request X must be
// ALLOCATED before issuance, got SUBMITTED". Waiting is the right answer: the
// state the endorser is missing is already ordered and on its way.
//
// Which peer refused is what separates that from a genuine rejection, and it is
// far more reliable than reading the message. The chaincode words BOTH cases the
// same way: a replayed issuance is refused with "must be ALLOCATED before
// issuance, got COMPLETED" — the flow has moved PAST this step, and no amount of
// waiting brings it back. In that case our own peer refuses too, so its MSP is
// among the failure details and we stop immediately.
//
// Ordering and commit failures are excluded as well: they are a different
// problem, and are not made better by another proposal.
func staleEndorsement(err error, localMSPID string) bool {
	var ee *client.EndorseError
	if !errors.As(err, &ee) {
		return false
	}
	st, ok := status.FromError(err)
	return ok && refusedOnlyByRemote(st, localMSPID)
}

// refusedOnlyByRemote reports whether every peer that refused the proposal
// belongs to another organisation. The gateway attaches one ErrorDetail per
// refusing endorser, each naming its MSP.
//
// Empty details mean no refusal we can attribute to a peer that might simply be
// behind — fail fast rather than retry blind.
func refusedOnlyByRemote(st *status.Status, localMSPID string) bool {
	remote := false
	for _, d := range st.Details() {
		ed, ok := d.(*gatewaypb.ErrorDetail)
		if !ok {
			continue
		}
		if ed.GetMspId() == localMSPID {
			return false
		}
		remote = true
	}
	return remote
}

// isMVCC reports whether err is a Fabric MVCC_READ_CONFLICT commit failure.
func isMVCC(err error) bool {
	return err != nil && strings.Contains(err.Error(), "MVCC_READ_CONFLICT")
}

// EventStream subscribes to a chaincode's events. When cp is non-nil it resumes
// from the persisted checkpoint; otherwise it starts at the requested block.
func (c *Conn) EventStream(ctx context.Context, cc string, cp *client.FileCheckpointer, startBlock uint64) (<-chan *client.ChaincodeEvent, error) {
	opts := []client.ChaincodeEventsOption{client.WithStartBlock(startBlock)}
	if cp != nil {
		opts = append(opts, client.WithCheckpoint(cp))
	}
	events, err := c.network.ChaincodeEvents(ctx, cc, opts...)
	if err != nil {
		return nil, fmt.Errorf("subscribe events %s: %s", cc, CleanError(err))
	}
	return events, nil
}

// ── internals ────────────────────────────────────────────────────────────────

func newGRPCConnection(org config.OrgConfig, tlsCertPath string) (*grpc.ClientConn, error) {
	// tlsCertPath is derived from the org's configured MSP dir, not user input.
	pem, err := os.ReadFile(tlsCertPath) // #nosec G304 -- path is the backend's own configured peer TLS cert, not request-controlled
	if err != nil {
		return nil, fmt.Errorf("read peer TLS cert: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("failed to add peer TLS cert to pool")
	}
	// The peer's TLS certificate is issued for its docker hostname (e.g.
	// "peer0.opekepe"); override the server name so verification succeeds while
	// dialling localhost:<port> from the host.
	creds := credentials.NewClientTLSFromCert(pool, org.PeerName)
	return grpc.NewClient(org.PeerEndpoint, grpc.WithTransportCredentials(creds))
}

type signingIdentity struct {
	id   *identity.X509Identity
	sign identity.Sign
}

func newIdentity(mspID, certPath, keyPath string) (signingIdentity, error) {
	certPEM, err := os.ReadFile(certPath) // #nosec G304 -- path is the backend's own configured signcert, not request-controlled
	if err != nil {
		return signingIdentity{}, fmt.Errorf("read signcert: %w", err)
	}
	cert, err := identity.CertificateFromPEM(certPEM)
	if err != nil {
		return signingIdentity{}, fmt.Errorf("parse signcert: %w", err)
	}
	x509id, err := identity.NewX509Identity(mspID, cert)
	if err != nil {
		return signingIdentity{}, fmt.Errorf("build X509 identity: %w", err)
	}

	keyPEM, err := os.ReadFile(keyPath) // #nosec G304 -- path is the backend's own configured private key, not request-controlled
	if err != nil {
		return signingIdentity{}, fmt.Errorf("read private key: %w", err)
	}
	privKey, err := identity.PrivateKeyFromPEM(keyPEM)
	if err != nil {
		return signingIdentity{}, fmt.Errorf("parse private key: %w", err)
	}
	sign, err := identity.NewPrivateKeySign(privKey)
	if err != nil {
		return signingIdentity{}, fmt.Errorf("build signer: %w", err)
	}
	return signingIdentity{id: x509id, sign: sign}, nil
}

// CleanError extracts the human-readable chaincode error message from the
// verbose gRPC/gateway error wrapping, falling back to the raw error string.
//
// For endorsement failures the gateway's top-level message is a generic
// "failed to endorse transaction, see attached details for more info"; the
// actual chaincode reason (e.g. "request X already allocated") is carried in the
// gRPC status details as gateway.ErrorDetail entries. We surface those so that
// callers (and Benign) can see the real cause instead of the generic wrapper.
func CleanError(err error) string {
	if err == nil {
		return ""
	}
	if st, ok := status.FromError(err); ok {
		msg := st.Message()
		for _, d := range st.Details() {
			if ed, ok := d.(*gatewaypb.ErrorDetail); ok && ed.GetMessage() != "" {
				msg += ": " + ed.GetMessage()
			}
		}
		if msg != "" {
			return msg
		}
	}
	return err.Error()
}

// NewCheckpointer opens (or creates) a file checkpointer at the given path.
func NewCheckpointer(path string) (*client.FileCheckpointer, error) {
	return client.NewFileCheckpointer(path)
}
