#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ROOT_DIR="$(cd "${NETWORK_DIR}/.." && pwd)"
CHANNEL_NAME="subsidychannel"
CHAINCODE_DIR="${ROOT_DIR}/chaincode"

# Load env
set -a; source "${NETWORK_DIR}/.env"; set +a

# Fabric binaries: check ../bin, ../fabric-samples/bin, then PATH
if [ -d "${ROOT_DIR}/bin" ]; then
  export PATH="${ROOT_DIR}/bin:${PATH}"
elif [ -d "${ROOT_DIR}/fabric-samples/bin" ]; then
  export PATH="${ROOT_DIR}/fabric-samples/bin:${PATH}"
fi

# configtxgen needs configtx.yaml → NETWORK_DIR
# peer needs core.yaml → fabric-samples/config (or ../config)
export FABRIC_CFG_PATH="${NETWORK_DIR}"

PEER_CFG_PATH="${ROOT_DIR}/fabric-samples/config"
if [ ! -f "${PEER_CFG_PATH}/core.yaml" ] && [ -f "${ROOT_DIR}/config/core.yaml" ]; then
  PEER_CFG_PATH="${ROOT_DIR}/config"
fi

# Wrapper: run peer with correct core.yaml path
peer() { FABRIC_CFG_PATH="${PEER_CFG_PATH}" command peer "$@"; }

C_RED='\033[0;31m'
C_GREEN='\033[0;32m'
C_YELLOW='\033[1;33m'
C_NC='\033[0m'

info()  { echo -e "${C_GREEN}[INFO]${C_NC}  $*"; }
warn()  { echo -e "${C_YELLOW}[WARN]${C_NC}  $*"; }
error() { echo -e "${C_RED}[ERROR]${C_NC} $*" >&2; }

checkBinaries() {
  local MISSING=0
  for bin in peer osnadmin configtxgen fabric-ca-client; do
    if ! command -v "${bin}" &>/dev/null; then
      warn "'${bin}' not found in PATH."
      MISSING=$((MISSING+1))
    fi
  done
  if [ "${MISSING}" -gt 0 ]; then
    error "Missing Fabric binaries. Install with:"
    error "  curl -sSL https://bit.ly/2ysbOFE | bash -s -- 3.0.0 1.5.12"
    exit 1
  fi
}

# ─── Channel creation ────────────────────────────────────────────────────────────

generateGenesisBlock() {
  info "Generating genesis block for ${CHANNEL_NAME}..."
  mkdir -p "${NETWORK_DIR}/channel-artifacts"
  configtxgen \
    -profile SubsidyChannel \
    -outputBlock "${NETWORK_DIR}/channel-artifacts/${CHANNEL_NAME}.block" \
    -channelID "${CHANNEL_NAME}"
  info "Genesis block: channel-artifacts/${CHANNEL_NAME}.block"
}

joinOrderers() {
  info "Joining orderers to channel ${CHANNEL_NAME}..."
  local GENESIS_BLOCK="${NETWORK_DIR}/channel-artifacts/${CHANNEL_NAME}.block"

  for ORG_INFO in \
    "opekepe:7053:OpekepeMSP" \
    "aade:8053:AAADEMSP" \
    "regional:9053:RegionalMSP" \
    "ministry:10053:MinistryMSP"
  do
    IFS=':' read -r ORG ADMIN_PORT MSP_DIR <<< "${ORG_INFO}"
    local ORDERER_HOST="orderer0.${ORG}"
    local TLS_DIR="${NETWORK_DIR}/organizations/${MSP_DIR}/orderers/${ORDERER_HOST}/tls"
    local ADMIN_MSP="${NETWORK_DIR}/organizations/${MSP_DIR}/users/Admin@${ORG}/msp"

    info "  Joining orderer0.${ORG} (admin port ${ADMIN_PORT})..."
    osnadmin channel join \
      --channelID "${CHANNEL_NAME}" \
      --config-block "${GENESIS_BLOCK}" \
      -o "localhost:${ADMIN_PORT}" \
      --ca-file "${TLS_DIR}/ca.crt" \
      --client-cert "${TLS_DIR}/server.crt" \
      --client-key "${TLS_DIR}/server.key"
  done
  info "All orderers joined."
}

