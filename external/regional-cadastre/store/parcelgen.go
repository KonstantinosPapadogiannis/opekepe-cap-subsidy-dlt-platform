package store

import (
	"hash/fnv"
	"math"
)

// parcelgen deterministically synthesizes the individual parcels that make up a
// farmer's holding, from the aggregate figures a LandRecord carries. This is the
// Regional κτηματολόγιο's per-parcel truth: a real registry stores each αγροτεμάχιο
// separately (its own δήμος, land category, geometry and area), not a lump sum.
// The generator is a pure function of the ΑΦΜ + region, so seeding is stable and
// idempotent, and the per-parcel areas sum EXACTLY to the holding totals.

// genParcel is one synthesized parcel before it is written to either view.
type genParcel struct {
	ParcelID     string
	Municipality string
	LandCategory string
	EligibleHa   float64
	DeclaredHa   float64
	ValidatedHa  float64
	Coordinates  [][]float64
}

// regionInfo pins a region code to a real centroid (lon, lat) and the δήμοι that
// belong to it, so a generated parcel sits on plausible Greek ground.
type regionInfo struct {
	lon, lat       float64
	municipalities []string
}

// Region codes match deploy/scripts/gen-external.sh REGIONS.
var regionCatalog = map[string]regionInfo{
	"LA": {22.42, 39.64, []string{"Δήμος Λαρισαίων", "Δήμος Τυρνάβου", "Δήμος Φαρσάλων", "Δήμος Ελασσόνας"}},
	"KI": {22.87, 40.99, []string{"Δήμος Κιλκίς", "Δήμος Παιονίας"}},
	"TR": {21.77, 39.56, []string{"Δήμος Τρικκαίων", "Δήμος Καλαμπάκας", "Δήμος Φαρκαδόνας", "Δήμος Πύλης"}},
	"SE": {23.55, 41.09, []string{"Δήμος Σερρών", "Δήμος Ηράκλειας", "Δήμος Βισαλτίας"}},
	"DR": {24.15, 41.15, []string{"Δήμος Δράμας", "Δήμος Δοξάτου", "Δήμος Προσοτσάνης"}},
	"KA": {21.92, 39.36, []string{"Δήμος Καρδίτσας", "Δήμος Παλαμά", "Δήμος Σοφάδων", "Δήμος Μουζακίου"}},
	"IO": {20.85, 39.67, []string{"Δήμος Ιωαννιτών", "Δήμος Ζίτσας", "Δήμος Δωδώνης"}},
	"HE": {25.14, 35.34, []string{"Δήμος Ηρακλείου", "Δήμος Μαλεβιζίου", "Δήμος Χερσονήσου", "Δήμος Φαιστού"}},
	"ME": {22.11, 37.04, []string{"Δήμος Καλαμάτας", "Δήμος Μεσσήνης", "Δήμος Τριφυλίας"}},
	"AC": {21.73, 38.25, []string{"Δήμος Πατρέων", "Δήμος Αιγιαλείας", "Δήμος Δυτικής Αχαΐας"}},
	"EU": {23.60, 38.46, []string{"Δήμος Χαλκιδέων", "Δήμος Διρφύων-Μεσσαπίων", "Δήμος Κύμης-Αλιβερίου"}},
	"PE": {22.11, 40.85, []string{"Δήμος Έδεσσας", "Δήμος Σκύδρας", "Δήμος Πέλλας", "Δήμος Αλμωπίας"}},
	"FL": {21.41, 40.78, []string{"Δήμος Φλώρινας", "Δήμος Αμυνταίου"}},
	"GR": {21.43, 40.08, []string{"Δήμος Γρεβενών", "Δήμος Δεσκάτης"}},
	"RO": {25.40, 41.12, []string{"Δήμος Κομοτηνής", "Δήμος Μαρωνείας-Σαπών"}},
}

// A spread of land categories so a multi-parcel holding looks like a real one
// (mixed uses) rather than N identical rows; the record's own category anchors
// the first parcel.
var landCategoryCycle = []string{"ARABLE_RAINFED", "ARABLE_IRRIGATED", "PERMANENT_CROP", "PASTURE"}

// idxMod returns a NON-NEGATIVE index into a slice of length n. Go's % keeps the
// sign of the dividend, and int(seed) can be negative (uint64→int with the high
// bit set), so a bare v%n can go negative and panic on indexing.
func idxMod(v, n int) int {
	if n <= 0 {
		return 0
	}
	return ((v % n) + n) % n
}

// regionFromParcelID pulls the region code out of a "GR_{reg}_..." parcel id,
// falling back to a stable default when absent/misshaped.
func regionFromParcelID(parcelID string) string {
	// GR_TR_1234_0567_001 → TR
	if len(parcelID) >= 6 && parcelID[:3] == "GR_" {
		rest := parcelID[3:]
		for i := 0; i < len(rest); i++ {
			if rest[i] == '_' {
				if code := rest[:i]; regionCatalog[code].municipalities != nil {
					return code
				}
				break
			}
		}
	}
	return "LA"
}

