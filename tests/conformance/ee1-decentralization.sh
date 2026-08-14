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
# ΓΙΑΤΙ ΔΕΝ ΡΩΤΑΜΕ ΟΛΟΥΣ: το `peer channel getinfo` υπογράφεται με το Admin MSP
# του φορέα που ρωτάς. Σε παραγωγή κάθε μηχάνημα κρατά ΜΟΝΟ το δικό του — και
# αυτό ΕΙΝΑΙ το μοντέλο εμπιστοσύνης, όχι έλλειψη του εργαλείου. Ρωτάμε όσους
# μπορούμε να ρωτήσουμε ΩΣ ΕΑΥΤΟΥΣ και το δηλώνουμε.
HEIGHTS=""
COMPARED=0
for org in $(awk '$1 !~ /^#/ && NF >= 7 && $7 != "citizen" {print $1}' "${DEPLOY_DIR}/topology.conf"); do
  msp_dir="$(awk -v o="${org}" '$1 == o {print $4}' "${DEPLOY_DIR}/topology.conf")"
  [ -d "${DEPLOY_DIR}/organizations/${msp_dir}/users/backend@${org}/msp/signcerts" ] || continue
  h="$(bench height --org "${org}" 2>/dev/null)" || continue
  [ -n "${h}" ] || continue
  info "peer0.${org}  ύψος ${h}"
  HEIGHTS="${HEIGHTS} ${h}"
  COMPARED=$((COMPARED+1))
done

if [ "${COMPARED}" -eq 0 ]; then
  fail "δεν ρωτήθηκε κανένας peer"; note
elif [ "${COMPARED}" -eq 1 ]; then
  warn "μόνο 1 peer ρωτήθηκε — αυτό το μηχάνημα κρατά μία ταυτότητα (μοντέλο παραγωγής)."
  dim  "Η ισοτιμία ύψους ελέγχεται πλήρως στο dev, όπου υπάρχουν και τα έξι MSP."
else
  MIN="$(printf '%s\n' ${HEIGHTS} | sort -n | head -1)"
  MAX="$(printf '%s\n' ${HEIGHTS} | sort -n | tail -1)"
  SPREAD=$(( MAX - MIN ))
  # Ανοχή 2 μπλοκ: οι peers δεσμεύουν ασύγχρονα και η μέτρηση δεν είναι στιγμιαία.
  if [ "${SPREAD}" -le 2 ]; then
    ok "${COMPARED} peers, διαφορά ύψους ${SPREAD} μπλοκ — ίδιο καθολικό παντού"
  else
    fail "${COMPARED} peers με διαφορά ${SPREAD} μπλοκ — κάποιος έχει μείνει πίσω"; note
  fi
fi

# ── Δ · Ο ρόλος είναι δεσμευτικός ────────────────────────────────────────────
section "Δ · Ο ΡΟΛΟΣ ΔΕΣΜΕΥΕΙ — ΑΠΟΠΕΙΡΑ ΠΟΥ ΠΡΕΠΕΙ ΝΑ ΑΠΟΡΡΙΦΘΕΙ"
#
# Ο EU Observer είναι committer-only: βλέπει τα πάντα, δεν γράφει τίποτα. Αν
# μπορούσε να καταχωρίσει αγρότη, ο ρόλος «παρατηρητής» θα ήταν διακοσμητικός.
# Η απόπειρα γίνεται με ΠΡΑΓΜΑΤΙΚΗ υπογραφή του EUObserverMSP — δεν προσποιούμαστε.
OBS_MSP_DIR="$(awk '$1 == "euobserver" {print $4}' "${DEPLOY_DIR}/topology.conf")"
if [ -d "${DEPLOY_DIR}/organizations/${OBS_MSP_DIR}/users/backend@euobserver/msp/signcerts" ]; then
  step "απόπειρα RegisterFarmer ως EUObserverMSP (πρέπει να ΑΠΟΤΥΧΕΙ)"
  if OUT="$(bench latency --org euobserver --workloads write-farmer --n 1 --warmup 0 --dense 0 \
              --label "${LABEL}-ee1-negative" --out "$(mktemp -d)" --allow-prod-writes 2>&1)"; then
    if printf '%s' "${OUT}" | grep -q 'ok=0'; then
      ok "απορρίφθηκε — ο παρατηρητής δεν γράφει"
      printf '%s' "${OUT}" | grep -oE 'only OpekepeMSP[^"]*' | head -1 | while read -r l; do dim "${l}"; done
    else
      fail "Ο ΠΑΡΑΤΗΡΗΤΗΣ ΕΓΡΑΨΕ ΣΤΟ ΚΑΘΟΛΙΚΟ — σοβαρή παραβίαση αρμοδιοτήτων"; note
    fi
  else
    ok "απορρίφθηκε στην προσυπογραφή — ο παρατηρητής δεν γράφει"
  fi
else
  warn "το EUObserverMSP δεν υπάρχει σε αυτό το μηχάνημα — ο έλεγχος Δ τρέχει στο dev ή στη VM του παρατηρητή"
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
    "heights": "$(printf '%s' "${HEIGHTS}" | sed 's/^ //')",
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
