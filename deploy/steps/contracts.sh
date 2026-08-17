#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: contracts — ΤΑ ΕΞΥΠΝΑ ΣΥΜΒΟΛΑΙΑ ΣΤΟ ΚΑΝΑΛΙ.
#
#   images → package (ΕΔΩ ΚΑΘΟΡΙΖΟΝΤΑΙ ΤΑ ΠΡΑΓΜΑΤΙΚΑ IDs) → CCaaS containers
#   → install → approve → commit
#
# ── ΤΟ ΠΡΟΒΛΗΜΑ ':pending' ΛΥΝΕΤΑΙ ΜΕ ΤΗ ΣΕΙΡΑ, ΟΧΙ ΜΕ WORKAROUND ───────────
#
# Το package id είναι hash των connection.json + metadata.json — είναι γνωστό
# ΠΡΙΝ σηκωθεί οποιοδήποτε container. Η παλιά σειρά όμως σήκωνε ΟΛΟ το stack του
# φορέα (μαζί με τα cc containers) πριν το packaging, οπότε αυτά έπαιρναν το
# literal `<name>_1.0:pending` που έχουν ως fallback τα compose αρχεία· το peer
# αρνείται external chaincode connection με τέτοιο id, και μετά έπρεπε να
# ξαναδημιουργηθούν.
#
# Εδώ το packaging προηγείται και τα containers ξεκινούν ΜΙΑ φορά, με το σωστό
# id. Το ':pending' παύει να είναι πιθανή κατάσταση — δεν το «χειριζόμαστε»,
# απλώς δεν συμβαίνει.
#
# Το commit το κάνει ΜΟΝΟ ο orchestrator, αφού πρώτα εγκρίνουν αρκετοί φορείς.
# Στην παραγωγή αυτό είναι το ένα σημείο όπου ένα φράγμα μεταξύ μηχανημάτων
# αξίζει πραγματικά: ένα πρόωρο commit αποτυγχάνει με μήνυμα που μοιάζει με
# σφάλμα πολιτικής και στέλνει τον χειριστή να ψάξει σε λάθος μέρος.
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="chaincode packaged, deployed as CCaaS, approved and committed"

CC_SERVICES=(entitlement-cc subsidy-cc policy-cc)
CC_NAMES=(policy-chaincode entitlement-chaincode subsidy-chaincode)

step_contracts_up() {
  local org svc cc
  section "Building the chaincode images"
  ccBuildImages

  if [ "${MODE}" = prod ] && [ "$(step_orgs)" != "$(topo_orchestrator)" ]; then
    # Only the orchestrator packages, so every org ends up with byte-identical
    # packages and therefore identical ids. Everyone else waits for the artifact.
    wait_artifact "$(packageIdsFile)" 3 || {
      error "the chaincode package ids have not arrived on this machine."
      error "They are produced by $(topo_orchestrator) and published to the hub."
      die   "Wait for it, then run:  ./org/exchange.sh pull"
    }
  else
    section "Packaging (this fixes the real package IDs)"
    BUILD_CC_IMAGES=no ccPackageAll
    [ "${MODE}" = prod ] && { "${DEPLOY_DIR}/org/exchange.sh" publish || warn "package ids not published"; }
  fi

  section "Starting the chaincode services with their real package IDs"
  for org in $(step_orgs_with chaincode); do
    dc "${org}" up -d "${CC_SERVICES[@]}"
  done
  for org in $(step_orgs_with chaincode); do
    for svc in "${CC_SERVICES[@]}"; do
      wait_cc_ready "${org}" "${svc}" 60 || { gate_fail; die "${svc} (${org}) never started"; }
    done
    ok "chaincode services up on ${org}"
  done

  if [ "${MODE}" = prod ]; then
    _contracts_prod
  else
    ccInstallApproveAllThenCommit
  fi

  # NOT `step_orgs_with chaincode | head -1`: under `set -euo pipefail`, if `head`
  # closes the pipe before step_orgs_with finishes writing every org, the write
  # gets SIGPIPE (exit 141) and `set -e` kills the whole `up` — even though the
  # commit above already succeeded. Capture in full first, then take line one.
  local probe; probe="$(step_orgs_with chaincode)"; probe="${probe%%$'\n'*}"
  [ -n "${probe}" ] || return 0
  for cc in "${CC_NAMES[@]}"; do
    wait_cc_committed "${probe}" "${cc}" 90 || { gate_fail; die "${cc} is not committed on ${CHANNEL_NAME}"; }
    ok "${cc} committed"
  done
}

step_contracts_gate() {
  local probe cc
  probe="$(step_orgs_with chaincode)"; probe="${probe%%$'\n'*}"
  [ -n "${probe}" ] || return 0        # an observer/citizen org has none to check
  for cc in "${CC_NAMES[@]}"; do
    wait_cc_committed "${probe}" "${cc}" 4 || return 1
  done
  return 0
}

step_contracts_down() {
  local org
  for org in $(step_orgs_with chaincode); do
    dc "${org}" stop "${CC_SERVICES[@]}" 2>/dev/null || true
  done
}

# _contracts_prod — install+approve for THIS org; the orchestrator then commits.
_contracts_prod() {
  local me orch; me="$(step_orgs)"; orch="$(topo_orchestrator)"
  ccInstallApprove "${me}"
  if [ "${me}" = "${orch}" ]; then
    # A commit needs enough approvals to satisfy the lifecycle policy, and those
    # come from OTHER machines. Roll-call is advisory — it reports who has
    # announced, it cannot prove anything — but a premature commit fails in a way
    # that reads like a policy error, so being told "3 of 5 have approved" is
    # worth far more than the error message would have been.
    "${DEPLOY_DIR}/org/exchange.sh" rollcall cc-approve --wait 300 2>/dev/null \
      || warn "roll-call unavailable — committing on the operator's judgement"
    ccCommitAll
  else
    "${DEPLOY_DIR}/org/exchange.sh" announce cc-approve 2>/dev/null || true
    info "approved locally — ${orch} commits once enough organisations have approved"
  fi
}
