#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΕΕ-1 · ΣΚΕΛΟΣ Ε — «Ο ΕΝΟΡΧΗΣΤΡΩΤΗΣ ΔΕΝ ΕΙΝΑΙ ΑΠΑΡΑΙΤΗΤΟΣ»
#
# ΤΙ ΡΩΤΑΕΙ, ΚΑΙ ΓΙΑΤΙ ΔΕΝ ΤΟ ΕΧΕΙ ΗΔΗ ΑΠΑΝΤΗΣΕΙ ΤΟ f=1
# ──────────────────────────────────────────────────────
# Το `m4-failover` έδειξε ότι το δίκτυο αντέχει **έναν οποιονδήποτε** νεκρό κόμβο
# διάταξης και σταματά στους δύο. Αυτό είναι ιδιότητα του SmartBFT, όχι απάντηση
# στο ερώτημα της αποκέντρωσης.
#
# Το ερώτημα εδώ είναι στενότερο και πολιτικό: **ο ΟΠΕΚΕΠΕ είναι απαραίτητος;**
# Στη σημερινή, κεντρική αρχιτεκτονική του κράτους είναι — αν πέσει ο ΟΠΕΚΕΠΕ,
# σταματά η διαδικασία. Ο ισχυρισμός αυτής της εργασίας είναι ότι στο δίκτυο δεν
# υπάρχει τέτοιος κόμβος: κανείς δεν είναι αναντικατάστατος, ούτε αυτός που
# «τρέχει» το σύστημα.
#
# Δεν σκοτώνουμε λοιπόν έναν τυχαίο consenter. Σκοτώνουμε **τον ρόλο του
# ενορχηστρωτή**: τον κόμβο διάταξης ΚΑΙ τον connector του ΟΠΕΚΕΠΕ — δηλαδή και τη
# φωνή του στη συναίνεση και τη διεργασία που «τρέχει» τη διαδικασία.
#
# ΤΙ ΘΕΩΡΕΙΤΑΙ ΑΠΟΔΕΙΞΗ
#   · το ύψος μπλοκ προχωρά ενώ ο ΟΠΕΚΕΠΕ είναι νεκρός
#   · η πρόοδος πιστοποιείται από ΑΛΛΟΝ φορέα (ministry), όχι από τον ΟΠΕΚΕΠΕ
#   · επιστρέφοντας, ο ΟΠΕΚΕΠΕ συγκλίνει μόνος του στο ίδιο ύψος
#
# ΤΟ ΟΡΙΟ ΤΟΥ ΠΕΙΡΑΜΑΤΟΣ — ΔΗΛΩΝΕΤΑΙ, ΔΕΝ ΚΡΥΒΕΤΑΙ
# ─────────────────────────────────────────────────
# Η εγγραφή υποβάλλεται με ταυτότητα ΟΠΕΚΕΠΕ, γιατί το `RegisterFarmer` απαιτεί
# `OpekepeMSP` — δοκιμάστηκε με `--org ministry` και επιστρέφει `ENDORSE_FAILED`.
# Ο peer του ΟΠΕΚΕΠΕ μένει ζωντανός· πέφτουν ο **consenter** και ο **connector**.
#
# Άρα αυτό που αποδεικνύεται είναι ακριβώς: **το στρώμα συναίνεσης και το ledger
# ΔΕΝ εξαρτώνται από τον ενορχηστρωτή**. Δεν αποδεικνύεται ότι η επιχειρησιακή
# εξουσιοδότηση είναι αποκεντρωμένη — δεν είναι, και σκόπιμα: ο ΟΠΕΚΕΠΕ είναι η
# αρχή πληρωμών, και οι πολιτικές έγκρισης το αποτυπώνουν. Αυτό είναι σχεδιαστική
# επιλογή, όχι συγκέντρωση του μητρώου.
#
# ΤΙ ΘΑ ΗΤΑΝ ΑΡΝΗΤΙΚΟ ΕΥΡΗΜΑ — και θα καταγραφόταν ως τέτοιο
#   Αν το ύψος πάγωνε, ο ισχυρισμός της §12.2 θα ήταν λάθος και θα έπρεπε να
#   αναδιατυπωθεί. Το σενάριο ΔΕΝ είναι στημένο για να πετύχει.
#
# ΑΣΦΑΛΕΙΑ: ό,τι κι αν συμβεί, το `trap` παρακάτω ξαναφέρνει τον ΟΠΕΚΕΠΕ.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PERF_DIR="$(cd "${HERE}/.." && pwd)"
ROOT_DIR="$(cd "${PERF_DIR}/../.." && pwd)"
OUT_DIR="${ROOT_DIR}/docs/benchmarks/ee1-decentralization/data"
BENCH_OUT="${ROOT_DIR}/docs/benchmarks/ee1-decentralization"   # το bench προσθέτει μόνο του «data/»
export PATH="${PATH}:/usr/local/go/bin"

