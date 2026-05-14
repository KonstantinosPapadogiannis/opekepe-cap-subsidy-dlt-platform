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
export FABRIC_CFG_PATH="${NETWORK_DIR}"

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
    "opekepe:7053:opekepeMSP" \
    "aade:8053:aaadeMSP" \
    "regional:9053:regionalMSP" \
    "ministry:10053:ministryMSP"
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

  joinPeer opekepe   OpekepeMSP    peer0.opekepe    7051  opekepeMSP
  joinPeer aade      AAADEMSP      peer0.aade       8051  aaadeMSP
  joinPeer regional  RegionalMSP   peer0.regional   9051  regionalMSP
  joinPeer ministry  MinistryMSP   peer0.ministry   10051 ministryMSP
  joinPeer bank      BankMSP       peer0.bank       11051 bankMSP
  joinPeer euobserver EUObserverMSP peer0.euobserver 12051 euobserverMSP

  info "All peers joined."
}

setAnchorPeers() {
  info "Setting anchor peers..."
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "aade:AAADEMSP:8051:aaadeMSP" \
    "regional:RegionalMSP:9051:regionalMSP" \
    "ministry:MinistryMSP:10051:ministryMSP" \
    "bank:BankMSP:11051:bankMSP" \
    "euobserver:EUObserverMSP:12051:euobserverMSP"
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
      --cafile "${NETWORK_DIR}/organizations/opekepeMSP/orderers/orderer0.opekepe/tls/ca.crt" \
      2>/dev/null || warn "  Anchor peer update skipped for ${ORG} (no anchor tx file)"
  done
}

# ─── Chaincode lifecycle ─────────────────────────────────────────────────────────

packageChaincode() {
  local CC_NAME=$1
  local CC_VERSION=$2
  local SERVICE_ADDR=$3   # e.g. entitlement-cc:9999 — the CCaaS service hostname:port

  info "Packaging ${CC_NAME} v${CC_VERSION} as CCaaS (target: ${SERVICE_ADDR})..."
  local PKG_BASE="${NETWORK_DIR}/channel-artifacts/packages"
  local STAGE="${PKG_BASE}/${CC_NAME}-stage"
  rm -rf "${STAGE}"
  mkdir -p "${STAGE}" "${PKG_BASE}"

  cat > "${STAGE}/connection.json" <<EOF
{
  "address": "${SERVICE_ADDR}",
  "dial_timeout": "10s",
  "tls_required": false
}
EOF
  (cd "${STAGE}" && tar -czf code.tar.gz connection.json)

  cat > "${STAGE}/metadata.json" <<EOF
{"type":"ccaas","label":"${CC_NAME}_${CC_VERSION}"}
EOF

  (cd "${STAGE}" && tar -czf "${PKG_BASE}/${CC_NAME}.tar.gz" metadata.json code.tar.gz)
  rm -rf "${STAGE}"
}

