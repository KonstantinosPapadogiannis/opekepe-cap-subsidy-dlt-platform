package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// TaxRecord is one taxpayer's full row in AADE's registry — the public screening
// fields plus the private (PDC-bound) figures. JSON tags let it double as the
// body of the provisioning endpoint (POST /api/admin/registry).
type TaxRecord struct {
	AFM               string  `json:"afm"`
	TaxCompliant      bool    `json:"taxCompliant"`
	ConfirmedCategory string  `json:"confirmedCategory"`
	InsuranceActive   bool    `json:"insuranceActive"`
	RejectionCode     string  `json:"rejectionCode"`
	TaxID             string  `json:"taxId"`
	AMKA              string  `json:"amka"`
	AnnualIncome      float64 `json:"annualIncome"`
	DebtAmount        float64 `json:"debtAmount"`
	ClearanceDate     string  `json:"clearanceDate"`
	FarmerSinceYear   int     `json:"farmerSinceYear"`
	InsuranceClass    string  `json:"insuranceClass"`
	TaxOffice         string  `json:"taxOffice"`
}

// TaxResult is the composite screening outcome the AADE backend records
// on-chain. It mirrors the shape the handlers already consume (previously
// mock.TaxResult) so the swap is a drop-in.
type TaxResult struct {
	Found             bool
	Status            string // APPROVED | REJECTED
	TaxCompliant      bool
	ConfirmedCategory string
	InsuranceActive   bool
	RejectionCode     string
	Private           TaxRecord
}

// RejectionOutstandingDebt είναι ο μοναδικός κωδικός απόρριψης που αφορά ΠΟΣΟ οφειλής
// — άρα ο μόνος για τον οποίο έχει νόημα το κατώφλι της πολιτικής (ΛΠ-08). Μια
// εκπρόθεσμη δήλωση (NON_COMPLIANT_FILING) ή ένα ανενεργό ΑΦΜ (AFM_INACTIVE) δεν
// «εξαγοράζονται» με χαμηλό ποσό και μένουν ανέπαφα.
const RejectionOutstandingDebt = "OUTSTANDING_TAX_DEBT"

// ScreenTax runs the full AADE screening pipeline for an ΑΦΜ against the tax
// registry, reproducing mock.ScreenTax exactly but sourced from Postgres.
//
// maxDebtEuros είναι το κατώφλι οφειλής της ΕΝΕΡΓΗΣ πολιτικής ΚΑΠ
// (eligibility.maxDebtEuros). Με 0 το κατώφλι αγνοείται και η κρίση γίνεται όπως πάντα,
// αποκλειστικά από το taxCompliant του μητρώου — έτσι μια πολιτική χωρίς το πεδίο, ή μια
// αποτυχημένη ανάγνωση της πολιτικής, αφήνει τη συμπεριφορά ακριβώς όπως ήταν.
func (s *Store) ScreenTax(ctx context.Context, afm string, maxDebtEuros float64) (TaxResult, error) {
	rec, err := s.getTax(ctx, afm)
	if errors.Is(err, pgx.ErrNoRows) {
		return TaxResult{Found: false, Status: "REJECTED", RejectionCode: "FARMER_NOT_IN_TAX_REGISTRY"}, nil
	}
	if err != nil {
		return TaxResult{}, err
	}

	compliant, code := applyDebtThreshold(rec, maxDebtEuros)

	status := "APPROVED"
	if !compliant {
		status = "REJECTED"
		if code == "" {
			code = "TAX_NON_COMPLIANT"
		}
	} else if !rec.InsuranceActive {
		// Ασφαλιστική ικανότητα (ΕΦΚΑ/ΟΓΑ): προϋπόθεση επιλεξιμότητας ΚΑΠ, ίδιος
		// μηχανισμός με τη φορολογική ενημερότητα — μη ενεργή ασφάλιση → απόρριψη.
		status = "REJECTED"
		if code == "" {
			code = "INSURANCE_INACTIVE"
		}
	}
	return TaxResult{
		Found:             true,
		Status:            status,
		TaxCompliant:      compliant,
		ConfirmedCategory: rec.ConfirmedCategory,
		InsuranceActive:   rec.InsuranceActive,
		RejectionCode:     code,
		Private:           rec,
	}, nil
}

