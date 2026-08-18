package main

// farmer_gateway.go — the OPEKEPE-hosted self-custody surface for αγρότες.
//
// Αγρότες hold their identity under a SEPARATE FarmersMSP (A3.2) and sign their
// OWN transactions (Γ2). Two things must therefore be brokered by OPEKEPE, which
// owns the only reachable gateway peer:
//
//   1. Enrollment proxy — the wallet builds a PKCS#10 CSR from its non-extractable
//      key and posts {afm, secret, csr}; we forward the CSR to the FarmersMSP CA's
//      /enroll (Basic-auth farmer_<afm>:secret). The private key never leaves the
//      device; we only relay a CSR and hand back the issued certificate.
//
//   2. Offline signing (prepare → endorse → submit) — we build the proposal with
//      the farmer's identity, return the RAW bytes to sign, and after the wallet
//      returns each signature we drive endorse/submit. The committed creator is the
//      farmer. See internal/fabric/offline.go for the SDK-level detail.
//
// These routes are deliberately EXEMPT from Keycloak (authn.go): αγρότες do not
// have staff SSO accounts — their authority is the cryptographic self-custody
// signature (and, on-chain, the afm-bound chaincode ACL).

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/fabric"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/svc"
)

const registerApplicationFn = "ApplicationContract:RegisterApplication"
const updateApplicationFn = "ApplicationContract:UpdateApplication"
const submitEntitlementRequestFn = "EntitlementRequestContract:SubmitEntitlementRequest"
const updateEntitlementRequestFn = "EntitlementRequestContract:UpdateEntitlementRequest"

// farmerAPI bundles the offline-signing gateway and the FarmersMSP CA enroll proxy.
type farmerAPI struct {
	s     *svc.Service
	gw    *fabric.FarmerGateway
	caURL string
	httpc *http.Client
	// sessions turns "I hold the key for this ΑΦΜ" into a short-lived token, so
	// every read below can take the ΑΦΜ from the caller's PROOF instead of from a
	// query parameter anyone could type.
	sessions *farmerSessions
	// guard decides whether a certificate may be issued for an ΑΦΜ AT ALL — the
	// rule the Αρχή Πιστοποίησης cannot enforce on its own (onboarding_guard.go).
	guard      enrolmentGuard
	onEnrolled func(afm string)
	// enrolling serialises check→CA→close per ΑΦΜ. Χωρίς αυτό, δύο ταυτόχρονες
	// υποβολές του ίδιου κωδικού βλέπουν και οι δύο ανοιχτό παράθυρο και εκδίδουν
	// δύο πιστοποιητικά — το ένα από τα οποία κανείς δεν θα ξέρει ότι υπάρχει.
	enrolling sync.Map // afm → *sync.Mutex
}

// newFarmerAPIWithCallback wires the offline gateway (to peer0.opekepe) and an
// HTTPS client that trusts the FarmersMSP CA (its ca-cert.pem also validates the
// CA's TLS, the fabric-ca default). Fails only if the OPEKEPE gateway peer or the
// FarmersMSP CA material is absent.
func newFarmerAPIWithCallback(s *svc.Service, guard enrolmentGuard, onEnrolled func(afm string)) (*farmerAPI, error) {
	org, err := config.Org("opekepe")
	if err != nil {
		return nil, err
	}
	networkDir, err := config.NetworkDir(org.OrgDir)
	if err != nil {
		return nil, err
	}
	gw, err := fabric.NewFarmerGateway(org, networkDir)
	if err != nil {
		return nil, err
	}

	caCertPath := filepath.Join(networkDir, "organizations", "fabric-ca", "farmers", "ca-cert.pem")
	pem, err := os.ReadFile(caCertPath) // #nosec G304 -- path is the FarmersMSP CA cert under the configured network dir, not request-controlled
	if err != nil {
		gw.Close()
		return nil, fmt.Errorf("read FarmersMSP CA cert %s: %w", caCertPath, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		gw.Close()
		return nil, fmt.Errorf("FarmersMSP CA cert not usable: %s", caCertPath)
	}

	caURL := os.Getenv("FARMERS_CA_URL")
	if caURL == "" {
		caURL = "https://ca.farmers:7054" // dev/prod container default (role-standard port)
	}

	// Ο ίδιος επαληθευτής Taxisnet που χρησιμοποιεί και η εγγραφή. Ο αγρότης που
	// συνδέθηκε στην ΑΑΔΕ έχει ήδη αποδείξει το ΑΦΜ του — βλ. farmerSessions.afmFor.
	taxisnet, err := newTaxisnetVerifier()
	if err != nil {
		gw.Close()
		return nil, err
	}
	sessions, err := newFarmerSessions(pool, taxisnet)
	if err != nil {
		gw.Close()
		return nil, err
	}

	return &farmerAPI{
		s:          s,
		gw:         gw,
		sessions:   sessions,
		caURL:      strings.TrimRight(caURL, "/"),
		guard:      guard,
		onEnrolled: onEnrolled,
		httpc: &http.Client{
			Timeout:   20 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}},
		},
	}, nil
}

