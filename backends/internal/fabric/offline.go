// offline.go — FarmerGateway: server-side offline-signing gateway for FarmersMSP
// citizen identities (self-custody, Decision Γ2 / A3.2).
//
// The αγρότης never runs a peer, and a browser cannot be a native fabric-gateway
// gRPC client. So the OPEKEPE backend holds ONE gRPC/TLS connection to its OWN
// gateway peer (peer0.opekepe) and, PER REQUEST, opens a lightweight gateway bound
// to the FARMER'S X.509 identity (FarmersMSP) with NO signer. It builds the
// unsigned proposal, hands the exact bytes-to-sign back to the wallet, and — once
// the wallet returns the signature produced by the farmer's own key — reconstructs
// the signed proposal/transaction and drives endorse/submit. The creator signature
// in the committed block is therefore the farmer's; OPEKEPE only provides transport.
//
// What the wallet must sign (verified against the SDK internals, fabric-gateway
// v1.5.0, default hash = SHA-256):
//   - proposal:    signature over  SHA-256( ProposedTransaction.Proposal.ProposalBytes )
//   - transaction: signature over  SHA-256( PreparedTransaction.Envelope.Payload )
//
// We return those RAW inner messages (not the pre-computed digest) so the wallet
// can (a) DECODE them to verify what it is signing and (b) hash+sign them with Web
// Crypto (which hashes internally) — avoiding any double-hash. The signature must
// be low-S normalised DER, exactly as Fabric's own signer produces.
package fabric

import (
	"fmt"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	gatewaypb "github.com/hyperledger/fabric-protos-go-apiv2/gateway"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	"opekepe/backends/internal/config"
)

// FarmerMSPID is the citizen MSP under which αγρότες hold self-custody identities.
const FarmerMSPID = "FarmersMSP"

// FarmerGateway owns the long-lived transport to the OPEKEPE gateway peer and
// mints a short-lived, farmer-scoped gateway per operation.
type FarmerGateway struct {
	grpcConn *grpc.ClientConn
}

// NewFarmerGateway dials peer0.opekepe (the transport identity is OPEKEPE's peer
// TLS; the SIGNING identity is supplied per request). networkDir is the resolved
// org network dir (holds organizations/…).
func NewFarmerGateway(org config.OrgConfig, networkDir string) (*FarmerGateway, error) {
	id, err := org.ResolveIdentity(networkDir)
	if err != nil {
		return nil, fmt.Errorf("resolve gateway peer identity: %w", err)
	}
	grpcConn, err := newGRPCConnection(org, id.TLSCertPath)
	if err != nil {
		return nil, fmt.Errorf("farmer-gateway grpc: %w", err)
	}
	return &FarmerGateway{grpcConn: grpcConn}, nil
}

// Close releases the shared transport.
func (fg *FarmerGateway) Close() {
	if fg.grpcConn != nil {
		fg.grpcConn.Close()
	}
}

// connect opens a farmer-scoped gateway (no signer — offline signing only) over
// the shared connection. Callers MUST Close the returned gateway; the underlying
// grpc connection is owned by FarmerGateway and stays open.
func (fg *FarmerGateway) connect(farmerCertPEM string) (*client.Gateway, error) {
	cert, err := identity.CertificateFromPEM([]byte(farmerCertPEM))
	if err != nil {
		return nil, fmt.Errorf("parse farmer certificate: %w", err)
	}
	x509id, err := identity.NewX509Identity(FarmerMSPID, cert)
	if err != nil {
		return nil, fmt.Errorf("build farmer X509 identity: %w", err)
	}
	gw, err := client.Connect(
		x509id,
		client.WithClientConnection(fg.grpcConn),
		client.WithEvaluateTimeout(15*time.Second),
		client.WithEndorseTimeout(30*time.Second),
		client.WithSubmitTimeout(15*time.Second),
		client.WithCommitStatusTimeout(2*time.Minute),
	)
	if err != nil {
		return nil, fmt.Errorf("farmer gateway connect: %w", err)
	}
	return gw, nil
}

