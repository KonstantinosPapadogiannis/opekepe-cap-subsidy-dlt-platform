package bench

import (
	"math"
	"math/rand"
	"sort"
)

// Summary είναι η στατιστική περιγραφή ενός δείγματος καθυστερήσεων (σε ms).
//
// ΓΙΑΤΙ ΤΟΣΑ ΝΟΥΜΕΡΑ: οι κατανομές καθυστέρησης σε κατανεμημένα συστήματα έχουν
// μακριά δεξιά ουρά. Ο μέσος όρος μόνος του κρύβει ακριβώς αυτό που ενδιαφέρει
// (docs/19 §4). Αναφέρουμε διάμεσο ΚΑΙ εκατοστημόρια ΚΑΙ διαστήματα εμπιστοσύνης,
// και τα διαγράμματα παίρνουν ράβδους σφάλματος από εδώ.
type Summary struct {
	N      int     `json:"n"`
	Min    float64 `json:"min"`
	P50    float64 `json:"p50"`
	P90    float64 `json:"p90"`
	P95    float64 `json:"p95"`
	P99    float64 `json:"p99"`
	Max    float64 `json:"max"`
	Mean   float64 `json:"mean"`
	StdDev float64 `json:"stddev"`

	// CI95 του ΜΕΣΟΥ (κανονική προσέγγιση, ±ημιεύρος). Έγκυρο μόνο επειδή
	// n είναι μεγάλο· δηλώνεται ως ημιεύρος για να μπει κατευθείαν σε error bar.
	MeanCI95 float64 `json:"meanCi95"`

	// CI95 της ΔΙΑΜΕΣΟΥ με bootstrap (2.000 αναδειγματοληψίες). Η διάμεσος είναι
	// το νούμερο που αναφέρουμε στο κείμενο· ένα διάστημα εμπιστοσύνης χτισμένο
	// στον μέσο δεν την καλύπτει όταν η κατανομή είναι λοξή, και εδώ ΕΙΝΑΙ λοξή.
	MedianCI95Lo float64 `json:"medianCi95Lo"`
	MedianCI95Hi float64 `json:"medianCi95Hi"`
}

// Summarize υπολογίζει την περιγραφή ενός δείγματος. Το slice ΔΕΝ τροποποιείται.
func Summarize(values []float64) Summary {
	if len(values) == 0 {
		return Summary{}
	}
	v := append([]float64(nil), values...)
	sort.Float64s(v)

	s := Summary{
		N:   len(v),
		Min: v[0],
		Max: v[len(v)-1],
		P50: percentileSorted(v, 50),
		P90: percentileSorted(v, 90),
		P95: percentileSorted(v, 95),
		P99: percentileSorted(v, 99),
	}
	var sum float64
	for _, x := range v {
		sum += x
	}
	s.Mean = sum / float64(len(v))
	if len(v) > 1 {
		var acc float64
		for _, x := range v {
			d := x - s.Mean
			acc += d * d
		}
		s.StdDev = math.Sqrt(acc / float64(len(v)-1))
		s.MeanCI95 = 1.96 * s.StdDev / math.Sqrt(float64(len(v)))
	}
	s.MedianCI95Lo, s.MedianCI95Hi = bootstrapMedianCI(v)
	return s
}

// percentileSorted: γραμμική παρεμβολή σε ΤΑΞΙΝΟΜΗΜΕΝΟ slice (μέθοδος R-7, η
// προεπιλογή σε R/numpy — δηλωμένη ρητά ώστε να είναι αναπαραγώγιμη).
func percentileSorted(sorted []float64, p float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	pos := (p / 100) * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	frac := pos - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

// bootstrapMedianCI: percentile bootstrap 95% για τη διάμεσο.
//
// Ο σπόρος είναι ΣΤΑΘΕΡΟΣ (1) επίτηδες: δύο εκτελέσεις πάνω στα ΙΔΙΑ δεδομένα
// οφείλουν να δώσουν το ΙΔΙΟ διάστημα, αλλιώς το «αρχείο αλήθειας» δεν είναι
// αναπαραγώγιμο. Η τυχαιότητα εδώ είναι μέθοδος υπολογισμού, όχι πείραμα.
func bootstrapMedianCI(sorted []float64) (lo, hi float64) {
	const resamples = 2000
	n := len(sorted)
	if n < 8 {
		// Κάτω από 8 δείγματα ένα bootstrap διάστημα είναι διακοσμητικό.
		med := percentileSorted(sorted, 50)
		return med, med
	}
	rng := rand.New(rand.NewSource(1)) // #nosec G404 -- αναπαραγώγιμη στατιστική, όχι κρυπτογραφία
	medians := make([]float64, resamples)
	buf := make([]float64, n)
	for r := 0; r < resamples; r++ {
		for i := 0; i < n; i++ {
			buf[i] = sorted[rng.Intn(n)]
		}
		sort.Float64s(buf)
		medians[r] = percentileSorted(buf, 50)
	}
	sort.Float64s(medians)
	return percentileSorted(medians, 2.5), percentileSorted(medians, 97.5)
}

// SummarizeSamples γυρίζει τα τέσσερα σκέλη ενός συνόλου δειγμάτων.
// ΜΟΝΟ τα επιτυχημένα δείγματα μπαίνουν στα στατιστικά: μια αποτυχημένη
// συναλλαγή έχει καθυστέρηση, αλλά δεν έχει την ΙΔΙΑ σημασία — μετριέται
// χωριστά, ως ποσοστό και ανά κωδικό.
func SummarizeSamples(samples []Sample) map[string]Summary {
	var endorse, broadcast, commit, total []float64
	for _, s := range samples {
		if !s.OK {
			continue
		}
		endorse = append(endorse, s.EndorseMS)
		broadcast = append(broadcast, s.BroadcastMS)
		commit = append(commit, s.CommitMS)
		total = append(total, s.TotalMS)
	}
	return map[string]Summary{
		"endorse":   Summarize(endorse),
		"broadcast": Summarize(broadcast),
		"commit":    Summarize(commit),
		"total":     Summarize(total),
	}
}

// StatusBreakdown μετρά πόσα δείγματα ανά κωδικό επικύρωσης — εδώ φαίνονται οι
// συγκρούσεις MVCC, που ΔΕΝ είναι αστοχία επίδοσης αλλά ορθή συμπεριφορά.
func StatusBreakdown(samples []Sample) map[string]int {
	out := map[string]int{}
	for _, s := range samples {
		code := s.Status
		if code == "" {
			code = "UNKNOWN"
		}
		out[code]++
	}
	return out
}
