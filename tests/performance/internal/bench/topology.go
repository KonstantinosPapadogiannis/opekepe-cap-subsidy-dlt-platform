// Package bench είναι το όργανο μέτρησης: σύνδεση στο Gateway ως ταυτότητα ενός
// φορέα, χρονομέτρηση ΑΝΑ ΣΚΕΛΟΣ (προσυπογραφή → υποβολή → δέσμευση), στατιστική
// μεταχείριση και καταγραφή σε αρχείο αλήθειας.
//
// Σχεδιαστική αρχή: ΤΙΠΟΤΑ δεν είναι σταθερά στον κώδικα. Η τοπολογία διαβάζεται
// από το deploy/topology.conf — την ίδια πηγή αλήθειας που διαβάζουν το ctl και
// τα compose αρχεία — ώστε η μέτρηση να μη μπορεί ποτέ να αναφέρεται σε δίκτυο
// διαφορετικό από αυτό που τρέχει.
package bench

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Org είναι μία γραμμή του topology.conf, εμπλουτισμένη με το endpoint στο οποίο
// μπορεί να τη φτάσει ΑΥΤΟ εδώ το μηχάνημα.
type Org struct {
	Key          string // opekepe, aade, …
	IP           string // στατικό IP στη γέφυρα του consortium
	MSPID        string // OpekepeMSP, AADEMSP, …
	OrgDir       string // organizations/<dir>
	HasOrderer   bool
	Consenter    string // SmartBFT consenter ID ή ""
	Role         string // orchestrator|member|observer|citizen
	PeerName     string // peer0.<org> — ΚΑΙ το TLS server name
	PeerEndpoint string // host:port όπως το φτάνει ο πελάτης
	Index        int    // 0-based σειρά στο topology.conf (καθορίζει τις dev θύρες)
}

// Topology είναι ο χάρτης του consortium μαζί με το mode στο οποίο διαβάστηκε.
type Topology struct {
	DeployDir string
	Prod      bool // true όταν αυτό το μηχάνημα ΕΙΝΑΙ ένας φορέας παραγωγής
	SelfOrg   string
	Orgs      []Org
}

const (
	// Ρόλο-τυπικές θύρες: ίδιες σε ΚΑΘΕ μηχάνημα παραγωγής (topology.conf, επικεφαλίδα).
	prodPeerPort = 7051
	// Dev: όλοι οι φορείς μοιράζονται έναν host, οπότε η θύρα του peer προκύπτει
	// από τη σειρά του φορέα — ο ίδιος τύπος με το deploy/gen/env.sh.
	devPeerPortBase = 7051
	devPeerPortStep = 1000
)