func (fa *farmerAPI) register(mux *http.ServeMux) {
	// self-custody writes (offline signing) + enroll proxy
	// How a farmer PROVES which farmer they are: sign a server nonce with the key
	// only they hold. Every read below takes the ΑΦΜ from the resulting session.
	fa.sessions.register(mux)

	mux.HandleFunc("/api/farmer/enroll", fa.enroll)
	mux.HandleFunc("/api/farmer/applications/prepare", fa.prepare)
	mux.HandleFunc("/api/farmer/applications/endorse", fa.endorse)
	mux.HandleFunc("/api/farmer/applications/submit", fa.submit)
	// editing the ΕΑΕ while it is still SUBMITTED (add a forgotten parcel instead of
	// opening a second application) — same offline-signing dance, targets
	// UpdateApplication. endorse is fn-agnostic and reused as-is; submit is NOT reused
	// (it polls GetApplicationStatus by the NEW tx's id, but an update's applicationId
	// is the OLDER original submission's id) — appUpdateSubmit mirrors entSubmit instead.
	mux.HandleFunc("/api/farmer/applications/update/prepare", fa.appUpdatePrepare)
	mux.HandleFunc("/api/farmer/applications/update/submit", fa.appUpdateSubmit)
	// self-custody entitlement request (δικαιώματα ΚΑΠ) — same offline-signing dance,
	// different chaincode/fn. endorse is fn-agnostic so it is reused as-is.
	mux.HandleFunc("/api/farmer/entitlement-requests/prepare", fa.entPrepare)
	mux.HandleFunc("/api/farmer/entitlement-requests/endorse", fa.endorse)
	mux.HandleFunc("/api/farmer/entitlement-requests/submit", fa.entSubmit)
	// editing the entitlement request while the window is OPEN — same offline-signing
	// dance, targets UpdateEntitlementRequest. submit is reused (keyed by farmerId+period).
	mux.HandleFunc("/api/farmer/entitlement-requests/update/prepare", fa.entUpdatePrepare)
	// self-custody reads (a farmer's OWN data — no Keycloak token, so they cannot use
	// the shared authed /api/farmers|applications|entitlements routes). Distinct path
	// segments so there is no overlap with the POST /api/farmer/applications/* routes.
	mux.HandleFunc("/api/farmer/profile", fa.profile)
	mux.HandleFunc("/api/farmer/entitlements", fa.entitlements)
	mux.HandleFunc("/api/farmer/entitlement-request", fa.entitlementRequest)
	mux.HandleFunc("/api/farmer/entitlement-campaign", fa.entitlementCampaign)
	mux.HandleFunc("/api/farmer/subsidy-campaign", fa.subsidyCampaign)
	mux.HandleFunc("/api/farmer/policy", fa.policy)
	mux.HandleFunc("/api/farmer/parcels", fa.parcels)
	mux.HandleFunc("/api/farmer/my-applications", fa.myApplications)
	mux.HandleFunc("/api/farmer/application", fa.applicationStatus)
	mux.HandleFunc("/api/farmer/application-history", fa.applicationHistory)
	fa.s.Log.Info("farmer self-custody routes mounted (FarmersMSP · offline signing + reads · CA %s)", fa.caURL)
}

// ── enrollment proxy ──────────────────────────────────────────────────────────

