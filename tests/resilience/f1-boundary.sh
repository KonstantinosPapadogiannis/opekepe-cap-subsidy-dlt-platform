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
LOAD_RATE=2
WITH_LOAD=1
ALLOW_PROD_WRITES=""

while [ $# -gt 0 ]; do
  case "$1" in
    --containers)   CONTAINERS="$2"; shift 2 ;;
    --stall-window) STALL_WINDOW="$2"; shift 2 ;;
    --label)        LABEL="$2"; shift 2 ;;
    --load-rate)    LOAD_RATE="$2"; shift 2 ;;
    --no-load)      WITH_LOAD=0; shift ;;
    --allow-prod-writes) ALLOW_PROD_WRITES="--allow-prod-writes"; shift ;;
    -h|--help)      sed -n '2,28p' "$0"; exit 0 ;;
    *) die "άγνωστη επιλογή $1" ;;
  esac
done

section "ΟΡΙΟ ΒΥΖΑΝΤΙΝΗΣ ΑΝΟΧΗΣ  ·  f = ⌊(n−1)/3⌋"

build_bench

# ── ΦΟΡΤΙΟ — ΧΩΡΙΣ ΑΥΤΟ ΤΟ ΠΕΙΡΑΜΑ ΔΕΝ ΣΗΜΑΙΝΕΙ ΤΙΠΟΤΑ ──────────────────────
#
# Το σενάριο κρίνει και τις δύο φάσεις από το αν ΠΡΟΧΩΡΑΕΙ το ύψος. Χωρίς
# συναλλαγές δεν κόβονται μπλοκ, οπότε το ύψος δεν προχωράει ΠΟΤΕ — και τότε:
#
#   ΦΑΣΗ Α («με f νεκρό πρέπει να προχωρά») αποτυγχάνει ψευδώς·
#   ΦΑΣΗ Β («με f+1 πρέπει να σταματήσει») περνά ψευδώς — «απέδειξε» ότι το
#           δίκτυο σταμάτησε, ενώ απλώς κανείς δεν του ζήτησε τίποτα.
#
# Το δεύτερο είναι το επικίνδυνο: παράγει ΠΡΑΣΙΝΟ αποτέλεσμα και αρχείο αλήθειας
# για ένα όριο ανοχής που δεν δοκιμάστηκε καθόλου. Το orderer-failover.sh το είχε
# ήδη γραμμένο αυτό στα σχόλιά του· εδώ έλειπε ο κώδικας.
LOAD_PID=""
start_load() {
  [ "${WITH_LOAD}" -eq 1 ] || return 0
  local total=$(( STALL_WINDOW * 2 + 240 ))
  step "εκκίνηση σταθερού φορτίου ${LOAD_RATE} tx/s (${total}s)"
  bench throughput --rates "${LOAD_RATE}" --duration "${total}s" \
        --workload write-farmer --label "${LABEL}-f1load" \
        --out "$(mktemp -d)" ${ALLOW_PROD_WRITES} >/dev/null 2>&1 &
  LOAD_PID=$!
  sleep 5
  if ! kill -0 "${LOAD_PID}" 2>/dev/null; then
    warn "το φορτίο τερμάτισε νωρίς — οι δύο φάσεις ΔΕΝ είναι αξιόπιστες"
    WITH_LOAD=0; LOAD_PID=""
  fi
}
stop_load() {
  [ -n "${LOAD_PID}" ] || return 0
  kill "${LOAD_PID}" 2>/dev/null || true
  wait "${LOAD_PID}" 2>/dev/null || true
  LOAD_PID=""
}

N="$(consenter_count)"
F=$(( (N - 1) / 3 ))
info "n = ${N} consenters  →  θεωρητικό f = ${F}"
info "πρόβλεψη: με ${F} νεκρό(ύς) το δίκτυο ΠΡΟΧΩΡΑ · με $(( F + 1 )) ΣΤΑΜΑΤΑΕΙ"

# ── Ποιους consenters ΜΠΟΡΟΥΜΕ όντως να σκοτώσουμε ───────────────────────────
#
# Η προηγούμενη εκδοχή κοιτούσε ΜΟΝΟ τοπικά containers, έβρισκε έναν (γιατί σε
# παραγωγή κάθε φορέας έχει έναν) και εκτελούσε το ΜΙΣΟ πείραμα, τυπώνοντας μια
# εντολή για να την τρέξει άνθρωπος αλλού «ταυτόχρονα». Δύο θάνατοι που πρέπει
# να συμβούν ταυτόχρονα σε δύο μηχανήματα δεν συντονίζονται με αντιγραφή-επικόλληση.
#
# Πλέον οι υποψήφιοι μαζεύονται από ΟΛΟ το πλέγμα και ελέγχεται ποιοι είναι
# πράγματι προσιτοί· ο θάνατος γίνεται από εδώ, μέσα σε δευτερόλεπτα ο ένας από
# τον άλλον, και η αποκατάσταση περνά από το ΙΔΙΟ trap που καλύπτει τους τοπικούς.
NODES=()          # «org|ip|container»
if [ -n "${CONTAINERS}" ]; then
  # Ρητή λίστα: τοπικά ονόματα, όπως πριν.
  read -r -a EXPLICIT <<<"${CONTAINERS}"
  SELF="$(mesh_self)"
  SELF_IP="$(awk -v o="${SELF}" '$1 == o {print $2}' "${DEPLOY_DIR}/topology.conf")"
  for c in "${EXPLICIT[@]}"; do NODES+=("${SELF}|${SELF_IP}|${c}"); done
