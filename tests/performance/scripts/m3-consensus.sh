#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# Μ-3 — SmartBFT ΕΝΑΝΤΙ Raft · Η ΚΑΡΔΙΑ ΤΟΥ ΕΕ-2
#
# «Τι κοστίζει — σε καθυστέρηση, ρυθμαπόδοση και λειτουργική πολυπλοκότητα — η
#  επιλογή βυζαντινής ανοχής έναντι ανοχής απλών αστοχιών, όταν οι κόμβοι
#  ανήκουν σε διαφορετικούς οργανισμούς;»
#
# Δεν είναι μέτρηση επίδοσης· είναι πείραμα. Το ζητούμενο δεν είναι «πόσο
# γρήγορο είναι το σύστημα» αλλά **τι πληρώνουμε για να μην εμπιστευόμαστε ο
# ένας τον άλλον**. Η βιβλιογραφία δεν το απαντά για ΑΥΤΟ το δίκτυο με ΑΥΤΟ το
# φορτίο. Το απαντά μόνο το πείραμα.
#
#                     SmartBFT (σήμερα)      Raft
#   κόμβοι διάταξης   4                      4
#   ανεκτές αστοχίες  f = ⌊(4−1)/3⌋ = 1      f = ⌊(4−1)/2⌋ = 1
#                     ΒΥΖΑΝΤΙΝΗ (ψεύδεται)   ΔΙΑΚΟΠΗΣ (απλώς πέφτει)
#   μηνύματα/γύρο     O(n²)                  O(n) από τον ηγέτη
#
# ── ΤΙ ΚΑΝΕΙ ΚΑΙ ΤΙ ΔΕΝ ΚΑΝΕΙ ────────────────────────────────────────────────
#
# ΔΕΝ πειράζει το ζωντανό δίκτυο. Ποτέ. Το ζωντανό genesis καρφώνει τα TLS των
# orderers και μια επανέκδοση θα κλείδωνε το σύμπλεγμα — αστοχία που εμφανίζεται
# ΩΡΕΣ αργότερα ως «channel does not exist». Το πείραμα θέλει ΔΕΥΤΕΡΟ, καθαρό
# ανέβασμα.
#
# Αυτό το σενάριο είναι ο ΕΝΟΡΧΗΣΤΡΩΤΗΣ του πειράματος: εκτελεί τις δύο μετρήσεις
# στη σειρά με πανομοιότυπες παραμέτρους, βεβαιώνεται ότι το περιβάλλον δεν
# άλλαξε ανάμεσά τους, και συγκρίνει. Το ΑΝΕΒΑΣΜΑ κάθε δικτύου είναι ρητή
# ενέργεια του χειριστή (βλ. οδηγίες παρακάτω) — γιατί ένα σενάριο που κατεβάζει
# και ξανασηκώνει δίκτυα μόνο του είναι ένα σενάριο που κάποια στιγμή θα το κάνει
# σε λάθος μηχάνημα.
#
# ── ΠΩΣ ΤΡΕΧΕΙ ──────────────────────────────────────────────────────────────
#
#   # 1) στο ΤΡΕΧΟΝ δίκτυο (BFT)
#   ./tests/performance/scripts/m3-consensus.sh --phase bft
#
#   # 2) ανέβασε το ΔΕΥΤΕΡΟ δίκτυο με Raft — σε ΚΑΘΑΡΟ tree/μηχάνημα:
#   OPEKEPE_ORDERER_TYPE=etcdraft ./deploy/ctl up
#   #    (ο διακόπτης ζει στο deploy/lib/channel.sh::_ordererConsensusBlock·
#   #     η προεπιλογή παραμένει BFT, οπότε τίποτα άλλο δεν αλλάζει)
#
#   # 3) η ίδια μέτρηση, άλλη ετικέτα
#   ./tests/performance/scripts/m3-consensus.sh --phase raft
#
#   # 4) η σύγκριση
#   ./tests/performance/scripts/m3-consensus.sh --phase compare
#
# ΚΡΙΣΙΜΟ: ίδιο μηχάνημα, ίδιες συνθήκες, ίδιες παράμετροι. Αν αλλάξει μηχάνημα,
# η σύγκριση καταρρέει (docs/19 §4).
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PERF_DIR="$(cd "${HERE}/.." && pwd)"
ROOT_DIR="$(cd "${PERF_DIR}/../.." && pwd)"
OUT_DIR="${ROOT_DIR}/docs/benchmarks/m3-consensus"
export PATH="${PATH}:/usr/local/go/bin"

PHASE=""
N=60
WARMUP=5
DENSE=20
RATES="1,2,5,10,20,50"
DURATION="60s"
ALLOW=""

while [ $# -gt 0 ]; do
  case "$1" in
    --phase)    PHASE="$2"; shift 2 ;;
    --n)        N="$2"; shift 2 ;;
    --warmup)   WARMUP="$2"; shift 2 ;;
    --dense)    DENSE="$2"; shift 2 ;;
    --rates)    RATES="$2"; shift 2 ;;
    --duration) DURATION="$2"; shift 2 ;;
    --allow-prod-writes) ALLOW="--allow-prod-writes"; shift ;;
    -h|--help)  sed -n '2,55p' "$0"; exit 0 ;;
    *) echo "άγνωστη επιλογή $1" >&2; exit 2 ;;
  esac
done
[ -n "${PHASE}" ] || { sed -n '2,55p' "$0"; exit 2; }

BENCH="$(mktemp -d)/bench"
( cd "${PERF_DIR}" && GOWORK=off go build -o "${BENCH}" ./cmd/bench ) || exit 1

run_phase() {
  local label="$1"
  # Το ΠΡΑΓΜΑΤΙΚΟ ordererType διαβάζεται από το configtx του τρέχοντος δικτύου και
  # μπαίνει στο αρχείο αλήθειας. Αν ο χειριστής νομίζει ότι τρέχει Raft ενώ τρέχει
  # BFT, η σύγκριση θα ήταν BFT-εναντίον-BFT — και θα φαινόταν λογική.
  local actual
  actual="$(grep -m1 'OrdererType:' "${ROOT_DIR}/deploy/configtx.yaml" 2>/dev/null | awk '{print $2}')"
  echo "── ΦΑΣΗ ${label}  ·  το δίκτυο δηλώνει OrdererType: ${actual:-άγνωστο}"
  case "${label}:${actual}" in
    bft:BFT|raft:etcdraft) ;;
    *) echo "⚠  ΑΣΥΜΦΩΝΙΑ: ζητήθηκε φάση '${label}' αλλά το δίκτυο τρέχει '${actual}'."
       echo "   Η σύγκριση θα ήταν άκυρη. Διόρθωσε το δίκτυο ή τη φάση."; exit 1 ;;
  esac

  "${BENCH}" latency --label "m3-${label}" --out "${OUT_DIR}" \
      --n "${N}" --warmup "${WARMUP}" --dense "${DENSE}" ${ALLOW} || exit 1
  "${BENCH}" throughput --label "m3-${label}" --out "${OUT_DIR}" \
      --rates "${RATES}" --duration "${DURATION}" ${ALLOW} || exit 1
  echo "✓ φάση ${label} ολοκληρώθηκε"
}

case "${PHASE}" in
  bft)  run_phase bft ;;
  raft) run_phase raft ;;
  compare)
    BFT_LAT="${OUT_DIR}/data/m3-bft-m1-latency-summary.json"
    RAFT_LAT="${OUT_DIR}/data/m3-raft-m1-latency-summary.json"
    BFT_TP="${OUT_DIR}/data/m3-bft-m2-throughput-summary.json"
    RAFT_TP="${OUT_DIR}/data/m3-raft-m2-throughput-summary.json"
    for f in "${BFT_LAT}" "${RAFT_LAT}"; do
      [ -f "${f}" ] || { echo "λείπει ${f} — τρέξε πρώτα τη φάση που το παράγει" >&2; exit 1; }
    done
    python3 "${HERE}/compare-consensus.py" \
        --bft-latency "${BFT_LAT}" --raft-latency "${RAFT_LAT}" \
        --bft-throughput "${BFT_TP}" --raft-throughput "${RAFT_TP}" \
        --out "${OUT_DIR}/data/m3-comparison.json"
    ;;
  *) echo "άγνωστη φάση ${PHASE} (bft|raft|compare)" >&2; exit 2 ;;
esac
