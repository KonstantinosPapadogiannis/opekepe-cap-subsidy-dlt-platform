// Package mocks provides a minimal hand-rolled shim.ChaincodeStubInterface and
// cid.ClientIdentity for driving chaincode contract logic without a live Fabric
// peer. No shimtest.MockStub ships with the fabric-chaincode-go/v2 version this
// repo pins (v2.0.0-20240618210511-f7903324a8af) — only the pre-v2 module has
// one — so this fills that gap with just the methods the contracts under test
// actually call.
package mocks

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-protos-go-apiv2/ledger/queryresult"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Stub implements shim.ChaincodeStubInterface. Embedding the interface as a nil
// field satisfies the full (30+ method) contract at compile time; any method not
// overridden below panics on a nil-interface call if a test exercises it — a
// deliberate signal to add a real override rather than return a silent wrong answer.
//
// Backing state is deliberately in-memory and faithful to real Fabric semantics
// where it matters for the contracts under test: composite keys use the real
// \x00-delimited encoding (so CreateCompositeKey/SplitCompositeKey round-trip and
// partial-composite range scans behave correctly), and every PutState/DelState is
// appended to a per-key History so GetHistoryForKey returns an ordered audit trail.
type Stub struct {
	shim.ChaincodeStubInterface

	State   map[string][]byte
	Events  map[string][]byte
	History map[string][]*queryresult.KeyModification
	// PrivateData is keyed by collection → key → value (PDC writes).
	PrivateData map[string]map[string][]byte
	// Endorsements records SetStateValidationParameter calls (key → serialized SBE
	// policy). This is a plain recorder, NOT a real state-based-endorsement engine.
	Endorsements map[string][]byte
	// Transient is the transient data map returned by GetTransient; set it before
	// invoking a contract that reads PDC transient input.
	Transient map[string][]byte
	// InvokeChaincodeFunc lets a test stub cross-chaincode calls (e.g. entitlement→
	// policy). nil → InvokeChaincode returns a 500 "not stubbed" response.
	InvokeChaincodeFunc func(name string, args [][]byte, channel string) *peer.Response

	TxID      string
	ChannelID string
	ts        time.Time
}

