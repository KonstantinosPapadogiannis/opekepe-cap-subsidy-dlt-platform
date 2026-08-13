#!/usr/bin/env bash
# The reference-data arrays below (MALE, FEMALE, TAX_OFFICES, …) are consumed via
# indirect/nameref expansion (arrname=MALE; rng_choice "$arrname"), and the
# positional `read -r a b c …` loops must name trailing fields they don't use —
# both patterns are invisible to SC2034's "appears unused" heuristic.
# shellcheck disable=SC2034
# =============================================================================
# citizens.sh — bulk-provision realistic Greek citizens into AADE's registries.
# Pure bash + curl, no Python — it runs on every consortium machine as-is.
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
# Those two paths are the ΑΑΔΕ CONNECTOR's staff API. Set TAX_PATH/TAXISNET_PATH to
# the registry's own /v1 routes to load the tax register DIRECTLY, with no
# connector and no Fabric in existence — which is what bootstrap phase 1 does,
# because the ΑΑΔΕ's data predates the consortium and should not need it to exist.
#
# Deterministic (a fixed-seed LCG, below) so re-runs produce the SAME citizens and
# the written credentials file stays valid; both endpoints upsert → idempotent.
#
# Can be SOURCED (registries.sh reuses generate_citizens) or EXECUTED directly:
#   AADE_TOKEN=… ./citizens.sh --count 100 --aade-url http://localhost:8101 \
#                                  --creds-file ../.taxisnet-citizens
# =============================================================================
set -euo pipefail

# Force a dot decimal separator for ALL numeric formatting (awk %.2f, bash printf).
# On a Greek-locale host (LC_NUMERIC=el_GR) awk emits "26,09" instead of "26.09";
# that comma then (a) breaks integer arithmetic like `(( ${ha%%.*} < 12 ))` and
# (b) produces invalid JSON — `"debtAmount":26,09` makes the backend reject the
# tax record with «invalid character '0' looking for beginning of object key».
# Scoped to LC_NUMERIC so Greek UTF-8 text output (names, labels) is unaffected.
export LC_NUMERIC=C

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
# ΛΠ-08 — κατώφλι οφειλής της ενεργής πολιτικής (eligibility.maxDebtEuros στο
# deploy/policies/cap-2026-v1.json). Όποιος απορρίπτεται ΓΙΑ ΟΦΕΙΛΗ πρέπει να χρωστάει
# πάνω από αυτό, αλλιώς η ΑΑΔΕ τον περνάει — σωστά, αλλά το σενάριο παύει να δοκιμάζει
# αυτό που λέει το όνομά του. Οι υπόλοιποι λόγοι απόρριψης δεν αφορούν ποσό και μένουν
# με τα ρεαλιστικά μικρά υπόλοιπά τους. Κρατήστε το συγχρονισμένο με την πολιτική.
POLICY_MAX_DEBT=5000
DEBT_REJECT_MIN=5200      # πάνω από το κατώφλι, με περιθώριο
DEBT_REJECT_MAX=24000
PASS_SYMBOLS=( "!" "@" "#" )
# Real citizens use personal mailboxes, not a government domain — a farmer has no
# reason to hold an @citizen.gov.gr address. Mixed personal-provider pool instead.
EMAIL_DOMAINS=( "gmail.com" "yahoo.gr" "hotmail.com" "outlook.com" "in.gr" "otenet.gr" )

