#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΤΟ ΟΡΙΟ f=1 — Η ΕΜΠΕΙΡΙΚΗ ΑΠΟΔΕΙΞΗ ΤΗΣ ΒΥΖΑΝΤΙΝΗΣ ΑΝΟΧΗΣ
#
# Απαντά στο ΕΕ-1 από την ΑΝΤΙΘΕΤΗ πλευρά απ' ό,τι το Μ-4. Το Μ-4 δείχνει ότι το
# δίκτυο ΕΠΙΖΕΙ όταν πέσει ένας κόμβος. Εδώ δείχνουμε ότι ΣΤΑΜΑΤΑΕΙ όταν πέσουν
# δύο — και αυτό είναι εξίσου σημαντικό:
#
#   Ένα σύστημα που συνεχίζει να δεσμεύει μπλοκ με 2 από 4 consenters νεκρούς ΔΕΝ
#   έχει βυζαντινή ανοχή· έχει σφάλμα. Η θεωρία λέει f = ⌊(n−1)/3⌋ = 1 για n=4.
#   Το «αντέχω έναν» χωρίς το «σταματάω στους δύο» δεν είναι απόδειξη τίποτα.
#
# Είναι επίσης η εμπειρική τεκμηρίωση της §5.4: τέσσερις consenters είναι το
# ΕΛΑΧΙΣΤΟ για f=1 και δεν αφήνουν κανένα περιθώριο. Το πείραμα δείχνει πόσο
# λεπτό είναι αυτό το περιθώριο.
#
# ΧΡΗΣΗ:
#   ./tests/resilience/f1-boundary.sh [--containers "c1 c2"] [--stall-window 90]
#
# ⚠ ΣΤΑΜΑΤΑΕΙ ΤΟ ΔΙΚΤΥΟ ΕΠΙΤΗΔΕΣ, για όσο διαρκεί το παράθυρο. Οι κόμβοι
#   επανέρχονται ΠΑΝΤΑ (trap). ΜΗΝ το τρέξεις σε ώρα που κάποιος χρησιμοποιεί
#   τις πύλες.
#
# ΣΕ ΠΑΡΑΓΩΓΗ: οι τέσσερις consenters ζουν σε ΤΕΣΣΕΡΑ μηχανήματα. Ένα σενάριο δεν
# μπορεί να σκοτώσει ξένο κόμβο, και δεν προσποιείται ότι μπορεί: αν βρει έναν
# τοπικό, εκτελεί το ΜΙΣΟ πείραμα (n−1) και τυπώνει ΤΙ πρέπει να τρέξει αλλού.
# ═══════════════════════════════════════════════════════════════════════════════
# shellcheck source=lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib/common.sh"

CONTAINERS=""
STALL_WINDOW=90
LABEL="$(hostname)"

while [ $# -gt 0 ]; do
  case "$1" in
    --containers)   CONTAINERS="$2"; shift 2 ;;
    --stall-window) STALL_WINDOW="$2"; shift 2 ;;
    --label)        LABEL="$2"; shift 2 ;;
    -h|--help)      sed -n '2,28p' "$0"; exit 0 ;;
    *) die "άγνωστη επιλογή $1" ;;
  esac
done

section "ΟΡΙΟ ΒΥΖΑΝΤΙΝΗΣ ΑΝΟΧΗΣ  ·  f = ⌊(n−1)/3⌋"

build_bench

N="$(consenter_count)"
F=$(( (N - 1) / 3 ))
info "n = ${N} consenters  →  θεωρητικό f = ${F}"
info "πρόβλεψη: με ${F} νεκρό(ύς) το δίκτυο ΠΡΟΧΩΡΑ · με $(( F + 1 )) ΣΤΑΜΑΤΑΕΙ"

if [ -z "${CONTAINERS}" ]; then
  CONTAINERS="$(local_orderers | tr '\n' ' ')"
fi
read -r -a NODES <<<"${CONTAINERS}"
AVAILABLE="${#NODES[@]}"
[ "${AVAILABLE}" -ge 1 ] || die "δεν βρέθηκε κανένας orderer σε αυτό το μηχάνημα"

info "τοπικά διαθέσιμοι consenters: ${AVAILABLE} (${NODES[*]})"
PARTIAL=false
if [ "${AVAILABLE}" -lt $(( F + 1 )) ]; then
  PARTIAL=true
  warn "Χρειάζονται $(( F + 1 )) ταυτόχρονοι θάνατοι για να δοκιμαστεί το ΟΡΙΟ."
  warn "Αυτό το μηχάνημα ελέγχει ${AVAILABLE}. Θα εκτελεστεί ΜΟΝΟ το σκέλος «αντέχω f»."
  dim  "Για το πλήρες πείραμα, τρέξε ταυτόχρονα σε $(( F + 1 )) μηχανήματα:"
  dim  "  docker stop \$(docker ps --format '{{.Names}}' | grep orderer)"
fi

H0="$(bench height)" || die "δεν διαβάζεται το ύψος του καθολικού"
info "ύψος πριν: ${H0}"

