#!/bin/bash
# lib/chaincode.sh — Chaincode lifecycle: build images, package, install, approve, commit.
# Sourced by network.sh; do not execute directly.
#
# CCaaS model: chaincode runs as a standalone Docker container.
# Each org runs its own instance (per-org containers in docker-compose.yaml).
# All org instances use the same connection.json address (network alias),
# so the package ID is identical for all orgs → one approve per org.

CC_VERSION="1.0"
CC_SEQUENCE="1"

# Endorsement policies
ENT_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer')"
SUB_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer','BankMSP.peer')"
POL_POLICY="AND('OpekepeMSP.peer','MinistryMSP.peer')"

# Orderer used for approve/commit transactions
ORDERER_TLS="${NETWORK_DIR}/organizations/opekepeMSP/orderers/orderer0.opekepe/tls"
ORDERER_ADDR="localhost:7050"
ORDERER_HOSTNAME="orderer0.opekepe"

# ─── Build ────────────────────────────────────────────────────────────────────

buildChaincodeImages() {
  section "Building chaincode Docker images"
  local chaincodes=("entitlement-chaincode" "subsidy-chaincode" "policy-chaincode")

  for cc in "${chaincodes[@]}"; do
    local cc_dir="${CHAINCODE_DIR}/${cc}"
    local binary="${cc}-binary"
    local image="opekepe-hlf-${cc%-chaincode}-cc:1.0"

    info "  Building Go binary: ${cc}..."
    (
      cd "${cc_dir}"
      CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "${binary}" .
    ) || { error "go build failed for ${cc}"; exit 1; }

    info "  Building Docker image: ${image}..."
    docker build -t "${image}" "${cc_dir}" >/dev/null \
      || { error "docker build failed for ${image}"; exit 1; }
  done
  info "All chaincode images built."
}

# ─── Package ──────────────────────────────────────────────────────────────────

_packageChaincode() {
  # Creates a CCaaS package: connection.json → code.tar.gz → <name>.tar.gz
  # The address in connection.json must match the Docker network alias used by
  # peer containers to reach their chaincode container (set in docker-compose.yaml).
  local cc_name=$1 cc_version=$2 service_addr=$3

  info "  Packaging ${cc_name} → ${service_addr}..."
  local pkg_dir="${NETWORK_DIR}/channel-artifacts/packages"
  local stage="${pkg_dir}/${cc_name}-stage"
  rm -rf "${stage}"
  mkdir -p "${stage}" "${pkg_dir}"

  cat > "${stage}/connection.json" <<EOF
{"address":"${service_addr}","dial_timeout":"10s","tls_required":false}
EOF
  (cd "${stage}" && tar -czf code.tar.gz connection.json)

  cat > "${stage}/metadata.json" <<EOF
{"type":"ccaas","label":"${cc_name}_${cc_version}"}
EOF
  (cd "${stage}" && tar -czf "${pkg_dir}/${cc_name}.tar.gz" metadata.json code.tar.gz)
  rm -rf "${stage}"
}

_calculatePackageID() {
  peer lifecycle chaincode calculatepackageid \
    "${NETWORK_DIR}/channel-artifacts/packages/${1}.tar.gz" 2>/dev/null
}

# ─── Install ──────────────────────────────────────────────────────────────────

_install() {
  local cc_name=$1 org=$2 mspid=$3 peer_port=$4 msp_dir_name=$5
  local peer_tls="${NETWORK_DIR}/organizations/${msp_dir_name}/peers/peer0.${org}/tls"
  local admin_msp="${NETWORK_DIR}/organizations/${msp_dir_name}/users/Admin@${org}/msp"

  info "    Installing on peer0.${org}..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${mspid}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${peer_tls}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${admin_msp}" \
  CORE_PEER_ADDRESS="localhost:${peer_port}" \
  peer lifecycle chaincode install \
    "${NETWORK_DIR}/channel-artifacts/packages/${cc_name}.tar.gz"
}

# ─── Approve ──────────────────────────────────────────────────────────────────

