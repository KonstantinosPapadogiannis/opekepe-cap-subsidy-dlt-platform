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

// SeedLand populates Regional's parcel registry from the mock fixtures on first
// boot (both the entitlement and the ΕΑΕ view). Idempotent.
func (s *Store) SeedLand(ctx context.Context) error {
	holdings := make([]seedHolding, 0, 2*len(mock.Dataset))
	for afm, p := range mock.Dataset {
		holdings = append(holdings, seedHolding{
			afm:  afm,
			view: ViewEntitlement,
			h: holding{
				status: p.Land.EntStatus, rejection: p.Land.EntRejection,
				eligibleHa: p.Land.EntEligibleHa, parcelCount: p.Land.EntParcelCount,
			},
			parcels: landParcelsFromMock(p.Land.EntParcels),
		})
		holdings = append(holdings, seedHolding{
			afm:  afm,
			view: ViewSubsidy,
			h: holding{
				status: p.Land.SubStatus, rejection: p.Land.SubRejection,
				declaredHa: p.Land.SubDeclaredHa, validatedHa: p.Land.SubValidatedHa,
				diffPct: p.Land.SubDiffPct, parcelCount: len(p.Land.SubParcels),
			},
			parcels: landParcelsFromMock(p.Land.SubParcels),
		})
	}
	n, err := s.seedLandIfEmpty(ctx, holdings)
	if err != nil {
		return err
	}
	if s.log != nil && n > 0 {
		s.log.Info("regional land registry seeded with %d holdings", n)
	}
	return nil
}

func landParcelsFromMock(in []mock.LandParcel) []LandParcel {
	out := make([]LandParcel, 0, len(in))
	for _, p := range in {
		out = append(out, LandParcel{
			ParcelID:        p.ParcelID,
			EligibleHa:      p.EligibleHa,
			DeclaredHa:      p.DeclaredHa,
			ValidatedHa:     p.ValidatedHa,
			LandCategory:    p.LandCategory,
			OverlapDetected: p.OverlapDetected,
			Coordinates:     p.Coordinates,
			EligibleSchemes: p.EligibleSchemes,
		})
	}
	return out
}

// FromMockRegional adapts a mock regional result to a store.RegionalResult for
// the fixtures fallback.
func FromMockRegional(m mock.RegionalResult) RegionalResult {
	return RegionalResult{
		Found:          m.Found,
		Status:         m.Status,
		RejectionCode:  m.RejectionCode,
		EligibleHa:     m.EligibleHa,
		ParcelCount:    m.ParcelCount,
		DeclaredHa:     m.DeclaredHa,
		ValidatedHa:    m.ValidatedHa,
		HectareDiffPct: m.HectareDiffPct,
		Parcels:        landParcelsFromMock(m.Parcels),
	}
}

// SeedLPIS populates OPEKEPE's national ΛΠΙΣ registry from the mock fixtures on
// first boot (both views). The mock cross-check confirms the regional figures,
// so the official hectares mirror them. Idempotent.
func (s *Store) SeedLPIS(ctx context.Context) error {
	rows := make([]lpisRow, 0, 2*len(mock.Dataset))
	for afm, p := range mock.Dataset {
		rows = append(rows, lpisRow{
			afm: afm, view: ViewEntitlement, status: "VERIFIED",
			officialHa: p.Land.EntEligibleHa, count: p.Land.EntParcelCount,
		})
		rows = append(rows, lpisRow{
			afm: afm, view: ViewSubsidy, status: "VERIFIED",
			officialHa: p.Land.SubValidatedHa, count: len(p.Land.SubParcels), diff: p.Land.SubDiffPct,
		})
	}
	n, err := s.seedLPISIfEmpty(ctx, rows)
	if err != nil {
		return err
	}
	if s.log != nil && n > 0 {
		s.log.Info("national ΛΠΙΣ registry seeded with %d holdings", n)
	}
	return nil
}

// FromMockLPIS adapts a mock LPIS result to a store.LPISResult for the fixtures
// fallback.
func FromMockLPIS(m mock.LPISResult) LPISResult {
	return LPISResult{
		Found:          m.Found,
		Status:         m.Status,
		RejectionCode:  m.RejectionCode,
		OfficialHa:     m.OfficialHa,
		ParcelCount:    m.ParcelCount,
		HectareDiffPct: m.HectareDiffPct,
	}
}

// SeedBank populates the Bank's Core Banking registry from the mock fixtures on
// first boot. Idempotent.
func (s *Store) SeedBank(ctx context.Context) error {
	fixtures := make([]BankAccount, 0, len(mock.Dataset))
	for afm, p := range mock.Dataset {
		b := p.Bank
		fixtures = append(fixtures, BankAccount{
			AFM: afm, IBAN: b.IBAN, BankName: b.BankName, SWIFT: b.SWIFT, AccountHolder: b.AccountHolder,
			Success: b.Success, BankReference: b.BankReference, ErrorCode: b.ErrorCode, ErrorMessage: b.ErrorMessage,
			RetrySuccess: b.RetrySuccess, RetryBankReference: b.RetryBankReference,
		})
	}
	n, err := s.seedBankIfEmpty(ctx, fixtures)
	if err != nil {
		return err
	}
	if s.log != nil && n > 0 {
		s.log.Info("core banking registry seeded with %d accounts", n)
	}
	return nil
}

// FromMockPayment adapts a mock payment result to a store.PaymentResult for the
// fixtures fallback.
func FromMockPayment(m mock.PaymentResult) PaymentResult {
	return PaymentResult{
		Success:       m.Success,
		BankReference: m.BankReference,
		ErrorCode:     m.ErrorCode,
		ErrorMessage:  m.ErrorMessage,
		ExecutedAt:    m.ExecutedAt,
		BankName:      m.BankName,
	}
}

// SeedReserve initialises the national reserve for a ΚΑΠ period from the mock
// fixture parameters (capacity, entitlement value, young-farmer bonus) on first
// boot. Idempotent — never resets a consumed counter.
func (s *Store) SeedReserve(ctx context.Context, kapPeriod string) error {
	capacity, _, _ := mock.Reserve.Snapshot()
	value := mock.Reserve.GetEntitlementValue()
	bonus := mock.Reserve.GetBonusRate()
	created, err := s.seedReserveIfAbsent(ctx, kapPeriod, capacity, value, bonus)
	if err != nil {
		return err
	}
	if s.log != nil && created {
		s.log.Info("national reserve initialised for %s (capacity %d @ €%.0f, young-bonus %.0f%%)",
			kapPeriod, capacity, value, bonus*100)
	}
	return nil
}