// POST /api/farmer/enroll — body {afm, secret, csr}. Forwards the CSR to the
// FarmersMSP CA and returns the issued certificate. The staff pre-registration
// (network.sh farmer register-ca) sets the afm attribute (:ecert) so the issued
// cert carries it.
//
// ── ΤΙ ΠΡΟΣΤΑΤΕΥΕΙ ΑΥΤΗ Η ΔΙΑΔΡΟΜΗ, ΚΑΙ ΓΙΑΤΙ ΟΧΙ ΜΕ TOKEN ────────────────────
//
// Εδώ κόβεται μια ταυτότητα FarmersMSP — το ισχυρότερο πράγμα που παράγει όλο το
// σύστημα. Και όμως η διαδρομή ΔΕΝ ζητά ούτε Taxisnet token ούτε farmer session,
// και αυτό είναι σωστό: ο αγρότης φτάνει εδώ από τον σύνδεσμο του email έγκρισης,
// ίσως μέρες αργότερα, σε άλλον υπολογιστή, χωρίς καμία συνεδρία. Αν του ζητούσαμε
// token, το μόνο που θα πετυχαίναμε θα ήταν να μην μπορεί ποτέ να εγγραφεί.
//
// Το διαπιστευτήριο σε αυτό το βήμα ΕΙΝΑΙ ο κωδικός του email, και τον ελέγχει το
// CA. Αυτό που το CA ΔΕΝ ελέγχει — γιατί τρέχει με maxenrollments: -1 — είναι το
// «μία φορά». Ο κωδικός του email δεν λήγει και δεν καίγεται: εκδίδει καινούριο
// πιστοποιητικό όσες φορές του ζητηθεί. Αυτό ακριβώς είναι που άφησε έναν ήδη
// εγγεγραμμένο αγρότη να ξαναβγάλει ταυτότητα από την αρχή.
//
// Το «μία φορά» το επιβάλλει ο fa.guard, με μοναδική πηγή αλήθειας την κατάσταση
// της αίτησης στο μητρώο (onboarding_guard.go):
//
//	approved → ανοιχτό  ·  enrolled → κλειστό  ·  οτιδήποτε άλλο → κλειστό
//
// και η επιτυχής έκδοση κλείνει το παράθυρο (onEnrolled → markEnrolled). Ο μόνος
// τρόπος να ξανανοίξει είναι η ανάκτηση χαμένου wallet, που απαιτεί Taxisnet
// σύνδεση και απενεργοποιεί πρώτα το παλιό κλειδί on-chain (recovery.go).
func (fa *farmerAPI) enroll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		AFM    string `json:"afm"`
		Secret string `json:"secret"`
		CSR    string `json:"csr"`
	}
	if !decode(w, r, &req) {
		return
	}
	// Both values are TYPED OR PASTED BY A CITIZEN, out of a plain-text email whose
	// line reads "  Κωδικός (μία χρήση):    tmp-…" — a selection that catches one
	// leading space or a trailing newline is the normal case, not the exotic one.
	// Untrimmed, that space goes into HTTP Basic auth (secret) or into the enrollment
	// id (afm), the CA answers "Authentication failure", and the farmer is told the
	// code is wrong while looking straight at the correct code. Trimmed here rather
	// than in the portal so every client — the portal, a retry, curl — gets the same
	// treatment, and the emptiness check below still sees whitespace-only as empty.
	// The CSR is left untouched: it is generated by the wallet, never typed, and it is
	// PEM — the one field where trailing bytes are structure rather than noise.
	req.AFM = strings.TrimSpace(req.AFM)
	req.Secret = strings.TrimSpace(req.Secret)
	if req.AFM == "" || req.Secret == "" || req.CSR == "" {
		httpapi.WriteErr(w, http.StatusBadRequest, "afm, secret and csr are required")
		return
	}

	// Ένα κλείδωμα ανά ΑΦΜ γύρω από ΟΛΟΚΛΗΡΗ την ακολουθία έλεγχος → CA → κλείσιμο.
	// Ο έλεγχος και το κλείσιμο είναι δύο ξεχωριστές κλήσεις στο μητρώο με μια
	// σύνοδο HTTPS προς το CA ανάμεσά τους· χωρίς κλείδωμα, δύο ταυτόχρονες υποβολές
	// του ίδιου κωδικού περνούν και οι δύο τον έλεγχο πριν προλάβει η πρώτη να
	// κλείσει, και ο αγρότης καταλήγει με δύο έγκυρα πιστοποιητικά από τα οποία το
	// wallet του κρατά μόνο το ένα. Το άλλο μένει ζωντανό και αζήτητο.
	lk, _ := fa.enrolling.LoadOrStore(req.AFM, &sync.Mutex{})
	mu := lk.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	// Ο κανόνας «ένα ΑΦΜ, ένα πιστοποιητικό», ΠΡΙΝ ειπωθεί οτιδήποτε στο CA.
	if fa.guard == nil {
		httpapi.WriteErr(w, http.StatusServiceUnavailable,
			"ο έλεγχος μητρώου δεν είναι διαθέσιμος — η έκδοση πιστοποιητικού δεν επιτρέπεται χωρίς αυτόν")
		return
	}
	if err := fa.guard.mayEnroll(r.Context(), req.AFM); err != nil {
		fa.s.Log.Warn("enrolment refused for ΑΦΜ %s: %v", req.AFM, err)
		httpapi.WriteErr(w, http.StatusConflict, err.Error())
		return
	}

	enrollID := "farmer_" + req.AFM
	body, _ := json.Marshal(map[string]string{
		"certificate_request": req.CSR,
		"caname":              "ca.farmers",
	})
	caReq, err := http.NewRequest(http.MethodPost, fa.caURL+"/api/v1/enroll", strings.NewReader(string(body)))
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	caReq.Header.Set("Content-Type", "application/json")
	caReq.SetBasicAuth(enrollID, req.Secret)

	resp, err := fa.httpc.Do(caReq)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadGateway, "FarmersMSP CA unreachable: "+err.Error())
		return
	}
	defer resp.Body.Close()

	// result is typed as json.RawMessage because the CA shape-shifts it: on
	// auth failure it comes back as "" (a bare string), on success as an
	// object ({"Cert": "..."}). Decoding straight into a Cert struct would
	// fail to unmarshal the string case and mask an auth failure as a 502.
	var caResp struct {
		Result  json.RawMessage `json:"result"`
		Success bool            `json:"success"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&caResp); err != nil {
		httpapi.WriteErr(w, http.StatusBadGateway, "invalid CA response: "+err.Error())
		return
	}
	if !caResp.Success {
		msg := "enrollment rejected by CA"
		if len(caResp.Errors) > 0 {
			msg = caResp.Errors[0].Message
		}
		// 401 for bad enrollment id/secret; the CA returns success=false with an auth error.
		httpapi.WriteErr(w, http.StatusUnauthorized, msg)
		return
	}
	var result struct {
		Cert string `json:"Cert"`
	}
	if err := json.Unmarshal(caResp.Result, &result); err != nil || result.Cert == "" {
		httpapi.WriteErr(w, http.StatusBadGateway, "CA success response missing certificate")
		return
	}
	certPEM, err := base64.StdEncoding.DecodeString(result.Cert)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadGateway, "CA returned an undecodable certificate")
		return
	}

	fa.s.Log.Info("enrolled FarmersMSP identity %s", enrollID)
	if fa.onEnrolled != nil {
		fa.onEnrolled(req.AFM)
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{
		"cert":     string(certPEM),
		"mspId":    fabric.FarmerMSPID,
		"fabricId": enrollID,
	})
}

// ── offline signing: prepare → endorse → submit ───────────────────────────────

// POST /api/farmer/applications/prepare — body {afm, cert, application}.
// Returns {proposalBytes, signBytes, txId}. signBytes is what the wallet signs.
func (fa *farmerAPI) prepare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		AFM         string          `json:"afm"`
		Cert        string          `json:"cert"`
		Application json.RawMessage `json:"application"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Cert == "" || len(req.Application) == 0 {
		httpapi.WriteErr(w, http.StatusBadRequest, "cert and application are required")
		return
	}

	proposalBytes, signBytes, txID, err := fa.gw.PrepareProposal(
		req.Cert, config.SubsidyCC, registerApplicationFn, string(req.Application))
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{
		"proposalBytes": b64(proposalBytes),
		"signBytes":     b64(signBytes),
		"txId":          txID,
	})
}

