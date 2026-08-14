#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΕΕ-1 — «Ποια τοπολογία αποδίδει διαμοιρασμό αρμοδιοτήτων μεταξύ επτά φορέων
#         ΧΩΡΙΣ ΚΕΝΤΡΙΚΟ ΣΗΜΕΙΟ ΕΛΕΓΧΟΥ;»
#
# Το ερώτημα είναι διατυπωμένο σαν σχεδιαστικό, αλλά είναι ελέγξιμο. «Κανένα
# κεντρικό σημείο ελέγχου» σημαίνει τέσσερα πράγματα που ή ισχύουν ή δεν ισχύουν:
#
#   Α. ΔΙΑΚΥΒΕΡΝΗΣΗ  Καμία αλλαγή διαμόρφωσης, καμία δέσμευση chaincode χωρίς
#                    πλειοψηφία. → `bench govern --assert` (ζωντανό config block)
#   Β. ΔΙΑΤΑΞΗ       Η συναίνεση μοιράζεται σε ≥4 ΑΝΕΞΑΡΤΗΤΟΥΣ φορείς, κανένας με
#                    δύο ψήφους. → ίδιο εργαλείο
#   Γ. ΑΝΤΙΓΡΑΦΑ     Κάθε φορέας κρατά ΔΙΚΟ του πλήρες αντίγραφο του καθολικού.
#                    → σύγκριση ύψους ανά peer
#   Δ. ΑΡΜΟΔΙΟΤΗΤΑ   Ο ρόλος του καθενός είναι δεσμευτικός: ο παρατηρητής ΔΕΝ
#                    γράφει, ο ΟΠΕΚΕΠΕ ΔΕΝ εκδίδει δικαιώματα μόνος του.
#                    → πραγματική απόπειρα εγγραφής που ΠΡΕΠΕΙ να απορριφθεί
#
# Το Ε («και αν πεθάνει ο ενορχηστρωτής;») απαντιέται στο
# tests/resilience/orderer-failover.sh — δεν αποδεικνύεται με ανάγνωση, μόνο
# σκοτώνοντάς τον.
#
# ΕΙΝΑΙ ΜΗ ΚΑΤΑΣΤΡΟΦΙΚΟ: μόνο αναγνώσεις και ΑΠΟΤΥΧΗΜΕΝΕΣ (εξ ορισμού) εγγραφές.
# ═══════════════════════════════════════════════════════════════════════════════
# shellcheck source=../resilience/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")/../resilience" && pwd)/lib/common.sh"
trap - EXIT INT TERM   # δεν σπάμε τίποτα εδώ· δεν χρειάζεται trap αποκατάστασης

LABEL="$(hostname)"
[ "${1:-}" = "--label" ] && { LABEL="$2"; shift 2; }

section "ΕΕ-1 · ΔΙΑΜΟΙΡΑΣΜΟΣ ΑΡΜΟΔΙΟΤΗΤΩΝ ΧΩΡΙΣ ΚΕΝΤΡΙΚΟ ΣΗΜΕΙΟ ΕΛΕΓΧΟΥ"
build_bench
FAILS=0
note() { FAILS=$((FAILS+1)); }

# ── Α + Β · Διακυβέρνηση και διάταξη, από το ΖΩΝΤΑΝΟ config block ─────────────
step "Α+Β · πολιτικές και σύνθεση της διάταξης"
if bench govern --assert; then
  ok "όλα τα αναλλοίωτα διακυβέρνησης ισχύουν"
else
  fail "παραβίαση αναλλοίωτου διακυβέρνησης — δες παραπάνω"; note
fi

# ── Γ · Κάθε φορέας κρατά δικό του αντίγραφο ─────────────────────────────────
section "Γ · ΑΝΕΞΑΡΤΗΤΑ ΑΝΤΙΓΡΑΦΑ ΤΟΥ ΚΑΘΟΛΙΚΟΥ"
#
# Η ΠΡΟΗΓΟΥΜΕΝΗ ΕΚΔΟΧΗ ΡΩΤΟΥΣΕ ΜΟΝΟ ΟΣΟΥΣ ΕΙΧΕ ΤΟ MSP ΤΟΥΣ — δηλαδή, σε
# παραγωγή, ΕΝΑΝ, και το δήλωνε ως «ελέγχεται στο dev». Δεν χρειάζεται όμως να
# έχουμε το ξένο MSP: ζητάμε από κάθε φορέα να ρωτήσει τον ΕΑΥΤΟ του (το
# `peer channel getinfo` τρέχει μέσα στο δικό του container, με το δικό του
# κλειδί) και μεταφέρουμε μόνο την απάντηση. Η απομόνωση μένει ακέραιη.
#
# Συγκρίνουμε ΚΑΙ το hash, όχι μόνο το ύψος: δύο peers μπορεί να δείχνουν 113 με
# διαφορετικό περιεχόμενο. Ίδιο currentBlockHash σημαίνει ίδια αλυσίδα, μπλοκ
# προς μπλοκ, από το γένεσις μέχρι εδώ — αυτό είναι το τεκμήριο του «αντίγραφο».
HEIGHTS=""
HASHES=""
COMPARED=0
UNREACHABLE=""
while read -r org ip; do
  [ -n "${org}" ] || continue
  if ! read -r h hash < <(mesh_peer_info "${org}" "${ip}"); then
    UNREACHABLE="${UNREACHABLE} ${org}"
    dim "peer0.${org}  απρόσιτο (${ip}) — δεν μετράει ως επιτυχία"
    continue
  fi
  info "peer0.${org}  ύψος ${h}  hash ${hash:0:16}…"
  HEIGHTS="${HEIGHTS} ${h}"
  HASHES="${HASHES} ${hash}"
  COMPARED=$((COMPARED+1))
