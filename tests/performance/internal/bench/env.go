package bench

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Environment είναι η καταγραφή του περιβάλλοντος εκτέλεσης.
//
// Χωρίς αυτήν καμία μέτρηση δεν αναπαράγεται και καμία σύγκριση δεν στέκει
// (docs/19 §4, «Καταγραφή περιβάλλοντος» → Παράρτημα Ε). Καταγράφεται
// ΑΥΤΟΜΑΤΑ σε κάθε τρέξιμο, ποτέ με το χέρι: ένα χειροκίνητο πεδίο είναι ένα
// πεδίο που κάποια στιγμή θα λέει ψέματα.
type Environment struct {
	RunAt      string  `json:"runAt"`
	Hostname   string  `json:"hostname"`
	OS         string  `json:"os"`
	Kernel     string  `json:"kernel"`
	Arch       string  `json:"arch"`
	CPUModel   string  `json:"cpuModel"`
	CPUCores   int     `json:"cpuCores"`
	TotalMemGB float64 `json:"totalMemGb"`
	LoadAvg1   float64 `json:"loadAvg1"`
	GoVersion  string  `json:"goVersion"`
	Docker     string  `json:"docker"`
	GitCommit  string  `json:"gitCommit"`
	GitDirty   bool    `json:"gitDirty"`

	// ── το δίκτυο που μετρήθηκε ─────────────────────────────────────────────
	Mode            string `json:"mode"`      // dev | prod
	SelfOrg         string `json:"selfOrg"`   // σε prod: ποιος φορέας είναι αυτό το μηχάνημα
	ClientOrg       string `json:"clientOrg"` // ως ποιος φορέας υπογράφει ο μετρητής
	PeerEndpoint    string `json:"peerEndpoint"`
	Channel         string `json:"channel"`
	OrdererType     string `json:"ordererType"`  // BFT | etcdraft — ΤΟ κλειδί του Μ-3
	BatchTimeout    string `json:"batchTimeout"` // κυριαρχεί σε χαμηλό φορτίο — ΜΟΝΟ στο etcdraft
	MaxMessageCount string `json:"maxMessageCount"`

	// ── ΤΟ ΕΝΕΡΓΟ ΠΑΡΑΘΥΡΟ ΠΑΡΤΙΔΑΣ ────────────────────────────────────────
	//
	// Το `BatchTimeout` του καναλιού ΔΕΝ είναι η παράμετρος που κόβει την
	// παρτίδα και στους δύο μηχανισμούς. Στο etcdraft είναι· στο SmartBFT η
	// παρτίδα κόβεται από το `RequestBatchMaxInterval` του ConsensusType.
	// metadata, πολύ πριν προλάβει το BatchTimeout (deploy/lib/channel.sh).
	//
	// Δύο τρεξίματα με ΤΟ ΙΔΙΟ BatchTimeout έχουν επομένως ΔΙΑΦΟΡΕΤΙΚΟ ενεργό
	// παράθυρο, και δύο με ΔΙΑΦΟΡΕΤΙΚΟ BatchTimeout μπορεί να έχουν το ίδιο.
	// Ό,τι συγκρίνεται πρέπει να συγκρίνεται στο ΕΝΕΡΓΟ — αλλιώς η διαφορά που
	// μετριέται είναι ρύθμιση παρτίδας, όχι πρωτόκολλο (docs/30 §1).
	RequestBatchMaxInterval string `json:"requestBatchMaxInterval"` // κενό στο etcdraft
	EffectiveBatchWindow    string `json:"effectiveBatchWindow"`    // BFT→RBMI · etcdraft→BatchTimeout
	FabricVersion   string `json:"fabricVersion"`
	Consenters      int    `json:"consenters"`
	Peers           int    `json:"peers"`

	// SingleHost δηλώνει τη ΜΕΓΑΛΥΤΕΡΗ παραδοχή της μεθοδολογίας: αν όλοι οι
	// φορείς τρέχουν στο ίδιο μηχάνημα, η καθυστέρηση δικτύου μεταξύ τους είναι
	// ~0 και η σύγκριση BFT↔Raft ευνοεί συστηματικά το BFT (docs/19 §6).
	// Το πεδίο υπάρχει ώστε η παραδοχή να ταξιδεύει ΜΑΖΙ με τον αριθμό.
	SingleHost bool `json:"singleHost"`
}

