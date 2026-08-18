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

// ── Stale cross-org endorsements ─────────────────────────────────────────────
//
// The failure these guard against: OPEKEPE reacts to a chaincode event the
// instant its own peer commits the block, and immediately submits a transaction
// the Ministry's peer must co-endorse. That peer, one machine away over the
// mesh, has not committed the same block yet, so it simulates against the
// PREVIOUS state and refuses on a precondition the ledger already satisfies.
// Without a retry the transaction is simply never created — which is how three
// farmers' entitlements were allocated on the ledger but never issued.

// refusalFrom builds the gRPC status the gateway returns when endorsement fails,
// carrying one ErrorDetail per refusing peer — the shape the predicate reads.
func refusalFrom(msg string, refusingMSPs ...string) *status.Status {
	st := status.New(codes.Aborted, "failed to collect enough transaction endorsements")
	for _, msp := range refusingMSPs {
		var err error
		st, err = st.WithDetails(&gatewaypb.ErrorDetail{MspId: msp, Message: msg})
		if err != nil {
			panic(err)
		}
	}
	return st
}

func TestRefusedOnlyByRemote_SeparatesALaggingPeerFromAPassedStep(t *testing.T) {
	const local = "OpekepeMSP"
	behind := "chaincode response 500, request 900001167_2023-2027 must be ALLOCATED before issuance, got SUBMITTED"
	replayed := "chaincode response 500, request 900001106_2023-2027 must be ALLOCATED before issuance, got COMPLETED"

	// The Ministry's peer has not committed the allocation block yet; ours has. The
	// issuance is owed, so wait for the co-endorser to catch up.
	if !refusedOnlyByRemote(refusalFrom(behind, "MinistryMSP"), local) {
		t.Error("a refusal from the co-endorser alone must be retried — our own peer would have accepted it")
	}
	// Near-identical wording, opposite meaning: our own peer refuses too, so the
	// ledger has moved PAST issuance. Retrying cannot change that, and reporting it
	// as a failure would raise a false alarm on every event replay.
	if refusedOnlyByRemote(refusalFrom(replayed, local), local) {
		t.Error("a refusal our own peer shares must fail fast — the ledger has passed this step")
	}
	if refusedOnlyByRemote(refusalFrom(behind, "MinistryMSP", local), local) {
		t.Error("our own MSP among the refusers must veto the retry")
	}
	if refusedOnlyByRemote(refusalFrom(behind), local) {
		t.Error("an endorsement failure with no attributable peer must not be retried")
	}
}

func TestStaleEndorsement_EndorsementPhaseOnly(t *testing.T) {
	// Ordering and commit failures arrive as other error types. Another proposal
	// does not fix them, so they must never be classified as stale.
	if staleEndorsement(errors.New("chaincode response 500, must be ALLOCATED"), "OpekepeMSP") {
		t.Error("a non-endorsement failure must not be classified as a stale endorsement")
	}
	if staleEndorsement(nil, "OpekepeMSP") {
		t.Error("staleEndorsement(nil) = true")
	}
}

func TestStale_OnlyForCrossOrgSubmits(t *testing.T) {
	if !Stale(&submitError{msg: "submit cc:fn: boom", stale: true}) {
		t.Error("Stale = false for an error marked stale")
	}
	if Stale(&submitError{msg: "submit cc:fn: boom"}) {
		t.Error("Stale = true for an ordinary submit failure")
	}
	if Stale(errors.New("submit cc:fn: boom")) || Stale(nil) {
		t.Error("Stale = true for an error that never went through submitOnce")
	}
}

func TestSubmitError_MessageIsUnchanged(t *testing.T) {
	// Callers (and every log line) match on this text; carrying the retry
	// classification must not alter a single byte of it.
	const want = "submit entitlement-chaincode:IssueEntitlements: chaincode response 500"
	if got := (&submitError{msg: want, stale: true}).Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
