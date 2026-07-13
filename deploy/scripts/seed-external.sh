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
[[ -z "${AFM}" || "${AFM}" == --* ]] && { echo "usage: seed-external.sh <afm> [--category PROFESSIONAL|YOUNG] [--hectares N] [--non-compliant]"; exit 1; }
[[ "${AFM}" =~ ^[0-9]+$ ]] || { echo "error: ΑΦΜ must be digits only"; exit 1; }
shift

CATEGORY="PROFESSIONAL"
COMPLIANT="true"
REJECTION=""
HECTARES="10"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --category) CATEGORY="${2:?}"; shift 2 ;;
    --hectares) HECTARES="${2:?}"; shift 2 ;;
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

# ── Regional — land registry (κτηματολόγιο) ───────────────────────────────────
if [[ -f "${DEPLOY_DIR}/compose/regional/database.yaml" ]]; then
  echo "→ Regional land registry: ΑΦΜ ${AFM} (${HECTARES:-10} ha, 1 parcel)"
  HA="${HECTARES:-10}"; PARCEL="GR_XX_0000_${AFM}_001"
  psql_exec regional regional "
    INSERT INTO land_holdings (afm, view, status, eligible_ha, parcel_count, source)
      VALUES ('${AFM}', 'ENTITLEMENT', 'VERIFIED', ${HA}, 1, 'provisioned')
      ON CONFLICT (afm, view) DO UPDATE SET
        eligible_ha=EXCLUDED.eligible_ha, parcel_count=EXCLUDED.parcel_count,
        source='provisioned', updated_at=now();
    INSERT INTO land_holdings (afm, view, status, declared_ha, validated_ha, parcel_count, source)
      VALUES ('${AFM}', 'SUBSIDY', 'VERIFIED', ${HA}, ${HA}, 1, 'provisioned')
      ON CONFLICT (afm, view) DO UPDATE SET
        declared_ha=EXCLUDED.declared_ha, validated_ha=EXCLUDED.validated_ha,
        parcel_count=EXCLUDED.parcel_count, source='provisioned', updated_at=now();
    INSERT INTO land_parcels (afm, view, parcel_id, eligible_ha, land_category)
      VALUES ('${AFM}', 'ENTITLEMENT', '${PARCEL}', ${HA}, 'ARABLE_RAINFED')
      ON CONFLICT (afm, view, parcel_id) DO UPDATE SET eligible_ha=EXCLUDED.eligible_ha;
    INSERT INTO land_parcels (afm, view, parcel_id, declared_ha, validated_ha, land_category, eligible_schemes)
      VALUES ('${AFM}', 'SUBSIDY', '${PARCEL}', ${HA}, ${HA}, 'ARABLE_RAINFED', '{BISS}')
      ON CONFLICT (afm, view, parcel_id) DO UPDATE SET declared_ha=EXCLUDED.declared_ha, validated_ha=EXCLUDED.validated_ha;" \
    && echo "  ✓ regional-db upserted" || echo "  ✗ regional-db failed (is the DB up? run-backends.sh)"
fi

# ── OPEKEPE — national ΛΠΙΣ (cross-check) ─────────────────────────────────────
if [[ -f "${DEPLOY_DIR}/compose/opekepe/database.yaml" ]]; then
  echo "→ OPEKEPE national ΛΠΙΣ: ΑΦΜ ${AFM} (${HECTARES:-10} official ha)"
  HA="${HECTARES:-10}"
  psql_exec opekepe opekepe "
    INSERT INTO lpis_holdings (afm, view, status, official_ha, parcel_count, source)
      VALUES ('${AFM}', 'ENTITLEMENT', 'VERIFIED', ${HA}, 1, 'provisioned')
      ON CONFLICT (afm, view) DO UPDATE SET
        official_ha=EXCLUDED.official_ha, parcel_count=EXCLUDED.parcel_count,
        source='provisioned', updated_at=now();
    INSERT INTO lpis_holdings (afm, view, status, official_ha, parcel_count, diff_pct, source)
      VALUES ('${AFM}', 'SUBSIDY', 'VERIFIED', ${HA}, 1, 0, 'provisioned')
      ON CONFLICT (afm, view) DO UPDATE SET
        official_ha=EXCLUDED.official_ha, parcel_count=EXCLUDED.parcel_count,
        diff_pct=EXCLUDED.diff_pct, source='provisioned', updated_at=now();" \
    && echo "  ✓ opekepe-db (ΛΠΙΣ) upserted" || echo "  ✗ opekepe-db failed (is the DB up? run-backends.sh)"
fi

# ── Bank — core banking account ───────────────────────────────────────────────
if [[ -f "${DEPLOY_DIR}/compose/bank/database.yaml" ]]; then
  echo "→ Bank core banking: ΑΦΜ ${AFM} (successful account)"
  IBAN="GR1601101250000000012300695"  # valid 27-char GR IBAN (passes ValidateIBAN)
  psql_exec bank bank "
    INSERT INTO bank_accounts (afm, iban, bank_name, swift, account_holder, success, bank_reference, source)
      VALUES ('${AFM}', '${IBAN}', 'Εθνική Τράπεζα', 'ETHNGRAA', 'ΑΦΜ ${AFM}', true, 'PROV${AFM}', 'provisioned')
      ON CONFLICT (afm) DO UPDATE SET
        iban=EXCLUDED.iban, bank_name=EXCLUDED.bank_name, success=EXCLUDED.success,
        bank_reference=EXCLUDED.bank_reference, source='provisioned', updated_at=now();" \
    && echo "  ✓ bank-db upserted" || echo "  ✗ bank-db failed (is the DB up? run-backends.sh)"
fi

echo "done."
