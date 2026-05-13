#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ORGANIZATIONS_DIR="${NETWORK_DIR}/organizations"

# Look for fabric-ca-client: first in ../bin (fabric-samples install path), then PATH
if [ -f "${NETWORK_DIR}/../bin/fabric-ca-client" ]; then
  export PATH="${NETWORK_DIR}/../bin:${PATH}"
elif ! command -v fabric-ca-client &>/dev/null; then
  echo "ERROR: fabric-ca-client not found."
  echo "  Install Fabric binaries: curl -sSL https://bit.ly/2ysbOFE | bash -s -- 3.0.0 1.5.12"
  exit 1
fi

export FABRIC_CA_CLIENT_HOME="${ORGANIZATIONS_DIR}"

# ─── helpers ────────────────────────────────────────────────────────────────────

writeOrgMSPConfig() {
  local MSP_DIR=$1
  local CA_CERT_NAME=$2
  cat > "${MSP_DIR}/config.yaml" <<EOF
NodeOUs:
  Enable: true
  ClientOUIdentifier:
    Certificate: cacerts/${CA_CERT_NAME}
    OrganizationalUnitIdentifier: client
  PeerOUIdentifier:
    Certificate: cacerts/${CA_CERT_NAME}
    OrganizationalUnitIdentifier: peer
  AdminOUIdentifier:
    Certificate: cacerts/${CA_CERT_NAME}
    OrganizationalUnitIdentifier: admin
  OrdererOUIdentifier:
    Certificate: cacerts/${CA_CERT_NAME}
    OrganizationalUnitIdentifier: orderer
EOF
}

enrollIdentity() {
  local URL=$1
  local CA_NAME=$2
  local MSP_DIR=$3
  local TLS_CERTFILE=$4

  fabric-ca-client enroll \
    -u "${URL}" \
    --caname "${CA_NAME}" \
    --tls.certfiles "${TLS_CERTFILE}" \
    -M "${MSP_DIR}" 2>&1
}

registerIdentity() {
  local CA_URL=$1
  local CA_NAME=$2
  local TLS_CERTFILE=$3
  local ADMIN_MSP=$4
  local ID_NAME=$5
  local ID_SECRET=$6
  local ID_TYPE=$7

  fabric-ca-client register \
    --caname "${CA_NAME}" \
    --tls.certfiles "${TLS_CERTFILE}" \
    --id.name "${ID_NAME}" \
    --id.secret "${ID_SECRET}" \
    --id.type "${ID_TYPE}" \
    --url "${CA_URL}" \
    --mspdir "${ADMIN_MSP}" 2>&1 || true
}

waitForCA() {
  local HOST=$1
  local PORT=$2
  echo "  Waiting for CA at ${HOST}:${PORT}..."
  for i in $(seq 1 30); do
    if curl -sk "https://${HOST}:${PORT}/cainfo" >/dev/null 2>&1; then
      echo "  CA ready."
      return 0
    fi
    sleep 2
  done
  echo "ERROR: CA at ${HOST}:${PORT} did not become ready." >&2
  exit 1
}

# ─── Per-org enrollment function ────────────────────────────────────────────────
# Args: ORG_NAME  MSPID  CA_HOST  CA_PORT  HAS_ORDERER (true|false)

