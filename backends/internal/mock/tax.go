package mock

// Mock Tax System — the AADE backend's view of the Φορολογικό Μητρώο. It answers
// the questions a tax authority would: is the farmer tax-compliant, what is the
// confirmed professional category, is social insurance active.

// CheckTaxCompliance reports tax clearance, outstanding debt, and a rejection
// code when the farmer fails the €5.000 debt threshold.
func CheckTaxCompliance(afm string) (compliant bool, debt float64, rejectionCode string) {
	p, ok := Dataset[afm]
	if !ok {
		return false, 0, "FARMER_NOT_IN_TAX_REGISTRY"
	}
	return p.Tax.TaxCompliant, p.Tax.DebtAmount, p.Tax.RejectionCode
}

// GetFarmerCategory returns the AADE-confirmed category (PROFESSIONAL | YOUNG).
func GetFarmerCategory(afm string) string {
	if p, ok := Dataset[afm]; ok {
		return p.Tax.ConfirmedCategory
	}
	return ""
}

// VerifyFarmerRegistry confirms the farmer is in the ΜΑΑ registry and since when.
func VerifyFarmerRegistry(afm string) (registered bool, sinceYear int) {
	if p, ok := Dataset[afm]; ok {
		return true, p.Tax.FarmerSinceYear
	}
	return false, 0
}

// CheckInsuranceStatus reports ΕΦΚΑ/ΟΓΑ insurance status and class.
func CheckInsuranceStatus(afm string) (active bool, class string) {
	if p, ok := Dataset[afm]; ok {
		return p.Tax.InsuranceActive, p.Tax.InsuranceClass
	}
	return false, ""
}

// TaxResult is the composite screening outcome the AADE backend records on-chain.
type TaxResult struct {
	Found             bool
	Status            string // APPROVED | REJECTED
	TaxCompliant      bool
	ConfirmedCategory string
	InsuranceActive   bool
	RejectionCode     string
	Private           TaxProfile
}

// ScreenTax runs the full AADE screening pipeline for a farmer.
func ScreenTax(afm string) TaxResult {
	p, ok := Dataset[afm]
	if !ok {
		return TaxResult{Found: false, Status: "REJECTED", RejectionCode: "FARMER_NOT_IN_TAX_REGISTRY"}
	}
	compliant, _, code := CheckTaxCompliance(afm)
	status := "APPROVED"
	if !compliant {
		status = "REJECTED"
		if code == "" {
			code = "TAX_NON_COMPLIANT"
		}
	} else if !p.Tax.InsuranceActive {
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
		ConfirmedCategory: p.Tax.ConfirmedCategory,
		InsuranceActive:   p.Tax.InsuranceActive,
		RejectionCode:     code,
		Private:           p.Tax,
	}
}
