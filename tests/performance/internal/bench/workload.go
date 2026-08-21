package bench

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ── Ο ΚΑΤΑΛΟΓΟΣ ΤΩΝ ΣΥΝΑΛΛΑΓΩΝ ──────────────────────────────────────────────
//
// Ένας τύπος ανά ΚΑΤΗΓΟΡΙΑ ΚΟΣΤΟΥΣ (docs/19 Μ-1). Ο σκοπός δεν είναι να
// μετρηθούν «όλες οι λειτουργίες» — είναι να απομονωθεί ΠΟΥ πάει ο χρόνος:
//
//   ανάγνωση κλειδιού   → κάτω όριο· δεν περνά καθόλου από διάταξη
//   εγγραφή κλειδιού    → η αναφορά· ελάχιστη εκτέλεση, πλήρης κύκλος συναίνεσης
//   πλούσιο ερώτημα     → κόστος CouchDB χωρίς ευρετήριο (η υποψία του Μ-6)
//   σύνθετη ανάγνωση    → πολλαπλά GetState + σύνθεση στο chaincode
//   εγγραφή σε σύγκρουση→ MVCC υπό ταυτοχρονία· ΟΡΘΗ συμπεριφορά, όχι σφάλμα
//
// Καμία συναλλαγή του καταλόγου δεν είναι συνθετικό «ping»: όλες είναι
// ΠΡΑΓΜΑΤΙΚΕΣ συναρτήσεις των committed chaincodes, γιατί αλλιώς η μέτρηση δεν
// λέει τίποτα για ΑΥΤΟ το σύστημα.

// BuildCtx είναι ό,τι χρειάζεται ένα workload για να φτιάξει τα ορίσματά του.
type BuildCtx struct {
	RunID    string // μοναδικό ανά εκτέλεση — κάνει τις εγγραφές ιχνηλάσιμες
	Seq      int    // αύξων αριθμός δείγματος
	FarmerID string // υπαρκτός αγρότης, για τα read workloads
	Status   string // κατάσταση για τα πλούσια ερωτήματα
	KAPPer   string // περίοδος ΚΑΠ
}

// TxSpec περιγράφει έναν μετρήσιμο τύπο συναλλαγής.
type TxSpec struct {
	Name      string
	Kind      string // "evaluate" | "submit"
	Chaincode string
	Fn        string
	ClientOrg string // ΠΟΙΟΣ φορέας πρέπει να υπογράψει (το chaincode ελέγχει MSP)
	Mutating  bool   // γράφει μόνιμη κατάσταση → φράχτης σε prod
	Contended bool   // σκόπιμα χτυπά ΤΟ ΙΔΙΟ κλειδί (μέτρηση MVCC)
	Describe  string

	Build func(c BuildCtx) (args []string, transient map[string][]byte, endorsingOrgs []string)
}

// ── ΓΙΑΤΙ ΚΑΘΕ Fn ΕΧΕΙ ΠΡΟΘΕΜΑ «Contract:» ──────────────────────────────────
//
// Κάθε chaincode εδώ εξάγει ΠΟΛΛΑ contracts (FarmerContract, AuditContract,
// EntitlementQueryContract, …). Το fabric-contract-api δρομολογεί ένα σκέτο
// όνομα συνάρτησης στο ΠΡΩΤΟ contract και απαντά «Function X not found in
// contract Y» — μήνυμα που μοιάζει με χαλασμένο chaincode ενώ είναι απλώς λάθος
// διεύθυνση. Τα backends χρησιμοποιούν παντού τη μορφή «Contract:Fn»
// (π.χ. backends/opekepe/orchestrator.go:280) και το εργαλείο μέτρησης οφείλει
// να καλεί ΑΚΡΙΒΩΣ ό,τι καλεί και η παραγωγή — αλλιώς δεν μετρά την παραγωγή.

