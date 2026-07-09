#!/bin/bash
# lib/crypto.sh — Crypto material generation and filesystem permission hardening.
# Sourced by network.sh; do not execute directly.
#
# Generates X.509 certificates for all 6 organizations via their Fabric CAs.
# After generation, applies strict filesystem permissions so private keys
# are never world-readable — required for any real-world deployment.

# ─── Internal helpers ─────────────────────────────────────────────────────────

_writeOrgMSPConfig() {
  local msp_dir=$1 ca_cert_name=$2
  cat > "${msp_dir}/config.yaml" <<EOF
NodeOUs:
  Enable: true
  ClientOUIdentifier:
    Certificate: cacerts/${ca_cert_name}
    OrganizationalUnitIdentifier: client
  PeerOUIdentifier:
    Certificate: cacerts/${ca_cert_name}
    OrganizationalUnitIdentifier: peer
  AdminOUIdentifier:
    Certificate: cacerts/${ca_cert_name}
    OrganizationalUnitIdentifier: admin
  OrdererOUIdentifier:
    Certificate: cacerts/${ca_cert_name}
    OrganizationalUnitIdentifier: orderer
EOF
}

_enroll() {
  # Enroll an identity; MSP goes into $3.
  local url=$1 ca_name=$2 msp_dir=$3 tls_cert=$4
  fabric-ca-client enroll \
    -u "${url}" --caname "${ca_name}" \
    --tls.certfiles "${tls_cert}" \
    -M "${msp_dir}" 2>&1
}

_register() {
  # Register a new identity (idempotent — ignores "already registered" error).
  local ca_url=$1 ca_name=$2 tls_cert=$3 admin_msp=$4
  local id_name=$5 id_secret=$6 id_type=$7
  fabric-ca-client register \
    --caname "${ca_name}" \
    --tls.certfiles "${tls_cert}" \
    --id.name "${id_name}" --id.secret "${id_secret}" --id.type "${id_type}" \
    --url "${ca_url}" \
    --mspdir "${admin_msp}" 2>&1 || true
}

_waitForCA() {
  # Block until the CA HTTPS endpoint is reachable.
  local ca_cert=$1 ca_port=$2
  info "  Waiting for CA on port ${ca_port}..."
  for i in $(seq 1 30); do
    [ -s "${ca_cert}" ] && break
    sleep 2
  done
  [ -s "${ca_cert}" ] || { error "CA cert not found after 60s: ${ca_cert}"; exit 1; }

  for i in $(seq 1 30); do
    curl -sk --cacert "${ca_cert}" --max-time 2 \
      "https://localhost:${ca_port}/cainfo" >/dev/null 2>&1 && return 0
    sleep 1
  done
  error "CA HTTPS endpoint not reachable on port ${ca_port} after 30s"
  exit 1
}

# ─── Per-org enrollment ───────────────────────────────────────────────────────
# Args: ORG  MSPID  MSP_DIR_NAME  CA_HOST  CA_PORT  HAS_ORDERER