// generateParcels splits a holding into r.ParcelCount deterministic parcels whose
// per-parcel hectares sum exactly to the holding's eligible/declared/validated
// totals.
func generateParcels(r LandRecord) []genParcel {
	n := r.ParcelCount
	if n < 1 {
		n = 1
	}
	info, ok := regionCatalog[r.Region]
	if !ok {
		info = regionCatalog["LA"]
	}

	seed := fnvHash(r.AFM)
	weights := splitWeights(seed, n)
	elig := splitAmount(r.EligibleHa, weights)
	decl := splitAmount(r.DeclaredHa, weights)
	valid := splitAmount(r.ValidatedHa, weights)

	// Stable base for the parcel-id block/plot numbers, derived from the record's
	// own parcel id when present so re-provisioning keeps the same identifiers.
	baseBlock := 1000 + int(seed%9000)
	basePlot := 1 + int((seed>>16)%999)

	out := make([]genParcel, n)
	for i := 0; i < n; i++ {
		muni := info.municipalities[idxMod(int(seed)+i, len(info.municipalities))] // #nosec G115 -- seed is a deterministic FNV hash of the ΑΦΜ (demo-data generator), not attacker input; idxMod wraps any sign flip back into range
		cat := r.LandCategory
		if i > 0 {
			cat = landCategoryCycle[idxMod(int(seed>>uint(i))+i, len(landCategoryCycle))] // #nosec G115 -- same deterministic seed, idxMod wraps
		}
		block := (baseBlock + i*137) % 10000
		plot := (basePlot + i*61) % 1000
		out[i] = genParcel{
			ParcelID:     formatParcelID(r.Region, block, plot, i+1),
			Municipality: muni,
			LandCategory: cat,
			EligibleHa:   elig[i],
			DeclaredHa:   decl[i],
			ValidatedHa:  valid[i],
			Coordinates:  polygon(info.lon, info.lat, seed, i),
		}
	}
	return out
}

// formatParcelID renders GR_{reg}_{block:04d}_{plot:04d}_{seq:03d}.
func formatParcelID(reg string, block, plot, seq int) string {
	if reg == "" {
		reg = "LA"
	}
	return "GR_" + reg + "_" + pad(block, 4) + "_" + pad(plot, 4) + "_" + pad(seq, 3)
}

func pad(v, width int) string {
	s := itoa(v)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// splitWeights returns n positive weights that sum to 1, deterministic in seed.
// Weights vary enough that parcels differ in size but none is degenerate.
func splitWeights(seed uint64, n int) []float64 {
	w := make([]float64, n)
	var total float64
	x := seed | 1
	for i := 0; i < n; i++ {
		x = x*6364136223846793005 + 1442695040888963407 // LCG step
		frac := float64((x>>33)%1000)/1000.0 + 0.5      // 0.5 … 1.5
		w[i] = frac
		total += frac
	}
	for i := range w {
		w[i] /= total
	}
	return w
}

// splitAmount distributes total across the given weights, rounding each share to
// 2 decimals and giving the final parcel the remainder so the sum is exact.
func splitAmount(total float64, weights []float64) []float64 {
	out := make([]float64, len(weights))
	var acc float64
	for i := 0; i < len(weights)-1; i++ {
		v := round2(total * weights[i])
		out[i] = v
		acc += v
	}
	out[len(weights)-1] = round2(total - acc)
	return out
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// polygon builds a small, irregular 5-vertex ring near (lon,lat), offset per
// parcel index, deterministic in seed — a believable parcel outline the portal
// can normalize into its map viewport.
func polygon(lon, lat float64, seed uint64, idx int) [][]float64 {
	// Nudge each parcel to its own patch of the region (~a few km apart).
	cx := lon + float64(((int(seed>>uint(idx))%7)-3))*0.02 + float64(idx)*0.015   // #nosec G115 -- deterministic seed, not attacker input
	cy := lat + float64(((int(seed>>uint(idx+4))%7)-3))*0.02 - float64(idx)*0.012 // #nosec G115 -- deterministic seed, not attacker input
	const r = 0.012                                                               // ~1.3 km
	x := seed ^ (uint64(idx+1) * 0x9e3779b97f4a7c15)                              // #nosec G115 -- idx is a small non-negative loop index (0..ParcelCount-1), never negative
	pts := make([][]float64, 0, 5)
	for k := 0; k < 5; k++ {
		x = x*6364136223846793005 + 1442695040888963407
		jitter := 0.6 + float64((x>>40)%800)/1000.0 // 0.6 … 1.4
		ang := (2 * math.Pi * float64(k)) / 5.0
		px := cx + r*jitter*math.Cos(ang)
		py := cy + r*jitter*math.Sin(ang)
		pts = append(pts, []float64{round6(px), round6(py)})
	}
	return pts
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func fnvHash(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}
