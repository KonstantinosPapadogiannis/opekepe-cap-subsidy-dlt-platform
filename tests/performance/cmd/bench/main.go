// Command bench — το όργανο μέτρησης επίδοσης του consortium.
//
//	bench probe                  είναι ζωντανό και μετρήσιμο το δίκτυο;  (πύλη)
//	bench latency                Μ-1  καθυστέρηση ανά σκέλος, αραιό + πυκνό καθεστώς
//	bench throughput             Μ-2  καμπύλη προσφερόμενου ↔ πραγματικής ρυθμαπόδοσης
//	bench mvcc                   παγίδα 4: ταυτόχρονες εγγραφές στο ίδιο κλειδί
//	bench scale                  Μ-6  καθυστέρηση ανάγνωσης ↔ μέγεθος κατάστασης
//	bench seed                   σπορά συνθετικής κατάστασης για το Μ-6
//
// Κοινές σημαίες: --org --label --out --warmup --n --concurrency --timeout
//
// ΟΛΕΣ οι εντολές γράφουν αρχείο αλήθειας (JSON + ωμό CSV). Καμία δεν τυπώνει
// νούμερο που δεν κατέληξε σε αρχείο.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"opekepe-tests/performance/internal/bench"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "probe":
		err = cmdProbe(ctx, args)
	case "latency":
		err = cmdLatency(ctx, args)
	case "throughput":
		err = cmdThroughput(ctx, args)
	case "mvcc":
		err = cmdMVCC(ctx, args)
	case "scale":
		err = cmdScale(ctx, args)
	case "seed":
		err = cmdSeed(ctx, args)
	case "height":
		err = cmdHeight(ctx, args)
	case "watch":
		err = cmdWatch(ctx, args)
	case "govern":
		err = cmdGovern(ctx, args)
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "άγνωστη εντολή %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n✗ %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `bench — μετρήσεις επίδοσης του δικτύου OPEKEPE-HLF

  bench probe       [--org opekepe]
  bench latency     [--org] [--n 60] [--warmup 5] [--concurrency 1] [--dense 20] [--workloads a,b]
  bench throughput  [--org] [--rates 1,2,5,10,20,50] [--duration 60s] [--max-inflight 512]
  bench mvcc        [--org] [--concurrency 16] [--n 64]
  bench scale       [--org] [--sizes 1000,10000,100000] [--n 40]
  bench seed        [--org] --count 10000 [--concurrency 16]
  bench height      [--org]                       ύψος καθολικού (μία τιμή)
  bench watch       [--org] [--interval 1s] [--csv f]   χρονόμετρο του Μ-4
  bench govern      [--assert] [--json]           ΕΕ-1: ποιος ελέγχει τι, από το κανάλι