// PrepareProposal builds an UNSIGNED proposal for cc:fn(args…) as the farmer.
// Returns:
//   - proposalBytes: opaque serialized proposal, echoed back to Endorse.
//   - signBytes:     the RAW inner ProposalBytes the wallet must SHA-256+sign.
//   - txID:          the deterministic Fabric transaction id.
func (fg *FarmerGateway) PrepareProposal(farmerCertPEM, cc, fn string, args ...string) (proposalBytes, signBytes []byte, txID string, err error) {
	gw, err := fg.connect(farmerCertPEM)
	if err != nil {
		return nil, nil, "", err
	}
	defer gw.Close()

	proposal, err := gw.GetNetwork(config.ChannelName).GetContract(cc).
		NewProposal(fn, client.WithArguments(args...))
	if err != nil {
		return nil, nil, "", fmt.Errorf("new proposal %s:%s: %s", cc, fn, CleanError(err))
	}
	proposalBytes, err = proposal.Bytes()
	if err != nil {
		return nil, nil, "", err
	}
	signBytes, err = innerProposalBytes(proposalBytes)
	if err != nil {
		return nil, nil, "", err
	}
	return proposalBytes, signBytes, proposal.TransactionID(), nil
}

// EndorseSigned applies the farmer's proposal signature, gathers endorsements from
// peer0.opekepe (per the chaincode policy), and returns the endorsed transaction.
// Returns:
//   - txBytes:   opaque serialized transaction, echoed back to SubmitSigned.
//   - signBytes: the RAW Envelope.Payload the wallet must SHA-256+sign next.
func (fg *FarmerGateway) EndorseSigned(farmerCertPEM string, proposalBytes, signatureDER []byte) (txBytes, signBytes []byte, txID string, err error) {
	gw, err := fg.connect(farmerCertPEM)
	if err != nil {
		return nil, nil, "", err
	}
	defer gw.Close()

	signedProposal, err := gw.NewSignedProposal(proposalBytes, signatureDER)
	if err != nil {
		return nil, nil, "", fmt.Errorf("rebuild signed proposal: %w", err)
	}
	tx, err := signedProposal.Endorse()
	if err != nil {
		return nil, nil, "", fmt.Errorf("endorse: %s", CleanError(err))
	}
	txBytes, err = tx.Bytes()
	if err != nil {
		return nil, nil, "", err
	}
	signBytes, err = innerEnvelopePayload(txBytes)
	if err != nil {
		return nil, nil, "", err
	}
	return txBytes, signBytes, tx.TransactionID(), nil
}

// SubmitSigned applies the farmer's transaction (envelope) signature and submits
// the transaction to the orderer. Commit-status is intentionally NOT awaited here
// (that would need a third farmer signature); callers confirm the commit with a
// plain ledger read using OPEKEPE's own identity.
func (fg *FarmerGateway) SubmitSigned(farmerCertPEM string, txBytes, signatureDER []byte) (txID string, err error) {
	gw, err := fg.connect(farmerCertPEM)
	if err != nil {
		return "", err
	}
	defer gw.Close()

	signedTx, err := gw.NewSignedTransaction(txBytes, signatureDER)
	if err != nil {
		return "", fmt.Errorf("rebuild signed transaction: %w", err)
	}
	commit, err := signedTx.Submit()
	if err != nil {
		return "", fmt.Errorf("submit: %s", CleanError(err))
	}
	return commit.TransactionID(), nil
}

// innerProposalBytes extracts ProposedTransaction.Proposal.ProposalBytes — the
// exact message whose SHA-256 digest the farmer signs for the proposal.
func innerProposalBytes(proposalBytes []byte) ([]byte, error) {
	var pt gatewaypb.ProposedTransaction
	if err := proto.Unmarshal(proposalBytes, &pt); err != nil {
		return nil, fmt.Errorf("unmarshal ProposedTransaction: %w", err)
	}
	b := pt.GetProposal().GetProposalBytes()
	if len(b) == 0 {
		return nil, fmt.Errorf("proposal carries no ProposalBytes")
	}
	return b, nil
}

// innerEnvelopePayload extracts PreparedTransaction.Envelope.Payload — the exact
// message whose SHA-256 digest the farmer signs for the transaction envelope.
func innerEnvelopePayload(txBytes []byte) ([]byte, error) {
	var pt gatewaypb.PreparedTransaction
	if err := proto.Unmarshal(txBytes, &pt); err != nil {
		return nil, fmt.Errorf("unmarshal PreparedTransaction: %w", err)
	}
	b := pt.GetEnvelope().GetPayload()
	if len(b) == 0 {
		return nil, fmt.Errorf("transaction envelope carries no Payload")
	}
	return b, nil
}
