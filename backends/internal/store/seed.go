package store

import (
	"context"

	"opekepe/backends/internal/mock"
)

// SeedTax populates AADE's tax registry from the canonical mock fixtures the
// first time the DB is empty, so the seeded demo scenarios (HAPPY_PATH,
// TAX_REJECTION, …) keep working end-to-end. Idempotent: a no-op once populated.
func (s *Store) SeedTax(ctx context.Context) error {
	fixtures := make([]TaxRecord, 0, len(mock.Dataset))
	for afm, p := range mock.Dataset {
		fixtures = append(fixtures, taxRecordFromMock(afm, p.Tax))
	}
	n, err := s.seedTaxIfEmpty(ctx, fixtures)
	if err != nil {
		return err
	}
	if s.log != nil && n > 0 {
		s.log.Info("tax registry seeded with %d records", n)
	}
	return nil
}

func taxRecordFromMock(afm string, t mock.TaxProfile) TaxRecord {
	return TaxRecord{
		AFM:               afm,
		TaxCompliant:      t.TaxCompliant,
		ConfirmedCategory: t.ConfirmedCategory,
		InsuranceActive:   t.InsuranceActive,
		RejectionCode:     t.RejectionCode,
		TaxID:             t.TaxID,
		AMKA:              t.AMKA,
		AnnualIncome:      t.AnnualIncome,
		DebtAmount:        t.DebtAmount,
		ClearanceDate:     t.ClearanceDate,
		FarmerSinceYear:   t.FarmerSinceYear,
		InsuranceClass:    t.InsuranceClass,
		TaxOffice:         t.TaxOffice,
	}
}

// FromMockTax adapts a mock screening result to a store.TaxResult, letting a
// backend fall back to the fixtures when no database is configured.
func FromMockTax(m mock.TaxResult) TaxResult {
	return TaxResult{
		Found:             m.Found,
		Status:            m.Status,
		TaxCompliant:      m.TaxCompliant,
		ConfirmedCategory: m.ConfirmedCategory,
		InsuranceActive:   m.InsuranceActive,
		RejectionCode:     m.RejectionCode,
		Private:           taxRecordFromMock(m.Private.TaxID, m.Private),
	}
}
