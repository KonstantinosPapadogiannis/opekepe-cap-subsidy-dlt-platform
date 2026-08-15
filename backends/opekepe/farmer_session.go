package main

import (
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"opekepe/backends/internal/httpapi"
)

// Farmer sessions — proving WHICH farmer is asking.
//
// ── ΤΟ ΕΥΡΗΜΑ ────────────────────────────────────────────────────────────────
//
// Every read under /api/farmer/* took the ΑΦΜ from a QUERY PARAMETER and trusted
// it. `GET /api/farmer/profile?afm=123456789` returned that farmer's profile,
// entitlements, application history and land parcels to whoever asked — and the
// Oracle satellite publishes exactly these routes to the internet. A Greek ΑΦΜ is
// nine digits; enumerating them is not an attack, it is a loop.
//
// The write path was never affected: a submission is signed by the farmer's own
// key and the chaincode binds it to the `afm` attribute in their certificate.
// Only the READS were open, which is the easy half to overlook, because nothing
// visibly breaks.
//
// ── ΓΙΑΤΙ ΟΧΙ ΑΠΛΩΣ «ΒΑΛΕ KEYCLOAK» ─────────────────────────────────────────
//
// Because a farmer has no staff account and must never need one. They already
// hold something better: a private key under FarmersMSP that only they possess,
// carrying their ΑΦΜ as a certificate attribute. That is a stronger proof of
// identity than any password, and it is already in their wallet.
//
// So: the wallet signs a server-issued nonce, the connector verifies the
// signature against the certificate, reads the ΑΦΜ FROM THE CERTIFICATE, and
// issues a short-lived token bound to it. From then on the ΑΦΜ comes from the
// token — the query parameter is ignored entirely, so there is nothing left to
// tamper with.

const (
	// farmerSessionTTL — long enough for a working session, short enough that a
	// leaked token is not a standing key. The wallet re-signs a nonce silently.
	farmerSessionTTL = 30 * time.Minute
	// challengeTTL — a nonce must be spent quickly; it is single-use anyway.
	challengeTTL = 2 * time.Minute
	// sessionPrefix — domain separation for what the wallet signs. MUST match
	// SESSION_PREFIX in frontends/wallet-extension/background.js.
	sessionPrefix = "opekepe-farmer-session:"
)

// farmerSessions issues and verifies the tokens.
type farmerSessions struct {
	secret []byte
	caPool *x509.CertPool

	// taxisnet verifies the ΑΑΔΕ-issued citizen token. A farmer who has logged in
	// through Taxisnet has ALREADY proved which ΑΦΜ they are — see afmFor.
	taxisnet *taxisnetVerifier

	mu     sync.Mutex
	nonces map[string]time.Time // outstanding challenges → expiry
}

// newFarmerSessions builds the issuer.
//
// The signing secret is derived from the org's own OAUTH_JWT_SECRET rather than
// being a second thing to configure and rotate. It is domain-separated so a
// farmer session token can never be replayed as a Taxisnet token, or the reverse.
func newFarmerSessions(caPool *x509.CertPool, taxisnet *taxisnetVerifier) (*farmerSessions, error) {
	base := os.Getenv("OAUTH_JWT_SECRET")
	if base == "" {
		if strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_ENABLED"))) != "false" {
			return nil, errors.New("OAUTH_JWT_SECRET is unset while AUTH_ENABLED is not \"false\" — " +
				"refusing to sign farmer sessions with a published constant")
		}
		base = "opekepe-taxisnet-dev-secret-change-in-prod" // #nosec G101 -- dev-only, gated above
	}
	sum := sha256.Sum256([]byte("farmer-session-v1|" + base))
	return &farmerSessions{
		secret:   sum[:],
		caPool:   caPool,
		taxisnet: taxisnet,
		nonces:   make(map[string]time.Time),
	}, nil
}

// register mounts the two session routes. Both are AudFarmer in the route policy:
// they are how a farmer ACQUIRES proof, so they cannot themselves demand it.
func (fs *farmerSessions) register(mux *http.ServeMux) {
	mux.HandleFunc("/api/farmer/session/challenge", fs.challenge)
	mux.HandleFunc("/api/farmer/session", fs.open)
}

// POST /api/farmer/session/challenge → {nonce, expiresAt}
//
// The nonce is server-chosen and single-use, which is what stops a captured
// signature from being replayed later: the wallet cannot sign anything useful in
// advance, and a signature is only ever valid for the one nonce it names.
func (fs *farmerSessions) challenge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, "could not generate a challenge")
		return
	}
	nonce := hex.EncodeToString(b)
	exp := time.Now().Add(challengeTTL)

	fs.mu.Lock()
	fs.sweepLocked()
	fs.nonces[nonce] = exp
	fs.mu.Unlock()

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"nonce":     nonce,
		"expiresAt": exp.UTC().Format(time.RFC3339),
	})
}