_approve() {
  local cc_name=$1 cc_version=$2 cc_sequence=$3 cc_policy=$4
  local org=$5 mspid=$6 peer_port=$7 msp_dir_name=$8
  local collections_config=${9:-""}

  local peer_tls="${NETWORK_DIR}/organizations/${msp_dir_name}/peers/peer0.${org}/tls"
  local admin_msp="${NETWORK_DIR}/organizations/${msp_dir_name}/users/Admin@${org}/msp"
  local package_id
  package_id=$(_calculatePackageID "${cc_name}")

  local collections_flag=""
  [ -n "${collections_config}" ] && collections_flag="--collections-config ${collections_config}"

  info "    Approving for ${org} (pkg: ${package_id:0:16}...)..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${mspid}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${peer_tls}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${admin_msp}" \
  CORE_PEER_ADDRESS="localhost:${peer_port}" \
  peer lifecycle chaincode approveformyorg \
    -o "${ORDERER_ADDR}" \
    --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
    --channelID "${CHANNEL_NAME}" \
    --name "${cc_name}" --version "${cc_version}" \
    --package-id "${package_id}" \
    --sequence "${cc_sequence}" \
    --signature-policy "${cc_policy}" \
    --tls --cafile "${ORDERER_TLS}/ca.crt" \
    ${collections_flag}
}

# ─── Commit ───────────────────────────────────────────────────────────────────

