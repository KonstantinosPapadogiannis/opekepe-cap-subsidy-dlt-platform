package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/fabric"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/ipfs"
	"opekepe/backends/internal/mail"
	"opekepe/backends/internal/svc"
)

type registrationService struct {
	s           *svc.Service
	bo          backoffice
	taxisnet    *taxisnetVerifier
	mail        mail.Config
	portal      string
	ipfs        *ipfs.Client // local Kubo node (diploma store); disabled if IPFS_API_URL unset
	ipfsReplica *ipfs.Client // ministry Kubo node (durable 2nd copy); optional
}

func newRegistrationService(s *svc.Service, bo backoffice) *registrationService {
	portal := os.Getenv("FARMER_PORTAL_URL")
	if portal == "" {
		portal = "http://localhost:8181"
	}
	// Verifier only: ΟΠΕΚΕΠΕ checks the tokens the ΑΑΔΕ issued, it never issues
	// one. The two halves of that protocol now live in two different modules
	// operated by two different authorities — see taxisnet_token.go.
	verifier, err := newTaxisnetVerifier()
	if err != nil {
		s.Log.Error("Taxisnet token verification not configured: %v", err)
		panic(err)
	}
	return &registrationService{
		s:           s,
		bo:          bo,
		taxisnet:    verifier,
		mail:        mail.LoadConfig(),
		portal:      strings.TrimRight(portal, "/"),
		ipfs:        ipfs.New(os.Getenv("IPFS_API_URL")),
		ipfsReplica: ipfs.New(os.Getenv("IPFS_REPLICA_API_URL")),
	}
}

func (rs *registrationService) register(mux *http.ServeMux) {
	mux.HandleFunc("/api/farmer/registration-eligibility", rs.registrationEligibility)
	mux.HandleFunc("/api/farmer/registration-request", rs.submitRequest)
	mux.HandleFunc("/api/farmer/registration-diploma", rs.uploadDiploma)
	mux.HandleFunc("/api/farmer/registration-status", rs.registrationStatus)
	mux.HandleFunc("/api/farmer/recovery-request", rs.recoveryRequest)
}

func (rs *registrationService) registerAdmin(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/registration-requests", rs.listRequests)
	mux.HandleFunc("/api/admin/registration-requests/", rs.handleAdminAction)
	mux.HandleFunc("/api/admin/seed/registration", rs.seedRegistration)
}

