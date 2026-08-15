package bench

import (
	"context"
	"errors"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	gatewaypb "github.com/hyperledger/fabric-protos-go-apiv2/gateway"
	"google.golang.org/grpc/status"
)

// ── ΤΙ ΑΚΡΙΒΩΣ ΜΕΤΡΑ ΤΟ ΚΑΘΕ ΣΚΕΛΟΣ ─────────────────────────────────────────
//
// Το Fabric Gateway σπάει μια συναλλαγή σε τρεις κλήσεις, και ΜΟΝΟ αυτές οι τρεις
// είναι παρατηρήσιμες από τον πελάτη. Η αντιστοίχισή τους στο μοντέλο
// execute–order–validate ΔΕΝ είναι ένα-προς-ένα, και το να γραφτεί σαν να είναι
// θα ήταν λάθος που ένας εξεταστής εντοπίζει αμέσως:
//
//   endorse  Proposal.Endorse()   ← ΚΑΘΑΡΟ execute: ο gateway peer συλλέγει
//                                   προσυπογραφές από όσους οργανισμούς απαιτεί η
//                                   πολιτική. Εδώ μέσα τρέχει ΟΛΟΣ ο κώδικας του
//                                   chaincode. Είναι το σκέλος «κόστος εκτέλεσης».
//
//   submit   Transaction.Submit() ← ΔΕΝ είναι το ordering. Είναι η μετάδοση του
//                                   envelope στον orderer και το ACK του. Κλείνει
//                                   ΠΡΙΝ κοπεί το μπλοκ. Τυπικά μονοψήφια ms.
//
//   commit   Commit.Status()      ← ΕΔΩ ζει ό,τι μας ενδιαφέρει: αναμονή για κόψιμο
//                                   μπλοκ (BatchTimeout/MaxMessageCount), οι γύροι
//                                   της συναίνεσης (SmartBFT ή Raft), η επικύρωση
//                                   (VSCC+MVCC) και η δέσμευση, μέχρι να φτάσει
//                                   πίσω το γεγονός. Είναι το σκέλος στο οποίο
//                                   φαίνεται η διαφορά BFT ↔ Raft του ΕΕ-2.
//
// Γι' αυτό οι ετικέτες στα αποτελέσματα είναι «endorse / broadcast / order+commit»
// και όχι «endorse / order / validate»: ονομάζουμε ό,τι πραγματικά μετρήσαμε.

// Sample είναι μία μεμονωμένη μέτρηση συναλλαγής.
type Sample struct {
	TxType    string    `json:"txType"`
	TxID      string    `json:"txId"`
	StartedAt time.Time `json:"startedAt"`
	Worker    int       `json:"worker"`

	EndorseMS   float64 `json:"endorseMs"`   // execute — τρέχει ο κώδικας του chaincode
	BroadcastMS float64 `json:"broadcastMs"` // μετάδοση στον orderer + ACK
	CommitMS    float64 `json:"commitMs"`    // συναίνεση + επικύρωση + δέσμευση
	TotalMS     float64 `json:"totalMs"`

	BlockNumber uint64 `json:"blockNumber"`
	Status      string `json:"status"` // VALID | MVCC_READ_CONFLICT | ENDORSEMENT_POLICY_FAILURE | …
	OK          bool   `json:"ok"`
	Phase       string `json:"phase"` // σε ποιο σκέλος απέτυχε: endorse|broadcast|commit|-
	Err         string `json:"err,omitempty"`
}