# ── Deterministic SHOWCASE farmers (200, data-driven) ─────────────────────────
# Every scenario/subsidy-scheme use-case gets MANY differing farmers (not one),
# so demoing/testing shows real variety. Generated (not RNG-random) from the
# SHOWCASE_SCENARIOS table below — pure arithmetic on the running sequence
# number, so re-runs and the two callers (citizens.sh's own AADE loop,
# registries.sh sourcing this file) always produce IDENTICAL output.
#
# ΑΦΜ are all base "9" + 7-digit seq + checksum (showcase_afm) — the random pool
# only ever picks leading digit 1-4 (make_afm/rng_int 1 4), so collision with a
# random citizen is impossible BY CONSTRUCTION; no reserved-AFM bookkeeping needed.
#
# IMPORTANT — what actually drives the chaincode math (verified against the live
# contracts, not assumed):
#   • Η ΒΑΣΗ = eligibleHa × 210€/ha (entitlementRules.baseValuePerHectare, NOT the
#     paymentSchemes.BISS rate, which stays unused).
#     eligibleHa = min(declaredHa, ΛΠΙΣ officialHa, grantedEntitlements).
#   • ΑΠΟ 30/07/2026 (ΛΠ-06) η βάση ΔΕΝ είναι το FinalAmount: κάθε δηλωμένο και
#     πιστοποιημένο καθεστώς πλην BISS/CIS-YF προσθέτει τα δικά του ευρώ,
#     min(eligibleHa, maxHectares) × baseValuePerHectare με πλαφόν maxPaymentEuros
#     (paymentSchemes της ενεργής ΚΑΠ). Ο per-scheme breakdown ΔΕΝ είναι πλέον
#     διακοσμητικός — αθροίζει ακριβώς στο FinalAmount. Τα schemes της κάθε
#     γραμμής παρακάτω καθορίζουν άρα και το τελικό ποσό, όχι μόνο τα checkboxes.
#   • Escalation (>€100.000) needs ~477+ ha at 210€/ha από τη βάση μόνο (500ha ×
#     210 = €105.000); 400ha × 210 = only €84.000 — NOT enough (a past bug here).
#     Με CRISS στη λίστα προστίθενται έως +2.500€ (πλαφόν 50 ha × 50€/ha).
#   • diffPct (penalty/exclusion bracket) is ALWAYS recomputed on-chain from
#     app.TotalDeclaredHa (what the farmer TYPES in the SubsidyForm parcels,
#     never read from any registry) vs the ΛΠΙΣ officialHa — a seeded "diffPct"
#     field is dead/ignored. So for penalty-bracket farmers we seed officialHa
#     (the ΛΠΙΣ ground truth) and a separate declaredHa-to-type figure — see the
#     "declHa" field below and the companion .showcase-scenarios doc written by
#     registries.sh, which tells the tester exactly what to type.
#   • policy.Eligibility.{minHectares,maxHectares,minAge,allowedFarmerCategories}
#     ARE enforced on-chain (ΛΠ-09), and policy.Eligibility.maxDebtEuros is now
#     enforced by the ΑΑΔΕ backend (ΛΠ-08): a debt at or below the threshold no
#     longer disqualifies, whatever the registry's taxCompliant boolean says. So
#     the debt amounts below are NO LONGER decorative — a farmer meant to be
#     rejected for debt MUST carry more than the threshold, otherwise the policy
#     (correctly) lets them through and the scenario silently stops testing what
#     its name promises. See DEBT_REJECT_MIN below.
#
# Fields (|-delimited): tag|fullName|password|category|compliant|debt|birth|
#                        officialHa|declHa|parcels|schemes|landCategory|desc
# officialHa = ΛΠΙΣ/Regional ground truth (drives eligibleHa + entitlement grant).
# declHa     = what the tester types as declared hectares in SubsidyForm to
#              realize the scenario's diffPct (== officialHa when diffPct=0).
#
# SHOWCASE_SCENARIOS spec (|-delimited): tag|count|category|compliant|haLo|haHi|
#                                         diffLo|diffHi|schemesJSON|landCat|desc
SHOWCASE_SCENARIOS=(
  'NORMAL_SMALL|13|PROFESSIONAL|true|3|25|0|0|["BISS","CRISS"]|ARABLE_RAINFED|Βασικός δικαιούχος (μικρή έκταση, καμία απόκλιση)'
  'NORMAL_MEDIUM|13|PROFESSIONAL|true|25|70|0|0|["BISS","CRISS"]|ARABLE_IRRIGATED|Βασικός δικαιούχος (μεσαία έκταση, καμία απόκλιση)'
  'NORMAL_LARGE|8|PROFESSIONAL|true|100|350|0|0|["BISS"]|ARABLE_RAINFED|Μεγάλη εκμετάλλευση, κάτω από το όριο escalation (€100k)'
  'YOUNG_UNDER_CAP|12|YOUNG|true|4|85|0|0|["BISS","CRISS","CIS-YF"]|ARABLE_RAINFED|Νέος γεωργός, πλήρες bonus 25% (έκταση < 90ha)'
  'YOUNG_OVER_CAP|8|YOUNG|true|95|150|0|0|["BISS","CRISS","CIS-YF"]|ARABLE_IRRIGATED|Νέος γεωργός, μερικό bonus (το 25% υπολογίζεται μόνο στα πρώτα 90ha)'
  'TAX_NONCOMPLIANT|16|PROFESSIONAL|false|10|60|0|0|["BISS"]|ARABLE_RAINFED|Φορολογικά μη συμμορφούμενος → αυτόματη απόρριψη (TAX_NON_COMPLIANT)'
  'PENALTY_CLEAN|8|PROFESSIONAL|true|20|60|0.005|0.029|["BISS","CRISS"]|ARABLE_RAINFED|Απόκλιση δηλωθείσας έναντι ΛΠΙΣ <3% → καμία ποινή'
  'PENALTY_50|16|PROFESSIONAL|true|20|80|0.04|0.19|["BISS","CRISS"]|ARABLE_IRRIGATED|Απόκλιση 3-20% → ποινή 50% επί του ποσού'
  'PENALTY_100|10|PROFESSIONAL|true|20|80|0.22|0.48|["BISS"]|ARABLE_RAINFED|Απόκλιση 20-50% → ποινή 100% (καθαρό ποσό = €0, όχι απόρριψη)'
  'EXCLUDED_DIFF|10|PROFESSIONAL|true|20|80|0.55|0.95|["BISS"]|ARABLE_RAINFED|Απόκλιση >50% → πλήρης αποκλεισμός/απόρριψη'
  'ESCALATION_CLEAR|8|PROFESSIONAL|true|480|500|0|0|["BISS","CRISS"]|ARABLE_IRRIGATED|Escalation: 480-500ha×210€ = €100.8k-105k > €100k → σύμφωνη γνώμη Υπουργείου'
  'ESCALATION_UNDER|6|PROFESSIONAL|true|440|470|0|0|["BISS"]|ARABLE_RAINFED|Οριακά ΚΑΤΩ από το όριο escalation (έως €98.7k, χωρίς Υπουργείο)'
  'ESCALATION_ENT_CAP|6|PROFESSIONAL|true|550|750|0|0|["BISS","CRISS"]|ARABLE_IRRIGATED|Η γη υπερβαίνει τα 500ha· τα δικαιώματα κόβονται στο ανώτατο maxEntitlementsPerFarmer=500 → escalation ούτως ή άλλως'
  'YOUNG_ESCALATION|6|YOUNG|true|460|490|0|0|["BISS","CRISS","CIS-YF"]|ARABLE_IRRIGATED|Νέος γεωργός με escalation (25% bonus + έκταση πάνω από το όριο)'
  'ECO_ORGANIC|6|PROFESSIONAL|true|15|45|0|0|["BISS","ECO-ORGANIC"]|PERMANENT_CROP|Οικολογικό σχήμα: Βιολογική γεωργία'
  'ECO_PRECISION|6|PROFESSIONAL|true|15|45|0|0|["BISS","ECO-PRECISION"]|ARABLE_IRRIGATED|Οικολογικό σχήμα: Γεωργία ακριβείας'
  'CIS_COTTON|6|PROFESSIONAL|true|15|40|0|0|["BISS","CIS-COTTON"]|ARABLE_IRRIGATED|Συνδεδεμένη ενίσχυση: Βαμβάκι'
  'CIS_TOMATO|6|PROFESSIONAL|true|10|30|0|0|["BISS","CIS-TOMATO"]|ARABLE_IRRIGATED|Συνδεδεμένη ενίσχυση: Βιομηχανική ντομάτα'
  'CIS_PROTEIN|6|PROFESSIONAL|true|15|45|0|0|["BISS","CIS-PROTEIN"]|ARABLE_RAINFED|Συνδεδεμένη ενίσχυση: Πρωτεϊνούχες καλλιέργειες'
  'CIS_DURUM|6|PROFESSIONAL|true|15|45|0|0|["BISS","CIS-DURUM","ANC"]|ARABLE_RAINFED|Συνδεδεμένη ενίσχυση: Σκληρό σιτάρι + ANC'
  'ANC_MOUNTAIN|6|PROFESSIONAL|true|10|35|0|0|["BISS","ANC"]|PASTURE|Περιοχές με φυσικά μειονεκτήματα (ορεινές/μειονεκτικές)'
  'ORG_MAINTAIN|6|PROFESSIONAL|true|10|45|0|0|["BISS","ORG-MAINTAIN"]|PERMANENT_CROP|Πυλώνας ΙΙ: Διατήρηση βιολογικής γεωργίας'
  'ORG_CONVERT|6|PROFESSIONAL|true|10|45|0|0|["BISS","ORG-CONVERT"]|PERMANENT_CROP|Πυλώνας ΙΙ: Μετατροπή σε βιολογική γεωργία'
  'MULTI_COMBO|6|PROFESSIONAL|true|20|60|0|0|["BISS","CRISS","ECO-ORGANIC","ANC"]|PERMANENT_CROP|Συνδυασμός πολλαπλών καθεστώτων'
  'INSURANCE_INACTIVE|2|PROFESSIONAL|true|15|40|0|0|["BISS","CRISS"]|ARABLE_RAINFED|Φορολογικά συμμορφούμενος ΑΛΛΑ χωρίς ενεργή ασφαλιστική ικανότητα → αυτόματη απόρριψη (INSURANCE_INACTIVE). ΠΡΕΠΕΙ να μπει ΤΕΛΕΥΤΑΙΟ (μη μετατοπιστούν τα seq/ΑΦΜ των υπολοίπων).'
)