// Catalogue είναι ο κατάλογος, κλειδωμένος στο όνομα του workload.
var Catalogue = map[string]TxSpec{

	"read-policy": {
		Name:      "read-policy",
		Kind:      "evaluate",
		Chaincode: PolicyCC,
		Fn:        "PolicyContract:GetActivePolicy",
		ClientOrg: "opekepe",
		Describe:  "Ανάγνωση απλού κλειδιού (ενεργή πολιτική ΚΑΠ) — το κάτω όριο καθυστέρησης· δεν περνά από διάταξη.",
		Build: func(BuildCtx) ([]string, map[string][]byte, []string) {
			return nil, nil, nil
		},
	},

	"read-farmer": {
		Name:      "read-farmer",
		Kind:      "evaluate",
		Chaincode: EntitlementCC,
		Fn:        "FarmerContract:GetFarmer",
		ClientOrg: "opekepe",
		Describe:  "Ανάγνωση απλού κλειδιού με παράμετρο (προφίλ αγρότη κατά ΑΦΜ).",
		Build: func(c BuildCtx) ([]string, map[string][]byte, []string) {
			return []string{c.FarmerID}, nil, nil
		},
	},

	"read-entitlements": {
		Name:      "read-entitlements",
		Kind:      "evaluate",
		Chaincode: EntitlementCC,
		Fn:        "EntitlementQueryContract:GetFarmerEntitlements",
		ClientOrg: "opekepe",
		Describe:  "Σύνθετη ανάγνωση: πολλαπλά GetState + σύνθεση περίληψης δικαιωμάτων στο chaincode.",
		Build: func(c BuildCtx) ([]string, map[string][]byte, []string) {
			return []string{c.FarmerID, c.KAPPer}, nil, nil
		},
	},

	"rich-query": {
		Name:      "rich-query",
		Kind:      "evaluate",
		Chaincode: SubsidyCC,
		Fn:        "AuditContract:QueryApplicationsByStatus",
		ClientOrg: "opekepe",
		Describe:  "Πλούσιο ερώτημα CouchDB κατά κατάσταση — από 19-08-2026 καλύπτεται από index (indexDocTypeStatus, docs/28 #17).",
		Build: func(c BuildCtx) ([]string, map[string][]byte, []string) {
			return []string{c.Status}, nil, nil
		},
	},

	// Το πρώην ΧΕΙΡΟΤΕΡΟ πλούσιο ερώτημα του συστήματος: κενό status ⇒ selector
	// μόνο σε docType ⇒ ΟΛΕΣ οι αιτήσεις δικαιωμάτων. Πριν τις 19-08-2026 αυτό
	// ήταν πλήρης σάρωση της βάσης κατάστασης (η καμπύλη που έψαχνε το Μ-6).
	// Καλύπτεται πλέον από το ξεχωριστό index μόνο-σε-docType (indexDocType,
	// docs/28 #17) — το compound index (docType, status) δεν αρκούσε από μόνο
	// του γι' αυτό το ερώτημα, βλ. checkpoint memory couchdb_query_cost_dos_gap.
	"rich-query-all": {
		Name:      "rich-query-all",
		Kind:      "evaluate",
		Chaincode: EntitlementCC,
		Fn:        "EntitlementQueryContract:QueryEntitlementRequests",
		ClientOrg: "opekepe",
		Describe:  "Πλούσιο ερώτημα ΧΩΡΙΣ φίλτρο κατάστασης — πλέον καλύπτεται από index (indexDocType, docs/28 #17), όχι πια πλήρης σάρωση.",
		Build: func(BuildCtx) ([]string, map[string][]byte, []string) {
			return []string{""}, nil, nil
		},
	},

	"write-farmer": {
		Name:      "write-farmer",
		Kind:      "submit",
		Chaincode: EntitlementCC,
		Fn:        "FarmerContract:RegisterFarmer",
		ClientOrg: "opekepe",
		Mutating:  true,
		Describe:  "Η ΕΓΓΡΑΦΗ ΑΝΑΦΟΡΑΣ: δύο PutState + ένα event, ελάχιστη εκτέλεση, πλήρης κύκλος συναίνεσης.",
		Build: func(c BuildCtx) ([]string, map[string][]byte, []string) {
			return []string{benchFarmerJSON(c.RunID, c.Seq)}, nil, nil
		},
	},

	// Το ΙΔΙΟ κλειδί, από πολλά νήματα ταυτόχρονα. Στο Fabric αυτό ΔΕΝ είναι
	// αστοχία: όλες οι προτάσεις διαβάζουν την ίδια (ανύπαρκτη) έκδοση του
	// κλειδιού, όλες προσυπογράφονται, και στην επικύρωση δεσμεύεται ΜΙΑ — οι
	// υπόλοιπες απορρίπτονται με MVCC_READ_CONFLICT. Το μετράμε ρητά ώστε στην
	// έκθεση να εμφανιστεί ως ορθή συμπεριφορά με νούμερο, όχι ως σφάλμα.
	"write-contended": {
		Name:      "write-contended",
		Kind:      "submit",
		Chaincode: EntitlementCC,
		Fn:        "FarmerContract:RegisterFarmer",
		ClientOrg: "opekepe",
		Mutating:  true,
		Contended: true,
		Describe:  "Ταυτόχρονες εγγραφές στο ΙΔΙΟ κλειδί — μετρά τον ρυθμό MVCC_READ_CONFLICT (ορθή συμπεριφορά).",
		Build: func(c BuildCtx) ([]string, map[string][]byte, []string) {
			return []string{benchFarmerJSON(c.RunID, 0)}, nil, nil // ΠΑΝΤΑ seq=0 → ίδιο κλειδί
		},
	},
}

