#!/usr/bin/env bash
# =============================================================================
# seed-all.sh — ΤΟ ΕΝΙΑΙΟ, ΑΥΤΟΤΕΛΕΣ seed entrypoint. Σπέρνει, με σωστή λογική
# σειρά, ΟΛΑ τα εξωτερικά συστήματα (κανένα άλλο seed script δεν χρειάζεται):
#
#   1) Policy CAP-2026-v1           — on-chain (θεμέλιο: πρέπει να υπάρχει ΠΡΙΝ
#                                     γίνει οποιαδήποτε αίτηση δικαιωμάτων/ΕΑΕ)
#   2) AADE / Taxisnet             — N πολίτες: ΑΦΜ + κωδικός + φορολογικό
#                                     (tax_records + taxisnet_accounts στην ΑΑΔΕ)
#   3) External registries          — για τους ΙΔΙΟΥΣ N πολίτες:
#        Regional  → land_holdings / land_parcels   (κτηματολόγιο περιφέρειας)
#        OPEKEPE   → lpis_holdings                   (εθνικό ΛΠΙΣ, 0-diff cross-check)
#        Bank      → bank_accounts                   (working account)
#        Ministry  → national_reserve                (Εθνικό Απόθεμα, global budget)
#
# Σειρά λογικής: πρώτα η πολιτική (on-chain κανόνες), μετά οι ταυτότητες των
# πολιτών (AADE/Taxisnet), μετά τα registry-δεδομένα τους. Έτσι κάθε αγρότης
# τρέχει ΠΛΗΡΗ ροή αυτοδύναμα (self-custody wallet) — δικαιώματα/ΕΑΕ τα υποβάλλει
# ο ίδιος, δεν seed-άρονται εδώ.
#
# Οι γεννήτριες (gen-citizens.sh, gen-external.sh) μοιράζονται το ΙΔΙΟ deterministic
# --seed, οπότε ΑΦΜ πολιτών == ΑΦΜ registries. Provisioning ΑΠΟΚΛΕΙΣΤΙΚΑ μέσω του
# admin API κάθε αρχής (token ανά realm), ΠΟΤΕ raw SQL. Idempotent (upsert).
#
# Χρήση:
#   ./seed-all.sh            # policy + 100 πολίτες + registries (default)
#   ./seed-all.sh 250        # policy + 250 πολίτες + registries
#
# Προϋπόθεση: network + όλα τα backends up (./network.sh up && ./run-stack.sh).
# =============================================================================
set -euo pipefail

# dev by default — one host, every service on a different localhost port. The mesh
# deployment is the other shape entirely: one machine per org, role-standard ports,
# names resolved through the consortium /etc/hosts. MODE=prod switches BOTH the
# backend endpoints and the Keycloak the tokens are minted against (see below).
export MODE="${MODE:-dev}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"; export DEPLOY_DIR

# shellcheck disable=SC1091
source "${DEPLOY_DIR}/versions.env"
source "${DEPLOY_DIR}/lib/utils.sh"
source "${DEPLOY_DIR}/lib/keycloak.sh"

COUNT="${1:-100}"
if ! [[ "${COUNT}" =~ ^[1-9][0-9]*$ ]]; then
  die "Μη έγκυρο πλήθος: '${COUNT}' (δώστε θετικό ακέραιο)."
fi

KAP_PERIOD="${KAP_PERIOD:-2023-2027}"
if [ "${MODE}" = prod ]; then
  # Every org's backend answers on the SAME port; the hostname disambiguates.
  _bu() { echo "http://backend.$1:${BACKEND_PORT}"; }
else
  _bu() { case "$1" in opekepe) echo http://localhost:8090;; aade) echo http://localhost:8091;;
                       regional) echo http://localhost:8092;; ministry) echo http://localhost:8093;;
                       bank) echo http://localhost:8094;; esac; }