// LoadTopology διαβάζει το deploy/topology.conf και επιλύει τα endpoints.
//
// Το mode ΔΕΝ δηλώνεται με σημαία — ανιχνεύεται όπως ακριβώς το ανιχνεύει και το
// deploy/ctl: αν υπάρχει deploy/env/prod/<org>.env, αυτό το μηχάνημα ΕΙΝΑΙ εκείνος
// ο φορέας. Έτσι η ίδια εντολή μέτρησης δίνει σωστά endpoints και στα δύο
// περιβάλλοντα, και κανείς δεν μπορεί να μετρήσει το dev νομίζοντας ότι μετρά το prod.
func LoadTopology(deployDir string) (*Topology, error) {
	path := filepath.Join(deployDir, "topology.conf")
	f, err := os.Open(path) // #nosec G304 -- σταθερό μονοπάτι του αποθετηρίου
	if err != nil {
		return nil, fmt.Errorf("open topology.conf: %w", err)
	}
	defer f.Close() //nolint:errcheck

	t := &Topology{DeployDir: deployDir}
	sc := bufio.NewScanner(f)
	idx := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 7 {
			continue
		}
		o := Org{
			Key:        fields[0],
			IP:         fields[1],
			MSPID:      fields[2],
			OrgDir:     fields[3],
			HasOrderer: fields[4] == "yes",
			Consenter:  fields[5],
			Role:       fields[6],
			PeerName:   "peer0." + fields[0],
			Index:      idx,
		}
		idx++
		// role=citizen (FarmersMSP) δεν τρέχει peer — δεν είναι στόχος μέτρησης.
		if o.Role != "citizen" {
			t.Orgs = append(t.Orgs, o)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read topology.conf: %w", err)
	}
	if len(t.Orgs) == 0 {
		return nil, fmt.Errorf("topology.conf: καμία γραμμή φορέα δεν αναγνωρίστηκε (%s)", path)
	}

	// ── mode ──────────────────────────────────────────────────────────────────
	//
	// ΙΔΙΑ ΠΡΟΤΕΡΑΙΟΤΗΤΑ ΜΕ ΤΟ ctl (deploy/ctl::_detect_mode, §87-93):
	//
	//   1. MODE=…              ρητή εντολή του χειριστή — υπερισχύει πάντα
	//   2. .deploy-mode        η απόφαση που ΕΧΕΙ ΗΔΗ παρθεί σε αυτό το δέντρο
	//   3. env/prod/<org>.env  το μηχάνημα αρχικοποιήθηκε ως φορέας → prod
	//   4. αλλιώς              dev
	//
	// ΤΟ ΚΕΝΟ ΠΟΥ ΕΚΛΕΙΣΕ ΕΔΩ (05-09-2026). Το bench υλοποιούσε ΜΟΝΟ το βήμα 3.
	// Σε μηχάνημα που έχει διεκδικηθεί για φορέα αλλά τρέχει dev — ακριβώς η
	// κατάσταση κάθε κόμβου του mesh όταν στήνεται τοπικό δίκτυο για μέτρηση —
	// το bench έψαχνε τους peers στα FQDN του mesh («dial tcp 10.10.0.10:7051:
	// i/o timeout») ενώ οι peers έτρεχαν στο localhost. Χειρότερα: θα έγραφε
	// mode=prod και singleHost=false στο αρχείο αλήθειας, δηλαδή θα κουβαλούσε
	// στην έκθεση ΤΗΝ ΑΝΤΙΣΤΡΟΦΗ παραδοχή για την καθυστέρηση δικτύου.
	prodClaim, selfOrg := "", ""
	for i := range t.Orgs {
		if _, err := os.Stat(filepath.Join(deployDir, "env", "prod", t.Orgs[i].Key+".env")); err == nil {
			prodClaim, selfOrg = "prod", t.Orgs[i].Key
			break
		}
	}
	mode := prodClaim
	if stamp, err := os.ReadFile(filepath.Join(deployDir, ".deploy-mode")); err == nil {
		mode = strings.TrimSpace(string(stamp))
	}
	if v := strings.TrimSpace(os.Getenv("MODE")); v != "" {
		mode = v
	}
	if mode == "prod" {
		t.Prod = true
		t.SelfOrg = selfOrg
	}

	// ── endpoints ─────────────────────────────────────────────────────────────
	for i := range t.Orgs {
		t.Orgs[i].PeerEndpoint = resolvePeerEndpoint(t.Orgs[i], t.Prod)
	}
	return t, nil
}

// resolvePeerEndpoint: ρητό env override → prod (ρόλο-τυπική θύρα στο FQDN του
// mesh) → dev (localhost με θύρα κατά σειρά φορέα).
func resolvePeerEndpoint(o Org, prod bool) string {
	if v := os.Getenv(strings.ToUpper(o.Key) + "_PEER_ENDPOINT"); v != "" {
		return v
	}
	if prod {
		return fmt.Sprintf("%s:%d", o.PeerName, prodPeerPort)
	}
	return fmt.Sprintf("localhost:%d", devPeerPortBase+o.Index*devPeerPortStep)
}

// Get επιστρέφει τον φορέα με το δοσμένο κλειδί.
func (t *Topology) Get(key string) (Org, error) {
	for _, o := range t.Orgs {
		if o.Key == strings.ToLower(key) {
			return o, nil
		}
	}
	return Org{}, fmt.Errorf("άγνωστος φορέας %q (γνωστοί: %s)", key, strings.Join(t.Keys(), ", "))
}

// Keys επιστρέφει τα κλειδιά όλων των φορέων με peer.
func (t *Topology) Keys() []string {
	out := make([]string, 0, len(t.Orgs))
	for _, o := range t.Orgs {
		out = append(out, o.Key)
	}
	return out
}

// Orderers επιστρέφει μόνο τους φορείς που τρέχουν consenter — οι στόχοι του Μ-4.
func (t *Topology) Orderers() []Org {
	var out []Org
	for _, o := range t.Orgs {
		if o.HasOrderer {
			out = append(out, o)
		}
	}
	return out
}

// FindDeployDir εντοπίζει το deploy/ ανεβαίνοντας από το cwd — ίδια λογική με το
// config.NetworkDir των backends, ώστε το εργαλείο να τρέχει από οπουδήποτε.
func FindDeployDir() (string, error) {
	if v := os.Getenv("OPEKEPE_DEPLOY_DIR"); v != "" {
		if _, err := os.Stat(filepath.Join(v, "topology.conf")); err == nil {
			return v, nil
		}
		return "", fmt.Errorf("OPEKEPE_DEPLOY_DIR=%q δεν περιέχει topology.conf", v)
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for i := 0; i < 8; i++ {
		cand := filepath.Join(dir, "deploy")
		if _, err := os.Stat(filepath.Join(cand, "topology.conf")); err == nil {
			return cand, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("δεν βρέθηκε deploy/topology.conf ανεβαίνοντας από το cwd — θέσε OPEKEPE_DEPLOY_DIR")
}
