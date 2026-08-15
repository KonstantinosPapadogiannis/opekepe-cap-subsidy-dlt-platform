#!/usr/bin/env bash
# The reference-data arrays below (REGIONS, LAND_CATEGORIES, BANKS, …) are consumed
# via indirect/nameref expansion, and the positional `read -r a b c …` loops must
# name trailing fields they don't use — both are invisible to SC2034's heuristic.
# shellcheck disable=SC2034
# =============================================================================
# registries.sh — bulk-provision the per-org EXTERNAL registries for the SAME
# citizens that citizens.sh created in AADE, so any of them can drive the real
# entitlement/ΕΑΕ chaincode flows end-to-end.
# =============================================================================
# citizens.sh populates the ΑΑΔΕ's *identity + fiscal* layer
# (tax_records + taxisnet_accounts). But a full chaincode run also reads each
# authority's OWN sovereign registry:
#
#   • Regional (Περιφέρεια)  — land_holdings / land_parcels  (κτηματολόγιο)
#   • OPEKEPE  (ΛΠΙΣ)        — lpis_holdings                 (εθνικό cross-check)
#   • Bank                   — bank_accounts                 (core banking)
#   • Ministry (Υπουργείο)   — national_reserve              (Εθνικό Απόθεμα)
#
# It REUSES citizens.sh's deterministic generator (same --seed → exact same ΑΦΜ
# set) and, for each citizen, provisions a matching land holding, the national ΛΠΙΣ
# figures that confirm it (0-diff → no penalty), and a working bank account. It also
# configures the single global National Reserve once.
#
# It calls each authority's own admin API (NOT the browser, NOT raw SQL):
# Those paths are the CONNECTORS' staff APIs. Set REGIONAL_PATH / LPIS_PATH /
# BANK_PATH / MINISTRY_PATH to the registries' own /v1 routes to load them
# DIRECTLY, with no connector and no Fabric — bootstrap phase 1 does exactly that,
# because a cadastre and a core banking system exist before any consortium does.
#
#   Regional  POST {regional}/api/admin/registry        body = LandRecord
#   OPEKEPE   POST {opekepe}/api/admin/lpis-registry     body = LPISRecord
#   Bank      POST {bank}/api/admin/registry             body = BankAccount
#   Ministry  POST {ministry}/api/admin/reserve          body = ReserveConfig
#
# Each authority validates its own service token, so the caller (steps/external.sh) supplies one
# token per realm and passes them in as REGIONAL_TOKEN / OPEKEPE_TOKEN / BANK_TOKEN /
# MINISTRY_TOKEN. A target whose URL is empty is skipped (its backend is down). Every
# endpoint upserts, so re-running with the same seed is idempotent.
# =============================================================================
set -euo pipefail

