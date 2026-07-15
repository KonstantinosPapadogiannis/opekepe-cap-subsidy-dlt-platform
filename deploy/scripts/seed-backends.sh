#!/bin/bash
# seed-backends.sh — Σπέρνει το blockchain με test data (αγρότες, αιτήματα δικαιωμάτων, ΕΑΕ αιτήσεις) μέσω των backends APIs.
#
# Προϋπόθεση: το network και τα backends πρέπει να τρέχουν.
# Χρήση:
#   ./seed-backends.sh all              # Policy + Farmers + Entitlement Requests + Subsidy Applications
#   ./seed-backends.sh policy           # Μόνο CAP-2026-v1 policy
#   ./seed-backends.sh farmers          # Μόνο εγγραφή αγροτών (CA + REST API)
#   ./seed-backends.sh taxisnet         # Μόνο Taxisnet λογαριασμοί (ΑΦΜ + κωδικός)
#   ./seed-backends.sh entitlements     # Μόνο υποβολή αιτημάτων δικαιωμάτων
#   ./seed-backends.sh applications     # Μόνο υποβολή ΕΑΕ αιτήσεων
#   ./seed-backends.sh status           # Query κατάσταση κάθε αγρότη μέσω API
#   ./seed-backends.sh farmer <afm>     # Query ένα συγκεκριμένο αγρότη μέσω API

set -euo pipefail

export MODE=dev
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
MOCK_DATA_DIR="${DEPLOY_DIR}/mock-data"

# shellcheck disable=SC1091
source "${DEPLOY_DIR}/versions.env"
source "${DEPLOY_DIR}/lib/utils.sh"
source "${DEPLOY_DIR}/lib/keycloak.sh"

BACKEND_URL="${OPEKEPE_BACKEND_URL:-http://localhost:8090}"
AADE_BACKEND_URL="${AADE_BACKEND_URL:-http://localhost:8091}"
# Git-ignored file holding the per-user Taxisnet dev passwords generated below.
TAXISNET_CREDS_FILE="${TAXISNET_CREDS_FILE:-${DEPLOY_DIR}/.taxisnet-dev-credentials}"

# =============================================================================
# Authentication — the backend verifies a Keycloak Bearer token on every route
# except /health (AUTH_ENABLED defaults to on). We mint one token via the shared
# lib (Direct Access Grant on the opekepe realm) and attach it to every API call.
# If Keycloak is unreachable or AUTH_ENABLED=false, we fall back to unauthenticated
# calls so the script still works in a no-auth dev setup.
# =============================================================================
AUTH_TOKEN=""

ensure_token() {
  [[ -n "${AUTH_TOKEN}" ]] && return 0
  local i
  for i in 1 2 3; do
    AUTH_TOKEN="$(keycloak_token 2>/dev/null || true)"
    [[ -n "${AUTH_TOKEN}" ]] && break
    sleep 2
  done
  # Notices go to STDERR: api_curl's stdout must stay pure response data (it is
  # captured with $(...) and piped to json.tool).
  if [[ -n "${AUTH_TOKEN}" ]]; then
    info "  Keycloak token OK (realm '${KEYCLOAK_REALM}', client ${KEYCLOAK_CLIENT_ID}, user ${KEYCLOAK_USER})." >&2
  else
    warn "  Δεν βρέθηκε token από Keycloak (${KEYCLOAK_BASE_URL}) — συνεχίζω χωρίς (ΟΚ αν AUTH_ENABLED=false)." >&2
  fi
}

# api_curl: like `curl -s` but injects the Bearer token when we have one.
api_curl() {
  ensure_token
  if [[ -n "${AUTH_TOKEN}" ]]; then
    curl -s -H "Authorization: Bearer ${AUTH_TOKEN}" "$@"
  else
    curl -s "$@"
  fi
}

# The Taxisnet provisioning endpoint lives on the AADE backend, which trusts the
# *aade* realm (realm-per-org) — not opekepe. So we mint a separate token there,
# using the aade-portal public client + the admin/aade2026 staff account.
AADE_TOKEN=""
ensure_aade_token() {
  [[ -n "${AADE_TOKEN}" ]] && return 0
  local i
  for i in 1 2 3; do
    AADE_TOKEN="$(keycloak_token aade aade-portal admin aade2026 2>/dev/null || true)"
    [[ -n "${AADE_TOKEN}" ]] && break
    sleep 2
  done
  if [[ -n "${AADE_TOKEN}" ]]; then
    info "  Keycloak token OK (realm 'aade', client aade-portal, user admin)." >&2
  else
    warn "  Δεν βρέθηκε aade token — συνεχίζω χωρίς (ΟΚ αν AUTH_ENABLED=false)." >&2
  fi
}

