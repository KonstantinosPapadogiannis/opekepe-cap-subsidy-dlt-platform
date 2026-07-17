#!/usr/bin/env bash
# =============================================================================
# gen-external.sh — bulk-provision the per-org EXTERNAL registries for the SAME
# citizens that gen-citizens.sh created in AADE, so any of them can drive the real
# entitlement/ΕΑΕ chaincode flows end-to-end. (Shell port of gen-external.py.)
# =============================================================================
# gen-citizens.sh (seed-all.sh step 2) populates AADE's *identity + fiscal* layer
# (tax_records + taxisnet_accounts). But a full chaincode run also reads each
# authority's OWN sovereign registry:
#
#   • Regional (Περιφέρεια)  — land_holdings / land_parcels  (κτηματολόγιο)
#   • OPEKEPE  (ΛΠΙΣ)        — lpis_holdings                 (εθνικό cross-check)
#   • Bank                   — bank_accounts                 (core banking)
#   • Ministry (Υπουργείο)   — national_reserve              (Εθνικό Απόθεμα)
#
# It REUSES gen-citizens.sh's deterministic generator (same --seed → exact same ΑΦΜ
# set) and, for each citizen, provisions a matching land holding, the national ΛΠΙΣ
# figures that confirm it (0-diff → no penalty), and a working bank account. It also
# configures the single global National Reserve once.
#
# It calls each authority's own admin API (NOT the browser, NOT raw SQL):
#   Regional  POST {regional}/api/admin/registry        body = LandRecord
#   OPEKEPE   POST {opekepe}/api/admin/lpis-registry     body = LPISRecord
#   Bank      POST {bank}/api/admin/registry             body = BankAccount
#   Ministry  POST {ministry}/api/admin/reserve          body = ReserveConfig
#
# Each authority trusts its OWN Keycloak realm, so the caller (seed-all.sh) mints one
# token per realm and passes them in as REGIONAL_TOKEN / OPEKEPE_TOKEN / BANK_TOKEN /
# MINISTRY_TOKEN. A target whose URL is empty is skipped (its backend is down). Every
# endpoint upserts, so re-running with the same seed is idempotent.
# =============================================================================
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Reuse the citizen generator + RNG helpers + http_post (like Python's importlib).
# shellcheck source=gen-citizens.sh
source "${HERE}/gen-citizens.sh"

# ─── Reference data for the external registries ───────────────────────────────
REGIONS=( LA KI TR SE DR KA IO HE ME AC EU PE FL GR RO )
LAND_CATEGORIES=( ARABLE_RAINFED ARABLE_IRRIGATED PERMANENT_CROP PASTURE )
BANKS=( "Εθνική Τράπεζα|ETHNGRAA" "Τράπεζα Πειραιώς|PIRBGRAA" "Alpha Bank|CRBAGRAA" "Eurobank|ERBKGRAA" )

# make_iban → IBAN_OUT: a structurally valid Greek IBAN (GR + 25 digits = 27 chars).
make_iban() {
  local s="GR" i
  for ((i=0; i<25; i++)); do rng_int 0 9; s="${s}${RNG_OUT}"; done
  IBAN_OUT=$s
}

gen_external_main() {
  local count=100 seed=20260715 kap="2023-2027"
  local regional="" opekepe="" bank="" ministry=""
  while (( $# )); do
    case "$1" in
      --count)        count=$2; shift 2 ;;
      --seed)         seed=$2; shift 2 ;;
      --kap-period)   kap=$2; shift 2 ;;
      --regional-url) regional=${2%/}; shift 2 ;;
      --opekepe-url)  opekepe=${2%/}; shift 2 ;;
      --bank-url)     bank=${2%/}; shift 2 ;;
      --ministry-url) ministry=${2%/}; shift 2 ;;
      *) echo "gen-external.sh: unknown arg '$1'" >&2; return 2 ;;
    esac
  done
  local reg_tok="${REGIONAL_TOKEN:-}" lpis_tok="${OPEKEPE_TOKEN:-}"
  local bank_tok="${BANK_TOKEN:-}" min_tok="${MINISTRY_TOKEN:-}"

  local tmp; tmp=$(mktemp); generate_citizens "$count" "$seed" > "$tmp"
  local total; total=$(wc -l < "$tmp")

  # ── Ministry National Reserve (global, once) — capacity generous enough for
  # every seeded farmer; reset the consumed counter so a re-run starts clean. ──
  if [[ -n $ministry ]]; then
    local cap=$(( total * 20 )); (( cap < 10000 )) && cap=10000
    http_post "${ministry}/api/admin/reserve" "$min_tok" \
      "$(printf '{"kapPeriod":"%s","capacity":%s,"entitlementValue":350.0,"bonusRate":0.25,"resetConsumed":true}' "$kap" "$cap")"
    if [[ $HTTP_CODE == 200 ]]; then
      echo "  ✓ Ministry national reserve [${kap}] capacity=${cap} (${HTTP_CODE})" >&2
    else
      echo "  ✗ Ministry national reserve [${kap}] capacity=${cap} (${HTTP_CODE})" >&2
      echo "      ${HTTP_BODY:0:160}" >&2
    fi
  fi

  local regional_ok=0 regional_fail=0 lpis_ok=0 lpis_fail=0 bank_ok=0 bank_fail=0
  # send NAME URL TOKEN PATH JSON AFM → bumps the NAME_ok/NAME_fail counters (via
  # nameref into this function's locals — bash dynamic scope makes them visible).
  send() {
    local name=$1 url=$2 token=$3 path=$4 json=$5 afm=$6
    [[ -n $url ]] || return 0
    local -n _ok="${name}_ok" _fail="${name}_fail"
    http_post "${url}${path}" "$token" "$json"
    if [[ $HTTP_CODE == 200 ]]; then
      _ok=$(( _ok + 1 ))
    else
      _fail=$(( _fail + 1 ))
      echo "  ${afm} ${name} FAIL (${HTTP_CODE}): ${HTTP_BODY:0:120}" >&2
    fi
  }

  local i=0 afm fullName category ha parcels reg block plot parcel_id land_cat schemes bank_entry bank_name swift young diff
  # From the citizen record we only need afm(1), fullName(2), category(5). Same US
  # (0x1f) separator as generate_citizens — non-whitespace, so empty fields (e.g.
  # rejectionCode) are preserved and columns never shift.
  while IFS=$'\x1f' read -r afm fullName _ _ category _; do
    i=$(( i + 1 ))
    # Deterministic per-farmer data, seeded by the ΑΦΜ itself (stable, order-free).
    # Discard the LCG's first few low-entropy outputs after a small seed.
    rng_seed "$afm"; rng_step; rng_step; rng_step
    [[ $category == YOUNG ]] && young=1 || young=0

    if (( young )); then rng_uniform 4 25; else rng_uniform 8 60; fi
    ha=$RNG_UNIFORM
    if (( ${ha%%.*} < 12 )); then parcels=1; else rng_int 2 4; parcels=$RNG_OUT; fi
    rng_choice REGIONS; reg=$RNG_CHOICE
    rng_int 1000 9999; block=$RNG_OUT
    rng_int 1 999; plot=$RNG_OUT
    parcel_id=$(printf 'GR_%s_%04d_%04d_001' "$reg" "$block" "$plot")
    rng_choice LAND_CATEGORIES; land_cat=$RNG_CHOICE
    if rng_chance 700; then schemes='["BISS","CRISS"]'; else schemes='["BISS"]'; fi
    rng_choice BANKS; bank_entry=$RNG_CHOICE; bank_name=${bank_entry%%|*}; swift=${bank_entry##*|}
    make_iban
    diff=0

    # SHOWCASE farmers: override the RNG-derived land profile with the fixed values
    # from the SHOWCASE_FARMERS table (sourced from gen-citizens.sh) so each one
    # demonstrates its scenario — large holding (escalation), specific schemes
    # (eco/coupled/young), or a ΛΠΙΣ hectare discrepancy (penalty/excluded).
    if [[ -n "${SHOWCASE_FARMERS[$afm]:-}" ]]; then
      IFS='|' read -r _ _ _ _ _ _ ha parcels schemes diff land_cat _ <<< "${SHOWCASE_FARMERS[$afm]}"
    fi

    send regional "$regional" "$reg_tok" "/api/admin/registry" \
      "$(printf '{"afm":"%s","eligibleHa":%s,"declaredHa":%s,"validatedHa":%s,"diffPct":%s,"landCategory":"%s","schemes":%s,"parcelId":"%s"}' \
        "$afm" "$ha" "$ha" "$ha" "$diff" "$land_cat" "$schemes" "$parcel_id")" "$afm"
    send lpis "$opekepe" "$lpis_tok" "/api/admin/lpis-registry" \
      "$(printf '{"afm":"%s","officialHa":%s,"parcelCount":%s,"diffPct":%s}' "$afm" "$ha" "$parcels" "$diff")" "$afm"
    send bank "$bank" "$bank_tok" "/api/admin/registry" \
      "$(printf '{"afm":"%s","iban":"%s","bankName":"%s","swift":"%s","accountHolder":"%s","success":true,"bankReference":"PROV-%s"}' \
        "$afm" "$IBAN_OUT" "$bank_name" "$swift" "$fullName" "$afm")" "$afm"

    if (( i % 20 == 0 || i == total )); then echo "  … provisioned ${i}/${total}" >&2; fi
  done < "$tmp"
  rm -f "$tmp"

  echo "" >&2
  local any_fail=0 name
  for name in regional lpis bank; do
    local -n _ok="${name}_ok" _fail="${name}_fail"
    if (( _ok || _fail )); then
      echo "✓ ${name}: ok=${_ok} fail=${_fail}" >&2
      (( _fail )) && any_fail=1
    fi
  done
  (( any_fail == 0 ))
}

if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
  gen_external_main "$@"
fi