Κοινές σημαίες: --label <ετικέτα> --out <φάκελος> --allow-prod-writes
Οι εγγραφές είναι ΜΟΝΙΜΕΣ (αμετάβλητο καθολικό) και φέρουν πρόθεμα BENCH-.
`)
}

// ── κοινή προετοιμασία ──────────────────────────────────────────────────────

type common struct {
	fs              *flag.FlagSet
	org             string
	label           string
	out             string
	conns           int
	allowProdWrites bool

	topo   *bench.Topology
	orgCfg bench.Org
	env    bench.Environment
	runID  string
}

func newCommon(name string, args []string, extra func(*flag.FlagSet)) (*common, error) {
	c := &common{fs: flag.NewFlagSet(name, flag.ContinueOnError)}
	c.fs.StringVar(&c.org, "org", "opekepe", "ως ποιος φορέας υπογράφει ο μετρητής")
	c.fs.StringVar(&c.label, "label", "", "ετικέτα εκτέλεσης (προεπιλογή: hostname)")
	c.fs.StringVar(&c.out, "out", "", "φάκελος αποτελεσμάτων (προεπιλογή: docs/benchmarks/<μέτρηση>)")
	c.fs.IntVar(&c.conns, "conns", 4, "πλήθος ΞΕΧΩΡΙΣΤΩΝ gRPC συνδέσεων (ώστε να μη γίνει ο πελάτης το όριο)")
	c.fs.BoolVar(&c.allowProdWrites, "allow-prod-writes", false, "επιτρέπει ΜΟΝΙΜΕΣ εγγραφές μέτρησης σε δίκτυο ΠΑΡΑΓΩΓΗΣ")
	if extra != nil {
		extra(c.fs)
	}
	if err := c.fs.Parse(args); err != nil {
		return nil, err
	}

	deployDir, err := bench.FindDeployDir()
	if err != nil {
		return nil, err
	}
	c.topo, err = bench.LoadTopology(deployDir)
	if err != nil {
		return nil, err
	}
	c.orgCfg, err = c.topo.Get(c.org)
	if err != nil {
		return nil, err
	}
	c.env = bench.CaptureEnvironment(c.topo, c.orgCfg)
	if c.label == "" {
		c.label = c.env.Hostname
		if c.label == "" {
			c.label = "local"
		}
	}
	c.runID = time.Now().UTC().Format("060102T150405")
	return c, nil
}

// connect ανοίγει n ξεχωριστές συνδέσεις και επιβεβαιώνει ότι ο peer απαντά.
func (c *common) connect(ctx context.Context) ([]*bench.Conn, error) {
	networkDir := c.topo.DeployDir
	conns := make([]*bench.Conn, 0, c.conns)
	for i := 0; i < c.conns; i++ {
		cn, err := bench.Connect(c.orgCfg, networkDir)
		if err != nil {
			for _, o := range conns {
				o.Close()
			}
			return nil, err
		}
		conns = append(conns, cn)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := conns[0].Ping(pingCtx); err != nil {
		for _, o := range conns {
			o.Close()
		}
		return nil, err
	}
	return conns, nil
}

// guardMutating είναι ο φράχτης πριν από κάθε μόνιμη εγγραφή σε παραγωγή.
//
// Το καθολικό είναι αμετάβλητο. Μια μέτρηση που γράφει σε αυτό αφήνει ίχνη που
// ΔΕΝ σβήνονται ποτέ — αυτό ακριβώς είναι η ένταση του ΕΕ-4, και εδώ την
// πληρώνουμε εμείς. Το προεπιλεγμένο είναι «όχι»· η παράκαμψη είναι ρητή.
func (c *common) guardMutating(spec bench.TxSpec) error {
	if !spec.Mutating || !c.topo.Prod {
		return nil
	}
	if c.allowProdWrites {
		fmt.Printf("⚠  ΠΑΡΑΓΩΓΗ: το workload %q γράφει ΜΟΝΙΜΑ στο καθολικό (πρόθεμα %s-%s-*).\n",
			spec.Name, bench.BenchIDPrefix, c.runID)
		return nil
	}
	return fmt.Errorf(
		"το workload %q γράφει στο καθολικό και το μηχάνημα είναι ΠΑΡΑΓΩΓΗ (%s).\n"+
			"  Οι εγγραφές μέτρησης είναι ΜΗ ΑΝΑΣΤΡΕΨΙΜΕΣ. Τρέξε τη μέτρηση σε dev ή στο\n"+
			"  αντίγραφο του Μ-3 — ή, αν το θέλεις συνειδητά, πέρασε --allow-prod-writes",
		spec.Name, c.env.SelfOrg)
}

func (c *common) outDir(def string) string {
	if c.out != "" {
		return c.out
	}
	return c.topo.DeployDir + "/../docs/benchmarks/" + def
}

func (c *common) header(measurement string) {
	fmt.Printf("── %s · %s ──────────────────────────────\n", measurement, c.label)
	fmt.Printf("   δίκτυο      %s (%s)  ·  peer %s\n", c.env.Mode, orDash(c.env.SelfOrg), c.orgCfg.PeerEndpoint)
	fmt.Printf("   διάταξη     %s  ·  BatchTimeout %s  ·  MaxMessageCount %s  ·  consenters %d\n",
		c.env.OrdererType, c.env.BatchTimeout, c.env.MaxMessageCount, c.env.Consenters)
	fmt.Printf("   μηχάνημα    %s · %d πυρήνες · %.1f GB · load %.2f · docker %s\n",
		c.env.CPUModel, c.env.CPUCores, c.env.TotalMemGB, c.env.LoadAvg1, orDash(c.env.Docker))
	if c.env.SingleHost {
		fmt.Printf("   ⚠ ΠΑΡΑΔΟΧΗ  όλοι οι φορείς σε ΕΝΑ μηχάνημα → καθυστέρηση δικτύου ≈ 0 (docs/19 §6)\n")
	} else {
		fmt.Printf("   ✓ πραγματική δικτύωση μεταξύ φορέων (mesh) — η παραδοχή του §9.2 ΔΕΝ ισχύει εδώ\n")
	}
	fmt.Println()
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// ── probe ───────────────────────────────────────────────────────────────────

func cmdProbe(ctx context.Context, args []string) error {
	c, err := newCommon("probe", args, nil)
	if err != nil {
		return err
	}
	c.header("ΠΥΛΗ ΜΕΤΡΗΣΗΣ")
	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)

	// Μια φθηνή ανάγνωση ανά workload του Μ-1, ώστε να αποτύχουμε ΤΩΡΑ και όχι
	// στο 400ό δείγμα.
	base, err := c.buildCtx(ctx, conns[0])
	if err != nil {
		return err
	}
	fmt.Printf("   αγρότης αναφοράς: %s\n\n", base.FarmerID)
	for _, name := range bench.DefaultLatencySet() {
		spec, _ := bench.Spec(name)
		if spec.Mutating {
			fmt.Printf("   %-20s (εγγραφή — δεν δοκιμάζεται στην πύλη)\n", name)
			continue
		}
		r, _ := bench.NewRunner(conns, spec, base)
		callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		s := r.Sequential(callCtx, 1, nil)
		cancel()
		if len(s) == 0 || !s[0].OK {
			reason := "κανένα δείγμα"
			if len(s) > 0 {
				reason = s[0].Err
			}
			fmt.Printf("   %-20s ✗ %s\n", name, reason)
			continue
		}
		fmt.Printf("   %-20s ✓ %7.1f ms\n", name, s[0].TotalMS)
	}
	fmt.Println("\n✓ το δίκτυο απαντά — η μέτρηση μπορεί να ξεκινήσει")
	return nil
}

// buildCtx φτιάχνει το πλαίσιο των workloads, ανακαλύπτοντας από το ΖΩΝΤΑΝΟ
// καθολικό ποιον αγρότη να διαβάσει — εκτός αν δηλωθεί ρητά με BENCH_FARMER_ID.
//
// Το «ανακαλύπτω αντί για σταθερά» δεν είναι ευκολία: ένα ΑΦΜ που δεν υπάρχει
// γυρίζει σφάλμα γρήγορα και θα κατέγραφε ΨΕΥΤΙΚΑ χαμηλή καθυστέρηση ανάγνωσης.
func (c *common) buildCtx(ctx context.Context, cn *bench.Conn) (bench.BuildCtx, error) {
	bc := bench.BuildCtx{
		RunID:  c.runID,
		Status: envOr("BENCH_QUERY_STATUS", "SUBMITTED"),
		KAPPer: envOr("BENCH_KAP_PERIOD", "2023-2027"),
	}
	if v := os.Getenv("BENCH_FARMER_ID"); v != "" {
		bc.FarmerID = v
		return bc, nil
	}
	id, err := bench.DiscoverFarmerID(ctx, cn)
	if err != nil {
		return bc, err
	}
	bc.FarmerID = id
	return bc, nil
}

// startHeight διαβάζει το ύψος του καθολικού ΠΡΙΝ ξεκινήσει η μέτρηση.
//
// ΓΙΑΤΙ ΜΠΑΙΝΕΙ ΣΤΟ ΑΡΧΕΙΟ ΑΛΗΘΕΙΑΣ. Το Μ-3 συνέκρινε δύο σκέλη που έτρεξαν σε
// ΔΙΑΦΟΡΕΤΙΚΟ ύψος καθολικού, και κανένα από τα δύο αρχεία δεν το κατέγραφε — η
// διαφορά που μετρήθηκε μπορεί κάλλιστα να ήταν του μεγέθους της βάσης και όχι
// του πρωτοκόλλου (docs/28 §3.2β). Ένα μέγεθος που καθορίζει το αποτέλεσμα και
// δεν καταγράφεται είναι ακριβώς ο ορισμός της μη αναπαραγώγιμης μέτρησης.
//
// Αποτυχία ΔΕΝ σταματά τη μέτρηση: γράφεται 0 και φαίνεται ως άγνωστο.
func startHeight(ctx context.Context, cn *bench.Conn) uint64 {
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	info, err := cn.ChainHeight(callCtx)
	if err != nil {
		return 0
	}
	return info.Height
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// ── Μ-1 · latency ───────────────────────────────────────────────────────────

func cmdLatency(ctx context.Context, args []string) error {
	var (
		n         int
		warmup    int
		dense     int
		workloads string
	)
	c, err := newCommon("latency", args, func(fs *flag.FlagSet) {
		fs.IntVar(&n, "n", 60, "δείγματα ανά τύπο συναλλαγής (ΜΕΤΑ την προθέρμανση)")
		fs.IntVar(&warmup, "warmup", 5, "δείγματα προθέρμανσης προς απόρριψη")
		fs.IntVar(&dense, "dense", 20, "ταυτοχρονία του ΠΥΚΝΟΥ καθεστώτος (0 = μόνο αραιό)")
		fs.StringVar(&workloads, "workloads", "", "λίστα workloads (προεπιλογή: το σύνολο του Μ-1)")
	})
	if err != nil {
		return err
	}
	names := bench.DefaultLatencySet()
	if workloads != "" {
		names = splitCSV(workloads)
	}
	c.header("Μ-1 · ΚΑΘΥΣΤΕΡΗΣΗ ΑΝΑ ΣΚΕΛΟΣ")

	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)

	base, err := c.buildCtx(ctx, conns[0])
	if err != nil {
		return err
	}
	fmt.Printf("   αγρότης αναφοράς: %s\n\n", base.FarmerID)

	run := bench.NewRun("m1-latency", c.label, c.env, map[string]any{
		"runId": c.runID, "n": n, "warmup": warmup, "denseConcurrency": dense,
		"workloads": names, "connections": c.conns, "referenceFarmerId": base.FarmerID,
		"ledgerHeightAtStart": startHeight(ctx, conns[0]),
		"legSemantics": "endorse=execute(chaincode) · broadcast=ACK του orderer · commit=συναίνεση+επικύρωση+δέσμευση",
	})
	var raw []bench.Sample

	for _, name := range names {
		spec, err := bench.Spec(name)
		if err != nil {
			return err
		}
		if err := c.guardMutating(spec); err != nil {
			return err
		}
		r, err := bench.NewRunner(conns, spec, base)
		if err != nil {
			return err
		}

		// ── αραιό καθεστώς (ταυτοχρονία 1) ──────────────────────────────────
		fmt.Printf("▸ %-18s αραιό   (c=1)  n=%d+%d …", name, warmup, n)
		s1 := r.Sequential(ctx, warmup+n, nil)
		raw = append(raw, s1...)
		p1 := run.AddPoint(name, map[string]any{"regime": "sparse", "concurrency": 1}, s1, warmup)
		p1.Notes = append(p1.Notes, spec.Describe)
		printPoint(p1)

		// ── πυκνό καθεστώς (γεμίζουν τα μπλοκ) ──────────────────────────────
		if dense > 0 && spec.Kind == "submit" {
			// ΞΕΧΩΡΙΣΤΟΣ RunID ΓΙΑ ΤΟ ΠΥΚΝΟ — ΑΛΛΙΩΣ ΔΕΝ ΜΕΤΡΑΕΙ ΤΙΠΟΤΑ.
			//
			// Το Sequential ΚΑΙ το Concurrent αριθμούν τα δείγματά τους από το 0.
			// Με τον ΙΔΙΟ runner, το πυκνό καθεστώς ξαναχτίζει ακριβώς τα ίδια
			// κλειδιά (`BENCH-<runId>-000000…`) που μόλις δέσμευσε το αραιό, και
			// το RegisterFarmer απορρίπτει τα διπλότυπα: 60/60 ENDORSE_FAILED.
			//
			// Το ύπουλο δεν είναι η αποτυχία — είναι το ΤΙ ΜΟΙΑΖΕΙ να λέει. Ένα
			// σημείο με ok=0 ακριβώς στο ΠΥΚΝΟ καθεστώς διαβάζεται σαν «το δίκτυο
			// καταρρέει υπό ταυτοχρονία», που είναι εντελώς λάθος συμπέρασμα για
			// ένα σύστημα που δούλεψε μια χαρά στο αραιό. Το πυκνό καθεστώς του
			// Μ-1 δεν είχε παραγάγει ΠΟΤΕ έγκυρο δείγμα εγγραφής.
			denseBase := base
			denseBase.RunID = c.runID + "d"
			rd, err := bench.NewRunner(conns, spec, denseBase)
			if err != nil {
				return err
			}
			fmt.Printf("▸ %-18s πυκνό  (c=%d) n=%d+%d …", name, dense, warmup, n)
			s2 := rd.Concurrent(ctx, warmup+n, dense, nil)
			raw = append(raw, s2...)
			p2 := run.AddPoint(name, map[string]any{"regime": "dense", "concurrency": dense}, s2, warmup)
			p2.Notes = append(p2.Notes,
				"Πυκνό καθεστώς: τα μπλοκ κόβονται από MaxMessageCount, όχι από BatchTimeout.")
			printPoint(p2)
		}
	}
	return finish(run, c.outDir("m1-latency"), raw)
}

// ── Μ-2 · throughput ────────────────────────────────────────────────────────

func cmdThroughput(ctx context.Context, args []string) error {
	var (
		ratesArg    string
		durationArg string
		maxInFlight int
		workload    string
	)
	c, err := newCommon("throughput", args, func(fs *flag.FlagSet) {
		fs.StringVar(&ratesArg, "rates", "1,2,5,10,20,50,100", "προσφερόμενοι ρυθμοί (tx/s), χωρισμένοι με κόμμα")
		fs.StringVar(&durationArg, "duration", "60s", "διάρκεια ανά ρυθμό")
		fs.IntVar(&maxInFlight, "max-inflight", 512, "ταβάνι εκκρεμών συναλλαγών (δίχτυ ασφαλείας)")
		fs.StringVar(&workload, "workload", "write-farmer", "ποιο workload φορτώνει το δίκτυο")
	})
	if err != nil {
		return err
	}
	duration, err := time.ParseDuration(durationArg)
	if err != nil {
		return fmt.Errorf("--duration: %w", err)
	}
	spec, err := bench.Spec(workload)
	if err != nil {
		return err
	}
	if err := c.guardMutating(spec); err != nil {
		return err
	}
	c.header("Μ-2 · ΡΥΘΜΑΠΟΔΟΣΗ ΚΑΙ ΣΗΜΕΙΟ ΚΟΡΕΣΜΟΥ")

	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)

	run := bench.NewRun("m2-throughput", c.label, c.env, map[string]any{
		"runId": c.runID, "workload": workload, "durationPerRate": durationArg,
		"maxInFlight": maxInFlight, "connections": c.conns,
		"ledgerHeightAtStart": startHeight(ctx, conns[0]),
		"method": "ανοιχτός βρόχος με σταθερό ρυθμό άφιξης — αποφεύγει το coordinated omission",
	})
	var raw []bench.Sample

	// Προθέρμανση ΜΙΑ φορά για όλη τη σάρωση: η ψυχρή εκκίνηση του chaincode
	// πληρώνεται εδώ και δεν μολύνει το πρώτο σημείο της καμπύλης.
	warmRunner, err := bench.NewRunner(conns, spec, bench.BuildCtx{RunID: c.runID + "w"})
	if err != nil {
		return err
	}
	fmt.Print("▸ προθέρμανση …")
	warmRunner.Sequential(ctx, 3, nil)
	fmt.Println(" ok")

	for _, rateStr := range splitCSV(ratesArg) {
		rate, err := strconv.ParseFloat(rateStr, 64)
		if err != nil {
			return fmt.Errorf("--rates: %q δεν είναι αριθμός", rateStr)
		}
		r, err := bench.NewRunner(conns, spec, bench.BuildCtx{RunID: fmt.Sprintf("%s-r%s", c.runID, rateStr)})
		if err != nil {
			return err
		}
		fmt.Printf("▸ %6.1f tx/s για %s …", rate, duration)
		samples, tp := r.OpenLoop(ctx, rate, duration, maxInFlight, nil)
		raw = append(raw, samples...)

		p := run.AddPoint(spec.Name, map[string]any{"offeredTps": rate}, samples, 0)
		p.Throughput = &tp
		if tp.ClientSaturated {
			p.Notes = append(p.Notes,
				"⚠ Ο ΠΕΛΑΤΗΣ κορέστηκε — το σημείο μετρά το εργαλείο, όχι το δίκτυο. ΜΗΝ το χρησιμοποιήσεις.")
		}
		if tp.MissedTicks > 0 {
			p.Notes = append(p.Notes, fmt.Sprintf(
				"%d χαμένοι παλμοί: το δίκτυο συσσώρευσε εκκρεμείς συναλλαγές — ένδειξη κορεσμού.", tp.MissedTicks))
		}
		fmt.Printf(" προσφ %.1f → επιτ %.2f tx/s · p50 %.0f ms · p95 %.0f ms · μπλοκ %d (%.1f tx/μπλοκ)%s\n",
			tp.OfferedTPS, tp.AchievedTPS, p.Legs["total"].P50, p.Legs["total"].P95,
			tp.BlocksObserved, tp.TxPerBlockMean, saturationMark(tp))
	}
	return finish(run, c.outDir("m2-throughput"), raw)
}

func saturationMark(tp bench.Throughput) string {
	switch {
	case tp.ClientSaturated:
		return "  ⚠ ΠΕΛΑΤΗΣ ΚΟΡΕΣΜΕΝΟΣ"
	case tp.MissedTicks > 0:
		return "  ← κορεσμός δικτύου"
	default:
		return ""
	}
}

// ── MVCC (παγίδα 4) ─────────────────────────────────────────────────────────

func cmdMVCC(ctx context.Context, args []string) error {
	var n, concurrency int
	c, err := newCommon("mvcc", args, func(fs *flag.FlagSet) {
		fs.IntVar(&n, "n", 64, "συνολικές προσπάθειες στο ΙΔΙΟ κλειδί")
		fs.IntVar(&concurrency, "concurrency", 16, "ταυτόχρονα νήματα")
	})
	if err != nil {
		return err
	}
	spec, err := bench.Spec("write-contended")
	if err != nil {
		return err
	}
	if err := c.guardMutating(spec); err != nil {
		return err
	}
	c.header("ΣΥΓΚΡΟΥΣΗ MVCC ΥΠΟ ΤΑΥΤΟΧΡΟΝΙΑ")
	fmt.Println("   Αναμενόμενο: ΜΙΑ έγκυρη δέσμευση· οι υπόλοιπες MVCC_READ_CONFLICT ή")
	fmt.Println("   απόρριψη στην προσυπογραφή («already registered»). Και τα δύο είναι ΟΡΘΑ.")
	fmt.Println()

	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)

	r, err := bench.NewRunner(conns, spec, bench.BuildCtx{RunID: c.runID})
	if err != nil {
		return err
	}
	fmt.Printf("▸ %d προσπάθειες, ταυτοχρονία %d …\n", n, concurrency)
	samples := r.Concurrent(ctx, n, concurrency, nil)

	run := bench.NewRun("mvcc-contention", c.label, c.env, map[string]any{
		"runId": c.runID, "n": n, "concurrency": concurrency,
		"key": fmt.Sprintf("FARMER::%s-%s-000000", bench.BenchIDPrefix, c.runID),
	})
	p := run.AddPoint("write-contended", map[string]any{"concurrency": concurrency}, samples, 0)
	p.Notes = append(p.Notes,
		"Η απόρριψη υπό σύγκρουση ΔΕΝ είναι αστοχία επίδοσης: είναι η εγγύηση σειριοποιησιμότητας του Fabric.")
	printPoint(p)
	return finish(run, c.outDir("mvcc-contention"), samples)
}

// couchIndexesPackaged — ΠΟΙΑ ευρετήρια CouchDB θα ταξιδέψουν με το chaincode,
// διαβασμένα από τον δίσκο τη στιγμή της μέτρησης.
//
// Αντικαθιστά ένα hardcoded string που ΔΗΛΩΝΕ ότι υπάρχουν ευρετήρια. Το string
// γράφτηκε με το χέρι μία φορά (19-08) και από εκεί και πέρα ταξίδεψε αναλλοίωτο
// σε ΚΑΘΕ αρχείο αποτελεσμάτων — και σε όσα έτρεξαν χωρίς ευρετήρια. Το Μ-6
// συγκρίνει ακριβώς αυτές τις δύο καταστάσεις, οπότε ένα πεδίο που δεν τις
// ξεχωρίζει είναι χειρότερο από κανένα: δίνει ψευδή βεβαιότητα σε λάθος
// σύγκριση (docs/29 §5.1, το «πριν/μετά» που δεν συγκρίνεται).
//
// Μετρά ό,τι ΠΑΚΕΤΑΡΕΤΑΙ, όχι ό,τι έχει φορτώσει η CouchDB: το δεύτερο θέλει
// credentials που ο μετρητής δεν έχει και δεν πρέπει να αποκτήσει. Η επαλήθευση
// ότι το ευρετήριο ΧΡΗΣΙΜΟΠΟΙΕΙΤΑΙ γίνεται χωριστά, με _explain.
func couchIndexesPackaged(deployDir string) []string {
	root := filepath.Dir(deployDir)
	matches, err := filepath.Glob(filepath.Join(
		root, "chaincodes", "*", "META-INF", "statedb", "couchdb", "indexes", "*.json"))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		rel, relErr := filepath.Rel(root, m)
		if relErr != nil {
			rel = m
		}
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

// ── Μ-6 · scale ─────────────────────────────────────────────────────────────

func cmdScale(ctx context.Context, args []string) error {
	var (
		n        int
		warmup   int
		sizesArg string
	)
	var queryPlan string
	c, err := newCommon("scale", args, func(fs *flag.FlagSet) {
		fs.StringVar(&queryPlan, "query-plan", "",
			"τι απάντησε το CouchDB _explain για το rich query, π.χ. json:indexDocType ή special:_all_docs")
		fs.IntVar(&n, "n", 40, "δείγματα ανά μέγεθος κατάστασης")
		fs.IntVar(&warmup, "warmup", 3, "δείγματα προθέρμανσης")
		fs.StringVar(&sizesArg, "sizes", "", "ΔΗΛΩΜΕΝΑ μεγέθη κατάστασης (μόνο ετικέτα· η σπορά γίνεται με `bench seed`)")
	})
	if err != nil {
		return err
	}
	c.header("Μ-6 · ΚΛΙΜΑΚΩΣΗ ΚΑΤΑΣΤΑΣΗΣ ΚΑΙ ΚΟΣΤΟΣ ΕΡΩΤΗΜΑΤΩΝ")
	fmt.Println("   Το μέγεθος κατάστασης ΔΕΝ μαντεύεται: δηλώνεται με --sizes και σπέρνεται")
	fmt.Println("   με `bench seed`. Μια καμπύλη κλιμάκωσης με αδήλωτο μέγεθος δεν σημαίνει τίποτα.")
	fmt.Println()

	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)

	base, err := c.buildCtx(ctx, conns[0])
	if err != nil {
		return err
	}

	stateSize := sizesArg
	if stateSize == "" {
		stateSize = "unknown"
	}
	// ΔΥΟ ΔΙΑΦΟΡΕΤΙΚΑ ΠΡΑΓΜΑΤΑ, ΚΑΙ Η ΣΥΓΧΥΣΗ ΤΟΥΣ ΕΙΝΑΙ ΑΚΡΙΒΩΣ ΤΟ ΣΦΑΛΜΑ ΤΟΥ Μ-6.
	//
	//   couchdbIndexesInPackage — τι ΘΑ έστηνε ο peer με βάση τα αρχεία του δίσκου.
	//   couchdbQueryPlan        — τι ΟΝΤΩΣ έκανε η βάση, από το _explain.
	//
	// Δεν ταυτίζονται. Ένα ευρετήριο μπορεί να λείπει από τη βάση ενώ το αρχείο
	// είναι στη θέση του (σβήστηκε το design doc), και το αντίστροφο (το αρχείο
	// έφυγε αλλά το design doc έμεινε φορτωμένο από προηγούμενο install). Το Μ-6
	// συγκρίνει ακριβώς αυτές τις δύο καταστάσεις, οπότε το αρχείο αποτελεσμάτων
	// πρέπει να κρατά ΚΑΙ ΤΑ ΔΥΟ — αλλιώς οι δύο εκτελέσεις γίνονται αξεχώριστες.
	//
	// Το query plan δηλώνεται με --query-plan αντί να ανιχνεύεται: η ανίχνευση θα
	// απαιτούσε διαπιστευτήρια CouchDB, που ο μετρητής δεν έχει και δεν πρέπει να
	// αποκτήσει — μιλά στο δίκτυο ΜΟΝΟ ως πελάτης Fabric.
	idx := couchIndexesPackaged(c.topo.DeployDir)
	if queryPlan == "" {
		queryPlan = "ΑΔΗΛΩΤΟ"
	}
	caveat := fmt.Sprintf(
		"Ευρετήρια στα αρχεία του chaincode: %d (από τον δίσκο). Πλάνο εκτέλεσης "+
			"του rich query στη ΒΑΣΗ: %s (από _explain, δηλωμένο με --query-plan). "+
			"Τα δύο ΔΕΝ ταυτίζονται και πρέπει να διαβάζονται μαζί.",
		len(idx), queryPlan)
	run := bench.NewRun("m6-scale", c.label, c.env, map[string]any{
		"runId": c.runID, "n": n, "warmup": warmup, "declaredStateSize": stateSize,
		"couchdbIndexesInPackage": len(idx),
		"couchdbIndexFiles":       idx,
		"couchdbQueryPlan":        queryPlan,
		"caveat":                  caveat,
	})
	var raw []bench.Sample

	// ΤΟ `rich-query-all` ΕΙΝΑΙ ΥΠΟΧΡΕΩΤΙΚΟ ΕΔΩ, ΚΑΙ ΕΛΕΙΠΕ.
	//
	// Το Μ-6 ρωτά αν το κόστος των πλούσιων ερωτημάτων μεγαλώνει με το μέγεθος
	// της κατάστασης. Η κατάσταση μεγαλώνει με `bench seed`, που γράφει ΑΓΡΟΤΕΣ
	// — δηλαδή στη βάση κατάστασης του ENTITLEMENT chaincode.
	//
	// Το `rich-query` όμως τρέχει στο SUBSIDY chaincode (AuditContract), που έχει
	// ΔΙΚΗ του βάση κατάστασης: όσους αγρότες κι αν σπείρουμε, η καμπύλη του
	// μένει επίπεδη. Με μόνο αυτό στη λίστα, το Μ-6 θα «απεδείκνυε» ότι τα
	// πλούσια ερωτήματα ΔΕΝ κλιμακώνονται — ψευδώς αρνητικό ακριβώς στο εύρημα
	// που το πείραμα υπάρχει για να δείξει.
	//
	// Το `rich-query-all` (EntitlementQueryContract:QueryEntitlementRequests)
	// σαρώνει ΤΗΝ ΙΔΙΑ βάση που μεγαλώνει η σπορά — χωρίς ευρετήριο, το CouchDB
	// διαβάζει ΚΑΘΕ έγγραφο, άρα και τους σπαρμένους αγρότες. Εκεί ζει η καμπύλη.
	for _, name := range []string{"read-farmer", "rich-query", "rich-query-all", "read-entitlements"} {
		spec, err := bench.Spec(name)
		if err != nil {
			return err
		}
		r, err := bench.NewRunner(conns, spec, base)
		if err != nil {
			return err
		}
		fmt.Printf("▸ %-18s n=%d …", name, n)
		s := r.Sequential(ctx, warmup+n, nil)
		raw = append(raw, s...)
		p := run.AddPoint(name, map[string]any{"stateSize": stateSize}, s, warmup)
		printPoint(p)
	}
	return finish(run, c.outDir("m6-scale"), raw)
}

// ── seed ────────────────────────────────────────────────────────────────────

func cmdSeed(ctx context.Context, args []string) error {
	var count, concurrency int
	c, err := newCommon("seed", args, func(fs *flag.FlagSet) {
		fs.IntVar(&count, "count", 1000, "πόσες συνθετικές εγγραφές αγροτών")
		fs.IntVar(&concurrency, "concurrency", 16, "ταυτόχρονα νήματα")
	})
	if err != nil {
		return err
	}
	spec, err := bench.Spec("write-farmer")
	if err != nil {
		return err
	}
	if err := c.guardMutating(spec); err != nil {
		return err
	}
	c.header("ΣΠΟΡΑ ΣΥΝΘΕΤΙΚΗΣ ΚΑΤΑΣΤΑΣΗΣ (για το Μ-6)")
	fmt.Printf("   %d εγγραφές με πρόθεμα %s-%s-*  ·  ΜΟΝΙΜΕΣ στο καθολικό\n\n", count, bench.BenchIDPrefix, c.runID)

	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)

	r, err := bench.NewRunner(conns, spec, bench.BuildCtx{RunID: c.runID})
	if err != nil {
		return err
	}
	start := time.Now()
	var done int64
	samples := r.Concurrent(ctx, count, concurrency, func(bench.Sample) {
		done++
		if done%200 == 0 {
			fmt.Printf("   %d/%d (%.0f/s)\n", done, count, float64(done)/time.Since(start).Seconds())
		}
	})
	ok := 0
	for _, s := range samples {
		if s.OK {
			ok++
		}
	}
	fmt.Printf("\n✓ %d/%d εγγραφές σε %s (%.1f/s)\n", ok, count, time.Since(start).Round(time.Second),
		float64(ok)/time.Since(start).Seconds())
	if ok < count {
		fmt.Printf("  ⚠ %d απέτυχαν — δες το CSV για κωδικούς\n", count-ok)
	}

	run := bench.NewRun("seed", c.label, c.env, map[string]any{"runId": c.runID, "count": count, "concurrency": concurrency})
	run.AddPoint("write-farmer", map[string]any{"count": count}, samples, 0)
	return finish(run, c.outDir("m6-scale"), samples)
}

// ── govern — η απάντηση του ΕΕ-1 από το ζωντανό κανάλι ──────────────────────

func cmdGovern(ctx context.Context, args []string) error {
	var (
		assert  bool
		jsonOut bool
	)
	c, err := newCommon("govern", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&assert, "assert", false, "αποτυχία (exit 1) αν παραβιάζεται αναλλοίωτο του ΕΕ-1")
		fs.BoolVar(&jsonOut, "json", false, "μόνο JSON στο stdout")
	})
	if err != nil {
		return err
	}
	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)

	g, err := conns[0].FetchGovernance(ctx)
	if err != nil {
		return err
	}
	if jsonOut {
		b, _ := json.MarshalIndent(g, "", "  ") //nolint:errcheck
		fmt.Println(string(b))
		return nil
	}

	c.header("ΕΕ-1 · ΔΙΑΚΥΒΕΡΝΗΣΗ ΤΟΥ ΚΑΝΑΛΙΟΥ (από το ζωντανό config block)")
	fmt.Printf("   config block            #%d\n", g.ConfigBlock)
	fmt.Printf("   φορείς εφαρμογής        %d → %s\n", len(g.ApplicationOrgs), strings.Join(g.ApplicationOrgs, ", "))
	fmt.Printf("   φορείς διάταξης         %d → %s\n", len(g.OrdererOrgs), strings.Join(g.OrdererOrgs, ", "))
	fmt.Printf("   συναίνεση               %s · BatchTimeout %s · MaxMessageCount %d\n",
		g.ConsensusType, g.BatchTimeout, g.MaxMessageCount)
	fmt.Printf("   consenters              %d\n", len(g.Consenters))
	for _, cs := range g.Consenters {
		fmt.Printf("     #%d %-24s %s\n", cs.ID, fmt.Sprintf("%s:%d", cs.Host, cs.Port), cs.MSPID)
	}
	fmt.Println("   πολιτικές:")
	keys := make([]string, 0, len(g.Policies))
	for k := range g.Policies {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("     %-42s %s\n", k, g.Policies[k])
	}

	// ── ΤΑ ΑΝΑΛΛΟΙΩΤΑ ΤΟΥ ΕΕ-1 ───────────────────────────────────────────────
	//
	// «Χωρίς κεντρικό σημείο ελέγχου» σημαίνει τέσσερα ελέγξιμα πράγματα, και
	// κανένα από αυτά δεν είναι θέμα γνώμης.
	fmt.Println()
	fails := 0
	check := func(name, want, got string, pass bool) {
		if pass {
			fmt.Printf("   ✓ %-46s %s\n", name, got)
			return
		}
		fails++
		fmt.Printf("   ✗ %-46s %s  (αναμενόταν: %s)\n", name, got, want)
	}

	// 1. Καμία διαμόρφωση χωρίς πλειοψηφία — ούτε του καναλιού, ούτε της εφαρμογής.
	for _, p := range []string{"/Channel/Admins", "/Channel/Application/Admins", "/Channel/Orderer/Admins"} {
		v := g.Policies[p]
		check("πλειοψηφία για αλλαγή διαμόρφωσης "+p, "ImplicitMeta MAJORITY Admins",
			orDash(v), strings.HasPrefix(v, "ImplicitMeta MAJORITY"))
	}
	// 2. Κανένας φορέας δεν δεσμεύει chaincode μόνος του.
	v := g.Policies["/Channel/Application/LifecycleEndorsement"]
	check("πλειοψηφία για δέσμευση chaincode", "ImplicitMeta MAJORITY Endorsement",
		orDash(v), strings.HasPrefix(v, "ImplicitMeta MAJORITY"))

	// 3. Η διάταξη μοιράζεται σε ≥4 ΑΝΕΞΑΡΤΗΤΟΥΣ φορείς (f=1 απαιτεί n≥4).
	msps := map[string]bool{}
	for _, cs := range g.Consenters {
		if cs.MSPID != "" {
			msps[cs.MSPID] = true
		}
	}
	distinct := len(msps)
	if distinct == 0 {
		distinct = len(g.OrdererOrgs) // Raft: οι consenters δεν φέρουν MSPID
	}
	check("ανεξάρτητοι φορείς διάταξης ≥ 4", "≥4",
		fmt.Sprintf("%d", distinct), distinct >= 4)

	// 4. Κανένας φορέας δεν έχει >1 consenter — αλλιώς ελέγχει δυσανάλογο μερίδιο.
	perMSP := map[string]int{}
	maxShare := 0
	for _, cs := range g.Consenters {
		perMSP[cs.MSPID]++
		if perMSP[cs.MSPID] > maxShare {
			maxShare = perMSP[cs.MSPID]
		}
	}
	if len(g.Consenters) > 0 {
		check("κανένας φορέας με >1 consenter", "1",
			fmt.Sprintf("μέγιστο %d", maxShare), maxShare <= 1)
	}

	f := (distinct - 1) / 3
	fmt.Printf("\n   βυζαντινή ανοχή f = ⌊(%d−1)/3⌋ = %d  ·  ένας κακόβουλος φορέας δεν αρκεί\n", distinct, f)
	if f == 1 {
		fmt.Printf("   ⚠ ΟΡΙΑΚΗ ΔΙΑΜΟΡΦΩΣΗ: 4 consenters είναι το ΕΛΑΧΙΣΤΟ για f=1 (§5.4)\n")
	}

	if assert && fails > 0 {
		return fmt.Errorf("%d αναλλοίωτα του ΕΕ-1 ΔΕΝ ισχύουν στο ζωντανό κανάλι", fails)
	}
	return nil
}

// ── height / watch — τα όργανα του Μ-4 ──────────────────────────────────────

func cmdHeight(ctx context.Context, args []string) error {
	c, err := newCommon("height", args, nil)
	if err != nil {
		return err
	}
	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	info, err := conns[0].ChainHeight(callCtx)
	if err != nil {
		return err
	}
	fmt.Println(info.Height)
	return nil
}

// cmdWatch γράφει CSV με ένα δείγμα ύψους ανά interval, μέχρι SIGINT.
//
// Είναι το χρονόμετρο του πειράματος βλάβης: το σενάριο resilience/ το ξεκινά
// ΠΡΙΝ σκοτώσει τον κόμβο και το σταματά ΜΕΤΑ την αποκατάσταση· η διάρκεια της
// ακινησίας βγαίνει από τα ίδια τα δείγματα, όχι από εκτίμηση.
func cmdWatch(ctx context.Context, args []string) error {
	var (
		intervalArg string
		outFile     string
		quiet       bool
	)
	c, err := newCommon("watch", args, func(fs *flag.FlagSet) {
		fs.StringVar(&intervalArg, "interval", "1s", "βήμα δειγματοληψίας")
		fs.StringVar(&outFile, "csv", "", "αρχείο CSV (κενό = stdout)")
		fs.BoolVar(&quiet, "quiet", false, "χωρίς επικεφαλίδα στο τερματικό")
	})
	if err != nil {
		return err
	}
	interval, err := time.ParseDuration(intervalArg)
	if err != nil {
		return fmt.Errorf("--interval: %w", err)
	}
	conns, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll(conns)

	out := os.Stdout
	if outFile != "" {
		f, err := os.Create(outFile) // #nosec G304 -- μονοπάτι από τον χειριστή
		if err != nil {
			return err
		}
		defer f.Close() //nolint:errcheck
		out = f
	}
	fmt.Fprintln(out, "at,unixMs,height,delta,latencyMs,err")
	if !quiet {
		fmt.Fprintf(os.Stderr, "▸ παρακολούθηση ύψους κάθε %s (Ctrl-C για τερματισμό)\n", interval)
	}
	conns[0].WatchHeight(ctx, interval, func(s bench.HeightSample) {
		fmt.Fprintf(out, "%s,%d,%d,%d,%.1f,%s\n",
			s.At.UTC().Format(time.RFC3339Nano), s.At.UnixMilli(), s.Height, s.Delta, s.LatencyMS,
			strings.ReplaceAll(s.Err, ",", ";"))
		_ = out.Sync() // κάθε γραμμή πρέπει να είναι στον δίσκο ΤΩΡΑ: το σενάριο
		// βλάβης διαβάζει αυτό το αρχείο ενώ γράφεται.
	})
	return nil
}

// ── κοινά ───────────────────────────────────────────────────────────────────

func printPoint(p *bench.Point) {
	tot := p.Legs["total"]
	fmt.Printf("\r   %-18s n=%-4d ok=%-4d  p50 %8.1f  p95 %8.1f  ms   [endorse %.1f · broadcast %.1f · commit %.1f]\n",
		p.Name, p.N, p.OK, tot.P50, tot.P95,
		p.Legs["endorse"].P50, p.Legs["broadcast"].P50, p.Legs["commit"].P50)
	if p.Failed > 0 {
		fmt.Printf("      αποτυχίες %d → %v\n", p.Failed, p.ByStatus)
	}
}

func finish(run *bench.Run, outDir string, raw []bench.Sample) error {
	jsonPath, csvPath, err := run.Write(outDir, raw)
	if err != nil {
		return fmt.Errorf("γράψιμο αποτελεσμάτων: %w", err)
	}
	fmt.Printf("\n✓ αρχείο αλήθειας  %s\n", jsonPath)
	fmt.Printf("  ωμά δεδομένα     %s\n", csvPath)
	return nil
}

func closeAll(conns []*bench.Conn) {
	for _, c := range conns {
		c.Close()
	}
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
