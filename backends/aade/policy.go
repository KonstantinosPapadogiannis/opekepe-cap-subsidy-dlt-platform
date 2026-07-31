package main

import (
	"encoding/json"
	"sync"
	"time"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/svc"
)

// ΛΠ-08 — το κατώφλι ληξιπρόθεσμων οφειλών είναι κανόνας της ενεργής πολιτικής ΚΑΠ, όχι
// σταθερά του μητρώου της ΑΑΔΕ. Η πολιτική έγραφε ήδη το όριο στο exclusionCriteria
// ("OUTSTANDING_TAX_DEBT_OVER_5000_EUR") — κείμενο για ανθρώπους, αόρατο στον κώδικα —
// και έτσι η ΑΑΔΕ απέρριπτε με βάση ένα boolean, ανεξαρτήτως ποσού. Τώρα το ποσό
// συγκρίνεται με το eligibility.maxDebtEuros της πολιτικής που είναι όντως ενεργή.

// policyCacheTTL πόσο κρατάει η τιμή του κατωφλίου πριν ξαναδιαβαστεί από το ledger. Το
// σάρωμα μιας κλεισμένης περιόδου ελέγχει εκατοντάδες αιτήματα στη σειρά· χωρίς μνήμη
// κάθε ένα θα γεννούσε δικό του Evaluate για την ίδια αμετάβλητη πολιτική.
const policyCacheTTL = 30 * time.Second

// debtLimiter επιστρέφει το ανώτατο ανεκτό ποσό οφειλής σε ευρώ. 0 σημαίνει «κανένα
// κατώφλι» — η κρίση γίνεται τότε αποκλειστικά από το μητρώο, όπως πριν από το ΛΠ-08.
type debtLimiter func() float64

// policyDebtLimiter διαβάζει το κατώφλι από την ενεργή πολιτική με μνήμη policyCacheTTL.
//
// Fail-open σκόπιμα: αν το ledger δεν απαντήσει, επιστρέφεται η τελευταία γνωστή τιμή
// (0 αν δεν διαβάστηκε ποτέ) και η ΑΑΔΕ συνεχίζει να κρίνει με το μητρώο της. Ο έλεγχος
// φορολογικής ενημερότητας είναι διοικητική διασταύρωση, όχι απόφαση πληρωμής: τα
// χρηματικά chaincodes παραμένουν αυστηρά fail-closed απέναντι στην πολιτική.
func policyDebtLimiter(s *svc.Service) debtLimiter {
	var (
		mu     sync.Mutex
		value  float64
		expiry time.Time
	)
	return func() float64 {
		mu.Lock()
		defer mu.Unlock()
		if time.Now().Before(expiry) {
			return value
		}
		raw, err := s.Conn.Evaluate(config.PolicyCC, "PolicyContract:GetActivePolicy")
		if err != nil {
			s.Log.Warn("ανάγνωση ενεργής πολιτικής για το κατώφλι οφειλών απέτυχε (%v) — κρίση μόνο από το μητρώο", err)
			return value
		}
		var p struct {
			Version     string `json:"version"`
			Eligibility struct {
				MaxDebtEuros float64 `json:"maxDebtEuros"`
			} `json:"eligibility"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			s.Log.Warn("μη αναγνώσιμη ενεργή πολιτική (%v) — κρίση μόνο από το μητρώο", err)
			return value
		}
		if p.Eligibility.MaxDebtEuros != value {
			s.Log.Info("κατώφλι οφειλών από την πολιτική %s: %.2f €", p.Version, p.Eligibility.MaxDebtEuros)
		}
		value = p.Eligibility.MaxDebtEuros
		expiry = time.Now().Add(policyCacheTTL)
		return value
	}
}
