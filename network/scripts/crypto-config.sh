#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ORGANIZATIONS_DIR="${NETWORK_DIR}/organizations"

# Load env for CA_VERSION
set -a; source "${NETWORK_DIR}/.env"; set +a

# Run fabric-ca-client inside a Docker container on the opekepe-hlf network.
# This way ca.opekepe / ca.aade etc. resolve correctly via Docker DNS.
# Paths passed as arguments must use the container-side prefix /organizations/
# (which maps to ${ORGANIZATIONS_DIR} on the host via volume mount).
fca() {
  docker run --rm \
    --network opekepe-hlf \
    --user "$(id -u):$(id -g)" \
    -v "${ORGANIZATIONS_DIR}:/organizations" \
    -e FABRIC_CA_CLIENT_HOME=/tmp/fca-client \
    "hyperledger/fabric-ca:${CA_VERSION}" \
    fabric-ca-client "$@"
}

# Convert host path to container path
c() { echo "${1//${ORGANIZATIONS_DIR}//organizations}"; }

# ─── helpers ────────────────────────────────────────────────────────────────────

writeOrgMSPConfig() {
  local MSP_DIR=$1
  local CA_CERT_NAME=$2
  mkdir -p "${MSP_DIR}"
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

waitForCA() {
  local CA_CERT_FILE=$1
  echo "  Waiting for CA cert: ${CA_CERT_FILE}..."
  for i in $(seq 1 30); do
    if [ -s "${CA_CERT_FILE}" ]; then
      echo "  CA ready."
      return 0
    fi
    sleep 2
  done
  echo "ERROR: CA cert not found after 60s: ${CA_CERT_FILE}" >&2
  exit 1
}

# ─── Per-org enrollment ─────────────────────────────────────────────────────────
# Args: ORG  MSPID  CA_HOST  CA_PORT  HAS_ORDERER (true|false)

enrollOrg() {
  local ORG=$1
  local MSPID=$2
  local CA_HOST=$3
  local CA_PORT=$4
  local HAS_ORDERER=$5

  local MSP_DIR="${ORGANIZATIONS_DIR}/${MSPID}"
  local FABRIC_CA_DIR="${ORGANIZATIONS_DIR}/fabric-ca/${ORG}"
  # The CA server writes ca-cert.pem to its FABRIC_CA_HOME (volume-mounted here)
  local CA_CERT="${FABRIC_CA_DIR}/ca-cert.pem"
  local CA_CERT_C="/organizations/fabric-ca/${ORG}/ca-cert.pem"  # container path

  echo ""
  echo "══════════════════════════════════════════════════"
  echo "  Enrolling org: ${ORG} (${MSPID})"
  echo "══════════════════════════════════════════════════"

  waitForCA "${CA_CERT}"

  local CA_CERT_FILENAME="ca.${ORG}-cert.pem"

  # ── Enroll CA bootstrap admin into temp dir (used only for register calls) ──
  local CA_ADMIN_MSP="${MSP_DIR}/users/ca-admin/msp"
  mkdir -p "${CA_ADMIN_MSP}"
  fca enroll \
    -u "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT_C}" \
    -M "$(c "${CA_ADMIN_MSP}")"

  # ── Register org admin with type=admin → cert gets OU=admin ──
  echo "  Registering Admin@${ORG}..."
  fca register \
    -u "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT_C}" \
    --mspdir "$(c "${CA_ADMIN_MSP}")" \
    --id.name "Admin@${ORG}" --id.secret "adminpw" --id.type admin 2>&1 || true

  # ── Enroll org admin (OU=admin in cert) ──
  local ADMIN_MSP="${MSP_DIR}/users/Admin@${ORG}/msp"
  mkdir -p "${ADMIN_MSP}"
  fca enroll \
    -u "https://Admin@${ORG}:adminpw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT_C}" \
    -M "$(c "${ADMIN_MSP}")"

  local ENROLLED_CACERT
  ENROLLED_CACERT=$(ls "${ADMIN_MSP}/cacerts/"*.pem 2>/dev/null | head -1)
  if [ -n "${ENROLLED_CACERT}" ] && [ "$(basename "${ENROLLED_CACERT}")" != "${CA_CERT_FILENAME}" ]; then
    cp "${ENROLLED_CACERT}" "${ADMIN_MSP}/cacerts/${CA_CERT_FILENAME}"
  fi
  writeOrgMSPConfig "${ADMIN_MSP}" "${CA_CERT_FILENAME}"

  # ── Build org-level MSP ──
  local ORG_MSP_DIR="${MSP_DIR}/msp"
  mkdir -p "${ORG_MSP_DIR}/cacerts" "${ORG_MSP_DIR}/tlscacerts"
  cp "${ADMIN_MSP}/cacerts/${CA_CERT_FILENAME}" "${ORG_MSP_DIR}/cacerts/${CA_CERT_FILENAME}"
  cp "${ADMIN_MSP}/cacerts/${CA_CERT_FILENAME}" "${ORG_MSP_DIR}/tlscacerts/${CA_CERT_FILENAME}"
  writeOrgMSPConfig "${ORG_MSP_DIR}" "${CA_CERT_FILENAME}"

  # ── Register + enroll peer ──
  echo "  Registering peer0.${ORG}..."
  fca register \
    -u "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT_C}" \
    --mspdir "$(c "${CA_ADMIN_MSP}")" \
    --id.name "peer0.${ORG}" --id.secret "peer0pw" --id.type peer 2>&1 || true

  local PEER_MSP="${MSP_DIR}/peers/peer0.${ORG}/msp"
  local PEER_TLS_MSP="${MSP_DIR}/peers/peer0.${ORG}/tls-msp"
  local PEER_TLS="${MSP_DIR}/peers/peer0.${ORG}/tls"
  mkdir -p "${PEER_MSP}" "${PEER_TLS}"

  fca enroll \
    -u "https://peer0.${ORG}:peer0pw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT_C}" \
    -M "$(c "${PEER_MSP}")"

  cp "${PEER_MSP}/cacerts/"*.pem "${PEER_MSP}/cacerts/${CA_CERT_FILENAME}" 2>/dev/null || true
  writeOrgMSPConfig "${PEER_MSP}" "${CA_CERT_FILENAME}"

  fca enroll \
    -u "https://peer0.${ORG}:peer0pw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT_C}" \
    --enrollment.profile tls \
    --csr.hosts "peer0.${ORG},localhost" \
    -M "$(c "${PEER_TLS_MSP}")"

  cp "${PEER_TLS_MSP}/signcerts/"*.pem  "${PEER_TLS}/server.crt"
  cp "${PEER_TLS_MSP}/keystore/"*_sk    "${PEER_TLS}/server.key"
  cp "${PEER_TLS_MSP}/tlscacerts/"*.pem "${PEER_TLS}/ca.crt" 2>/dev/null || \
    cp "${PEER_TLS_MSP}/cacerts/"*.pem  "${PEER_TLS}/ca.crt"

  # ── Register + enroll orderer (if applicable) ──
  if [ "${HAS_ORDERER}" = "true" ]; then
    echo "  Registering orderer0.${ORG}..."
    fca register \
      -u "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
      --caname "${CA_HOST}" \
      --tls.certfiles "${CA_CERT_C}" \
      --mspdir "$(c "${CA_ADMIN_MSP}")" \
      --id.name "orderer0.${ORG}" --id.secret "orderer0pw" --id.type orderer 2>&1 || true

    local ORDERER_MSP="${MSP_DIR}/orderers/orderer0.${ORG}/msp"
    local ORDERER_TLS_MSP="${MSP_DIR}/orderers/orderer0.${ORG}/tls-msp"
    local ORDERER_TLS="${MSP_DIR}/orderers/orderer0.${ORG}/tls"
    mkdir -p "${ORDERER_MSP}" "${ORDERER_TLS}"

    fca enroll \
      -u "https://orderer0.${ORG}:orderer0pw@${CA_HOST}:${CA_PORT}" \
      --caname "${CA_HOST}" \
      --tls.certfiles "${CA_CERT_C}" \
      -M "$(c "${ORDERER_MSP}")"

    # cert.pem is the canonical name referenced in configtx.yaml Consenters section
    # fabric-ca-client already names it cert.pem — only rename if different
    local SIGNCERT
    SIGNCERT=$(ls "${ORDERER_MSP}/signcerts/"*.pem 2>/dev/null | head -1)
    if [ -n "${SIGNCERT}" ] && [ "$(basename "${SIGNCERT}")" != "cert.pem" ]; then
      cp "${SIGNCERT}" "${ORDERER_MSP}/signcerts/cert.pem"
    fi
    cp "${ORDERER_MSP}/cacerts/"*.pem "${ORDERER_MSP}/cacerts/${CA_CERT_FILENAME}" 2>/dev/null || true
    writeOrgMSPConfig "${ORDERER_MSP}" "${CA_CERT_FILENAME}"

    fca enroll \
      -u "https://orderer0.${ORG}:orderer0pw@${CA_HOST}:${CA_PORT}" \
      --caname "${CA_HOST}" \
      --tls.certfiles "${CA_CERT_C}" \
      --enrollment.profile tls \
      --csr.hosts "orderer0.${ORG},localhost" \
      -M "$(c "${ORDERER_TLS_MSP}")"

    cp "${ORDERER_TLS_MSP}/signcerts/"*.pem  "${ORDERER_TLS}/server.crt"
    cp "${ORDERER_TLS_MSP}/keystore/"*_sk    "${ORDERER_TLS}/server.key"
    cp "${ORDERER_TLS_MSP}/tlscacerts/"*.pem "${ORDERER_TLS}/ca.crt" 2>/dev/null || \
      cp "${ORDERER_TLS_MSP}/cacerts/"*.pem  "${ORDERER_TLS}/ca.crt"
  fi

  # ── Register + enroll backend service account ──
  echo "  Registering backend.${ORG}..."
  fca register \
    -u "https://admin:adminpw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT_C}" \
    --mspdir "$(c "${CA_ADMIN_MSP}")" \
    --id.name "backend.${ORG}" --id.secret "backendpw" --id.type client 2>&1 || true

  local BACKEND_MSP="${MSP_DIR}/users/backend@${ORG}/msp"
  mkdir -p "${BACKEND_MSP}"
  fca enroll \
    -u "https://backend.${ORG}:backendpw@${CA_HOST}:${CA_PORT}" \
    --caname "${CA_HOST}" \
    --tls.certfiles "${CA_CERT_C}" \
    -M "$(c "${BACKEND_MSP}")"

  cp "${BACKEND_MSP}/cacerts/"*.pem "${BACKEND_MSP}/cacerts/${CA_CERT_FILENAME}" 2>/dev/null || true
  writeOrgMSPConfig "${BACKEND_MSP}" "${CA_CERT_FILENAME}"

  echo "  Done: ${ORG}"
}

# ─── Main ───────────────────────────────────────────────────────────────────────

mkdir -p "${ORGANIZATIONS_DIR}"
echo "Generating crypto materials for all 6 organizations..."

# ORG          MSPID            CA_HOST           CA_PORT  HAS_ORDERER
enrollOrg opekepe    OpekepeMSP    ca.opekepe    7054   true
enrollOrg aade       AAADEMSP      ca.aade       8054   true
enrollOrg regional   RegionalMSP   ca.regional   9054   true
enrollOrg ministry   MinistryMSP   ca.ministry   10054  true
enrollOrg bank       BankMSP       ca.bank       11054  false
enrollOrg euobserver EUObserverMSP ca.euobserver 12054  false

echo ""
echo "All crypto materials generated successfully."
echo "Location: ${ORGANIZATIONS_DIR}"
