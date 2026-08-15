package bench

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-protos-go-apiv2/common"
	"github.com/hyperledger/fabric-protos-go-apiv2/orderer"
	"google.golang.org/protobuf/proto"
)

// ── ΠΟΙΟΣ ΕΛΕΓΧΕΙ ΤΙ — Η ΑΠΑΝΤΗΣΗ ΤΟΥ ΕΕ-1, ΑΠΟ ΤΟ ΖΩΝΤΑΝΟ ΚΑΝΑΛΙ ───────────
//
// Το ερώτημα «ποια τοπολογία αποδίδει διαμοιρασμό αρμοδιοτήτων χωρίς κεντρικό
// σημείο ελέγχου» δεν απαντιέται από διάγραμμα ούτε από το configtx.yaml. Το
// configtx.yaml είναι ΠΡΟΘΕΣΗ· αυτό που ισχύει είναι το τελευταίο μπλοκ
// διαμόρφωσης του καναλιού. Μπορεί να διαφέρουν — ένα config update μετά το
// genesis αρκεί — και τότε η έκθεση θα περιέγραφε πολιτικές που δεν ισχύουν.
//
// Εδώ κατεβάζουμε το ΠΡΑΓΜΑΤΙΚΟ config block μέσω του συστημικού cscc και
// διαβάζουμε από μέσα του ποιος μπορεί να αλλάξει τι.

// Governance είναι το στιγμιότυπο διακυβέρνησης του καναλιού.
type Governance struct {
	Channel          string            `json:"channel"`
	ConfigBlock      uint64            `json:"configBlockNumber"`
	ApplicationOrgs  []string          `json:"applicationOrgs"`
	OrdererOrgs      []string          `json:"ordererOrgs"`
	ConsensusType    string            `json:"consensusType"`
	Consenters       []Consenter       `json:"consenters"`
	Policies         map[string]string `json:"policies"`
	BatchTimeout     string            `json:"batchTimeout"`
	MaxMessageCount  uint32            `json:"maxMessageCount"`
	AbsoluteMaxBytes uint32            `json:"absoluteMaxBytes"`
}

// Consenter είναι ένας κόμβος διάταξης όπως τον δηλώνει το ΚΑΝΑΛΙ.
type Consenter struct {
	ID    uint32 `json:"id,omitempty"`
	Host  string `json:"host"`
	Port  uint32 `json:"port"`
	MSPID string `json:"mspId,omitempty"`
}

// FetchGovernance κατεβάζει και αποκωδικοποιεί το τρέχον config block.
func (c *Conn) FetchGovernance(ctx context.Context) (*Governance, error) {
	callCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	raw, err := c.network.GetContract("cscc").EvaluateWithContext(callCtx, "GetConfigBlock",
		client.WithArguments(ChannelName))
	if err != nil {
		return nil, fmt.Errorf("cscc GetConfigBlock: %s", CleanError(err))
	}

	var block common.Block
	if err := proto.Unmarshal(raw, &block); err != nil {
		return nil, fmt.Errorf("αποκωδικοποίηση config block: %w", err)
	}
	if len(block.GetData().GetData()) == 0 {
		return nil, fmt.Errorf("κενό config block")
	}

	var env common.Envelope
	if err := proto.Unmarshal(block.GetData().GetData()[0], &env); err != nil {
		return nil, fmt.Errorf("αποκωδικοποίηση envelope: %w", err)
	}
	var payload common.Payload
	if err := proto.Unmarshal(env.GetPayload(), &payload); err != nil {
		return nil, fmt.Errorf("αποκωδικοποίηση payload: %w", err)
	}
	var cfgEnv common.ConfigEnvelope
	if err := proto.Unmarshal(payload.GetData(), &cfgEnv); err != nil {
		return nil, fmt.Errorf("αποκωδικοποίηση ConfigEnvelope: %w", err)
	}
	root := cfgEnv.GetConfig().GetChannelGroup()
	if root == nil {
		return nil, fmt.Errorf("το config block δεν έχει ChannelGroup")
	}

	g := &Governance{
		Channel:     ChannelName,
		ConfigBlock: block.GetHeader().GetNumber(),
		Policies:    map[string]string{},
	}
	collectPolicies(root, "/Channel", g.Policies)

	if app := root.GetGroups()["Application"]; app != nil {
		g.ApplicationOrgs = groupNames(app)
		collectPolicies(app, "/Channel/Application", g.Policies)
	}
	ord := root.GetGroups()["Orderer"]
	if ord != nil {
		g.OrdererOrgs = groupNames(ord)
		collectPolicies(ord, "/Channel/Orderer", g.Policies)
		g.readOrdererValues(ord)
	}
	return g, nil
}