LABEL="${1:-$(hostname)}"
WITNESS="ministry"          # ΑΝΕΞΑΡΤΗΤΟΣ μάρτυρας — πιστοποιεί την πρόοδο χωρίς τον ΟΠΕΚΕΠΕ
WRITER="opekepe"            # βλ. «ΤΟ ΟΡΙΟ ΤΟΥ ΠΕΙΡΑΜΑΤΟΣ» παραπάνω
STALL_WINDOW=60             # δευτερόλεπτα αναμονής για να προχωρήσει το ύψος
ORCH_CONTAINERS=(opekepe-orderer0-1 opekepe-backend-1)

mkdir -p "${OUT_DIR}"
BENCH="$(mktemp -d)/bench"
( cd "${PERF_DIR}" && GOWORK=off go build -o "${BENCH}" ./cmd/bench ) || exit 1

height() { "${BENCH}" height --org "$1" 2>/dev/null | tail -1 | tr -dc '0-9'; }

restore() {
  echo "── ΕΠΑΝΑΦΟΡΑ ενορχηστρωτή"
  for c in "${ORCH_CONTAINERS[@]}"; do docker start "$c" >/dev/null 2>&1; done
}
trap restore EXIT

echo "═══ ΕΕ-1 σκέλος Ε · ο ενορχηστρωτής δεν είναι απαραίτητος ═══"
echo "    μάρτυρας: ${WITNESS} · ετικέτα: ${LABEL}"

# ── ΦΑΣΗ 0 · γραμμή βάσης ──────────────────────────────────────────────────────
H0="$(height "${WITNESS}")"
echo "▸ ΦΑΣΗ 0  ύψος με ζωντανό ενορχηστρωτή: ${H0}"
T0=$(date +%s%3N)
"${BENCH}" latency --org "${WRITER}" --n 3 --warmup 1 --label "ee1e-baseline" --out "$(mktemp -d)" >/dev/null 2>&1
BASE_MS=$(( $(date +%s%3N) - T0 ))
H0b="$(height "${WITNESS}")"
echo "         ύψος μετά από 3 εγγραφές: ${H0b}  (${BASE_MS} ms)"

# ── ΦΑΣΗ Α · θάνατος του ενορχηστρωτή ──────────────────────────────────────────
echo "▸ ΦΑΣΗ Α  σταματώ: ${ORCH_CONTAINERS[*]}"
for c in "${ORCH_CONTAINERS[@]}"; do docker stop "$c" >/dev/null 2>&1; done
sleep 3
ORCH_DOWN=$(docker ps --format '{{.Names}}' | grep -cE "^(opekepe-orderer0-1|opekepe-backend-1)$")
echo "         containers ΟΠΕΚΕΠΕ ζωντανά: ${ORCH_DOWN} (αναμένεται 0)"

# ── ΦΑΣΗ Β · γράφει ΑΛΛΟΣ φορέας ───────────────────────────────────────────────
HA="$(height "${WITNESS}")"
echo "▸ ΦΑΣΗ Β  εγγραφή με νεκρό consenter+connector ΟΠΕΚΕΠΕ· μάρτυρας: ${WITNESS}"
T1=$(date +%s%3N)
"${BENCH}" latency --org "${WRITER}" --n 3 --warmup 1 --label "ee1e-without-orchestrator" \
    --out "${BENCH_OUT}" >/dev/null 2>&1
