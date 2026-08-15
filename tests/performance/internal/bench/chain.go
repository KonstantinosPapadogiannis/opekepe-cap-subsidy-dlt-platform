package bench

import (
	"context"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-protos-go-apiv2/common"
	"google.golang.org/protobuf/proto"
)

// ChainInfo είναι το στιγμιότυπο του καθολικού όπως το βλέπει ΕΝΑΣ peer.
type ChainInfo struct {
	Height            uint64 `json:"height"`
	CurrentBlockHash  []byte `json:"-"`
	PreviousBlockHash []byte `json:"-"`
	At                time.Time
}

// ChainHeight ρωτά το σύστημα-chaincode qscc για το ύψος του καναλιού.
//
// ΓΙΑΤΙ qscc ΚΑΙ ΟΧΙ ΤΟ peer CLI: το `peer channel getinfo` απαιτεί το Admin MSP
// του φορέα και εξωτερικό binary. Το qscc απαντά στην ΙΔΙΑ σύνδεση Gateway με
// την ίδια ταυτότητα που κάνει και τις μετρήσεις — δηλαδή το όργανο μετρά ΤΟ
// ΙΔΙΟ πράγμα από την ΙΔΙΑ οπτική γωνία με τον πελάτη. Για το Μ-4 αυτό είναι
// ουσιώδες: το ζητούμενο είναι πότε ΣΤΑΜΑΤΗΣΕ να προχωρά το καθολικό ΓΙΑ ΤΟΝ
// ΧΡΗΣΤΗ, όχι τι έλεγε εσωτερικά ο orderer.
func (c *Conn) ChainHeight(ctx context.Context) (ChainInfo, error) {
	raw, err := c.network.GetContract("qscc").EvaluateWithContext(ctx, "GetChainInfo",
		client.WithArguments(ChannelName))
	if err != nil {
		return ChainInfo{At: time.Now()}, fmt.Errorf("qscc GetChainInfo: %s", CleanError(err))
	}
	var info common.BlockchainInfo
	if err := proto.Unmarshal(raw, &info); err != nil {
		return ChainInfo{At: time.Now()}, fmt.Errorf("αποκωδικοποίηση BlockchainInfo: %w", err)
	}
	return ChainInfo{
		Height:            info.GetHeight(),
		CurrentBlockHash:  info.GetCurrentBlockHash(),
		PreviousBlockHash: info.GetPreviousBlockHash(),
		At:                time.Now(),
	}, nil
}

// HeightSample είναι μία γραμμή του παρατηρητή ύψους.
type HeightSample struct {
	At        time.Time
	Height    uint64
	Delta     uint64
	LatencyMS float64
	Err       string
}

// WatchHeight δειγματοληπτεί το ύψος του καθολικού με σταθερό βήμα μέχρι να
// ακυρωθεί το context. Είναι το χρονόμετρο του Μ-4: από εδώ βγαίνει «πόσο έμεινε
// το δίκτυο ΧΩΡΙΣ να δεσμεύει μπλοκ».
//
// Ένα σφάλμα ΔΕΝ διακόπτει τον παρατηρητή — καταγράφεται ως δείγμα με Err. Όταν
// πέφτει ο orderer, ο peer συνήθως συνεχίζει να απαντά (απλώς δεν προχωρά)· αν
// πέσει και ο peer, το κενό στα δείγματα ΕΙΝΑΙ το δεδομένο.
func (c *Conn) WatchHeight(ctx context.Context, interval time.Duration, emit func(HeightSample)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	var last uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			callCtx, cancel := context.WithTimeout(ctx, interval)
			start := time.Now()
			info, err := c.ChainHeight(callCtx)
			cancel()
			s := HeightSample{At: start, Height: info.Height, LatencyMS: ms(time.Since(start))}
			if err != nil {
				s.Err = err.Error()
			} else {
				if last > 0 && info.Height >= last {
					s.Delta = info.Height - last
				}
				last = info.Height
			}
			emit(s)
		}
	}
}
