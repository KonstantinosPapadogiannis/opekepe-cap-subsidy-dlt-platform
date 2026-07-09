#!/bin/bash
# network.sh — OPEKEPE-HLF network management entry point.
#
# Per-organisation model: every org is its OWN docker compose PROJECT
# (network/compose/<org>.yaml) brought up independently, exactly as it would run
# on its own machine in production. Orgs talk to each other only over the shared
# EXTERNAL network 'fabric-public'; each org's CA/CouchDB/CC stay on its private
# <org>-internal network.
#
# Usage:
#   ./network.sh up                 Bring up ALL orgs (org-by-org) + channel + chaincode
#   ./network.sh up <org>           Bring up ONE org's containers only (crypto must exist)
#   ./network.sh down [--clean]     Tear down ALL orgs (--clean also removes crypto)
#   ./network.sh down <org>         Tear down ONE org's containers
#   ./network.sh status             Containers + Docker networks
#   ./network.sh inspect            Topology: who talks to whom
#   ./network.sh logs <service>     Tail container logs (e.g. peer0.opekepe)
#   ./network.sh channel-info       Block height per peer + committed chaincodes
#   ./network.sh crypto             Generate crypto only (start CAs → crypto → stop CAs)
#   ./network.sh createChannel      Genesis block + orderer/peer join (single machine, localhost)
#   ./network.sh createChannelDistributed   Genesis block + join via Tailscale hostnames
#   ./network.sh deployCC                    Re-deploy all chaincodes (channel must exist)
#   ./network.sh deployCC <name>             Re-build image + restart CCaaS containers for one chaincode
#   ./network.sh deployCC <name> --upgrade   Also bump sequence + install/approve/commit
#   ./network.sh farmer <subcmd>             Farmer CA + on-chain enrollment (run without args for help)

set -euo pipefail

# ─── Paths ────────────────────────────────────────────────────────────────────

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ROOT_DIR="$(cd "${NETWORK_DIR}/.." && pwd)"
CHAINCODE_DIR="${ROOT_DIR}/chaincodes"
ORGANIZATIONS_DIR="${NETWORK_DIR}/organizations"
COMPOSE_DIR="${NETWORK_DIR}/compose"

export FABRIC_CFG_PATH="${NETWORK_DIR}"
export CHANNEL_NAME="${CHANNEL_NAME:-subsidychannel}"

# Fabric binaries: look in project bin/, fabric-samples/bin/, then PATH
for bin_path in "${ROOT_DIR}/bin" "${ROOT_DIR}/fabric-samples/bin"; do
  [ -d "${bin_path}" ] && export PATH="${bin_path}:${PATH}" && break
done

# Go toolchain: chaincode builds shell out to 'go'. If it's not already on PATH
# (e.g. login shell didn't export it), look in the common install locations.
if ! command -v go >/dev/null 2>&1; then
  for go_path in /usr/local/go/bin "${HOME}/go/bin" /usr/lib/go/bin; do
    [ -x "${go_path}/go" ] && export PATH="${go_path}:${PATH}" && break
  done
fi

# Load .env (ports, versions, project name)
set -a; source "${NETWORK_DIR}/.env"; set +a

# ─── Per-org topology + compose helpers ───────────────────────────────────────
# Every org is its own compose project. --project-directory keeps the relative
# paths inside compose/<org>.yaml (./organizations, ../backends) resolving from
# NETWORK_DIR, identical to the old monolithic compose.

ORGS=(opekepe aade regional ministry bank euobserver)
ORDERER_ORGS=(opekepe aade regional ministry)   # SmartBFT consenters
export ORGS ORDERER_ORGS

# dc_org <org> <docker-compose args...>
dc_org() {
  local org="$1"; shift
  docker compose -p "${org}" \
    --project-directory "${NETWORK_DIR}" \
    --env-file "${NETWORK_DIR}/.env" \
    -f "${COMPOSE_DIR}/${org}.yaml" "$@"
}
export -f dc_org

# ensurePublicNet — the shared inter-org network is 'external' in every per-org
# compose file, so it must exist before any org comes up. Created once here.
ensurePublicNet() {
  docker network inspect fabric-public >/dev/null 2>&1 && return 0
  info "Creating shared external network 'fabric-public'"
  docker network create fabric-public >/dev/null
}

# ─── Library modules ──────────────────────────────────────────────────────────

source "${SCRIPT_DIR}/lib/utils.sh"
source "${SCRIPT_DIR}/lib/crypto.sh"
source "${SCRIPT_DIR}/lib/channel.sh"
source "${SCRIPT_DIR}/lib/chaincode.sh"
source "${SCRIPT_DIR}/lib/farmer.sh"
source "${SCRIPT_DIR}/lib/observability.sh"