joinPeer() {
  local ORG=$1
  local MSPID=$2
  local PEER_HOST=$3
  local PEER_PORT=$4
  local MSP_DIR_NAME=$5

  local PEER_TLS="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/peers/${PEER_HOST}/tls"
  local ADMIN_MSP="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/users/Admin@${ORG}/msp"

  info "  Joining ${PEER_HOST} to ${CHANNEL_NAME}..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${MSPID}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${PEER_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${ADMIN_MSP}" \
  CORE_PEER_ADDRESS="localhost:${PEER_PORT}" \
  peer channel join \
    -b "${NETWORK_DIR}/channel-artifacts/${CHANNEL_NAME}.block"
}

joinAllPeers() {
  info "Joining peers to channel ${CHANNEL_NAME}..."
  # Sleep briefly to let orderers establish leadership
  sleep 5

  joinPeer opekepe   OpekepeMSP    peer0.opekepe    7051  OpekepeMSP
  joinPeer aade      AAADEMSP      peer0.aade       8051  AAADEMSP
  joinPeer regional  RegionalMSP   peer0.regional   9051  RegionalMSP
  joinPeer ministry  MinistryMSP   peer0.ministry   10051 MinistryMSP
  joinPeer bank      BankMSP       peer0.bank       11051 BankMSP
  joinPeer euobserver EUObserverMSP peer0.euobserver 12051 EUObserverMSP

  info "All peers joined."
}

setAnchorPeers() {
  info "Setting anchor peers..."
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "aade:AAADEMSP:8051:AAADEMSP" \
    "regional:RegionalMSP:9051:RegionalMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP" \
    "bank:BankMSP:11051:BankMSP" \
    "euobserver:EUObserverMSP:12051:EUObserverMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    local PEER_TLS="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/peers/peer0.${ORG}/tls"
    local ADMIN_MSP="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/users/Admin@${ORG}/msp"

    # Fetch channel config
    CORE_PEER_TLS_ENABLED=true \
    CORE_PEER_LOCALMSPID="${MSPID}" \
    CORE_PEER_TLS_ROOTCERT_FILE="${PEER_TLS}/ca.crt" \
    CORE_PEER_MSPCONFIGPATH="${ADMIN_MSP}" \
    CORE_PEER_ADDRESS="localhost:${PEER_PORT}" \
    peer channel update \
      -o localhost:7050 \
      --ordererTLSHostnameOverride orderer0.opekepe \
      -c "${CHANNEL_NAME}" \
      -f "${NETWORK_DIR}/channel-artifacts/${ORG}anchors.tx" \
      --tls \
      --cafile "${NETWORK_DIR}/organizations/OpekepeMSP/orderers/orderer0.opekepe/tls/ca.crt" \
      2>/dev/null || warn "  Anchor peer update skipped for ${ORG} (no anchor tx file)"
  done
}

# ─── Chaincode lifecycle ─────────────────────────────────────────────────────────

packageChaincode() {
  local CC_NAME=$1
  local CC_VERSION=$2

  info "Packaging ${CC_NAME} v${CC_VERSION}..."
  mkdir -p "${NETWORK_DIR}/channel-artifacts/packages"

  peer lifecycle chaincode package \
    "${NETWORK_DIR}/channel-artifacts/packages/${CC_NAME}.tar.gz" \
    --path "${CHAINCODE_DIR}/${CC_NAME}" \
    --lang golang \
    --label "${CC_NAME}_${CC_VERSION}"
}

installChaincode() {
  local CC_NAME=$1
  local ORG=$2
  local MSPID=$3
  local PEER_PORT=$4
  local MSP_DIR_NAME=$5

  local PEER_TLS="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/peers/peer0.${ORG}/tls"
  local ADMIN_MSP="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/users/Admin@${ORG}/msp"

  info "  Installing ${CC_NAME} on peer0.${ORG}..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${MSPID}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${PEER_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${ADMIN_MSP}" \
  CORE_PEER_ADDRESS="localhost:${PEER_PORT}" \
  peer lifecycle chaincode install \
    "${NETWORK_DIR}/channel-artifacts/packages/${CC_NAME}.tar.gz"
}