RESULT_TOLERATE="unknown"
RESULT_BOUNDARY="not-tested"
STALL_F_MS=-1
STALL_F1_MS=-1

# ── ΦΑΣΗ Α · f νεκροί → ΠΡΕΠΕΙ να προχωρά ────────────────────────────────────
section "ΦΑΣΗ Α · ${F} νεκρός consenter → το δίκτυο ΠΡΕΠΕΙ να προχωρά"
for (( i=0; i<F && i<AVAILABLE; i++ )); do
  step "stop ${NODES[$i]}"
  kill_node "${NODES[$i]}"
done
sleep 2
STALL_F_MS="$(wait_height_advance "${H0}" "${STALL_WINDOW}")"
if [ "${STALL_F_MS}" != "-1" ]; then
  ok "προχώρησε μετά από ${STALL_F_MS} ms — η ανοχή f=${F} ΕΠΙΒΕΒΑΙΩΝΕΤΑΙ"
  RESULT_TOLERATE="pass"
else
  fail "ΔΕΝ προχώρησε σε ${STALL_WINDOW}s με ${F} νεκρό — αντιφάσκει με τη θεωρία"
  RESULT_TOLERATE="fail"
fi

# ── ΦΑΣΗ Β · f+1 νεκροί → ΠΡΕΠΕΙ να σταματήσει ───────────────────────────────
if [ "${PARTIAL}" = false ]; then
  section "ΦΑΣΗ Β · $(( F + 1 )) νεκροί consenters → το δίκτυο ΠΡΕΠΕΙ να σταματήσει"
  H1="$(bench height)"
  step "stop ${NODES[$F]}"
  kill_node "${NODES[$F]}"
  sleep 2
  STALL_F1_MS="$(wait_height_advance "${H1}" "${STALL_WINDOW}")"
  if [ "${STALL_F1_MS}" = "-1" ]; then
    ok "ΔΕΝ προχώρησε σε ${STALL_WINDOW}s — το όριο f=${F} ΕΠΙΒΕΒΑΙΩΝΕΤΑΙ"
    dim "Η απώλεια ζωτικότητας (liveness) εδώ ΕΙΝΑΙ η ορθή συμπεριφορά: το BFT"
    dim "θυσιάζει τη ζωτικότητα για να μη θυσιάσει ποτέ την ασφάλεια (safety)."
    RESULT_BOUNDARY="pass"
  else
    fail "ΠΡΟΧΩΡΗΣΕ σε ${STALL_F1_MS} ms με $(( F + 1 )) νεκρούς — ΣΟΒΑΡΟ ΕΥΡΗΜΑ"
    dim "Ή η τοπολογία δεν είναι αυτή που νομίζουμε, ή οι κόμβοι δεν είναι"
    dim "πραγματικά ανεξάρτητοι. Και τα δύο ακυρώνουν τον ισχυρισμό του ΕΕ-1."
    RESULT_BOUNDARY="FAIL-CRITICAL"
  fi
fi

# ── Αποκατάσταση + επαλήθευση ────────────────────────────────────────────────
section "ΑΠΟΚΑΤΑΣΤΑΣΗ"
restore_all
sleep 5
H2="$(bench height 2>/dev/null || echo 0)"
RECOVER_MS="$(wait_height_advance "${H2}" 180)"
if [ "${RECOVER_MS}" != "-1" ]; then
  ok "το δίκτυο ξαναδεσμεύει μπλοκ (${RECOVER_MS} ms μετά την επαναφορά)"
  RECOVERED=true
else
  fail "το δίκτυο ΔΕΝ ανέκαμψε σε 180s — απαιτείται χειροκίνητος έλεγχος (./deploy/ctl channel)"
  RECOVERED=false
fi

# ── Αρχείο αλήθειας ──────────────────────────────────────────────────────────
OUT="$(results_dir m4-failover)"
JSON="${OUT}/${LABEL}-f1-boundary-summary.json"
cat > "${JSON}" <<EOF
{
  "measurement": "f=1 byzantine tolerance boundary",
  "label": "${LABEL}",
  "answers": ["EE-1"],
  "environment": $(json_env),
  "meta": {
    "consenters": ${N},
    "theoreticalF": ${F},
    "locallyControllable": ${AVAILABLE},
    "partialExperiment": ${PARTIAL},
    "stallWindowSeconds": ${STALL_WINDOW},
    "nodes": "$(printf '%s' "${NODES[*]}")"
  },
  "results": {
    "heightBefore": ${H0},
    "phaseA_tolerateF": "${RESULT_TOLERATE}",
    "phaseA_advanceMs": ${STALL_F_MS},
    "phaseB_stopAtFplus1": "${RESULT_BOUNDARY}",
    "phaseB_advanceMs": ${STALL_F1_MS},
    "recovered": ${RECOVERED}
  }
}
EOF
ok "αρχείο αλήθειας → ${JSON}"

[ "${RESULT_TOLERATE}" = "pass" ] || exit 1
[ "${RESULT_BOUNDARY}" = "FAIL-CRITICAL" ] && exit 1
exit 0
