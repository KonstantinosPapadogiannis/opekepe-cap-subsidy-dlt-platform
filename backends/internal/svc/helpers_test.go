package svc

import (
	"errors"
	"testing"

	"github.com/hyperledger/fabric-gateway/pkg/client"
)

func TestShort(t *testing.T) {
	long := "0123456789abcdefghij"
	if got := Short(long); got != "0123456789ab…" {
		t.Errorf("Short(long) = %q, want first 12 chars + ellipsis", got)
	}
	if got := Short("short"); got != "short" {
		t.Errorf("Short(short) = %q, want unchanged", got)
	}
}

func TestBenign(t *testing.T) {
	// nil is benign; idempotency/ordering guards from the chaincode are benign
	// (they mean the flow already advanced), genuine failures are not.
	if !Benign(nil) {
		t.Error("Benign(nil) = false, want true")
	}
	benign := []string{
		"application X already exists",
		"farmer 800 already registered",
		"request must be ALLOCATED before issuance",
		"request X is in terminal status COMPLETED",
		"payment order for X is not PENDING or REPROCESS",
		"regional land data must be recorded before LPIS",
	}
	for _, m := range benign {
		if !Benign(errors.New(m)) {
			t.Errorf("Benign(%q) = false, want true", m)
		}
	}
	for _, m := range []string{"connection refused", "MVCC_READ_CONFLICT", "permission denied"} {
		if Benign(errors.New(m)) {
			t.Errorf("Benign(%q) = true, want false", m)
		}
	}
}

func TestUnmarshalAndJSON(t *testing.T) {
	type payload struct {
		A string `json:"a"`
		N int    `json:"n"`
	}
	// JSON round-trips through Unmarshal via a ChaincodeEvent payload.
	raw := JSON(payload{A: "hello", N: 7})
	var got payload
	if !Unmarshal(&client.ChaincodeEvent{Payload: raw}, &got) {
		t.Fatal("Unmarshal returned false for valid payload")
	}
	if got.A != "hello" || got.N != 7 {
		t.Errorf("decoded = %+v, want {hello 7}", got)
	}
	// Malformed payload → false, no panic.
	if Unmarshal(&client.ChaincodeEvent{Payload: []byte("{not json")}, &got) {
		t.Error("Unmarshal returned true for malformed payload")
	}
	// JSONString mirrors JSON.
	if JSONString(payload{A: "x", N: 1}) != string(JSON(payload{A: "x", N: 1})) {
		t.Error("JSONString and JSON disagree")
	}
}

// TestBenign_StaleEndorsementIsNotBenign pins the classification that let an
// entitlement issuance disappear without a trace.
//
// A co-endorsing peer that is behind refuses the proposal with the SAME wording
// as a replay guard — "must be ALLOCATED before issuance, got SUBMITTED" — so
// the substring match filed a step that never ran under "the flow already
// advanced" and logged it at debug level. Both readings share the text; only the
// error's own classification tells them apart.
func TestBenign_StaleEndorsementIsNotBenign(t *testing.T) {
	const msg = "submit entitlement-chaincode:IssueEntitlements: chaincode response 500, " +
		"request 900001167_2023-2027 must be ALLOCATED before issuance, got SUBMITTED"

	// Same text, no marker: a genuine replay guard, still benign.
	if !Benign(errors.New(msg)) {
		t.Error("an unmarked precondition guard must stay benign")
	}
	// Same text, exhausted cross-org retries: the issuance is still owed.
	if Benign(staleErr{msg}) {
		t.Error("a stale endorsement must be reported as a failure, not skipped at debug level")
	}
}

// staleErr mimics the error a cross-org submit returns once its retries are
// exhausted (fabric.Stale reports true for it).
type staleErr struct{ msg string }

func (e staleErr) Error() string { return e.msg }
func (e staleErr) Stale() bool   { return true }