// POST /api/farmer/applications/endorse — body {cert, proposalBytes, signature}.
// Returns {txBytes, signBytes, txId}. signBytes is the envelope payload to sign.
func (fa *farmerAPI) endorse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		Cert          string `json:"cert"`
		ProposalBytes string `json:"proposalBytes"`
		Signature     string `json:"signature"`
	}
	if !decode(w, r, &req) {
		return
	}
	proposalBytes, sig, ok := unb64Pair(w, req.ProposalBytes, req.Signature)
	if !ok || req.Cert == "" {
		return
	}

	txBytes, signBytes, txID, err := fa.gw.EndorseSigned(req.Cert, proposalBytes, sig)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{
		"txBytes":   b64(txBytes),
		"signBytes": b64(signBytes),
		"txId":      txID,
	})
}

// POST /api/farmer/applications/submit — body {cert, txBytes, signature}.
// Submits to the orderer, then confirms the commit with a plain ledger read using
// OPEKEPE's own identity (no third farmer signature). Returns {txId, status}.
func (fa *farmerAPI) submit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		Cert      string `json:"cert"`
		TxBytes   string `json:"txBytes"`
		Signature string `json:"signature"`
	}
	if !decode(w, r, &req) {
		return
	}
	txBytes, sig, ok := unb64Pair(w, req.TxBytes, req.Signature)
	if !ok || req.Cert == "" {
		return
	}

	txID, err := fa.gw.SubmitSigned(req.Cert, txBytes, sig)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}

	// Confirm commit as OpekepeMSP (application id == txId). Poll briefly — the
	// orderer/commit is usually sub-second, but allow for BatchTimeout.
	status := "PENDING"
	for i := 0; i < 10; i++ {
		if raw, e := fa.s.Conn.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", txID); e == nil {
			var app struct {
				Status string `json:"status"`
			}
			if json.Unmarshal(raw, &app) == nil && app.Status != "" {
				status = app.Status
				break
			}
		}
		time.Sleep(500 * time.Millisecond)
	}

	fa.s.Log.Info("farmer-submitted application %s committed (status=%s)", txID, status)
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"txId": txID, "status": status})
}

