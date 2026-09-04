#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: identity — ΠΟΙΟΣ ΕΙΝΑΙ ΠΟΙΟΣ ΣΤΟ CONSORTIUM.
#
#   CA πάνω → κάθε φορέας εκδίδει ΜΟΝΟΣ ΤΟΥ τις ταυτότητές του (peer, orderer,
#   admin, backend) → δημοσιεύει ΜΟΝΟ το δημόσιο υλικό του στο exchange/.
#
# ── Η ΚΡΙΣΙΜΗ ΔΙΑΦΟΡΑ DEV/PROD ──────────────────────────────────────────────
#
# dev  Ένας host τα κάνει όλα, άρα μπορεί να εκδώσει τις ταυτότητες και των έξι.
#      Είναι ΒΟΛΕΙΑ, όχι το μοντέλο.
# prod Κάθε μηχάνημα εκδίδει ΜΟΝΟ τις δικές του. Κανένας δεν κατέχει το κλειδί
#      άλλου φορέα — αυτό ΕΙΝΑΙ το μοντέλο εμπιστοσύνης, και γι' αυτό το
#      δημόσιο υλικό ταξιδεύει μέσω exchange.sh και το ιδιωτικό ποτέ.
#
# Οι CA των ΦΟΡΕΩΝ κατεβαίνουν μετά: χρειάζονται για να ΕΚΔΩΣΟΥΝ ταυτότητες, όχι
# για να τρέχει το δίκτυο. Έξι CA που ακούν χωρίς λόγο είναι επιφάνεια επίθεσης.
#
# ── Η ΕΞΑΙΡΕΣΗ: ca.farmers ──────────────────────────────────────────────────
#
# Το CA των αγροτών ΔΕΝ είναι εργαλείο bootstrap — είναι υπηρεσία που τρέχει.
# Κάθε νέος αγρότης περνάει από αυτό ΔΥΟ φορές, σε ώρα λειτουργίας:
#
#   ① υπάλληλος εγκρίνει εγγραφή → approveAndNotify → fabric.FarmerCARegister
#      → POST https://ca.farmers:7054/api/v1/register   (φτιάχνει το one-time
#        secret που ταχυδρομείται στον πολίτη)
#   ② ο πολίτης κάνει enroll από την πύλη → POST /api/farmer/enroll → ο
#      connector κάνει proxy το CSR του wallet στο ίδιο CA.
#
# Αν κατέβει, και οι δύο διαδρομές γυρίζουν 502 και ΚΑΝΕΝΑΣ νέος αγρότης δεν
# μπορεί να μπει στο σύστημα — με ένα stack που κατά τα άλλα δείχνει υγιές.
# Μένει λοιπόν πάνω, και το βήμα connectors το ελέγχει ως εξάρτηση.
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="CAs issue each org's own identities; public bundles published"

