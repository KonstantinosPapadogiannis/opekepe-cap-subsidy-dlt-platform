#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# smoke_test.sh — «είναι ζωντανό το stack;» ελαφρύ health check, ΟΧΙ business logic.
#
# Δεν σηκώνει τίποτα (αυτό το κάνει το harness/stack.sh up πριν κληθεί αυτό εδώ,
# π.χ. μέσω `make test-smoke`) — απλά χτυπάει HTTP endpoints και αναφέρει
# PASS/FAIL ανά service. Οι θύρες είναι ΤΟ ΙΔΙΟ dev port map με το
# tests/harness/stack.sh (RUNBOOK.md §Φάση 2-3), σκόπιμα επαναδηλωμένο εδώ ώστε
# το script να μένει ανεξάρτητα εκτελέσιμο.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

KEYCLOAK_URL="${KEYCLOAK_URL:-http://localhost:8080}"
COUCH_USER="${COUCHDB_USER:-admin}"
COUCH_PASS="${COUCHDB_PASSWORD:-adminpw}"

# name|url|extra-curl-args (space-separated, may be empty)|expected-http-code (κενό = οποιοδήποτε 2xx/3xx μέσω -f)
ENDPOINTS=(
  "backend:opekepe|http://localhost:8090/health||"
  "backend:aade|http://localhost:8091/health||"
  "backend:regional|http://localhost:8092/health||"
  "backend:ministry|http://localhost:8093/health||"
  "backend:bank|http://localhost:8094/health||"
  "backend:euobserver|http://localhost:8095/health||"
  "frontend:opekepe-portal|http://localhost:8175/||"
  "frontend:aade-portal|http://localhost:8176/||"
  "frontend:regional-portal|http://localhost:8177/||"
  "frontend:ministry-portal|http://localhost:8178/||"
  "frontend:bank-portal|http://localhost:8179/||"
  "frontend:euobserver-portal|http://localhost:8180/||"
  "frontend:farmer-portal|http://localhost:8181/||"
  # ΟΧΙ static SPA — nginx reverse-proxy μπροστά από τον connector της ΑΑΔΕ, ο
  # οποίος σερβίρει τη Taxisnet σελίδα σύνδεσης κάτω από /oauth/* και τίποτα στο
  # «/» (βλ. frontends/taxisnet-mock-portal/nginx.conf).
  #
  # Ήταν 401· είναι 404, και η αλλαγή είναι ΔΙΟΡΘΩΣΗ. Παλιά το auth middleware
  # απαντούσε 401 σε ΚΑΘΕ άγνωστη διαδρομή, δηλαδή «δώσε διαπιστευτήρια και θα
  # περάσεις» — ψέμα, γιατί τέτοια διαδρομή δεν υπάρχει με κανένα token. Ο
  # πίνακας πολιτικής (backends/internal/httpapi/routepolicy.go) απαντά πλέον 404
  # για ό,τι δεν είναι ταξινομημένο. Το «ζωντανό» σήμα εδώ είναι ότι ο proxy
  # ΕΦΤΑΣΕ στον connector και πήρε τη δική του απάντηση.
  "taxisnet-mock-portal|http://localhost:8182/||404"
  "couchdb:opekepe|http://localhost:5984/|-u ${COUCH_USER}:${COUCH_PASS}|"
  "couchdb:aade|http://localhost:5985/|-u ${COUCH_USER}:${COUCH_PASS}|"
  "couchdb:regional|http://localhost:5986/|-u ${COUCH_USER}:${COUCH_PASS}|"
  "couchdb:ministry|http://localhost:5987/|-u ${COUCH_USER}:${COUCH_PASS}|"
  "couchdb:bank|http://localhost:5988/|-u ${COUCH_USER}:${COUCH_PASS}|"
  "couchdb:euobserver|http://localhost:5989/|-u ${COUCH_USER}:${COUCH_PASS}|"
  "keycloak|${KEYCLOAK_URL}/realms/master||"
)