// POST /api/farmer/session  {cert, nonce, signature} → {token, afm, expiresAt}
//
// signature is DER-encoded ECDSA over SHA-256 of the nonce — the same shape the
// wallet already produces for a Fabric proposal, so no new signing code is needed
// on the client side.
func (fs *farmerSessions) open(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		Cert      string `json:"cert"`
		Nonce     string `json:"nonce"`
		Signature string `json:"signature"`
	}
	raw, err := httpapi.ReadBody(r)
	if err != nil || json.Unmarshal(raw, &req) != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "invalid body")
		return
	}

	// Spend the nonce FIRST, whatever happens next. A nonce that survives a failed
	// attempt is a nonce an attacker can keep trying signatures against.
	if !fs.spend(req.Nonce) {
		httpapi.WriteErr(w, http.StatusUnauthorized, "unknown or expired challenge")
		return
	}

	cert, err := fs.verifiedCert(req.Cert)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, "certificate rejected: "+err.Error())
		return
	}
	sig, err := base64.StdEncoding.DecodeString(req.Signature)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "signature is not base64")
		return
	}
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		httpapi.WriteErr(w, http.StatusUnauthorized, "certificate does not carry an ECDSA key")
		return
	}
	// ΤΙ ΑΚΡΙΒΩΣ ΥΠΟΓΡΑΦΕΤΑΙ: sessionPrefix + nonce, ποτέ σκέτο το nonce.
	//
	// Το πρόθεμα είναι domain separation. Χωρίς αυτό, το «υπόγραψε αυτά τα bytes»
	// του challenge θα ήταν ένα γενικό signing oracle: κάθε τυχαία συμβολοσειρά
	// που θα κατάφερνε κάποιος να περάσει ως nonce θα επέστρεφε έγκυρη υπογραφή
	// του αγρότη. Με το πρόθεμα, ΟΤΙΔΗΠΟΤΕ υπογράφει αυτή η διαδρομή ξεκινά με
	// σταθερό, αναγνωρίσιμο κείμενο — δεν μπορεί ποτέ να είναι έγκυρο Fabric
	// proposal ή envelope, που έχουν τελείως άλλη δομή.
	//
	// Το wallet υπογράφει ΤΟ ΙΔΙΟ σχήμα (background.js::handleSignSession, σταθερά
	// SESSION_PREFIX) και αρνείται να υπογράψει οτιδήποτε άλλο.
	digest := sha256.Sum256([]byte(sessionPrefix + req.Nonce))
	if !ecdsa.VerifyASN1(pub, digest[:], sig) {
		httpapi.WriteErr(w, http.StatusUnauthorized, "signature does not match the certificate")
		return
	}

	// THE ΑΦΜ COMES FROM THE CERTIFICATE, never from the request. The farmer does
	// not get to say who they are; their certificate does, and only the CA can
	// have written it.
	afm, err := afmFromCert(cert)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return
	}

	exp := time.Now().Add(farmerSessionTTL)
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"token":     fs.mint(afm, exp),
		"afm":       afm,
		"expiresAt": exp.UTC().Format(time.RFC3339),
	})
}