fi
OPEKEPE_BACKEND_URL="${OPEKEPE_BACKEND_URL:-$(_bu opekepe)}"
AADE_BACKEND_URL="${AADE_BACKEND_URL:-$(_bu aade)}"
REGIONAL_BACKEND_URL="${REGIONAL_BACKEND_URL:-$(_bu regional)}"
MINISTRY_BACKEND_URL="${MINISTRY_BACKEND_URL:-$(_bu ministry)}"
BANK_BACKEND_URL="${BANK_BACKEND_URL:-$(_bu bank)}"
CITIZENS_CREDS_FILE="${TAXISNET_CITIZENS_FILE:-${DEPLOY_DIR}/.taxisnet-citizens}"
SHOWCASE_SCENARIOS_FILE="${SHOWCASE_SCENARIOS_FILE:-${DEPLOY_DIR}/.showcase-scenarios}"

# --- helpers -----------------------------------------------------------------
# up <name> <url> — echo the url if /health answers, else warn and echo empty
# (so the generator skips that target).
up() {
  local name="$1" url="$2"
  if curl -s --connect-timeout 3 "${url}/health" >/dev/null 2>&1; then
    echo "${url}"
  else
    warn "  ${name} backend δεν απαντά στο ${url} — θα παραλειφθεί." >&2
    echo ""
  fi
}

# mint_token <realm> <client> <user> <pass> — retry a few times; echo the token.
#
# Realm-per-org is not just a naming convention: in prod each realm lives on the
# Keycloak of the org that owns it, on that org's own machine. There is no
# consortium-wide Keycloak to point KEYCLOAK_BASE_URL at — asking opekepe's for
# realm 'aade' returns 404, and the seed would die reporting a Keycloak that "is
# not seeded" while every realm involved is perfectly healthy on its own host.
# The realm name IS the org key, so the address follows from it.
mint_token() {
  local realm="$1" client="$2" user="$3" pass="$4" tok=""
  local saved="${KEYCLOAK_BASE_URL}"
  # /auth: Keycloak runs under that prefix so the portal can proxy it on one origin.
  # The seed dials the mesh port directly (no proxy, no TLS), but the prefix is the
  # server's own layout — without it every realm endpoint 404s.
  [ "${MODE}" = prod ] && KEYCLOAK_BASE_URL="http://keycloak.${realm}:8080/auth"
  for _ in 1 2 3; do
    tok="$(keycloak_token "${realm}" "${client}" "${user}" "${pass}" 2>/dev/null || true)"
    [[ -n "${tok}" ]] && break
    sleep 2
  done
  KEYCLOAK_BASE_URL="${saved}"
  echo "${tok}"
}

# =============================================================================
# Βήμα 0 — Καθαρισμός seed δεδομένων (DEV): σβήνει ΚΑΘΕ υπόλειμμα προηγούμενης
# γεννήτριας/seed ΠΡΙΝ ξανασπείρουμε, ώστε ένα re-seed να δίνει ΑΚΡΙΒΩΣ το τρέχον
# deterministic σύνολο — ποτέ ένα μείγμα παλιών+νέων ΑΦΜ (η αιτία του seed-drift).
# Οι πίνακες ξαναγεμίζουν πλήρως στα βήματα 2-3· registration_requests καθαρίζει τα
# leftovers των E2E runs. (Το πλήρες `network.sh down --clean` σβήνει ούτως ή άλλως
# τα DB volumes — αυτό εδώ καλύπτει το re-seed ΧΩΡΙΣ wipe.) Opt-out: SEED_CLEAN=0.
# =============================================================================
# org → πίνακες seed που ανήκουν αποκλειστικά στη γεννήτρια (upsert targets).
SEED_TABLES_aade="taxisnet_accounts tax_records"
SEED_TABLES_regional="land_parcels land_holdings"
SEED_TABLES_opekepe="lpis_holdings registration_requests"
SEED_TABLES_bank="bank_accounts"
SEED_TABLES_ministry="national_reserve"