done < <(mesh_orgs)

[ -n "${UNREACHABLE}" ] && warn "απρόσιτα μηχανήματα:${UNREACHABLE}"

if [ "${COMPARED}" -eq 0 ]; then
  fail "δεν ρωτήθηκε κανένας peer"; note
elif [ "${COMPARED}" -eq 1 ]; then
  warn "μόνο 1 peer απάντησε — η ισοτιμία δεν ελέγχεται με ένα δείγμα."
else
  # shellcheck disable=SC2086  # σκόπιμο word-splitting: λίστα χωρισμένη με κενά
  MIN="$(printf '%s\n' ${HEIGHTS} | sort -n | head -1)"
  # shellcheck disable=SC2086
  MAX="$(printf '%s\n' ${HEIGHTS} | sort -n | tail -1)"
  SPREAD=$(( MAX - MIN ))
  # shellcheck disable=SC2086
  DISTINCT_HASHES="$(printf '%s\n' ${HASHES} | sort -u | wc -l)"

  # Ανοχή 2 μπλοκ: οι peers δεσμεύουν ασύγχρονα και η μέτρηση δεν είναι στιγμιαία.
  if [ "${SPREAD}" -le 2 ]; then
    ok "${COMPARED} peers σε ${COMPARED} μηχανήματα, διαφορά ύψους ${SPREAD} μπλοκ"
  else
    fail "${COMPARED} peers με διαφορά ${SPREAD} μπλοκ — κάποιος έχει μείνει πίσω"; note
  fi

  # Το hash συγκρίνεται ΜΟΝΟ όταν τα ύψη ταυτίζονται: σε διαφορετικό ύψος η
  # διαφορά hash είναι αναμενόμενη και δεν λέει τίποτα για την ισοτιμία.
  if [ "${SPREAD}" -eq 0 ]; then
    if [ "${DISTINCT_HASHES}" -eq 1 ]; then
      ok "ΙΔΙΟ currentBlockHash και στους ${COMPARED} — πανομοιότυπο καθολικό, όχι απλώς ισομήκες"
    else
      fail "ίδιο ύψος αλλά ${DISTINCT_HASHES} ΔΙΑΦΟΡΕΤΙΚΑ hash — ΔΙΑΣΠΑΣΗ ΑΛΥΣΙΔΑΣ"; note
    fi
  else
    dim "τα ύψη διαφέρουν κατά ${SPREAD} — το hash δεν συγκρίνεται (αναμενόμενα διαφορετικό)"
  fi
fi

# ── Δ · Ο ρόλος είναι δεσμευτικός ────────────────────────────────────────────
section "Δ · Ο ΡΟΛΟΣ ΔΕΣΜΕΥΕΙ — ΑΠΟΠΕΙΡΑ ΠΟΥ ΠΡΕΠΕΙ ΝΑ ΑΠΟΡΡΙΦΘΕΙ"
#
# Ο EU Observer είναι committer-only: βλέπει τα πάντα, δεν γράφει τίποτα. Αν
# μπορούσε να καταχωρίσει αγρότη, ο ρόλος «παρατηρητής» θα ήταν διακοσμητικός.
# Η απόπειρα γίνεται με ΠΡΑΓΜΑΤΙΚΗ υπογραφή του EUObserverMSP — δεν προσποιούμαστε.
OBS_MSP_DIR="$(awk '$1 == "euobserver" {print $4}' "${DEPLOY_DIR}/topology.conf")"
OBS_IP="$(awk '$1 == "euobserver" {print $2}' "${DEPLOY_DIR}/topology.conf")"
OBSERVER_VERDICT="not-tested"

