package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// View selects the entitlement-period view or the annual ΕΑΕ view.
const (
	ViewEntitlement = "ENTITLEMENT"
	ViewSubsidy     = "SUBSIDY"
)

// LandParcel is one verified/validated parcel — the same shape the Regional
// handlers already consume (previously mock.LandParcel).
type LandParcel struct {
	ParcelID        string      `json:"parcelId"`
	EligibleHa      float64     `json:"eligibleHa"`
	DeclaredHa      float64     `json:"declaredHa"`
	ValidatedHa     float64     `json:"validatedHa"`
	LandCategory    string      `json:"landCategory"`
	Municipality    string      `json:"municipality"`
	OverlapDetected bool        `json:"overlapDetected"`
	Coordinates     [][]float64 `json:"coordinates"`
	EligibleSchemes []string    `json:"eligibleSchemes"`
}

// RegionalResult mirrors mock.RegionalResult so the swap is a drop-in.
type RegionalResult struct {
	Found          bool
	Status         string // APPROVED | REJECTED
	RejectionCode  string
	EligibleHa     float64 // entitlement view
	ParcelCount    int
	DeclaredHa     float64 // subsidy view
	ValidatedHa    float64 // subsidy view
	HectareDiffPct float64
	Parcels        []LandParcel
}

// QueryRegionalEntitlement runs the regional land check for the ΚΑΠ-period
// entitlement request.
func (s *Store) QueryRegionalEntitlement(ctx context.Context, afm string) (RegionalResult, error) {
	h, err := s.getHolding(ctx, afm, ViewEntitlement)
	if errors.Is(err, errNoHolding) {
		return RegionalResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_REGIONAL_REGISTRY"}, nil
	}
	if err != nil {
		return RegionalResult{}, err
	}
	parcels, err := s.getParcels(ctx, afm, ViewEntitlement)
	if err != nil {
		return RegionalResult{}, err
	}
	return RegionalResult{
		Found:       true,
		Status:      normStatus(h.status),
		EligibleHa:  h.eligibleHa,
		ParcelCount: h.parcelCount,
		Parcels:     parcels,
	}, nil
}

// QueryRegionalSubsidy runs the regional land check for the annual ΕΑΕ.
func (s *Store) QueryRegionalSubsidy(ctx context.Context, afm string) (RegionalResult, error) {
	h, err := s.getHolding(ctx, afm, ViewSubsidy)
	if errors.Is(err, errNoHolding) {
		return RegionalResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_REGIONAL_REGISTRY"}, nil
	}
	if err != nil {
		return RegionalResult{}, err
	}
	parcels, err := s.getParcels(ctx, afm, ViewSubsidy)
	if err != nil {
		return RegionalResult{}, err
	}
	return RegionalResult{
		Found:          true,
		Status:         normStatus(h.status),
		DeclaredHa:     h.declaredHa,
		ValidatedHa:    h.validatedHa,
		HectareDiffPct: h.diffPct,
		ParcelCount:    len(parcels),
		Parcels:        parcels,
	}, nil
}

// normStatus maps the raw land label to the chaincode VerificationStatus enum:
// anything other than an explicit "REJECTED" means the parcels passed.
func normStatus(s string) string {
	if s == "REJECTED" {
		return "REJECTED"
	}
	return "APPROVED"
}

type holding struct {
	status      string
	rejection   string
	eligibleHa  float64
	declaredHa  float64
	validatedHa float64
	diffPct     float64
	parcelCount int
}

var errNoHolding = errors.New("no holding")

func (s *Store) getHolding(ctx context.Context, afm, view string) (holding, error) {
	var h holding
	err := s.pool.QueryRow(ctx, `
		SELECT status, rejection_code, eligible_ha, declared_ha, validated_ha, diff_pct, parcel_count
		  FROM land_holdings WHERE afm = $1 AND view = $2`, afm, view).
		Scan(&h.status, &h.rejection, &h.eligibleHa, &h.declaredHa, &h.validatedHa, &h.diffPct, &h.parcelCount)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return holding{}, errNoHolding
		}
		return holding{}, err
	}
	return h, nil
}

