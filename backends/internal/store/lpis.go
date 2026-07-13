package store

import (
	"context"
	"errors"
	"strings"
)

// LPISResult is the final, authoritative land outcome OPEKEPE records on-chain
// after cross-checking the regional data against the national ΛΠΙΣ. It mirrors
// mock.LPISResult so the swap is a drop-in.
type LPISResult struct {
	Found          bool
	Status         string // APPROVED | REJECTED
	RejectionCode  string
	OfficialHa     float64
	ParcelCount    int
	HectareDiffPct float64 // subsidy only
}

// CrossCheckEntitlement produces the final ENT_VERIFY::{id}::LAND outcome.
func (s *Store) CrossCheckEntitlement(ctx context.Context, afm string) (LPISResult, error) {
	return s.crossCheck(ctx, afm, ViewEntitlement)
}

// CrossCheckSubsidy produces the final VALIDATION::{id}::LAND outcome.
func (s *Store) CrossCheckSubsidy(ctx context.Context, afm string) (LPISResult, error) {
	return s.crossCheck(ctx, afm, ViewSubsidy)
}

func (s *Store) crossCheck(ctx context.Context, afm, view string) (LPISResult, error) {
	var (
		status   string
		rejCode  string
		official float64
		count    int
		diff     float64
	)
	err := s.pool.QueryRow(ctx, `
		SELECT status, rejection_code, official_ha, parcel_count, diff_pct
		  FROM lpis_holdings WHERE afm = $1 AND view = $2`, afm, view).
		Scan(&status, &rejCode, &official, &count, &diff)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return LPISResult{Found: false, Status: "REJECTED", RejectionCode: "PARCELS_NOT_IN_LPIS"}, nil
		}
		return LPISResult{}, err
	}
	res := LPISResult{
		Found:         true,
		Status:        normStatus(status),
		RejectionCode: rejCode,
		OfficialHa:    official,
		ParcelCount:   count,
	}
	if view == ViewSubsidy {
		res.HectareDiffPct = diff
	}
	return res, nil
}

// LPISRecord is the provisioning payload for a farmer's national ΛΠΙΣ figures.
// One description sets both views (enough for a newly-onboarded farmer to pass
// the cross-check).
type LPISRecord struct {
	AFM         string  `json:"afm"`
	OfficialHa  float64 `json:"officialHa"`
	ParcelCount int     `json:"parcelCount"`
	DiffPct     float64 `json:"diffPct"` // subsidy
}

// ProvisionLPIS writes both views for a farmer from a single LPISRecord.
func (s *Store) ProvisionLPIS(ctx context.Context, r LPISRecord, source string) error {
	r.AFM = strings.TrimSpace(r.AFM)
	if r.AFM == "" {
		return errors.New("afm is required")
	}
	if r.ParcelCount == 0 {
		r.ParcelCount = 1
	}
	if err := s.upsertLPIS(ctx, r.AFM, ViewEntitlement, "VERIFIED", "", r.OfficialHa, r.ParcelCount, 0, source); err != nil {
		return err
	}
	return s.upsertLPIS(ctx, r.AFM, ViewSubsidy, "VERIFIED", "", r.OfficialHa, r.ParcelCount, r.DiffPct, source)
}

func (s *Store) upsertLPIS(ctx context.Context, afm, view, status, rej string, officialHa float64, count int, diff float64, source string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO lpis_holdings (afm, view, status, rejection_code, official_ha, parcel_count, diff_pct, source, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8, now())
		ON CONFLICT (afm, view) DO UPDATE SET
			status=EXCLUDED.status, rejection_code=EXCLUDED.rejection_code,
			official_ha=EXCLUDED.official_ha, parcel_count=EXCLUDED.parcel_count,
			diff_pct=EXCLUDED.diff_pct, source=EXCLUDED.source, updated_at=now()`,
		afm, view, status, rej, officialHa, count, diff, source)
	return err
}

// seedLPISIfEmpty populates the registry once. A no-op if any row exists.
func (s *Store) seedLPISIfEmpty(ctx context.Context, rows []lpisRow) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM lpis_holdings`).Scan(&n); err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, nil
	}
	for _, r := range rows {
		if err := s.upsertLPIS(ctx, r.afm, r.view, r.status, "", r.officialHa, r.count, r.diff, "seed"); err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}

type lpisRow struct {
	afm        string
	view       string
	status     string
	officialHa float64
	count      int
	diff       float64
}
