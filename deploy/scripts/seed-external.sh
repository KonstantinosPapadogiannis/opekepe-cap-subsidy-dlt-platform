#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# seed-external.sh — provision one farmer's records into the per-org external
# registries (the "quick demo button" over the same write the admin endpoints
# perform). In reality each authority maintains its own registry; this operator
# tool fans the record out to every org DB at once so a freshly-onboarded test
# ΑΦΜ can pass verification end-to-end without clicking through each portal.
#
# It writes directly to each org's Postgres via `docker compose exec`, so it does
# not need a Keycloak token. Idempotent (upsert).
#
# Usage:
#   ./seed-external.sh <afm> [--category PROFESSIONAL|YOUNG] [--non-compliant]
#
# Examples:
#   ./seed-external.sh 800999001                       # compliant PROFESSIONAL
#   ./seed-external.sh 800999002 --category YOUNG       # compliant YOUNG
#   ./seed-external.sh 800999003 --non-compliant        # fails tax screening
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

AFM="${1:-}"
[[ -z "${AFM}" || "${AFM}" == --* ]] && { echo "usage: seed-external.sh <afm> [--category PROFESSIONAL|YOUNG] [--non-compliant]"; exit 1; }
[[ "${AFM}" =~ ^[0-9]+$ ]] || { echo "error: ΑΦΜ must be digits only"; exit 1; }
shift

CATEGORY="PROFESSIONAL"
COMPLIANT="true"
REJECTION=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --category) CATEGORY="${2:?}"; shift 2 ;;
    --non-compliant) COMPLIANT="false"; REJECTION="OUTSTANDING_TAX_DEBT_OVER_5000_EUR"; shift ;;
    *) echo "unknown flag: $1"; exit 1 ;;
  esac
done

# dc_db <org> … — run a compose command against this org's external DB.
dc_db() {
  local org="$1"; shift
  docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" \
    --env-file "${DEPLOY_DIR}/versions.env" --env-file "${DEPLOY_DIR}/env/dev/${org}.env" \
    -f "${DEPLOY_DIR}/compose/${org}/database.yaml" "$@"
}

# psql_exec <org> <db> <sql> — execute SQL inside the org's DB container.
psql_exec() {
  local org="$1" db="$2" sql="$3"
  dc_db "${org}" exec -T db psql -v ON_ERROR_STOP=1 -U opekepe -d "${db}" -c "${sql}"
}

# ── AADE — tax registry ───────────────────────────────────────────────────────
if [[ -f "${DEPLOY_DIR}/compose/aade/database.yaml" ]]; then
  echo "→ AADE tax registry: ΑΦΜ ${AFM} (category=${CATEGORY}, compliant=${COMPLIANT})"
  debt="0"; [[ "${COMPLIANT}" == "false" ]] && debt="8500"
  psql_exec aade aade "
    INSERT INTO tax_records
      (afm, tax_compliant, confirmed_category, insurance_active, rejection_code,
       tax_id, annual_income, debt_amount, farmer_since_year, source)
    VALUES
      ('${AFM}', ${COMPLIANT}, '${CATEGORY}', true, '${REJECTION}',
       '${AFM}', 25000, ${debt}, 2015, 'provisioned')
    ON CONFLICT (afm) DO UPDATE SET
      tax_compliant      = EXCLUDED.tax_compliant,
      confirmed_category = EXCLUDED.confirmed_category,
      rejection_code     = EXCLUDED.rejection_code,
      debt_amount        = EXCLUDED.debt_amount,
      source             = 'provisioned',
      updated_at         = now();" \
    && echo "  ✓ aade-db upserted" || echo "  ✗ aade-db failed (is the DB up? run-backends.sh)"
fi

# ── Regional / OPEKEPE-LPIS / Bank — added as those slices land ───────────────
# (regional cadastre, national LPIS, core banking follow the same pattern)

echo "done."