type regRequestBody struct {
	AFM           string `json:"afm"`
	FullName      string `json:"fullName"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	Category      string `json:"category"`
	BirthYear     int    `json:"birthYear"`
	DegreeIPFSCID string `json:"degreeIpfsCid"` // YOUNG only: CID from /api/farmer/registration-diploma
}

func (rs *registrationService) submitRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	user, err := rs.taxisnet.fromRequest(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	var body regRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.AFM = strings.TrimSpace(body.AFM)
	if body.AFM != user.AFM {
		httpapi.WriteErr(w, http.StatusForbidden, "ΑΦΜ must match Taxisnet identity")
		return
	}
	if body.FullName == "" {
		body.FullName = user.Name
	}
	if body.Email == "" {
		body.Email = user.Email
	}
	if body.Category == "" {
		body.Category = "PROFESSIONAL"
	}

	// ΠΡΩΤΑ ο κανόνας «ένας αγρότης, μία εγγραφή» (onboarding_guard.go), και μάλιστα
	// ΠΡΙΝ από κάθε άλλον έλεγχο αυτής της διαδρομής.
	//
	// Η σειρά δεν είναι καλλωπισμός. Πιο κάτω ο νέος γεωργός υποχρεούται να έχει ήδη
	// ανεβάσει πτυχίο, δηλαδή να έχει ήδη καρφιτσωθεί ένα PDF σε ΔΥΟ κόμβους IPFS —
	// μόνιμα, γιατί ένα pin δεν ξεκαρφιτσώνεται επειδή η αίτηση απορρίφθηκε αργότερα.
	// Όσο ο έλεγχος διπλοεγγραφής ζούσε στο τέλος (ως 409 από το μοναδικό ευρετήριο
	// της βάσης), ο ήδη εγγεγραμμένος διέσχιζε ολόκληρη τη διαδρομή και άφηνε πίσω του
	// σκουπίδια σε δύο θεματοφύλακες πριν μάθει ότι απαγορευόταν εξαρχής.
	//
	// Ο ίδιος έλεγχος τρέχει και στο uploadDiploma, ώστε να μην υπάρχει καν σειρά
	// κλήσεων που να καταλήγει σε καρφιτσωμένο αρχείο για ΑΦΜ που δεν δικαιούται.
	if d := evaluateRegistration(rs.bo.registrationByAFM(r.Context(), body.AFM)); !d.Allowed {
		rs.s.Log.Warn("registration refused for ΑΦΜ %s: %s (%s)", body.AFM, d.Code, d.Status)
		httpapi.WriteJSON(w, d.httpStatus(), d)
		return
	}

	// Μόνιμος κανόνας νέου γεωργού: κάθε YOUNG υποχρεούται να ανεβάσει το πτυχίο του.
	// Απαιτούμε το CID εκ των προτέρων ώστε ένα ελλιπές πτυχίο να μην αφήνει ποτέ orphan
	// pending registration. Ο PROFESSIONAL δεν μπαίνει ποτέ σε αυτό το branch.
	gateHold := strings.EqualFold(body.Category, "YOUNG")
	if gateHold && body.DegreeIPFSCID == "" {
		httpapi.WriteErr(w, http.StatusBadRequest, "απαιτείται μεταφόρτωση πτυχίου για την κατηγορία «Νέος Γεωργός»")
		return
	}

	reg, err := rs.bo.createRegistration(r.Context(), CreateRegistrationInput{
		AFM: body.AFM, FullName: body.FullName, Email: body.Email, Phone: body.Phone,
		Category: body.Category, BirthYear: body.BirthYear, TaxisnetSub: user.Sub,
	})
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			httpapi.WriteErr(w, http.StatusConflict, err.Error())
			return
		}
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Persist the diploma CID on the freshly created pending row (young-farmer gate).
	if gateHold {
		if err := rs.bo.setDiplomaCID(r.Context(), reg.ID, body.DegreeIPFSCID); err != nil {
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		reg.DegreeIPFSCID = body.DegreeIPFSCID
	}

	// Η φορολογική/ασφαλιστική ενημερότητα ΔΕΝ ελέγχεται πια εδώ. Στην πραγματική ζωή
	// απαιτείται πριν από την ΠΛΗΡΩΜΗ (Ν.4174/2013, Κώδικας Φορολογικής Διαδικασίας),
	// όχι πριν από την απλή εγγραφή στο Μητρώο Αγροτών — και είναι περιοδική κατάσταση
	// (αλλάζει ανά έτος), σε αντίθεση με μόνιμα στοιχεία ταυτότητας όπως το πτυχίο νέου
	// γεωργού. Ο έλεγχος έγινε ήδη μετακόμιση στο στάδιο επαλήθευσης της αίτησης
	// δικαιωμάτων, μετά το κλείσιμο της καμπάνιας (backends/aade/main.go entitlementHandler,
	// backends/regional/main.go) — ο ίδιος μηχανισμός που ήδη υπήρχε εκεί, αμετάβλητος.
	// Μόνη εξαίρεση παραμένει ο γεωργός νέου γεωργού (gateHold), που πάει πάντα σε
	// ανθρώπινο έλεγχο πτυχίου, όπως και πριν.
	autoApprove := !gateHold
	if autoApprove {
		// Η κατηγορία που γράφεται on-chain είναι ΠΑΝΤΑ αυτή που δήλωσε ο αγρότης, ποτέ
		// η κατηγορία της ΑΑΔΕ: η ΑΑΔΕ πιστοποιεί φορολογική συμμόρφωση και ηλικία, ΟΧΙ
		// την ιδιότητα του νέου γεωργού κατά την ΚΑΠ — αυτή προϋποθέτει τίτλο σπουδών και
		// ανθρώπινο έλεγχο. Παλαιότερα περνούσε εδώ το screen.Category, οπότε ένας αγρότης
		// που άφηνε την προεπιλογή «Επαγγελματίας» ανέβαινε σιωπηλά σε YOUNG και έπαιρνε
		// την προσαύξηση 25% χωρίς να δει ποτέ κανείς πτυχίο. Επειδή κάθε YOUNG κρατείται
		// ήδη από το gateHold, αυτή η διαδρομή μπορεί πλέον να παράγει μόνο PROFESSIONAL.
		// Ίδια πηγή με τη χειροκίνητη έγκριση παρακάτω (handleAdminAction → reg.Category).
		if err := rs.approveAndNotify(r.Context(), reg, "auto", reg.Category); err != nil {
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		reg, _ = rs.bo.registrationByID(r.Context(), reg.ID)
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"registration": reg,
		"autoApproved": autoApprove,
	})
}

// maxDiplomaBytes caps an uploaded diploma PDF (defence-in-depth alongside the
// magic-bytes check). 10 MB is comfortably above a real scanned degree.
const maxDiplomaBytes = 10 << 20

// uploadDiploma accepts the young-farmer diploma PDF (multipart "file"), pins it on
// the OPEKEPE Kubo node plus a durable replica on the ministry node, and returns the
// CID. The CID is then sent back in the registration-request body. Authed with the
// same Taxisnet bearer as the other /api/farmer/* routes.
func (rs *registrationService) uploadDiploma(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	user, err := rs.taxisnet.fromRequest(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	// Το pin είναι ΜΟΝΙΜΟ και σε δύο κόμβους. Δεν καρφιτσώνουμε τίποτα για ΑΦΜ που
	// δεν δικαιούται καν να υποβάλει — αλλιώς αρκεί ένα Taxisnet login για να γεμίσει
	// κανείς τον αποθηκευτικό χώρο δύο φορέων με αρχεία που καμία αίτηση δεν θα δει.
	if d := evaluateRegistration(rs.bo.registrationByAFM(r.Context(), user.AFM)); !d.Allowed {
		httpapi.WriteJSON(w, d.httpStatus(), d)
		return
	}
	if !rs.ipfs.Enabled() {
		httpapi.WriteErr(w, http.StatusServiceUnavailable, "diploma upload not available")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDiplomaBytes+4096)
	// #nosec G120 -- το όριο μπαίνει στη ΓΡΑΜΜΗ ΑΠΟ ΠΑΝΩ: το MaxBytesReader κόβει
	// το σώμα πριν καν το δει ο parser, οπότε ούτε μνήμη ούτε δίσκος γεμίζουν.
	if err := r.ParseMultipartForm(maxDiplomaBytes + 4096); err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "invalid or oversized upload")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "missing file")
		return
	}
	defer file.Close()
	if hdr.Size > maxDiplomaBytes {
		httpapi.WriteErr(w, http.StatusRequestEntityTooLarge, "file too large (max 10MB)")
		return
	}
	// Magic-bytes: must be a real PDF ("%PDF-").
	head := make([]byte, 5)
	if n, _ := io.ReadFull(file, head); n < 5 || string(head) != "%PDF-" {
		httpapi.WriteErr(w, http.StatusUnsupportedMediaType, "only PDF files are accepted")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, "cannot read file")
		return
	}
	cid, err := rs.ipfs.Add(r.Context(), file, hdr.Filename)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadGateway, "ipfs add failed: "+err.Error())
		return
	}
	// Best-effort durable second copy on the ministry node (2 independent copies).
	// A replica failure must NOT fail the upload — the primary copy already exists.
	//
	// DETACHED from the request, and that is the point: the second custodian lives on
	// another machine across the mesh, so "unreachable" costs a full dial timeout —
	// which the CITIZEN paid, staring at a spinner on the last step of a registration
	// form for thirty seconds because a machine they have never heard of was behind a
	// firewall rule. The primary copy is already pinned by the time we get here and
	// the CID is already earned; nothing the citizen is waiting for depends on this.
	//
	// r.Context() must NOT be used — it is cancelled the moment this handler returns,
	// which would abort the very transfer we just detached. Its own budget instead,
	// generous enough for a 10MB PDF over the tunnel. What this can still lose is a
	// replica that is down at upload time; `./org.sh diploma-sync` on the orchestrator
	// pins whatever was missed, and `./org.sh up` says when it is worth running.
	if rs.ipfsReplica.Enabled() {
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
			defer cancel()
			if err := rs.ipfs.Replicate(ctx, rs.ipfsReplica, cid); err != nil {
				rs.s.Log.Warn("diploma replica pin failed for CID %s: %v", cid, err)
				rs.s.Log.Warn("  the diploma has ONE custodian until './org.sh diploma-sync' runs")
				return
			}
			rs.s.Log.Info("diploma %s replicated to the second custodian", cid)
		}()
	}
	rs.s.Log.Info("diploma uploaded to IPFS: %s (%d bytes)", cid, hdr.Size)
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"cid": cid})
}

// GET /api/farmer/registration-eligibility → onboardingDecision για το ΑΦΜ του
// ταυτοποιημένου πολίτη.
//
// Υπάρχει ώστε η πύλη να ΜΗΝ ανοίγει καν τη φόρμα εγγραφής σε κάποιον που δεν
// δικαιούται. Δεν είναι το μέτρο ασφαλείας — αυτό είναι ο ίδιος έλεγχος μέσα στο
// submitRequest, που δεν παρακάμπτεται από κανέναν client. Είναι ο τρόπος να πει η
// πύλη «είστε ήδη εγγεγραμμένος» με ΤΟ ΙΔΙΟ ακριβώς κείμενο που θα επέστρεφε η
// άρνηση, αντί να αφήσει τον αγρότη να συμπληρώσει μια φόρμα που θα απορριφθεί.
//
// Το ΑΦΜ διαβάζεται ΜΟΝΟ από το Taxisnet token: δεν υπάρχει παράμετρος, άρα δεν
// υπάρχει τρόπος να ρωτήσει κανείς αν κάποιος ΑΛΛΟΣ είναι εγγεγραμμένος —
// θα ήταν ένα καθαρό oracle απαρίθμησης πάνω σε εννιαψήφια ΑΦΜ.
func (rs *registrationService) registrationEligibility(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	user, err := rs.taxisnet.fromRequest(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	d := evaluateRegistration(rs.bo.registrationByAFM(r.Context(), user.AFM))
	// 200 και στις δύο περιπτώσεις: αυτή η διαδρομή ΑΠΑΝΤΑ σε μια ερώτηση, δεν
	// εκτελεί μια ενέργεια. Το `allowed` είναι η απάντηση, όχι ο κωδικός HTTP.
	httpapi.WriteJSON(w, http.StatusOK, d)
}

func (rs *registrationService) registrationStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	user, err := rs.taxisnet.fromRequest(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	afm := strings.TrimSpace(r.URL.Query().Get("afm"))
	if afm == "" {
		afm = user.AFM
	}
	if afm != user.AFM {
		httpapi.WriteErr(w, http.StatusForbidden, "forbidden")
		return
	}
	reg, err := rs.bo.registrationByAFM(r.Context(), afm)
	if err != nil {
		httpapi.WriteErr(w, http.StatusNotFound, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, reg)
}

func (rs *registrationService) listRequests(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	if !httpapi.RequireActor(w, r) {
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = RegPendingReview
	}
	list, err := rs.bo.listRegistrations(r.Context(), status)
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (rs *registrationService) handleAdminAction(w http.ResponseWriter, r *http.Request) {
	if !httpapi.RequireActor(w, r) {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/admin/registration-requests/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		httpapi.WriteErr(w, http.StatusNotFound, "not found")
		return
	}
	id, action := parts[0], parts[1]
	claims := httpapi.ClaimsFrom(r)
	approvedBy := "staff"
	if claims != nil {
		approvedBy = claims.Username
	}

	switch action {
	case "approve":
		if r.Method != http.MethodPost {
			httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		reg, err := rs.bo.registrationByID(r.Context(), id)
		if err != nil {
			httpapi.WriteErr(w, http.StatusNotFound, err.Error())
			return
		}
		if err := rs.approveAndNotify(r.Context(), reg, approvedBy, reg.Category); err != nil {
			if errors.Is(err, errNotPending) {
				httpapi.WriteJSON(w, http.StatusConflict, map[string]string{"result": "not pending", "status": reg.Status})
				return
			}
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "approved"})
	case "reject":
		if r.Method != http.MethodPost {
			httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		var body struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		// Διαβάζουμε την αίτηση ΠΡΙΝ την απόρριψη (όπως κάνει και το approve) ώστε να
		// έχουμε τη διεύθυνση email του αγρότη για την ειδοποίηση.
		reg, err := rs.bo.registrationByID(r.Context(), id)
		if err != nil {
			httpapi.WriteErr(w, http.StatusNotFound, err.Error())
			return
		}
		if err := rs.bo.rejectRegistration(r.Context(), id, body.Reason, approvedBy); err != nil {
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		// Η απόρριψη πρέπει να φτάνει στον αγρότη με την αιτιολογία της — αλλιώς μένει
		// για πάντα στην οθόνη «η αίτησή σας εξετάζεται» χωρίς να μάθει ποτέ τι έγινε.
		// Best-effort όπως και το email έγκρισης: αποτυχία αποστολής δεν ακυρώνει την
		// απόφαση, που είναι ήδη καταγεγραμμένη.
		if reg.Email != "" {
			if err := mail.SendRegistrationRejected(rs.mail, reg.Email, reg.AFM, body.Reason); err != nil {
				rs.s.Log.Warn("registration rejection email failed for %s: %v", reg.AFM, err)
			}
		}
		rs.s.Log.Info("registration rejected ΑΦΜ %s by %s", reg.AFM, approvedBy)
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "rejected"})
	case "diploma":
		// Read-proxy: stream the young-farmer diploma PDF from the Kubo node so the
		// staff browser never talks to IPFS directly (API stays internal). Staff-authed
		// via RequireActor above, same as approve/reject.
		if r.Method != http.MethodGet {
			httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
			return
		}
		reg, err := rs.bo.registrationByID(r.Context(), id)
		if err != nil {
			httpapi.WriteErr(w, http.StatusNotFound, err.Error())
			return
		}
		if reg.DegreeIPFSCID == "" {
			httpapi.WriteErr(w, http.StatusNotFound, "no diploma on this registration")
			return
		}
		if !rs.ipfs.Enabled() {
			httpapi.WriteErr(w, http.StatusServiceUnavailable, "diploma store not available")
			return
		}
		rc, err := rs.ipfs.Cat(r.Context(), reg.DegreeIPFSCID)
		if err != nil {
			httpapi.WriteErr(w, http.StatusBadGateway, "ipfs cat failed: "+err.Error())
			return
		}
		defer rc.Close()
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `inline; filename="diploma-`+reg.AFM+`.pdf"`)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = io.Copy(w, rc)
	default:
		httpapi.WriteErr(w, http.StatusNotFound, "not found")
	}
}

func (rs *registrationService) approveAndNotify(ctx context.Context, reg *RegistrationRequest, by, category string) error {
	if err := checkApprovable(reg.Status); err != nil {
		return err
	}
	if category == "" {
		category = reg.Category
	}
	fabricID, secret, err := fabric.FarmerCARegister(reg.AFM, category)
	if err != nil {
		return fmt.Errorf("register-ca: %w", err)
	}
	_ = fabricID
	farmerFields := map[string]any{
		"farmerId": reg.AFM, "fabricId": "farmer_" + reg.AFM,
		"fullName": reg.FullName, "category": category, "birthYear": reg.BirthYear,
	}
	// Young-farmer diploma CID → immutable on-chain audit link (only when present, so
	// PROFESSIONAL and seeded farmers marshal byte-identically to before).
	if reg.DegreeIPFSCID != "" {
		farmerFields["degreeIpfs"] = reg.DegreeIPFSCID
	}
	farmerJSON, _ := json.Marshal(farmerFields)
	if _, err := rs.s.Conn.Submit(config.EntitlementCC,
		"FarmerContract:RegisterFarmer", string(farmerJSON)); err != nil {
		if !strings.Contains(err.Error(), "already registered") {
			return fmt.Errorf("on-chain register: %w", err)
		}
	}
	if err := rs.bo.approveRegistration(ctx, reg.ID, by, HashSecret(secret)); err != nil {
		return err
	}
	if reg.Email != "" {
		if err := mail.SendRegistrationApproved(rs.mail, reg.Email, reg.AFM, secret, rs.portal); err != nil {
			rs.s.Log.Warn("registration email failed for %s: %v", reg.AFM, err)
		}
	}
	rs.s.Log.Info("registration approved ΑΦΜ %s by %s", reg.AFM, by)
	return nil
}

func (rs *registrationService) seedRegistration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if !httpapi.RequireActor(w, r) {
		return
	}
	var body regRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.AFM = strings.TrimSpace(body.AFM)
	if body.AFM == "" || body.FullName == "" {
		httpapi.WriteErr(w, http.StatusBadRequest, "afm and fullName required")
		return
	}
	if body.Category == "" {
		body.Category = "PROFESSIONAL"
	}
	if body.Email == "" {
		body.Email = body.AFM + "@seed.opekepe.local"
	}
	// Πλέον ένα ΑΦΜ μπορεί να έχει πολλές γραμμές (κάθε απόρριψη μένει ως ιστορικό), οπότε
	// εδώ επιστρέφεται η ΤΕΛΕΥΤΑΙΑ. Δημιουργούμε μόνο όταν δεν υπάρχει καμία — αν η τελευταία
	// είναι απορριφθείσα, την βρίσκουμε και ο έλεγχος CheckApprovable πιο κάτω απαντά «not
	// pending, status=rejected» χωρίς να πειράξει τίποτα. Αυτό είναι σκόπιμο και ταυτόσημο με
	// τη συμπεριφορά πριν τη ΛΠ-05: το seeding δεν επιτρέπεται να αναιρέσει σιωπηλά μια
	// αιτιολογημένη απόρριψη υπαλλήλου — ο δρόμος επιστροφής του αγρότη είναι η νέα αίτηση
	// από την πύλη, όχι ένα batch script.
	reg, err := rs.bo.registrationByAFM(r.Context(), body.AFM)
	if err != nil {
		reg, err = rs.bo.createRegistration(r.Context(), CreateRegistrationInput{
			AFM: body.AFM, FullName: body.FullName, Email: body.Email, Phone: body.Phone,
			Category: body.Category, BirthYear: body.BirthYear, TaxisnetSub: "seed",
		})
		if err != nil {
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if reg.Status == RegEnrolled {
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "already enrolled", "afm": body.AFM})
		return
	}
	if err := rs.approveAndNotify(r.Context(), reg, "seed", body.Category); err != nil {
		if errors.Is(err, errNotPending) {
			httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "not pending, status=" + reg.Status, "afm": body.AFM})
			return
		}
		if strings.Contains(err.Error(), "already registered") {
			httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "already on-chain", "afm": body.AFM})
			return
		}
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "registration approved", "afm": body.AFM})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
}