_enrollOrg() {
  local org=$1 mspid=$2 msp_dir_name=$3 ca_host=$4 ca_port=$5 has_orderer=$6

  local msp_dir="${ORGANIZATIONS_DIR}/${msp_dir_name}"
  local ca_dir="${ORGANIZATIONS_DIR}/fabric-ca/${org}"
  local ca_cert="${ca_dir}/ca-cert.pem"
  local ca_url="https://admin:adminpw@localhost:${ca_port}"

  section "Enrolling org: ${org} (${mspid})"
  rm -rf "${msp_dir}"
  mkdir -p "${ca_dir}"
  _waitForCA "${ca_cert}" "${ca_port}"

  # ── CA bootstrap admin (registrar only — not used as org admin) ──
  local ca_admin_msp="${msp_dir}/ca-admin/msp"
  mkdir -p "${ca_admin_msp}"
  _enroll "${ca_url}" "${ca_host}" "${ca_admin_msp}" "${ca_cert}"
  local ca_cert_filename
  ca_cert_filename=$(basename "${ca_admin_msp}/cacerts/"*.pem)

  # ── Org admin (type=admin → OU=admin in cert) ──
  info "  Registering ${org}admin..."
  _register "${ca_url}" "${ca_host}" "${ca_cert}" "${ca_admin_msp}" \
    "${org}admin" "${org}adminpw" "admin"

  local admin_msp="${msp_dir}/users/Admin@${org}/msp"
  mkdir -p "${admin_msp}"
  _enroll "https://${org}admin:${org}adminpw@localhost:${ca_port}" \
    "${ca_host}" "${admin_msp}" "${ca_cert}"
  _writeOrgMSPConfig "${admin_msp}" "${ca_cert_filename}"

  # ── Org admin TLS (for osnadmin and mTLS admin ops) ──
  local admin_tls_msp="${msp_dir}/users/Admin@${org}/tls-msp"
  local admin_tls="${msp_dir}/users/Admin@${org}/tls"
  mkdir -p "${admin_tls}"
  fabric-ca-client enroll \
    -u "https://${org}admin:${org}adminpw@localhost:${ca_port}" \
    --caname "${ca_host}" --tls.certfiles "${ca_cert}" \
    --enrollment.profile tls \
    --csr.hosts "localhost,Admin@${org}" \
    -M "${admin_tls_msp}" 2>&1
  cp "${admin_tls_msp}/signcerts/"*.pem  "${admin_tls}/client.crt"
  cp "${admin_tls_msp}/keystore/"*_sk    "${admin_tls}/client.key"
  cp "${admin_tls_msp}/tlscacerts/"*.pem "${admin_tls}/ca.crt"

  # ── Org-level MSP (used by configtx.yaml) ──
  local org_msp="${msp_dir}/msp"
  mkdir -p "${org_msp}/cacerts" "${org_msp}/tlscacerts"
  cp "${ca_admin_msp}/cacerts/"*.pem "${org_msp}/cacerts/${ca_cert_filename}"
  cp "${ca_admin_msp}/cacerts/"*.pem "${org_msp}/tlscacerts/${ca_cert_filename}"
  _writeOrgMSPConfig "${org_msp}" "${ca_cert_filename}"

  # ── Peer ──
  info "  Registering peer0.${org}..."
  _register "${ca_url}" "${ca_host}" "${ca_cert}" "${ca_admin_msp}" \
    "peer0.${org}" "peer0pw" "peer"

  local peer_msp="${msp_dir}/peers/peer0.${org}/msp"
  local peer_tls="${msp_dir}/peers/peer0.${org}/tls"
  local peer_tls_msp="${msp_dir}/peers/peer0.${org}/tls-msp"
  mkdir -p "${peer_msp}" "${peer_tls}"

  _enroll "https://peer0.${org}:peer0pw@localhost:${ca_port}" \
    "${ca_host}" "${peer_msp}" "${ca_cert}"
  cp "${peer_msp}/cacerts/"*.pem "${peer_msp}/cacerts/ca.${org}-cert.pem" 2>/dev/null || true
  _writeOrgMSPConfig "${peer_msp}" "ca.${org}-cert.pem"

  fabric-ca-client enroll \
    -u "https://peer0.${org}:peer0pw@localhost:${ca_port}" \
    --caname "${ca_host}" --tls.certfiles "${ca_cert}" \
    --enrollment.profile tls \
    --csr.hosts "peer0.${org},localhost" \
    -M "${peer_tls_msp}" 2>&1
  cp "${peer_tls_msp}/signcerts/"*.pem  "${peer_tls}/server.crt"
  cp "${peer_tls_msp}/keystore/"*_sk    "${peer_tls}/server.key"
  cp "${peer_tls_msp}/tlscacerts/"*.pem "${peer_tls}/ca.crt"

  # ── Orderer (if this org runs one) ──
  if [ "${has_orderer}" = "true" ]; then
    info "  Registering orderer0.${org}..."
    _register "${ca_url}" "${ca_host}" "${ca_cert}" "${ca_admin_msp}" \
      "orderer0.${org}" "orderer0pw" "orderer"

    local ord_msp="${msp_dir}/orderers/orderer0.${org}/msp"
    local ord_tls="${msp_dir}/orderers/orderer0.${org}/tls"
    local ord_tls_msp="${msp_dir}/orderers/orderer0.${org}/tls-msp"
    mkdir -p "${ord_msp}" "${ord_tls}"

    _enroll "https://orderer0.${org}:orderer0pw@localhost:${ca_port}" \
      "${ca_host}" "${ord_msp}" "${ca_cert}"

    local signcert
    signcert=$(ls "${ord_msp}/signcerts/"*.pem 2>/dev/null | head -1)
    [ -n "${signcert}" ] && [ "${signcert}" != "${ord_msp}/signcerts/cert.pem" ] && \
      cp "${signcert}" "${ord_msp}/signcerts/cert.pem"
    cp "${ord_msp}/cacerts/"*.pem "${ord_msp}/cacerts/ca.${org}-cert.pem" 2>/dev/null || true
    _writeOrgMSPConfig "${ord_msp}" "ca.${org}-cert.pem"

    fabric-ca-client enroll \
      -u "https://orderer0.${org}:orderer0pw@localhost:${ca_port}" \
      --caname "${ca_host}" --tls.certfiles "${ca_cert}" \
      --enrollment.profile tls \
      --csr.hosts "orderer0.${org},localhost" \
      -M "${ord_tls_msp}" 2>&1
    cp "${ord_tls_msp}/signcerts/"*.pem  "${ord_tls}/server.crt"
    cp "${ord_tls_msp}/keystore/"*_sk    "${ord_tls}/server.key"
    cp "${ord_tls_msp}/tlscacerts/"*.pem "${ord_tls}/ca.crt"
  fi

  # ── Backend service account ──
  info "  Registering backend service for ${org}..."
  _register "${ca_url}" "${ca_host}" "${ca_cert}" "${ca_admin_msp}" \
    "backend.${org}" "backendpw" "client"

  local backend_msp="${msp_dir}/users/backend@${org}/msp"
  mkdir -p "${backend_msp}"
  _enroll "https://backend.${org}:backendpw@localhost:${ca_port}" \
    "${ca_host}" "${backend_msp}" "${ca_cert}"
  _writeOrgMSPConfig "${backend_msp}" "${ca_cert_filename}"

  info "  Done: ${org}"
}