if [ -d "${DEPLOY_DIR}/organizations/${OBS_MSP_DIR}/users/backend@euobserver/msp/signcerts" ]; then
  # ── dev: έχουμε το MSP του παρατηρητή εδώ ──────────────────────────────────
  step "απόπειρα RegisterFarmer ως EUObserverMSP (πρέπει να ΑΠΟΤΥΧΕΙ)"
  if OUT="$(bench latency --org euobserver --workloads write-farmer --n 1 --warmup 0 --dense 0 \
              --label "${LABEL}-ee1-negative" --out "$(mktemp -d)" --allow-prod-writes 2>&1)"; then
    if printf '%s' "${OUT}" | grep -q 'ok=0'; then
      ok "απορρίφθηκε — ο παρατηρητής δεν γράφει"
      OBSERVER_VERDICT="rejected"
      printf '%s' "${OUT}" | grep -oE 'only OpekepeMSP[^"]*' | head -1 | while read -r l; do dim "${l}"; done
    else
      fail "Ο ΠΑΡΑΤΗΡΗΤΗΣ ΕΓΡΑΨΕ ΣΤΟ ΚΑΘΟΛΙΚΟ — σοβαρή παραβίαση αρμοδιοτήτων"; note
      OBSERVER_VERDICT="ACCEPTED-CRITICAL"
    fi
  else
    ok "απορρίφθηκε στην προσυπογραφή — ο παρατηρητής δεν γράφει"
    OBSERVER_VERDICT="rejected"
  fi

else
  # ── παραγωγή: το MSP του παρατηρητή ζει ΜΟΝΟ στο μηχάνημά του ──────────────
  #
  # Δεν το φέρνουμε εδώ — πάμε εμείς εκεί. Η πρόταση υπογράφεται στο μηχάνημα
  # του παρατηρητή, με το δικό του κλειδί, και στέλνεται στον ΔΙΚΟ ΜΑΣ peer, που
  # είναι αυτός που τρέχει το chaincode. Ο έλεγχος MSP ζει στην ΠΡΟΣΥΠΟΓΡΑΦΗ
  # (chaincodes/entitlement-chaincode/contracts/farmer_contract.go:27), άρα ένα
  # `query` αρκεί: αν απορριφθεί εκεί, καμία έγκυρη προσυπογραφή δεν υπάρχει και
  # τίποτα δεν φτάνει ποτέ στη διάταξη. Το καθολικό ΔΕΝ αγγίζεται καθόλου.
  SELF_ORG="$(mesh_self)"
  SELF_TLS="${DEPLOY_DIR}/organizations/$(awk -v o="${SELF_ORG}" '$1 == o {print $4}' "${DEPLOY_DIR}/topology.conf")/peers/peer0.${SELF_ORG}/tls/ca.crt"

  # Το όνομα του chaincode ΔΙΑΒΑΖΕΤΑΙ από το κανάλι αντί να γραφτεί σταθερό:
  # «entitlement» και «entitlement-chaincode» είναι δύο διαφορετικά πράγματα και
  # το λάθος εμφανίζεται ως «chaincode not found», που μοιάζει με χαλασμένο δίκτυο.
  CC_NAME="$(docker exec "${SELF_ORG}-peer0-1" peer lifecycle chaincode querycommitted -C "${CHANNEL_NAME}" 2>/dev/null \
             | grep -oE 'Name: [^,]*entitlement[^,]*' | head -1 | cut -d' ' -f2)"

  if [ -z "${SELF_ORG}" ] || [ ! -s "${SELF_TLS}" ] || [ -z "${CC_NAME}" ]; then
    warn "δεν ετοιμάστηκε ο έλεγχος Δ (φορέας='${SELF_ORG}' chaincode='${CC_NAME}')"
  elif ! mesh_exec euobserver "${OBS_IP}" "docker ps --format '{{.Names}}' | grep -qx euobserver-peer0-1"; then
    warn "το μηχάνημα του παρατηρητή (${OBS_IP}) δεν απαντά — ο έλεγχος Δ παραλείπεται"
  else
    step "απόπειρα RegisterFarmer ως EUObserverMSP, από το ${OBS_IP} προς peer0.${SELF_ORG} (πρέπει να ΑΠΟΤΥΧΕΙ)"

    # Μεταφέρεται ΜΟΝΟ το δημόσιο TLS CA πιστοποιητικό μας — ό,τι ήδη βλέπει
    # κάθε μέλος μέσα στο config block. Κανένα ιδιωτικό κλειδί δεν ταξιδεύει.
    REMOTE_CA="/tmp/ee1-${SELF_ORG}-tlsca.crt"
    scp "${SSH_OPTS[@]}" "${SELF_TLS}" "${OBS_IP}:${REMOTE_CA}" >/dev/null 2>&1 \
      && mesh_exec euobserver "${OBS_IP}" "docker cp ${REMOTE_CA} euobserver-peer0-1:${REMOTE_CA}" >/dev/null 2>&1

    OBS_ARGS='{\"docType\":\"farmer\",\"farmerId\":\"EE1-NEGATIVE-PROBE\",\"fabricId\":\"farmer_EE1-NEGATIVE-PROBE\",\"fullName\":\"Observer Write Attempt\",\"category\":\"PROFESSIONAL\",\"birthYear\":1980,\"active\":true}'
    OBS_OUT="$(mesh_exec euobserver "${OBS_IP}" \
      "docker exec -e CORE_PEER_ADDRESS=peer0.${SELF_ORG}:7051 -e CORE_PEER_TLS_ROOTCERT_FILE=${REMOTE_CA} \
       euobserver-peer0-1 peer chaincode query -C ${CHANNEL_NAME} -n ${CC_NAME} \
       -c '{\"function\":\"FarmerContract:RegisterFarmer\",\"Args\":[\"${OBS_ARGS}\"]}' 2>&1 | grep -iE '^Error'")"

    # Καθαρισμός — το πιστοποιητικό δεν μένει σε ξένο μηχάνημα.
    mesh_exec euobserver "${OBS_IP}" "docker exec euobserver-peer0-1 rm -f ${REMOTE_CA}; rm -f ${REMOTE_CA}" >/dev/null 2>&1

    if printf '%s' "${OBS_OUT}" | grep -q 'can register farmers, got EUObserverMSP'; then
      ok "απορρίφθηκε στην προσυπογραφή — ο παρατηρητής δεν γράφει"
      dim "$(printf '%s' "${OBS_OUT}" | grep -oE 'only [A-Za-z]+MSP can register farmers, got [A-Za-z]+MSP' | head -1)"
      OBSERVER_VERDICT="rejected"
    elif [ -z "${OBS_OUT}" ]; then
      fail "Ο ΠΑΡΑΤΗΡΗΤΗΣ ΔΕΝ ΑΠΟΡΡΙΦΘΗΚΕ — σοβαρή παραβίαση αρμοδιοτήτων"; note
      OBSERVER_VERDICT="ACCEPTED-CRITICAL"
    else
      # Απορρίφθηκε, αλλά για ΑΛΛΟ λόγο (π.χ. δικτύωση). Δεν το χρεώνουμε ως
      # επιτυχία του ελέγχου: θα ήταν πράσινο που δεν μέτρησε τίποτα.
      warn "απέτυχε, αλλά ΟΧΙ με τον έλεγχο MSP — δεν μετράει ως τεκμήριο"
      dim  "$(printf '%s' "${OBS_OUT}" | head -1 | cut -c1-160)"
      OBSERVER_VERDICT="inconclusive"
    fi
  fi
