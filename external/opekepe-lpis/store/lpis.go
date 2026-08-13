package store

import (
	"context"
	"errors"
	"strings"
)

// View selects the ΚΑΠ-period entitlement view or the annual ΕΑΕ view.
//
// These constants also exist in the Regional cadastre. That is not duplication to
// be factored out: the two registries are separate institutions that happen to use
// the same two words, and a shared constant would be a compile-time link between
// them — exactly the coupling this architecture removes. If the Region renames its
// views tomorrow, ΟΠΕΚΕΠΕ's ΛΠΙΣ must not have to recompile.
const (
	ViewEntitlement = "ENTITLEMENT"
	ViewSubsidy     = "SUBSIDY"
)

// normStatus maps the raw ΛΠΙΣ label to the chaincode VerificationStatus enum:
// anything other than an explicit "REJECTED" means the parcels passed.
func normStatus(s string) string {
	if s == "REJECTED" {
		return "REJECTED"
	}
	return "APPROVED"
}

// LPISResult is the national ΛΠΙΣ's answer for one farmer. The JSON tags are the
// wire shape of GET /v1/lpis/{afm}.
type LPISResult struct {
	Found          bool    `json:"found"`
	Status         string  `json:"status"` // APPROVED | REJECTED
	RejectionCode  string  `json:"rejectionCode"`
	OfficialHa     float64 `json:"officialHa"`
	ParcelCount    int     `json:"parcelCount"`
	HectareDiffPct float64 `json:"hectareDiffPct"` // subsidy only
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
	err := s.db.Pool.QueryRow(ctx, `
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
	_, err := s.db.Pool.Exec(ctx, `
		INSERT INTO lpis_holdings (afm, view, status, rejection_code, official_ha, parcel_count, diff_pct, source, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8, now())
		ON CONFLICT (afm, view) DO UPDATE SET
			status=EXCLUDED.status, rejection_code=EXCLUDED.rejection_code,
			official_ha=EXCLUDED.official_ha, parcel_count=EXCLUDED.parcel_count,
			diff_pct=EXCLUDED.diff_pct, source=EXCLUDED.source, updated_at=now()`,
		afm, view, status, rej, officialHa, count, diff, source)
	return err
}
