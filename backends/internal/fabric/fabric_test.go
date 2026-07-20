package fabric

import (
	"errors"
	"testing"

	gatewaypb "github.com/hyperledger/fabric-protos-go-apiv2/gateway"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCleanError_Nil(t *testing.T) {
	if got := CleanError(nil); got != "" {
		t.Fatalf("CleanError(nil) = %q, want empty string", got)
	}
}

func TestCleanError_PlainNonGRPCError(t *testing.T) {
	err := errors.New("boom")
	if got := CleanError(err); got != "boom" {
		t.Fatalf("CleanError(plain err) = %q, want %q", got, "boom")
	}
}

func TestCleanError_GRPCStatusWithoutDetails(t *testing.T) {
	err := status.Error(codes.Aborted, "generic endorsement failure")
	got := CleanError(err)
	if got != "generic endorsement failure" {
		t.Fatalf("CleanError = %q, want %q", got, "generic endorsement failure")
	}
}

func TestCleanError_GRPCStatusWithErrorDetails(t *testing.T) {
	st := status.New(codes.Aborted, "failed to endorse transaction, see attached details for more info")
	stWithDetails, err := st.WithDetails(&gatewaypb.ErrorDetail{
		Address: "peer0.opekepe:7051",
		MspId:   "OpekepeMSP",
		Message: "request X already allocated",
	})
	if err != nil {
		t.Fatalf("failed to build fixture: %v", err)
	}

	got := CleanError(stWithDetails.Err())
	if got != "failed to endorse transaction, see attached details for more info: request X already allocated" {
		t.Fatalf("CleanError did not surface the chaincode detail message, got: %q", got)
	}
}

func TestCleanError_GRPCStatusWithMultipleErrorDetails(t *testing.T) {
	st := status.New(codes.Aborted, "endorsement failed")
	stWithDetails, err := st.WithDetails(
		&gatewaypb.ErrorDetail{Address: "peer0.opekepe:7051", MspId: "OpekepeMSP", Message: "reason A"},
		&gatewaypb.ErrorDetail{Address: "peer0.aade:7051", MspId: "AadeMSP", Message: "reason B"},
	)
	if err != nil {
		t.Fatalf("failed to build fixture: %v", err)
	}

	got := CleanError(stWithDetails.Err())
	if got != "endorsement failed: reason A: reason B" {
		t.Fatalf("CleanError did not concatenate every detail message, got: %q", got)
	}
}

func TestIsMVCC(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil error", nil, false},
		{"unrelated error", errors.New("connection refused"), false},
		{"MVCC conflict message", errors.New("failed to commit: MVCC_READ_CONFLICT"), true},
		{"MVCC substring within a longer message", errors.New("submit tx: endorsement mismatch: MVCC_READ_CONFLICT on key foo"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isMVCC(tc.err); got != tc.want {
				t.Errorf("isMVCC(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
