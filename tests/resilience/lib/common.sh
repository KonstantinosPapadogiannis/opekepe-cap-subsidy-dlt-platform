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

# ── ΤΟ ΠΛΕΓΜΑ — να ρωτάμε και τους ΑΛΛΟΥΣ, χωρίς να προσποιούμαστε ότι είμαστε ─
#
# Σε παραγωγή κάθε φορέας ζει στο δικό του μηχάνημα και κρατά ΜΟΝΟ το δικό του
# MSP. Αυτό εμπόδιζε τα σκέλη Γ (ισοτιμία αντιγράφων) και Δ (ο ρόλος δεσμεύει)
# να τρέξουν οπουδήποτε εκτός dev — και τα δύο δηλώνονταν «ελέγχονται στο dev».
#
# Δεν χρειάζεται όμως να ΕΧΟΥΜΕ το ξένο MSP: αρκεί να ζητήσουμε από τον ΙΔΙΟ τον
# φορέα να ρωτήσει τον εαυτό του και να μας πει την απάντηση. Το `peer channel
# getinfo` τρέχει ΜΕΣΑ στο container του, υπογεγραμμένο με ΤΟ ΔΙΚΟ ΤΟΥ MSP. Εμείς
# μεταφέρουμε μόνο το αποτέλεσμα. Η απομόνωση των κλειδιών μένει ακέραιη — και
# αυτό είναι ακριβώς το μοντέλο εμπιστοσύνης που μετράμε, όχι παράκαμψή του.
#
# Όποιο μηχάνημα δεν απαντά δηλώνεται «απρόσιτο» και ΔΕΝ μετράει ως επιτυχία.
SSH_OPTS=(-o BatchMode=yes -o StrictHostKeyChecking=no -o ConnectTimeout=5)

# mesh_orgs — «org ip» για κάθε φορέα που τρέχει peer (δηλαδή όχι citizen).
mesh_orgs() {
  awk '$1 !~ /^#/ && NF >= 7 && $7 != "citizen" {print $1, $2}' "${DEPLOY_DIR}/topology.conf"
}

