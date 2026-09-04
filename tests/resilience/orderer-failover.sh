#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# Μ-4 — ΧΡΟΝΟΣ ΑΝΑΚΑΜΨΗΣ ΑΠΟ ΒΛΑΒΗ ΚΟΜΒΟΥ ΔΙΑΤΑΞΗΣ
#
# Απαντά ΔΥΟ ερευνητικά ερωτήματα ταυτόχρονα:
#
#   ΕΕ-1  «τοπολογία χωρίς κεντρικό σημείο ελέγχου» — αν σκοτώσουμε τον consenter
#         ΤΟΥ ΟΠΕΚΕΠΕ, δηλαδή του φορέα-ενορχηστρωτή, και το δίκτυο συνεχίζει να
#         δεσμεύει μπλοκ, τότε ο ΟΠΕΚΕΠΕ ΔΕΝ είναι κεντρικό σημείο ελέγχου. Αυτό
#         δεν αποδεικνύεται με διάγραμμα· αποδεικνύεται σκοτώνοντάς τον.
#
#   ΕΕ-5  «ποιες μετρικές αρκούν για να διαγνωστεί βλάβη ΠΡΙΝ τη δει ο χρήστης» —
#         το σενάριο μετράει ΤΡΕΙΣ χρονικές στιγμές και τις συγκρίνει:
#
#            t_kill    η στιγμή του θανάτου            (ρολόι μας — ακριβής)
#            t_user    η πρώτη συναλλαγή που πόνεσε    (η οπτική του χρήστη)
#            t_metric  η πρώτη σάρωση Prometheus που το είδε
#
#         Αν t_metric > t_user, η απάντηση στο ΕΕ-5 είναι «ΟΧΙ, δεν αρκούν» — και
#         αυτό είναι έγκυρο, ενδιαφέρον, μετρημένο αποτέλεσμα.
#
# ΤΙ ΚΑΝΕΙ: υπό σταθερό φορτίο εγγραφών, σταματά έναν κόμβο διάταξης, χρονομετρεί
# την ακινησία του καθολικού και την αλλαγή όψης, τον επαναφέρει και επιβεβαιώνει
# ότι ξαναπρόλαβε.
#
# ΧΡΗΣΗ:
#   ./tests/resilience/orderer-failover.sh [--container orderer0-1]
#                                          [--load-rate 5] [--observe 180]
#                                          [--label <ετικέτα>] [--no-load]
#
# ⚠ ΣΠΑΕΙ ΤΟ ΔΙΚΤΥΟ ΕΠΙΤΗΔΕΣ. Ο κόμβος επανέρχεται ΠΑΝΤΑ (trap), αλλά το φορτίο
#   γράφει ΜΟΝΙΜΑ στο καθολικό — σε παραγωγή απαιτείται --allow-prod-writes.
# ═══════════════════════════════════════════════════════════════════════════════
# shellcheck source=lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib/common.sh"

CONTAINER=""
LOAD_RATE=5
OBSERVE=180
LABEL="$(hostname)"
WITH_LOAD=1
ALLOW_PROD_WRITES=""

while [ $# -gt 0 ]; do
  case "$1" in
    --container) CONTAINER="$2"; shift 2 ;;
    --load-rate) LOAD_RATE="$2"; shift 2 ;;
    --observe)   OBSERVE="$2"; shift 2 ;;
    --label)     LABEL="$2"; shift 2 ;;
    --no-load)   WITH_LOAD=0; shift ;;
    --allow-prod-writes) ALLOW_PROD_WRITES="--allow-prod-writes"; shift ;;
    -h|--help)   sed -n '2,32p' "$0"; exit 0 ;;
    *) die "άγνωστη επιλογή $1" ;;
  esac
done

section "Μ-4 · ΑΝΑΚΑΜΨΗ ΑΠΟ ΒΛΑΒΗ ΚΟΜΒΟΥ ΔΙΑΤΑΞΗΣ"

build_bench

# ── 0. Πύλες ─────────────────────────────────────────────────────────────────
N_CONSENTERS="$(consenter_count)"
info "consenters στην τοπολογία: ${N_CONSENTERS}  →  βυζαντινή ανοχή f = $(( (N_CONSENTERS - 1) / 3 ))"
[ "${N_CONSENTERS}" -ge 4 ] || warn "με ${N_CONSENTERS} consenters το f είναι 0 — η βλάβη ΘΑ σταματήσει το δίκτυο"

