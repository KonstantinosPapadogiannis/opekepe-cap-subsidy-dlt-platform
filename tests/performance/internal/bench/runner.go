package bench

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Runner εκτελεί ένα workload πάνω σε ένα σύνολο συνδέσεων.
//
// Οι συνδέσεις είναι ΠΟΛΛΑΠΛΕΣ επίτηδες: μία gRPC σύνδεση πολυπλέκει τα streams
// της σε ένα HTTP/2 connection, και σε υψηλό ρυθμό αυτό γίνεται το όριο του
// ΠΕΛΑΤΗ. Ένας πελάτης που κορέθηκε μετράει τον εαυτό του (docs/19 §8, παγίδα 3).
type Runner struct {
	conns []*Conn
	spec  TxSpec
	base  BuildCtx
}

// NewRunner φτιάχνει έναν εκτελεστή πάνω σε ήδη ανοιχτές συνδέσεις.
func NewRunner(conns []*Conn, spec TxSpec, base BuildCtx) (*Runner, error) {
	if len(conns) == 0 {
		return nil, fmt.Errorf("καμία σύνδεση")
	}
	return &Runner{conns: conns, spec: spec, base: base}, nil
}

// one εκτελεί ΕΝΑ δείγμα με τη σύνδεση του worker.
func (r *Runner) one(ctx context.Context, worker, seq int) Sample {
	c := r.conns[worker%len(r.conns)]
	bc := r.base
	bc.Seq = seq
	args, transient, endorsers := r.spec.Build(bc)

	if r.spec.Kind == "evaluate" {
		return c.TimedEvaluate(ctx, worker, r.spec.Name, r.spec.Chaincode, r.spec.Fn, args...)
	}
	return c.TimedSubmit(ctx, worker, r.spec.Name, r.spec.Chaincode, r.spec.Fn, transient, endorsers, args...)
}

// Sequential τρέχει n δείγματα ΤΟ ΕΝΑ ΜΕΤΑ ΤΟ ΑΛΛΟ (ταυτοχρονία = 1).
//
// Αυτό είναι το ΑΡΑΙΟ καθεστώς του Μ-1. Εδώ η καθυστέρηση αναμένεται να
// κυριαρχείται από το BatchTimeout (2s): μία μόνη συναλλαγή δεν συμπληρώνει
// ποτέ MaxMessageCount=10, οπότε περιμένει να λήξει ο χρονομετρητής παρτίδας.
// Αν το πείραμα το επιβεβαιώσει, αυτό ΚΑΙ ΜΟΝΟ είναι εύρημα: ο ένοχος της
// καθυστέρησης δεν είναι η βυζαντινή συναίνεση, είναι η ρύθμιση παρτίδας.
func (r *Runner) Sequential(ctx context.Context, n int, onSample func(Sample)) []Sample {
	out := make([]Sample, 0, n)
	for i := 0; i < n; i++ {
		if ctx.Err() != nil {
			break
		}
		s := r.one(ctx, 0, i)
		out = append(out, s)
		if onSample != nil {
			onSample(s)
		}
	}
	return out
}

// Concurrent τρέχει n δείγματα με σταθερή ταυτοχρονία c (κλειστός βρόχος).
//
// Το ΠΥΚΝΟ καθεστώς του Μ-1: αρκετές ταυτόχρονες συναλλαγές ώστε τα μπλοκ να
// γεμίζουν από MaxMessageCount και όχι από BatchTimeout. Χωρίς ΚΑΙ ΤΑ ΔΥΟ
// καθεστώτα το συμπέρασμα για τη συναίνεση θα ήταν λάθος (docs/19 §8, παγίδα 2).
func (r *Runner) Concurrent(ctx context.Context, n, c int, onSample func(Sample)) []Sample {
	if c < 1 {
		c = 1
	}
	var (
		mu   sync.Mutex
		out  = make([]Sample, 0, n)
		next int64
		wg   sync.WaitGroup
	)
	for w := 0; w < c; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for {
				seq := int(atomic.AddInt64(&next, 1)) - 1
				if seq >= n || ctx.Err() != nil {
					return
				}
				s := r.one(ctx, worker, seq)
				mu.Lock()
				out = append(out, s)
				mu.Unlock()
				if onSample != nil {
					onSample(s)
				}
			}
		}(w)
	}
	wg.Wait()
	return out
}

