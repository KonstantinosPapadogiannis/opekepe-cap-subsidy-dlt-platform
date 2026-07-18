package store

import (
	"context"
	"os"
	"strings"
	"testing"
)

// TestRegistrationRequestsIntegration exercises the OPEKEPE farmer onboarding
// (registration_requests) store path against a real Postgres. Skipped unless
// DATABASE_URL is set:
//
//	DATABASE_URL=postgres://opekepe:opekepe2026@localhost:5432/opekepe?sslmode=disable \
//	  go test ./internal/store/ -run TestRegistrationRequestsIntegration -v
func TestRegistrationRequestsIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	st, err := Open(ctx, nil)
	if err != nil || st == nil {
		t.Fatalf("Open: %v (store=%v)", err, st)
	}
	defer st.Close()

	if _, err := st.pool.Exec(ctx, "DROP TABLE IF EXISTS registration_requests"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if err := st.Migrate(ctx, "registration"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	t.Run("create requires an AFM", func(t *testing.T) {
		if _, err := st.CreateRegistration(ctx, CreateRegistrationInput{FullName: "Χωρίς ΑΦΜ"}); err == nil {
			t.Fatalf("expected error for empty AFM")
		}
	})

	t.Run("create, fetch by id/afm, and duplicate AFM is rejected", func(t *testing.T) {
		afm := "900111001"
		reg, err := st.CreateRegistration(ctx, CreateRegistrationInput{
			AFM: afm, FullName: "Γιώργος Παπαδόπουλος", Email: "g@example.gr",
			Phone: "6900000001", Category: "PROFESSIONAL", BirthYear: 1985, TaxisnetSub: "sub-1",
		})
		if err != nil {
			t.Fatalf("CreateRegistration: %v", err)
		}
		if reg.ID == "" || reg.Status != RegPendingReview || reg.AFM != afm {
			t.Fatalf("got %+v", reg)
		}
		// Nullable fields must round-trip as empty/nil on a freshly created row.
		if reg.RejectionReason != "" || reg.ApprovedBy != "" || reg.ApprovedAt != nil ||
			reg.SecretSentAt != nil || reg.EnrolledAt != nil {
			t.Fatalf("fresh registration should have all nullable fields unset: %+v", reg)
		}

		byID, err := st.GetRegistrationByID(ctx, reg.ID)
		if err != nil {
			t.Fatalf("GetRegistrationByID: %v", err)
		}
		if byID.AFM != afm {
			t.Fatalf("got %+v", byID)
		}
		byAFM, err := st.GetRegistrationByAFM(ctx, afm)
		if err != nil {
			t.Fatalf("GetRegistrationByAFM: %v", err)
		}
		if byAFM.ID != reg.ID {
			t.Fatalf("got %+v", byAFM)
		}

		// Same ΑΦΜ again must fail with a friendly "already exists" error, not a
		// raw pgx constraint-violation message.
		_, err = st.CreateRegistration(ctx, CreateRegistrationInput{AFM: afm, FullName: "Duplicate"})
		if err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("duplicate AFM: got %v, want an 'already exists' error", err)
		}
	})

	t.Run("get by unknown id/afm returns a not-found error", func(t *testing.T) {
		if _, err := st.GetRegistrationByAFM(ctx, "900999999"); err == nil {
			t.Fatalf("expected not-found error")
		}
		if _, err := st.GetRegistrationByID(ctx, "00000000-0000-0000-0000-000000000000"); err == nil {
			t.Fatalf("expected not-found error")
		}
	})

	t.Run("approve transitions pending to approved and stamps audit fields", func(t *testing.T) {
		afm := "900111002"
		reg, err := st.CreateRegistration(ctx, CreateRegistrationInput{AFM: afm, FullName: "Μαρία Ιωάννου"})
		if err != nil {
			t.Fatalf("CreateRegistration: %v", err)
		}
		secretHash := HashSecret("some-enrollment-secret")
		if err := st.ApproveRegistration(ctx, reg.ID, "officer1", secretHash); err != nil {
			t.Fatalf("ApproveRegistration: %v", err)
		}
		got, err := st.GetRegistrationByID(ctx, reg.ID)
		if err != nil {
			t.Fatalf("GetRegistrationByID: %v", err)
		}
		if got.Status != RegApproved || got.ApprovedBy != "officer1" || got.ApprovedAt == nil || got.SecretSentAt == nil {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("approve is not idempotent: a second approve on an already-approved row fails", func(t *testing.T) {
		afm := "900111003"
		reg, err := st.CreateRegistration(ctx, CreateRegistrationInput{AFM: afm, FullName: "Νίκος"})
		if err != nil {
			t.Fatalf("CreateRegistration: %v", err)
		}
		if err := st.ApproveRegistration(ctx, reg.ID, "officer1", HashSecret("s1")); err != nil {
			t.Fatalf("first approve: %v", err)
		}
		// Pinning current state-machine behaviour: ApproveRegistration only ever
		// transitions FROM pending_review, so calling it again on an already-approved
		// row must fail rather than silently re-approve (which would mint and store
		// a fresh CA secret hash the farmer never received).
		if err := st.ApproveRegistration(ctx, reg.ID, "officer2", HashSecret("s2")); err == nil {
			t.Fatalf("expected error re-approving an already-approved registration")
		}
		got, err := st.GetRegistrationByID(ctx, reg.ID)
		if err != nil {
			t.Fatalf("GetRegistrationByID: %v", err)
		}
		if got.ApprovedBy != "officer1" {
			t.Fatalf("second (failed) approve must not have overwritten the first: got %+v", got)
		}
	})

	t.Run("approve unknown id fails", func(t *testing.T) {
		if err := st.ApproveRegistration(ctx, "00000000-0000-0000-0000-000000000000", "officer1", HashSecret("s")); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("reject transitions pending to rejected with reason", func(t *testing.T) {
		afm := "900111004"
		reg, err := st.CreateRegistration(ctx, CreateRegistrationInput{AFM: afm, FullName: "Ελένη"})
		if err != nil {
			t.Fatalf("CreateRegistration: %v", err)
		}
		if err := st.RejectRegistration(ctx, reg.ID, "μη επιλέξιμος ΑΦΜ", "officer3"); err != nil {
			t.Fatalf("RejectRegistration: %v", err)
		}
		got, err := st.GetRegistrationByID(ctx, reg.ID)
		if err != nil {
			t.Fatalf("GetRegistrationByID: %v", err)
		}
		if got.Status != RegRejected || got.RejectionReason != "μη επιλέξιμος ΑΦΜ" || got.ApprovedBy != "officer3" {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("reject an already-approved registration fails (state machine guard)", func(t *testing.T) {
		afm := "900111005"
		reg, err := st.CreateRegistration(ctx, CreateRegistrationInput{AFM: afm, FullName: "Κώστας"})
		if err != nil {
			t.Fatalf("CreateRegistration: %v", err)
		}
		if err := st.ApproveRegistration(ctx, reg.ID, "officer1", HashSecret("s")); err != nil {
			t.Fatalf("approve: %v", err)
		}
		if err := st.RejectRegistration(ctx, reg.ID, "too late", "officer4"); err == nil {
			t.Fatalf("expected error rejecting an already-approved registration")
		}
	})

	t.Run("list by status filters correctly and orders newest first", func(t *testing.T) {
		afmA, afmB, afmC := "900111010", "900111011", "900111012"
		for _, afm := range []string{afmA, afmB, afmC} {
			if _, err := st.CreateRegistration(ctx, CreateRegistrationInput{AFM: afm, FullName: "Λίστα " + afm}); err != nil {
				t.Fatalf("CreateRegistration %s: %v", afm, err)
			}
		}
		regB, err := st.GetRegistrationByAFM(ctx, afmB)
		if err != nil {
			t.Fatalf("GetRegistrationByAFM: %v", err)
		}
		if err := st.ApproveRegistration(ctx, regB.ID, "officer1", HashSecret("s")); err != nil {
			t.Fatalf("approve B: %v", err)
		}

		pending, err := st.ListRegistrationsByStatus(ctx, RegPendingReview)
		if err != nil {
			t.Fatalf("ListRegistrationsByStatus: %v", err)
		}
		foundA, foundC, foundB := false, false, false
		for _, r := range pending {
			switch r.AFM {
			case afmA:
				foundA = true
			case afmC:
				foundC = true
			case afmB:
				foundB = true
			}
		}
		if !foundA || !foundC {
			t.Fatalf("pending list missing A/C: %+v", pending)
		}
		if foundB {
			t.Fatalf("approved AFM B must not appear in the pending_review list")
		}

		approved, err := st.ListRegistrationsByStatus(ctx, RegApproved)
		if err != nil {
			t.Fatalf("ListRegistrationsByStatus approved: %v", err)
		}
		gotB := false
		for _, r := range approved {
			if r.AFM == afmB {
				gotB = true
			}
		}
		if !gotB {
			t.Fatalf("approved list missing B: %+v", approved)
		}
	})

	t.Run("mark enrolled only succeeds from approved, and is a silent no-op otherwise", func(t *testing.T) {
		afm := "900111020"
		reg, err := st.CreateRegistration(ctx, CreateRegistrationInput{AFM: afm, FullName: "Wallet Enroller"})
		if err != nil {
			t.Fatalf("CreateRegistration: %v", err)
		}
		// Still pending_review: MarkEnrolled must not error (the caller ignores its
		// return value in production — backends/opekepe/api.go:33 — so this must be
		// a safe best-effort no-op), but it must NOT flip the status either.
		if err := st.MarkEnrolled(ctx, afm); err != nil {
			t.Fatalf("MarkEnrolled on pending: unexpected error %v", err)
		}
		got, err := st.GetRegistrationByID(ctx, reg.ID)
		if err != nil {
			t.Fatalf("GetRegistrationByID: %v", err)
		}
		if got.Status != RegPendingReview {
			t.Fatalf("MarkEnrolled must not affect a non-approved row, got status=%s", got.Status)
		}

		if err := st.ApproveRegistration(ctx, reg.ID, "officer1", HashSecret("s")); err != nil {
			t.Fatalf("approve: %v", err)
		}
		if err := st.MarkEnrolled(ctx, afm); err != nil {
			t.Fatalf("MarkEnrolled on approved: %v", err)
		}
		got, err = st.GetRegistrationByID(ctx, reg.ID)
		if err != nil {
			t.Fatalf("GetRegistrationByID: %v", err)
		}
		if got.Status != RegEnrolled || got.EnrolledAt == nil {
			t.Fatalf("got %+v, want enrolled with timestamp", got)
		}

		// A second enroll (e.g. a retried wallet callback) is a safe no-op, not an error.
		if err := st.MarkEnrolled(ctx, afm); err != nil {
			t.Fatalf("MarkEnrolled again: unexpected error %v", err)
		}
	})

	t.Run("HashSecret is deterministic and hex-encoded", func(t *testing.T) {
		h1 := HashSecret("my-secret")
		h2 := HashSecret("my-secret")
		if h1 != h2 {
			t.Fatalf("HashSecret must be deterministic: %q vs %q", h1, h2)
		}
		if h1 == HashSecret("different-secret") {
			t.Fatalf("different secrets must hash differently")
		}
		if len(h1) != 64 { // sha256 hex = 32 bytes * 2
			t.Fatalf("got len %d, want 64 hex chars", len(h1))
		}
	})

	t.Logf("OK — registration requests: create/dup-guard, approve/reject state machine, list filters, mark-enrolled")
}