if [ -z "${CONTAINER}" ]; then
  CONTAINER="$(local_orderers | head -1)"
fi
[ -n "${CONTAINER}" ] || die "δεν βρέθηκε orderer container σε αυτό το μηχάνημα.
  Σε παραγωγή κάθε consenter ζει στο ΔΙΚΟ του μηχάνημα: τρέξε το σενάριο εκεί,
  ή δώσε --container <όνομα>."
docker inspect "${CONTAINER}" >/dev/null 2>&1 || die "δεν υπάρχει container ${CONTAINER}"
info "στόχος: ${CONTAINER}"

H0="$(bench height)" || die "δεν διαβάζεται το ύψος του καθολικού — είναι ζωντανό το δίκτυο;"
info "ύψος πριν: ${H0}"

LEADER_LINE="$(bft_leader_from_logs "${CONTAINER}")"
[ -n "${LEADER_LINE}" ] && dim "όψη/ηγέτης (από logs): ${LEADER_LINE}"

prom_available && ok "Prometheus διαθέσιμο στο ${PROM_URL}" \
              || warn "Prometheus ΜΗ διαθέσιμο (${PROM_URL}) — το σκέλος t_metric του ΕΕ-5 δεν θα μετρηθεί"

WORK="$(mktemp -d)"; trap 'rm -rf "${WORK}"' RETURN 2>/dev/null || true
HEIGHTS_CSV="${WORK}/heights.csv"
LOAD_LOG="${WORK}/load.log"

# ── 1. Παρατηρητής ύψους ─────────────────────────────────────────────────────
step "εκκίνηση παρατηρητή ύψους (1 δείγμα/δευτ.)"
bench watch --interval 1s --csv "${HEIGHTS_CSV}" --quiet >/dev/null 2>&1 &
WATCH_PID=$!
sleep 3

# ── 2. Φορτίο ────────────────────────────────────────────────────────────────
LOAD_PID=""
if [ "${WITH_LOAD}" -eq 1 ]; then
  step "εκκίνηση σταθερού φορτίου ${LOAD_RATE} tx/s"
  # ΓΙΑΤΙ ΧΡΕΙΑΖΕΤΑΙ ΦΟΡΤΙΟ: χωρίς συναλλαγές δεν κόβονται μπλοκ, οπότε «το
  # δίκτυο δεν προχωρά» δεν ξεχωρίζει από «κανείς δεν ζήτησε τίποτα». Η ακινησία
  # μετριέται μόνο όταν υπάρχει κάτι που ΘΑ έπρεπε να προχωρά.
  bench throughput --rates "${LOAD_RATE}" --duration "${OBSERVE}s" \
        --workload write-farmer --label "${LABEL}-m4load" \
        --out "${WORK}/loadout" ${ALLOW_PROD_WRITES} >"${LOAD_LOG}" 2>&1 &
  LOAD_PID=$!
  sleep 5
  if ! kill -0 "${LOAD_PID}" 2>/dev/null; then
    warn "το φορτίο τερμάτισε νωρίς — δες ${LOAD_LOG}"
    sed -n '1,12p' "${LOAD_LOG}" | while read -r l; do dim "${l}"; done
    WITH_LOAD=0
  fi
fi

# ── 3. Ο ΘΑΝΑΤΟΣ ─────────────────────────────────────────────────────────────
T_KILL_MS="$(now_ms)"
T_KILL_UNIX="$(( T_KILL_MS / 1000 ))"
step "ΘΑΝΑΤΟΣ ${CONTAINER}  @ $(now_iso)"
kill_node "${CONTAINER}"

# ── 4. Παρατήρηση ────────────────────────────────────────────────────────────
step "παρατήρηση ${OBSERVE}s — πόσο μένει ακίνητο το καθολικό;"
STALL_MS="$(wait_height_advance "${H0}" "${OBSERVE}")"
if [ "${STALL_MS}" = "-1" ]; then
  fail "το καθολικό ΔΕΝ προχώρησε μέσα σε ${OBSERVE}s"
  STALL_MS=$(( OBSERVE * 1000 ))
  RECOVERED=false
else
  ok "το καθολικό ξαναπροχώρησε μετά από ${STALL_MS} ms"
  RECOVERED=true
fi