# mesh_self — ποιος φορέας είναι ΑΥΤΟ το μηχάνημα (ίδιος κανόνας με το json_env:
# το farmers.env εξαιρείται γιατί είναι συστεγασμένο με τον ενορχηστρωτή).
mesh_self() {
  local f
  for f in "${DEPLOY_DIR}"/env/prod/*.env; do
    [ -e "${f}" ] || continue
    case "$(basename "${f}")" in farmers.env) continue ;; esac
    basename "${f}" .env; return 0
  done
  printf '\n'
}

# mesh_ssh_user <org> — ο λογαριασμός SSH του μηχανήματος ΤΟΥ φορέα.
#
# Δεν είναι όλοι «nasty». Το deploy/infra/wg/nodes.conf κρατά τη στήλη ssh_user
# ακριβώς γι' αυτό: τα μηχανήματα του ενός σπιτιού ανήκουν σε άλλο πρόσωπο και
# έχουν άλλον λογαριασμό. Χωρίς αυτό το `ssh <ip>` δοκιμάζει τον ΤΟΠΙΚΟ χρήστη
# παντού, οπότε τα μηχανήματα του άλλου σπιτιού βγαίνουν «απρόσιτα» ενώ το
# δίκτυο είναι μια χαρά — και το σκέλος Γ του ΕΕ-1 σύγκρινε 3 αντίγραφα αντί
# για 6, υποτιμώντας ακριβώς το αποτέλεσμα που θέλει να δείξει.
mesh_ssh_user() {
  local org="$1" f="${DEPLOY_DIR}/infra/wg/nodes.conf"
  [ -f "${f}" ] || return 1
  awk -v o="${org}" '$1 == "NODE" && $2 == o {print $7; exit}' "${f}"
}

# mesh_exec <org> <ip> <cmd…> — τρέχει εντολή στο μηχάνημα του φορέα.
# Τοπικά αν είμαστε εμείς, αλλιώς με ssh. Σιωπηλή αποτυχία = απρόσιτο.
#
# ΤΟ `-n` ΔΕΝ ΕΙΝΑΙ ΔΙΑΚΟΣΜΗΤΙΚΟ. Χωρίς αυτό το ssh κληρονομεί το stdin του
# καλούντος και το ΡΟΥΦΑΕΙ ολόκληρο. Όταν το mesh_exec καλείται μέσα σε
# `while read … done < <(mesh_orgs)`, το πρώτο επιτυχημένο ssh καταπίνει τις
# υπόλοιπες γραμμές και ο βρόχος τερματίζει νωρίς — ΣΙΩΠΗΛΑ. Το είδαμε να
# συμβαίνει: ο έλεγχος Γ ανέφερε 2 peers αντί για 4, χωρίς κανένα σφάλμα, και
# η απώλεια έμοιαζε με «τα μηχανήματα δεν απαντούν». Ένα δείγμα που λείπει
# χωρίς να το πει κανείς είναι χειρότερο από έναν έλεγχο που σκάει.
mesh_exec() {
  local org="$1" ip="$2"; shift 2
  if [ "${org}" = "$(mesh_self)" ]; then
    bash -c "$*" 2>/dev/null </dev/null
  else
    local user; user="$(mesh_ssh_user "${org}")"
    timeout 25 ssh -n "${SSH_OPTS[@]}" "${user:+${user}@}${ip}" "$*" 2>/dev/null
  fi
}

# mesh_peer_info <org> <ip> → «ύψος hash» από τον peer ΤΟΥ φορέα.
#
# Το ύψος από μόνο του είναι ασθενές τεκμήριο ισοτιμίας: δύο peers μπορεί να
# δείχνουν 113 έχοντας διαφορετικό περιεχόμενο. Το currentBlockHash όχι — είναι
# η αλυσίδα κατακερματισμών ΟΛΟΚΛΗΡΟΥ του καθολικού. Γι' αυτό επιστρέφονται μαζί
# και το σκέλος Γ συγκρίνει ΚΑΙ ΤΑ ΔΥΟ.
mesh_peer_info() {
  local org="$1" ip="$2" out
  out="$(mesh_exec "${org}" "${ip}" \
        "docker exec ${org}-peer0-1 peer channel getinfo -c ${CHANNEL_NAME} 2>/dev/null | grep -o 'Blockchain info: .*'")" || return 1
  [ -n "${out}" ] || return 1
  local h hash
  h="$(printf '%s' "${out}"    | grep -o '"height":[0-9]*'            | cut -d: -f2)"
  hash="$(printf '%s' "${out}" | grep -o '"currentBlockHash":"[^"]*"' | cut -d'"' -f4)"
  [ -n "${h}" ] || return 1
  printf '%s %s\n' "${h}" "${hash}"
}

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
  # Το `sed` στο τέλος ΔΕΝ είναι καλλωπισμός. Ο orderer γράφει τα logs του με
  # χρώματα ANSI, δηλαδή με byte 0x1b μέσα στη γραμμή. Αυτή η γραμμή καταλήγει
  # αυτούσια στο πεδίο leaderLogLine του JSON αποτελεσμάτων — και ο ESC είναι
  # control character, που το JSON ΑΠΑΓΟΡΕΥΕΙ χωρίς escape. Αποτέλεσμα: το
  # «αρχείο αλήθειας» του Μ-4 έβγαινε συντακτικά άκυρο και δεν διαβαζόταν από
  # κανένα εργαλείο (επιβεβαιωμένο στο stone-m4-failover-summary.json της 14-08,
  # που σκάει σε «Invalid control character at line 24»). Καθαρίζουμε στην πηγή,
  # ώστε να είναι καθαρή και η γραμμή που τυπώνεται στο τερματικό.
  line="$(docker logs --tail 4000 "${container}" 2>&1 \
          | grep -iE 'starting view|view: *[0-9]+.*leader|became the leader|leader is' \
          | tail -1 \
          | sed -E 's/\x1b\[[0-9;]*[a-zA-Z]//g; s/[[:cntrl:]]//g')"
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
# Το ίδιο για ΑΠΟΜΑΚΡΥΣΜΕΝΟΥΣ κόμβους: «org|ip|container» ανά γραμμή.
#
# ΓΙΑΤΙ ΞΕΧΩΡΙΣΤΗ ΛΙΣΤΑ: ένας ξένος κόμβος που έμεινε σταματημένος επειδή έσκασε
# το σενάριο ΔΕΝ φαίνεται στο `docker ps` αυτού του μηχανήματος. Κανείς δεν θα
# το προσέξει μέχρι να χρειαστεί το f=1 — δηλαδή την ώρα της πραγματικής βλάβης.
MESH_KILLED=()

restore_all() {
  local c entry org ip cont
  for c in "${KILLED[@]:-}"; do
    [ -n "${c}" ] || continue
    if ! docker ps --format '{{.Names}}' | grep -qx "${c}"; then
      docker start "${c}" >/dev/null 2>&1 && warn "αποκατάσταση: ${c} ξαναξεκίνησε"
    fi
  done
  KILLED=()

  for entry in "${MESH_KILLED[@]:-}"; do
    [ -n "${entry}" ] || continue
    IFS='|' read -r org ip cont <<<"${entry}"
    if mesh_exec "${org}" "${ip}" "docker start ${cont}" >/dev/null 2>&1; then
      warn "αποκατάσταση: ${cont} @ ${org} (${ip}) ξαναξεκίνησε"
    else
      fail "ΑΠΟΤΥΧΙΑ ΑΠΟΚΑΤΑΣΤΑΣΗΣ: ${cont} @ ${org} (${ip}) — ΧΕΙΡΟΚΙΝΗΤΗ ΕΠΕΜΒΑΣΗ:"
      fail "  ssh ${ip} docker start ${cont}"
    fi
  done
  MESH_KILLED=()
}
trap restore_all EXIT INT TERM

# mesh_orderers — «org ip container» για ΚΑΘΕ consenter του συμπλέγματος.
mesh_orderers() {
  local org ip
  while read -r org ip; do
    [ -n "${org}" ] || continue
    printf '%s %s %s-orderer0-1\n' "${org}" "${ip}" "${org}"
  done < <(awk '$1 !~ /^#/ && NF >= 7 && $5 == "yes" {print $1, $2}' "${DEPLOY_DIR}/topology.conf")
}

# mesh_kill_node <org> <ip> <container> — σταματά consenter οπουδήποτε στο πλέγμα.
mesh_kill_node() {
  local org="$1" ip="$2" cont="$3"
  MESH_KILLED+=("${org}|${ip}|${cont}")
  mesh_exec "${org}" "${ip}" "docker stop -t 0 ${cont}" >/dev/null 2>&1
}

# mesh_node_up <org> <ip> <container> — τρέχει όντως;
mesh_node_up() {
  local org="$1" ip="$2" cont="$3"
  mesh_exec "${org}" "${ip}" "docker ps --format '{{.Names}}' | grep -qx ${cont} && echo up" | grep -q up
}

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