// BenchIDPrefix σημαδεύει ΚΑΘΕ εγγραφή που παράγει το εργαλείο.
//
// Το καθολικό είναι αμετάβλητο: ό,τι γράψει μια μέτρηση μένει για πάντα. Δεν
// μπορούμε να το σβήσουμε — μπορούμε όμως να το κάνουμε αναγνωρίσιμο με μία
// ματιά και φιλτραρίσιμο με ένα prefix scan. Αυτό είναι το ελάχιστο που οφείλει
// ένα εργαλείο μέτρησης σε ένα δίκτυο παραγωγής.
const BenchIDPrefix = "BENCH"

func benchFarmerJSON(runID string, seq int) string {
	id := fmt.Sprintf("%s-%s-%06d", BenchIDPrefix, runID, seq)
	f := map[string]any{
		"docType":   "farmer",
		"farmerId":  id,
		"fabricId":  "farmer_" + id,
		"fullName":  "Benchmark Synthetic " + id,
		"category":  "PROFESSIONAL", // YOUNG θα απαιτούσε πτυχίο σε IPFS — άλλο πείραμα (Μ-8)
		"birthYear": 1980,
		"active":    true,
	}
	b, _ := json.Marshal(f) //nolint:errcheck // σταθερή δομή, δεν αποτυγχάνει
	return string(b)
}

// Spec επιστρέφει ένα workload κατ' όνομα.
func Spec(name string) (TxSpec, error) {
	s, ok := Catalogue[name]
	if !ok {
		return TxSpec{}, fmt.Errorf("άγνωστο workload %q (διαθέσιμα: %s)", name, strings.Join(WorkloadNames(), ", "))
	}
	return s, nil
}

// WorkloadNames επιστρέφει τα ονόματα ταξινομημένα (ντετερμινιστική σειρά στα logs).
func WorkloadNames() []string {
	out := make([]string, 0, len(Catalogue))
	for k := range Catalogue {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// DefaultLatencySet είναι το σύνολο του Μ-1: ένας τύπος ανά κατηγορία κόστους.
func DefaultLatencySet() []string {
	return []string{"read-policy", "read-farmer", "read-entitlements", "rich-query", "rich-query-all", "write-farmer"}
}