step_identity_up() {
  local org
  # Create the crypto tree AS THE OPERATOR, before any container touches it.
  #
  # The CA container bind-mounts organizations/fabric-ca/<org>. Docker creates a
  # missing bind-mount path as ROOT, so the very first `up -d ca` on a clean tree
  # leaves organizations/ owned by root — and the host-side enrolment that follows
  # (fabric-ca-client runs as the operator) then cannot create its sibling MSP
  # directory. The failure reads as "Permission denied" three lines into enrolment,
  # long after the container that caused it looked perfectly healthy.
  #
  # …αλλά αυτό προϋποθέτει ότι ο ΓΟΝΕΑΣ είναι δικός μας. Σε μηχάνημα όπου ένα
  # προηγούμενο τρέξιμο πρόλαβε να αφήσει το ίδιο το organizations/ στον root, το
  # mkdir παρακάτω σκάει με σκέτο «Άρνηση πρόσβασης» από το coreutils — χωρίς
  # συμφραζόμενα, χωρίς να πει ποιος το κατέχει, και χωρίς να πει τι να κάνεις.
  # Ο έλεγχος είναι μία γραμμή· το μήνυμα που αντικαθιστά αξίζει δέκα λεπτά.
  _assert_crypto_writable

  for org in $(identity_orgs); do
    mkdir -p "${DEPLOY_DIR}/organizations/fabric-ca/${org}" \
             "${DEPLOY_DIR}/organizations/$(topo_msp_dir "${org}")"
  done

  section "Starting the certificate authorities"
  for org in $(identity_orgs); do ensureServiceImages "${org}" ca; done
  for org in $(identity_orgs); do dc "${org}" up -d ca; done

  if [ "${MODE}" = prod ]; then
    # This machine enrols ITSELF and nobody else, then publishes its public
    # bundle to the exchange hub for the rest of the consortium to collect.
    org="$(step_orgs)"
    enrollSelf "${org}"
    exportPublicBundle "${org}"
    _publish_bundle "${org}"

    # …and the citizen org, if this machine hosts it. FarmersMSP is a full
    # Application org in the channel config, so genesis cannot be assembled until
    # its public bundle exists — and nobody except its host can produce it.
    if hosts_farmers_ca; then
      section "Co-hosted citizen CA (FarmersMSP)"
      enrollSelf farmers
      exportPublicBundle farmers
      _publish_bundle farmers
    fi
  else
    generateAllCrypto      # dev convenience: one host enrols every org
  fi

  section "Stopping the certificate authorities (identities are minted, not served)"
  for org in $(step_orgs); do
    [ "${org}" = farmers ] && continue      # see the header: this one SERVES
    dc "${org}" rm -sf ca >/dev/null 2>&1 || true
  done
  if hosts_farmers_ca; then
    wait_ca farmers "$(ca_cert_path farmers)" 60 \
      || { gate_fail; die "the citizen CA is not serving — no farmer could enrol"; }
    ok "ca.farmers stays up (farmer registration + enrolment need it at runtime)"
  fi

  for org in $(identity_orgs); do
    wait_bundle "$(topo_msp_id "${org}")" 5 \
      || { gate_fail; die "no public bundle was produced for ${org}"; }
  done
  ok "identity established for: $(identity_orgs | tr '\n' ' ')"
}

step_identity_gate() {
  local org
  for org in $(identity_orgs); do
    wait_bundle "$(topo_msp_id "${org}")" 2 || return 1
  done
  # The citizen CA is part of this step's OUTCOME, not just its tooling.
  if hosts_farmers_ca; then
    wait_ca farmers "$(ca_cert_path farmers)" 3 || return 1
  fi
  return 0
}

step_identity_down() {
  local org
  for org in $(identity_orgs); do dc "${org}" rm -sf ca >/dev/null 2>&1 || true; done
  info "CAs removed (crypto on disk is untouched — use 'ctl reset' to clear it)"
}

# _assert_crypto_writable — το organizations/ πρέπει να ανήκει στον χειριστή.
#
# ΓΙΑΤΙ ΔΕΝ ΤΟ ΔΙΟΡΘΩΝΟΥΜΕ ΜΟΝΟΙ ΜΑΣ: ένα chown χρειάζεται root, και αυτό το
# script αρνείται επίτηδες να τρέξει ως root. Το να ζητούσε sudo μόνο του θα
# έσπαγε ακριβώς τον κανόνα που προστατεύει τα υπόλοιπα αρχεία του repo από το να
# γίνουν κι αυτά root-owned. Λέμε λοιπόν τι φταίει και ποια είναι η μία εντολή.
_assert_crypto_writable() {
  local d="${DEPLOY_DIR}/organizations"
  [ -e "${d}" ] || return 0          # δεν υπάρχει ακόμη — το mkdir θα το φτιάξει σωστά
  [ -w "${d}" ] && return 0
  error "το ${d} δεν είναι εγγράψιμο από εσένα (ανήκει σε $(stat -c '%U:%G' "${d}" 2>/dev/null || echo '?'))."
  error "Το δημιούργησε ο docker ως root, σε bind-mount που έλειπε."
  error "Ανάκτησέ το ΧΩΡΙΣ να σβήσεις τίποτα — το crypto σου μέσα είναι έγκυρο:"
  error "    sudo chown -R \"\$(id -un):\$(id -gn)\" ${d}"
  die   "refusing to continue with a crypto tree this user cannot write"
}

# _publish_bundle <org> — push this machine's PUBLIC material to the hub.
#
# Only public material moves, and exchange.sh asserts that on both ends. A
# private key crossing this boundary would end the consortium's whole premise.
_publish_bundle() {
  local ex="${DEPLOY_DIR}/org/exchange.sh"
  [ -x "${ex}" ] || return 0
  "${ex}" push || warn "could not push the public bundle — run './org/exchange.sh push' when the hub is up"
}
