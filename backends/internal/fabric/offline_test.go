package fabric

import (
	"testing"

	"github.com/hyperledger/fabric-protos-go-apiv2/common"
	gatewaypb "github.com/hyperledger/fabric-protos-go-apiv2/gateway"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"
	"google.golang.org/protobuf/proto"
)

func mustMarshal(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	return b
}

func TestInnerProposalBytes_ExtractsNestedBytes(t *testing.T) {
	want := []byte("this-is-the-real-proposal-bytes")
	pt := &gatewaypb.ProposedTransaction{
		TransactionId: "tx1",
		Proposal:      &peer.SignedProposal{ProposalBytes: want},
	}
	got, err := innerProposalBytes(mustMarshal(t, pt))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestInnerProposalBytes_MissingProposal(t *testing.T) {
	pt := &gatewaypb.ProposedTransaction{TransactionId: "tx1"}
	_, err := innerProposalBytes(mustMarshal(t, pt))
	if err == nil {
		t.Fatal("expected an error when Proposal is absent")
	}
}

func TestInnerProposalBytes_EmptyProposalBytes(t *testing.T) {
	pt := &gatewaypb.ProposedTransaction{
		Proposal: &peer.SignedProposal{ProposalBytes: nil},
	}
	_, err := innerProposalBytes(mustMarshal(t, pt))
	if err == nil {
		t.Fatal("expected an error when ProposalBytes is empty")
	}
}

func TestInnerProposalBytes_GarbageInput(t *testing.T) {
	_, err := innerProposalBytes([]byte{0xff, 0x00, 0xff, 0x00, 0x01, 0x02})
	if err == nil {
		t.Fatal("expected an unmarshal error for garbage bytes")
	}
}

func TestInnerProposalBytes_EmptyInput(t *testing.T) {
	// proto.Unmarshal on zero bytes succeeds (it's a valid empty message), so this
	// must fail via the "carries no ProposalBytes" path, not an unmarshal error.
	_, err := innerProposalBytes(nil)
	if err == nil {
		t.Fatal("expected an error for empty input")
	}
}

func TestInnerProposalBytes_WrongMessageType(t *testing.T) {
	// A well-formed protobuf message of a DIFFERENT type: field 2 (proposal) is a
	// string here instead of an embedded SignedProposal message, so unmarshalling
	// it as ProposedTransaction must fail rather than silently misparse.
	other := &gatewaypb.ErrorDetail{Address: "peer0.evil", MspId: "x", Message: "y"}
	_, err := innerProposalBytes(mustMarshal(t, other))
	if err == nil {
		t.Fatal("expected an error when the bytes decode as an unrelated message shape")
	}
}

func TestInnerEnvelopePayload_ExtractsNestedBytes(t *testing.T) {
	want := []byte("this-is-the-real-envelope-payload")
	pt := &gatewaypb.PreparedTransaction{
		TransactionId: "tx1",
		Envelope:      &common.Envelope{Payload: want},
	}
	got, err := innerEnvelopePayload(mustMarshal(t, pt))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestInnerEnvelopePayload_MissingEnvelope(t *testing.T) {
	pt := &gatewaypb.PreparedTransaction{TransactionId: "tx1"}
	_, err := innerEnvelopePayload(mustMarshal(t, pt))
	if err == nil {
		t.Fatal("expected an error when Envelope is absent")
	}
}

func TestInnerEnvelopePayload_EmptyPayload(t *testing.T) {
	pt := &gatewaypb.PreparedTransaction{
		Envelope: &common.Envelope{Payload: nil},
	}
	_, err := innerEnvelopePayload(mustMarshal(t, pt))
	if err == nil {
		t.Fatal("expected an error when Payload is empty")
	}
}

func TestInnerEnvelopePayload_GarbageInput(t *testing.T) {
	_, err := innerEnvelopePayload([]byte{0xde, 0xad, 0xbe, 0xef, 0x03})
	if err == nil {
		t.Fatal("expected an unmarshal error for garbage bytes")
	}
}

func TestInnerEnvelopePayload_EmptyInput(t *testing.T) {
	_, err := innerEnvelopePayload(nil)
	if err == nil {
		t.Fatal("expected an error for empty input")
	}
}
