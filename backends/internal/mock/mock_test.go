package mock

import "testing"

// The mock package's Dataset is empty by design (real data comes from the seed
// scripts at runtime). These tests inject fixtures directly into the exported
// Dataset to exercise the pure screening/validation logic in isolation, then clean
// up so package-level state never leaks between tests.

func withFarmer(t *testing.T, afm string, p FarmerProfile) {
	t.Helper()
	Dataset[afm] = p
	t.Cleanup(func() { delete(Dataset, afm) })
}

func TestValidateIBAN(t *testing.T) {
	cases := []struct {
		iban string
		want bool
	}{
		{"GR1601101250000000012300695", true},           // valid GR, 27 chars
		{"gr16 0110 1250 0000 0001 2300 695", true},      // lowercase + spaces normalised
		{"GR160110125000000001230069", false},            // 26 chars — too short
		{"DE89370400440532013000", false},                // not Greek
		{"", false},                                       // empty
	}
	for _, tc := range cases {
		if got := ValidateIBAN(tc.iban); got != tc.want {
			t.Errorf("ValidateIBAN(%q) = %v, want %v", tc.iban, got, tc.want)
		}
	}
}

func TestScreenTax(t *testing.T) {
	withFarmer(t, "800000001", FarmerProfile{
		Tax: TaxProfile{TaxCompliant: true, ConfirmedCategory: "YOUNG", InsuranceActive: true},
	})
	withFarmer(t, "800000002", FarmerProfile{
		Tax: TaxProfile{TaxCompliant: false, RejectionCode: "OUTSTANDING_TAX_DEBT", DebtAmount: 9000},
	})
	withFarmer(t, "800000003", FarmerProfile{
		Tax: TaxProfile{TaxCompliant: true, ConfirmedCategory: "PROFESSIONAL", InsuranceActive: false},
	})

	// Compliant → APPROVED, category surfaced.
	got := ScreenTax("800000001")
	if !got.Found || got.Status != "APPROVED" || got.ConfirmedCategory != "YOUNG" {
		t.Errorf("ScreenTax(compliant) = %+v, want Found/APPROVED/YOUNG", got)
	}
	// Non-compliant → REJECTED with the fixture's rejection code.
	rej := ScreenTax("800000002")
	if rej.Status != "REJECTED" || rej.RejectionCode != "OUTSTANDING_TAX_DEBT" {
		t.Errorf("ScreenTax(non-compliant) = %+v, want REJECTED/OUTSTANDING_TAX_DEBT", rej)
	}
	// Tax-compliant but insurance-inactive → REJECTED with INSURANCE_INACTIVE
	// (ασφαλιστική ικανότητα gated the same way as φορολογική ενημερότητα).
	ins := ScreenTax("800000003")
	if ins.Status != "REJECTED" || ins.RejectionCode != "INSURANCE_INACTIVE" {
		t.Errorf("ScreenTax(uninsured) = %+v, want REJECTED/INSURANCE_INACTIVE", ins)
	}
	// Unknown ΑΦΜ → not found, registry rejection code.
	unknown := ScreenTax("999999999")
	if unknown.Found || unknown.RejectionCode != "FARMER_NOT_IN_TAX_REGISTRY" {
		t.Errorf("ScreenTax(unknown) = %+v, want not-found/FARMER_NOT_IN_TAX_REGISTRY", unknown)
	}
}

func TestTaxHelpers(t *testing.T) {
	withFarmer(t, "800000001", FarmerProfile{
		Tax: TaxProfile{TaxCompliant: true, ConfirmedCategory: "PROFESSIONAL", InsuranceActive: true, InsuranceClass: "ΟΓΑ", FarmerSinceYear: 2010, DebtAmount: 0},
	})

	if compliant, debt, code := CheckTaxCompliance("800000001"); !compliant || debt != 0 || code != "" {
		t.Errorf("CheckTaxCompliance = %v/%.0f/%q, want true/0/''", compliant, debt, code)
	}
	if _, _, code := CheckTaxCompliance("999999999"); code != "FARMER_NOT_IN_TAX_REGISTRY" {
		t.Errorf("CheckTaxCompliance(unknown) code = %q, want FARMER_NOT_IN_TAX_REGISTRY", code)
	}
	if cat := GetFarmerCategory("800000001"); cat != "PROFESSIONAL" {
		t.Errorf("GetFarmerCategory = %q, want PROFESSIONAL", cat)
	}
	if reg, since := VerifyFarmerRegistry("800000001"); !reg || since != 2010 {
		t.Errorf("VerifyFarmerRegistry = %v/%d, want true/2010", reg, since)
	}
	if active, class := CheckInsuranceStatus("800000001"); !active || class != "ΟΓΑ" {
		t.Errorf("CheckInsuranceStatus = %v/%q, want true/ΟΓΑ", active, class)
	}
	if _, ok := Lookup("999999999"); ok {
		t.Error("Lookup(unknown) ok = true, want false")
	}
}