clean_seed_tables() {
  section "[0/3] Καθαρισμός seed πινάκων (no-leftovers)"
  local org c u d t tables var
  for org in aade regional opekepe bank ministry; do
    c="${org}-db-1"
    docker ps --format '{{.Names}}' 2>/dev/null | grep -qx "${c}" || { warn "  ${c} δεν τρέχει — παραλείπεται."; continue; }
    u="$(docker exec "${c}" printenv POSTGRES_USER 2>/dev/null || echo opekepe)"
    d="$(docker exec "${c}" printenv POSTGRES_DB   2>/dev/null || echo "${org}")"
    var="SEED_TABLES_${org}"; tables="${!var}"
    for t in ${tables}; do
      docker exec "${c}" psql -U "${u}" -d "${d}" -c "TRUNCATE TABLE ${t} RESTART IDENTITY CASCADE;" >/dev/null 2>&1 \
        && info "  ${c}: ${t} καθαρίστηκε" \
        || warn "  ${c}: ${t} δεν καθαρίστηκε (ίσως δεν υπάρχει ακόμη)"
    done
  done
  ok "  Seed πίνακες καθαροί — το reseed θα δώσει ΜΟΝΟ το τρέχον σύνολο."
}

if [[ "${SEED_CLEAN:-1}" != "0" ]]; then
  clean_seed_tables
else
  warn "SEED_CLEAN=0 → παραλείπεται ο καθαρισμός (upsert-only· πιθανά leftovers)."
fi

# =============================================================================
# Βήμα 1 — Policy CAP-2026-v1 (on-chain, μέσω OPEKEPE backend API)
# =============================================================================
section "[1/3] Policy CAP-2026-v1 (on-chain)"

if ! curl -s --connect-timeout 3 "${OPEKEPE_BACKEND_URL}/health" >/dev/null 2>&1; then
  die "OPEKEPE backend δεν τρέχει στο ${OPEKEPE_BACKEND_URL} — τρέξε πρώτα ./scripts/run-stack.sh"
fi
POLICY_FILE="${DEPLOY_DIR}/policies/cap-2026-v1.json"
[[ -f "${POLICY_FILE}" ]] || die "Policy file δεν βρέθηκε: ${POLICY_FILE}"

# The backend verifies a Keycloak Bearer token on every route except /health.
# Mint one on the opekepe realm; fall back to unauthenticated if Keycloak is down.
info "  Έκδοση Keycloak token (realm 'opekepe')…"
OPEKEPE_POLICY_TOKEN="$(mint_token opekepe opekepe-portal admin opekepe2026)"
if [[ -n "${OPEKEPE_POLICY_TOKEN}" ]]; then
  ok "  token OK."
else
  warn "  Δεν βρέθηκε token — συνεχίζω χωρίς (ΟΚ αν AUTH_ENABLED=false)."
fi
info "  Creating policy CAP-2026-v1…"
policy_res=$(curl -s -X POST -H "Content-Type: application/json" \
  ${OPEKEPE_POLICY_TOKEN:+-H "Authorization: Bearer ${OPEKEPE_POLICY_TOKEN}"} \
  -d @"${POLICY_FILE}" "${OPEKEPE_BACKEND_URL}/api/admin/seed/policy")
if [[ "${policy_res}" == *"already exists"* ]]; then
  ok "  Policy CAP-2026-v1 υπάρχει ήδη — idempotent, ΟΚ."
elif [[ "${policy_res}" == *'"error"'* ]]; then
  warn "  Policy seeding response: ${policy_res}"
else
  ok "  Policy CAP-2026-v1 δημιουργήθηκε."
fi

# =============================================================================
# Βήμα 2 — AADE / Taxisnet πολίτες (ΑΦΜ + κωδικός + φορολογικό)
# =============================================================================
section "[2/3] ${COUNT} πολίτες AADE/Taxisnet (ΑΦΜ + κωδικός + φορολογικό)"

# AADE owns the taxisnet_accounts + tax_records tables; its endpoints trust the
# *aade* realm (realm-per-org).
if ! curl -s --connect-timeout 3 "${AADE_BACKEND_URL}/health" >/dev/null 2>&1; then
  die "AADE backend δεν απαντά στο ${AADE_BACKEND_URL} — τρέξε πρώτα ./scripts/run-stack.sh"
