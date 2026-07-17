// Package mocks provides a minimal hand-rolled shim.ChaincodeStubInterface and
// cid.ClientIdentity for driving chaincode contract logic without a live Fabric
// peer. No shimtest.MockStub ships with the fabric-chaincode-go/v2 version this
// repo pins (v2.0.0-20240618210511-f7903324a8af) — only the pre-v2 module has
// one — so this fills that gap with just the methods the contracts under test
// actually call.
package mocks

import (
	"time"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Stub implements shim.ChaincodeStubInterface. Embedding the interface as a nil
// field satisfies the full (30+ method) contract at compile time; any method not
// overridden below panics on a nil-interface call if a test exercises it — a
// deliberate signal to add a real override rather than return a silent wrong answer.
type Stub struct {
	shim.ChaincodeStubInterface

	State  map[string][]byte
	TxID   string
	Events map[string][]byte
}

func NewStub() *Stub {
	return &Stub{State: map[string][]byte{}, TxID: "tx-mock-1", Events: map[string][]byte{}}
}

func (s *Stub) GetState(key string) ([]byte, error) {
	return s.State[key], nil
}

func (s *Stub) PutState(key string, value []byte) error {
	s.State[key] = value
	return nil
}

func (s *Stub) GetTxID() string {
	return s.TxID
}

func (s *Stub) GetTxTimestamp() (*timestamppb.Timestamp, error) {
	return timestamppb.New(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)), nil
}

func (s *Stub) SetEvent(name string, payload []byte) error {
	s.Events[name] = payload
	return nil
}
