#!/usr/bin/env bash
# =============================================================================
# gen-citizens.sh — bulk-provision realistic Greek citizens into AADE's registries.
# (Shell port of the former gen-citizens.py — pure bash + curl, no Python.)
# =============================================================================
# In real life a farmer ALREADY has an ΑΦΜ and Taxisnet credentials issued by AADE —
# they are not "created" by OPEKEPE. This tool pre-populates AADE's two sovereign
# tables so many such pre-existing citizens are ready to log in and drive the real
# onboarding themselves:
#
#   1. tax_records        — the fiscal registry (is this a real taxpayer? compliant?)
#   2. taxisnet_accounts  — the Taxisnet credential store (ΑΦΜ + bcrypt password)
#
# It calls AADE's own admin API (the same endpoints a tax-authority clerk would use):
#   POST /api/admin/registry            → upsert the tax record
#   POST /api/admin/taxisnet/provision  → create the Taxisnet login (server bcrypts)
#
# Deterministic (a fixed-seed LCG, below) so re-runs produce the SAME citizens and
# the written credentials file stays valid; both endpoints upsert → idempotent.
#
# Can be SOURCED (gen-external.sh reuses generate_citizens) or EXECUTED directly:
#   AADE_TOKEN=… ./gen-citizens.sh --count 100 --aade-url http://localhost:8091 \
#                                  --creds-file ../.taxisnet-citizens
# =============================================================================
set -euo pipefail

