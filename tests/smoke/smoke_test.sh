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
  # ΟΧΙ static SPA — nginx reverse-proxy μπροστά από το mock AADE API, ΚΑΘΕ route
  # απαιτεί bearer token (βλ. frontends/taxisnet-mock-portal/nginx.conf), δεν
  # υπάρχει unauthenticated health path. 401 με JSON error body ΕΙΝΑΙ το σωστό
  # «ζωντανό» σήμα εδώ.
  "taxisnet-mock-portal|http://localhost:8182/||401"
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

echo
if [ "${fail}" -eq 0 ]; then
  echo "smoke: OK — όλα τα endpoints απάντησαν (${#ENDPOINTS[@]}/${#ENDPOINTS[@]})."
  exit 0
else
  echo "smoke: ΑΠΕΤΥΧΑΝ ${fail}/${#ENDPOINTS[@]} endpoint(s) — βλ. [FAIL] παραπάνω." >&2
  exit 1
fi
