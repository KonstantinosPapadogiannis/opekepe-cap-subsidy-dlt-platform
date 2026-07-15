#!/usr/bin/env bash
# =============================================================================
# show-farmer.sh <afm> — one-shot inspector: dump EVERYTHING a seed produced for
# one farmer, across every authority's own registry, plus the on-chain result.
# =============================================================================
# The seeds write to each org's SOVEREIGN database (no single place holds it all),
# so this fans a read-out to each. Read-only. Requires the DBs up (run-backends.sh).
#
#   ./show-farmer.sh 355408381
# =============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

AFM="${1:-}"
[[ "${AFM}" =~ ^[0-9]+$ ]] || { echo "usage: show-farmer.sh <afm>"; exit 1; }

dc_db() {
  local org="$1"; shift
  docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" \
    --env-file "${DEPLOY_DIR}/versions.env" --env-file "${DEPLOY_DIR}/env/dev/${org}.env" \
    -f "${DEPLOY_DIR}/compose/${org}/database.yaml" "$@" 2>/dev/null
}
q() { local org="$1" db="$2" sql="$3"; dc_db "${org}" exec -T db psql -U opekepe -d "${db}" -c "${sql}" || echo "  (DB down/empty: ${org})"; }

echo "════════════════════════ ΑΦΜ ${AFM} ════════════════════════"

# 1) Credentials (Taxisnet login) — from the git-ignored file seed-citizens wrote.
CREDS="${DEPLOY_DIR}/.taxisnet-citizens"
echo "── Taxisnet login (.taxisnet-citizens) ──"
grep -E "^${AFM}\b" "${CREDS}" 2>/dev/null || echo "  (δεν βρέθηκε — bulk πολίτης; τρέξε seed-citizens.sh)"

echo; echo "── ΑΑΔΕ · Φορολογικό Μητρώο (tax_records) ──"
q aade aade "select afm,tax_compliant,confirmed_category,insurance_active,rejection_code,annual_income,debt_amount,tax_office from tax_records where afm='${AFM}';"

echo "── Περιφέρεια · Κτηματολόγιο (land_holdings / land_parcels) ──"
q regional regional "select view,eligible_ha,declared_ha,validated_ha,parcel_count,source from land_holdings where afm='${AFM}';"
q regional regional "select view,parcel_id,eligible_ha,land_category from land_parcels where afm='${AFM}';"

echo "── ΟΠΕΚΕΠΕ · Εθνικό ΛΠΙΣ (lpis_holdings) ──"
q opekepe opekepe "select view,official_ha,parcel_count,diff_pct from lpis_holdings where afm='${AFM}';"

echo "── Τράπεζα · Core Banking (bank_accounts) ──"
q bank bank "select iban,bank_name,swift,success,bank_reference from bank_accounts where afm='${AFM}';"

echo "── Υπουργείο · Εθνικό Απόθεμα (national_reserve, global) ──"
q ministry ministry "select kap_period,capacity,consumed,entitlement_value,bonus_rate from national_reserve;"

# 2) On-chain result (only after a flow has run). The read API is authenticated,
#    so for the ledger view use the portal (:8181 → «Δικαιώματά μου») or:
#       ./seed-backends.sh farmer ${AFM}      # mints a token, prints farmer + entitlements
echo "── On-chain (blockchain) ──"
echo "  Portal:8181 → «Δικαιώματά μου»  ·  ή:  ./scripts/seed-backends.sh farmer ${AFM}"
echo "════════════════════════════════════════════════════════════"