fi

# ── Αρχείο αλήθειας ──────────────────────────────────────────────────────────
OUT_DIR="$(results_dir ee1-decentralization)"
bench govern --json > "${OUT_DIR}/${LABEL}-governance.json" 2>/dev/null || true
cat > "${OUT_DIR}/${LABEL}-ee1-summary.json" <<EOF
{
  "check": "EE-1 decentralisation invariants",
  "label": "${LABEL}",
  "environment": $(json_env),
  "results": {
    "governanceAsserted": $( [ "${FAILS}" -eq 0 ] && echo true || echo false ),
    "peersCompared": ${COMPARED},
    "peersUnreachable": "$(printf '%s' "${UNREACHABLE}" | sed 's/^ //')",
    "heights": "$(printf '%s' "${HEIGHTS}" | sed 's/^ //')",
    "distinctBlockHashes": ${DISTINCT_HASHES:-0},
    "currentBlockHash": "$(printf '%s' "${HASHES}" | awk '{print $1}')",
    "observerWriteAttempt": "${OBSERVER_VERDICT}",
    "violations": ${FAILS}
  }
}
EOF
[ -s "${OUT_DIR}/${LABEL}-ee1-summary.json" ] && ok "αρχείο αλήθειας → ${OUT_DIR}/${LABEL}-ee1-summary.json" || { fail "δεν γράφτηκε το ${OUT_DIR}/${LABEL}-ee1-summary.json"; note; }

section "ΑΠΟΤΕΛΕΣΜΑ"
if [ "${FAILS}" -eq 0 ]; then
  ok "ΕΕ-1: κανένα κεντρικό σημείο ελέγχου δεν εντοπίστηκε στο ζωντανό δίκτυο"
  exit 0
fi
fail "ΕΕ-1: ${FAILS} παραβιάσεις — το δίκτυο ΔΕΝ έχει τη διακυβέρνηση που περιγράφει η έκθεση"
exit 1