# Calculate package ID locally so we can pre-configure the chaincode service's
# CORE_CHAINCODE_ID_NAME env before installing on any peer. Deterministic.
calculatePackageID() {
  local CC_NAME=$1
  peer lifecycle chaincode calculatepackageid \
    "${NETWORK_DIR}/channel-artifacts/packages/${CC_NAME}.tar.gz" 2>/dev/null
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
  local ORDERER_TLS="${NETWORK_DIR}/organizations/opekepeMSP/orderers/orderer0.opekepe/tls"

  # Use the locally-computed package ID — it's deterministic from the tarball
  # and avoids picking up stale entries from previous install attempts.
  local PACKAGE_ID
  PACKAGE_ID=$(calculatePackageID "${CC_NAME}")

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

  local ORDERER_TLS="${NETWORK_DIR}/organizations/opekepeMSP/orderers/orderer0.opekepe/tls"

  info "Committing ${CC_NAME} v${CC_VERSION} to channel..."

  # Gather --peerAddresses and --tlsRootCertFiles for all endorsing orgs
  local PEER_ARGS=""
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "aade:AAADEMSP:8051:aaadeMSP" \
    "regional:RegionalMSP:9051:regionalMSP" \
    "ministry:MinistryMSP:10051:ministryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    local PEER_TLS="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/peers/peer0.${ORG}/tls"
    PEER_ARGS="${PEER_ARGS} --peerAddresses localhost:${PEER_PORT} --tlsRootCertFiles ${PEER_TLS}/ca.crt"
  done

  local COLLECTIONS_FLAG=""
  if [ -n "${COLLECTIONS_CONFIG}" ]; then
    COLLECTIONS_FLAG="--collections-config ${COLLECTIONS_CONFIG}"
  fi

  local OPEKEPE_TLS="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
  local OPEKEPE_ADMIN_MSP="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"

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

# ─── Build chaincode Docker images (binary + image per chaincode) ────────────────

buildChaincodeImages() {
  local CC_NAMES=("entitlement-chaincode" "subsidy-chaincode" "policy-chaincode")

  for CC_NAME in "${CC_NAMES[@]}"; do
    local CC_DIR="${CHAINCODE_DIR}/${CC_NAME}"
    local BINARY_NAME="${CC_NAME}-binary"
    local IMAGE_TAG="opekepe-hlf-${CC_NAME%-chaincode}-cc:1.0"

    info "Building ${CC_NAME} binary (Linux/amd64, static)..."
    (
      cd "${CC_DIR}" || exit 1
      CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
        go build -o "${BINARY_NAME}" .
    ) || { echo "[ERROR] go build failed for ${CC_NAME}"; exit 1; }

    info "Building ${IMAGE_TAG}..."
    docker build -t "${IMAGE_TAG}" "${CC_DIR}" >/dev/null \
      || { echo "[ERROR] docker build failed for ${IMAGE_TAG}"; exit 1; }
  done

  info "All 3 chaincode images built."
}

# ─── Deploy all 3 chaincodes ─────────────────────────────────────────────────────

deployAllChaincodes() {
  local CC_VERSION="1.0"
  local CC_SEQUENCE="1"

  # Endorsement policies
  local ENT_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer')"
  local SUB_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer','BankMSP.peer')"
  local POL_POLICY="AND('OpekepeMSP.peer','MinistryMSP.peer')"

  # ── Package all 3 chaincodes as CCaaS first, then start their services ──
  packageChaincode "entitlement-chaincode" "${CC_VERSION}" "entitlement-cc:9999"
  packageChaincode "subsidy-chaincode"     "${CC_VERSION}" "subsidy-cc:9999"
  packageChaincode "policy-chaincode"      "${CC_VERSION}" "policy-cc:9999"

  local ENT_PKG_ID SUB_PKG_ID POL_PKG_ID
  ENT_PKG_ID=$(calculatePackageID "entitlement-chaincode")
  SUB_PKG_ID=$(calculatePackageID "subsidy-chaincode")
  POL_PKG_ID=$(calculatePackageID "policy-chaincode")
  info "  entitlement package ID: ${ENT_PKG_ID}"
  info "  subsidy     package ID: ${SUB_PKG_ID}"
  info "  policy      package ID: ${POL_PKG_ID}"

  info "Starting chaincode services (CCaaS containers)..."
  ENTITLEMENT_CC_PACKAGE_ID="${ENT_PKG_ID}" \
  SUBSIDY_CC_PACKAGE_ID="${SUB_PKG_ID}" \
  POLICY_CC_PACKAGE_ID="${POL_PKG_ID}" \
  docker compose --env-file "${NETWORK_DIR}/.env" -f "${NETWORK_DIR}/docker-compose.yaml" \
    up -d entitlement-cc subsidy-cc policy-cc

  # Give chaincode services a moment to bind to :9999 before peers connect.
  sleep 3

  # ── entitlement-chaincode ──
  info "=== Deploying entitlement-chaincode ==="

  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "aade:AAADEMSP:8051:aaadeMSP" \
    "regional:RegionalMSP:9051:regionalMSP" \
    "ministry:MinistryMSP:10051:ministryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    installChaincode "entitlement-chaincode" "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}"
  done

  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "aade:AAADEMSP:8051:aaadeMSP" \
    "regional:RegionalMSP:9051:regionalMSP" \
    "ministry:MinistryMSP:10051:ministryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    approveChaincode "entitlement-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${ENT_POLICY}" \
      "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}" \
      "${CHAINCODE_DIR}/entitlement-chaincode/collections_config.json"
  done

  commitChaincode "entitlement-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${ENT_POLICY}" \
    "${CHAINCODE_DIR}/entitlement-chaincode/collections_config.json"

  # ── subsidy-chaincode ── (package already created above)
  info "=== Deploying subsidy-chaincode ==="

  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "aade:AAADEMSP:8051:aaadeMSP" \
    "regional:RegionalMSP:9051:regionalMSP" \
    "ministry:MinistryMSP:10051:ministryMSP" \
    "bank:BankMSP:11051:bankMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    installChaincode "subsidy-chaincode" "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}"
  done

  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "aade:AAADEMSP:8051:aaadeMSP" \
    "regional:RegionalMSP:9051:regionalMSP" \
    "ministry:MinistryMSP:10051:ministryMSP" \
    "bank:BankMSP:11051:bankMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    approveChaincode "subsidy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${SUB_POLICY}" \
      "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}" \
      "${CHAINCODE_DIR}/subsidy-chaincode/collections_config.json"
  done

  commitChaincode "subsidy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${SUB_POLICY}" \
    "${CHAINCODE_DIR}/subsidy-chaincode/collections_config.json"

  # ── policy-chaincode ── (package already created above)
  info "=== Deploying policy-chaincode ==="

  # policy-chaincode needs to be installed on orgs that endorse it: OPEKEPE + Ministry
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "ministry:MinistryMSP:10051:ministryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    installChaincode "policy-chaincode" "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}"
  done

  # All orgs that participate in the channel must approve
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "aade:AAADEMSP:8051:aaadeMSP" \
    "regional:RegionalMSP:9051:regionalMSP" \
    "ministry:MinistryMSP:10051:ministryMSP" \
    "bank:BankMSP:11051:bankMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    approveChaincode "policy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${POL_POLICY}" \
      "${ORG}" "${MSPID}" "${PEER_PORT}" "${MSP_DIR_NAME}"
  done

  # Note: the policy-chaincode itself uses AND(OPEKEPE,Ministry) — but the
  # _lifecycle.commit transaction (which writes the chaincode definition to the
  # channel) is governed by LifecycleEndorsement = MAJORITY Endorsement, i.e.
  # ≥4 of the 6 application orgs. So we collect peer endorsements from 4 orgs
  # for the commit itself; this is unrelated to the chaincode's runtime policy.
  local POL_COMMIT_PEER_ARGS=""
  for ORG_INFO in \
    "opekepe:OpekepeMSP:7051:opekepeMSP" \
    "aade:AAADEMSP:8051:aaadeMSP" \
    "regional:RegionalMSP:9051:regionalMSP" \
    "ministry:MinistryMSP:10051:ministryMSP"
  do
    IFS=':' read -r ORG MSPID PEER_PORT MSP_DIR_NAME <<< "${ORG_INFO}"
    local PEER_TLS="${NETWORK_DIR}/organizations/${MSP_DIR_NAME}/peers/peer0.${ORG}/tls"
    POL_COMMIT_PEER_ARGS="${POL_COMMIT_PEER_ARGS} --peerAddresses localhost:${PEER_PORT} --tlsRootCertFiles ${PEER_TLS}/ca.crt"
  done

  # policy-chaincode commit (governed by LifecycleEndorsement MAJORITY, see above)
  local ORDERER_TLS="${NETWORK_DIR}/organizations/opekepeMSP/orderers/orderer0.opekepe/tls"
  local OPEKEPE_TLS="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
  local OPEKEPE_ADMIN_MSP="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"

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

  # Pre-create CA volume dirs as the current user so Docker doesn't create them
  # as root on first bind-mount. Files written inside by the CA container will
  # still be root-owned, but the dirs themselves stay owned by the host user,
  # which is enough to read crypto materials and to clean up later without sudo.
  info "Preparing organizations directory tree..."
  mkdir -p "${NETWORK_DIR}/organizations/fabric-ca"/{opekepe,aade,regional,ministry,bank,euobserver}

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
  buildChaincodeImages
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
    local TARGETS=(
      "${NETWORK_DIR}/organizations/opekepeMSP"
      "${NETWORK_DIR}/organizations/aaadeMSP"
      "${NETWORK_DIR}/organizations/regionalMSP"
      "${NETWORK_DIR}/organizations/ministryMSP"
      "${NETWORK_DIR}/organizations/bankMSP"
      "${NETWORK_DIR}/organizations/euobserverMSP"
      "${NETWORK_DIR}/organizations/fabric-ca"
      "${NETWORK_DIR}/channel-artifacts"
    )
    # CA containers write files as root inside fabric-ca/*. The parent dirs
    # are user-owned (pre-created by networkUp), so file deletes usually work,
    # but if any nested dir was created by the CA, fall back to sudo.
    if ! rm -rf "${TARGETS[@]}" 2>/dev/null; then
      warn "Some files are root-owned (from CA container). Retrying with sudo..."
      sudo rm -rf "${TARGETS[@]}"
    fi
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