func NewStub() *Stub {
	return &Stub{
		State:        map[string][]byte{},
		Events:       map[string][]byte{},
		History:      map[string][]*queryresult.KeyModification{},
		PrivateData:  map[string]map[string][]byte{},
		Endorsements: map[string][]byte{},
		Transient:    map[string][]byte{},
		TxID:         "tx-mock-1",
		ChannelID:    "opekepe-channel",
		ts:           time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

// NextTx simulates committing the current transaction and starting a new one:
// it advances the TxID and the tx timestamp by one second. Call it between logical
// transactions in a multi-step test so GetHistoryForKey yields distinct, ordered
// entries (real Fabric assigns each transaction its own id and commit time).
func (s *Stub) NextTx(txID string) {
	s.TxID = txID
	s.ts = s.ts.Add(time.Second)
}

// SetTimestamp overrides the transaction timestamp returned by GetTxTimestamp. Tests
// use it to drive time-gated logic (campaign deadlines) deterministically, without
// waiting real wall-clock time.
func (s *Stub) SetTimestamp(t time.Time) { s.ts = t }

func (s *Stub) GetState(key string) ([]byte, error) {
	return s.State[key], nil
}

func (s *Stub) PutState(key string, value []byte) error {
	// copy so a later caller mutation of value can't retroactively alter history
	v := append([]byte(nil), value...)
	s.State[key] = v
	s.History[key] = append(s.History[key], &queryresult.KeyModification{
		TxId:      s.TxID,
		Value:     v,
		Timestamp: timestamppb.New(s.ts),
		IsDelete:  false,
	})
	return nil
}

func (s *Stub) DelState(key string) error {
	delete(s.State, key)
	s.History[key] = append(s.History[key], &queryresult.KeyModification{
		TxId:      s.TxID,
		Timestamp: timestamppb.New(s.ts),
		IsDelete:  true,
	})
	return nil
}

func (s *Stub) GetTxID() string { return s.TxID }

func (s *Stub) GetChannelID() string { return s.ChannelID }

func (s *Stub) GetTxTimestamp() (*timestamppb.Timestamp, error) {
	return timestamppb.New(s.ts), nil
}

func (s *Stub) SetEvent(name string, payload []byte) error {
	s.Events[name] = payload
	return nil
}

func (s *Stub) GetTransient() (map[string][]byte, error) {
	return s.Transient, nil
}

func (s *Stub) PutPrivateData(collection, key string, value []byte) error {
	if s.PrivateData[collection] == nil {
		s.PrivateData[collection] = map[string][]byte{}
	}
	s.PrivateData[collection][key] = append([]byte(nil), value...)
	return nil
}

func (s *Stub) SetStateValidationParameter(key string, ep []byte) error {
	s.Endorsements[key] = append([]byte(nil), ep...)
	return nil
}

func (s *Stub) InvokeChaincode(name string, args [][]byte, channel string) *peer.Response {
	if s.InvokeChaincodeFunc == nil {
		return &peer.Response{Status: 500, Message: "InvokeChaincode not stubbed in test: " + name}
	}
	return s.InvokeChaincodeFunc(name, args, channel)
}

// CreateCompositeKey delegates to the real shim implementation so the \x00
// delimiting is byte-identical to production and round-trips with SplitCompositeKey.
func (s *Stub) CreateCompositeKey(objectType string, attributes []string) (string, error) {
	return shim.CreateCompositeKey(objectType, attributes)
}

// SplitCompositeKey mirrors the (unexported) real shim implementation: skip the
// leading namespace byte, then split on the \x00 delimiter.
func (s *Stub) SplitCompositeKey(compositeKey string) (string, []string, error) {
	const delim = "\x00"
	if len(compositeKey) == 0 || compositeKey[0] != 0x00 {
		return "", nil, fmt.Errorf("invalid composite key %q", compositeKey)
	}
	parts := strings.Split(compositeKey[1:], delim)
	// trailing delimiter produces a final empty element — drop it
	if n := len(parts); n > 0 && parts[n-1] == "" {
		parts = parts[:n-1]
	}
	if len(parts) == 0 {
		return "", nil, fmt.Errorf("empty composite key")
	}
	return parts[0], parts[1:], nil
}

// GetStateByRange returns [startKey, endKey) in sorted key order. An empty endKey
// means "open-ended" (all keys >= startKey), matching the real shim contract.
func (s *Stub) GetStateByRange(startKey, endKey string) (shim.StateQueryIteratorInterface, error) {
	var items []*queryresult.KV
	for _, k := range s.sortedKeys() {
		if k < startKey {
			continue
		}
		if endKey != "" && k >= endKey {
			continue
		}
		items = append(items, &queryresult.KV{Key: k, Value: s.State[k]})
	}
	return &kvIterator{items: items}, nil
}

// GetStateByPartialCompositeKey returns every entry whose key begins with the
// composite prefix built from objectType + the supplied leading attributes.
func (s *Stub) GetStateByPartialCompositeKey(objectType string, keys []string) (shim.StateQueryIteratorInterface, error) {
	prefix, err := shim.CreateCompositeKey(objectType, keys)
	if err != nil {
		return nil, err
	}
	var items []*queryresult.KV
	for _, k := range s.sortedKeys() {
		if strings.HasPrefix(k, prefix) {
			items = append(items, &queryresult.KV{Key: k, Value: s.State[k]})
		}
	}
	return &kvIterator{items: items}, nil
}

// GetHistoryForKey returns the ordered (oldest-first) modification history for a
// key, as accumulated by PutState/DelState.
func (s *Stub) GetHistoryForKey(key string) (shim.HistoryQueryIteratorInterface, error) {
	return &historyIterator{items: s.History[key]}, nil
}

// GetQueryResult runs a deliberately-minimal CouchDB Mango matcher — NOT a full
// query engine. It supports exactly the two selector forms the AuditContract uses:
// top-level field equality ({"field":"value"}) and a single array membership test
// ({"field":{"$elemMatch":{"$eq":"value"}}}). Every JSON document in State is
// decoded and matched; matches are returned in sorted key order.
func (s *Stub) GetQueryResult(query string) (shim.StateQueryIteratorInterface, error) {
	var q struct {
		Selector map[string]json.RawMessage `json:"selector"`
	}
	if err := json.Unmarshal([]byte(query), &q); err != nil {
		return nil, fmt.Errorf("mock GetQueryResult: bad query JSON: %w", err)
	}

	var items []*queryresult.KV
	for _, k := range s.sortedKeys() {
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(s.State[k], &doc); err != nil {
			continue // non-JSON state entries (e.g. composite index markers) never match
		}
		if selectorMatches(q.Selector, doc) {
			items = append(items, &queryresult.KV{Key: k, Value: s.State[k]})
		}
	}
	return &kvIterator{items: items}, nil
}

func (s *Stub) sortedKeys() []string {
	keys := make([]string, 0, len(s.State))
	for k := range s.State {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// selectorMatches reports whether doc satisfies every clause of a Mango selector,
// supporting the two forms documented on GetQueryResult.
func selectorMatches(selector map[string]json.RawMessage, doc map[string]json.RawMessage) bool {
	for field, want := range selector {
		got, ok := doc[field]
		if !ok {
			return false
		}
		// $elemMatch/$eq array-membership form
		var em struct {
			ElemMatch struct {
				Eq json.RawMessage `json:"$eq"`
			} `json:"$elemMatch"`
		}
		if json.Unmarshal(want, &em) == nil && len(em.ElemMatch.Eq) > 0 {
			var arr []json.RawMessage
			if json.Unmarshal(got, &arr) != nil {
				return false
			}
			found := false
			for _, el := range arr {
				if jsonEqual(el, em.ElemMatch.Eq) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
			continue
		}
		// top-level equality
		if !jsonEqual(got, want) {
			return false
		}
	}
	return true
}

// jsonEqual compares two raw JSON values by their decoded form, so "1" and "1.0"
// or key-ordering differences don't cause spurious mismatches.
func jsonEqual(a, b json.RawMessage) bool {
	var av, bv any
	if json.Unmarshal(a, &av) != nil || json.Unmarshal(b, &bv) != nil {
		return false
	}
	return fmt.Sprintf("%v", av) == fmt.Sprintf("%v", bv)
}

// ── iterators ──────────────────────────────────────────────────────────────

type kvIterator struct {
	items []*queryresult.KV
	idx   int
}

func (it *kvIterator) HasNext() bool { return it.idx < len(it.items) }
func (it *kvIterator) Close() error  { return nil }
func (it *kvIterator) Next() (*queryresult.KV, error) {
	kv := it.items[it.idx]
	it.idx++
	return kv, nil
}

type historyIterator struct {
	items []*queryresult.KeyModification
	idx   int
}

func (it *historyIterator) HasNext() bool { return it.idx < len(it.items) }
func (it *historyIterator) Close() error  { return nil }
func (it *historyIterator) Next() (*queryresult.KeyModification, error) {
	mod := it.items[it.idx]
	it.idx++
	return mod, nil
}
