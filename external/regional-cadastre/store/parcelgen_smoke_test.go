package store

import (
	"fmt"
	"math"
	"testing"
)

// TestGenerateParcelsNoPanic drives generateParcels across many ΑΦΜ / counts to
// prove no negative-index panic (the [-1]/[-2] bug) and that per-parcel hectares
// sum exactly back to the holding totals.
func TestGenerateParcelsNoPanic(t *testing.T) {
	regions := []string{"LA", "KI", "TR", "SE", "DR", "KA", "IO", "HE", "ME", "AC", "EU", "PE", "FL", "GR", "RO", "", "XX"}
	for base := 900000000; base < 900002000; base++ {
		afm := fmt.Sprintf("%d", base)
		for _, n := range []int{0, 1, 2, 3, 4} {
			r := LandRecord{
				AFM: afm, EligibleHa: 45.2, DeclaredHa: 45.2, ValidatedHa: 45.2,
				LandCategory: "ARABLE_RAINFED", ParcelCount: n,
				Region: regions[base%len(regions)],
			}
			ps := generateParcels(r)
			if len(ps) < 1 {
				t.Fatalf("afm %s n=%d: no parcels", afm, n)
			}
			var e, d, v float64
			for _, p := range ps {
				if p.Municipality == "" || p.ParcelID == "" || len(p.Coordinates) < 3 {
					t.Fatalf("afm %s: malformed parcel %+v", afm, p)
				}
				e += p.EligibleHa
				d += p.DeclaredHa
				v += p.ValidatedHa
			}
			if math.Abs(e-45.2) > 0.001 || math.Abs(d-45.2) > 0.001 || math.Abs(v-45.2) > 0.001 {
				t.Fatalf("afm %s n=%d: sums drift e=%.4f d=%.4f v=%.4f", afm, n, e, d, v)
			}
		}
	}
}