# ─── CA lifecycle (crypto generation) ─────────────────────────────────────────

_prepareTree() {
  mkdir -p "${NETWORK_DIR}/organizations/fabric-ca"/{opekepe,aade,regional,ministry,bank,euobserver}
}

startCAs() {
  ensurePublicNet
  section "Starting Fabric CA containers (per-org)"
  local org
  for org in "${ORGS[@]}"; do
    dc_org "${org}" up -d "ca.${org}"
  done
}

stopCAs() {
  section "Stopping CA containers (crypto materials preserved)"
  local org
  for org in "${ORGS[@]}"; do
    dc_org "${org}" rm -sf "ca.${org}" >/dev/null 2>&1 || true
  done
}

# ─── Commands ─────────────────────────────────────────────────────────────────

_crypto() {
  checkBinaries
  _prepareTree
  startCAs
  section "Generating crypto materials"
  generateCrypto
  stopCAs
  section "Crypto generation DONE"
  info "Materials: ${NETWORK_DIR}/organizations/"
}

# Bring up a single org's core stack (ca, couchdb, peer, [orderer]).
# Chaincode + backend stay behind their compose profiles (started by deployCC).
upOrg() {
  local org="$1"
  _orgKnown "${org}" || die "unknown org '${org}' (valid: ${ORGS[*]})"
  ensurePublicNet
  section "Starting ${org} stack"
  dc_org "${org}" up -d
  info "  ${org} up. './network.sh status' to inspect."
}

_up() {
  checkBinaries
  _prepareTree
  startCAs
  section "Generating crypto materials"
  generateCrypto

  section "Starting each org's stack (peers, orderers, CouchDB) — org by org"
  local org
  for org in "${ORGS[@]}"; do
    info "── ${org} ──"
    dc_org "${org}" up -d
  done

  info "Waiting 10s for containers to stabilise..."
  sleep 10

  section "Channel setup"
  generateGenesisBlock
  joinOrderers
  joinAllPeers

  section "Chaincode"
  buildChaincodeImages
  deployAllChaincodes

  section "Network is UP"
  info "Channel:    ${CHANNEL_NAME}"
  info "Chaincodes: policy-chaincode | entitlement-chaincode | subsidy-chaincode"
  info "Run './network.sh status' to see running containers."
}

downOrg() {
  local org="$1"
  _orgKnown "${org}" || die "unknown org '${org}' (valid: ${ORGS[*]})"
  warn "Stopping ${org} containers..."
  dc_org "${org}" down --volumes --remove-orphans 2>/dev/null || true
  info "${org} is DOWN."
}

downAll() {
  warn "Stopping all org stacks..."
  local org
  for org in "${ORGS[@]}"; do
    dc_org "${org}" down --volumes --remove-orphans 2>/dev/null || true
  done
  # fabric-public is external — compose won't remove it; do it explicitly.
  docker network rm fabric-public >/dev/null 2>&1 || true
  info "Network is DOWN."
}

_down() {
  local arg="${1:-}"
  if [ "${arg}" = "--clean" ]; then
    downAll
    section "Cleaning generated crypto materials and artifacts"
    cleanCrypto
  elif [ -n "${arg}" ]; then
    downOrg "${arg}"
  else
    downAll
  fi
}

_orgKnown() {
  local o
  for o in "${ORGS[@]}"; do [ "$o" = "$1" ] && return 0; done
  return 1
}

# ─── Entry point ──────────────────────────────────────────────────────────────

COMMAND="${1:-help}"
shift || true

case "${COMMAND}" in
  up)
    if [ -n "${1:-}" ]; then upOrg "$1"; else _up; fi ;;
  down)         _down "${1:-}" ;;
  status)       networkStatus ;;
  inspect)      networkInspect ;;
  logs)         networkLogs "${1:-}" ;;
  channel-info) checkBinaries; channelInfo ;;
  crypto)       _crypto ;;
  createChannel)checkBinaries; generateGenesisBlock; joinOrderers; joinAllPeers ;;
  createChannelDistributed)
    checkBinaries; generateGenesisBlock; joinOrderersDistributed; joinAllPeersDistributed ;;

  deployCC)
    checkBinaries
    if [ "${1:-}" = "" ]; then
      buildChaincodeImages
      deployAllChaincodes
    else
      deploySingleChaincode "$@"
    fi
    ;;
  farmer)       checkBinaries; farmerCommand "$@" ;;
  help|*)
    grep '^#' "$0" | grep -v '^#!/' | sed 's/^# \{0,1\}//'
    ;;
esac