func (s *Store) getParcels(ctx context.Context, afm, view string) ([]LandParcel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT parcel_id, eligible_ha, declared_ha, validated_ha, land_category, municipality,
		       overlap_detected, eligible_schemes, coordinates
		  FROM land_parcels WHERE afm = $1 AND view = $2 ORDER BY parcel_id`, afm, view)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []LandParcel{}
	for rows.Next() {
		var p LandParcel
		var coords []byte
		if err := rows.Scan(&p.ParcelID, &p.EligibleHa, &p.DeclaredHa, &p.ValidatedHa,
			&p.LandCategory, &p.Municipality, &p.OverlapDetected, &p.EligibleSchemes, &coords); err != nil {
			return nil, err
		}
		if len(coords) > 0 {
			_ = json.Unmarshal(coords, &p.Coordinates)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// RegistryParcel is one parcel of the Regional land registry as the registry
// itself holds it — owner ΑΦΜ included, independent of any single application.
// Both views of the same parcel are merged into one row: ENTITLEMENT carries the
// eligible area of the ΚΑΠ period, SUBSIDY the declared/validated area and the
// certified schemes of the annual ΕΑΕ.
type RegistryParcel struct {
	AFM             string      `json:"afm"`
	ParcelID        string      `json:"parcelId"`
	EligibleHa      float64     `json:"eligibleHa"`
	DeclaredHa      float64     `json:"declaredHa"`
	ValidatedHa     float64     `json:"validatedHa"`
	LandCategory    string      `json:"landCategory"`
	Municipality    string      `json:"municipality"`
	OverlapDetected bool        `json:"overlapDetected"`
	EligibleSchemes []string    `json:"eligibleSchemes"`
	Coordinates     [][]float64 `json:"coordinates"`
	Status          string      `json:"status"` // ΛΠΙΣ: VERIFIED | REJECTED
	Source          string      `json:"source"` // seed | provisioned
	UpdatedAt       string      `json:"updatedAt"`
}

// ListRegistryParcels returns every parcel in the regional registry, newest-owner
// order irrelevant — sorted by ΑΦΜ then parcel so the listing is stable.
//
// The join is anchored on the ENTITLEMENT view because ProvisionLand always writes
// both views together (see below), so anchoring on either finds every parcel; the
// SUBSIDY side is joined for the annual figures and the certified schemes.
func (s *Store) ListRegistryParcels(ctx context.Context) ([]RegistryParcel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.afm, e.parcel_id, e.eligible_ha,
		       COALESCE(u.declared_ha, 0), COALESCE(u.validated_ha, 0),
		       e.land_category, e.municipality,
		       (e.overlap_detected OR COALESCE(u.overlap_detected, false)),
		       COALESCE(u.eligible_schemes, e.eligible_schemes), e.coordinates,
		       COALESCE(h.status, ''), COALESCE(h.source, ''),
		       COALESCE(to_char(h.updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')
		  FROM land_parcels e
		  LEFT JOIN land_parcels u
		         ON u.afm = e.afm AND u.parcel_id = e.parcel_id AND u.view = $2
		  LEFT JOIN land_holdings h
		         ON h.afm = e.afm AND h.view = $2
		 WHERE e.view = $1
		 ORDER BY e.afm, e.parcel_id`, ViewEntitlement, ViewSubsidy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []RegistryParcel{}
	for rows.Next() {
		var p RegistryParcel
		var coords []byte
		if err := rows.Scan(&p.AFM, &p.ParcelID, &p.EligibleHa, &p.DeclaredHa, &p.ValidatedHa,
			&p.LandCategory, &p.Municipality, &p.OverlapDetected, &p.EligibleSchemes, &coords,
			&p.Status, &p.Source, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if len(coords) > 0 {
			_ = json.Unmarshal(coords, &p.Coordinates)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// upsertHolding writes (inserts or updates) a holding summary for one view.
func (s *Store) upsertHolding(ctx context.Context, afm, view string, h holding, source string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO land_holdings
			(afm, view, status, rejection_code, eligible_ha, declared_ha, validated_ha, diff_pct, parcel_count, source, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10, now())
		ON CONFLICT (afm, view) DO UPDATE SET
			status=EXCLUDED.status, rejection_code=EXCLUDED.rejection_code,
			eligible_ha=EXCLUDED.eligible_ha, declared_ha=EXCLUDED.declared_ha,
			validated_ha=EXCLUDED.validated_ha, diff_pct=EXCLUDED.diff_pct,
			parcel_count=EXCLUDED.parcel_count, source=EXCLUDED.source, updated_at=now()`,
		afm, view, h.status, h.rejection, h.eligibleHa, h.declaredHa, h.validatedHa, h.diffPct, h.parcelCount, source)
	return err
}

// deleteParcels removes all parcel rows for a (farmer, view) — used before a
// re-provision so a farmer never accumulates stale parcels across seed runs.
func (s *Store) deleteParcels(ctx context.Context, afm, view string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM land_parcels WHERE afm = $1 AND view = $2`, afm, view)
	return err
}

// upsertParcel writes one parcel row for a view.
func (s *Store) upsertParcel(ctx context.Context, afm, view string, p LandParcel) error {
	coords, _ := json.Marshal(p.Coordinates)
	if len(coords) == 0 {
		coords = []byte("[]")
	}
	schemes := p.EligibleSchemes
	if schemes == nil {
		schemes = []string{}
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO land_parcels
			(afm, view, parcel_id, eligible_ha, declared_ha, validated_ha, land_category, municipality, overlap_detected, eligible_schemes, coordinates)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)
		ON CONFLICT (afm, view, parcel_id) DO UPDATE SET
			eligible_ha=EXCLUDED.eligible_ha, declared_ha=EXCLUDED.declared_ha,
			validated_ha=EXCLUDED.validated_ha, land_category=EXCLUDED.land_category,
			municipality=EXCLUDED.municipality,
			overlap_detected=EXCLUDED.overlap_detected, eligible_schemes=EXCLUDED.eligible_schemes,
			coordinates=EXCLUDED.coordinates`,
		afm, view, p.ParcelID, p.EligibleHa, p.DeclaredHa, p.ValidatedHa,
		p.LandCategory, p.Municipality, p.OverlapDetected, schemes, string(coords))
	return err
}

// LandRecord is the provisioning payload for a farmer's regional land data. One
// description sets both views (enough for a newly-onboarded farmer to pass the
// regional check); a single parcel carries the total area.
type LandRecord struct {
	AFM          string   `json:"afm"`
	EligibleHa   float64  `json:"eligibleHa"`  // entitlement total (also default subsidy area)
	DeclaredHa   float64  `json:"declaredHa"`  // subsidy declared (defaults to eligibleHa)
	ValidatedHa  float64  `json:"validatedHa"` // subsidy validated (defaults to eligibleHa)
	DiffPct      float64  `json:"diffPct"`
	LandCategory string   `json:"landCategory"`
	Schemes      []string `json:"schemes"`
	ParcelID     string   `json:"parcelId"`
	ParcelCount  int      `json:"parcelCount"` // πόσα αγροτεμάχια συνθέτουν την εκμετάλλευση (default 1)
	Region       string   `json:"region"`      // κωδικός περιφέρειας (π.χ. "TR") → δήμος + συντεταγμένες
}

// ProvisionLand writes both views for a farmer. A holding is split into
// ParcelCount individual parcels (the real κτηματολόγιο shape): each carries its
// own δήμος, land category, coordinates and a proportional share of the hectares,
// so the farmer portal can render the EXACT parcels a farmer holds instead of a
// synthetic placeholder. The per-parcel hectare shares sum EXACTLY to the totals
// (last parcel absorbs the rounding remainder) so the downstream penalty math is
// unchanged. Generation is deterministic in the ΑΦΜ — re-provisioning is stable.
func (s *Store) ProvisionLand(ctx context.Context, r LandRecord, source string) error {
	r.AFM = strings.TrimSpace(r.AFM)
	if r.AFM == "" {
		return errors.New("afm is required")
	}
	if r.DeclaredHa == 0 {
		r.DeclaredHa = r.EligibleHa
	}
	if r.ValidatedHa == 0 {
		r.ValidatedHa = r.EligibleHa
	}
	if r.LandCategory == "" {
		r.LandCategory = "ARABLE_RAINFED"
	}
	if r.Schemes == nil {
		r.Schemes = []string{"BISS"}
	}
	if r.ParcelCount < 1 {
		r.ParcelCount = 1
	}
	if r.Region == "" {
		r.Region = regionFromParcelID(r.ParcelID)
	}

	parcels := generateParcels(r)

	// Re-provisioning must not leave stale parcels behind: the generated set can
	// carry different parcel_ids than a previous run (different count/scheme), so
	// clear both views first, then write the fresh set. Otherwise old rows would
	// linger and inflate the parcel count the portal shows.
	if err := s.deleteParcels(ctx, r.AFM, ViewEntitlement); err != nil {
		return err
	}
	if err := s.deleteParcels(ctx, r.AFM, ViewSubsidy); err != nil {
		return err
	}

	// Entitlement view.
	if err := s.upsertHolding(ctx, r.AFM, ViewEntitlement,
		holding{status: "VERIFIED", eligibleHa: r.EligibleHa, parcelCount: len(parcels)}, source); err != nil {
		return err
	}
	for _, p := range parcels {
		if err := s.upsertParcel(ctx, r.AFM, ViewEntitlement, LandParcel{
			ParcelID: p.ParcelID, EligibleHa: p.EligibleHa, LandCategory: p.LandCategory,
			Municipality: p.Municipality, Coordinates: p.Coordinates,
		}); err != nil {
			return err
		}
	}

	// Subsidy view — same parcels, declared/validated shares.
	if err := s.upsertHolding(ctx, r.AFM, ViewSubsidy,
		holding{status: "VERIFIED", declaredHa: r.DeclaredHa, validatedHa: r.ValidatedHa, diffPct: r.DiffPct, parcelCount: len(parcels)}, source); err != nil {
		return err
	}
	for _, p := range parcels {
		if err := s.upsertParcel(ctx, r.AFM, ViewSubsidy, LandParcel{
			ParcelID: p.ParcelID, DeclaredHa: p.DeclaredHa, ValidatedHa: p.ValidatedHa,
			LandCategory: p.LandCategory, Municipality: p.Municipality,
			Coordinates: p.Coordinates, EligibleSchemes: r.Schemes,
		}); err != nil {
			return err
		}
	}
	return nil
}

// seedLandIfEmpty populates the registry once, from the given per-view fixtures.
// A no-op if any holding already exists.
func (s *Store) seedLandIfEmpty(ctx context.Context, holdings []seedHolding) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM land_holdings`).Scan(&n); err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, nil
	}
	for _, sh := range holdings {
		if err := s.upsertHolding(ctx, sh.afm, sh.view, sh.h, "seed"); err != nil {
			return 0, err
		}
		for _, p := range sh.parcels {
			if err := s.upsertParcel(ctx, sh.afm, sh.view, p); err != nil {
				return 0, err
			}
		}
	}
	return len(holdings), nil
}

type seedHolding struct {
	afm     string
	view    string
	h       holding
	parcels []LandParcel
}