aade_curl() {
  ensure_aade_token
  if [[ -n "${AADE_TOKEN}" ]]; then
    curl -s -H "Authorization: Bearer ${AADE_TOKEN}" "$@"
  else
    curl -s "$@"
  fi
}

# =============================================================================
# Helper function to check if backend is online
# =============================================================================
check_backend() {
  # /health is the one unauthenticated route — probe it without a token.
  if ! curl -s --connect-timeout 2 "${BACKEND_URL}/health" > /dev/null; then
    error "OPEKEPE Backend REST API is not running at ${BACKEND_URL}."
    error "Please start the backends first (e.g. deploy/scripts/run-backends.sh)."
    exit 1
  fi
}

# =============================================================================
# 1. POLICY
# =============================================================================
seed_policy() {
  check_backend
  section "Seeding CAP-2026-v1 Policy (via Backend API)"

  local policy_file="${DEPLOY_DIR}/policies/cap-2026-v1.json"
  if [ ! -f "${policy_file}" ]; then
    error "Policy file not found: ${policy_file}"
    exit 1
  fi

  info "  Creating policy CAP-2026-v1 via backend API..."
  local res
  res=$(api_curl -X POST -H "Content-Type: application/json" -d @"${policy_file}" "${BACKEND_URL}/api/admin/seed/policy")
  echo "  Response: ${res}"
  info "  ✓ Policy seeding attempt complete."
}

# =============================================================================
# 2. FARMERS
# =============================================================================
declare -A FARMER_NAME=( [800123456]="Νικόλαος Παπαδόπουλος" [600345678]="Δημήτρης Αλεξίου" [700234567]="Ελένη Γεωργίου" [711456789]="Σοφία Χαλκιά" [722567890]="Γιώργος Μαυρίδης" [633678901]="Αντώνης Βλαχάκης" [211789012]="Μαρία Κωνσταντίνου" )
declare -A FARMER_CAT=( [800123456]="PROFESSIONAL" [600345678]="YOUNG" [700234567]="PROFESSIONAL" [711456789]="YOUNG" [722567890]="PROFESSIONAL" [633678901]="PROFESSIONAL" [211789012]="PROFESSIONAL" )
declare -A FARMER_YEAR=( [800123456]=1975 [600345678]=2001 [700234567]=1982 [711456789]=1999 [722567890]=1969 [633678901]=1972 [211789012]=1985 )
declare -A FARMER_SCENARIO=( [800123456]="HAPPY_PATH_PROFESSIONAL" [600345678]="HAPPY_PATH_YOUNG" [700234567]="PENALTY_15PCT" [711456789]="YOUNG_ORGANIC" [722567890]="TAX_REJECTION" [633678901]="ESCALATION_MINISTRY" [211789012]="PAYMENT_FAILURE" )

FARMER_AFMS=(800123456 600345678 700234567 711456789 722567890 633678901 211789012)

# Realistic per-citizen Taxisnet passwords (as a real person would choose: name +
# birth year + a symbol). Single-quoted so bash never expands ! / # / @.
declare -A TAXISNET_PASS=(
  [800123456]='Nikolaos!1975'
  [600345678]='Dimitris@2001'
  [700234567]='Eleni#1982!'
  [711456789]='Sofia!1999'
  [722567890]='Giorgos@1969'
  [633678901]='Antonis#1972'
  [211789012]='Maria!1985kon'
)

