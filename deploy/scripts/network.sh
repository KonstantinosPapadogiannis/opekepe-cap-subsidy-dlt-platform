#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# network.sh — DEV driver for the unified deploy/ tree (single host, MODE=dev).
#
# Every org is its OWN docker compose PROJECT (name: <org>), exactly as it would
# run on its own VM in prod — but here all six share one host, so each container
# publishes on a UNIQUE host port (env/dev/<org>.env, from gen-env.sh) and the
# host-run Fabric CLIs dial localhost:<host-port> (utils.sh resolvers). Orgs talk
# to each other only over the shared EXTERNAL net fabric-public; each org's
# CA/CouchDB/chaincode stay on its private <org>-net.
#
# This driver owns the FABRIC NETWORK (compose/<org>/network.yaml). The backends
# and frontends are brought up by run-stack.sh into the SAME
# per-org project (additive -f), so the three "recipes per org" stay separate.
#
# Usage:
#   ./network.sh up                 crypto + genesis + all orgs + channel + chaincode
#   ./network.sh up <org>           bring up ONE org's fabric containers (crypto must exist)
#   ./network.sh down [--clean]     tear down ALL orgs (--clean also wipes crypto)
#   ./network.sh down <org>         tear down ONE org
#   ./network.sh status | inspect   containers + docker networks / topology
#   ./network.sh logs <org> <svc>   tail one service (peer0, ca, orderer0, …)
#   ./network.sh crypto             generate crypto only (start CAs → enrol → stop CAs)
#   ./network.sh createChannel      genesis block + orderer/peer join
#   ./network.sh channel-info       block height per peer
#   ./network.sh deployCC           rebuild + (re)deploy all chaincodes
#   ./network.sh farmer <subcmd>    farmer CA + on-chain enrollment (run bare for help)
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

export MODE=dev

# ─── Paths ────────────────────────────────────────────────────────────────────
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"; export DEPLOY_DIR
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
ROOT_DIR="$(cd "${DEPLOY_DIR}/.." && pwd)"

export FABRIC_CFG_PATH="${DEPLOY_DIR}"

# Fabric binaries: project bin/, fabric-samples/bin/, then PATH.
for b in "${ROOT_DIR}/bin" "${ROOT_DIR}/fabric-samples/bin"; do
  [ -d "$b" ] && { export PATH="$b:${PATH}"; break; }
done
# Go toolchain (chaincode builds shell out to `go`).
if ! command -v go >/dev/null 2>&1; then
  for g in /usr/local/go/bin "${HOME}/go/bin" /usr/lib/go/bin; do
    [ -x "${g}/go" ] && { export PATH="${g}:${PATH}"; break; }
  done
fi

# versions + per-org env are supplied to compose via --env-file (below), but a few
# lib helpers need CHANNEL_NAME etc. in this shell too.
# shellcheck disable=SC1091
source "${DEPLOY_DIR}/versions.env"

# ─── Library modules ──────────────────────────────────────────────────────────
source "${DEPLOY_DIR}/lib/utils.sh"
source "${DEPLOY_DIR}/lib/crypto.sh"
source "${DEPLOY_DIR}/lib/channel.sh"
source "${DEPLOY_DIR}/lib/chaincode.sh"
source "${DEPLOY_DIR}/lib/observability.sh"
source "${DEPLOY_DIR}/lib/farmer.sh"

CC_SERVICES=(entitlement-cc subsidy-cc policy-cc)

# ─── compose helpers ──────────────────────────────────────────────────────────
# _envArgs <org> — versions + per-org env, plus the CC package-ids once packaged
# (so the CCaaS containers pick up the REAL package ID instead of ':pending').
_envArgs() {
  local org="$1"
  printf '%s\0' --env-file "${DEPLOY_DIR}/versions.env"
  printf '%s\0' --env-file "${DEPLOY_DIR}/env/dev/${org}.env"
  local pkg="${DEPLOY_DIR}/exchange/chaincode/package-ids.env"
  [ -f "${pkg}" ] && printf '%s\0' --env-file "${pkg}"
}

# dc_net <org> … — network.yaml only (the fabric containers). Used for bring-up.
dc_net() {
  local org="$1"; shift
  local args=(); mapfile -d '' -t args < <(_envArgs "${org}")
  docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" \
    "${args[@]}" -f "${DEPLOY_DIR}/compose/${org}/network.yaml" "$@"
}