# ─── Public functions ─────────────────────────────────────────────────────────

generateCrypto() {
  export FABRIC_CA_CLIENT_HOME="${ORGANIZATIONS_DIR}"
  mkdir -p "${ORGANIZATIONS_DIR}"

  #       ORG           MSPID           MSP_DIR_NAME    CA_HOST        PORT   ORDERER
  _enrollOrg opekepe    OpekepeMSP      opekepeMSP      ca.opekepe     7054   true
  _enrollOrg aade       AAADEMSP        aaadeMSP        ca.aade        8054   true
  _enrollOrg regional   RegionalMSP     regionalMSP     ca.regional    9054   true
  _enrollOrg ministry   MinistryMSP     ministryMSP     ca.ministry    10054  true
  _enrollOrg bank       BankMSP         bankMSP         ca.bank        11054  false
  _enrollOrg euobserver EUObserverMSP   euobserverMSP   ca.euobserver  12054  false

  fixPermissions
}

fixPermissions() {
  # Enforce strict filesystem permissions on all crypto materials.
  #
  # Why this matters in production:
  #   Private keys with mode 644 or 755 are readable by any process on the host.
  #   A compromised service could exfiltrate an org's signing key and forge transactions.
  #
  # Layout after this function:
  #   keystore/          700  — only owner can list the directory
  #   *_sk, *.key        600  — only owner can read private keys
  #   *.pem, *.crt       644  — public material, world-readable is fine
  #   all other dirs     755

  info "Hardening filesystem permissions on crypto materials..."

  local _fix
  _fix() {
    find "${ORGANIZATIONS_DIR}" -type d -name "keystore" -exec chmod 700 {} \;
    find "${ORGANIZATIONS_DIR}" -type d ! -name "keystore" -exec chmod 755 {} \;
    find "${ORGANIZATIONS_DIR}" \( -name "*_sk" -o -name "*.key" \) -exec chmod 600 {} \;
    find "${ORGANIZATIONS_DIR}" \( -name "*.pem" -o -name "*.crt" -o -name "*.yaml" \) \
      -exec chmod 644 {} \;
  }

  # CA containers run as root and may have written root-owned files.
  # Try without sudo first; fall back with sudo if needed.
  if _fix 2>/dev/null; then
    info "Permissions set."
  else
    warn "Some files are root-owned (CA container output). Retrying with sudo..."
    sudo bash -c "
      ORG_DIR='${ORGANIZATIONS_DIR}'
      find \"\${ORG_DIR}\" -type d -name keystore    -exec chmod 700 {} \;
      find \"\${ORG_DIR}\" -type d ! -name keystore  -exec chmod 755 {} \;
      find \"\${ORG_DIR}\" \( -name '*_sk' -o -name '*.key' \) -exec chmod 600 {} \;
      find \"\${ORG_DIR}\" \( -name '*.pem' -o -name '*.crt' -o -name '*.yaml' \) \
        -exec chmod 644 {} \;
    "
    info "Permissions set (via sudo)."
  fi
}

cleanCrypto() {
  local targets=(
    "${ORGANIZATIONS_DIR}/opekepeMSP"
    "${ORGANIZATIONS_DIR}/aaadeMSP"
    "${ORGANIZATIONS_DIR}/regionalMSP"
    "${ORGANIZATIONS_DIR}/ministryMSP"
    "${ORGANIZATIONS_DIR}/bankMSP"
    "${ORGANIZATIONS_DIR}/euobserverMSP"
    "${ORGANIZATIONS_DIR}/fabric-ca"
    "${NETWORK_DIR}/channel-artifacts"
  )
  # CA containers may have written root-owned files inside fabric-ca/
  if ! rm -rf "${targets[@]}" 2>/dev/null; then
    warn "Some files are root-owned. Retrying with sudo..."
    sudo rm -rf "${targets[@]}"
  fi
}
