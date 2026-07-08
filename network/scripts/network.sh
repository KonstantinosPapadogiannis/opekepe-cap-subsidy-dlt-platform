#!/bin/bash
# network.sh — OPEKEPE-HLF network management entry point.
#
# Usage:
#   ./network.sh up              Bring up the full network (single machine)
#   ./network.sh down [--clean]  Tear down (--clean removes crypto + artifacts)
#   ./network.sh status          Containers + Docker networks
#   ./network.sh inspect         Topology: who talks to whom
#   ./network.sh logs <service>  Tail container logs
#   ./network.sh channel-info    Block height per peer + committed chaincodes
#   ./network.sh crypto          Generate crypto only (start CAs → crypto → stop CAs)
#   ./network.sh createChannel   Genesis block + orderer/peer join (single machine, localhost)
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
CHAINCODE_DIR="${ROOT_DIR}/chaincode"
ORGANIZATIONS_DIR="${NETWORK_DIR}/organizations"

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

# ─── Library modules ──────────────────────────────────────────────────────────

source "${SCRIPT_DIR}/lib/utils.sh"
source "${SCRIPT_DIR}/lib/crypto.sh"
source "${SCRIPT_DIR}/lib/channel.sh"
source "${SCRIPT_DIR}/lib/chaincode.sh"
source "${SCRIPT_DIR}/lib/farmer.sh"
source "${SCRIPT_DIR}/lib/observability.sh"

# ─── Commands ─────────────────────────────────────────────────────────────────

_crypto() {
  checkBinaries

  section "Preparing directory tree"
  mkdir -p "${NETWORK_DIR}/organizations/fabric-ca"/{opekepe,aade,regional,ministry,bank,euobserver}

  section "Starting Fabric CA containers"
  docker compose --env-file "${NETWORK_DIR}/.env" \
    -f "${NETWORK_DIR}/docker-compose.yaml" \
    up -d ca.opekepe ca.aade ca.regional ca.ministry ca.bank ca.euobserver

  section "Generating crypto materials"
  generateCrypto

  section "Stopping CA containers (crypto materials preserved)"
  docker compose --env-file "${NETWORK_DIR}/.env" \
    -f "${NETWORK_DIR}/docker-compose.yaml" \
    stop ca.opekepe ca.aade ca.regional ca.ministry ca.bank ca.euobserver
  docker compose --env-file "${NETWORK_DIR}/.env" \
    -f "${NETWORK_DIR}/docker-compose.yaml" \
    rm -f ca.opekepe ca.aade ca.regional ca.ministry ca.bank ca.euobserver

  section "Crypto generation DONE"
  info "Materials: ${NETWORK_DIR}/organizations/"
  info "Next step: ./deploy/docker/build-and-ship.sh"
}

_up() {
  checkBinaries

  section "Preparing directory tree"
  mkdir -p "${NETWORK_DIR}/organizations/fabric-ca"/{opekepe,aade,regional,ministry,bank,euobserver}

  section "Starting Fabric CA containers"
  docker compose --env-file "${NETWORK_DIR}/.env" \
    -f "${NETWORK_DIR}/docker-compose.yaml" \
    up -d ca.opekepe ca.aade ca.regional ca.ministry ca.bank ca.euobserver

  section "Generating crypto materials"
  generateCrypto

  section "Starting peers, orderers, CouchDB"
  docker compose --env-file "${NETWORK_DIR}/.env" \
    -f "${NETWORK_DIR}/docker-compose.yaml" \
    up -d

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

_down() {
  warn "Stopping all containers..."
  docker compose --env-file "${NETWORK_DIR}/.env" \
    -f "${NETWORK_DIR}/docker-compose.yaml" \
    down --volumes --remove-orphans 2>/dev/null || true

  if [ "${1:-}" = "--clean" ]; then
    section "Cleaning generated crypto materials and artifacts"
    cleanCrypto
  fi
  info "Network is DOWN."
}

# ─── Entry point ──────────────────────────────────────────────────────────────

COMMAND="${1:-help}"
shift || true

case "${COMMAND}" in
  up)           _up ;;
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
