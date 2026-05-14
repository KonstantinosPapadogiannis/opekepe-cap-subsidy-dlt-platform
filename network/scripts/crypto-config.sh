#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ORGANIZATIONS_DIR="${NETWORK_DIR}/organizations"

# Look for fabric-ca-client: ../bin, ../fabric-samples/bin, then PATH
if [ -f "${NETWORK_DIR}/../bin/fabric-ca-client" ]; then
  export PATH="${NETWORK_DIR}/../bin:${PATH}"
elif [ -f "${NETWORK_DIR}/../fabric-samples/bin/fabric-ca-client" ]; then
  export PATH="${NETWORK_DIR}/../fabric-samples/bin:${PATH}"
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
  local CA_CERT_FILE=$1
  local CA_PORT=$2
  echo "  Waiting for CA cert at ${CA_CERT_FILE}..."
  for i in $(seq 1 30); do
    [ -s "${CA_CERT_FILE}" ] && break
    sleep 2
  done
  if [ ! -s "${CA_CERT_FILE}" ]; then
    echo "ERROR: CA cert not found after 60s: ${CA_CERT_FILE}" >&2
    exit 1
  fi
  # The CA writes ca-cert.pem early but the HTTPS server starts last; probe
  # /cainfo until it responds, otherwise the next enroll call hits EOF.
  echo "  Probing https://localhost:${CA_PORT}/cainfo..."
  for i in $(seq 1 30); do
    if curl -sk --cacert "${CA_CERT_FILE}" --max-time 2 \
         "https://localhost:${CA_PORT}/cainfo" >/dev/null 2>&1; then
      echo "  CA ready."
      return 0
    fi
    sleep 1
  done
  echo "ERROR: CA HTTPS endpoint not reachable on port ${CA_PORT} after 30s" >&2
  exit 1
}

# ─── Per-org enrollment function ────────────────────────────────────────────────
# Args: ORG_NAME  MSPID  MSP_DIR_NAME  CA_HOST  CA_PORT  HAS_ORDERER (true|false)
#   MSPID        — Fabric identity (e.g., OpekepeMSP) — used inside certs/policies
#   MSP_DIR_NAME — filesystem dir name (e.g., opekepeMSP) — must match configtx.yaml
#                  and docker-compose.yaml bind-mount paths