# Αφήνουμε το φορτίο να τρέξει λίγο ακόμη υπό βλάβη, ώστε να καταγραφεί η
# συμπεριφορά στη ΝΕΑ όψη και όχι μόνο η στιγμή της μετάβασης.
sleep 10

# ── 5. Αποκατάσταση ──────────────────────────────────────────────────────────
step "επαναφορά ${CONTAINER}"
start_node "${CONTAINER}"
# Καθαρίζουμε τη λίστα ΤΩΡΑ που ο κόμβος ξαναξεκίνησε, ώστε το trap εξόδου του
# common.sh να μην προσπαθήσει δεύτερη φορά.
# shellcheck disable=SC2034  # η KILLED διαβάζεται από το restore_all() στο lib/common.sh
KILLED=()
H_AFTER_RESTART="$(bench height 2>/dev/null || echo 0)"
CATCHUP_MS="$(wait_height_advance "${H_AFTER_RESTART}" 120)"
[ "${CATCHUP_MS}" != "-1" ] && ok "το δίκτυο προχωρά κανονικά μετά την επαναφορά (${CATCHUP_MS} ms)" \
                            || warn "το δίκτυο δεν προχώρησε 120s μετά την επαναφορά"

[ -n "${LOAD_PID}" ] && { wait "${LOAD_PID}" 2>/dev/null || true; }
kill "${WATCH_PID}" 2>/dev/null || true
wait "${WATCH_PID}" 2>/dev/null || true

# ── 6. Ανάλυση: οι τρεις χρονικές στιγμές του ΕΕ-5 ───────────────────────────
section "ΕΕ-5 · ΠΟΙΟΣ ΤΟ ΕΙΔΕ ΠΡΩΤΟΣ"

T_END_UNIX="$(( $(now_ms) / 1000 ))"
T_METRIC=""
if prom_available; then
  ORG_RE="$(printf '%s' "${CONTAINER}" | sed -E 's/-orderer[0-9]*-[0-9]+$//; s/^([a-z]+).*/\1/')"
  T_METRIC="$(prom_first_down "${ORG_RE}" "$(( T_KILL_UNIX - 60 ))" "${T_END_UNIX}")"
fi

# t_user: η πρώτη στιγμή που ένας χρήστης θα έβλεπε ότι «δεν προχωράει».
#
# ΓΙΑΤΙ ΔΕΝ ΑΡΚΕΙ ΕΝΑ ΜΗΔΕΝΙΚΟ delta. Δειγματοληπτούμε κάθε 1s ένα δίκτυο που
# κόβει μπλοκ κάθε 2s (BatchTimeout) — άρα δείγματα με delta 0 πέφτουν ΣΥΝΕΧΩΣ,
# και σε πλήρως υγιές δίκτυο. Μετρημένο στο τρέξιμο της 04-09: πέντε μεμονωμένα
# μηδενικά μετά τον θάνατο, κανένα διαδοχικό, μηδέν πραγματικά σφάλματα, μέσος
# ρυθμός 4,25 μπλοκ/s αδιάκοπα. Το παλιό κριτήριο («πρώτο delta 0») κήρυξε
# «ο χρήστης πόνεσε στα +17s» ένα δίκτυο που δεν κόμπιασε ποτέ, και από εκεί
# έβγαλε ετυμηγορία ΕΕ-5 που δεν στέκει.
#
# Πραγματική ακινησία = STALL_SAMPLES ΔΙΑΔΟΧΙΚΑ μηδενικά (τόσα δευτερόλεπτα
# χωρίς μπλοκ, ενώ το φορτίο ζητά ~5/s) ή ένα δείγμα με πραγματικό σφάλμα, που
# δεν επιδέχεται δεύτερη ανάγνωση.
STALL_SAMPLES="${STALL_SAMPLES:-3}"
T_USER_MS="$(BENCH_KILL_MS="${T_KILL_MS}" BENCH_STALL_N="${STALL_SAMPLES}" python3 - "${HEIGHTS_CSV}" <<'PY'
import csv,os,sys
kill=int(os.environ["BENCH_KILL_MS"])
try:
    rows=list(csv.DictReader(open(sys.argv[1])))
except Exception:
    print(""); raise SystemExit
need=int(os.environ["BENCH_STALL_N"])
run_start=None; run=0
for r in rows:
    try: ts=int(r["unixMs"])
    except (ValueError, KeyError): continue
    if ts<kill: continue
    if (r.get("err") or "").strip():
        print(ts); break
    if r.get("delta")=="0":
        if run==0: run_start=ts
        run+=1
        if run>=need:
            print(run_start); break
    else:
        run=0; run_start=None
