// ΛΠ-10 — χρονική ισχύς της ενεργής πολιτικής.
//
// Η πολιτική επιστρέφεται πάντα (ώστε οι πύλες να μπορούν να τη δείξουν και να εξηγήσουν
// τι φταίει), αλλά σφραγίζεται με TimeValidity· τα chaincodes που παίρνουν αποφάσεις
// αρνούνται να τρέξουν όταν αυτό δεν είναι ACTIVE.
package chaincodes_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/models"
	"OPEKEPE-HLF/chaincode/policy-chaincode/contracts"

	"OPEKEPE-HLF/chaincode/contracts_test/mocks"
)

// newCtxAt φτιάχνει context του οποίου ο χρόνος συναλλαγής είναι ελεγχόμενος, ώστε τα
// χρονικά όρια να δοκιμάζονται ντετερμινιστικά χωρίς αναμονή πραγματικού χρόνου.
func newCtxAt(t *testing.T, mspID string, at time.Time) (*contractapi.TransactionContext, *mocks.Stub) {
	t.Helper()
	stub := mocks.NewStub()
	stub.SetTimestamp(at)
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	ctx.SetClientIdentity(mocks.NewClientIdentity(mspID))
	return ctx, stub
}

// seedTimedPolicy γράφει την basePolicy (ισχύς 01/01/2026 → 01/01/2027) και την ορίζει ενεργή.
func seedTimedPolicy(t *testing.T, ctx *contractapi.TransactionContext) *contracts.PolicyContract {
	t.Helper()
	c := &contracts.PolicyContract{}
	seedActivePolicy(t, ctx, c, "CAP-2026-time")
	return c
}

func TestGetActivePolicyStampsTimeValidity(t *testing.T) {
	cases := []struct {
		name    string
		at      time.Time
		want    string
		wantErr string // υποσύμπλεγμα του μηνύματος TimeValidityError, "" = καμία άρνηση
	}{
		{"μέσα στο παράθυρο ισχύος", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), models.PolicyTimeActive, ""},
		{"ακριβώς στην έναρξη", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), models.PolicyTimeActive, ""},
		{"ακριβώς στη λήξη", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), models.PolicyTimeActive, ""},
		{"μετά τη λήξη", time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC), models.PolicyTimeExpired, "έληξε στις 01/01/2027"},
		{"πριν την έναρξη", time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), models.PolicyTimeNotYetEffective, "τίθεται σε ισχύ στις 01/01/2026"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Η σπορά γίνεται πάντα μέσα στο παράθυρο· μόνο η ΑΝΑΓΝΩΣΗ μετακινείται στον χρόνο.
			ctx, stub := newCtxAt(t, "OpekepeMSP", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
			c := seedTimedPolicy(t, ctx)

			stub.SetTimestamp(tc.at)
			got, err := c.GetActivePolicy(ctx)
			if err != nil {
				t.Fatalf("GetActivePolicy() error = %v — η πολιτική πρέπει να επιστρέφεται πάντα", err)
			}
			if got.TimeValidity != tc.want {
				t.Fatalf("TimeValidity = %q, want %q", got.TimeValidity, tc.want)
			}

			err = got.TimeValidityError()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("TimeValidityError() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("TimeValidityError() = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

// Το TimeValidity είναι υπολογιζόμενο κατά την ανάγνωση — αν έμπαινε στο world state θα
// «πάγωνε» η στιγμή της εγγραφής και θα έλεγε ψέματα σε κάθε επόμενη ανάγνωση.
func TestTimeValidityIsNeverPersisted(t *testing.T) {
	ctx, stub := newCtxAt(t, "OpekepeMSP", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

	p := basePolicy("CAP-2026-persist")
	p.TimeValidity = models.PolicyTimeExpired // ο καλών προσπαθεί να το επιβάλει

	c := &contracts.PolicyContract{}
	if err := c.CreatePolicy(ctx, marshal(t, p)); err != nil {
		t.Fatalf("CreatePolicy() error = %v", err)
	}

	raw := stub.State[models.PrefixPolicy+"::CAP-2026-persist"]
	if raw == nil {
		t.Fatal("η πολιτική δεν βρέθηκε στο world state")
	}
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("unmarshal stored policy: %v", err)
	}
	if v, present := stored["timeValidity"]; present {
		t.Fatalf("το timeValidity αποθηκεύτηκε στο ledger (%v) — πρέπει να είναι μόνο υπολογιζόμενο", v)
	}

	// Και η ανάγνωση αγνοεί ό,τι πέρασε ο καλών: 01/01/2026 = εντός ισχύος.
	got, err := c.GetActivePolicy(ctx)
	if err != nil {
		t.Fatalf("GetActivePolicy() error = %v", err)
	}
	if got.TimeValidity != models.PolicyTimeActive {
		t.Fatalf("TimeValidity = %q, want %q", got.TimeValidity, models.PolicyTimeActive)
	}
}

// Κενό TimeValidity = παλαιότερο policy-chaincode σε rolling deploy, όχι ληγμένη πολιτική.
// Δεν πρέπει να παγώνει το σύστημα.
func TestEmptyTimeValidityIsTolerated(t *testing.T) {
	p := basePolicy("CAP-2026-empty")
	if err := p.TimeValidityError(); err != nil {
		t.Fatalf("TimeValidityError() = %v, want nil για κενό TimeValidity", err)
	}
}