func (g *Governance) readOrdererValues(ord *common.ConfigGroup) {
	if v := ord.GetValues()["BatchTimeout"]; v != nil {
		var bt orderer.BatchTimeout
		if proto.Unmarshal(v.GetValue(), &bt) == nil {
			g.BatchTimeout = bt.GetTimeout()
		}
	}
	if v := ord.GetValues()["BatchSize"]; v != nil {
		var bs orderer.BatchSize
		if proto.Unmarshal(v.GetValue(), &bs) == nil {
			g.MaxMessageCount = bs.GetMaxMessageCount()
			g.AbsoluteMaxBytes = bs.GetAbsoluteMaxBytes()
		}
	}
	if v := ord.GetValues()["ConsensusType"]; v != nil {
		var ct orderer.ConsensusType
		if proto.Unmarshal(v.GetValue(), &ct) == nil {
			g.ConsensusType = ct.GetType()
		}
	}
	// SmartBFT: οι consenters ζουν σε δικό τους value ("Orderers") με ΤΑΥΤΟΤΗΤΑ
	// ανά κόμβο — γιατί το BFT πρέπει να ξέρει ποιος υπέγραψε τι. Το Raft δηλώνει
	// τους δικούς του μέσα στο metadata του ConsensusType, ΧΩΡΙΣ MSPID: δεν του
	// χρειάζεται, αφού δεν προβλέπει ψέματα. Η διαφορά είναι ορατή εδώ, στη δομή.
	if v := ord.GetValues()["Orderers"]; v != nil {
		var os common.Orderers
		if proto.Unmarshal(v.GetValue(), &os) == nil {
			for _, cm := range os.GetConsenterMapping() {
				g.Consenters = append(g.Consenters, Consenter{
					ID:    cm.GetId(),
					Host:  cm.GetHost(),
					Port:  cm.GetPort(),
					MSPID: cm.GetMspId(),
				})
			}
		}
	}
}

// collectPolicies καταγράφει τις πολιτικές ενός group σε αναγνώσιμη μορφή.
func collectPolicies(g *common.ConfigGroup, prefix string, out map[string]string) {
	names := make([]string, 0, len(g.GetPolicies()))
	for n := range g.GetPolicies() {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		out[prefix+"/"+n] = describePolicy(g.GetPolicies()[n])
	}
}

func describePolicy(p *common.ConfigPolicy) string {
	pol := p.GetPolicy()
	switch common.Policy_PolicyType(pol.GetType()) {
	case common.Policy_IMPLICIT_META:
		var im common.ImplicitMetaPolicy
		if proto.Unmarshal(pol.GetValue(), &im) == nil {
			return fmt.Sprintf("ImplicitMeta %s %s", im.GetRule(), im.GetSubPolicy())
		}
	case common.Policy_SIGNATURE:
		var sp common.SignaturePolicyEnvelope
		if proto.Unmarshal(pol.GetValue(), &sp) == nil {
			// Δεν αποκωδικοποιούμε τους principals: για το ΕΕ-1 σημασία έχει ΠΟΣΕΣ
			// ανεξάρτητες υπογραφές απαιτούνται, όχι το ονοματεπώνυμο της καθεμιάς.
			return fmt.Sprintf("Signature identities=%d", len(sp.GetIdentities()))
		}
	}
	return fmt.Sprintf("type=%d", pol.GetType())
}

func groupNames(g *common.ConfigGroup) []string {
	out := make([]string, 0, len(g.GetGroups()))
	for n := range g.GetGroups() {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
