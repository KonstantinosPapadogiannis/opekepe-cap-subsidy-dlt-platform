package main

import (
	"context"
	"errors"
	"net/http"

	"opekepe/backends/internal/regclient"
)

// Ο κανόνας «ένας αγρότης, μία εγγραφή, ένα wallet» — δηλωμένος ΜΙΑ φορά.
//
// ── ΤΟ ΕΥΡΗΜΑ ────────────────────────────────────────────────────────────────
//
// Ένας αγρότης που είχε ολοκληρώσει τα πάντα — αίτηση, έγκριση, έκδοση
// πιστοποιητικού, είσοδο στην πύλη — ξαναπήγε από την αρχή στο Taxisnet και
// ΞΑΝΑΕΒΓΑΛΕ ταυτότητα. Δεν ήταν μία τρύπα αλλά τρεις, στη σειρά:
//
//	① Το /api/farmer/enroll δεν ρωτούσε ΚΑΝΕΝΑΝ πριν μιλήσει στην Αρχή
//	  Πιστοποίησης. Δεν κοίταζε αν το ΑΦΜ έχει εγκεκριμένη αίτηση, ούτε αν έχει
//	  ήδη εκδώσει πιστοποιητικό. Ήταν σκέτος αναμεταδότης προς το CA.
//	② Το Fabric CA τρέχει με maxenrollments: -1. Ο «κωδικός μίας χρήσης» του
//	  email δεν είναι μιας χρήσης: εκδίδει καινούριο πιστοποιητικό όσες φορές
//	  του ζητηθεί, για πάντα. Στα logs φαίνεται καθαρά — το ίδιο ΑΦΜ έκανε
//	  enroll δύο και τρεις φορές μέσα σε λεπτά.
//	③ Η πύλη άφηνε τον ήδη εγγεγραμμένο να διασχίσει ΟΛΟΚΛΗΡΗ τη διαδρομή
//	  εγγραφής — Taxisnet, φόρμα, ακόμη και μεταφόρτωση πτυχίου στο IPFS — και
//	  μάθαινε ότι απαγορεύεται μόνο στο τέλος, από ένα 409 της βάσης.
//
// Η βάση κρατούσε: το μερικό μοναδικό ευρετήριο (ένα ΕΝΕΡΓΟ ΑΦΜ) εμπόδισε τη
// δεύτερη γραμμή. Αυτό που ΔΕΝ κρατούσε τίποτα ήταν η έκδοση της ταυτότητας.
//
// ── Η ΑΡΧΗ ───────────────────────────────────────────────────────────────────
//
// Η κατάσταση της αίτησης ΕΙΝΑΙ η άδεια:
//
//	(καμία γραμμή)   → επιτρέπεται εγγραφή
//	pending_review   → εκκρεμεί· καμία νέα αίτηση, κανένα πιστοποιητικό
//	approved         → το ΜΟΝΑΔΙΚΟ παράθυρο έκδοσης πιστοποιητικού είναι ανοιχτό
//	enrolled         → κλειστό: έχει wallet· ούτε νέα εγγραφή ούτε νέο πιστοποιητικό
//	rejected         → επιτρέπεται νέα αίτηση (η απόρριψη δεν είναι ισόβια)
//
// Ο ΜΟΝΟΣ δρόμος από `enrolled` πίσω σε `approved` είναι η ανάκτηση χαμένου
// wallet (recovery.go), που πρώτα απενεργοποιεί on-chain το παλιό κλειδί.
//
// Οι δύο συναρτήσεις παρακάτω είναι η ίδια αρχή ιδωμένη από δύο πόρτες, και
// γι' αυτό ζουν μαζί: αν κάποιος αλλάξει τη μία χωρίς την άλλη, θα το δει.

// onboardingCode is the machine-readable reason a citizen may or may not apply.
// Η πύλη διαλέγει οθόνη με βάση αυτό, όχι με βάση το κείμενο του μηνύματος.
type onboardingCode string

const (
	codeMayRegister        onboardingCode = "MAY_REGISTER"
	codePendingReview      onboardingCode = "PENDING_REVIEW"
	codeAwaitingEnrolment  onboardingCode = "AWAITING_ENROLMENT"
	codeAlreadyEnrolled    onboardingCode = "ALREADY_ENROLLED"
	codePreviouslyRejected onboardingCode = "PREVIOUSLY_REJECTED"
	codeRegistryDown       onboardingCode = "REGISTRY_UNAVAILABLE"
)

// onboardingDecision is the answer both the eligibility probe and the submit
// guard return, so the screen the farmer sees and the rule the server enforces
// can never drift apart.
type onboardingDecision struct {
	Allowed bool           `json:"allowed"`
	Code    onboardingCode `json:"code"`
	Status  string         `json:"status,omitempty"`
	Title   string         `json:"title"`
	Message string         `json:"message"`
	// Action is what the farmer should do INSTEAD. Κενό όταν επιτρέπεται.
	Action string `json:"action,omitempty"`
}