else
  while read -r org ip cont; do
    [ -n "${org}" ] || continue
    if mesh_node_up "${org}" "${ip}" "${cont}"; then
      NODES+=("${org}|${ip}|${cont}")
      dim "consenter προσιτός: ${cont} @ ${org} (${ip})"
    else
      dim "consenter ΑΠΡΟΣΙΤΟΣ: ${cont} @ ${org} (${ip}) — δεν μπορεί να συμμετέχει"
    fi
  done < <(mesh_orderers)
fi

AVAILABLE="${#NODES[@]}"
[ "${AVAILABLE}" -ge 1 ] || die "δεν βρέθηκε κανένας προσιτός orderer"

info "ελεγχόμενοι consenters: ${AVAILABLE} από ${N}"
PARTIAL=false
if [ "${AVAILABLE}" -lt $(( F + 1 )) ]; then
  PARTIAL=true
  warn "Χρειάζονται $(( F + 1 )) ταυτόχρονοι θάνατοι για να δοκιμαστεί το ΟΡΙΟ."
  warn "Ελέγχονται ${AVAILABLE}. Θα εκτελεστεί ΜΟΝΟ το σκέλος «αντέχω f»."
fi

start_load

H0="$(bench height)" || die "δεν διαβάζεται το ύψος του καθολικού"
info "ύψος πριν: ${H0}"

# Έλεγχος ΕΓΚΥΡΟΤΗΤΑΣ πριν σκοτώσουμε οτιδήποτε: αν το ύψος δεν προχωράει ΤΩΡΑ,
# με όλους τους consenters ζωντανούς, τότε καμία από τις δύο φάσεις δεν μπορεί
# να κρίνει τίποτα και το πείραμα οφείλει να σταματήσει αντί να «περάσει».
if [ "${WITH_LOAD}" -eq 1 ]; then
  BASELINE_MS="$(wait_height_advance "${H0}" 60)"
  if [ "${BASELINE_MS}" = "-1" ]; then
    stop_load
    die "το καθολικό ΔΕΝ προχωρά ούτε με πλήρες σύμπλεγμα — το πείραμα θα έβγαζε ψευδές ΠΡΑΣΙΝΟ"
  fi
  ok "μάρτυρας: με 0 νεκρούς το καθολικό προχωρά σε ${BASELINE_MS} ms"
  H0="$(bench height)"
fi

RESULT_TOLERATE="unknown"
RESULT_BOUNDARY="not-tested"
STALL_F_MS=-1
STALL_F1_MS=-1

# ── ΦΑΣΗ Α · f νεκροί → ΠΡΕΠΕΙ να προχωρά ────────────────────────────────────
# ── ΤΟ ΣΤΡΑΓΓΙΣΜΑ ΤΗΣ ΟΥΡΑΣ — ΓΙΑΤΙ ΔΕΝ ΜΕΤΡΑΜΕ ΑΜΕΣΩΣ ΜΕΤΑ ΤΟΝ ΘΑΝΑΤΟ ──────
#
# Το ύψος που διαβάζουμε είναι του ΤΟΠΙΚΟΥ PEER, όχι της διάταξης. Τη στιγμή που
# σκοτώνουμε consenters υπάρχουν ήδη μπλοκ ΔΙΑΤΑΓΜΕΝΑ που ταξιδεύουν ακόμη προς
# τον peer. Αυτά θα δεσμευτούν ΚΑΝΟΝΙΚΑ, γιατί η συναίνεση γι' αυτά είχε ήδη
# ολοκληρωθεί ΠΡΙΝ τον θάνατο.
#
# Αν μετρήσουμε αμέσως, βλέπουμε το ύψος να προχωράει και συμπεραίνουμε ότι «το
# δίκτυο συνεχίζει» — ενώ απλώς αδειάζει η ουρά. Η πρώτη εκτέλεση αυτού του
# σεναρίου το έκανε ακριβώς αυτό: ανέφερε ότι το καθολικό προχώρησε 102 ms αφού
# σκοτώθηκαν 2 από 4 consenters, δηλαδή «ΣΟΒΑΡΟ ΕΥΡΗΜΑ» κατά της βυζαντινής
# ανοχής — για ένα σύμπλεγμα όπου η απαρτία (2f+1 = 3) ήταν προφανώς χαμένη.
#
# Αφήνουμε λοιπόν την ουρά να στραγγίσει, ΜΕΤΑ παίρνουμε νέα βάση, και ρωτάμε αν
# το καθολικό προχωράει ΑΠΟ ΕΚΕΙ ΚΑΙ ΠΕΡΑ. Αυτό μετράει συναίνεση, όχι ταχυδρομείο.
SETTLE=15

section "ΦΑΣΗ Α · ${F} νεκρός consenter → το δίκτυο ΠΡΕΠΕΙ να προχωρά"
for (( i=0; i<F && i<AVAILABLE; i++ )); do
  IFS='|' read -r k_org k_ip k_cont <<<"${NODES[$i]}"
  step "stop ${k_cont} @ ${k_org}"
  mesh_kill_node "${k_org}" "${k_ip}" "${k_cont}"
done
dim "στράγγισμα ουράς ${SETTLE}s πριν τη μέτρηση"
sleep "${SETTLE}"
H0="$(bench height 2>/dev/null || echo "${H0}")"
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
  IFS='|' read -r k_org k_ip k_cont <<<"${NODES[$F]}"
  step "stop ${k_cont} @ ${k_org}"
  mesh_kill_node "${k_org}" "${k_ip}" "${k_cont}"
  dim "στράγγισμα ουράς ${SETTLE}s πριν τη μέτρηση"
  sleep "${SETTLE}"
  H1="$(bench height)"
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
stop_load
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
    "loadEnabled": $( [ "${WITH_LOAD}" -eq 1 ] && echo true || echo false ),
    "loadRateTps": ${LOAD_RATE},
    "baselineAdvanceMs": ${BASELINE_MS:--1},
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
