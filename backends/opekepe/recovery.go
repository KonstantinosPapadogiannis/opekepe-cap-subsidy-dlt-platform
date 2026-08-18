package main

import (
	"net/http"
	"strings"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/fabric"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mail"
)

// recoveryRequest — POST /api/farmer/recovery-request.
//
// Fallback path for a farmer who lost their wallet/device and has no encrypted
// backup (keystore.js) to restore from. Reuses the SAME Taxisnet-authenticated
// verification submitRequest uses, but — unlike first-time registration — only
// works for an ΑΦΜ that has ALREADY reached RegEnrolled once; first-time
// registrants keep using /api/farmer/registration-request.
//
// On success: (1) deactivate the OLD on-chain identity immediately, closing its
// self-custody write path at Fabric-commit speed (no CRL/config-update needed);
// (2) issue a fresh one-time FarmersMSP CA enrollment secret for the SAME afm
// (FarmerCARegister resets the secret on the existing CA identity — the δ' session
// idempotency fix); (3) email it. Re-enrolling with a NEW keypair/CSR via
// POST /api/farmer/enroll reissues a cert for the same FabricID (farmer_<afm>) —
// everything keyed by ΑΦΜ (history/entitlements/ΕΑΕ status) is left untouched. Once
// the new enrollment lands, onEnrolled (api.go) sees Status==RegEnrolled and flips
// the farmer back Active via ReactivateFarmer instead of MarkEnrolled.
func (rs *registrationService) recoveryRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	user, err := rs.taxisnet.fromRequest(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return
	}

	reg, err := rs.bo.registrationByAFM(r.Context(), user.AFM)
	if err != nil {
		httpapi.WriteErr(w, http.StatusNotFound, "δεν βρέθηκε προηγούμενη εγγραφή για αυτό το ΑΦΜ")
		return
	}
	if reg.Status != RegEnrolled {
		httpapi.WriteErr(w, http.StatusConflict,
			"η ανάκτηση πρόσβασης αφορά μόνο ήδη εγγεγραμμένους αγρότες — χρησιμοποιήστε την εγγραφή")
		return
	}

	// Close the old key's write path immediately. "already inactive" is benign — a
	// repeated recovery-request (e.g. the farmer never finished re-enrolling after a
	// first attempt) must not fail here.
	if _, err := rs.s.Conn.Submit(config.EntitlementCC, "FarmerContract:DeactivateFarmer", reg.AFM); err != nil &&
		!strings.Contains(err.Error(), "already inactive") {
		httpapi.WriteErr(w, http.StatusInternalServerError, "deactivate-on-recovery: "+err.Error())
		return
	}

	_, secret, err := fabric.FarmerCARegister(reg.AFM, reg.Category)
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, "register-ca: "+err.Error())
		return
	}

	// Ξανάνοιγμα του παραθύρου έκδοσης: enrolled → approved.
	//
	// Χωρίς αυτό η ανάκτηση θα έστελνε έναν κωδικό που δεν εξαργυρώνεται ποτέ — ο
	// φύλακας του /api/farmer/enroll δέχεται ΜΟΝΟ `approved` (onboarding_guard.go).
	// Αυτή είναι επίσης η ΜΟΝΗ μετάβαση προς τα πίσω σε ολόκληρο τον κύκλο ζωής, και
	// γίνεται εδώ επειδή εδώ — και μόνο εδώ — προηγήθηκαν τα δύο πράγματα που τη
	// δικαιολογούν: ταυτοποίηση του πολίτη στο Taxisnet και απενεργοποίηση του παλιού
	// κλειδιού on-chain. Το enrolled_at μένει άθικτο· είναι αυτό που θα πει αργότερα
	// στο onEnrolled (api.go) ότι πρόκειται για ανάκτηση και όχι για πρώτη εγγραφή.
	if err := rs.bo.reopenEnrollment(r.Context(), reg.AFM); err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, "reopen-enrollment: "+err.Error())
		return
	}

	if reg.Email != "" {
		if err := mail.SendRecoveryApproved(rs.mail, reg.Email, reg.AFM, secret, rs.portal); err != nil {
			rs.s.Log.Warn("recovery email failed for %s: %v", reg.AFM, err)
		}
	}

	rs.s.Log.Info("recovery approved for ΑΦΜ %s (old identity deactivated, new CA secret issued)", reg.AFM)
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "recovery approved", "afm": reg.AFM})
}