// OpenLoop στέλνει με ΣΤΑΘΕΡΟ προσφερόμενο ρυθμό, ανεξάρτητα από το πόσο αργεί
// το δίκτυο — η μόνη σωστή μέθοδος για καμπύλη κορεσμού.
//
// Ο κλειστός βρόχος (Concurrent) ΔΕΝ μπορεί να βρει σημείο κορεσμού: όταν το
// δίκτυο αργεί, ο πελάτης αυτόματα στέλνει λιγότερο, οπότε η ουρά δεν χτίζεται
// ποτέ και η καθυστέρηση δεν εκρήγνυται — φαινόμενο γνωστό ως coordinated
// omission. Εδώ ο ρυθμός επιβάλλεται από ρολόι.
//
// Το maxInFlight είναι δίχτυ ασφαλείας, όχι ρύθμιση επίδοσης: όταν χτυπηθεί,
// σημαίνει ότι το δίκτυο συσσωρεύει καθυστερημένες συναλλαγές — και ΑΥΤΟ είναι
// το σημείο κορεσμού που ψάχνουμε. Καταγράφεται, δεν κρύβεται.
func (r *Runner) OpenLoop(ctx context.Context, rate float64, duration time.Duration, maxInFlight int, onSample func(Sample)) ([]Sample, Throughput) {
	if rate <= 0 {
		rate = 1
	}
	if maxInFlight < 1 {
		maxInFlight = 1
	}
	interval := time.Duration(float64(time.Second) / rate)

	var (
		mu            sync.Mutex
		out           []Sample
		wg            sync.WaitGroup
		sem           = make(chan struct{}, maxInFlight)
		dispatched    int64
		missed        int64
		maxInFlight64 int64
		inFlight      int64
		seq           int64
	)

	runCtx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()

	start := time.Now()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

dispatchLoop:
	for {
		select {
		case <-runCtx.Done():
			break dispatchLoop
		case <-ticker.C:
			select {
			case sem <- struct{}{}:
			default:
				// Όλες οι θέσεις κατειλημμένες: το δίκτυο δεν προλαβαίνει τον
				// προσφερόμενο ρυθμό. Ο παλμός χάνεται και ΚΑΤΑΓΡΑΦΕΤΑΙ.
				atomic.AddInt64(&missed, 1)
				continue
			}
			cur := atomic.AddInt64(&inFlight, 1)
			for {
				m := atomic.LoadInt64(&maxInFlight64)
				if cur <= m || atomic.CompareAndSwapInt64(&maxInFlight64, m, cur) {
					break
				}
			}
			n := int(atomic.AddInt64(&seq, 1)) - 1
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				defer func() { <-sem; atomic.AddInt64(&inFlight, -1) }()
				// Το context ΔΕΝ είναι το runCtx: μια συναλλαγή που ξεκίνησε πρέπει
				// να ολοκληρωθεί και να μετρηθεί, αλλιώς κόβουμε συστηματικά τις πιο
				// αργές — δηλαδή ακριβώς την ουρά που μας ενδιαφέρει.
				txCtx, txCancel := context.WithTimeout(ctx, 5*time.Minute)
				defer txCancel()
				s := r.one(txCtx, idx%maxInFlight, idx)
				mu.Lock()
				out = append(out, s)
				mu.Unlock()
				if onSample != nil {
					onSample(s)
				}
			}(n)
			atomic.AddInt64(&dispatched, 1)
		}
	}
	wg.Wait()
	elapsed := time.Since(start).Seconds()

	tp := Throughput{
		OfferedTPS:  rate,
		DurationS:   elapsed,
		Workers:     maxInFlight,
		MissedTicks: int(missed),
		MaxInFlight: int(maxInFlight64),
	}
	var ok int
	for _, s := range out {
		if s.OK {
			ok++
		}
	}
	if elapsed > 0 {
		tp.AchievedTPS = float64(ok) / elapsed
		tp.SubmitTPS = float64(len(out)) / elapsed
	}
	// Ο πελάτης θεωρείται κορεσμένος όταν έχασε πάνω από 1% των παλμών ΚΑΙ
	// έφτασε το ταβάνι in-flight: τότε το σημείο δεν μετρά το δίκτυο.
	//
	// ΠΡΟΣΟΧΗ ΣΤΟΝ ΠΑΡΟΝΟΜΑΣΤΗ — Ο ΠΡΟΗΓΟΥΜΕΝΟΣ ΗΤΑΝ ΑΝΑΠΟΔΟΣ.
	//
	// Ο βρόχος αποστολής τρέχει ΑΚΡΙΒΩΣ `duration` (τον κόβει το runCtx). Το
	// `elapsed` όμως μετριέται ΜΕΤΑ το wg.Wait(), δηλαδή περιλαμβάνει και το
	// στράγγισμα των εκκρεμών συναλλαγών. Με `expectedTicks = rate * elapsed`,
	// ΟΣΟ ΠΙΟ ΑΡΓΟ ΕΙΝΑΙ ΤΟ ΔΙΚΤΥΟ τόσο μεγαλώνει ο παρονομαστής και τόσο πιο
	// «κορεσμένος» δηλώνεται ο ΠΕΛΑΤΗΣ — το εργαλείο κατηγορούσε τον εαυτό του
	// για τη βραδύτητα του δικτύου, ακριβώς στα σημεία που μας ενδιαφέρουν.
	// Στην πράξη σήμαινε ⚠ ακόμη και στο 1 tx/s, όπου ο πελάτης είναι ανενεργός.
	//
	// Η σωστή αναφορά είναι το ΠΑΡΑΘΥΡΟ ΑΠΟΣΤΟΛΗΣ, και το σωστό σήμα «δεν
	// πρόλαβα» είναι το `missed` (χαμένος παλμός επειδή ΟΛΕΣ οι θέσεις in-flight
	// ήταν πιασμένες) μαζί με το χτύπημα του ταβανιού — όπως έλεγε εξαρχής το
	// σχόλιο, αλλά δεν έκανε ο κώδικας.
	expectedTicks := rate * duration.Seconds()
	if expectedTicks > 0 {
		lost := float64(missed) / expectedTicks
		atCeiling := maxInFlight64 >= int64(maxInFlight)
		if lost > 0.01 && atCeiling {
			tp.ClientSaturated = true
		}
	}
	tp.BlocksObserved, tp.TxPerBlockMean = blockStats(out)
	return out, tp
}

// blockStats εξάγει από τα ίδια τα δείγματα πόσα διακριτά μπλοκ παρατηρήθηκαν και
// πόσες συναλλαγές έπεσαν κατά μέσο όρο σε καθένα — δωρεάν ένδειξη για το αν το
// BatchTimeout ή το MaxMessageCount καθόρισε το κόψιμο.
func blockStats(samples []Sample) (blocks int, txPerBlock float64) {
	seen := map[uint64]int{}
	for _, s := range samples {
		if s.OK && s.BlockNumber > 0 {
			seen[s.BlockNumber]++
		}
	}
	if len(seen) == 0 {
		return 0, 0
	}
	total := 0
	for _, n := range seen {
		total += n
	}
	return len(seen), float64(total) / float64(len(seen))
}