enrollOrg() {
  local ORG=$1
  local MSPID=$2
  local MSP_DIR_NAME=$3
  local CA_HOST=$4
  local CA_PORT=$5
  local HAS_ORDERER=$6

  local MSP_DIR="${ORGANIZATIONS_DIR}/${MSP_DIR_NAME}"
  local FABRIC_CA_DIR="${ORGANIZATIONS_DIR}/fabric-ca/${ORG}"

  # Καθαρισμός παλιών crypto materials ώστε να αποφεύγεται duplicate *_sk error
  # όταν το network.sh up τρέχει ενώ οι CAs είναι ήδη up (π.χ. μετά από branch switch).
  rm -rf "${MSP_DIR}"
  # The CA server writes ca-cert.pem to FABRIC_CA_HOME on startup (volume-mounted here)
  local CA_CERT="${FABRIC_CA_DIR}/ca-cert.pem"
  # We connect via localhost:<port> because the CA hostnames (ca.opekepe, ca.aade, ...)
  # are container DNS names not resolvable from the host. The server's default TLS cert
  # includes "localhost" in its SANs, so the handshake succeeds.
  local CA_HOSTPORT="localhost:${CA_PORT}"

  echo ""
  echo "══════════════════════════════════════════════════"
  echo "  Enrolling org: ${ORG} (${MSPID})"
  echo "══════════════════════════════════════════════════"

  mkdir -p "${FABRIC_CA_DIR}"
  waitForCA "${CA_CERT}" "${CA_PORT}"

  # ── Enroll the CA's bootstrap admin (the registrar) ──
  # The "admin:adminpw" identity bootstrapped by fabric-ca-server is type=client,
  # so it cannot be used as an org Admin. We use it only as the registrar to
  # create org-level identities. Its enrollment goes to a separate "ca-admin"
  # MSP folder (not used by the network — kept around for additional registers).
  local CA_ADMIN_MSP="${MSP_DIR}/ca-admin/msp"
  mkdir -p "${CA_ADMIN_MSP}"
  enrollIdentity \
    "https://admin:adminpw@${CA_HOSTPORT}" \
    "${CA_HOST}" \
    "${CA_ADMIN_MSP}" \
    "${CA_CERT}"

  local CA_CERT_FILENAME
  CA_CERT_FILENAME=$(basename "${CA_ADMIN_MSP}/cacerts/"*.pem)

  # ── Register + enroll the org admin (type=admin → OU=admin in cert) ──
  echo "  Registering ${ORG}admin (type=admin)..."
  registerIdentity \
    "https://admin:adminpw@${CA_HOSTPORT}" \
    "${CA_HOST}" \
    "${CA_CERT}" \
    "${CA_ADMIN_MSP}" \
    "${ORG}admin" "${ORG}adminpw" "admin"

  local ADMIN_MSP="${MSP_DIR}/users/Admin@${ORG}/msp"
  mkdir -p "${ADMIN_MSP}"
  enrollIdentity \
    "https://${ORG}admin:${ORG}adminpw@${CA_HOSTPORT}" \
    "${CA_HOST}" \
    "${ADMIN_MSP}" \
    "${CA_CERT}"

  # Admin MSP needs NodeOUs so the peer CLI classifies this identity as admin.
  writeOrgMSPConfig "${ADMIN_MSP}" "${CA_CERT_FILENAME}"

  # ── Build org-level MSP ──
  local ORG_MSP_DIR="${MSP_DIR}/msp"
  mkdir -p "${ORG_MSP_DIR}/cacerts" "${ORG_MSP_DIR}/tlscacerts"
  cp "${CA_ADMIN_MSP}/cacerts/"*.pem "${ORG_MSP_DIR}/cacerts/${CA_CERT_FILENAME}"
  cp "${CA_ADMIN_MSP}/cacerts/"*.pem "${ORG_MSP_DIR}/tlscacerts/${CA_CERT_FILENAME}"
  writeOrgMSPConfig "${ORG_MSP_DIR}" "${CA_CERT_FILENAME}"

  # ── Register + enroll peer ──
  # All register calls use the bootstrap admin (CA_ADMIN_MSP) as the registrar,
  # since the org admin (type=admin) does not carry hf.Registrar.Roles by default.
  echo "  Registering peer0.${ORG}..."
  registerIdentity \
    "https://admin:adminpw@${CA_HOSTPORT}" \
    "${CA_HOST}" \
    "${CA_CERT}" \
    "${CA_ADMIN_MSP}" \
    "peer0.${ORG}" "peer0pw" "peer"

  local PEER_MSP="${MSP_DIR}/peers/peer0.${ORG}/msp"
  local PEER_TLS="${MSP_DIR}/peers/peer0.${ORG}/tls"
  mkdir -p "${PEER_MSP}" "${PEER_TLS}"

  # Signing MSP
  enrollIdentity \
    "https://peer0.${ORG}:peer0pw@${CA_HOSTPORT}" \
    "${CA_HOST}" \
    "${PEER_MSP}" \
    "${CA_CERT}"

  cp "${PEER_MSP}/cacerts/"*.pem "${PEER_MSP}/cacerts/ca.${ORG}-cert.pem" 2>/dev/null || true
  writeOrgMSPConfig "${PEER_MSP}" "ca.${ORG}-cert.pem"

  # TLS MSP
  fabric-ca-client enroll \
    -u "https://peer0.${ORG}:peer0pw@${CA_HOSTPORT}" \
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
      "https://admin:adminpw@${CA_HOSTPORT}" \
      "${CA_HOST}" \
      "${CA_CERT}" \
      "${CA_ADMIN_MSP}" \
      "orderer0.${ORG}" "orderer0pw" "orderer"

    local ORDERER_MSP="${MSP_DIR}/orderers/orderer0.${ORG}/msp"
    local ORDERER_TLS="${MSP_DIR}/orderers/orderer0.${ORG}/tls"
    mkdir -p "${ORDERER_MSP}" "${ORDERER_TLS}"

    # Signing MSP
    enrollIdentity \
      "https://orderer0.${ORG}:orderer0pw@${CA_HOSTPORT}" \
      "${CA_HOST}" \
      "${ORDERER_MSP}" \
      "${CA_CERT}"

    # Ensure canonical signcert path exists for configtx.yaml reference.
    # fabric-ca-client usually writes it as cert.pem already; only copy if the
    # source differs from the target to avoid `cp: same file` under set -e.
    local SIGNCERT
    SIGNCERT=$(ls "${ORDERER_MSP}/signcerts/"*.pem 2>/dev/null | head -1)
    if [ -n "${SIGNCERT}" ] && [ "${SIGNCERT}" != "${ORDERER_MSP}/signcerts/cert.pem" ]; then
      cp "${SIGNCERT}" "${ORDERER_MSP}/signcerts/cert.pem"
    fi
    cp "${ORDERER_MSP}/cacerts/"*.pem "${ORDERER_MSP}/cacerts/ca.${ORG}-cert.pem" 2>/dev/null || true
    writeOrgMSPConfig "${ORDERER_MSP}" "ca.${ORG}-cert.pem"

    # TLS MSP
    fabric-ca-client enroll \
      -u "https://orderer0.${ORG}:orderer0pw@${CA_HOSTPORT}" \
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
    "https://admin:adminpw@${CA_HOSTPORT}" \
    "${CA_HOST}" \
    "${CA_CERT}" \
    "${CA_ADMIN_MSP}" \
    "backend.${ORG}" "backendpw" "client"

  local BACKEND_MSP="${MSP_DIR}/users/backend@${ORG}/msp"
  mkdir -p "${BACKEND_MSP}"
  enrollIdentity \
    "https://backend.${ORG}:backendpw@${CA_HOSTPORT}" \
    "${CA_HOST}" \
    "${BACKEND_MSP}" \
    "${CA_CERT}"

  # Reference the cacert filename that fabric-ca-client actually wrote
  # (e.g. localhost-7054-ca-opekepe.pem) — copying to ca.<org>-cert.pem is
  # the convention we use for peer/orderer MSPs but not strictly needed here.
  writeOrgMSPConfig "${BACKEND_MSP}" "${CA_CERT_FILENAME}"

  echo "  Done: ${ORG}"
}

# ─── Main ───────────────────────────────────────────────────────────────────────

mkdir -p "${ORGANIZATIONS_DIR}"

echo "Generating crypto materials for all 6 organizations..."

# ORG         MSPID          MSP_DIR_NAME    CA_HOST         CA_PORT  HAS_ORDERER
enrollOrg opekepe    OpekepeMSP    opekepeMSP    ca.opekepe    7054   true
enrollOrg aade       AAADEMSP      aaadeMSP      ca.aade       8054   true
enrollOrg regional   RegionalMSP   regionalMSP   ca.regional   9054   true
enrollOrg ministry   MinistryMSP   ministryMSP   ca.ministry   10054  true
enrollOrg bank       BankMSP       bankMSP       ca.bank       11054  false
enrollOrg euobserver EUObserverMSP euobserverMSP ca.euobserver 12054  false

echo ""
echo "All crypto materials generated successfully."
echo "Location: ${ORGANIZATIONS_DIR}"