_commit() {
  # Commits a chaincode definition to the channel.
  # Collects endorsements from the specified peer list before committing.
  local cc_name=$1 cc_version=$2 cc_sequence=$3 cc_policy=$4
  local collections_config=${5:-""}

  # Build --peerAddresses + --tlsRootCertFiles from the provided org list
  # (remaining args after position 5)
  shift 5
  local peer_args=""
  while [ $# -ge 2 ]; do
    local peer_port=$1 msp_dir_name=$2
    local org
    org=$(basename "${msp_dir_name}" MSP | tr '[:upper:]' '[:lower:]')
    # Derive org name from MSP dir name (opekepeMSP → opekepe)
    org="${msp_dir_name%MSP}"
    org="${org,,}"
    local peer_tls="${NETWORK_DIR}/organizations/${msp_dir_name}/peers/peer0.${org}/tls"
    peer_args="${peer_args} --peerAddresses localhost:${peer_port} --tlsRootCertFiles ${peer_tls}/ca.crt"
    shift 2
  done

  local collections_flag=""
  [ -n "${collections_config}" ] && collections_flag="--collections-config ${collections_config}"

  local opekepe_tls="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
  local opekepe_admin="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"

  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="OpekepeMSP" \
  CORE_PEER_TLS_ROOTCERT_FILE="${opekepe_tls}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${opekepe_admin}" \
  CORE_PEER_ADDRESS="localhost:7051" \
  peer lifecycle chaincode commit \
    -o "${ORDERER_ADDR}" \
    --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
    --channelID "${CHANNEL_NAME}" \
    --name "${cc_name}" --version "${cc_version}" \
    --sequence "${cc_sequence}" \
    --signature-policy "${cc_policy}" \
    --tls --cafile "${ORDERER_TLS}/ca.crt" \
    ${peer_args} \
    ${collections_flag}
  info "  ${cc_name} committed."
}

# ─── Deploy all chaincodes ────────────────────────────────────────────────────

deployAllChaincodes() {
  local pkg_dir="${NETWORK_DIR}/channel-artifacts/packages"
  local cc_dir="${CHAINCODE_DIR}"

  section "Packaging chaincodes (CCaaS)"
  # The service address must match the Docker network alias defined in docker-compose.yaml.
  # All org instances resolve "entitlement-cc:9999" within their own internal network.
  _packageChaincode "entitlement-chaincode" "${CC_VERSION}" "entitlement-cc:9999"
  _packageChaincode "subsidy-chaincode"     "${CC_VERSION}" "subsidy-cc:9999"
  _packageChaincode "policy-chaincode"      "${CC_VERSION}" "policy-cc:9999"

  local ent_id sub_id pol_id
  ent_id=$(_calculatePackageID "entitlement-chaincode")
  sub_id=$(_calculatePackageID "subsidy-chaincode")
  pol_id=$(_calculatePackageID "policy-chaincode")
  info "Package IDs:"
  info "  entitlement: ${ent_id}"
  info "  subsidy:     ${sub_id}"
  info "  policy:      ${pol_id}"

  section "Starting CCaaS containers (per-org instances)"
  # EU Observer has no chaincode containers — committer-only.
  ENTITLEMENT_CC_PACKAGE_ID="${ent_id}" \
  SUBSIDY_CC_PACKAGE_ID="${sub_id}" \
  POLICY_CC_PACKAGE_ID="${pol_id}" \
  docker compose --env-file "${NETWORK_DIR}/.env" \
    -f "${NETWORK_DIR}/docker-compose.yaml" \
    up -d \
    entitlement-cc-opekepe  entitlement-cc-aade  entitlement-cc-regional \
    entitlement-cc-ministry entitlement-cc-bank  \
    subsidy-cc-opekepe      subsidy-cc-aade      subsidy-cc-regional \
    subsidy-cc-ministry     subsidy-cc-bank      \
    policy-cc-opekepe       policy-cc-aade       policy-cc-regional \
    policy-cc-ministry      policy-cc-bank
  sleep 3

  # ── entitlement-chaincode ──────────────────────────────────────────────────
  section "Deploying entitlement-chaincode"
  local ent_orgs=("opekepe:OpekepeMSP:7051:opekepeMSP"
                   "aade:AAADEMSP:8051:aaadeMSP"
                   "regional:RegionalMSP:9051:regionalMSP"
                   "ministry:MinistryMSP:10051:ministryMSP")

  info "  Installing..."
  for entry in "${ent_orgs[@]}"; do
    IFS=':' read -r org mspid port msp_dir <<< "${entry}"
    _install "entitlement-chaincode" "${org}" "${mspid}" "${port}" "${msp_dir}"
  done

  info "  Approving..."
  for entry in "${ent_orgs[@]}"; do
    IFS=':' read -r org mspid port msp_dir <<< "${entry}"
    _approve "entitlement-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${ENT_POLICY}" \
      "${org}" "${mspid}" "${port}" "${msp_dir}" \
      "${cc_dir}/entitlement-chaincode/collections_config.json"
  done

  info "  Committing..."
  _commit "entitlement-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${ENT_POLICY}" \
    "${cc_dir}/entitlement-chaincode/collections_config.json" \
    7051 opekepeMSP  8051 aaadeMSP  9051 regionalMSP  10051 ministryMSP

  # ── subsidy-chaincode ──────────────────────────────────────────────────────
  section "Deploying subsidy-chaincode"
  local sub_orgs=("opekepe:OpekepeMSP:7051:opekepeMSP"
                   "aade:AAADEMSP:8051:aaadeMSP"
                   "regional:RegionalMSP:9051:regionalMSP"
                   "ministry:MinistryMSP:10051:ministryMSP"
                   "bank:BankMSP:11051:bankMSP")

  info "  Installing..."
  for entry in "${sub_orgs[@]}"; do
    IFS=':' read -r org mspid port msp_dir <<< "${entry}"
    _install "subsidy-chaincode" "${org}" "${mspid}" "${port}" "${msp_dir}"
  done

  info "  Approving..."
  for entry in "${sub_orgs[@]}"; do
    IFS=':' read -r org mspid port msp_dir <<< "${entry}"
    _approve "subsidy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${SUB_POLICY}" \
      "${org}" "${mspid}" "${port}" "${msp_dir}" \
      "${cc_dir}/subsidy-chaincode/collections_config.json"
  done

  info "  Committing..."
  _commit "subsidy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${SUB_POLICY}" \
    "${cc_dir}/subsidy-chaincode/collections_config.json" \
    7051 opekepeMSP  8051 aaadeMSP  9051 regionalMSP  10051 ministryMSP  11051 bankMSP

  # ── policy-chaincode ───────────────────────────────────────────────────────
  # Endorsement: AND(OPEKEPE,Ministry) for writes.
  # Install only on orgs that endorse; all channel members must approve
  # (Fabric lifecycle MAJORITY rule for commit endorsement).
  section "Deploying policy-chaincode"

  info "  Installing (endorsing orgs only: OPEKEPE + Ministry)..."
  _install "policy-chaincode" "opekepe" "OpekepeMSP" 7051 opekepeMSP
  _install "policy-chaincode" "ministry" "MinistryMSP" 10051 ministryMSP

  info "  Approving (all channel members)..."
  local pol_orgs=("opekepe:OpekepeMSP:7051:opekepeMSP"
                   "aade:AAADEMSP:8051:aaadeMSP"
                   "regional:RegionalMSP:9051:regionalMSP"
                   "ministry:MinistryMSP:10051:ministryMSP"
                   "bank:BankMSP:11051:bankMSP")
  for entry in "${pol_orgs[@]}"; do
    IFS=':' read -r org mspid port msp_dir <<< "${entry}"
    _approve "policy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${POL_POLICY}" \
      "${org}" "${mspid}" "${port}" "${msp_dir}"
  done

  info "  Committing (lifecycle endorsement: MAJORITY = 4 orgs)..."
  _commit "policy-chaincode" "${CC_VERSION}" "${CC_SEQUENCE}" "${POL_POLICY}" \
    "" \
    7051 opekepeMSP  8051 aaadeMSP  9051 regionalMSP  10051 ministryMSP

  section "All chaincodes deployed"
}