// CaptureEnvironment μαζεύει ό,τι χρειάζεται το Παράρτημα Ε.
func CaptureEnvironment(t *Topology, clientOrg Org) Environment {
	e := Environment{
		RunAt:        time.Now().UTC().Format(time.RFC3339),
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		GoVersion:    runtime.Version(),
		Mode:         "dev",
		SelfOrg:      t.SelfOrg,
		ClientOrg:    clientOrg.Key,
		PeerEndpoint: clientOrg.PeerEndpoint,
		Channel:      ChannelName,
		Peers:        len(t.Orgs),
		Consenters:   len(t.Orderers()),
		SingleHost:   !t.Prod,
	}
	if t.Prod {
		e.Mode = "prod"
	}
	e.Hostname, _ = os.Hostname()
	e.Kernel = trimOut(run("uname", "-r"))
	e.CPUModel, e.CPUCores = cpuInfo()
	e.TotalMemGB = totalMemGB()
	e.LoadAvg1 = loadAvg1()
	e.Docker = trimOut(run("docker", "version", "--format", "{{.Server.Version}}"))
	e.GitCommit = trimOut(run("git", "-C", t.DeployDir, "rev-parse", "--short", "HEAD"))
	e.GitDirty = trimOut(run("git", "-C", t.DeployDir, "status", "--porcelain")) != ""
	e.OrdererType, e.BatchTimeout, e.MaxMessageCount, e.RequestBatchMaxInterval = ordererConfig(t.DeployDir)
	e.EffectiveBatchWindow = effectiveBatchWindow(e.OrdererType, e.BatchTimeout, e.RequestBatchMaxInterval)
	e.FabricVersion = fabricVersion(t.DeployDir)
	return e
}

// ordererConfig διαβάζει τις παραμέτρους που καθορίζουν ΤΙ μετρήθηκε από το
// ΠΡΑΓΜΑΤΙΚΟ configtx.yaml — αυτό που παρήγαγε το genesis του ζωντανού καναλιού.
// Καμία τιμή δεν γράφεται από μνήμη ή από το κείμενο της έκθεσης.
func ordererConfig(deployDir string) (ordererType, batchTimeout, maxMsgCount, reqBatchMaxInterval string) {
	ordererType, batchTimeout, maxMsgCount = "unknown", "unknown", "unknown"
	f, err := os.Open(filepath.Join(deployDir, "configtx.yaml")) // #nosec G304
	if err != nil {
		return
	}
	defer f.Close() //nolint:errcheck
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "OrdererType:"):
			ordererType = strings.TrimSpace(strings.TrimPrefix(line, "OrdererType:"))
		case strings.HasPrefix(line, "BatchTimeout:"):
			batchTimeout = strings.TrimSpace(strings.TrimPrefix(line, "BatchTimeout:"))
		case strings.HasPrefix(line, "MaxMessageCount:"):
			maxMsgCount = strings.TrimSpace(strings.TrimPrefix(line, "MaxMessageCount:"))
		case strings.HasPrefix(line, "RequestBatchMaxInterval:"):
			reqBatchMaxInterval = strings.TrimSpace(strings.TrimPrefix(line, "RequestBatchMaxInterval:"))
		}
	}
	return
}

// effectiveBatchWindow αποδίδει ΠΟΙΑ παράμετρος κόβει πράγματι την παρτίδα σε
// αυτό το δίκτυο. Δεν είναι ερμηνεία: είναι η ίδια αντιστοίχιση που κάνει ο
// κώδικας του orderer, γραμμένη ώστε να ταξιδεύει μαζί με τη μέτρηση.
func effectiveBatchWindow(ordererType, batchTimeout, reqBatchMaxInterval string) string {
	switch ordererType {
	case "BFT":
		if reqBatchMaxInterval == "" {
			return "unknown"
		}
		return reqBatchMaxInterval
	case "etcdraft":
		return batchTimeout
	default:
		return "unknown"
	}
}

// fabricVersion διαβάζει το καθηλωμένο tag από το deploy/versions.env — την ίδια
// πηγή που χρησιμοποιούν τα compose αρχεία.
func fabricVersion(deployDir string) string {
	f, err := os.Open(filepath.Join(deployDir, "versions.env")) // #nosec G304
	if err != nil {
		return "unknown"
	}
	defer f.Close() //nolint:errcheck
	re := regexp.MustCompile(`^(FABRIC_VERSION|FABRIC_TAG|PEER_IMAGE_TAG)=(.+)$`)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := re.FindStringSubmatch(strings.TrimSpace(sc.Text())); m != nil {
			return strings.Trim(m[2], `"'`)
		}
	}
	return "unknown"
}

func cpuInfo() (model string, cores int) {
	cores = runtime.NumCPU()
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return "unknown", cores
	}
	defer f.Close() //nolint:errcheck
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "model name") {
			if i := strings.Index(line, ":"); i >= 0 {
				return strings.TrimSpace(line[i+1:]), cores
			}
		}
	}
	return "unknown", cores
}

func totalMemGB() float64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close() //nolint:errcheck
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, _ := strconv.ParseFloat(fields[1], 64)
				return float64(int(kb/1024/1024*100)) / 100
			}
		}
	}
	return 0
}

func loadAvg1() float64 {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(fields[0], 64)
	return v
}

func run(name string, args ...string) []byte {
	out, err := exec.Command(name, args...).Output() // #nosec G204 -- σταθερές εντολές διάγνωσης
	if err != nil {
		return nil
	}
	return out
}

func trimOut(b []byte) string { return strings.TrimSpace(string(b)) }