queryInstalledPackageID() {
  local CC_NAME=$1
  local CC_VERSION=$2
  local PEER_TLS=$3
  local ADMIN_MSP=$4
  local PEER_PORT=$5
  local MSPID=$6

  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${MSPID}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${PEER_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${ADMIN_MSP}" \
  CORE_PEER_ADDRESS="localhost:${PEER_PORT}" \
  peer lifecycle chaincode queryinstalled 2>/dev/null \
    | grep "${CC_NAME}_${CC_VERSION}" \
    | sed 's/.*Package ID: \(.*\), Label:.*/\1/'
}

approveChaincode() {
  local CC_NAME=$1
  local CC_VERSION=$2
  local CC_SEQUENCE=$3
  local CC_POLICY=$4
  local ORG=$5
  local MSPID=$6
  local PEER_PORT=$7
  local MSP_DIR_NAME=$8
  local COLLECTIONS_CONFIG=${9:-""}

  local PEER_TLS="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/peers/peer0.${ORG}/tls"
  local ADMIN_MSP="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/users/Admin@${ORG}/msp"
  local ORDERER_TLS="${NETWORK_DIR}/organizations/OpekepeMSP/orderers/orderer0.opekepe/tls"

  local PACKAGE_ID
  PACKAGE_ID=$(queryInstalledPackageID "${CC_NAME}" "${CC_VERSION}" \
    "${PEER_TLS}" "${ADMIN_MSP}" "${PEER_PORT}" "${MSPID}")

  info "  Approving ${CC_NAME} for ${ORG} (package: ${PACKAGE_ID})..."

  local COLLECTIONS_FLAG=""
  if [ -n "${COLLECTIONS_CONFIG}" ]; then
    COLLECTIONS_FLAG="--collections-config ${COLLECTIONS_CONFIG}"
  fi

  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${MSPID}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${PEER_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${ADMIN_MSP}" \
  CORE_PEER_ADDRESS="localhost:${PEER_PORT}" \
  peer lifecycle chaincode approveformyorg \
    -o localhost:7050 \
    --ordererTLSHostnameOverride orderer0.opekepe \
    --channelID "${CHANNEL_NAME}" \
    --name "${CC_NAME}" \
    --version "${CC_VERSION}" \
    --package-id "${PACKAGE_ID}" \
    --sequence "${CC_SEQUENCE}" \
    --signature-policy "${CC_POLICY}" \
    --tls \
    --cafile "${ORDERER_TLS}/ca.crt" \
    ${COLLECTIONS_FLAG}
}

commitChaincode() {
  local CC_NAME=$1
  local CC_VERSION=$2
  local CC_SEQUENCE=$3
  local CC_POLICY=$4
  local COLLECTIONS_CONFIG=${5:-""}

  local ORDERER_TLS="${NETWORK_DIR}/organizations/OpekepeMSP/orderers/orderer0.opekepe/tls"

  info "Committing ${CC_NAME} v${CC_VERSION} to channel..."

  # Gather --peerAddresses and --tlsRootCertFiles for all endorsing orgs
  local PEER_ARGS=""
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "aade:AAADEMSP:8051:AAADEMSP" \
    "regional:RegionalMSP:9051:RegionalMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    local PEER_TLS="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/peers/peer0.${ORG}/tls"
    PEER_ARGS="${PEER_ARGS} --peerAddresses localhost:${PEER_PORT} --tlsRootCertFiles ${PEER_TLS}/ca.crt"
  done

  local COLLECTIONS_FLAG=""
  if [ -n "${COLLECTIONS_CONFIG}" ]; then
    COLLECTIONS_FLAG="--collections-config ${COLLECTIONS_CONFIG}"
  fi

  local OPEKEPE_TLS="${NETWORK_DIR}/organizations/OpekepeMSP/peers/peer0.opekepe/tls"
  local OPEKEPE_ADMIN_MSP="${NETWORK_DIR}/organizations/OpekepeMSP/users/Admin@opekepe/msp"

  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="OpekepeMSP" \
  CORE_PEER_TLS_ROOTCERT_FILE="${OPEKEPE_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${OPEKEPE_ADMIN_MSP}" \
  CORE_PEER_ADDRESS="localhost:7051" \
  peer lifecycle chaincode commit \
    -o localhost:7050 \
    --ordererTLSHostnameOverride orderer0.opekepe \
    --channelID "${CHANNEL_NAME}" \
    --name "${CC_NAME}" \
    --version "${CC_VERSION}" \
    --sequence "${CC_SEQUENCE}" \
    --signature-policy "${CC_POLICY}" \
    --tls \
    --cafile "${ORDERER_TLS}/ca.crt" \
    ${PEER_ARGS} \
    ${COLLECTIONS_FLAG}

  info "${CC_NAME} committed successfully."
}

# ─── Deploy all 3 chaincodes ─────────────────────────────────────────────────────

deployAllChaincodes() {
  local CC_VERSION="1.0"
  local CC_SEQUENCE="1"

  # Endorsement policies
  local ENT_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer')"
  local SUB_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer','BankMSP.peer')"
  local POL_POLICY="AND('OpekepeMSP.peer','MinistryMSP.peer')"

  # ── entitlement-chaincode ──
  info "=== Deploying entitlement-chaincode ==="
  packageChaincode "entitlement-chaincode" "${CC_VERSION}"

  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "aade:AAADEMSP:8051:AAADEMSP" \
    "regional:RegionalMSP:9051:RegionalMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    installChaincode "entitlement-chaincode" "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}"
  done

  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "aade:AAADEMSP:8051:AAADEMSP" \
    "regional:RegionalMSP:9051:RegionalMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    approveChaincode "entitlement-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${ENT_POLICY}" \
      "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}" \
      "${CHAINCODE_DIR}/entitlement-chaincode/collections_config.json"
  done

  commitChaincode "entitlement-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${ENT_POLICY}" \
    "${CHAINCODE_DIR}/entitlement-chaincode/collections_config.json"

  # ── subsidy-chaincode ──
  info "=== Deploying subsidy-chaincode ==="
  packageChaincode "subsidy-chaincode" "${CC_VERSION}"

  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "aade:AAADEMSP:8051:AAADEMSP" \
    "regional:RegionalMSP:9051:RegionalMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP" \
    "bank:BankMSP:11051:BankMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    installChaincode "subsidy-chaincode" "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}"
  done

  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "aade:AAADEMSP:8051:AAADEMSP" \
    "regional:RegionalMSP:9051:RegionalMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP" \
    "bank:BankMSP:11051:BankMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    approveChaincode "subsidy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${SUB_POLICY}" \
      "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}" \
      "${CHAINCODE_DIR}/subsidy-chaincode/collections_config.json"
  done

  commitChaincode "subsidy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${SUB_POLICY}" \
    "${CHAINCODE_DIR}/subsidy-chaincode/collections_config.json"

  # ── policy-chaincode ──
  info "=== Deploying policy-chaincode ==="
  packageChaincode "policy-chaincode" "${CC_VERSION}"

  # policy-chaincode needs to be installed on orgs that endorse it: OPEKEPE + Ministry
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    installChaincode "policy-chaincode" "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}"
  done

  # All orgs that participate in the channel must approve
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "aade:AAADEMSP:8051:AAADEMSP" \
    "regional:RegionalMSP:9051:RegionalMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP" \
    "bank:BankMSP:11051:BankMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    approveChaincode "policy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${POL_POLICY}" \
      "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}"
  done

  local POL_COMMIT_PEER_ARGS=""
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:OpekepeMSP" \
    "ministry:MinistryMSP:10051:MinistryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    local PEER_TLS="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/peers/peer0.${ORG}/tls"
    POL_COMMIT_PEER_ARGS="${POL_COMMIT_PEER_ARGS} --peerAddresses localhost:${PEER_PORT} --tlsRootCertFiles ${PEER_TLS}/ca.crt"
  done

  # policy-chaincode commit uses AND policy — commit explicitly with OPEKEPE+Ministry peers
  local ORDERER_TLS="${NETWORK_DIR}/organizations/OpekepeMSP/orderers/orderer0.opekepe/tls"
  local OPEKEPE_TLS="${NETWORK_DIR}/organizations/OpekepeMSP/peers/peer0.opekepe/tls"
  local OPEKEPE_ADMIN_MSP="${NETWORK_DIR}/organizations/OpekepeMSP/users/Admin@opekepe/msp"

  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="OpekepeMSP" \
  CORE_PEER_TLS_ROOTCERT_FILE="${OPEKEPE_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${OPEKEPE_ADMIN_MSP}" \
  CORE_PEER_ADDRESS="localhost:7051" \
  peer lifecycle chaincode commit \
    -o localhost:7050 \
    --ordererTLSHostnameOverride orderer0.opekepe \
    --channelID "${CHANNEL_NAME}" \
    --name "policy-chaincode" \
    --version "${CC_VERSION}" \
    --sequence "${CC_SEQUENCE}" \
    --signature-policy "${POL_POLICY}" \
    --tls \
    --cafile "${ORDERER_TLS}/ca.crt" \
    ${POL_COMMIT_PEER_ARGS}

  info "All 3 chaincodes deployed."
}

