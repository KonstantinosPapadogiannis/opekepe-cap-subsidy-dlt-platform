#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: connectors — ΟΙ ΓΕΦΥΡΕΣ.
#
# Ο connector είναι το ΜΟΝΟ σημείο του συστήματος που γνωρίζει και τα δύο:
#   · μιλάει gRPC/mTLS στο δικό του peer, υπογράφοντας με το MSP κλειδί του φορέα
#   · ακούει chaincode events και αντιδρά
#   · ρωτάει το ΜΗΤΡΩΟ του φορέα του πάνω από HTTP (ποτέ SQL — δεν κρατά
#     credential βάσης· το επιβάλλει το CI)
#   · σερβίρει REST στην πύλη του
#
# Έρχεται ΜΕΤΑ τα contracts, γιατί ένας connector χωρίς committed chaincode δεν
# έχει τίποτα να ακούσει· και ΜΕΤΑ τα μητρώα, γιατί μια αρχή που δεν μπορεί να
# συμβουλευτεί το μητρώο της δεν έχει τίποτα να υπογράψει.
#
# Το /ready σημαίνει «το μητρώο απαντά ΚΑΙ το peer μου είναι προσιτό» — και αυτό
# περιμένει και το compose. Το /ready/chain (που προσθέτει «το κανάλι απαντά»)
# χρησιμοποιείται μόνο εδώ και στη σπορά: ως healthcheck θα άφηνε τον connector
# μόνιμα unhealthy σε κάθε reboot, όσο το peer του κάνει replay.
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="Fabric gateway + event listeners + REST for the portal"

step_connectors_up() {
  local org
  # The citizen CA is a RUNTIME dependency of the ΟΠΕΚΕΠΕ connector, not a
  # bootstrap tool: approving a registration calls /api/v1/register on it, and
  # every farmer enrolment is proxied to it. Checked here, at the step that
  # needs it, so "no farmer can enter the system" surfaces now rather than the
  # first time an employee clicks approve.
  if hosts_farmers_ca; then
    wait_ca farmers "$(ca_cert_path farmers)" 60 \
      || { gate_fail; die "ca.farmers is not answering — farmer registration and enrolment would 502"; }
  fi
  for org in $(step_orgs_with peer); do
    info "── ${org} ──"
    _connector_build "${org}"
    # The private Kubo node (young-farmer diploma store) exists only for the orgs
    # that define it — asked of the compose project rather than hardcoded here.
    has_service "${org}" ipfs && { ensureServiceImages "${org}" ipfs; dc "${org}" up -d ipfs; }
    dc "${org}" up -d backend
  done
  for org in $(step_orgs_with peer); do
    wait_backend "${org}" 180 || { gate_fail; die "the ${org} connector never became ready"; }
    ok "${org} connector ready at $(backend_url "${org}")"
  done
}

step_connectors_gate() {
  local org
  for org in $(step_orgs_with peer); do
    wait_backend "${org}" 3 || return 1
  done
  if hosts_farmers_ca; then
    wait_ca farmers "$(ca_cert_path farmers)" 3 || return 1
  fi
  return 0
}

step_connectors_down() {
  local org
  for org in $(step_orgs_with peer); do dc "${org}" stop backend 2>/dev/null || true; done
}

# _connector_build <org> — build from backends/, the connector module root.
# NOT the repo root, for the same reason as the registries: deploy/ holds every
# private key on this machine and must never enter a build context.
_connector_build() {
  local org="$1"
  ensureBaseImages "${ROOT_DIR}/backends/${org}/Dockerfile"
  docker build --network=host -q -t "opekepe-hlf-backend-${org}:latest" \
    -f "${ROOT_DIR}/backends/${org}/Dockerfile" "${ROOT_DIR}/backends" >/dev/null \
    || die "could not build the ${org} connector image"
}
