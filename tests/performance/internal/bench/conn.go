package bench

import (
	"context"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
)

// ChannelName είναι το κανάλι του consortium — μία τιμή, ίδια με το
// backends/internal/config.ChannelName.
const ChannelName = "subsidychannel"

// Τα τρία chaincodes, όπως είναι committed στο κανάλι.
const (
	EntitlementCC = "entitlement-chaincode"
	SubsidyCC     = "subsidy-chaincode"
	PolicyCC      = "policy-chaincode"
)

// Conn είναι μια ζωντανή σύνδεση Gateway ως η ταυτότητα backend@<org>.
type Conn struct {
	Org      Org
	grpcConn *grpc.ClientConn
	gateway  *client.Gateway
	network  *client.Network
}

// Connect ανοίγει σύνδεση Gateway ως backend@<org>.
//
// ΔΙΑΦΟΡΑ ΑΠΟ ΤΟ backends/internal/fabric — ΣΚΟΠΙΜΗ: εδώ τα timeouts του client
// είναι ΜΕΓΑΛΑ και ΡΗΤΑ. Ένα σφιχτό EndorseTimeout θα έκοβε τη μέτρηση ακριβώς
// στο σημείο όπου το δίκτυο αρχίζει να πονάει — δηλαδή θα έκρυβε ό,τι ψάχνουμε.
// Το εργαλείο μέτρησης πρέπει να ΚΑΤΑΓΡΑΦΕΙ την ουρά της κατανομής, όχι να την
// ακρωτηριάζει· ο περιορισμός χρόνου μπαίνει στο context του κάθε δείγματος.
func Connect(org Org, networkDir string) (*Conn, error) {
	id, err := resolveIdentity(org, networkDir)
	if err != nil {
		return nil, err
	}

	grpcConn, err := newGRPCConnection(org, id.TLSCertPath)
	if err != nil {
		return nil, fmt.Errorf("grpc connection: %w", err)
	}

	signer, err := newIdentity(org.MSPID, id.CertPath, id.KeyPath)
	if err != nil {
		_ = grpcConn.Close()
		return nil, err
	}

	gw, err := client.Connect(
		signer.id,
		client.WithSign(signer.sign),
		client.WithClientConnection(grpcConn),
		client.WithEvaluateTimeout(60*time.Second),
		client.WithEndorseTimeout(60*time.Second),
		client.WithSubmitTimeout(60*time.Second),
		client.WithCommitStatusTimeout(5*time.Minute),
	)
	if err != nil {
		_ = grpcConn.Close()
		return nil, fmt.Errorf("gateway connect: %w", err)
	}

	return &Conn{
		Org:      org,
		grpcConn: grpcConn,
		gateway:  gw,
		network:  gw.GetNetwork(ChannelName),
	}, nil
}

// Close απελευθερώνει gateway και gRPC.
func (c *Conn) Close() {
	if c.gateway != nil {
		c.gateway.Close()
	}
	if c.grpcConn != nil {
		_ = c.grpcConn.Close()
	}
}

// Network εκθέτει το κανάλι (χρειάζεται για BlockEvents στο Μ-4).
func (c *Conn) Network() *client.Network { return c.network }

// identityPaths κρατά τα τρία αρχεία που χρειάζεται μια ταυτότητα Fabric.
type identityPaths struct {
	CertPath    string
	KeyPath     string
	TLSCertPath string
}

// resolveIdentity εντοπίζει τα διαπιστευτήρια του backend@<org> κάτω από το
// networkDir. Ίδια διάταξη φακέλων με το deploy/lib/crypto.sh — αν αλλάξει εκεί,
// αυτό εδώ σπάει ΘΟΡΥΒΩΔΩΣ, που είναι το ζητούμενο.
func resolveIdentity(org Org, networkDir string) (identityPaths, error) {
	base := filepath.Join(networkDir, "organizations", org.OrgDir)
	userMSP := filepath.Join(base, "users", "backend@"+org.Key, "msp")

	certPath := filepath.Join(userMSP, "signcerts", "cert.pem")
	if _, err := os.Stat(certPath); err != nil {
		return identityPaths{}, fmt.Errorf("δεν βρέθηκε signcert για backend@%s: %w", org.Key, err)
	}
	keyPath, err := firstFile(filepath.Join(userMSP, "keystore"))
	if err != nil {
		return identityPaths{}, fmt.Errorf("δεν βρέθηκε ιδιωτικό κλειδί για backend@%s: %w", org.Key, err)
	}
	tlsCert := filepath.Join(base, "peers", org.PeerName, "tls", "ca.crt")
	if _, err := os.Stat(tlsCert); err != nil {
		return identityPaths{}, fmt.Errorf("δεν βρέθηκε TLS CA του %s: %w", org.PeerName, err)
	}
	return identityPaths{CertPath: certPath, KeyPath: keyPath, TLSCertPath: tlsCert}, nil
}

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
	return "", fmt.Errorf("κενός φάκελος %s", dir)
}

func newGRPCConnection(org Org, tlsCertPath string) (*grpc.ClientConn, error) {
	pem, err := os.ReadFile(tlsCertPath) // #nosec G304 -- μονοπάτι από το topology, όχι από είσοδο χρήστη
	if err != nil {
		return nil, fmt.Errorf("read peer TLS cert: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("το TLS cert του peer δεν προστέθηκε στο pool")
	}
	// Το πιστοποιητικό του peer εκδίδεται για το hostname του (peer0.<org>)· σε dev
	// συνδεόμαστε σε localhost:<port>, οπότε το server name δηλώνεται ρητά.
	creds := credentials.NewClientTLSFromCert(pool, org.PeerName)
	return grpc.NewClient(org.PeerEndpoint,
		grpc.WithTransportCredentials(creds),
		// Υπό υψηλό φορτίο το προεπιλεγμένο παράθυρο HTTP/2 (64 KiB) γίνεται ΤΟ ΙΔΙΟ
		// το σημείο συμφόρησης, και τότε μετράμε τον πελάτη μας αντί για το δίκτυο
		// (docs/19 §8, παγίδα 3). 16 MiB βγάζει τον πελάτη από τη μέση.
		grpc.WithInitialWindowSize(16*1024*1024),
		grpc.WithInitialConnWindowSize(16*1024*1024),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                30 * time.Second,
			Timeout:             10 * time.Second,
			PermitWithoutStream: true,
		}),
	)
}

type signingIdentity struct {
	id   *identity.X509Identity
	sign identity.Sign
}

func newIdentity(mspID, certPath, keyPath string) (signingIdentity, error) {
	certPEM, err := os.ReadFile(certPath) // #nosec G304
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
	keyPEM, err := os.ReadFile(keyPath) // #nosec G304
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

// Ping επιβεβαιώνει ότι ο peer απαντά ΠΡΑΓΜΑΤΙΚΑ, με μία φθηνή evaluate.
//
// Το grpc.NewClient είναι lazy: το Connect πετυχαίνει ακόμη κι όταν ο peer δεν
// υπάρχει. Μια μέτρηση που ξεκινά σε νεκρό δίκτυο και το ανακαλύπτει στο 400ό
// δείγμα είναι χαμένη μέτρηση — γι' αυτό η πύλη μπαίνει ΠΡΙΝ την προθέρμανση.
func (c *Conn) Ping(ctx context.Context) error {
	_, err := c.network.GetContract(PolicyCC).EvaluateWithContext(ctx, "GetActivePolicy")
	if err != nil {
		return fmt.Errorf("ο peer %s (%s) δεν απαντά: %s", c.Org.PeerName, c.Org.PeerEndpoint, CleanError(err))
	}
	return nil
}