// TimedSubmit εκτελεί μία εγγραφή χρονομετρώντας κάθε σκέλος χωριστά.
//
// ΔΕΝ κάνει retry σε MVCC_READ_CONFLICT — σε αντίθεση με το backends/internal/fabric,
// που σωστά επαναλαμβάνει γιατί η δουλειά του είναι να ολοκληρώσει τη συναλλαγή.
// Εδώ η δουλειά είναι να ΜΕΤΡΗΣΕΙ, και μια σύγκρουση MVCC υπό φορτίο δεν είναι
// σφάλμα να κρυφτεί: είναι ορθή συμπεριφορά του Fabric που πρέπει να μετρηθεί
// χωριστά και να εξηγηθεί (docs/19 §8, παγίδα 4).
func (c *Conn) TimedSubmit(ctx context.Context, worker int, txType, cc, fn string, transient map[string][]byte, endorsingOrgs []string, args ...string) Sample {
	s := Sample{TxType: txType, StartedAt: time.Now(), Worker: worker, Phase: "-"}

	opts := []client.ProposalOption{client.WithArguments(args...)}
	if len(transient) > 0 {
		opts = append(opts, client.WithTransient(transient))
	}
	if len(endorsingOrgs) > 0 {
		opts = append(opts, client.WithEndorsingOrganizations(endorsingOrgs...))
	}

	proposal, err := c.network.GetContract(cc).NewProposal(fn, opts...)
	if err != nil {
		s.Phase, s.Err, s.Status = "propose", CleanError(err), "CLIENT_ERROR"
		return s
	}
	s.TxID = proposal.TransactionID()

	t0 := time.Now()
	txn, err := proposal.EndorseWithContext(ctx)
	t1 := time.Now()
	s.EndorseMS = ms(t1.Sub(t0))
	if err != nil {
		s.Phase, s.Err, s.Status, s.TotalMS = "endorse", CleanError(err), "ENDORSE_FAILED", s.EndorseMS
		return s
	}

	commit, err := txn.SubmitWithContext(ctx)
	t2 := time.Now()
	s.BroadcastMS = ms(t2.Sub(t1))
	if err != nil {
		s.Phase, s.Err, s.Status, s.TotalMS = "broadcast", CleanError(err), "BROADCAST_FAILED", ms(t2.Sub(t0))
		return s
	}

	st, err := commit.StatusWithContext(ctx)
	t3 := time.Now()
	s.CommitMS = ms(t3.Sub(t2))
	s.TotalMS = ms(t3.Sub(t0))
	if err != nil {
		s.Phase, s.Err, s.Status = "commit", CleanError(err), "COMMIT_STATUS_UNAVAILABLE"
		return s
	}
	s.BlockNumber = st.BlockNumber
	s.Status = st.Code.String()
	s.OK = st.Successful
	if !st.Successful {
		s.Phase = "validate"
	}
	return s
}

// TimedEvaluate εκτελεί μία ανάγνωση (δεν περνά από διάταξη — το κάτω όριο της
// καθυστέρησης, docs/19 Μ-1). Όλος ο χρόνος καταγράφεται στο σκέλος endorse,
// γιατί εκεί ακριβώς ζει: μία κλήση στον peer, εκτέλεση chaincode, απάντηση.
func (c *Conn) TimedEvaluate(ctx context.Context, worker int, txType, cc, fn string, args ...string) Sample {
	s := Sample{TxType: txType, StartedAt: time.Now(), Worker: worker, Phase: "-"}
	t0 := time.Now()
	_, err := c.network.GetContract(cc).EvaluateWithContext(ctx, fn, client.WithArguments(args...))
	d := ms(time.Since(t0))
	s.EndorseMS, s.TotalMS = d, d
	if err != nil {
		s.Phase, s.Err, s.Status = "evaluate", CleanError(err), "EVALUATE_FAILED"
		return s
	}
	s.Status, s.OK = "VALID", true
	return s
}

func ms(d time.Duration) float64 { return float64(d.Nanoseconds()) / 1e6 }

// CleanError βγάζει το πραγματικό μήνυμα του chaincode μέσα από το φλοιό
// gRPC/gateway. Χωρίς αυτό κάθε αποτυχία προσυπογραφής καταγράφεται ως το γενικό
// «failed to endorse transaction» και η μέτρηση δεν λέει ΓΙΑΤΙ απέτυχε.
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
	if errors.Is(err, context.DeadlineExceeded) {
		return "context deadline exceeded"
	}
	return err.Error()
}
