#!/usr/bin/env bash
# =============================================================================
# seed-citizens.sh — bulk-seed many pre-existing Taxisnet citizens into AADE.
# =============================================================================
# In real life farmers ALREADY hold an ΑΦΜ + Taxisnet credentials — AADE issued
# them, OPEKEPE does not. This populates AADE's own registries (tax_records +
# taxisnet_accounts) with N such citizens so they can log into the Taxisnet mock
# (:8182) with ΑΦΜ + password and then drive the REAL OPEKEPE onboarding
# themselves: registration → one-time secret email → wallet enrolment.
#
#   ./seed-citizens.sh            # 100 citizens (default)
#   ./seed-citizens.sh 250        # a specific count
#
# Idempotent: the generator is deterministic and both AADE endpoints upsert, so
# re-running yields the same citizens. Plaintext passwords are written to the
# git-ignored deploy/.taxisnet-citizens file (login with those at :8182).
# =============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
source "${DEPLOY_DIR}/lib/utils.sh"
source "${DEPLOY_DIR}/lib/keycloak.sh"

COUNT="${1:-100}"
AADE_BACKEND_URL="${AADE_BACKEND_URL:-http://localhost:8091}"
CREDS_FILE="${TAXISNET_CITIZENS_FILE:-${DEPLOY_DIR}/.taxisnet-citizens}"

if ! [[ "${COUNT}" =~ ^[0-9]+$ ]] || (( COUNT < 1 )); then
  die "Μη έγκυρο πλήθος: '${COUNT}' (δώστε θετικό ακέραιο)."
fi

section "Seeding ${COUNT} Taxisnet citizens (ΑΦΜ + κωδικός · tax record · AADE)"

# AADE backend must be up — it owns the taxisnet_accounts + tax_records tables.
if ! curl -s --connect-timeout 3 "${AADE_BACKEND_URL}/health" >/dev/null; then
  die "AADE backend δεν απαντά στο ${AADE_BACKEND_URL} — τρέξε πρώτα ./scripts/run-backends.sh"
fi

# The provision/registry endpoints trust the *aade* realm (realm-per-org). Mint a
# token there with the aade-portal client + admin/aade2026 staff account.
info "  Έκδοση Keycloak token (realm 'aade')…"
TOKEN=""
for _ in 1 2 3; do
  TOKEN="$(keycloak_token aade aade-portal admin aade2026 2>/dev/null || true)"
  [[ -n "${TOKEN}" ]] && break
  sleep 2
done
[[ -n "${TOKEN}" ]] || die "Αποτυχία Keycloak token (aade). Είναι το Keycloak seeded/up;"
ok "  token OK."

AADE_TOKEN="${TOKEN}" python3 "${SCRIPT_DIR}/gen-citizens.py" \
  --count "${COUNT}" \
  --aade-url "${AADE_BACKEND_URL}" \
  --creds-file "${CREDS_FILE}"
rc=$?

if [[ -f "${CREDS_FILE}" ]]; then
  chmod 600 "${CREDS_FILE}"
  info ""
  info "  Κωδικοί πολιτών (git-ignored): ${CREDS_FILE}"
  info "  Login: http://localhost:8182  (ΑΦΜ + κωδικός) → μετά εγγραφή wallet στο :8181"
fi

exit "${rc}"