// httpStatus maps a refusal to its wire status. 409 σε κάθε άρνηση: η αίτηση
// είναι συντακτικά έγκυρη και ο πολίτης ταυτοποιημένος — αυτό που συγκρούεται
// είναι η κατάσταση του μητρώου.
func (d onboardingDecision) httpStatus() int {
	if d.Allowed {
		return http.StatusOK
	}
	return http.StatusConflict
}

// evaluateRegistration decides whether this ΑΦΜ may open a NEW registration.
//
// `reg` is the newest row for the ΑΦΜ, `lookupErr` the error from fetching it.
//
// Τα δύο σφάλματα ΔΕΝ είναι το ίδιο, και το να τα μπερδέψει κανείς εδώ ακυρώνει
// ολόκληρο τον κανόνα: το «δεν βρέθηκε γραμμή» (ErrNotFound) είναι η κανονική
// περίπτωση του καινούριου πολίτη και επιτρέπει εγγραφή· το «δεν απάντησε το
// μητρώο» ΔΕΝ είναι γεγονός για τον αγρότη και πρέπει να αρνείται. Αν
// αντιμετωπίζονταν και τα δύο ως «καμία εγγραφή», μια στιγμιαία βλάβη της βάσης
// θα ξαναάνοιγε διάπλατα ακριβώς την πόρτα που κλείνει αυτό το αρχείο.
func evaluateRegistration(reg *RegistrationRequest, lookupErr error) onboardingDecision {
	if lookupErr != nil && !errors.Is(lookupErr, regclient.ErrNotFound) {
		return onboardingDecision{
			Code:    codeRegistryDown,
			Title:   "Το μητρώο εγγραφών δεν είναι προσωρινά διαθέσιμο",
			Message: "Δεν ήταν δυνατός ο έλεγχος του μητρώου για το ΑΦΜ σας, οπότε η αίτηση δεν προχωρά.",
			Action:  "Δοκιμάστε ξανά σε λίγα λεπτά.",
		}
	}
	if lookupErr != nil || reg == nil {
		return onboardingDecision{Allowed: true, Code: codeMayRegister}
	}
	switch reg.Status {
	case RegEnrolled:
		return onboardingDecision{
			Code:   codeAlreadyEnrolled,
			Status: reg.Status,
			Title:  "Είστε ήδη εγγεγραμμένος στην Πύλη Αγρότη",
			Message: "Το ΑΦΜ " + reg.AFM + " έχει ολοκληρωμένη εγγραφή στο Μητρώο Αγροτών και ενεργό " +
				"ψηφιακό πιστοποιητικό. Η εκ νέου εγγραφή δεν επιτρέπεται: κάθε ΑΦΜ αντιστοιχεί σε " +
				"μία και μόνη ψηφιακή ταυτότητα.",
			// Η διατύπωση δείχνει στην ΑΡΧΙΚΗ και όχι σε κουμπί αυτής της οθόνης: η είσοδος
			// και η ανάκτηση πρόσβασης ζουν ήδη εκεί, και ζούσαν και πριν από τον κανόνα.
			// Ένα μήνυμα που ονομάζει κουμπί το οποίο βρίσκεται αλλού είναι το είδος του
			// κειμένου που παλιώνει σιωπηλά μόλις αλλάξει η άλλη σελίδα.
			Action: "Επιστρέψτε στην αρχική σελίδα της πύλης: από εκεί συνδέεστε ξεκλειδώνοντας το " +
				"ΟΠΕΚΕΠΕ Wallet, ή —αν χάσατε τη συσκευή σας— ζητάτε ανάκτηση πρόσβασης. Η ανάκτηση " +
				"δεν εκδίδει δεύτερη ταυτότητα: αντικαθιστά την υπάρχουσα.",
		}
	case RegApproved:
		return onboardingDecision{
			Code:   codeAwaitingEnrolment,
			Status: reg.Status,
			Title:  "Η εγγραφή σας έχει ήδη εγκριθεί",
			Message: "Η αίτηση εγγραφής για το ΑΦΜ " + reg.AFM + " έχει εγκριθεί και σας έχει σταλεί με " +
				"email ο προσωπικός κωδικός έκδοσης πιστοποιητικού. Δεν απαιτείται —  και δεν " +
				"επιτρέπεται — νέα αίτηση.",
			Action: "Συνεχίστε στην έκδοση του πιστοποιητικού σας με τον κωδικό που λάβατε με email.",
		}
	case RegPendingReview:
		return onboardingDecision{
			Code:   codePendingReview,
			Status: reg.Status,
			Title:  "Η αίτησή σας εκκρεμεί προς εξέταση",
			Message: "Υπάρχει ήδη ενεργή αίτηση εγγραφής για το ΑΦΜ " + reg.AFM + ", η οποία εξετάζεται " +
				"από υπάλληλο του ΟΠΕΚΕΠΕ. Μια δεύτερη αίτηση δεν επιταχύνει τη διαδικασία και δεν " +
				"γίνεται δεκτή.",
			Action: "Θα ενημερωθείτε με email μόλις ολοκληρωθεί ο έλεγχος.",
		}
	case RegRejected:
		// Η απόρριψη ΔΕΝ κλειδώνει τον αγρότη έξω — είναι ο ένας λόγος για τον οποίο
		// το μοναδικό ευρετήριο της βάσης είναι μερικό. Επιτρέπουμε νέα αίτηση και το
		// λέμε ρητά στην πύλη, ώστε να μη μοιάζει με σφάλμα.
		return onboardingDecision{
			Allowed: true,
			Code:    codePreviouslyRejected,
			Status:  reg.Status,
		}
	default:
		// Άγνωστη κατάσταση ⇒ αρνούμαστε. Μια κατάσταση που δεν έχει αποφασιστεί εδώ
		// δεν επιτρέπεται να περάσει επειδή απλώς δεν την προβλέψαμε.
		return onboardingDecision{
			Code:    codeAlreadyEnrolled,
			Status:  reg.Status,
			Title:   "Η εγγραφή σας δεν μπορεί να προχωρήσει",
			Message: "Το μητρώο επέστρεψε κατάσταση που δεν επιτρέπει νέα αίτηση για το ΑΦΜ " + reg.AFM + ".",
			Action:  "Επικοινωνήστε με τον ΟΠΕΚΕΠΕ.",
		}
	}
}