# ─── Network up / down ───────────────────────────────────────────────────────────

networkUp() {
  checkBinaries

  # Pre-create org directories as current user so Docker doesn't create them as root
  info "Creating organization directories..."
  for ORG in opekepe aade regional ministry bank euobserver; do
    mkdir -p "${NETWORK_DIR}/organizations/fabric-ca/${ORG}"
  done
  mkdir -p "${NETWORK_DIR}/channel-artifacts/packages"

  info "Starting Fabric CA containers..."
  docker compose --env-file "${NETWORK_DIR}/.env" -f "${NETWORK_DIR}/docker-compose.yaml" \
    up -d ca.opekepe ca.aade ca.regional ca.ministry ca.bank ca.euobserver

  info "Generating crypto materials..."
  bash "${SCRIPT_DIR}/crypto-config.sh"

  info "Starting peer, orderer, and CouchDB containers..."
  docker compose --env-file "${NETWORK_DIR}/.env" -f "${NETWORK_DIR}/docker-compose.yaml" \
    up -d

  info "Waiting for containers to be ready (10s)..."
  sleep 10

  generateGenesisBlock
  joinOrderers
  joinAllPeers
  deployAllChaincodes

  info ""
  info "════════════════════════════════════════════════"
  info "  Network is UP — channel: ${CHANNEL_NAME}"
  info "  Chaincodes: entitlement | subsidy | policy"
  info "════════════════════════════════════════════════"
}