func TestEstimateAllocation(t *testing.T) {
	// Professional: base = floor(ha), no bonus.
	if base, bonus, total := EstimateAllocation(5.9, "PROFESSIONAL"); base != 5 || bonus != 0 || total != 5 {
		t.Errorf("EstimateAllocation(5.9, PROFESSIONAL) = %d/%d/%d, want 5/0/5", base, bonus, total)
	}
	// Young: base 20, +25% bonus = 5, total 25.
	if base, bonus, total := EstimateAllocation(20, CategoryYoungReserve); base != 20 || bonus != 5 || total != 25 {
		t.Errorf("EstimateAllocation(20, YOUNG) = %d/%d/%d, want 20/5/25", base, bonus, total)
	}
}

func TestExecutePayment(t *testing.T) {
	withFarmer(t, "800000001", FarmerProfile{
		Bank: BankProfile{IBAN: "GR1601101250000000012300695", BankName: "Εθνική", Success: true, BankReference: "REF-OK"},
	})
	withFarmer(t, "800000002", FarmerProfile{
		Bank: BankProfile{IBAN: "GR1601101250000000012300695", BankName: "Πειραιώς", Success: false, ErrorCode: "ACCOUNT_FROZEN", RetrySuccess: true, RetryBankReference: "REF-RETRY"},
	})
	withFarmer(t, "800000003", FarmerProfile{
		Bank: BankProfile{IBAN: "INVALID", BankName: "Alpha"},
	})

	// Happy first attempt.
	if r := ExecutePayment("800000001", 500, 1); !r.Success || r.BankReference != "REF-OK" {
		t.Errorf("ExecutePayment(ok) = %+v, want success/REF-OK", r)
	}
	// First attempt fails, retry (attempt 2) succeeds — the PAYMENT_FAILURE→reprocess scenario.
	if r := ExecutePayment("800000002", 500, 1); r.Success {
		t.Errorf("ExecutePayment(fail, attempt 1) = %+v, want failure", r)
	}
	if r := ExecutePayment("800000002", 500, 2); !r.Success || r.BankReference != "REF-RETRY" {
		t.Errorf("ExecutePayment(retry, attempt 2) = %+v, want success/REF-RETRY", r)
	}
	// Invalid IBAN is rejected up front.
	if r := ExecutePayment("800000003", 500, 1); r.Success || r.ErrorCode != "INVALID_IBAN" {
		t.Errorf("ExecutePayment(bad IBAN) = %+v, want INVALID_IBAN", r)
	}
	// Unknown ΑΦΜ.
	if r := ExecutePayment("999999999", 500, 1); r.Success || r.ErrorCode != "ACCOUNT_NOT_FOUND" {
		t.Errorf("ExecutePayment(unknown) = %+v, want ACCOUNT_NOT_FOUND", r)
	}
}

func TestVerifyParcel(t *testing.T) {
	withFarmer(t, "800000001", FarmerProfile{
		Land: LandProfile{
			EntParcels: []LandParcel{{ParcelID: "GR-1", EligibleHa: 4.2, OverlapDetected: false}},
			SubParcels: []LandParcel{{ParcelID: "GR-1", ValidatedHa: 3.9, OverlapDetected: true}},
		},
	})

	// Entitlement view returns EligibleHa.
	if found, ha, overlap := VerifyParcel("800000001", "GR-1", ViewEntitlement); !found || ha != 4.2 || overlap {
		t.Errorf("VerifyParcel(entitlement) = %v/%.1f/%v, want true/4.2/false", found, ha, overlap)
	}
	// Subsidy view returns ValidatedHa and its own overlap flag.
	if found, ha, overlap := VerifyParcel("800000001", "GR-1", ViewSubsidy); !found || ha != 3.9 || !overlap {
		t.Errorf("VerifyParcel(subsidy) = %v/%.1f/%v, want true/3.9/true", found, ha, overlap)
	}
	// Unknown parcel.
	if found, _, _ := VerifyParcel("800000001", "GR-NOPE", ViewEntitlement); found {
		t.Error("VerifyParcel(unknown parcel) found = true, want false")
	}
}