// verifiedCert parses the PEM and checks it chains to the FarmersMSP CA.
//
// Without this any self-signed certificate carrying an `afm` attribute would be
// accepted — the signature check alone only proves the caller holds the key that
// matches the certificate they sent, not that anyone issued it.
func (fs *farmerSessions) verifiedCert(certPEM string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil {
		return nil, errors.New("not a PEM certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	if fs.caPool != nil {
		if _, err := cert.Verify(x509.VerifyOptions{
			Roots:     fs.caPool,
			KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
		}); err != nil {
			return nil, fmt.Errorf("not issued by the farmers CA: %w", err)
		}
	}
	if time.Now().After(cert.NotAfter) {
		return nil, errors.New("certificate has expired")
	}
	return cert, nil
}

// afmFromCert reads the `afm` attribute Fabric CA embeds in the certificate.
//
// Fabric stores attributes as a JSON document in a custom extension
// (1.2.3.4.5.6.7.8.1): {"attrs":{"afm":"123456789", …}}. This is the same value
// the chaincode reads with GetAttributeValue("afm") to bind a submission to its
// author, so the REST surface and the ledger agree on identity by construction.
func afmFromCert(cert *x509.Certificate) (string, error) {
	for _, ext := range cert.Extensions {
		if ext.Id.String() != "1.2.3.4.5.6.7.8.1" {
			continue
		}
		var doc struct {
			Attrs map[string]string `json:"attrs"`
		}
		if err := json.Unmarshal(ext.Value, &doc); err != nil {
			return "", errors.New("certificate attributes are unreadable")
		}
		if afm := strings.TrimSpace(doc.Attrs["afm"]); afm != "" {
			return afm, nil
		}
	}
	return "", errors.New("certificate carries no ΑΦΜ attribute — not a farmer identity")
}

// ── token format ─────────────────────────────────────────────────────────────
//
// "<afm>.<expiryUnix>.<hmac>" — deliberately not a JWT.
//
// A JWT would bring an algorithm field, and an algorithm field is a decision the
// verifier must make about a value the attacker supplies. There is exactly one
// issuer and one verifier here, both this process, so a fixed HMAC over two
// fields has nothing to negotiate and nothing to confuse.

func (fs *farmerSessions) mint(afm string, exp time.Time) string {
	body := afm + "." + strconv.FormatInt(exp.Unix(), 10)
	return body + "." + fs.sign(body)
}

func (fs *farmerSessions) sign(body string) string {
	m := hmac.New(sha256.New, fs.secret)
	m.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// verify returns the ΑΦΜ a token is bound to, or an error.
func (fs *farmerSessions) verify(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("malformed session token")
	}
	body := parts[0] + "." + parts[1]
	// Constant time: a byte-by-byte comparison leaks how much of a forged tag was
	// right, which is enough to construct the rest.
	if !hmac.Equal([]byte(parts[2]), []byte(fs.sign(body))) {
		return "", errors.New("session token signature is invalid")
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return "", errors.New("session has expired")
	}
	return parts[0], nil
}

// afmFor returns the ΑΦΜ this request is authorised to act for.
//
// Handlers call this INSTEAD of reading a query parameter. There is no way to ask
// for another farmer's data, because there is no longer anywhere to put the
// request.
//
// ── ΔΥΟ ΑΠΟΔΕΙΞΕΙΣ, ΟΧΙ ΜΙΑ ───────────────────────────────────────────────────
//
// Ένας αγρότης αποδεικνύει ποιος είναι με δύο τρόπους, και ΚΑΙ ΟΙ ΔΥΟ είναι
// γνήσιοι — ο καθένας δένει κρυπτογραφικά σε ΕΝΑ συγκεκριμένο ΑΦΜ:
//
//	① farmer session  — υπέγραψε ένα nonce με το κλειδί του FarmersMSP που κρατά
//	                    ΜΟΝΟΣ του (self-custody wallet). Το ΑΦΜ διαβάζεται από το
//	                    πιστοποιητικό.
//	② Taxisnet token  — συνδέθηκε στην ΑΑΔΕ. Το token είναι υπογεγραμμένο JWT και
//	                    φέρει το επαληθευμένο ΑΦΜ του πολίτη.
//
// Δεχόμαστε και τα δύο επειδή είναι ΔΥΟ ΔΙΑΦΟΡΕΤΙΚΟΙ ΑΝΘΡΩΠΟΙ στην ίδια οθόνη:
// ο αγρότης που έχει ήδη εγκαταστήσει το wallet, και ο πολίτης που μόλις
// ενέκριναν την εγγραφή του και ΔΕΝ έχει ακόμη πιστοποιητικό — αλλά δικαιούται
// απολύτως να δει την πορεία της αίτησής του.
//
// Δεχόμενοι μόνο το ①, η πύλη έσπασε ολόκληρη: στέλνει το Taxisnet token (το μόνο
// που έχει), κάθε ανάγνωση γύριζε 401, ο interceptor του portal έσβηνε το
// αποθηκευμένο ΑΦΜ, η σελίδα έπεφτε σε placeholder και έδειχνε «δεν υπάρχει
// αίτηση» ενώ η αίτηση ήταν κανονικά στο ledger — με τα queries να ξαναδοκιμάζουν
// κάθε λίγα δευτερόλεπτα. Ένας έλεγχος ιδιοκτησίας που κλειδώνει έξω τον
// ιδιοκτήτη δεν είναι ασφάλεια.
//
// Η ΤΡΥΠΑ ΠΑΡΑΜΕΝΕΙ ΚΛΕΙΣΤΗ: το `?afm=` δεν διαβάζεται από κανένα μονοπάτι. Χωρίς
// μία από τις δύο αποδείξεις δεν υπάρχει ΑΦΜ, άρα δεν υπάρχει απάντηση.
func (fs *farmerSessions) afmFor(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return "", errors.New("this endpoint needs a farmer session (POST /api/farmer/session) or a Taxisnet login")
	}
	tok := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))

	// ① Το δικό μας session token: <ΑΦΜ>.<λήξη>.<HMAC>. Δοκιμάζεται πρώτο γιατί
	//    είναι φθηνό και δεν μπορεί να μπερδευτεί με JWT (τρία μέρη, αλλά το
	//    πρώτο είναι σκέτο ΑΦΜ, όχι base64 header).
	if afm, err := fs.verify(tok); err == nil {
		return afm, nil
	}

	// ② Το Taxisnet token της ΑΑΔΕ. Το μυστικό είναι domain-separated από το δικό
	//    μας, οπότε ένα token δεν μπορεί ποτέ να περάσει για το άλλο.
	if fs.taxisnet != nil {
		if u, err := fs.taxisnet.verify(tok); err == nil && u.AFM != "" {
			return u.AFM, nil
		}
	}
	return "", errors.New("this session is not valid for any ΑΦΜ")
}

func (fs *farmerSessions) spend(nonce string) bool {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	exp, ok := fs.nonces[nonce]
	if !ok {
		return false
	}
	delete(fs.nonces, nonce)
	return time.Now().Before(exp)
}

// sweepLocked drops expired nonces. Called on issue, so the map is bounded by the
// rate of challenges within one TTL rather than growing for the process lifetime.
func (fs *farmerSessions) sweepLocked() {
	now := time.Now()
	for n, exp := range fs.nonces {
		if now.After(exp) {
			delete(fs.nonces, n)
		}
	}
}