else:
    print("")
PY
)"

printf '   %-28s %s\n' "t_kill (ρολόι μας)" "$(date -u -d "@$(( T_KILL_MS / 1000 ))" +%T)"
if [ -n "${T_USER_MS}" ]; then
  printf '   %-28s +%s ms\n' "t_user (πρώτο ακίνητο δείγμα)" "$(( T_USER_MS - T_KILL_MS ))"
else
  printf '   %-28s %s\n' "t_user" "δεν παρατηρήθηκε ακινησία — το δίκτυο δεν κόμπιασε καθόλου"
fi
if [ -n "${T_METRIC}" ]; then
  printf '   %-28s +%s s\n' "t_metric (Prometheus up=0)" "$(( T_METRIC - T_KILL_UNIX ))"
else
  printf '   %-28s %s\n' "t_metric" "δεν μετρήθηκε (χωρίς Prometheus σε αυτό το μηχάνημα)"
fi
printf '   %-28s %s ms\n' "ακινησία καθολικού" "${STALL_MS}"

VERDICT="αναποφάσιστο"
if [ -n "${T_USER_MS}" ] && [ -n "${T_METRIC}" ]; then
  U=$(( T_USER_MS - T_KILL_MS )); M=$(( (T_METRIC - T_KILL_UNIX) * 1000 ))
  if [ "${M}" -le "${U}" ]; then
    VERDICT="ΝΑΙ — η μετρική προηγήθηκε του χρήστη κατά $(( U - M )) ms"
    ok "ΕΕ-5: ${VERDICT}"
  else
    VERDICT="ΟΧΙ — ο χρήστης το είδε $(( M - U )) ms ΠΡΙΝ από το ταμπλό"
    warn "ΕΕ-5: ${VERDICT}"
    dim "Αυτό ΔΕΝ είναι αστοχία του πειράματος: είναι το αποτέλεσμα. Με"
    dim "scrape_interval 15s και LeaderHeartbeatTimeout 1m, το ταμπλό δεν"
    dim "μπορεί να προλάβει τον χρήστη. Γράφεται στην §10.6 όπως είναι."
  fi
elif [ -z "${T_USER_MS}" ]; then
  VERDICT="ο χρήστης δεν είδε τίποτα — η βλάβη απορροφήθηκε πλήρως"
  ok "ΕΕ-1: ${VERDICT} (ο ${CONTAINER} ΔΕΝ είναι κεντρικό σημείο ελέγχου)"
fi

# ── 7. Αρχείο αλήθειας ───────────────────────────────────────────────────────
OUT="$(results_dir m4-failover)"
JSON="${OUT}/${LABEL}-m4-failover-summary.json"
cp -f "${HEIGHTS_CSV}" "${OUT}/${LABEL}-m4-heights.csv" 2>/dev/null || true
cat > "${JSON}" <<EOF
{
  "measurement": "M-4 orderer failover / recovery",
  "label": "${LABEL}",
  "answers": ["EE-5", "EE-1"],
  "environment": $(json_env),
  "meta": {
    "targetContainer": "${CONTAINER}",
    "consenters": ${N_CONSENTERS},
    "byzantineTolerance": $(( (N_CONSENTERS - 1) / 3 )),
    "loadRateTps": ${LOAD_RATE},
    "loadEnabled": $( [ "${WITH_LOAD}" -eq 1 ] && echo true || echo false ),
    "observeSeconds": ${OBSERVE},
    "leaderLogLine": "$(printf '%s' "${LEADER_LINE}" | sed 's/"/\\"/g' | cut -c1-300)"
  },
  "results": {
    "heightBefore": ${H0},
    "tKillUnixMs": ${T_KILL_MS},
    "tUserUnixMs": ${T_USER_MS:-null},
    "tMetricUnixS": ${T_METRIC:-null},
    "ledgerStallMs": ${STALL_MS},
    "recovered": ${RECOVERED},
    "catchupAfterRestartMs": ${CATCHUP_MS},
    "ee5Verdict": "${VERDICT}"
  }
}
EOF
ok "αρχείο αλήθειας → ${JSON}"
dim "ωμά δείγματα ύψους → ${OUT}/${LABEL}-m4-heights.csv"
