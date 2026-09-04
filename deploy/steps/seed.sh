#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: seed — Η ON-CHAIN ΠΟΛΙΤΙΚΗ.
#
# ΜΟΝΟ ό,τι ανήκει στο ledger. Τα δεδομένα των μητρώων σπάρθηκαν στο βήμα
# `external`, γιατί ανήκουν σε άλλη στιγμή του κόσμου: η ΑΑΔΕ ήξερε αυτούς τους
# φορολογούμενους πριν υπάρξει consortium, ενώ η πολιτική ΚΑΠ είναι απόφαση ΤΟΥ
# consortium και προϋποθέτει committed chaincode.
#
# Η πύλη εδώ είναι /ready/chain, όχι /health: μια σπορά που ξεκινά και σκάει στη
# μέση αφήνει μισοτελειωμένη κατάσταση σε ένα αμετάβλητο ledger.
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="the active CAP policy, on-chain"

step_seed_up() {
  local org
  for org in $(step_orgs_with peer); do
    wait_backend_chain "${org}" 120 || {
      gate_fail
      die "the ${org} connector cannot read the channel — seeding would fail halfway"
    }
  done
  ok "every connector can read the channel"

  if [ "${MODE}" = prod ] && [ "$(step_orgs)" != "$(topo_orchestrator)" ]; then
    info "the on-chain policy is seeded once, by $(topo_orchestrator) — nothing to do here"
    return 0
  fi
  _seed_policy
}

# _seed_policy — write the active CAP policy to the ledger.
#
# Owned by this step rather than by a shared seeding script, for the same reason
# the registry data is owned by the `external` step: whoever owns the data owns
# the decision about when it is loaded. A separate orchestrator that knew both
# answers meant the phase split existed twice.
#
# The write goes through the ΟΠΕΚΕΠΕ CONNECTOR, not the peer CLI, because the
# policy is submitted as OpekepeMSP through the same path the portal uses — and
# that path is the one worth exercising.
_seed_policy() {
  local org url policy res token
  org="$(topo_orchestrator)"
  url="$(backend_url "${org}")"
  policy="${DEPLOY_DIR}/policies/cap-2026-v1.json"
  [ -f "${policy}" ] || die "policy document not found: ${policy}"

  section "on-chain · CAP-2026-v1"
  # A staff bearer token, because this is a staff write. Keycloak being down is
  # survivable only when the deployment says it authenticates nobody.
  token="$(_staff_token "${org}")"
  [ -n "${token}" ] || warn "no Keycloak token — continuing (fine only if AUTH_ENABLED=false)"

  res="$(curl -s -X POST -H 'Content-Type: application/json' \
        ${token:+-H "Authorization: Bearer ${token}"} \
        -d @"${policy}" "${url}/api/admin/seed/policy")"
  case "${res}" in
    *"already exists"*) ok "CAP-2026-v1 is already on the ledger — idempotent" ;;
    *'"error"'*)        warn "policy seeding responded: ${res}" ;;
    *)                  ok "CAP-2026-v1 written to the ledger" ;;
  esac
}

# _staff_token <org> — a Keycloak token minted in THAT org's own realm.
#
# Realm-per-org is not a naming convention: in production each realm lives on the
# Keycloak of the org that owns it, on that org's machine. There is no
# consortium-wide Keycloak to ask, so the realm name IS the address.
_staff_token() {
  local org="$1" tok="" saved="${KEYCLOAK_BASE_URL:-}"
  # ΠΟΙΑ διεύθυνση, και γιατί όχι η προφανής. Το KEYCLOAK_URL του env δείχνει στο
  # docker alias `keycloak.<org>` — σωστό για το BACKEND, που ζει στο ίδιο δίκτυο
  # containers. Εδώ όμως το curl τρέχει στον HOST, όπου το alias δεν λύνεται: το
  # /etc/hosts fragment του πλέγματος γράφει μόνο peer0/orderer0/backend/ca. Το
  # `curl -sf` αποτυγχάνει σιωπηλά, το token βγαίνει άδειο, και το βήμα πέφτει
  # αργότερα με «missing bearer token» — δείχνοντας στο Keycloak, που είναι μια
  # χαρά. Η διεύθυνση για κάποιον έξω από το δίκτυο των containers είναι ακριβώς
  # το KEYCLOAK_URL_PUBLIC: η ίδια που χτυπά ο browser του υπαλλήλου.
  if [ "${MODE}" = prod ]; then
    [ -n "${KEYCLOAK_URL_PUBLIC:-}" ] \
      || warn "KEYCLOAK_URL_PUBLIC λείπει από το env/prod/${org}.env — δοκιμάζω το εσωτερικό όνομα"
    KEYCLOAK_BASE_URL="${KEYCLOAK_URL_PUBLIC:-http://keycloak.${org}:8080/auth}"
  fi
  for _ in 1 2 3; do
    tok="$(keycloak_token "${org}" "${org}-portal" admin "${org}2026" 2>/dev/null || true)"
    [ -n "${tok}" ] && break
    sleep 2
  done
  KEYCLOAK_BASE_URL="${saved}"
  echo "${tok}"
}

step_seed_gate() {
  local org; org="$(_policy_query_org)" || return 0
  wait_policy_seeded "${org}" 4 || return 1
  return 0
}

# _policy_query_org — a peer of THIS host that can actually answer the question.
#
# `peer chaincode query -n policy-chaincode` needs that chaincode INSTALLED on the
# peer being asked, and it is installed only where it is endorsed (opekepe,
# ministry — see POLICY_INSTALL in lib/chaincode.sh). Asking the ΑΑΔΕ's peer
# returns an error that looks like "the policy is missing" when the policy is
# perfectly present and simply not that peer's business.
#
# When this host runs no such peer the function returns non-zero, and the caller
# treats the gate as satisfied: the on-chain policy is a CHANNEL-wide fact seeded
# once by the orchestrator, and "I cannot observe it from here" is not the same as
# "it has not happened". Claiming otherwise would leave the Bank's machine
# permanently red over something it has no standing to check.
_policy_query_org() {
  local org
  for org in $(step_orgs); do
    case " ${POLICY_INSTALL} " in *" ${org} "*) echo "${org}"; return 0 ;; esac
  done
  return 1
}

step_seed_down() {
  info "on-chain state cannot be un-seeded — that is the point of a ledger"
}