enrollOrg() {
  local ORG=$1
  local MSPID=$2
  local CA_HOST=$3
  local CA_PORT=$4
  local HAS_ORDERER=$5

  local MSP_DIR="${ORGANIZATIONS_DIR}/${MSPID}"
  local FABRIC_CA_DIR="${ORGANIZATIONS_DIR}/fabric-ca/${ORG}"
  local CA_CERT="${FABRIC_CA_DIR}/ca-cert.pem"

  echo ""
  echo "══════════════════════════════════════════════════"
  echo "  Enrolling org: ${ORG} (${MSPID})"
  echo "══════════════════════════════════════════════════"

  waitForCA "${CA_HOST}" "${CA_PORT}"

  # The CA server writes its own cert here after first start
  mkdir -p "${FABRIC_CA_DIR}"
  if [ ! -f "${CA_CERT}" ]; then
    # Retrieve the CA cert via info endpoint (no TLS verify needed for bootstrap)
    curl -sk "https://${CA_HOST}:${CA_PORT}/cainfo" \
      | python3 -c "import sys,json,base64; d=json.load(sys.stdin); print(base64.b64decode(d['result']['CAChain']).decode())" \
      > "${CA_CERT}" 2>/dev/null || \
    # Fallback: copy from fabric-ca server's msp directory
    cp "${FABRIC_CA_DIR}/msp/cacerts/"*.pem "${CA_CERT}" 2>/dev/null || true
  fi

  # ── Enroll CA admin ──
  local ADMIN_MSP="${MSP_DIR}/users/Admin@${ORG}/msp"
  mkdir -p "${ADMIN_MSP}"
  enrollIdentity \
    "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
    "${CA_HOST}" \
    "${ADMIN_MSP}" \
    "${CA_CERT}"

  local CA_CERT_FILENAME
  CA_CERT_FILENAME=$(basename "${ADMIN_MSP}/cacerts/"*.pem)

  # ── Build org-level MSP ──
  local ORG_MSP_DIR="${MSP_DIR}/msp"
  mkdir -p "${ORG_MSP_DIR}/cacerts" "${ORG_MSP_DIR}/tlscacerts"
  cp "${ADMIN_MSP}/cacerts/"*.pem "${ORG_MSP_DIR}/cacerts/${CA_CERT_FILENAME}"
  cp "${ADMIN_MSP}/cacerts/"*.pem "${ORG_MSP_DIR}/tlscacerts/${CA_CERT_FILENAME}"
  writeOrgMSPConfig "${ORG_MSP_DIR}" "${CA_CERT_FILENAME}"

  # ── Register + enroll peer ──
  echo "  Registering peer0.${ORG}..."
  registerIdentity \
    "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
    "${CA_HOST}" \
    "${CA_CERT}" \
    "${ADMIN_MSP}" \
    "peer0.${ORG}" "peer0pw" "peer"

  local PEER_MSP="${MSP_DIR}/peers/peer0.${ORG}/msp"
  local PEER_TLS="${MSP_DIR}/peers/peer0.${ORG}/tls"
  mkdir -p "${PEER_MSP}" "${PEER_TLS}"

  # Signing MSP
  enrollIdentity \
    "https://peer0.${ORG}:peer0pw@${CA_HOST}:${CA_PORT}" \
    "${CA_HOST}" \
    "${PEER_MSP}" \
    "${CA_CERT}"

  cp "${PEER_MSP}/cacerts/"*.pem "${PEER_MSP}/cacerts/ca.${ORG}-cert.pem" 2>/dev/null || true
  writeOrgMSPConfig "${PEER_MSP}" "ca.${ORG}-cert.pem"

  # TLS MSP
  fabric-ca-client enroll \
    -u "https://peer0.${ORG}:peer0pw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT}" \
    --enrollment.profile tls \
    --csr.hosts "peer0.${ORG},localhost" \
    -M "${MSP_DIR}/peers/peer0.${ORG}/tls-msp" 2>&1

  local TLS_MSP="${MSP_DIR}/peers/peer0.${ORG}/tls-msp"
  cp "${TLS_MSP}/signcerts/"*.pem  "${PEER_TLS}/server.crt"
  cp "${TLS_MSP}/keystore/"*_sk    "${PEER_TLS}/server.key"
  cp "${TLS_MSP}/tlscacerts/"*.pem "${PEER_TLS}/ca.crt"

  # ── Register + enroll orderer (if applicable) ──
  if [ "${HAS_ORDERER}" = "true" ]; then
    echo "  Registering orderer0.${ORG}..."
    registerIdentity \
      "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
      "${CA_HOST}" \
      "${CA_CERT}" \
      "${ADMIN_MSP}" \
      "orderer0.${ORG}" "orderer0pw" "orderer"

    local ORDERER_MSP="${MSP_DIR}/orderers/orderer0.${ORG}/msp"
    local ORDERER_TLS="${MSP_DIR}/orderers/orderer0.${ORG}/tls"
    mkdir -p "${ORDERER_MSP}" "${ORDERER_TLS}"

    # Signing MSP
    enrollIdentity \
      "https://orderer0.${ORG}:orderer0pw@${CA_HOST}:${CA_PORT}" \
      "${CA_HOST}" \
      "${ORDERER_MSP}" \
      "${CA_CERT}"

    # Rename signcert to canonical name for configtx.yaml reference
    local SIGNCERT
    SIGNCERT=$(ls "${ORDERER_MSP}/signcerts/"*.pem 2>/dev/null | head -1)
    if [ -n "${SIGNCERT}" ]; then
      cp "${SIGNCERT}" "${ORDERER_MSP}/signcerts/cert.pem"
    fi
    cp "${ORDERER_MSP}/cacerts/"*.pem "${ORDERER_MSP}/cacerts/ca.${ORG}-cert.pem" 2>/dev/null || true
    writeOrgMSPConfig "${ORDERER_MSP}" "ca.${ORG}-cert.pem"

    # TLS MSP
    fabric-ca-client enroll \
      -u "https://orderer0.${ORG}:orderer0pw@${CA_HOST}:${CA_PORT}" \
      --caname "${CA_HOST}" \
      --tls.certfiles "${CA_CERT}" \
      --enrollment.profile tls \
      --csr.hosts "orderer0.${ORG},localhost" \
      -M "${MSP_DIR}/orderers/orderer0.${ORG}/tls-msp" 2>&1

    local ORDERER_TLS_MSP="${MSP_DIR}/orderers/orderer0.${ORG}/tls-msp"
    cp "${ORDERER_TLS_MSP}/signcerts/"*.pem  "${ORDERER_TLS}/server.crt"
    cp "${ORDERER_TLS_MSP}/keystore/"*_sk    "${ORDERER_TLS}/server.key"
    cp "${ORDERER_TLS_MSP}/tlscacerts/"*.pem "${ORDERER_TLS}/ca.crt"
  fi

  # ── Register + enroll backend service account ──
  echo "  Registering backend service for ${ORG}..."
  registerIdentity \
    "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
    "${CA_HOST}" \
    "${CA_CERT}" \
    "${ADMIN_MSP}" \
    "backend.${ORG}" "backendpw" "client"

  local BACKEND_MSP="${MSP_DIR}/users/backend@${ORG}/msp"
  mkdir -p "${BACKEND_MSP}"
  enrollIdentity \
    "https://backend.${ORG}:backendpw@${CA_HOST}:${CA_PORT}" \
    "${CA_HOST}" \
    "${BACKEND_MSP}" \
    "${CA_CERT}"

  writeOrgMSPConfig "${BACKEND_MSP}" "ca.${ORG}-cert.pem"

  echo "  Done: ${ORG}"
}

# ─── Main ───────────────────────────────────────────────────────────────────────

mkdir -p "${ORGANIZATIONS_DIR}"

echo "Generating crypto materials for all 6 organizations..."

# ORG         MSPID            CA_HOST           CA_PORT  HAS_ORDERER
enrollOrg opekepe   OpekepeMSP   ca.opekepe    7054   true
enrollOrg aade      AAADEMSP     ca.aade       8054   true
enrollOrg regional  RegionalMSP  ca.regional   9054   true
enrollOrg ministry  MinistryMSP  ca.ministry   10054  true
enrollOrg bank      BankMSP      ca.bank       11054  false
enrollOrg euobserver EUObserverMSP ca.euobserver 12054 false

echo ""
echo "All crypto materials generated successfully."
echo "Location: ${ORGANIZATIONS_DIR}"