// errEnrolmentClosed is the refusal /api/farmer/enroll returns. Το κείμενο φτάνει
// αυτούσιο στον αγρότη, οπότε λέει και τι να κάνει.
var errEnrolmentClosed = errors.New(
	"για το ΑΦΜ αυτό έχει ήδη εκδοθεί ψηφιακό πιστοποιητικό — δεν εκδίδεται δεύτερο. " +
		"Αν χάσατε το wallet σας, χρησιμοποιήστε την «Ανάκτηση πρόσβασης» της πύλης· " +
		"η παλιά ταυτότητα απενεργοποιείται και εκδίδεται νέα στη θέση της")

// errRegistryUnavailable — το μητρώο δεν απάντησε· δεν ξέρουμε αν επιτρέπεται.
var errRegistryUnavailable = errors.New(
	"το μητρώο εγγραφών δεν αποκρίθηκε, οπότε δεν είναι δυνατή η έκδοση πιστοποιητικού " +
		"αυτή τη στιγμή — δοκιμάστε ξανά σε λίγα λεπτά")

// errNoApprovedRegistration is returned when nobody ever approved this ΑΦΜ.
var errNoApprovedRegistration = errors.New(
	"δεν υπάρχει εγκεκριμένη αίτηση εγγραφής για το ΑΦΜ αυτό — " +
		"η έκδοση πιστοποιητικού γίνεται μόνο μετά την έγκριση της αίτησής σας")

// checkEnrolmentAllowed is the gate in front of the Αρχή Πιστοποίησης.
//
// ΠΡΟΣΟΧΗ στο ότι ΔΕΝ ζητά Taxisnet token: ο αγρότης φτάνει εδώ από τον σύνδεσμο
// του email έγκρισης, ενδεχομένως ώρες ή μέρες αργότερα, σε άλλο browser, χωρίς
// καμία ενεργή συνεδρία. Το διαπιστευτήριο σε αυτό το βήμα ΕΙΝΑΙ ο κωδικός του
// email — και το CA είναι που τον ελέγχει. Αυτό που λείπει από το CA, και το
// προσθέτει αυτή η συνάρτηση, είναι το «μία φορά».
func checkEnrolmentAllowed(reg *RegistrationRequest, lookupErr error) error {
	if lookupErr != nil || reg == nil {
		return errNoApprovedRegistration
	}
	switch reg.Status {
	case RegApproved:
		return nil // το παράθυρο είναι ανοιχτό — πρώτη έκδοση ή εγκεκριμένη ανάκτηση
	case RegEnrolled:
		return errEnrolmentClosed
	default:
		return errNoApprovedRegistration
	}
}

// enrolmentGuard is what the farmer gateway is handed: one call that answers
// «επιτρέπεται τώρα;» and one that closes the window after a successful issue.
//
// Ο λόγος που είναι διεπαφή και όχι απευθείας το backoffice: το farmer gateway
// στήνεται best-effort (μπορεί να λείπει το FarmersMSP crypto) και δεν έχει —
// ούτε πρέπει να αποκτήσει — δικό του δρόμο προς το μητρώο. Δες api.go.
type enrolmentGuard interface {
	mayEnroll(ctx context.Context, afm string) error
}

// registryEnrolmentGuard επιβάλλει τον κανόνα ρωτώντας το μητρώο.
type registryEnrolmentGuard struct{ bo backoffice }

func (g registryEnrolmentGuard) mayEnroll(ctx context.Context, afm string) error {
	reg, err := g.bo.registrationByAFM(ctx, afm)
	// Ίδια διάκριση με το evaluateRegistration, για τον ίδιο λόγο και με ακόμη
	// μεγαλύτερο διακύβευμα: μια πύλη που εκδίδει ταυτότητες FarmersMSP όταν πέσει
	// το μητρώο είναι χειρότερη από μια πύλη που δεν εκδίδει καθόλου.
	if err != nil && !errors.Is(err, regclient.ErrNotFound) {
		return errRegistryUnavailable
	}
	return checkEnrolmentAllowed(reg, err)
}
