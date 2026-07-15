#!/usr/bin/env bash
# =============================================================================
# seed-registries.sh — bulk-provision the per-org EXTERNAL registries (land,
# ΛΠΙΣ, bank, national reserve) for the same N deterministic citizens that
# seed-citizens.sh created in AADE.
# =============================================================================
# seed-citizens.sh seeds AADE's identity + fiscal layer. This companion seeds
# every OTHER authority's own sovereign registry so any of those citizens can
# drive the FULL entitlement/ΕΑΕ chaincode flow (which reads Regional land, the
# national ΛΠΙΣ cross-check, the Ministry reserve and the paying bank):
#
#   Regional  → land_holdings / land_parcels   (κτηματολόγιο περιφέρειας)
#   OPEKEPE   → lpis_holdings                   (εθνικό ΛΠΙΣ, 0-diff cross-check)
#   Bank      → bank_accounts                   (working account)
#   Ministry  → national_reserve                (Εθνικό Απόθεμα, global budget)
#
#   ./seed-registries.sh            # 100 citizens (matches seed-citizens default)
#   ./seed-registries.sh 250        # a specific count
#
# Uses the SAME --seed as gen-citizens.py, so ΑΦΜ line up exactly. Writes via each
# authority's own admin API (a token per realm), NOT raw SQL. Idempotent (upsert).
# Run AFTER seed-citizens.sh, with the network + all backends up (run-backends.sh).
# =============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
source "${DEPLOY_DIR}/lib/utils.sh"
source "${DEPLOY_DIR}/lib/keycloak.sh"

COUNT="${1:-100}"
KAP_PERIOD="${KAP_PERIOD:-2023-2027}"

REGIONAL_BACKEND_URL="${REGIONAL_BACKEND_URL:-http://localhost:8092}"
OPEKEPE_BACKEND_URL="${OPEKEPE_BACKEND_URL:-http://localhost:8090}"
MINISTRY_BACKEND_URL="${MINISTRY_BACKEND_URL:-http://localhost:8093}"
BANK_BACKEND_URL="${BANK_BACKEND_URL:-http://localhost:8094}"

if ! [[ "${COUNT}" =~ ^[0-9]+$ ]] || (( COUNT < 1 )); then
  die "Μη έγκυρο πλήθος: '${COUNT}' (δώστε θετικό ακέραιο)."
fi

section "Seeding external registries (γη · ΛΠΙΣ · τράπεζα · Εθνικό Απόθεμα) για ${COUNT} πολίτες"

# up <name> <url> — returns 0 and echoes the url if /health answers, else warns
# and echoes empty (so the generator skips that target).
up() {
  local name="$1" url="$2"
  if curl -s --connect-timeout 3 "${url}/health" >/dev/null 2>&1; then
    echo "${url}"
  else
    warn "  ${name} backend δεν απαντά στο ${url} — θα παραλειφθεί." >&2
    echo ""
  fi
}

REGIONAL_URL="$(up Regional "${REGIONAL_BACKEND_URL}")"
OPEKEPE_URL="$(up 'OPEKEPE (ΛΠΙΣ)' "${OPEKEPE_BACKEND_URL}")"
MINISTRY_URL="$(up Ministry "${MINISTRY_BACKEND_URL}")"
BANK_URL="$(up Bank "${BANK_BACKEND_URL}")"

if [[ -z "${REGIONAL_URL}${OPEKEPE_URL}${MINISTRY_URL}${BANK_URL}" ]]; then
  die "Κανένα external backend δεν τρέχει — τρέξε πρώτα ./scripts/run-backends.sh"
fi

# mint_token <realm> <client> <user> <pass> — retry a few times; echo the token.
mint_token() {
  local realm="$1" client="$2" user="$3" pass="$4" tok=""
  for _ in 1 2 3; do
    tok="$(keycloak_token "${realm}" "${client}" "${user}" "${pass}" 2>/dev/null || true)"
    [[ -n "${tok}" ]] && break
    sleep 2
  done
  echo "${tok}"
}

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
python3 "${SCRIPT_DIR}/gen-external.py" \
  --count "${COUNT}" \
  --kap-period "${KAP_PERIOD}" \
  --regional-url "${REGIONAL_URL}" \
  --opekepe-url "${OPEKEPE_URL}" \
  --bank-url "${BANK_URL}" \
  --ministry-url "${MINISTRY_URL}"
rc=$?

info ""
info "  Τα external registries γεμίστηκαν. Οι ίδιοι πολίτες (seed-citizens.sh)"
info "  μπορούν πλέον να τρέξουν πλήρη ροή δικαιωμάτων/ΕΑΕ end-to-end."
exit "${rc}"
