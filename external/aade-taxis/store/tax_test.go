package store

import "testing"

// TestApplyDebtThreshold — ΛΠ-08: το κατώφλι της ενεργής πολιτικής κρίνει τη φορολογική
// συμμόρφωση, όχι το boolean του μητρώου. Καθαρή συνάρτηση, δεν αγγίζει βάση.
func TestApplyDebtThreshold(t *testing.T) {
	cases := []struct {
		name          string
		rec           TaxRecord
		limit         float64
		wantCompliant bool
		wantCode      string
	}{
		{
			// Χωρίς κατώφλι στην πολιτική τίποτα δεν αλλάζει — η συμπεριφορά πριν το ΛΠ-08.
			name:          "χωρίς κατώφλι το μητρώο κρίνει μόνο του",
			rec:           TaxRecord{TaxCompliant: false, RejectionCode: RejectionOutstandingDebt, DebtAmount: 800},
			limit:         0,
			wantCompliant: false,
			wantCode:      RejectionOutstandingDebt,
		},
		{
			// Το μητρώο ήταν αυστηρότερο από την ίδια μας την πολιτική.
			name:          "οφειλή μέσα στο κατώφλι δεν αποκλείει",
			rec:           TaxRecord{TaxCompliant: false, RejectionCode: RejectionOutstandingDebt, DebtAmount: 4800},
			limit:         5000,
			wantCompliant: true,
			wantCode:      "",
		},
		{
			name:          "οφειλή ακριβώς στο κατώφλι δεν αποκλείει",
			rec:           TaxRecord{TaxCompliant: false, RejectionCode: RejectionOutstandingDebt, DebtAmount: 5000},
			limit:         5000,
			wantCompliant: true,
			wantCode:      "",
		},
		{
			name:          "οφειλή πάνω από το κατώφλι αποκλείει",
			rec:           TaxRecord{TaxCompliant: false, RejectionCode: RejectionOutstandingDebt, DebtAmount: 5000.01},
			limit:         5000,
			wantCompliant: false,
			wantCode:      RejectionOutstandingDebt,
		},
		{
			// Η πολιτική είναι η πηγή αλήθειας και προς την αντίθετη κατεύθυνση.
			name:          "συμμορφούμενος με οφειλή πάνω από το κατώφλι αποκλείεται",
			rec:           TaxRecord{TaxCompliant: true, DebtAmount: 9000},
			limit:         5000,
			wantCompliant: false,
			wantCode:      RejectionOutstandingDebt,
		},
		{
			// Άλλος λόγος απόρριψης δεν «εξαγοράζεται» με χαμηλό ποσό.
			name:          "εκπρόθεσμη δήλωση μένει απόρριψη ανεξαρτήτως ποσού",
			rec:           TaxRecord{TaxCompliant: false, RejectionCode: "NON_COMPLIANT_FILING", DebtAmount: 100},
			limit:         5000,
			wantCompliant: false,
			wantCode:      "NON_COMPLIANT_FILING",
		},
		{
			name:          "ανενεργό ΑΦΜ μένει απόρριψη",
			rec:           TaxRecord{TaxCompliant: false, RejectionCode: "AFM_INACTIVE", DebtAmount: 0},
			limit:         5000,
			wantCompliant: false,
			wantCode:      "AFM_INACTIVE",
		},
		{
			name:          "καθαρός φορολογούμενος παραμένει καθαρός",
			rec:           TaxRecord{TaxCompliant: true, DebtAmount: 0},
			limit:         5000,
			wantCompliant: true,
			wantCode:      "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compliant, code := applyDebtThreshold(tc.rec, tc.limit)
			if compliant != tc.wantCompliant || code != tc.wantCode {
				t.Fatalf("applyDebtThreshold(%.2f €, κατώφλι %.2f) = (%v, %q), want (%v, %q)",
					tc.rec.DebtAmount, tc.limit, compliant, code, tc.wantCompliant, tc.wantCode)
			}
		})
	}
}