// POST /api/farmer/applications/update/prepare — body {afm, cert, application}.
// Mirrors prepare but targets UpdateApplication — the farmer signs ΟΙΔΙΟΣ the edit to
// an existing, still-SUBMITTED ΕΑΕ (e.g. a forgotten parcel) instead of opening a
// second application. endorse is reused as-is; submit is NOT (see appUpdateSubmit).
func (fa *farmerAPI) appUpdatePrepare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		AFM         string          `json:"afm"`
		Cert        string          `json:"cert"`
		Application json.RawMessage `json:"application"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Cert == "" || len(req.Application) == 0 {
		httpapi.WriteErr(w, http.StatusBadRequest, "cert and application are required")
		return
	}

	proposalBytes, signBytes, txID, err := fa.gw.PrepareProposal(
		req.Cert, config.SubsidyCC, updateApplicationFn, string(req.Application))
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{
		"proposalBytes": b64(proposalBytes),
		"signBytes":     b64(signBytes),
		"txId":          txID,
	})
}

// POST /api/farmer/applications/update/submit — body {cert, txBytes, signature}.
// Submits to the orderer and returns immediately — unlike submit(), it must NOT poll
// GetApplicationStatus(txID): on an update the application's key is the OLDER original
// applicationId, not this new transaction's id, so that poll would look up the wrong
// (or a nonexistent) record.
func (fa *farmerAPI) appUpdateSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		Cert      string `json:"cert"`
		TxBytes   string `json:"txBytes"`
		Signature string `json:"signature"`
	}
	if !decode(w, r, &req) {
		return
	}
	txBytes, sig, ok := unb64Pair(w, req.TxBytes, req.Signature)
	if !ok || req.Cert == "" {
		return
	}

	txID, err := fa.gw.SubmitSigned(req.Cert, txBytes, sig)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	fa.s.Log.Info("farmer-updated application committed (tx=%s)", txID)
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"txId": txID, "status": "SUBMITTED"})
}

// ── self-custody entitlement request: prepare → (endorse) → submit ────────────

// POST /api/farmer/entitlement-requests/prepare — body {afm, cert, request}.
// Returns {proposalBytes, signBytes, txId}. Mirrors prepare() but targets the
// entitlement chaincode's SubmitEntitlementRequest — the αίτηση δικαιωμάτων the
// farmer signs ΟΙΔΙΟΣ before the annual ΕΑΕ.
func (fa *farmerAPI) entPrepare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		AFM     string          `json:"afm"`
		Cert    string          `json:"cert"`
		Request json.RawMessage `json:"request"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Cert == "" || len(req.Request) == 0 {
		httpapi.WriteErr(w, http.StatusBadRequest, "cert and request are required")
		return
	}

	proposalBytes, signBytes, txID, err := fa.gw.PrepareProposal(
		req.Cert, config.EntitlementCC, submitEntitlementRequestFn, string(req.Request))
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{
		"proposalBytes": b64(proposalBytes),
		"signBytes":     b64(signBytes),
		"txId":          txID,
	})
}