fail=0
for entry in "${ENDPOINTS[@]}"; do
  IFS='|' read -r label url extra expected <<<"${entry}"
  if [ -n "${expected}" ]; then
    # shellcheck disable=SC2086 # extra είναι σκόπιμα unquoted (curl flags, όχι single arg)
    code="$(curl -s -o /dev/null -w '%{http_code}' --connect-timeout 3 --max-time 8 ${extra} "${url}" 2>/dev/null)"
    ok=$([ "${code}" = "${expected}" ] && echo 1 || echo 0)
  else
    # shellcheck disable=SC2086
    curl -sf --connect-timeout 3 --max-time 8 ${extra} "${url}" >/dev/null 2>&1
    ok=$([ $? -eq 0 ] && echo 1 || echo 0)
  fi
  if [ "${ok}" = "1" ]; then
    printf '  [PASS] %-32s %s\n' "${label}" "${url}"
  else
    printf '  [FAIL] %-32s %s\n' "${label}" "${url}"
    fail=$((fail + 1))
  fi
done

# ── ΟΙ ΕΝΤΟΛΕΣ ΤΟΥ ΧΕΙΡΙΣΤΗ ──────────────────────────────────────────────────
#
# Ένα endpoint που απαντά δεν λέει τίποτα για τα εργαλεία γύρω του. Το
# `ctl farmer show` έσπασε για μέρες με «lib/lib/utils.sh: No such file» — ένα
# λάθος διαδρομής από μια μετακίνηση αρχείου — και δεν το έπιασε ΤΙΠΟΤΑ: το
# `bash -n` περνά (η διαδρομή λύνεται στο runtime), το shellcheck περνά, και
# καμία δοκιμή δεν έτρεχε την εντολή. Το βρήκε ο χειριστής.
#
# Οι εντολές που πληκτρολογεί άνθρωπος χρειάζονται κι αυτές έλεγχο, αλλιώς η
# μόνη τους δοκιμή είναι η επόμενη φορά που θα τις χρειαστεί κάποιος.
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CTL="${ROOT_DIR}/deploy/ctl"
echo
echo "── εντολές χειριστή ──"
# Η έξοδος μαζεύεται ΠΡΩΤΑ και ελέγχεται μετά — ΟΧΙ `cmd | grep -q`.
# Με `set -o pipefail` το `grep -q` κλείνει το pipe μόλις βρει ταίριασμα, η
# εντολή πεθαίνει με SIGPIPE, και η κατάσταση του pipeline γίνεται αποτυχία ενώ
# το ταίριασμα ΠΕΤΥΧΕ. Φαίνεται μόνο όταν το μοτίβο είναι στην ΑΡΧΗ μιας μακριάς
# εξόδου, που είναι και η πιο ύπουλη εκδοχή του.
_cli() {   # _cli <label> <grep-pattern> <cmd…>
  local label="$1" want="$2"; shift 2
  local out; out="$("$@" 2>&1)"
  if printf '%s' "${out}" | grep -q -- "${want}"; then
    printf '  [PASS] %-28s %s\n' "${label}" "$*"
  else
    printf '  [FAIL] %-28s %s\n' "${label}" "$*"
    fail=$((fail + 1))
  fi
  total=$((total + 1))
}
total=${#ENDPOINTS[@]}
if [ -x "${CTL}" ]; then
  _cli "ctl status"       "every step is satisfied" "${CTL}" status
  _cli "ctl channel"      "Blockchain info"         "${CTL}" channel
  # Ένα ΑΦΜ από τη σπορά· αν λείπει το αρχείο, το βήμα παραλείπεται αντί να ψέξει.
  SEED_AFM="$(awk '!/^[[:space:]]*#/ && NF {print $1; exit}' "${ROOT_DIR}/deploy/.taxisnet-citizens" 2>/dev/null || true)"
  if [ -n "${SEED_AFM}" ]; then
    _cli "ctl farmer show <ΑΦΜ>" "ΑΦΜ ${SEED_AFM}" "${CTL}" farmer show "${SEED_AFM}"
  fi
fi

echo
if [ "${fail}" -eq 0 ]; then
  echo "smoke: OK — όλα απάντησαν (${total}/${total})."
  exit 0
else
  echo "smoke: ΑΠΕΤΥΧΑΝ ${fail}/${total} έλεγχοι — βλ. [FAIL] παραπάνω." >&2
  exit 1
fi