# dc_org <org> … — FULL per-org stack (network + backend + frontend + dev overlay).
# Used for read/lifecycle ops (status, logs, down) so the whole project is visible.
# No image build is triggered by ps/logs/down, so referencing backend/frontend here
# is safe even before run-stack has built those images.
dc_org() {
  local org="$1"; shift
  local args=(); mapfile -d '' -t args < <(_envArgs "${org}")
  # network.yaml is always present; backend/frontend/overlay only for full orgs.
  # A client-only org (citizen, e.g. farmers) ships just network.yaml (its CA), so
  # we add the others only when they exist — keeps down/status/logs working for it.
  local fs=(-f "${DEPLOY_DIR}/compose/${org}/network.yaml")
  [ -f "${DEPLOY_DIR}/compose/${org}/backend.yaml" ]        && fs+=(-f "${DEPLOY_DIR}/compose/${org}/backend.yaml")
  [ -f "${DEPLOY_DIR}/compose/${org}/database.yaml" ]       && fs+=(-f "${DEPLOY_DIR}/compose/${org}/database.yaml")
  # ipfs.yaml (dev-only diploma store) — included for down/status/logs so a teardown
  # removes its volume too (opekepe/ministry only; no build/up is triggered here).
  [ -f "${DEPLOY_DIR}/compose/${org}/ipfs.yaml" ]           && fs+=(-f "${DEPLOY_DIR}/compose/${org}/ipfs.yaml")
  [ -f "${DEPLOY_DIR}/compose/${org}/frontend.yaml" ]       && fs+=(-f "${DEPLOY_DIR}/compose/${org}/frontend.yaml")
  [ -f "${DEPLOY_DIR}/overlays/dev/${org}.frontend.yaml" ]  && fs+=(-f "${DEPLOY_DIR}/overlays/dev/${org}.frontend.yaml")
  docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" "${args[@]}" "${fs[@]}" "$@"
}
export -f dc_org dc_net _envArgs

# ensurePublicNet — fabric-public is `external` in every compose file, so it must
# exist before any org comes up. Created once here.
ensurePublicNet() {
  docker network inspect fabric-public >/dev/null 2>&1 && return 0
  info "Creating shared external network 'fabric-public'"
  docker network create fabric-public >/dev/null
}

_orgKnown() { local o; for o in $(topo_orgs); do [ "$o" = "$1" ] && return 0; done; return 1; }

# Ensure browser can resolve the keycloak hostname (needed for OIDC login redirects).
ensureHostsEntry() {
  grep -qF "keycloak" /etc/hosts && return 0
  info "Adding '127.0.0.1 keycloak' to /etc/hosts (needed for browser OIDC login)..."
  echo "127.0.0.1 keycloak" | sudo tee -a /etc/hosts >/dev/null \
    && ok "/etc/hosts updated" \
    || warn "Could not update /etc/hosts — add '127.0.0.1 keycloak' manually before opening portals."
}

# ─── CA lifecycle (crypto generation) ─────────────────────────────────────────
startCAs() {
  ensurePublicNet
  section "Starting Fabric CA containers (per-org)"
  local org
  for org in $(topo_orgs); do dc_net "${org}" up -d ca; done
}
stopCAs() {
  section "Stopping CA containers (crypto preserved)"
  local org
  for org in $(topo_orgs); do dc_net "${org}" rm -sf ca >/dev/null 2>&1 || true; done
}

# ─── commands ─────────────────────────────────────────────────────────────────
_crypto() {
  checkBinaries
  startCAs
  generateAllCrypto        # enrol every org + stage public bundles into exchange/
  stopCAs
  section "Crypto generation DONE"
  info "Materials: ${DEPLOY_DIR}/organizations/  ·  bundles: ${DEPLOY_DIR}/exchange/"
}

# _startCC — (re)create the CCaaS containers for every endorsing org. Once
# exchange/chaincode/package-ids.env exists, _envArgs feeds it in, so compose
# recreates the containers with the REAL package ID.
_startCC() {
  local org role
  for org in $(topo_orgs); do
    role="$(topo_role "${org}")"
    # observer runs a read-only peer (no CC); citizen (FarmersMSP) runs no peer at
    # all → neither hosts CCaaS containers.
    { [ "${role}" = observer ] || [ "${role}" = citizen ]; } && continue
    dc_net "${org}" up -d "${CC_SERVICES[@]}"
  done
}

