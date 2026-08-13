#!/usr/bin/env bash
# =============================================================================
# farmer-show.sh <afm> — one-shot inspector: dump EVERYTHING a seed produced for
# one farmer, across every authority's own registry, plus the on-chain result.
# =============================================================================
# The seeds write to each org's SOVEREIGN database (no single place holds it all),
# so this fans a read-out to each. Read-only.
#
#   ./deploy/ctl farmer show 355408381
#
# DEV vs PROD — the fan-out is only possible in ONE of them, and that is the
# point, not a limitation. In dev the six registries are six containers on one
# host, so this script reaches them all. In prod each registry lives on its OWN
# machine with DB_PUBLISH=127.0.0.1:5432 — not reachable from the mesh, by design
# (see docs/22). A single machine can therefore only ever answer for ITSELF.
#
# The earlier version ignored this: it always read env/dev/<org>.env and always
# connected as user "opekepe" (a dev-only convention — prod gives every org its
# own DB_USER), then funnelled every possible failure into one "(DB down/empty)".
# Run on a prod machine it printed six dead registries for a perfectly healthy
# consortium, which is worse than printing nothing: it invites debugging of a
# system that is behaving exactly as designed.
#
# ── Γιατί ζει στο lib/ και όχι σε δικό του φάκελο ────────────────────────────
# Είναι εντολή αγρότη, όπως οι υπόλοιπες (register · get · deactivate), και
# εκτίθεται μαζί τους: `ctl farmer show <ΑΦΜ>`. Ένας ξεχωριστός φάκελος για ένα
# αρχείο δεν είναι δομή — είναι συρτάρι. Το lib/ δηλώνεται ήδη στο
# org.sh::_sparsePaths, άρα ταξιδεύει σε κάθε μηχάνημα, που είναι ακριβώς εκεί
# όπου αυτός ο inspector έχει νόημα: για το ΔΙΚΟ ΤΟΥ μητρώο.
set -euo pipefail

# Το script ζει στο deploy/lib/, άρα το DEPLOY_DIR είναι ο ΓΟΝΕΑΣ του φακέλου του
# — όχι ο ίδιος ο φάκελος. Ίδιο μοτίβο με τις υπόλοιπες βιβλιοθήκες: αν ο καλών
# έχει ήδη εξάγει DEPLOY_DIR (το κάνει το `ctl`), τον σεβόμαστε· αλλιώς τον
# υπολογίζουμε, ώστε το script να τρέχει και σκέτο από τη γραμμή εντολών.
#
# Ήταν `dirname` χωρίς το `/..` από τότε που το αρχείο μετακόμισε από το deploy/
# στο deploy/lib/, και έσπαγε ΚΑΙ τις δύο διαδρομές — γιατί έγραφε από πάνω και
# το DEPLOY_DIR που του είχε δώσει το `ctl`. Το σφάλμα («lib/lib/utils.sh: No
# such file») δείχνει τη διπλή διαδρομή, οπότε είναι διαφανές μόλις εμφανιστεί —
# αλλά εμφανίζεται μόνο όταν κάποιος τρέξει την εντολή, και καμία δοκιμή δεν την
# έτρεχε. Καλύπτεται πλέον από το tests/smoke/smoke_test.sh.
_FS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="${DEPLOY_DIR:-$(cd "${_FS_DIR}/.." && pwd)}"

AFM="${1:-}"
[[ "${AFM}" =~ ^[0-9]+$ ]] || { echo "usage: ./deploy/ctl farmer show <afm>"; exit 1; }

# The stamp org.sh writes at init. Absent = dev (network.sh never stamps).
MODE="$(cat "${DEPLOY_DIR}/.deploy-mode" 2>/dev/null || echo dev)"
export MODE DEPLOY_DIR
# shellcheck source=../lib/utils.sh
source "${DEPLOY_DIR}/lib/utils.sh"