// POST /api/farmer/entitlement-requests/update/prepare — body {afm, cert, request}.
// Mirrors entPrepare but targets UpdateEntitlementRequest — the farmer signs ΟΙΔΙΟΣ the
// edit to their declared parcels while the submission window is still OPEN. submit reuses
// the same /api/farmer/entitlement-requests/submit route.
func (fa *farmerAPI) entUpdatePrepare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		AFM     string          `json:"afm"`
		Cert    string          `json:"cert"`
		Request json.RawMessage `json:"request"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Cert == "" || len(req.Request) == 0 {
		httpapi.WriteErr(w, http.StatusBadRequest, "cert and request are required")
		return
	}

	proposalBytes, signBytes, txID, err := fa.gw.PrepareProposal(
		req.Cert, config.EntitlementCC, updateEntitlementRequestFn, string(req.Request))
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{
		"proposalBytes": b64(proposalBytes),
		"signBytes":     b64(signBytes),
		"txId":          txID,
	})
}

// POST /api/farmer/entitlement-requests/submit — body {cert, txBytes, signature}.
// Submits to the orderer and returns immediately. Unlike ΕΑΕ, the entitlement
// request is keyed by farmerId+kapPeriod (not txId) and issuance is asynchronous
// (AADE/Regional/ΛΠΙΣ verification → Ministry allocation → dual-control issuance),
// so the farmer is notified of the OUTCOME (issued/rejected) by email.
func (fa *farmerAPI) entSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		Cert      string `json:"cert"`
		TxBytes   string `json:"txBytes"`
		Signature string `json:"signature"`
	}
	if !decode(w, r, &req) {
		return
	}
	txBytes, sig, ok := unb64Pair(w, req.TxBytes, req.Signature)
	if !ok || req.Cert == "" {
		return
	}

	txID, err := fa.gw.SubmitSigned(req.Cert, txBytes, sig)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}
	fa.s.Log.Info("farmer-submitted entitlement request committed (tx=%s)", txID)
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"txId": txID, "status": "SUBMITTED"})
}

// ── read surface (a self-custody farmer's OWN data) ───────────────────────────
//
// Αγρότες have no Keycloak token, so they cannot use the shared authed read routes
// (/api/farmers, /api/applications, /api/entitlements). These GET endpoints live
// under the exempt /api/farmer/ namespace and expose only PUBLIC world-state read
// through OPEKEPE's own peer/identity. No signature is required — they are pure
// queries; PDC private data (tax/land/IBAN) is never returned here.

// GET /api/farmer/profile?afm=800123456
func (fa *farmerAPI) profile(w http.ResponseWriter, r *http.Request) {
	afm := fa.ownAFM(w, r)
	if afm == "" {
		return
	}
	raw, err := fa.s.Conn.Evaluate(config.EntitlementCC, "FarmerContract:GetFarmer", afm)
	fa.readRespond(w, raw, err)
}

// GET /api/farmer/entitlements?afm=800123456&period=2023-2027
func (fa *farmerAPI) entitlements(w http.ResponseWriter, r *http.Request) {
	afm := fa.ownAFM(w, r)
	if afm == "" {
		return
	}
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if period == "" {
		period = config.DefaultKAPPeriod
	}
	raw, err := fa.s.Conn.Evaluate(config.EntitlementCC, "EntitlementQueryContract:GetFarmerEntitlements", afm, period)
	fa.readRespond(w, raw, err)
}

// GET /api/farmer/entitlement-request?afm=800123456&period=2023-2027
// Returns the farmer's entitlement request (declared parcels) for prefill/editing while
// the submission window is open. 404-style error when no request exists yet.
func (fa *farmerAPI) entitlementRequest(w http.ResponseWriter, r *http.Request) {
	afm := fa.ownAFM(w, r)
	if afm == "" {
		return
	}
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if period == "" {
		period = config.DefaultKAPPeriod
	}
	raw, err := fa.s.Conn.Evaluate(config.EntitlementCC, "EntitlementQueryContract:GetEntitlementRequest", afm, period)
	fa.readRespond(w, raw, err)
}

// GET /api/farmer/entitlement-campaign?period=2023-2027
// Returns the submission window for the KAP period (status OPEN|CLOSED + deadline), so the
// portal knows whether the farmer may still submit/edit.
func (fa *farmerAPI) entitlementCampaign(w http.ResponseWriter, r *http.Request) {
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if period == "" {
		period = config.DefaultKAPPeriod
	}
	raw, err := fa.s.Conn.Evaluate(config.EntitlementCC, "EntitlementCampaignContract:GetEntitlementCampaign", period)
	fa.readRespond(w, raw, err)
}

// GET /api/farmer/subsidy-campaign?year=2026
// Returns the annual ΕΑΕ submission window (status + deadline).
func (fa *farmerAPI) subsidyCampaign(w http.ResponseWriter, r *http.Request) {
	year := strings.TrimSpace(r.URL.Query().Get("year"))
	if year == "" {
		httpapi.WriteErr(w, http.StatusBadRequest, "year is required")
		return
	}
	raw, err := fa.s.Conn.Evaluate(config.SubsidyCC, "SubsidyCampaignContract:GetSubsidyCampaign", year)
	fa.readRespond(w, raw, err)
}

// GET /api/farmer/policy — the currently active ΚΑΠ EligibilityPolicy (read-only).
// Same ledger truth the ΟΠΕΚΕΠΕ admin edits (PolicyContract:GetActivePolicy); exposed
// on the public /api/farmer/* surface so the farmer's informational pages mirror the
// latest policy the ΟΠΕΚΕΠΕ activated instead of showing hardcoded figures. A missing
// policy (nothing seeded yet) maps to 404 — the portal then falls back to the baseline.
func (fa *farmerAPI) policy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	raw, err := fa.s.Conn.Evaluate(config.PolicyCC, "PolicyContract:GetActivePolicy")
	fa.readRespond(w, raw, err)
}

// GET /api/farmer/parcels?afm=800123456&period=2023-2027
// Returns the farmer's verified parcels (parcelId, ha, category, δήμος, geometry)
// read from the Regional PDC via OPEKEPE's own membership — the real κτηματολόγιο
// truth for that farmer, so the portal shows their actual parcels, not a mock.
func (fa *farmerAPI) parcels(w http.ResponseWriter, r *http.Request) {
	afm := fa.ownAFM(w, r)
	if afm == "" {
		return
	}
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if period == "" {
		period = config.DefaultKAPPeriod
	}
	raw, err := fa.s.Conn.Evaluate(config.EntitlementCC, "EntitlementQueryContract:GetFarmerParcels", afm, period)
	fa.readRespond(w, raw, err)
}

// GET /api/farmer/my-applications?afm=800123456
func (fa *farmerAPI) myApplications(w http.ResponseWriter, r *http.Request) {
	afm := fa.ownAFM(w, r)
	if afm == "" {
		return
	}
	raw, err := fa.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:QueryByFarmer", afm)
	fa.readRespond(w, raw, err)
}

// GET /api/farmer/application?id=<txid>
func (fa *farmerAPI) applicationStatus(w http.ResponseWriter, r *http.Request) {
	id, ownerAFM := fa.ownID(w, r, "id")
	if id == "" {
		return
	}
	raw, err := fa.s.Conn.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", id)
	fa.respondIfOwned(w, raw, err, ownerAFM)
}

// GET /api/farmer/application-history?id=<txid>
//
// The history is checked against the application's owner rather than its own
// payload: a history is a list of state transitions and carries no farmerId of
// its own, so the authority on ownership is the application document.
func (fa *farmerAPI) applicationHistory(w http.ResponseWriter, r *http.Request) {
	id, ownerAFM := fa.ownID(w, r, "id")
	if id == "" {
		return
	}
	if !fa.ownsApplication(w, id, ownerAFM) {
		return
	}
	raw, err := fa.s.Conn.Evaluate(config.SubsidyCC, "AuditContract:GetApplicationHistory", id)
	fa.readRespond(w, raw, err)
}

// respondIfOwned writes the document only if its farmerId is the caller's.
//
// An application id is a transaction id — opaque and impractical to guess. That
// is not a reason to skip the check: "hard to guess" is an obstacle, not an
// authorisation decision, and ids leak (screenshots, support tickets, logs).
//
// The answer for someone else's application is 404, not 403. A 403 confirms the
// id exists, which is itself a disclosure — the caller learns they found a real
// application belonging to someone else.
func (fa *farmerAPI) respondIfOwned(w http.ResponseWriter, raw []byte, err error, ownerAFM string) {
	if err != nil {
		fa.readRespond(w, raw, err)
		return
	}
	var doc struct {
		FarmerID string `json:"farmerId"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.FarmerID != ownerAFM {
		httpapi.WriteErr(w, http.StatusNotFound, "no such application for this ΑΦΜ")
		return
	}
	fa.readRespond(w, raw, nil)
}