# lerp LO HI IDX COUNT -> LERP_OUT (2-decimal string); IDX 0-based.
lerp() {
  local lo=$1 hi=$2 idx=$3 count=$4
  if (( count <= 1 )); then LERP_OUT=$(printf '%.2f' "$lo"); return; fi
  LERP_OUT=$(awk -v lo="$lo" -v hi="$hi" -v i="$idx" -v n="$count" \
    'BEGIN{printf "%.2f", lo + (hi-lo)*i/(n-1)}')
}

# showcase_afm SEQ -> AFM_OUT (valid, unique ΑΦΜ; leading digit 9 — never
# produced by the random pool's make_afm, so collisions are impossible).
showcase_afm() {
  local base; base=$(printf '9%07d' "$1")
  afm_check_digit "$base"; AFM_OUT="${base}${CHK_OUT}"
}

# camel_tag TAG -> CAMEL_OUT ("TAX_NONCOMPLIANT" -> "TaxNoncompliant")
camel_tag() {
  local part out="" parts
  IFS='_' read -ra parts <<< "${1,,}"
  for part in "${parts[@]}"; do out+="${part^}"; done
  CAMEL_OUT=$out
}

# parcels_for_ha HA -> PARCELS_OUT (decorative parcel count, scales with size)
parcels_for_ha() {
  local ha=${1%%.*}
  if   (( ha < 12  )); then PARCELS_OUT=1
  elif (( ha < 50  )); then PARCELS_OUT=2
  elif (( ha < 150 )); then PARCELS_OUT=3
  elif (( ha < 400 )); then PARCELS_OUT=4
  else                      PARCELS_OUT=5
  fi
}