WROTE=$?
ADVANCE_MS=-1
HB="${HA}"
for _ in $(seq 1 "${STALL_WINDOW}"); do
  HB="$(height "${WITNESS}")"
  if [ "${HB:-0}" -gt "${HA:-0}" ]; then ADVANCE_MS=$(( $(date +%s%3N) - T1 )); break; fi
  sleep 1
done
if [ "${ADVANCE_MS}" -ge 0 ]; then
  echo "         ✓ το ύψος προχώρησε ${HA} → ${HB} σε ${ADVANCE_MS} ms ΧΩΡΙΣ τον ΟΠΕΚΕΠΕ"
  PHASE_B="pass"
else
  echo "         ✗ το ύψος ΕΜΕΙΝΕ στο ${HA} επί ${STALL_WINDOW}s — ο ενορχηστρωτής ΕΙΝΑΙ απαραίτητος"
  PHASE_B="fail"
fi

# ── ΦΑΣΗ Γ · επιστροφή και σύγκλιση ────────────────────────────────────────────
echo "▸ ΦΑΣΗ Γ  επαναφορά και σύγκλιση"
restore
CONVERGED="no"
for _ in $(seq 1 60); do
  sleep 2
  HO="$(height opekepe)"; HW="$(height "${WITNESS}")"
  if [ -n "${HO}" ] && [ "${HO}" = "${HW}" ]; then CONVERGED="yes"; break; fi
done
echo "         ΟΠΕΚΕΠΕ=${HO:-?}  ${WITNESS}=${HW:-?}  σύγκλιση: ${CONVERGED}"

# ── Αρχείο αλήθειας ────────────────────────────────────────────────────────────
cat > "${OUT_DIR}/${LABEL}-ee1e-orchestrator-summary.json" <<JSON
{
  "measurement": "orchestrator dispensability (EE-1 branch E)",
  "label": "${LABEL}",
  "answers": ["EE-1"],
  "environment": {
    "runAt": "$(date -u +%Y-%m-%dT%H:%M:%S.000Z)",
    "hostname": "$(hostname)",
    "kernel": "$(uname -r)",
    "mode": "dev",
    "consenters": 4,
    "ordererType": "$(grep -m1 'OrdererType:' "${ROOT_DIR}/deploy/configtx.yaml" | awk '{print $2}')",
    "gitCommit": "$(git -C "${ROOT_DIR}" rev-parse --short HEAD)"
  },
  "meta": {
    "orchestratorRole": "opekepe",
    "killedContainers": "$(IFS=,; echo "${ORCH_CONTAINERS[*]}")",
    "witnessOrg": "${WITNESS}",
    "writerOrg": "${WRITER}",
    "limitation": "RegisterFarmer requires OpekepeMSP (ministry returns ENDORSE_FAILED); the OPEKEPE peer stays up. Proven: consensus+ledger do not depend on the orchestrator. Not proven: decentralised business authorisation — deliberately centralised by policy.",
    "stallWindowSeconds": ${STALL_WINDOW},
    "baselineAdvanceMs": ${BASE_MS}
  },
  "results": {
    "heightBaseline": ${H0:-0},
    "heightBeforeKill": ${HA:-0},
    "heightAfterWriteWithoutOrchestrator": ${HB:-0},
    "orchestratorContainersAliveDuringPhaseB": ${ORCH_DOWN:-0},
    "phaseB_writesWithoutOrchestrator": "${PHASE_B}",
    "phaseB_advanceMs": ${ADVANCE_MS},
    "phaseC_converged": "${CONVERGED}",
    "heightOpekepeAfterReturn": ${HO:-0},
    "heightWitnessAfterReturn": ${HW:-0}
  }
}
JSON

echo ""
echo "✓ γράφτηκε: ${OUT_DIR}/${LABEL}-ee1e-orchestrator-summary.json"
[ "${PHASE_B}" = "pass" ] && [ "${CONVERGED}" = "yes" ] && exit 0 || exit 1