// applyDebtThreshold κρίνει τη φορολογική συμμόρφωση με μέτρο την ενεργή πολιτική αντί
// για το boolean του μητρώου, και προς τις δύο κατευθύνσεις:
//
//   - οφειλή ΜΕΣΑ στο κατώφλι δεν αποκλείει, ακόμη κι αν το μητρώο τον έχει σημειώσει
//     ως μη συμμορφούμενο για οφειλή (αυστηρότερο από την ίδια μας την πολιτική)
//   - οφειλή ΠΑΝΩ από το κατώφλι αποκλείει, ακόμη κι αν το μητρώο τον έχει συμμορφούμενο
//
// Επιστρέφει (συμμόρφωση, κωδικός απόρριψης).
func applyDebtThreshold(rec TaxRecord, maxDebtEuros float64) (bool, string) {
	compliant, code := rec.TaxCompliant, rec.RejectionCode
	if maxDebtEuros <= 0 {
		return compliant, code
	}
	switch {
	case !compliant && code == RejectionOutstandingDebt && rec.DebtAmount <= maxDebtEuros:
		return true, ""
	case compliant && rec.DebtAmount > maxDebtEuros:
		return false, RejectionOutstandingDebt
	}
	return compliant, code
}

func (s *Store) getTax(ctx context.Context, afm string) (TaxRecord, error) {
	var r TaxRecord
	err := s.pool.QueryRow(ctx, `
		SELECT afm, tax_compliant, confirmed_category, insurance_active, rejection_code,
		       tax_id, amka, annual_income, debt_amount, clearance_date,
		       farmer_since_year, insurance_class, tax_office
		  FROM tax_records WHERE afm = $1`, afm).
		Scan(&r.AFM, &r.TaxCompliant, &r.ConfirmedCategory, &r.InsuranceActive, &r.RejectionCode,
			&r.TaxID, &r.AMKA, &r.AnnualIncome, &r.DebtAmount, &r.ClearanceDate,
			&r.FarmerSinceYear, &r.InsuranceClass, &r.TaxOffice)
	return r, err
}

// UpsertTax writes (inserts or updates) a taxpayer record. source distinguishes
// seeded fixtures from records provisioned at farmer onboarding.
func (s *Store) UpsertTax(ctx context.Context, r TaxRecord, source string) error {
	r.AFM = strings.TrimSpace(r.AFM)
	if r.AFM == "" {
		return errors.New("afm is required")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO tax_records (
			afm, tax_compliant, confirmed_category, insurance_active, rejection_code,
			tax_id, amka, annual_income, debt_amount, clearance_date,
			farmer_since_year, insurance_class, tax_office, source, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14, now())
		ON CONFLICT (afm) DO UPDATE SET
			tax_compliant      = EXCLUDED.tax_compliant,
			confirmed_category = EXCLUDED.confirmed_category,
			insurance_active   = EXCLUDED.insurance_active,
			rejection_code     = EXCLUDED.rejection_code,
			tax_id             = EXCLUDED.tax_id,
			amka               = EXCLUDED.amka,
			annual_income      = EXCLUDED.annual_income,
			debt_amount        = EXCLUDED.debt_amount,
			clearance_date     = EXCLUDED.clearance_date,
			farmer_since_year  = EXCLUDED.farmer_since_year,
			insurance_class    = EXCLUDED.insurance_class,
			tax_office         = EXCLUDED.tax_office,
			source             = EXCLUDED.source,
			updated_at         = now()`,
		r.AFM, r.TaxCompliant, r.ConfirmedCategory, r.InsuranceActive, r.RejectionCode,
		r.TaxID, r.AMKA, r.AnnualIncome, r.DebtAmount, r.ClearanceDate,
		r.FarmerSinceYear, r.InsuranceClass, r.TaxOffice, source)
	return err
}

// seedTaxIfEmpty populates an empty tax registry from the given fixtures. It is
// a no-op once any row exists, so provisioned records are never clobbered on a
// later boot.
func (s *Store) seedTaxIfEmpty(ctx context.Context, fixtures []TaxRecord) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM tax_records`).Scan(&n); err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, nil
	}
	for _, r := range fixtures {
		if err := s.UpsertTax(ctx, r, "seed"); err != nil {
			return 0, err
		}
	}
	return len(fixtures), nil
}