# _waitCCReady — the chaincode image is distroless (no shell), so probe :9999 from
# the host via the container's bridge IP. <compose-project> <service> <timeout>.
_waitCCReady() {
  local org="$1" svc="$2" timeout="${3:-30}" cid ip
  local deadline=$((SECONDS + timeout))
  until cid=$(dc_net "${org}" ps -q "${svc}" 2>/dev/null) && [ -n "${cid}" ] \
      && ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "${cid}" 2>/dev/null) \
      && [ -n "${ip}" ] && timeout 1 bash -c "echo > /dev/tcp/${ip}/9999" 2>/dev/null; do
    [ ${SECONDS} -ge ${deadline} ] && return 1
    sleep 1
  done
  return 0
}

_deployCCAll() {
  section "Building + packaging chaincodes"
  ccBuildImages
  BUILD_CC_IMAGES=no ccPackageAll     # images just built; only package + write IDs
  section "Starting CCaaS containers with real package IDs"
  _startCC
  local orch; orch="$(topo_orchestrator)"
  local svc
  for svc in "${CC_SERVICES[@]}"; do
    info "waiting for ${svc} on ${orch}..."
    _waitCCReady "${orch}" "${svc}" 30 || die "${svc} did not start within 30s"
  done
  ccInstallApproveAllThenCommit
  section "All chaincodes deployed"
}

upOrg() {
  local org="$1"; _orgKnown "${org}" || die "unknown org '${org}' (valid: $(topo_orgs | tr '\n' ' '))"
  ensurePublicNet
  section "Starting ${org} fabric stack"
  dc_net "${org}" up -d
  info "${org} up — './network.sh status' to inspect."
}

_up() {
  checkBinaries
  ensurePublicNet
  ensureHostsEntry
  section "Building chaincode images (needed before any CCaaS container starts)"
  ccBuildImages

  startCAs
  generateAllCrypto

  section "Starting each org's fabric stack (peer, orderer, couch, cc) — org by org"
  local org
  for org in $(topo_orgs); do info "── ${org} ──"; dc_net "${org}" up -d; done

  info "Waiting 10s for containers to stabilise..."
  sleep 10

  section "Channel setup"
  assembleGenesis
  joinAllOrderers
  joinAllPeers

  BUILD_CC_IMAGES=no ccPackageAll
  section "Recreating CCaaS containers with real package IDs"
  _startCC
  local orch svc; orch="$(topo_orchestrator)"
  for svc in "${CC_SERVICES[@]}"; do
    info "waiting for ${svc} on ${orch}..."
    _waitCCReady "${orch}" "${svc}" 30 || die "${svc} did not start within 30s"
  done
  ccInstallApproveAllThenCommit

  section "Network is UP"
  info "Channel:    ${CHANNEL_NAME}"
  info "Chaincodes: policy · entitlement · subsidy"
  info "Next: ./run-stack.sh  (backends → frontends)"
}

downOrg() {
  local org="$1"; _orgKnown "${org}" || die "unknown org '${org}'"
  warn "Stopping ${org}..."
  dc_org "${org}" down --volumes --remove-orphans 2>/dev/null || true
  info "${org} is DOWN."
}
downAll() {
  warn "Stopping all org stacks..."
  local org
  for org in $(topo_orgs); do dc_org "${org}" down --volumes --remove-orphans 2>/dev/null || true; done
  docker network rm fabric-public >/dev/null 2>&1 || true
  info "Network is DOWN."
}
_down() {
  local arg="${1:-}"
  if [ "${arg}" = "--clean" ]; then
    downAll
    section "Cleaning generated crypto + artifacts"
    cleanCrypto
  elif [ -n "${arg}" ]; then downOrg "${arg}"
  else downAll; fi
}

# ─── entry point ──────────────────────────────────────────────────────────────
COMMAND="${1:-help}"; shift || true
case "${COMMAND}" in
  up)           if [ -n "${1:-}" ]; then upOrg "$1"; else _up; fi ;;
  down)         _down "${1:-}" ;;
  status)       networkStatus ;;
  inspect)      networkInspect ;;
  logs)         networkLogs "${1:-}" "${2:-}" ;;
  crypto)       _crypto ;;
  createChannel) checkBinaries; assembleGenesis; joinAllOrderers; joinAllPeers ;;
  channel-info) checkBinaries; channelInfo ;;
  deployCC)     checkBinaries; _deployCCAll ;;
  farmer)       checkBinaries; farmerCommand "$@" ;;
  help|*)       grep '^#' "$0" | grep -v '^#!/' | sed 's/^# \{0,1\}//' ;;
esac