# Dot decimal separator for awk/printf regardless of host locale (see citizens.sh);
# this script also formats floats (e.g. the %.4f diff below). citizens.sh exports
# the same, but set it here too so this generator is correct even if sourced differently.
export LC_NUMERIC=C

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Reuse the citizen generator + RNG helpers + http_post (like Python's importlib).
# shellcheck source=citizens.sh
source "${HERE}/citizens.sh"

# ─── Reference data for the external registries ───────────────────────────────
REGIONS=( LA KI TR SE DR KA IO HE ME AC EU PE FL GR RO )
LAND_CATEGORIES=( ARABLE_RAINFED ARABLE_IRRIGATED PERMANENT_CROP PASTURE )
BANKS=( "Εθνική Τράπεζα|ETHNGRAA" "Τράπεζα Πειραιώς|PIRBGRAA" "Alpha Bank|CRBAGRAA" "Eurobank|ERBKGRAA" )

# make_iban → IBAN_OUT: a Greek IBAN (GR + 2 check digits + 3-digit bank code +
# 4-digit branch code + 16-digit account = 27 chars) with a REAL ISO 7064
# MOD-97-10 check-digit computation, not just 25 random-looking digits — the
# same algorithm any real IBAN validator runs, so this now actually passes one.
make_iban() {
  local bank branch account bban num rem=0 i d check
  rng_int 100 999; bank=$RNG_OUT
  rng_int 1000 9999; branch=$RNG_OUT
  account=""
  for ((i=0; i<16; i++)); do rng_int 0 9; account="${account}${RNG_OUT}"; done
  bban="${bank}${branch}${account}"
  # Move "GR00" to the end, letters→numbers (G=16, R=27), check digits→"00":
  # numeric string = BBAN + "1627" + "00"; remainder computed digit-by-digit so
  # no bignum is needed (each step is an equivalent mod-97 reduction).
  num="${bban}162700"
  for ((i=0; i<${#num}; i++)); do
    d=${num:i:1}
    rem=$(( (rem * 10 + d) % 97 ))
  done
  check=$(( 98 - rem ))
  IBAN_OUT=$(printf 'GR%02d%s' "$check" "$bban")
}

gen_external_main() {
  local count=100 seed=20260715 kap="2023-2027" scenarios=""
  local regional="" opekepe="" bank="" ministry=""
  while (( $# )); do
    case "$1" in
      --count)          count=$2; shift 2 ;;
      --seed)           seed=$2; shift 2 ;;
      --kap-period)     kap=$2; shift 2 ;;
      --regional-url)   regional=${2%/}; shift 2 ;;
      --opekepe-url)    opekepe=${2%/}; shift 2 ;;
      --bank-url)       bank=${2%/}; shift 2 ;;
      --ministry-url)   ministry=${2%/}; shift 2 ;;
      --scenarios-file) scenarios=$2; shift 2 ;;
      *) echo "registries.sh: unknown arg '$1'" >&2; return 2 ;;
    esac
  done
  local reg_tok="${REGIONAL_TOKEN:-}" lpis_tok="${OPEKEPE_TOKEN:-}"
  local bank_tok="${BANK_TOKEN:-}" min_tok="${MINISTRY_TOKEN:-}"

  local tmp; tmp=$(mktemp); generate_citizens "$count" "$seed" > "$tmp"
  local total; total=$(wc -l < "$tmp")

  # ── Companion doc: what to TYPE in SubsidyForm.tsx per showcase farmer ────────
  # declaredHa is farmer-typed at live ΕΑΕ-submission time — it is NEVER read from
  # any seeded registry — so this file is the only place the intended diffPct
  # actually becomes reachable/testable by a human.
  if [[ -n $scenarios ]]; then
    {
      echo "# ─────────────────────────────────────────────────────────────────────"
      echo "# SHOWCASE scenario farmers — generated by deploy/gen (DEV ONLY)"
      echo "# ΜΗΝ το κάνετε commit. Κάθε αγρότης δείχνει ΕΝΑ συγκεκριμένο use-case."
      echo "# Login farmer-portal: http://localhost:8181  (ΑΦΜ + κωδικός Taxisnet)"
      echo "#"
      echo "# officialHa = η αλήθεια στο ΛΠΙΣ (καθορίζει eligibleHa + δικαιώματα)."
      echo "# declaredHa = ό,τι πρέπει να ΠΛΗΚΤΡΟΛΟΓΗΣΕΙ ο ελεγκτής ως δηλωθέντα"
      echo "#              εκτάρια στη φόρμα ΕΑΕ (SubsidyForm.tsx) ώστε να προκύψει η"
      echo "#              στοχευμένη απόκλιση % (== officialHa όταν δεν υπάρχει σκόπιμη"
      echo "#              απόκλιση). Τα σχήματα (schemes) πρέπει επίσης να επιλεγούν ως"
      echo "#              checkboxes χειροκίνητα στη φόρμα — δεν seed-άρονται μόνα τους."
      echo "# count: ${#SHOWCASE_ORDER[@]}"
      echo "#"
      printf '# %-11s %-14s %-24s %-20s %10s %10s %-14s %-30s %s\n' \
        "ΑΦΜ" "ΚΩΔΙΚΟΣ" "ΟΝΟΜΑ" "SCENARIO" "officialHa" "declaredHa" "TAX" "SCHEMES" "ΠΕΡΙΓΡΑΦΗ"
    } > "$scenarios"
    local sc_afm sc_tag sc_name sc_pass sc_cat sc_ok sc_debt sc_birth sc_ha sc_declha sc_p sc_sch sc_lc sc_desc sc_tax
    for sc_afm in "${SHOWCASE_ORDER[@]}"; do
      IFS='|' read -r sc_tag sc_name sc_pass sc_cat sc_ok sc_debt sc_birth sc_ha sc_declha sc_p sc_sch sc_lc sc_desc \
        <<< "${SHOWCASE_FARMERS[$sc_afm]}"
      sc_tax="compliant"; [[ $sc_ok == false ]] && sc_tax="NON-COMPLIANT"
      printf '%-13s %-14s %-24s %-20s %10s %10s %-14s %-30s %s\n' \
        "$sc_afm" "$sc_pass" "$sc_name" "$sc_tag" "$sc_ha" "$sc_declha" "$sc_tax" "$sc_sch" "$sc_desc" >> "$scenarios"
    done
    echo "  ✓ Showcase scenarios (${#SHOWCASE_ORDER[@]}) → ${scenarios}" >&2
  fi

  # ── Ministry National Reserve (global, once) — capacity generous enough for
  # every seeded farmer; reset the consumed counter so a re-run starts clean. ──
  if [[ -n $ministry ]]; then
    local cap=$(( total * 20 )); (( cap < 10000 )) && cap=10000
    http_post "${ministry}${MINISTRY_PATH:-/api/admin/reserve}" "$min_tok" \
      "$(printf '{"kapPeriod":"%s","capacity":%s,"entitlementValue":210.0,"bonusRate":0.25,"resetConsumed":true}' "$kap" "$cap")"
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

  local i=0 afm fullName category ha declha parcels reg block plot parcel_id land_cat schemes bank_entry bank_name swift young diff bankref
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
    # Core-banking-style reference (SWIFT prefix + zero-padded numeric serial),
    # not the literal "PROV-{ΑΦΜ}" placeholder that gave away the seed origin.
    bankref=$(printf '%s%010d' "${swift:0:4}" $(( (10#${afm}) % 10000000000 )))
    declha=$ha
    diff=0

    # SHOWCASE farmers: override the RNG-derived land profile with the fixed values
    # from the SHOWCASE_FARMERS table (sourced from citizens.sh) so each one
    # demonstrates its scenario — large holding (escalation), specific schemes
    # (eco/coupled/young), or a ΛΠΙΣ hectare discrepancy (penalty/excluded).
    # ha = LPIS ground truth (officialHa); declha = what the tester must type as
    # declared hectares in SubsidyForm.tsx to realize the scenario's target diffPct
    # (they differ only for the penalty/exclusion/escalation-under buckets).
    if [[ -n "${SHOWCASE_FARMERS[$afm]:-}" ]]; then
      IFS='|' read -r _ _ _ _ _ _ _ ha declha parcels schemes land_cat _ <<< "${SHOWCASE_FARMERS[$afm]}"
      diff=$(awk -v a="$ha" -v b="$declha" 'BEGIN{ printf "%.4f", (a>0)?(b-a)/a:0 }')
    fi

    send regional "$regional" "$reg_tok" "${REGIONAL_PATH:-/api/admin/registry}" \
      "$(printf '{"afm":"%s","eligibleHa":%s,"declaredHa":%s,"validatedHa":%s,"diffPct":%s,"landCategory":"%s","schemes":%s,"parcelId":"%s","parcelCount":%s,"region":"%s"}' \
        "$afm" "$ha" "$declha" "$ha" "$diff" "$land_cat" "$schemes" "$parcel_id" "$parcels" "$reg")" "$afm"
    send lpis "$opekepe" "$lpis_tok" "${LPIS_PATH:-/api/admin/lpis-registry}" \
      "$(printf '{"afm":"%s","officialHa":%s,"parcelCount":%s,"diffPct":%s}' "$afm" "$ha" "$parcels" "$diff")" "$afm"
    send bank "$bank" "$bank_tok" "${BANK_PATH:-/api/admin/registry}" \
      "$(printf '{"afm":"%s","iban":"%s","bankName":"%s","swift":"%s","accountHolder":"%s","success":true,"bankReference":"%s"}' \
        "$afm" "$IBAN_OUT" "$bank_name" "$swift" "$fullName" "$bankref")" "$afm"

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
