package main

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"opekepe/backends/internal/regclient"
)

// Ο κανόνας «ένας αγρότης, μία εγγραφή, ένα wallet» δοκιμασμένος στο σημείο όπου
// ζει: τις δύο καθαρές συναρτήσεις απόφασης του onboarding_guard.go.
//
// Ο λόγος που ελέγχεται ΕΔΩ και όχι μόνο end-to-end είναι ότι το πραγματικό
// περιστατικό δεν ήταν λάθος υλοποίησης — ήταν ένας κανόνας που ΔΕΝ ΕΙΧΕ ΓΡΑΦΤΕΙ
// πουθενά, οπότε κανένα test δεν μπορούσε να τον χάσει. Τώρα που είναι γραμμένος,
// η κάθε μετάβαση κατάστασης έχει μια γραμμή που την προσέχει.

func regWith(status string) *RegistrationRequest {
	return &RegistrationRequest{AFM: "900000484", Status: status}
}

func TestEvaluateRegistration(t *testing.T) {
	notFound := regclient.ErrNotFound

	t.Run("καινούριος πολίτης χωρίς γραμμή επιτρέπεται", func(t *testing.T) {
		d := evaluateRegistration(nil, notFound)
		if !d.Allowed || d.Code != codeMayRegister {
			t.Fatalf("ο πολίτης χωρίς προηγούμενη αίτηση πρέπει να μπορεί να εγγραφεί: %+v", d)
		}
		if d.httpStatus() != http.StatusOK {
			t.Fatalf("μια επιτρεπτή απόφαση δεν είναι σύγκρουση: %d", d.httpStatus())
		}
	})

	t.Run("ήδη εγγεγραμμένος απαγορεύεται ρητά", func(t *testing.T) {
		d := evaluateRegistration(regWith(RegEnrolled), nil)
		if d.Allowed {
			t.Fatal("ΤΟ ΠΕΡΙΣΤΑΤΙΚΟ: αγρότης με ολοκληρωμένη εγγραφή και wallet ξαναγράφτηκε")
		}
		if d.Code != codeAlreadyEnrolled || d.httpStatus() != http.StatusConflict {
			t.Fatalf("λάθος κωδικός/κατάσταση: %s %d", d.Code, d.httpStatus())
		}
		// Το μήνυμα φτάνει αυτούσιο στον αγρότη· αν αδειάσει, η οθόνη μένει κενή.
		if d.Title == "" || d.Message == "" || d.Action == "" {
			t.Fatalf("η άρνηση πρέπει να λέει τι συμβαίνει ΚΑΙ τι να κάνει: %+v", d)
		}
	})

	t.Run("εκκρεμής και εγκεκριμένος επίσης απαγορεύονται, με διαφορετικό λόγο", func(t *testing.T) {
		pending := evaluateRegistration(regWith(RegPendingReview), nil)
		if pending.Allowed || pending.Code != codePendingReview {
			t.Fatalf("δεύτερη αίτηση όσο εκκρεμεί η πρώτη: %+v", pending)
		}
		approved := evaluateRegistration(regWith(RegApproved), nil)
		if approved.Allowed || approved.Code != codeAwaitingEnrolment {
			t.Fatalf("νέα αίτηση ενώ έχει ήδη σταλεί κωδικός έκδοσης: %+v", approved)
		}
		if pending.Message == approved.Message {
			t.Fatal("δύο διαφορετικές καταστάσεις δεν επιτρέπεται να δίνουν το ίδιο μήνυμα")
		}
	})

	t.Run("η απόρριψη ΔΕΝ είναι ισόβια", func(t *testing.T) {
		d := evaluateRegistration(regWith(RegRejected), nil)
		if !d.Allowed || d.Code != codePreviouslyRejected {
			t.Fatalf("ένα θολό δικαιολογητικό δεν κλειδώνει τον αγρότη έξω για πάντα: %+v", d)
		}
	})

	t.Run("βλάβη μητρώου αρνείται — δεν διαβάζεται ως «καμία εγγραφή»", func(t *testing.T) {
		d := evaluateRegistration(nil, errors.New("registry: unreachable"))
		if d.Allowed {
			t.Fatal("μια πεσμένη βάση δεν επιτρέπεται να ξανανοίγει την πόρτα που κλείνει ο κανόνας")
		}
		if d.Code != codeRegistryDown {
			t.Fatalf("η βλάβη πρέπει να ξεχωρίζει από την άρνηση: %s", d.Code)
		}
	})

	t.Run("άγνωστη κατάσταση αρνείται (fail closed)", func(t *testing.T) {
		if d := evaluateRegistration(regWith("something_new"), nil); d.Allowed {
			t.Fatal("μια κατάσταση που δεν αποφασίστηκε εδώ δεν περνά επειδή δεν την προβλέψαμε")
		}
	})
}

