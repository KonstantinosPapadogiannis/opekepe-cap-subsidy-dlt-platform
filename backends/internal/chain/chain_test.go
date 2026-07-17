package chain

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The chain package is a set of DTOs mapping chaincode event payloads and function
// inputs to Go structs. The contract that matters is that they marshal to the JSON
// shape the chaincode expects and round-trip losslessly. Rather than exhaustively
// enumerating all ~32 types, this exercises a representative sample across the
// three families (event, function input, private-data) with a generic round-trip.
func roundTrip[T any](t *testing.T, name string, v T) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("%s marshal: %v", name, err)
	}
	var back T
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("%s unmarshal: %v", name, err)
	}
	if !reflect.DeepEqual(v, back) {
		t.Errorf("%s did not round-trip: %+v != %+v", name, v, back)
	}
}

func TestChainTypesRoundTrip(t *testing.T) {
	roundTrip(t, "EligibilityAssessed", EligibilityAssessed{
		ApplicationID: "APP-1", FarmerID: "800000001", FinalAmount: 1234.56,
		Excluded: false, RequiresEscalation: true,
	})
	roundTrip(t, "FarmerVerificationInput", FarmerVerificationInput{
		RequestID: "800000001_2023-2027", FarmerID: "800000001", Status: "APPROVED",
		ConfirmedCategory: "YOUNG", TaxCompliant: true, InsuranceActive: true,
	})
	roundTrip(t, "PaymentRecordInput", PaymentRecordInput{
		ApplicationID: "APP-1", Status: "EXECUTED", ExecutedAmount: 585.0, TransactionRef: "BANK-1",
	})
	roundTrip(t, "PaymentCompleted", PaymentCompleted{})
}

func TestEligibilityAssessedJSONShape(t *testing.T) {
	// Guard the exact JSON field names the chaincode emits/consumes — a rename here
	// would silently break event decoding across the backends.
	b, _ := json.Marshal(EligibilityAssessed{ApplicationID: "APP-1", RequiresEscalation: true})
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"applicationId", "farmerId", "finalAmount", "excluded", "requiresEscalation"} {
		if _, ok := m[key]; !ok {
			t.Errorf("EligibilityAssessed JSON missing key %q", key)
		}
	}
}