# ─── Deterministic PRNG (glibc-style LCG; reproducible across machines) ────────
# State is mutated IN PLACE (never in a $(...) subshell) and results are returned
# via globals RNG_OUT / RNG_UNIFORM / RNG_CHOICE so the sequence stays consistent.
RNG_STATE=0
# 10# forces base-10 so a leading-zero seed (e.g. the ΑΦΜ 090123456) is not
# mis-parsed as octal ("value too great for base").
rng_seed() { RNG_STATE=$(( 10#$1 & 0x7fffffff )); }
rng_step() { RNG_STATE=$(( (RNG_STATE * 1103515245 + 12345) & 0x7fffffff )); RNG_OUT=$RNG_STATE; }
# rng_int LO HI → RNG_OUT ∈ [LO,HI]
rng_int() { rng_step; RNG_OUT=$(( $1 + RNG_OUT % ($2 - $1 + 1) )); }
# rng_chance PERMILLE → exit-status 0 (true) with probability PERMILLE/1000
rng_chance() { rng_step; (( RNG_OUT % 1000 < $1 )); }
# rng_uniform LO HI → RNG_UNIFORM = float with 2 decimals ∈ [LO,HI]
rng_uniform() {
  rng_step
  local span=$(( ($2 - $1) * 100 + 1 )) cents
  cents=$(( $1 * 100 + RNG_OUT % span ))
  RNG_UNIFORM=$(printf '%d.%02d' $(( cents / 100 )) $(( cents % 100 )))
}
# rng_choice ARRAYNAME → RNG_CHOICE = a random element
rng_choice() { local -n _a=$1; rng_step; RNG_CHOICE=${_a[$(( RNG_OUT % ${#_a[@]} ))]}; }

# ─── Reference data (Greek display form | Greeklish helper for password/email) ──
MALE=( "Γεώργιος|Georgios" "Ιωάννης|Ioannis" "Κωνσταντίνος|Konstantinos" "Δημήτριος|Dimitrios"
       "Νικόλαος|Nikolaos" "Παναγιώτης|Panagiotis" "Βασίλειος|Vasileios" "Χρήστος|Christos"
       "Αθανάσιος|Athanasios" "Αντώνιος|Antonios" "Εμμανουήλ|Emmanouil" "Σπυρίδων|Spyridon"
       "Ευάγγελος|Evangelos" "Στέφανος|Stefanos" "Θεόδωρος|Theodoros" "Απόστολος|Apostolos"
       "Μιχαήλ|Michail" "Χαράλαμπος|Charalampos" "Ανδρέας|Andreas" "Πέτρος|Petros"
       "Σωτήριος|Sotirios" "Ηλίας|Ilias" "Αλέξανδρος|Alexandros" "Θωμάς|Thomas" "Φώτιος|Fotios" )
FEMALE=( "Μαρία|Maria" "Ελένη|Eleni" "Αικατερίνη|Aikaterini" "Βασιλική|Vasiliki" "Σοφία|Sofia"
         "Αγγελική|Angeliki" "Γεωργία|Georgia" "Δήμητρα|Dimitra" "Κωνσταντίνα|Konstantina"
         "Παναγιώτα|Panagiota" "Χριστίνα|Christina" "Ιωάννα|Ioanna" "Αναστασία|Anastasia"
         "Παρασκευή|Paraskevi" "Ευαγγελία|Evangelia" "Θεοδώρα|Theodora" "Δέσποινα|Despoina"
         "Άννα|Anna" "Ζωή|Zoi" "Χρυσούλα|Chrysoula" "Σταυρούλα|Stavroula" "Φωτεινή|Foteini"
         "Πηνελόπη|Penelopi" "Καλλιόπη|Kalliopi" "Αργυρώ|Argyro" )
# Surnames as "male form|female form" (many are the indeclinable -ου, identical for both).
SURNAMES=( "Παπαδόπουλος|Παπαδοπούλου" "Παπαδημητρίου|Παπαδημητρίου" "Οικονόμου|Οικονόμου"
           "Γεωργίου|Γεωργίου" "Βασιλείου|Βασιλείου" "Νικολάου|Νικολάου" "Αντωνίου|Αντωνίου"
           "Δημητρίου|Δημητρίου" "Κωνσταντίνου|Κωνσταντίνου" "Αθανασίου|Αθανασίου" "Παππάς|Παππά"
           "Βλάχος|Βλάχου" "Αγγελόπουλος|Αγγελοπούλου" "Δημόπουλος|Δημοπούλου"
           "Νικολόπουλος|Νικολοπούλου" "Γιαννόπουλος|Γιαννοπούλου" "Χριστόπουλος|Χριστοπούλου"
           "Θεοδωρόπουλος|Θεοδωροπούλου" "Παπανικολάου|Παπανικολάου" "Καραγιάννης|Καραγιάννη"
           "Μακρής|Μακρή" "Στεφανίδης|Στεφανίδου" "Παυλίδης|Παυλίδου" "Σαββίδης|Σαββίδου"
           "Ιωαννίδης|Ιωαννίδου" "Κωνσταντινίδης|Κωνσταντινίδου" "Χατζής|Χατζή" "Μαυρίδης|Μαυρίδου"
           "Τσιώνης|Τσιώνη" "Καρανίκας|Καρανίκα" )
TAX_OFFICES=( "ΔΟΥ Λάρισας" "ΔΟΥ Καρδίτσας" "ΔΟΥ Τρικάλων" "ΔΟΥ Βόλου" "ΔΟΥ Σερρών" "ΔΟΥ Δράμας"
              "ΔΟΥ Κιλκίς" "ΔΟΥ Κατερίνης" "ΔΟΥ Κοζάνης" "ΔΟΥ Ιωαννίνων" "ΔΟΥ Άρτας" "ΔΟΥ Αγρινίου"
              "ΔΟΥ Ηρακλείου" "ΔΟΥ Χανίων" "ΔΟΥ Ρόδου" "ΔΟΥ Λαμίας" "ΔΟΥ Ξάνθης" "ΔΟΥ Κομοτηνής"
              "ΔΟΥ Έδεσσας" "ΔΟΥ Βέροιας" )
INSURANCE_CLASSES=( "ΕΦΚΑ Αγροτών" "ΟΓΑ 1" "ΟΓΑ 2" "ΕΦΚΑ Α" "ΕΦΚΑ Β" )
REJECTION_CODES=( "OUTSTANDING_TAX_DEBT" "NON_COMPLIANT_FILING" "AFM_INACTIVE" )
PASS_SYMBOLS=( "!" "@" "#" )
# ΑΦΜ once used by the old curated seed + the manual test citizen — never reuse.
declare -A RESERVED_AFMS=( [800123456]=1 [600345678]=1 [700234567]=1 [711456789]=1
                           [722567890]=1 [633678901]=1 [211789012]=1 [090123456]=1 )

# ── Deterministic SHOWCASE farmers (special use-cases) ────────────────────────
# Beyond the ~100 random citizens (which exercise the *normal* path with varied
# hectares/schemes/compliance), these fixed farmers each demonstrate ONE specific
# scenario or subsidy scheme end-to-end. They are emitted by generate_citizens IN
# ADDITION to the random set (→ AADE tax + Taxisnet here; land/ΛΠΙΣ/bank + the
# hectares/schemes/diff overrides in gen-external.sh, which reads the SAME table).
# All reuse RESERVED ΑΦΜ so they never collide with a random citizen. Passwords are
# fixed & documented (written to the .taxisnet-citizens creds file on seed).
#
# Fields (|-delimited): fullName|password|category|compliant|debt|birth|ha|parcels|schemes|diffPct|landCategory|desc
# schemes must be a JSON array literal; diffPct feeds the ΛΠΙΣ subsidy cross-check
# (0=clean, 0.03–0.20→50% penalty, 0.20–0.50→100% penalty, >0.50→excluded/rejected).
SHOWCASE_ORDER=( 633678901 800123456 600345678 700234567 711456789 722567890 211789012 090123456 )
declare -A SHOWCASE_FARMERS=(
  [633678901]='Θεόδωρος Μεγαλογιάννης|Escalation!1970|PROFESSIONAL|true|0.00|1970|400.00|5|["BISS","CRISS"]|0|ARABLE_IRRIGATED|Escalation: ΕΑΕ 400ha×350 = €140k > €100k → Ministry co-sign'
  [800123456]='Νικόλαος Νεοαγρότης|YoungFarmer!1996|YOUNG|true|0.00|1996|35.00|3|["BISS","CRISS","CIS-YF"]|0|ARABLE_RAINFED|Young farmer: 25% top-up (CIS-YF)'
  [600345678]='Κωνσταντίνος Οφειλέτης|TaxDebt!1972|PROFESSIONAL|false|6500.00|1972|20.00|2|["BISS"]|0|ARABLE_RAINFED|Non-compliant: tax debt → rejection'
  [700234567]='Δημήτριος Διαφοράς|Penalty!1968|PROFESSIONAL|true|0.00|1968|40.00|3|["BISS","CRISS"]|0.10|ARABLE_RAINFED|Hectare diff 10% → 50% penalty'
  [711456789]='Ελένη Υπερβάσεως|Excluded!1975|PROFESSIONAL|true|0.00|1975|40.00|3|["BISS"]|0.60|ARABLE_RAINFED|Diff >50% → excluded/rejected'
  [722567890]='Σοφία Βιολογική|EcoFarm!1980|PROFESSIONAL|true|0.00|1980|30.00|3|["BISS","ECO-ORGANIC","ECO-PRECISION"]|0|PERMANENT_CROP|Eco-schemes (organic + precision)'
  [211789012]='Γεώργιος Βαμβάκης|Cotton!1965|PROFESSIONAL|true|0.00|1965|25.00|2|["BISS","CIS-COTTON"]|0|ARABLE_IRRIGATED|Coupled income support: cotton'
  [090123456]='Αθανάσιος Σιτηράς|Durum!1970|PROFESSIONAL|true|0.00|1970|30.00|3|["BISS","CIS-DURUM","ANC"]|0|ARABLE_RAINFED|Coupled: durum wheat + ANC'
)

# afm_check_digit BASE8 → CHK_OUT (Greek ΑΦΜ checksum: Σ dᵢ·2^(8-i), mod 11, mod 10)
afm_check_digit() {
  local b=$1 s=0 i d
  for ((i=0; i<8; i++)); do d=${b:i:1}; s=$(( s + d * (1 << (8 - i)) )); done
  CHK_OUT=$(( (s % 11) % 10 ))
}

# make_afm USEDVAR → AFM_OUT (valid 9-digit ΑΦΜ, unique in USEDVAR, not reserved)
make_afm() {
  local -n _used=$1
  local base i afm
  while :; do
    rng_int 1 4; base=$RNG_OUT
    for ((i=0; i<7; i++)); do rng_int 0 9; base="${base}${RNG_OUT}"; done
    afm_check_digit "$base"; afm="${base}${CHK_OUT}"
    if [[ -z ${_used[$afm]:-} && -z ${RESERVED_AFMS[$afm]:-} ]]; then
      _used[$afm]=1; AFM_OUT=$afm; return 0
    fi
  done
}

# generate_citizens COUNT SEED → emit one record per citizen to stdout, fields
# separated by US (0x1f). A NON-whitespace separator is essential: it is never
# collapsed by `read` (unlike TAB/space), so EMPTY fields (e.g. rejectionCode for
# a compliant citizen) are preserved and columns never shift. Fields, in order:
#   afm  fullName  email  password  category  birthYear  taxCompliant  rejectionCode
#   amka  annualIncome  debtAmount  farmerSinceYear  insuranceClass  taxOffice
generate_citizens() {
  local count=$1
  rng_seed "$2"
  local -A used=()
  local US=$'\x1f'
  local i=0 male fgr flat sur afm young category birth compliant rej password email
  local dd mm yy amka income debt fsince ins toff lo
  while (( i < count )); do
    i=$(( i + 1 ))
    if rng_chance 600; then male=1; else male=0; fi        # ~60% male
    if (( male )); then rng_choice MALE; else rng_choice FEMALE; fi
    fgr=${RNG_CHOICE%%|*}; flat=${RNG_CHOICE##*|}
    rng_choice SURNAMES
    if (( male )); then sur=${RNG_CHOICE%%|*}; else sur=${RNG_CHOICE##*|}; fi
    make_afm used; afm=$AFM_OUT

    if rng_chance 150; then category=YOUNG; rng_int 1988 2003; else category=PROFESSIONAL; rng_int 1956 1985; fi
    birth=$RNG_OUT
    if rng_chance 920; then compliant=true; else compliant=false; fi   # ~8% have a tax issue
    rng_choice PASS_SYMBOLS; password="${flat}${RNG_CHOICE}${birth}"   # always ≥ 8 chars
    email="${flat,,}.${afm: -4}@citizen.gov.gr"

    rng_int 1 28; dd=$RNG_OUT; rng_int 1 12; mm=$RNG_OUT; yy=$(( birth % 100 ))
    rng_int 0 99999; amka=$(printf '%02d%02d%02d%05d' "$dd" "$mm" "$yy" "$RNG_OUT")

    if [[ $compliant == true ]]; then rej=""; else rng_choice REJECTION_CODES; rej=$RNG_CHOICE; fi
    rng_uniform 8000 42000; income=$RNG_UNIFORM
    if [[ $compliant == true ]]; then debt="0.00"; else rng_uniform 500 6000; debt=$RNG_UNIFORM; fi
    lo=$(( birth + 18 > 1985 ? birth + 18 : 1985 )); rng_int "$lo" 2022; fsince=$RNG_OUT
    rng_choice INSURANCE_CLASSES; ins=$RNG_CHOICE
    rng_choice TAX_OFFICES; toff=$RNG_CHOICE

    printf "%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s\n" \
      "$afm" "$fgr $sur" "$email" "$password" "$category" "$birth" "$compliant" \
      "$rej" "$amka" "$income" "$debt" "$fsince" "$ins" "$toff"
  done

  # ── SHOWCASE farmers (fixed, deterministic; appended after the random set so they
  # never perturb the RNG sequence). Emitted in a stable order for a reproducible
  # creds file. Fields not relevant to a scenario get sane fixed defaults. ──
  local sc_afm sc_name sc_pass sc_cat sc_ok sc_debt sc_birth _ha _p _sch _diff _lc _desc
  local sc_rej sc_email sc_amka sc_ins="ΕΦΚΑ Αγροτών" sc_toff="ΔΟΥ Λάρισας"
  for sc_afm in "${SHOWCASE_ORDER[@]}"; do
    IFS='|' read -r sc_name sc_pass sc_cat sc_ok sc_debt sc_birth _ha _p _sch _diff _lc _desc \
      <<< "${SHOWCASE_FARMERS[$sc_afm]}"
    sc_rej=""; [[ $sc_ok == false ]] && sc_rej="OUTSTANDING_TAX_DEBT"
    sc_email="showcase.${sc_afm: -4}@citizen.gov.gr"
    sc_amka=$(printf '1503%02d00012345' $(( sc_birth % 100 )))
    printf "%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s\n" \
      "$sc_afm" "$sc_name" "$sc_email" "$sc_pass" "$sc_cat" "$sc_birth" "$sc_ok" \
      "$sc_rej" "$sc_amka" "90000.00" "$sc_debt" "2005" "$sc_ins" "$sc_toff"
  done
}

# ─── HTTP helper (curl → HTTP_CODE + HTTP_BODY) ───────────────────────────────
# Shared by both generators (defined here, reused by gen-external.sh via source).
http_post() {  # $1=url  $2=token  $3=json
  local out
  out=$(curl -s -m 20 -w $'\n%{http_code}' -X POST -H "Content-Type: application/json" \
        ${2:+-H "Authorization: Bearer $2"} -d "$3" "$1") || out=$'\n000'
  HTTP_CODE=${out##*$'\n'}
  HTTP_BODY=${out%$'\n'*}
}

# ─── main (only when executed directly, not when sourced) ─────────────────────
gen_citizens_main() {
  local count=100 seed=20260715 aade="http://localhost:8091" creds=""
  while (( $# )); do
    case "$1" in
      --count)      count=$2; shift 2 ;;
      --seed)       seed=$2; shift 2 ;;
      --aade-url)   aade=${2%/}; shift 2 ;;
      --creds-file) creds=$2; shift 2 ;;
      *) echo "gen-citizens.sh: unknown arg '$1'" >&2; return 2 ;;
    esac
  done
  [[ -n $creds ]] || { echo "gen-citizens.sh: --creds-file is required" >&2; return 2; }
  local token="${AADE_TOKEN:-}"

  local tmp; tmp=$(mktemp); generate_citizens "$count" "$seed" > "$tmp"
  local total; total=$(wc -l < "$tmp")

  {
    echo "# ─────────────────────────────────────────────────────────────────────"
    echo "# Taxisnet CITIZEN credentials — generated by seed-all.sh (DEV ONLY)"
    echo "# ΜΗΝ το κάνετε commit. Login: http://localhost:8182  (ΑΦΜ + κωδικός)"
    echo "# count: ${total}"
    echo "#"
    printf '# %-11s %-18s %-28s %-12s %s\n' "ΑΦΜ" "ΚΩΔΙΚΟΣ" "ΟΝΟΜΑ" "ΚΑΤΗΓΟΡΙΑ" "TAX"
  } > "$creds"

  local i=0 ok=0 tax_fail=0 tn_fail=0
  local afm fullName email password category birth compliant rej amka income debt fsince ins toff
  while IFS=$'\x1f' read -r afm fullName email password category birth compliant rej amka income debt fsince ins toff; do
    i=$(( i + 1 ))
    http_post "${aade}/api/admin/registry" "$token" \
      "$(printf '{"afm":"%s","taxCompliant":%s,"confirmedCategory":"%s","insuranceActive":%s,"rejectionCode":"%s","taxId":"GR%s","amka":"%s","annualIncome":%s,"debtAmount":%s,"farmerSinceYear":%s,"insuranceClass":"%s","taxOffice":"%s","clearanceDate":""}' \
        "$afm" "$compliant" "$category" "$compliant" "$rej" "$afm" "$amka" "$income" "$debt" "$fsince" "$ins" "$toff")"
    if [[ $HTTP_CODE != 200 ]]; then
      tax_fail=$(( tax_fail + 1 ))
      echo "  [${i}/${total}] ${afm} tax-record FAIL (${HTTP_CODE}): ${HTTP_BODY:0:120}" >&2
      continue
    fi
    http_post "${aade}/api/admin/taxisnet/provision" "$token" \
      "$(printf '{"afm":"%s","fullName":"%s","email":"%s","password":"%s"}' "$afm" "$fullName" "$email" "$password")"
    if [[ $HTTP_CODE != 200 ]]; then
      tn_fail=$(( tn_fail + 1 ))
      echo "  [${i}/${total}] ${afm} taxisnet FAIL (${HTTP_CODE}): ${HTTP_BODY:0:120}" >&2
      continue
    fi
    ok=$(( ok + 1 ))
    local tax_tag="compliant"; [[ $compliant == true ]] || tax_tag="NON-COMPLIANT"
    printf '%-13s %-18s %-28s %-12s %s\n' "$afm" "$password" "$fullName" "$category" "$tax_tag" >> "$creds"
    if (( i % 20 == 0 || i == total )); then echo "  … provisioned ${i}/${total}" >&2; fi
  done < "$tmp"
  rm -f "$tmp"

  echo "" >&2
  echo "✓ provisioned=${ok}  tax_fail=${tax_fail}  taxisnet_fail=${tn_fail}" >&2
  echo "✓ credentials → ${creds}" >&2
  (( ok > 0 && tax_fail == 0 && tn_fail == 0 ))
}

if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
  gen_citizens_main "$@"
fi