func TestCheckEnrolmentAllowed(t *testing.T) {
	t.Run("μόνο το approved ανοίγει το παράθυρο έκδοσης", func(t *testing.T) {
		if err := checkEnrolmentAllowed(regWith(RegApproved), nil); err != nil {
			t.Fatalf("ο εγκεκριμένος αγρότης πρέπει να μπορεί να εκδώσει πιστοποιητικό: %v", err)
		}
	})

	t.Run("το enrolled το κλείνει — ο κωδικός email γίνεται μιας χρήσης", func(t *testing.T) {
		// ΤΟ ΠΕΡΙΣΤΑΤΙΚΟ: το Fabric CA τρέχει με maxenrollments -1, οπότε το ίδιο
		// (farmer_<ΑΦΜ>, secret) εκδίδει καινούριο πιστοποιητικό για πάντα. Αυτή η
		// γραμμή είναι όλο το «μία φορά» του συστήματος.
		err := checkEnrolmentAllowed(regWith(RegEnrolled), nil)
		if !errors.Is(err, errEnrolmentClosed) {
			t.Fatalf("δεύτερο πιστοποιητικό για ήδη εγγεγραμμένο ΑΦΜ: %v", err)
		}
	})

	t.Run("χωρίς έγκριση δεν εκδίδεται τίποτα", func(t *testing.T) {
		for _, st := range []string{RegPendingReview, RegRejected, "unknown"} {
			if err := checkEnrolmentAllowed(regWith(st), nil); !errors.Is(err, errNoApprovedRegistration) {
				t.Fatalf("κατάσταση %q: %v", st, err)
			}
		}
		if err := checkEnrolmentAllowed(nil, regclient.ErrNotFound); !errors.Is(err, errNoApprovedRegistration) {
			t.Fatalf("ΑΦΜ χωρίς καμία αίτηση: %v", err)
		}
	})
}

// Η ανάκτηση είναι ο ΜΟΝΟΣ δρόμος πίσω, και ο κύκλος πρέπει να κλείνει ξανά.
func TestEnrolmentWindowLifecycle(t *testing.T) {
	reg := regWith(RegPendingReview)

	if err := checkEnrolmentAllowed(reg, nil); err == nil {
		t.Fatal("κλειστό όσο εκκρεμεί")
	}
	reg.Status = RegApproved // ο υπάλληλος ενέκρινε
	if err := checkEnrolmentAllowed(reg, nil); err != nil {
		t.Fatalf("ανοιχτό μετά την έγκριση: %v", err)
	}
	reg.Status = RegEnrolled // η έκδοση έκλεισε το παράθυρο (onEnrolled → markEnrolled)
	now := time.Now()
	reg.EnrolledAt = &now
	if err := checkEnrolmentAllowed(reg, nil); !errors.Is(err, errEnrolmentClosed) {
		t.Fatalf("κλειστό μετά την πρώτη έκδοση: %v", err)
	}
	if d := evaluateRegistration(reg, nil); d.Allowed {
		t.Fatal("και καμία νέα αίτηση εγγραφής από εδώ και πέρα")
	}

	// recovery.go: απενεργοποιεί το παλιό κλειδί on-chain και ξανανοίγει το παράθυρο.
	reg.Status = RegApproved
	if err := checkEnrolmentAllowed(reg, nil); err != nil {
		t.Fatalf("η ανάκτηση πρέπει να ξανανοίγει: %v", err)
	}
	// Το enrolled_at επιβιώνει: είναι αυτό που λέει στο onEnrolled (api.go) ότι
	// πρόκειται για ανάκτηση και όχι για πρώτη εγγραφή, ώστε να τρέξει
	// ReactivateFarmer αντί για σκέτο MarkEnrolled.
	if reg.EnrolledAt == nil {
		t.Fatal("το ίχνος της πρώτης εγγραφής δεν επιτρέπεται να χαθεί στην ανάκτηση")
	}
}