networkDown() {
  warn "Stopping network and removing containers..."
  docker compose --env-file "${NETWORK_DIR}/.env" -f "${NETWORK_DIR}/docker-compose.yaml" \
    down --volumes --remove-orphans 2>/dev/null || true

  # Remove chaincode Docker images
  docker images -a | grep "dev-peer" | awk '{print $3}' | xargs docker rmi -f 2>/dev/null || true

  if [ "${1:-}" = "--clean" ]; then
    warn "Removing generated crypto materials and artifacts..."
    rm -rf \
      "${NETWORK_DIR}/organizations/OpekepeMSP" \
      "${NETWORK_DIR}/organizations/AAADEMSP" \
      "${NETWORK_DIR}/organizations/RegionalMSP" \
      "${NETWORK_DIR}/organizations/MinistryMSP" \
      "${NETWORK_DIR}/organizations/BankMSP" \
      "${NETWORK_DIR}/organizations/EUObserverMSP" \
      "${NETWORK_DIR}/organizations/fabric-ca" \
      "${NETWORK_DIR}/channel-artifacts"
  fi

  info "Network is DOWN."
}

networkStatus() {
  docker compose --env-file "${NETWORK_DIR}/.env" -f "${NETWORK_DIR}/docker-compose.yaml" ps
}

# ─── Entry point ────────────────────────────────────────────────────────────────

COMMAND="${1:-help}"

case "${COMMAND}" in
  up)
    networkUp
    ;;
  down)
    networkDown "${2:-}"
    ;;
  status)
    networkStatus
    ;;
  deployCC)
    checkBinaries
    deployAllChaincodes
    ;;
  createChannel)
    checkBinaries
    generateGenesisBlock
    joinOrderers
    joinAllPeers
    ;;
  help|*)
    echo "Usage: $0 <command> [options]"
    echo ""
    echo "Commands:"
    echo "  up              Start network, generate crypto, create channel, deploy chaincodes"
    echo "  down [--clean]  Stop network (--clean also removes crypto materials and artifacts)"
    echo "  status          Show container status"
    echo "  createChannel   Generate genesis block and join orderers/peers"
    echo "  deployCC        Deploy all 3 chaincodes (assumes channel already exists)"
    echo ""
    echo "Prerequisites:"
    echo "  Fabric binaries v3.0.0 in ../bin/ or in PATH"
    echo "  Docker + Docker Compose v2"
    ;;
esac
