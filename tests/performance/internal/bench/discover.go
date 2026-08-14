package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
)

// DiscoverFarmerID βρίσκει έναν ΥΠΑΡΚΤΟ αγρότη στο ζωντανό καθολικό.
//
// ΓΙΑΤΙ ΥΠΑΡΧΕΙ: τα workloads ανάγνωσης χρειάζονται πραγματικό κλειδί. Ένα ΑΦΜ
// σταθερό στον κώδικα δουλεύει σε ΕΝΑ στιγμιότυπο και σπάει σιωπηλά σε κάθε άλλο —
// και τότε η μέτρηση δεν αποτυγχάνει, απλώς μετράει τη διαδρομή σφάλματος
// («not found»), που είναι φθηνότερη από την κανονική. Δηλαδή δίνει ΨΕΥΤΙΚΑ
// ΓΡΗΓΟΡΟΥΣ αριθμούς. Αυτό είναι χειρότερο από αποτυχία, γι' αυτό το κλειδί
// ανακαλύπτεται από το ίδιο το καθολικό σε κάθε εκτέλεση.
//
// Σειρά αναζήτησης: αιτήσεις δικαιωμάτων → αιτήσεις ενίσχυσης. Αν το καθολικό
// είναι άδειο, επιστρέφει σφάλμα με σαφή οδηγία αντί για σιωπηλή προεπιλογή.
func DiscoverFarmerID(ctx context.Context, c *Conn) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	type probe struct {
		cc, fn, arg string
	}
	probes := []probe{
		{EntitlementCC, "EntitlementQueryContract:QueryEntitlementRequests", ""},
		{SubsidyCC, "AuditContract:QueryApplicationsByStatus", "SUBMITTED"},
		{SubsidyCC, "AuditContract:QueryApplicationsByStatus", "APPROVED"},
	}
	for _, p := range probes {
		raw, err := c.network.GetContract(p.cc).EvaluateWithContext(callCtx, p.fn, client.WithArguments(p.arg))
		if err != nil {
			continue
		}
		if id := firstFarmerID(raw); id != "" {
			return id, nil
		}
	}
	return "", fmt.Errorf(
		"δεν βρέθηκε κανένας αγρότης στο καθολικό — σπείρε δεδομένα (tests/harness/drive-showcase.sh)\n" +
			"  ή δώσε ρητά BENCH_FARMER_ID=<ΑΦΜ>")
}

// firstFarmerID βγάζει το πρώτο farmerId από απάντηση που μπορεί να είναι είτε
// πίνακας εγγράφων είτε διπλά κωδικοποιημένο JSON string (και οι δύο μορφές
// εμφανίζονται στα contracts).
func firstFarmerID(raw []byte) string {
	var docs []map[string]any
	if err := json.Unmarshal(raw, &docs); err == nil {
		for _, d := range docs {
			if id, ok := d["farmerId"].(string); ok && id != "" {
				return id
			}
		}
		return ""
	}
	var inner string
	if err := json.Unmarshal(raw, &inner); err == nil {
		return firstFarmerID([]byte(inner))
	}
	return ""
}