# name_for_seq SEQ -> NAME_OUT ("Fullname"), NAME_FLAT_OUT (greeklish first name,
# for building an email local-part); deterministic cycle through the same
# MALE/FEMALE/SURNAMES reference data as the random pool, so showcase farmers
# look like real Greek names too (not a filler placeholder).
name_for_seq() {
  local seq=$1 arrname entry fgr flat sur_entry sur
  if (( seq % 2 == 0 )); then arrname=MALE; else arrname=FEMALE; fi
  local -n _arr=$arrname
  entry=${_arr[$(( seq % ${#_arr[@]} ))]}
  fgr=${entry%%|*}
  flat=${entry##*|}
  sur_entry=${SURNAMES[$(( (seq * 7 + 3) % ${#SURNAMES[@]} ))]}
  if (( seq % 2 == 0 )); then sur=${sur_entry%%|*}; else sur=${sur_entry##*|}; fi
  NAME_OUT="$fgr $sur"
  NAME_FLAT_OUT="${flat,,}"
}

# build_showcase_farmers -> populates SHOWCASE_ORDER (afm list, stable order)
# and SHOWCASE_FARMERS[afm] (see field layout in the comment above). Pure
# arithmetic on the running seq — NO RNG — so both callers agree exactly.
# NOTE: called lazily from generate_citizens() (below), not at source-time —
# it depends on afm_check_digit(), which is defined further down this file.
SHOWCASE_ORDER=()
declare -A SHOWCASE_FARMERS=()
build_showcase_farmers() {
  (( ${#SHOWCASE_ORDER[@]} )) && return 0   # idempotent — build once
  local spec tag count category compliant haLo haHi diffLo diffHi schemes landCat desc
  local seq=0 idx afm birth debt ha diff declHa parcels camel password name
  for spec in "${SHOWCASE_SCENARIOS[@]}"; do
    IFS='|' read -r tag count category compliant haLo haHi diffLo diffHi schemes landCat desc <<< "$spec"
    camel_tag "$tag"; camel=$CAMEL_OUT
    for (( idx=0; idx<count; idx++ )); do
      showcase_afm "$seq"; afm=$AFM_OUT
      name_for_seq "$seq"; name=$NAME_OUT
      lerp "$haLo" "$haHi" "$idx" "$count"; ha=$LERP_OUT
      lerp "$diffLo" "$diffHi" "$idx" "$count"; diff=$LERP_OUT
      declHa=$(awk -v h="$ha" -v d="$diff" 'BEGIN{printf "%.2f", h*(1+d)}')
      parcels_for_ha "$ha"; parcels=$PARCELS_OUT
      if [[ $category == YOUNG ]]; then birth=$(( 1988 + (seq % 16) )); else birth=$(( 1956 + (seq % 30) )); fi
      # Κάθε μη συμμορφούμενος showcase αγρότης παίρνει OUTSTANDING_TAX_DEBT (βλ. sc_rej
      # παρακάτω), άρα ΟΛΟ το εύρος πρέπει να είναι πάνω από το κατώφλι της πολιτικής.
      if [[ $compliant == true ]]; then debt="0.00"; else debt=$(awk -v i="$idx" -v n="$count" -v lo="$DEBT_REJECT_MIN" -v hi="$DEBT_REJECT_MAX" 'BEGIN{printf "%.2f", lo + (hi-lo)*i/(n>1?n-1:1)}'); fi
      password="${camel}-${idx}!${birth}"
      SHOWCASE_ORDER+=("$afm")
      SHOWCASE_FARMERS[$afm]="${tag}|${name}|${password}|${category}|${compliant}|${debt}|${birth}|${ha}|${declHa}|${parcels}|${schemes}|${landCat}|${desc}"
      seq=$(( seq + 1 ))
    done
  done
}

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
    if [[ -z ${_used[$afm]:-} ]]; then
      _used[$afm]=1; AFM_OUT=$afm; return 0
    fi
  done
}

# generate_citizens COUNT SEED → emit one record per citizen to stdout, fields
# separated by US (0x1f). A NON-whitespace separator is essential: it is never
# collapsed by `read` (unlike TAB/space), so EMPTY fields (e.g. rejectionCode for
# a compliant citizen) are preserved and columns never shift. Fields, in order:
#   afm  fullName  email  password  category  birthYear  taxCompliant  rejectionCode
#   amka  annualIncome  debtAmount  farmerSinceYear  insuranceClass  taxOffice  insuranceActive
# insuranceActive is a SEPARATE trailing field (was implicitly == taxCompliant): it lets
# the INSURANCE_INACTIVE showcase scenario be tax-compliant yet uninsured. Appended at the
# END so registries.sh's positional `read afm fullName _ _ category _` is unaffected.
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
    rng_choice EMAIL_DOMAINS; email="${flat,,}.${afm: -4}@${RNG_CHOICE}"

    rng_int 1 28; dd=$RNG_OUT; rng_int 1 12; mm=$RNG_OUT; yy=$(( birth % 100 ))
    rng_int 0 99999; amka=$(printf '%02d%02d%02d%05d' "$dd" "$mm" "$yy" "$RNG_OUT")

    if [[ $compliant == true ]]; then rej=""; else rng_choice REJECTION_CODES; rej=$RNG_CHOICE; fi
    rng_uniform 8000 42000; income=$RNG_UNIFORM
    # ΛΠ-08 — το ποσό πρέπει να δικαιολογεί τον λόγο απόρριψης: όποιος απορρίπτεται για
    # οφειλή χρωστάει πάνω από το κατώφλι της πολιτικής, οι υπόλοιποι λόγοι κρατούν τα
    # μικρά ρεαλιστικά υπόλοιπα που είχαν (το ποσό δεν παίζει ρόλο στην κρίση τους).
    if [[ $compliant == true ]]; then
      debt="0.00"
    elif [[ $rej == OUTSTANDING_TAX_DEBT ]]; then
      rng_uniform "$DEBT_REJECT_MIN" "$DEBT_REJECT_MAX"; debt=$RNG_UNIFORM
    else
      rng_uniform 500 "$POLICY_MAX_DEBT"; debt=$RNG_UNIFORM
    fi
    lo=$(( birth + 18 > 1985 ? birth + 18 : 1985 )); rng_int "$lo" 2022; fsince=$RNG_OUT
    rng_choice INSURANCE_CLASSES; ins=$RNG_CHOICE
    rng_choice TAX_OFFICES; toff=$RNG_CHOICE

    # Random citizens: insuranceActive tracks taxCompliant (unchanged behaviour) —
    # only the INSURANCE_INACTIVE showcase scenario decouples the two (below).
    printf "%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s\n" \
      "$afm" "$fgr $sur" "$email" "$password" "$category" "$birth" "$compliant" \
      "$rej" "$amka" "$income" "$debt" "$fsince" "$ins" "$toff" "$compliant"
  done

  # ── SHOWCASE farmers (fixed, deterministic; appended after the random set so they
  # never perturb the RNG sequence). Emitted in a stable order for a reproducible
  # creds file. Fields not relevant to a scenario get sane fixed defaults. ──
  build_showcase_farmers
  local sc_tag sc_afm sc_name sc_pass sc_cat sc_ok sc_debt sc_birth _ha _declha _p _sch _lc _desc
  local sc_rej sc_email sc_amka sc_ins sc_toff sc_income sc_dd sc_mm sc_yy sc_suffix sc_insured
  local sc_seq=0
  for sc_afm in "${SHOWCASE_ORDER[@]}"; do
    IFS='|' read -r sc_tag sc_name sc_pass sc_cat sc_ok sc_debt sc_birth _ha _declha _p _sch _lc _desc \
      <<< "${SHOWCASE_FARMERS[$sc_afm]}"
    # Recompute the greeklish first name (pure fn of sc_seq, same as
    # build_showcase_farmers used) so the email matches the random pool's pattern
    # instead of a literal "showcase." tag that gives away the seed's origin.
    name_for_seq "$sc_seq"
    sc_rej=""; [[ $sc_ok == false ]] && sc_rej="OUTSTANDING_TAX_DEBT"
    sc_email="${NAME_FLAT_OUT}.${sc_afm: -4}@${EMAIL_DOMAINS[$(( sc_seq % ${#EMAIL_DOMAINS[@]} ))]}"
    # ΑΜΚΑ day/month/suffix varied per farmer (was a fixed "1503…00012345" for all 200).
    sc_dd=$(( 1 + (sc_seq % 28) )); sc_mm=$(( 1 + (sc_seq % 12) )); sc_yy=$(( sc_birth % 100 ))
    sc_suffix=$(( 10000 + (sc_seq * 37) % 90000 ))
    sc_amka=$(printf '%02d%02d%02d%05d' "$sc_dd" "$sc_mm" "$sc_yy" "$sc_suffix")
    # Income/tax_office/insurance_class are decorative (never read by chaincode
    # business logic — verified by grep) but were a fixed "90000.00"/ΔΟΥ Λάρισας/
    # ΕΦΚΑ Αγροτών for all 200 showcase farmers; scale income with farm size and
    # cycle the same reference pools the random citizen loop uses.
    sc_income=$(awk -v h="$_ha" 'BEGIN{v=9000+h*180; if (v>300000) v=300000; printf "%.2f", v}')
    sc_toff=${TAX_OFFICES[$(( sc_seq % ${#TAX_OFFICES[@]} ))]}
    sc_ins=${INSURANCE_CLASSES[$(( sc_seq % ${#INSURANCE_CLASSES[@]} ))]}
    # INSURANCE_INACTIVE: φορολογικά εντάξει ΑΛΛΑ χωρίς ενεργή ασφαλιστική ικανότητα →
    # insuranceActive=false (ενεργοποιεί το gate· βλ. store/tax.go & mock/tax.go ScreenTax).
    sc_insured=true
    if [[ $sc_tag == INSURANCE_INACTIVE ]]; then sc_insured=false; sc_ins="ΜΗ ΕΝΕΡΓΗ"; fi
    printf "%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s${US}%s\n" \
      "$sc_afm" "$sc_name" "$sc_email" "$sc_pass" "$sc_cat" "$sc_birth" "$sc_ok" \
      "$sc_rej" "$sc_amka" "$sc_income" "$sc_debt" "2005" "$sc_ins" "$sc_toff" "$sc_insured"
    sc_seq=$(( sc_seq + 1 ))
  done
}

# ─── HTTP helper (curl → HTTP_CODE + HTTP_BODY) ───────────────────────────────
# Shared by both generators (defined here, reused by registries.sh via source).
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
      *) echo "citizens.sh: unknown arg '$1'" >&2; return 2 ;;
    esac
  done
  [[ -n $creds ]] || { echo "citizens.sh: --creds-file is required" >&2; return 2; }
  local token="${AADE_TOKEN:-}"

  local tmp; tmp=$(mktemp); generate_citizens "$count" "$seed" > "$tmp"
  local total; total=$(wc -l < "$tmp")

  {
    echo "# ─────────────────────────────────────────────────────────────────────"
    echo "# Taxisnet CITIZEN credentials — generated by deploy/gen (DEV ONLY)"
    echo "# ΜΗΝ το κάνετε commit. Login: http://localhost:8182  (ΑΦΜ + κωδικός)"
    echo "# count: ${total}"
    echo "#"
    printf '# %-11s %-18s %-28s %-12s %s\n' "ΑΦΜ" "ΚΩΔΙΚΟΣ" "ΟΝΟΜΑ" "ΚΑΤΗΓΟΡΙΑ" "TAX"
  } > "$creds"

  local i=0 ok=0 tax_fail=0 tn_fail=0
  local afm fullName email password category birth compliant rej amka income debt fsince ins toff insured
  while IFS=$'\x1f' read -r afm fullName email password category birth compliant rej amka income debt fsince ins toff insured; do
    i=$(( i + 1 ))
    http_post "${aade}${TAX_PATH:-/api/admin/registry}" "$token" \
      "$(printf '{"afm":"%s","taxCompliant":%s,"confirmedCategory":"%s","insuranceActive":%s,"rejectionCode":"%s","taxId":"GR%s","amka":"%s","annualIncome":%s,"debtAmount":%s,"farmerSinceYear":%s,"insuranceClass":"%s","taxOffice":"%s","clearanceDate":""}' \
        "$afm" "$compliant" "$category" "$insured" "$rej" "$afm" "$amka" "$income" "$debt" "$fsince" "$ins" "$toff")"
    if [[ $HTTP_CODE != 200 ]]; then
      tax_fail=$(( tax_fail + 1 ))
      echo "  [${i}/${total}] ${afm} tax-record FAIL (${HTTP_CODE}): ${HTTP_BODY:0:120}" >&2
      continue
    fi
    http_post "${aade}${TAXISNET_PATH:-/api/admin/taxisnet/provision}" "$token" \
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