fi
info "  Έκδοση Keycloak token (realm 'aade')…"
AADE_TOKEN="$(mint_token aade aade-portal admin aade2026)"
[[ -n "${AADE_TOKEN}" ]] || die "Αποτυχία Keycloak token (aade). Είναι το Keycloak seeded/up;"
ok "  token OK."

AADE_TOKEN="${AADE_TOKEN}" "${SCRIPT_DIR}/gen-citizens.sh" \
  --count "${COUNT}" \
  --aade-url "${AADE_BACKEND_URL}" \
  --creds-file "${CITIZENS_CREDS_FILE}"

if [[ -f "${CITIZENS_CREDS_FILE}" ]]; then
  chmod 600 "${CITIZENS_CREDS_FILE}"
  info "  Κωδικοί πολιτών (git-ignored): ${CITIZENS_CREDS_FILE}"
  info "  Login: http://localhost:8182  (ΑΦΜ + κωδικός) → μετά εγγραφή wallet στο :8181"
fi

# =============================================================================
# Βήμα 3 — External registries (γη · ΛΠΙΣ · τράπεζα · Εθνικό Απόθεμα)
# =============================================================================
section "[3/3] External registries (γη · ΛΠΙΣ · τράπεζα · Εθνικό Απόθεμα) για τους ίδιους ${COUNT}"

REGIONAL_URL="$(up Regional "${REGIONAL_BACKEND_URL}")"
OPEKEPE_URL="$(up 'OPEKEPE (ΛΠΙΣ)' "${OPEKEPE_BACKEND_URL}")"
MINISTRY_URL="$(up Ministry "${MINISTRY_BACKEND_URL}")"
BANK_URL="$(up Bank "${BANK_BACKEND_URL}")"

if [[ -z "${REGIONAL_URL}${OPEKEPE_URL}${MINISTRY_URL}${BANK_URL}" ]]; then
  die "Κανένα external backend δεν τρέχει — τρέξε πρώτα ./scripts/run-stack.sh"
fi

# Each authority validates a token minted in ITS OWN realm (realm-per-org).
info "  Έκδοση Keycloak tokens ανά realm (regional · opekepe · bank · ministry)…"
REGIONAL_TOKEN=""; OPEKEPE_TOKEN=""; BANK_TOKEN=""; MINISTRY_TOKEN=""
[[ -n "${REGIONAL_URL}" ]] && REGIONAL_TOKEN="$(mint_token regional regional-portal admin regional2026)"
[[ -n "${OPEKEPE_URL}"  ]] && OPEKEPE_TOKEN="$(mint_token opekepe  opekepe-portal  admin opekepe2026)"
[[ -n "${BANK_URL}"     ]] && BANK_TOKEN="$(mint_token bank      bank-portal      admin bank2026)"
[[ -n "${MINISTRY_URL}" ]] && MINISTRY_TOKEN="$(mint_token ministry ministry-portal admin ministry2026)"
ok "  tokens OK (όσα realms απάντησαν)."

REGIONAL_TOKEN="${REGIONAL_TOKEN}" OPEKEPE_TOKEN="${OPEKEPE_TOKEN}" \
BANK_TOKEN="${BANK_TOKEN}" MINISTRY_TOKEN="${MINISTRY_TOKEN}" \
"${SCRIPT_DIR}/gen-external.sh" \
  --count "${COUNT}" \
  --kap-period "${KAP_PERIOD}" \
  --regional-url "${REGIONAL_URL}" \
  --opekepe-url "${OPEKEPE_URL}" \
  --bank-url "${BANK_URL}" \
  --ministry-url "${MINISTRY_URL}" \
  --scenarios-file "${SHOWCASE_SCENARIOS_FILE}"

if [[ -f "${SHOWCASE_SCENARIOS_FILE}" ]]; then
  chmod 600 "${SHOWCASE_SCENARIOS_FILE}"
  info "  Showcase scenarios (git-ignored): ${SHOWCASE_SCENARIOS_FILE}"
fi

echo ""
ok "Όλα τα seeds ολοκληρώθηκαν (policy + ${COUNT} πολίτες + registries)."
info "Πολίτες : ./show-farmer.sh <afm>  ·  login Taxisnet http://localhost:8182"