# _q <org> <sql> — read one org's sovereign registry, or say plainly why not.
#
# DB_USER/DB_NAME come from that org's OWN env file rather than being assumed:
# dev shares the user "opekepe" across per-org databases, prod gives each org a
# user of its own name. Reading them removes the one hardcoded value that made
# this script silently dev-only.
_q() {
  local org="$1" sql="$2"
  local envf="${DEPLOY_DIR}/env/${MODE}/${org}.env"

  if [[ ! -f "${envf}" ]]; then
    if [[ "${MODE}" == prod ]]; then
      printf '  → κυρίαρχο μητρώο «%s»: ζει στο %s, όχι σε αυτό το μηχάνημα\n' \
        "${org}" "$(topo_ip "${org}" 2>/dev/null || echo ';')"
    else
      printf '  ✗ λείπει το %s\n' "${envf}"
    fi
    return 0
  fi

  # `|| true` δεν είναι διακοσμητικό: υπό `set -euo pipefail` μια ανάθεση της μορφής
  # X="$(grep …)" όπου το grep δεν βρίσκει τίποτα ΣΚΟΤΩΝΕΙ το script — σιωπηλά, στη
  # μέση της εξόδου. Ένα env χωρίς DB_USER (φορέας χωρίς μητρώο) δεν είναι σφάλμα.
  local user name out rc=0
  user="$(grep -m1 '^DB_USER=' "${envf}" | cut -d= -f2- | tr -d "'\"" || true)"
  name="$(grep -m1 '^DB_NAME=' "${envf}" | cut -d= -f2- | tr -d "'\"" || true)"
  if [[ -z "${user}" || -z "${name}" ]]; then
    printf '  ✗ %s: το %s δεν ορίζει DB_USER/DB_NAME\n' "${org}" "${envf##*/}"
    return 0
  fi

  # 2>&1 kept in the capture, NOT thrown away: "container not running" and
  # "relation does not exist" are different problems and deserve different words.
  out="$(docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" \
          --env-file "${DEPLOY_DIR}/versions.env" --env-file "${envf}" \
          -f "${DEPLOY_DIR}/compose/${org}/database.yaml" \
          exec -T db psql -U "${user}" -d "${name}" -c "${sql}" 2>&1)" || rc=$?

  if [[ ${rc} -eq 0 ]]; then
    printf '%s\n' "${out}"
  else
    printf '  ✗ %s: %s\n' "${org}" "$(printf '%s' "${out}" | grep -m1 . | cut -c1-160)"
  fi
}

echo "════════════════════════ ΑΦΜ ${AFM} ════════════════════════"
if [[ "${MODE}" == prod ]]; then
  THIS_ORG="$(prod_this_org 2>/dev/null || echo '?')"
  echo "mode: prod — αυτό το μηχάνημα είναι ο φορέας «${THIS_ORG}» και απαντά ΜΟΝΟ"
  echo "για το δικό του μητρώο. Τα υπόλοιπα είναι κυρίαρχα, σε δικά τους μηχανήματα."
  echo "────────────────────────────────────────────────────────────"
fi

# 1) Credentials (Taxisnet login) — from the git-ignored file the seed wrote.
CREDS="${DEPLOY_DIR}/.taxisnet-citizens"
echo "── Taxisnet login (.taxisnet-citizens) ──"
grep -E "^${AFM}\b" "${CREDS}" 2>/dev/null || echo "  (δεν βρέθηκε — bulk πολίτης; τρέξε ./deploy/ctl up external)"

echo; echo "── ΑΑΔΕ · Φορολογικό Μητρώο (tax_records) ──"
_q aade "select afm,tax_compliant,confirmed_category,insurance_active,rejection_code,annual_income,debt_amount,tax_office from tax_records where afm='${AFM}';"

echo "── Περιφέρεια · Κτηματολόγιο (land_holdings / land_parcels) ──"
_q regional "select view,eligible_ha,declared_ha,validated_ha,parcel_count,source from land_holdings where afm='${AFM}';"
_q regional "select view,parcel_id,eligible_ha,land_category from land_parcels where afm='${AFM}';"

echo "── ΟΠΕΚΕΠΕ · Εθνικό ΛΠΙΣ (lpis_holdings) ──"
_q opekepe "select view,official_ha,parcel_count,diff_pct from lpis_holdings where afm='${AFM}';"

echo "── Τράπεζα · Core Banking (bank_accounts) ──"
_q bank "select iban,bank_name,swift,success,bank_reference from bank_accounts where afm='${AFM}';"

echo "── Υπουργείο · Εθνικό Απόθεμα (national_reserve, global) ──"
_q ministry "select kap_period,capacity,consumed,entitlement_value,bonus_rate from national_reserve;"

# 2) On-chain result (only after a flow has run). The read API is authenticated,
#    so for the ledger view use the farmer portal — which is NOT the same address
#    in the two modes: dev serves it on localhost, prod on the Oracle satellite
#    (the mesh IP would be unreachable to a citizen, see infra/oracle/README.md).
echo "── On-chain (blockchain) ──"
if [[ "${MODE}" == prod ]]; then
  # Το FARMER_PORTAL_URL γράφεται ΜΟΝΟ στο env του orchestrator — σε κάθε άλλο
  # μηχάνημα το grep δεν βρίσκει τίποτα, και χωρίς το `|| true` η ανάθεση τερμάτιζε
  # το script πριν τυπωθεί καν η γραμμή κλεισίματος (φάνηκε πρώτα στην τράπεζα).
  _PORTAL="$(grep -hm1 '^FARMER_PORTAL_URL=' "${DEPLOY_DIR}"/env/prod/*.env 2>/dev/null | cut -d= -f2- | tr -d "'\"" || true)"
  if [[ -n "${_PORTAL}" ]]; then
    echo "  ${_PORTAL} → «Τα δικαιώματά μου»"
  else
    echo "  η πύλη αγρότη ζει στον satellite του ΟΠΕΚΕΠΕ — δες το env του orchestrator"
  fi
else
  echo "  Portal:8181 → «Δικαιώματά μου»"
fi
echo "════════════════════════════════════════════════════════════"