seed_farmers() {
  check_backend
  section "Seeding Farmers (registration API + on-chain)"

  for afm in "${FARMER_AFMS[@]}"; do
    local name="${FARMER_NAME[$afm]}"
    local cat="${FARMER_CAT[$afm]}"
    local year="${FARMER_YEAR[$afm]}"
    local scenario="${FARMER_SCENARIO[$afm]}"

    info ""
    info "  ─── ${name} (AFM: ${afm}) [${scenario}] ───"

    local reg_json
    reg_json=$(python3 -c "
import json
print(json.dumps({
    'afm': '${afm}',
    'fullName': '${name}',
    'email': '${afm}@seed.opekepe.local',
    'phone': '2100000000',
    'category': '${cat}',
    'birthYear': ${year}
}))
")
    info "  Registering farmer ${afm} via registration API (CA + on-chain + email)..."
    local res
    res=$(api_curl -X POST -H "Content-Type: application/json" -d "${reg_json}" "${BACKEND_URL}/api/admin/seed/registration")
    echo "  Response: ${res}"
    info "  ✓ Farmer ${afm} seeded."
  done
}

# =============================================================================
# 2b. TAXISNET ACCOUNTS (citizen IdP credentials — ΑΦΜ + bcrypt password)
# =============================================================================
# Provisions one Taxisnet login per seeded farmer on the AADE backend. The
# password is bcrypt-hashed server-side and stored in the taxisnet_accounts
# table; the plaintext is written ONLY to the git-ignored dev credentials file so
# you can actually log into the Taxisnet mock (http://localhost:8182).
check_aade_backend() {
  if ! curl -s --connect-timeout 2 "${AADE_BACKEND_URL}/health" > /dev/null; then
    warn "  AADE backend δεν τρέχει στο ${AADE_BACKEND_URL} — παραλείπω Taxisnet accounts."
    return 1
  fi
}

seed_taxisnet() {
  section "Seeding Taxisnet accounts (ΑΦΜ + κωδικός · bcrypt · AADE)"
  check_aade_backend || return 0

  {
    echo "# ─────────────────────────────────────────────────────────────────────"
    echo "# Taxisnet DEV credentials — auto-generated by seed-backends.sh"
    echo "# ΜΗΝ το κάνετε commit. Login: http://localhost:8182  (ΑΦΜ + κωδικός)"
    echo "# generated: $(date -u '+%Y-%m-%dT%H:%M:%SZ')"
    echo "#"
    printf '# %-11s  %-16s  %s\n' "ΑΦΜ" "ΚΩΔΙΚΟΣ" "ΟΝΟΜΑ"
  } > "${TAXISNET_CREDS_FILE}"

  for afm in "${FARMER_AFMS[@]}"; do
    local name="${FARMER_NAME[$afm]}"
    local pass="${TAXISNET_PASS[$afm]}"
    local email="${afm}@citizen.gov.gr"
    local body
    body=$(python3 -c "import json,sys; print(json.dumps({'afm':sys.argv[1],'fullName':sys.argv[2],'email':sys.argv[3],'password':sys.argv[4]}))" \
      "${afm}" "${name}" "${email}" "${pass}")
    local res
    res=$(aade_curl -X POST -H "Content-Type: application/json" -d "${body}" \
      "${AADE_BACKEND_URL}/api/admin/taxisnet/provision")
    info "  ${name} (${afm}) → ${res}"
    printf '%-13s  %-16s  %s\n' "${afm}" "${pass}" "${name}" >> "${TAXISNET_CREDS_FILE}"
  done

  chmod 600 "${TAXISNET_CREDS_FILE}"
  info ""
  info "✓ Taxisnet accounts έτοιμοι. Κωδικοί (git-ignored): ${TAXISNET_CREDS_FILE}"
}

# =============================================================================
# 3. ENTITLEMENT REQUESTS
# =============================================================================
seed_entitlement_requests() {
  check_backend
  section "Seeding Entitlement Requests (via Backend API)"

  # ── Αγρότης 1: Νικόλαος Παπαδόπουλος ── HAPPY_PATH_PROFESSIONAL ──────────
  info "  Submitting: Νικόλαος Παπαδόπουλος (800123456) — 45.20 ha cotton+durum"
  _submit_entitlement_request '{"farmerId":"800123456","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_LA_4101_0012_001","hectares":22.50,"landUseCode":"AC"},{"parcelId":"GR_LA_4101_0023_001","hectares":12.70,"landUseCode":"AC"},{"parcelId":"GR_LA_4101_0045_001","hectares":10.00,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmRvXpNY8b3jfkHGzDpTKqR7wCLMnY4A9sXvUm5bE2PcNf","maaIpfsHashes":["QmTcYkLpWq2MnXbRfD8sJvNmG7hPeAcQz9kUr3wE5iVoBs"],"taxDeclarationIpfs":"QmNfGbKwLm8XzTvPcAqD5sYrHnJ3eUoMi7kWxCpR2vQtBg","insuranceCertIpfs":"QmUxKcPmRn7YzWqBsGvDfHjL4tEaNoQi9kCr5mV8pTwXeZ","titleDeedIpfsHashes":["QmWpJsLkMn9XzYrQcBtDfGvH5uEaNoMi8kCr7mV2pTwXeA","QmVqKrPmRn6YzTsQcBtDfGwH4uEaNpMi9kCr5mV8pTwYeB","QmXtNrKmLn8YzWqBsDfGvH3uFaNpMi7kCr5mV8pTwXeC"],"topographicIpfsHashes":["QmZpKsLmMn7XzYrQcBtDfGvH5uEaNoMi6kCr4mV9pTwXeD","QmAqJsLkMn8XzTrQcBtDfGvH6uEaNoMi5kCr3mV7pTwYeE"],"degreeIpfs":""}}'

  # ── Αγρότης 2: Δημήτρης Αλεξίου ── HAPPY_PATH_YOUNG ──────────────────────
  info "  Submitting: Δημήτρης Αλεξίου (600345678) — 18.50 ha wheat+protein (YOUNG)"
  _submit_entitlement_request '{"farmerId":"600345678","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_KI_5601_0234_001","hectares":12.00,"landUseCode":"AC"},{"parcelId":"GR_KI_5601_0235_001","hectares":6.50,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmBsKpLnMn9XzYrQcBtDfGvH5uEaNoMi8kCr6mV3pTwXeF","maaIpfsHashes":["QmCrJqLkNn7XzTrQcBtDfGvH4uFaNoMi7kCr5mV9pTwYeG"],"taxDeclarationIpfs":"QmDtKrPmRn8YzWsQcBtDfGwH3uEaNpMi6kCr4mV8pTwXeH","insuranceCertIpfs":"QmEuLrKmLn9XzYrQcBsDfGvH5uEaNoMi5kCr3mV7pTwXeI","titleDeedIpfsHashes":["QmFvMsJkMn7XzTsQcBtDfGvH6uFaNpMi4kCr2mV6pTwYeJ","QmGwNtLmMn8YzWqBtDfGvH4uEaNoMi9kCr7mV5pTwXeK"],"topographicIpfsHashes":["QmHxKsPmRn6YzTrQcBsDfGwH3uFaNpMi8kCr6mV4pTwXeL"],"degreeIpfs":"QmIyJqLkNn9XzYrQcBtDfGvH5uEaNoMi3kCr5mV9pTwYeM"}}'

  # ── Αγρότης 3: Ελένη Γεωργίου ── PENALTY_15PCT ───────────────────────────
  info "  Submitting: Ελένη Γεωργίου (700234567) — 30.00 ha olives (validated: 25.50)"
  _submit_entitlement_request '{"farmerId":"700234567","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_ME_2901_0078_001","hectares":8.50,"landUseCode":"PC"},{"parcelId":"GR_ME_2901_0079_001","hectares":10.00,"landUseCode":"PC"},{"parcelId":"GR_ME_2901_0080_001","hectares":7.00,"landUseCode":"AC"},{"parcelId":"GR_ME_2901_0081_001","hectares":4.50,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmJzKtLmNn8XzTrQcBtDfGvH4uFaNoMi9kCr8mV3pTwXeN","maaIpfsHashes":["QmKaLsKkMn9YzWsQcBsDfGwH5uEaNpMi7kCr2mV6pTwYeO"],"taxDeclarationIpfs":"QmLbMrPmRn7XzYrQcBtDfGvH3uFaNoMi6kCr5mV9pTwXeP","insuranceCertIpfs":"QmMcNtKmLn8YzTsQcBsDfGvH4uEaNoMi5kCr4mV8pTwXeQ","titleDeedIpfsHashes":["QmNdOuJkMn9XzWqBtDfGvH6uFaNpMi4kCr3mV7pTwYeR","QmOePvLmMn7YzTrQcBtDfGwH3uEaNoMi9kCr8mV2pTwXeS","QmPfQwKkNn8XzYsQcBsDfGvH5uFaNpMi8kCr7mV5pTwXeT","QmQgRxJmLn9YzWrQcBtDfGvH4uEaNoMi3kCr6mV4pTwYeU"],"topographicIpfsHashes":["QmRhSyKmMn7XzTsQcBsDfGwH3uFaNpMi7kCr5mV9pTwXeV","QmSiTzLkNn8YzWqBtDfGvH5uEaNoMi6kCr4mV9pTwYeW","QmTjUaJmMn9XzTrQcBtDfGvH4uFaNpMi5kCr3mV7pTwXeX"],"degreeIpfs":""}}'

  # ── Αγρότης 4: Σοφία Χαλκιά ── YOUNG_ORGANIC ─────────────────────────────
  info "  Submitting: Σοφία Χαλκιά (711456789) — 22.00 ha organic (YOUNG)"
  _submit_entitlement_request '{"farmerId":"711456789","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_HE_7101_0156_001","hectares":8.00,"landUseCode":"PC"},{"parcelId":"GR_HE_7101_0157_001","hectares":7.50,"landUseCode":"AC"},{"parcelId":"GR_HE_7101_0158_001","hectares":6.50,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmUkVbKmNn8YzTsQcBtDfGvH3uFaNoMi9kCr8mV3pTwXeY","maaIpfsHashes":["QmVlWcLmMn9XzWrQcBsDfGwH4uEaNpMi7kCr2mV6pTwYeZ"],"taxDeclarationIpfs":"QmWmXdJkNn7YzTrQcBtDfGvH5uFaNoMi6kCr5mV8pTwXeA2","insuranceCertIpfs":"QmXnYeKmLn8XzWsQcBsDfGvH3uEaNoMi5kCr4mV7pTwXeB2","titleDeedIpfsHashes":["QmYoZfJmMn9YzTsQcBtDfGwH4uFaNpMi4kCr3mV6pTwYeC2","QmZpAgLmNn7XzWrQcBsDfGvH6uEaNoMi9kCr8mV2pTwXeD2","QmAqBhKkNn8YzTrQcBtDfGvH4uFaNpMi8kCr7mV4pTwXeE2"],"topographicIpfsHashes":["QmBrCiJmLn9XzWsQcBsDfGwH3uEaNoMi3kCr6mV9pTwYeF2","QmCsDjKmMn7YzTrQcBtDfGvH5uFaNpMi7kCr5mV8pTwXeG2"],"degreeIpfs":"QmDtEkLkNn8XzWqBtDfGvH4uEaNoMi6kCr4mV7pTwYeH2"}}'

  # ── Αγρότης 5: Γιώργος Μαυρίδης ── TAX_REJECTION ────────────────────────
  info "  Submitting: Γιώργος Μαυρίδης (722567890) — 12.00 ha (θα απορριφθεί από AADE)"
  _submit_entitlement_request '{"farmerId":"722567890","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_AC_1301_0345_001","hectares":7.00,"landUseCode":"AC"},{"parcelId":"GR_AC_1301_0346_001","hectares":5.00,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmEuFlKmNn9YzTsQcBtDfGvH3uFaNoMi5kCr3mV6pTwXeI2","maaIpfsHashes":["QmFvGmLmMn7XzWrQcBsDfGwH5uEaNpMi9kCr8mV5pTwYeJ2"],"taxDeclarationIpfs":"QmGwHnJkNn8YzTrQcBtDfGvH4uFaNoMi8kCr7mV4pTwXeK2","insuranceCertIpfs":"QmHxIoKmLn9XzWsQcBsDfGvH3uEaNoMi6kCr6mV7pTwXeL2","titleDeedIpfsHashes":["QmIyJpJmMn7YzTsQcBtDfGwH4uFaNpMi6kCr5mV8pTwYeM2","QmJzKqLmNn8XzWrQcBsDfGvH5uEaNoMi5kCr4mV7pTwXeN2"],"topographicIpfsHashes":["QmKaLrKkNn9YzTrQcBtDfGvH3uFaNpMi4kCr3mV6pTwXeO2"],"degreeIpfs":""}}'

  # ── Αγρότης 6: Αντώνης Βλαχάκης ── ESCALATION_MINISTRY ──────────────────
  info "  Submitting: Αντώνης Βλαχάκης (633678901) — 490.00 ha cotton (escalation)"
  _submit_entitlement_request '{"farmerId":"633678901","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_KA_6401_0012_001","hectares":110.00,"landUseCode":"AC"},{"parcelId":"GR_KA_6401_0013_001","hectares":105.00,"landUseCode":"AC"},{"parcelId":"GR_KA_6401_0014_001","hectares":100.00,"landUseCode":"AC"},{"parcelId":"GR_KA_6401_0015_001","hectares":90.00,"landUseCode":"AC"},{"parcelId":"GR_KA_6401_0016_001","hectares":85.00,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmLbMsKmNn8YzWsQcBtDfGvH4uFaNoMi9kCr8mV3pTwXeP2","maaIpfsHashes":["QmMcNtLmMn9XzTrQcBsDfGwH5uEaNpMi7kCr2mV6pTwYeQ2"],"taxDeclarationIpfs":"QmNdOuJkNn7YzWrQcFaNoMi6kCr5mV9pTwXeR2","insuranceCertIpfs":"QmOePvKmLn8XzTsQcBsDfGvH4uEaNoMi5kCr4mV8pTwXeS2","titleDeedIpfsHashes":["QmPfQwJmMn9YzWsQcBtDfGwH4uFaNpMi4kCr3mV7pTwYeT2","QmQgRxLmNn7XzTrQcBsDfGvH6uEaNoMi9kCr8mV2pTwXeU2","QmRhSyKkNn8YzWrQcBtDfGvH4uFaNpMi8kCr7mV5pTwXeV2","QmSiTzJmLn9XzTsQcBtDfGwH3uEaNoMi3kCr6mV4pTwYeW2","QmTjUaKmMn7YzWsQcBtDfGvH5uFaNpMi7kCr5mV9pTwXeX2"],"topographicIpfsHashes":["QmUkVbLkNn8XzTrQcBsDfGvH4uEaNoMi6kCr4mV8pTwXeY2","QmVlWcJmMn9YzWsQcBtDfGwH4uFaNpMi5kCr3mV7pTwYeZ2","QmWmXdKmNn7XzTsQcDfGvH6uEaNoMi9kCr8mV6pTwXeA3","QmXnYeLkNn8YzWrQcBtDfGvH3uFaNpMi7kCr7mV5pTwYeB3","QmYoZfJmMn9XzTsQcBtDfGwH4uEaNoMi3kCr6mV4pTwXeC3"],"degreeIpfs":""}}'

  # ── Αγρότης 7: Μαρία Κωνσταντίνου ── PAYMENT_FAILURE ────────────────────
  info "  Submitting: Μαρία Κωνσταντίνου (211789012) — 28.30 ha (bank failure)"
  _submit_entitlement_request '{"farmerId":"211789012","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_EU_0801_0567_001","hectares":10.50,"landUseCode":"AC"},{"parcelId":"GR_EU_0801_0568_001","hectares":9.80,"landUseCode":"AC"},{"parcelId":"GR_EU_0801_0569_001","hectares":8.00,"landUseCode":"PC"}],"documents":{"identityIpfs":"QmZpAgKmNn8YzWsQcBtDfGvH5uFaNoMi9kCr8mV3pTwXeD3","maaIpfsHashes":["QmAqBhLmNn9XzTrQcBsDfGwH4uEaNpMi7kCr2mV6pTwYeE3"],"taxDeclarationIpfs":"QmBrCiJkNn7YzWrQcBtDfGvH3uFaNoMi6kCr5mV9pTwXeF3","insuranceCertIpfs":"QmCsDjKmLn8XzTsQcBsDfGvH4uEaNoMi5kCr4mV8pTwXeG3","titleDeedIpfsHashes":["QmDtEkJmMn9YzWsQcBtDfGwH4uFaNpMi6kCr3mV7pTwYeH3","QmEuFlLmNn7XzTrQcBsDfGvH6uEaNoMi9kCr8mV2pTwXeI3","QmFvGmKkNn8YzWrQcBtDfGvH4uFaNpMi8kCr7mV5pTwXeJ3"],"topographicIpfsHashes":["QmGwHnJmLn9XzTsQcBsDfGwH3uEaNoMi3kCr6mV4pTwYeK3","QmHxIoKmMn7YzWsQcBtDfGvH5uFaNpMi7kCr5mV9pTwXeL3"],"degreeIpfs":""}}'

  info ""
  info "✓ Όλα τα entitlement requests υποβλήθηκαν μέσω API."
}

_submit_entitlement_request() {
  local req_json=$1
  info "  Submitting request via REST API..."
  local res
  res=$(api_curl -X POST -H "Content-Type: application/json" -d "${req_json}" "${BACKEND_URL}/api/admin/seed/entitlement-request")
  echo "  Response: ${res}"
}

# =============================================================================
# 4. SUBSIDY APPLICATIONS (ΕΑΕ 2026)
# =============================================================================
seed_subsidy_applications() {
  check_backend
  section "Seeding Subsidy Applications (via Backend API)"

  # ── Αγρότης 1: Νικόλαος Παπαδόπουλος ──
  info "  Submitting ΕΑΕ: Νικόλαος Παπαδόπουλος (800123456) — BISS+CRISS+CIS-COTTON+CIS-DURUM"
  _submit_application '{"farmerId":"800123456","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_LA_4101_0012_001","declaredHa":22.50,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CRISS","CIS-COTTON"]},{"parcelId":"GR_LA_4101_0023_001","declaredHa":12.70,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CIS-COTTON"]},{"parcelId":"GR_LA_4101_0045_001","declaredHa":10.00,"cropCode":"DURUM_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CIS-DURUM"]}],"requestedSchemes":["BISS","CRISS","CIS-COTTON","CIS-DURUM"]}'

  # ── Αγρότης 2: Δημήτρης Αλεξίου ──
  info "  Submitting ΕΑΕ: Δημήτρης Αλεξίου (600345678) — BISS+CRISS+CIS-YF+CIS-PROTEIN"
  _submit_application '{"farmerId":"600345678","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_KI_5601_0234_001","declaredHa":12.00,"cropCode":"SOFT_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CRISS","CIS-YF"]},{"parcelId":"GR_KI_5601_0235_001","declaredHa":6.50,"cropCode":"PROTEIN_PEA","landUseType":"AC","eligibleSchemes":["BISS","CIS-PROTEIN","CIS-YF"]}],"requestedSchemes":["BISS","CRISS","CIS-YF","CIS-PROTEIN"]}'

  # ── Αγρότης 3: Ελένη Γεωργίου ──
  info "  Submitting ΕΑΕ: Ελένη Γεωργίου (700234567) — BISS+CRISS+CIS-PROTEIN (30 ha declared)"
  _submit_application '{"farmerId":"700234567","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_ME_2901_0078_001","declaredHa":8.50,"cropCode":"OLIVE","landUseType":"PC","eligibleSchemes":["BISS"]},{"parcelId":"GR_ME_2901_0079_001","declaredHa":10.00,"cropCode":"OLIVE","landUseType":"PC","eligibleSchemes":["BISS","CRISS"]},{"parcelId":"GR_ME_2901_0080_001","declaredHa":7.00,"cropCode":"PROTEIN_PEA","landUseType":"AC","eligibleSchemes":["BISS","CIS-PROTEIN"]},{"parcelId":"GR_ME_2901_0081_001","declaredHa":4.50,"cropCode":"SOFT_WHEAT","landUseType":"AC","eligibleSchemes":["BISS"]}],"requestedSchemes":["BISS","CRISS","CIS-PROTEIN"]}'

  # ── Αγρότης 4: Σοφία Χαλκιά ──
  info "  Submitting ΕΑΕ: Σοφία Χαλκιά (711456789) — BISS+ECO-ORGANIC+ORG-MAINTAIN+CIS-YF"
  _submit_application '{"farmerId":"711456789","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_HE_7101_0156_001","declaredHa":8.00,"cropCode":"OLIVE_ORGANIC","landUseType":"PC","eligibleSchemes":["BISS","ECO-ORGANIC","ORG-MAINTAIN","CIS-YF"]},{"parcelId":"GR_HE_7101_0157_001","declaredHa":7.50,"cropCode":"SOFT_WHEAT_ORGANIC","landUseType":"AC","eligibleSchemes":["BISS","ECO-ORGANIC","CIS-YF"]},{"parcelId":"GR_HE_7101_0158_001","declaredHa":6.50,"cropCode":"VEGETABLE_ORGANIC","landUseType":"AC","eligibleSchemes":["BISS","ECO-ORGANIC","CIS-YF"]}],"requestedSchemes":["BISS","ECO-ORGANIC","ORG-MAINTAIN","CIS-YF"]}'

  # ── Αγρότης 5: Γιώργος Μαυρίδης ──
  info "  Submitting ΕΑΕ: Γιώργος Μαυρίδης (722567890) — BISS+CRISS (θα απορριφθεί)"
  _submit_application '{"farmerId":"722567890","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_AC_1301_0345_001","declaredHa":7.00,"cropCode":"SOFT_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CRISS"]},{"parcelId":"GR_AC_1301_0346_001","declaredHa":5.00,"cropCode":"CORN","landUseType":"AC","eligibleSchemes":["BISS"]}],"requestedSchemes":["BISS","CRISS"]}'

  # ── Αγρότης 6: Αντώνης Βλαχάκης ──
  info "  Submitting ΕΑΕ: Αντώνης Βλαχάκης (633678901) — BISS+CRISS+CIS-COTTON+CIS-DURUM (escalation)"
  _submit_application '{"farmerId":"633678901","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_KA_6401_0012_001","declaredHa":110.00,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CRISS","CIS-COTTON"]},{"parcelId":"GR_KA_6401_0013_001","declaredHa":105.00,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CIS-COTTON"]},{"parcelId":"GR_KA_6401_0014_001","declaredHa":100.00,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CIS-COTTON"]},{"parcelId":"GR_KA_6401_0015_001","declaredHa":90.00,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CIS-COTTON"]},{"parcelId":"GR_KA_6401_0016_001","declaredHa":85.00,"cropCode":"DURUM_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CIS-DURUM"]}],"requestedSchemes":["BISS","CRISS","CIS-COTTON","CIS-DURUM"]}'

  # ── Αγρότης 7: Μαρία Κωνσταντίνου ──
  info "  Submitting ΕΑΕ: Μαρία Κωνσταντίνου (211789012) — BISS+CRISS+CIS-DURUM (bank failure)"
  _submit_application '{"farmerId":"211789012","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_EU_0801_0567_001","declaredHa":10.50,"cropCode":"DURUM_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CRISS","CIS-DURUM"]},{"parcelId":"GR_EU_0801_0568_001","declaredHa":9.80,"cropCode":"CORN","landUseType":"AC","eligibleSchemes":["BISS","CRISS"]},{"parcelId":"GR_EU_0801_0569_001","declaredHa":8.00,"cropCode":"OLIVE","landUseType":"PC","eligibleSchemes":["BISS"]}],"requestedSchemes":["BISS","CRISS","CIS-DURUM"]}'

  info ""
  info "✓ Όλες οι ΕΑΕ αιτήσεις υποβλήθηκαν μέσω API."
}

_submit_application() {
  local app_json=$1
  info "  Registering application via REST API..."
  local res
  res=$(api_curl -X POST -H "Content-Type: application/json" -d "${app_json}" "${BACKEND_URL}/api/admin/seed/application")
  echo "  Response: ${res}"
}

# =============================================================================
# 5. STATUS QUERIES
# =============================================================================
seed_status() {
  check_backend
  section "Κατάσταση αγροτών (μέσω REST API)"
  api_curl "${BACKEND_URL}/api/admin/overview" | python3 -m json.tool || echo "(failed to fetch overview)"
}

query_farmer() {
  check_backend
  local afm=$1
  echo "─── Farmer ${afm} ───"
  echo "[Farmer profile]"
  api_curl "${BACKEND_URL}/api/farmers/${afm}" | python3 -m json.tool || echo "(not found)"
  echo "[Entitlement summary]"
  api_curl "${BACKEND_URL}/api/entitlements/${afm}" | python3 -m json.tool || echo "(not found)"
}

# =============================================================================
# DISPATCH
# =============================================================================
case "${1:-help}" in
  all)
    seed_policy
    seed_farmers
    seed_taxisnet
    seed_entitlement_requests
    seed_subsidy_applications
    ;;
  policy)
    seed_policy
    ;;
  farmers)
    seed_farmers
    ;;
  taxisnet)
    seed_taxisnet
    ;;
  entitlements)
    seed_entitlement_requests
    ;;
  applications)
    seed_subsidy_applications
    ;;
  status)
    seed_status
    ;;
  farmer)
    [ -z "${2:-}" ] && { error "Usage: seed-backends.sh farmer <afm>"; exit 1; }
    query_farmer "${2}"
    ;;
  help|*)
    echo ""
    echo "  Χρήση: seed-backends.sh <command>"
    echo ""
    echo "  Εντολές:"
    echo "    all           Policy + Farmers + Taxisnet + Entitlement Requests + ΕΑΕ Applications"
    echo "    policy        Μόνο CAP-2026-v1 policy (via Backend API)"
    echo "    farmers       Εγγραφή 7 αγροτών (CA + Backend API)"
    echo "    taxisnet      Δημιουργία Taxisnet λογαριασμών (ΑΦΜ + κωδικός, bcrypt @ AADE)"
    echo "    entitlements  Υποβολή αιτημάτων δικαιωμάτων ΚΑΠ 2023-2027 (via Backend API)"
    echo "    applications  Υποβολή ΕΑΕ αιτήσεων 2026 (via Backend API)"
    echo "    status        Query κατάσταση κάθε αγρότη μέσω API"
    echo "    farmer <afm>  Query ένα συγκεκριμένο αγρότη μέσω API"
    echo ""
    ;;
esac