// ownsApplication reports whether this ΑΦΜ owns the application, writing the
// 404 itself when it does not.
func (fa *farmerAPI) ownsApplication(w http.ResponseWriter, id, ownerAFM string) bool {
	raw, err := fa.s.Conn.Evaluate(config.SubsidyCC, "ApplicationContract:GetApplicationStatus", id)
	if err != nil {
		httpapi.WriteErr(w, http.StatusNotFound, "no such application for this ΑΦΜ")
		return false
	}
	var doc struct {
		FarmerID string `json:"farmerId"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.FarmerID != ownerAFM {
		httpapi.WriteErr(w, http.StatusNotFound, "no such application for this ΑΦΜ")
		return false
	}
	return true
}

// ownAFM returns the ΑΦΜ THIS CALLER is authorised to act for.
//
// Replaces `queryParam(w, r, "afm")` on every read. The difference is the whole
// point of the change: the ΑΦΜ now comes from a session token bound to a
// certificate the farmers CA issued, not from a query string anyone can type.
//
// A farmer can no longer ask for another farmer's profile, entitlements,
// application history or land parcels, because there is nowhere left to put the
// request — the parameter is not read at all.
func (fa *farmerAPI) ownAFM(w http.ResponseWriter, r *http.Request) string {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return ""
	}
	afm, err := fa.sessions.afmFor(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return ""
	}
	return afm
}

// ownID returns an identifier the caller supplied that is scoped to THEM.
//
// Application ids are opaque and unguessable, but "hard to guess" is not an
// authorisation model — so the caller must still hold a session, and the handler
// checks afterwards that the document it fetched belongs to that ΑΦΜ.
func (fa *farmerAPI) ownID(w http.ResponseWriter, r *http.Request, name string) (id, afm string) {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return "", ""
	}
	afm, err := fa.sessions.afmFor(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return "", ""
	}
	id = strings.TrimSpace(r.URL.Query().Get(name))
	if id == "" {
		httpapi.WriteErr(w, http.StatusBadRequest, name+" is required")
		return "", ""
	}
	return id, afm
}

// readRespond writes a chaincode query result (already JSON) or maps the error.
func (fa *farmerAPI) readRespond(w http.ResponseWriter, raw []byte, err error) {
	if err != nil {
		httpapi.WriteErr(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if len(raw) == 0 {
		raw = []byte("null")
	}
	_, _ = w.Write(raw) // #nosec G705 -- served as application/json above, not renderable as HTML
}

// ── small helpers ─────────────────────────────────────────────────────────────

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	body, err := httpapi.ReadBody(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "cannot read body")
		return false
	}
	if err := json.Unmarshal(body, v); err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// unb64Pair decodes two base64 fields, writing a 400 and returning ok=false on error.
func unb64Pair(w http.ResponseWriter, aB64, bB64 string) (a, b []byte, ok bool) {
	var err error
	if a, err = base64.StdEncoding.DecodeString(aB64); err != nil || len(a) == 0 {
		httpapi.WriteErr(w, http.StatusBadRequest, "invalid or empty base64 payload")
		return nil, nil, false
	}
	if b, err = base64.StdEncoding.DecodeString(bB64); err != nil || len(b) == 0 {
		httpapi.WriteErr(w, http.StatusBadRequest, "invalid or empty base64 signature")
		return nil, nil, false
	}
	return a, b, true
}
