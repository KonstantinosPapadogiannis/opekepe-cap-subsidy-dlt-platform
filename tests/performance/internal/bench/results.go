package bench

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Run είναι ΤΟ ΑΡΧΕΙΟ ΑΛΗΘΕΙΑΣ μιας εκτέλεσης.
//
// Κανένα νούμερο της έκθεσης δεν γράφεται από αλλού (docs/19 §4). Η δομή
// ακολουθεί σκόπιμα αυτήν που καθιέρωσε η Μ-7 (docs/benchmarks/m7-signing-time/
// data/*-summary.json): environment → meta → αποτελέσματα, ώστε τα δύο σύνολα
// μετρήσεων να διαβάζονται με τον ίδιο τρόπο.
type Run struct {
	Measurement string         `json:"measurement"`
	Label       string         `json:"label"`
	Environment Environment    `json:"environment"`
	Meta        map[string]any `json:"meta"`
	Points      []Point        `json:"points"`
}

// Point είναι ένα σημείο μέτρησης: ένας τύπος συναλλαγής σε μια συνθήκη.
type Point struct {
	Name   string         `json:"name"`
	Params map[string]any `json:"params,omitempty"`

	N        int            `json:"n"`      // δείγματα ΜΕΤΑ την απόρριψη προθέρμανσης
	Warmup   int            `json:"warmup"` // πόσα απορρίφθηκαν
	OK       int            `json:"ok"`
	Failed   int            `json:"failed"`
	ByStatus map[string]int `json:"byStatus"`

	Legs map[string]Summary `json:"legs"` // endorse | broadcast | commit | total

	Throughput *Throughput `json:"throughput,omitempty"`
	Notes      []string    `json:"notes,omitempty"`
}

// Throughput κρατά τα μεγέθη ρυθμαπόδοσης ενός σημείου του Μ-2.
type Throughput struct {
	OfferedTPS  float64 `json:"offeredTps"`  // τι ζητήθηκε
	AchievedTPS float64 `json:"achievedTps"` // τι δεσμεύτηκε ΕΓΚΥΡΑ
	SubmitTPS   float64 `json:"submitTps"`   // τι υποβλήθηκε (έγκυρα + άκυρα)
	DurationS   float64 `json:"durationS"`
	Workers     int     `json:"workers"`

	// ClientSaturated είναι ο έλεγχος της παγίδας 3 (docs/19 §8): αν ο ίδιος ο
	// πελάτης δεν προλάβαινε να στείλει με τον ζητούμενο ρυθμό, τότε ΔΕΝ μετρήθηκε
	// το δίκτυο — μετρήθηκε το εργαλείο, και το σημείο δεν είναι έγκυρο.
	ClientSaturated bool    `json:"clientSaturated"`
	MissedTicks     int     `json:"missedTicks"`
	MaxInFlight     int     `json:"maxInFlight"`
	BlocksObserved  int     `json:"blocksObserved"`
	TxPerBlockMean  float64 `json:"txPerBlockMean"`
}

// NewRun ξεκινά ένα αρχείο αποτελεσμάτων.
func NewRun(measurement, label string, env Environment, meta map[string]any) *Run {
	if meta == nil {
		meta = map[string]any{}
	}
	return &Run{Measurement: measurement, Label: label, Environment: env, Meta: meta}
}

// AddPoint χτίζει ένα Point από ωμά δείγματα, αφαιρώντας την προθέρμανση.
//
// Η προθέρμανση ΔΕΝ είναι διακοσμητική: η πρώτη επίκληση μετά από ανέβασμα
// πληρώνει την εκκίνηση του εμπορευματοκιβωτίου chaincode — τάξεις μεγέθους
// παραπάνω — και καταστρέφει κάθε μέσο όρο (docs/19 §8, παγίδα 1).
func (r *Run) AddPoint(name string, params map[string]any, samples []Sample, warmup int) *Point {
	if warmup > len(samples) {
		warmup = len(samples)
	}
	kept := samples[warmup:]

	p := Point{
		Name:     name,
		Params:   params,
		N:        len(kept),
		Warmup:   warmup,
		ByStatus: StatusBreakdown(kept),
		Legs:     SummarizeSamples(kept),
	}
	for _, s := range kept {
		if s.OK {
			p.OK++
		} else {
			p.Failed++
		}
	}
	r.Points = append(r.Points, p)
	return &r.Points[len(r.Points)-1]
}

// Write γράφει το summary JSON και το ωμό CSV στη σύμβαση της Μ-7:
//
//	<outDir>/data/<label>-<measurement>-summary.json
//	<outDir>/data/<label>-<measurement>-raw.csv
//
// Το ωμό CSV υπάρχει επειδή ένας εξεταστής δικαιούται να ξαναϋπολογίσει μόνος του
// τα εκατοστημόρια. Ένα summary χωρίς τα ωμά δεδομένα είναι ισχυρισμός, όχι μέτρηση.
func (r *Run) Write(outDir string, raw []Sample) (jsonPath, csvPath string, err error) {
	dataDir := filepath.Join(outDir, "data")
	if err = os.MkdirAll(dataDir, 0o755); err != nil {
		return "", "", err
	}
	base := fmt.Sprintf("%s-%s", r.Label, r.Measurement)

	jsonPath = filepath.Join(dataDir, base+"-summary.json")
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", "", err
	}
	if err = os.WriteFile(jsonPath, append(b, '\n'), 0o644); err != nil { // #nosec G306 -- αποτελέσματα μέτρησης, όχι μυστικά
		return "", "", err
	}

	csvPath = filepath.Join(dataDir, base+"-raw.csv")
	f, err := os.Create(csvPath) // #nosec G304
	if err != nil {
		return jsonPath, "", err
	}
	defer f.Close() //nolint:errcheck
	w := csv.NewWriter(f)
	defer w.Flush()
	if err = w.Write([]string{
		"txType", "txId", "startedAt", "worker",
		"endorseMs", "broadcastMs", "commitMs", "totalMs",
		"blockNumber", "status", "ok", "phase", "err",
	}); err != nil {
		return jsonPath, csvPath, err
	}
	for _, s := range raw {
		if err = w.Write([]string{
			s.TxType, s.TxID, s.StartedAt.UTC().Format(time.RFC3339Nano), strconv.Itoa(s.Worker),
			f6(s.EndorseMS), f6(s.BroadcastMS), f6(s.CommitMS), f6(s.TotalMS),
			strconv.FormatUint(s.BlockNumber, 10), s.Status, strconv.FormatBool(s.OK), s.Phase, s.Err,
		}); err != nil {
			return jsonPath, csvPath, err
		}
	}
	return jsonPath, csvPath, nil
}

func f6(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }
