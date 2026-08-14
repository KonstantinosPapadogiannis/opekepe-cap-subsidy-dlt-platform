# shellcheck shell=bash
# ═══════════════════════════════════════════════════════════════════════════════
# tests/resilience/lib/common.sh — κοινά εργαλεία των πειραμάτων ανθεκτικότητας.
#
# Τα πειράματα εδώ ΣΠΑΝΕ ΕΠΙΤΗΔΕΣ το δίκτυο. Κάθε σενάριο οφείλει τρία πράγματα:
#   1. να αφήσει το δίκτυο ΟΠΩΣ ΤΟ ΒΡΗΚΕ (trap αποκατάστασης, πάντα),
#   2. να χρονομετρήσει με ρολόι και όχι με εντύπωση,
#   3. να γράψει αρχείο αλήθειας, ακόμη κι όταν το αποτέλεσμα είναι ΑΡΝΗΤΙΚΟ.
#
# Ένα αρνητικό εύρημα, μετρημένο, αξίζει περισσότερο από έναν ισχυρισμό
# (docs/19 §2, Μ-4).
# ═══════════════════════════════════════════════════════════════════════════════

set -uo pipefail

RES_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TESTS_DIR="$(cd "${RES_DIR}/.." && pwd)"
ROOT_DIR="$(cd "${TESTS_DIR}/.." && pwd)"
DEPLOY_DIR="${ROOT_DIR}/deploy"
BENCH_DIR="${TESTS_DIR}/performance"

export PATH="${PATH}:/usr/local/go/bin:${HOME}/go/bin"

PROM_URL="${PROM_URL:-http://localhost:9090}"
CHANNEL_NAME="${CHANNEL_NAME:-subsidychannel}"

# ── έξοδος ────────────────────────────────────────────────────────────────────
c_reset=$'\033[0m'; c_dim=$'\033[2m'; c_red=$'\033[31m'; c_grn=$'\033[32m'; c_ylw=$'\033[33m'; c_bld=$'\033[1m'
section() { printf '\n%s── %s ──%s\n' "${c_bld}" "$*" "${c_reset}"; }
info()    { printf '   %s\n' "$*"; }
step()    { printf '%s▸%s %s\n' "${c_bld}" "${c_reset}" "$*"; }
ok()      { printf '   %s✓%s %s\n' "${c_grn}" "${c_reset}" "$*"; }
warn()    { printf '   %s⚠%s %s\n' "${c_ylw}" "${c_reset}" "$*"; }
fail()    { printf '   %s✗%s %s\n' "${c_red}" "${c_reset}" "$*"; }
dim()     { printf '   %s%s%s\n' "${c_dim}" "$*" "${c_reset}"; }
die()     { fail "$*"; exit 1; }

# row <pass|fail> <printf-format> <args…> — γραμμή πίνακα με χρώμα.
# Υπάρχει ώστε τα σενάρια να μη χρησιμοποιούν ΠΟΤΕ απευθείας τις μεταβλητές
# χρώματος: όταν το κάνουν, ένα `source` με δυναμικό μονοπάτι κρύβει την
# προέλευσή τους από το shellcheck (SC2154) και ο έλεγχος γίνεται θόρυβος.
row_ok()  { printf "   %s✓%s ${1}\n" "${c_grn}" "${c_reset}" "${@:2}"; }
row_bad() { printf "   %s✗%s ${1}\n" "${c_red}" "${c_reset}" "${@:2}"; }

now_ms()  { date -u +%s%3N; }
now_iso() { date -u +%FT%T.%3NZ; }

# ── bench: το ίδιο όργανο με τις μετρήσεις επίδοσης ───────────────────────────
BENCH_BIN=""
build_bench() {
  [ -n "${BENCH_BIN}" ] && return 0
  command -v go >/dev/null 2>&1 || die "χρειάζεται Go για το εργαλείο μέτρησης"
  BENCH_BIN="$(mktemp -d)/bench"
  ( cd "${BENCH_DIR}" && GOWORK=off go build -o "${BENCH_BIN}" ./cmd/bench ) \
    || die "αποτυχία build του tests/performance/cmd/bench"
  export BENCH_BIN
}

bench() { "${BENCH_BIN}" "$@"; }

# ── κόμβοι διάταξης ───────────────────────────────────────────────────────────

# local_orderers — τα orderer containers ΑΥΤΟΥ του μηχανήματος.
#
# Σε prod κάθε φορέας τρέχει στο δικό του μηχάνημα, άρα εδώ βλέπουμε ΕΝΑΝ. Αυτό
# δεν είναι περιορισμός του σεναρίου· είναι το μοντέλο ανάπτυξης, και το σενάριο
# το λέει καθαρά αντί να προσποιείται ότι μπορεί να σκοτώσει ξένο κόμβο.
local_orderers() {
  docker ps --format '{{.Names}}' 2>/dev/null | grep -E 'orderer[0-9]*' || true
}

# consenter_count — πόσοι consenters ΔΗΛΩΝΟΝΤΑΙ στην τοπολογία.
consenter_count() {
  awk '$1 !~ /^#/ && NF >= 7 && $5 == "yes"' "${DEPLOY_DIR}/topology.conf" | wc -l
}

# bft_leader_from_logs <container> — ποια όψη (view) και ποιος ηγέτης, από τα logs.
#
# Το SmartBFT δεν εκθέτει «ποιος είναι ο ηγέτης» ως μετρική· το γράφει όμως στα
# logs κάθε φορά που ξεκινά όψη. Δεν είναι κομψό — είναι όμως το ΜΟΝΟ σημείο
# όπου η πληροφορία υπάρχει, και το ότι υπάρχει μόνο εκεί είναι από μόνο του
# εύρημα για το ΕΕ-5 (§8.5: ποιες μετρικές ΔΕΝ αρκούν).
bft_leader_from_logs() {
  local container="$1" line
  line="$(docker logs --tail 4000 "${container}" 2>&1 \
          | grep -iE 'starting view|view: *[0-9]+.*leader|became the leader|leader is' \
          | tail -1)"
  [ -n "${line}" ] && printf '%s\n' "${line}"
}

# ── Prometheus — η οπτική γωνία της παρατηρησιμότητας (ΕΕ-5) ──────────────────

prom_available() {
  curl -fsS --max-time 3 "${PROM_URL}/-/ready" >/dev/null 2>&1
}

# prom_query_range <query> <start_unix> <end_unix> <step_s>
# Επιστρέφει ωμό JSON. Ο καλών το αναλύει με jq/python.
prom_query_range() {
  local q="$1" start="$2" end="$3" step="${4:-5}"
  curl -fsS --max-time 15 --get "${PROM_URL}/api/v1/query_range" \
    --data-urlencode "query=${q}" \
    --data-urlencode "start=${start}" \
    --data-urlencode "end=${end}" \
    --data-urlencode "step=${step}s" 2>/dev/null
}

# prom_first_down <instance_regex> <start_unix> <end_unix>
# Η ΠΡΩΤΗ χρονική στιγμή όπου το `up` έπεσε στο 0 για τον κόμβο — δηλαδή η
# στιγμή που η ΠΑΡΑΤΗΡΗΣΙΜΟΤΗΤΑ κατάλαβε τη βλάβη. Το ΕΕ-5 συγκρίνει ΑΥΤΗΝ με
# τη στιγμή που την κατάλαβε ο χρήστης.
prom_first_down() {
  local re="$1" start="$2" end="$3" json
  json="$(prom_query_range "up{job=\"fabric-orderers\"}" "${start}" "${end}" 5)" || return 1
  [ -n "${json}" ] || return 1
  BENCH_RE="${re}" python3 - "${json}" <<'PY' 2>/dev/null
import json,sys,os,re
data=json.loads(sys.argv[1])
rx=re.compile(os.environ["BENCH_RE"])
best=None
for s in data.get("data",{}).get("result",[]):
    inst=s.get("metric",{}).get("instance","")
    if not rx.search(inst): continue
    for ts,val in s.get("values",[]):
        if val=="0":
            best=ts if best is None else min(best,ts)
            break
print("" if best is None else f"{best:.0f}")
PY
}

# ── αποτελέσματα ──────────────────────────────────────────────────────────────

# results_dir <name> → docs/benchmarks/<name>/data, δημιουργημένος.
#
# ΤΑ ΔΥΟ `local` ΕΙΝΑΙ ΧΩΡΙΣΤΑ ΕΠΙΤΗΔΕΣ. Το `local a="$1" b="${a}/x"` ΔΕΝ κάνει
# αυτό που δείχνει: το bash εκτελεί τις επεκτάσεις ΟΛΩΝ των ορισμάτων του `local`
# πριν αναθέσει οτιδήποτε, οπότε το ${a} είναι ακόμη κενό. Με `set -u` σκάει,
# χωρίς αυτό γράφει σιωπηλά στη ρίζα του δίσκου. Το βρήκαμε τρέχοντάς το.
results_dir() {
  local name="$1"
  local d
  d="${ROOT_DIR}/docs/benchmarks/${name}/data"
  mkdir -p "${d}" || die "δεν δημιουργήθηκε ο φάκελος αποτελεσμάτων ${d}"
  printf '%s\n' "${d}"
}

# json_env — καταγραφή περιβάλλοντος, ίδια πληροφορία με το bench (Παράρτημα Ε).
json_env() {
  local mode="dev" self=""
  local f
  # farmers.env εξαιρείται: citizen org, συστεγασμένη με τον ενορχηστρωτή
  # (deploy/lib/utils.sh:293). Αλλιώς κάθε μηχάνημα «γίνεται» ο φορέας farmers.
  for f in "${DEPLOY_DIR}"/env/prod/*.env; do
    [ -e "${f}" ] || continue
    case "$(basename "${f}")" in farmers.env) continue ;; esac
    self="$(basename "${f}" .env)"; mode="prod"; break
  done
  cat <<EOF
{
    "runAt": "$(now_iso)",
    "hostname": "$(hostname)",
    "kernel": "$(uname -r)",
    "mode": "${mode}",
    "selfOrg": "${self}",
    "consenters": $(consenter_count),
    "ordererType": "$(grep -m1 'OrdererType:' "${DEPLOY_DIR}/configtx.yaml" 2>/dev/null | awk '{print $2}' || echo unknown)",
    "batchTimeout": "$(grep -m1 'BatchTimeout:' "${DEPLOY_DIR}/configtx.yaml" 2>/dev/null | awk '{print $2}' || echo unknown)",
    "gitCommit": "$(git -C "${ROOT_DIR}" rev-parse --short HEAD 2>/dev/null || echo unknown)",
    "prometheus": $(prom_available && echo true || echo false)
}
EOF
}

# ── αποκατάσταση ──────────────────────────────────────────────────────────────

# Λίστα containers που σταματήσαμε — το trap τα ξαναφέρνει, ΠΑΝΤΑ.
KILLED=()
restore_all() {
  local c
  for c in "${KILLED[@]:-}"; do
    [ -n "${c}" ] || continue
    if ! docker ps --format '{{.Names}}' | grep -qx "${c}"; then
      docker start "${c}" >/dev/null 2>&1 && warn "αποκατάσταση: ${c} ξαναξεκίνησε"
    fi
  done
  KILLED=()
}
trap restore_all EXIT INT TERM

kill_node() {
  local c="$1"
  KILLED+=("${c}")
  docker stop -t 0 "${c}" >/dev/null 2>&1 || docker kill "${c}" >/dev/null 2>&1
}

start_node() {
  local c="$1"
  docker start "${c}" >/dev/null 2>&1
}

# wait_height_advance <from_height> <timeout_s> — περιμένει το καθολικό να προχωρήσει.
# Επιστρέφει τα ms που χρειάστηκαν, ή -1 σε λήξη χρόνου.
wait_height_advance() {
  local from="$1" timeout="$2" start now h
  start="$(now_ms)"
  while :; do
    h="$(bench height 2>/dev/null || echo "${from}")"
    if [ -n "${h}" ] && [ "${h}" -gt "${from}" ] 2>/dev/null; then
      now="$(now_ms)"; printf '%s\n' "$(( now - start ))"; return 0
    fi
    now="$(now_ms)"
    if (( (now - start) / 1000 >= timeout )); then printf '%s\n' "-1"; return 1; fi
    sleep 1
  done
}
