#!/bin/bash
# lib/chaincode.sh — Chaincode lifecycle: build images, package, install, approve, commit.
# Sourced by network.sh; do not execute directly.
#
# CCaaS model: chaincode runs as a standalone Docker container.
# Each org runs its own instance (per-org compose project: network/compose/<org>.yaml).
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

# ─── Helpers ──────────────────────────────────────────────────────────────────

# Wait until a CCaaS container is listening on :9999.
# The chaincode image is distroless (no shell), so we can't `docker exec` a probe
# inside it. On Linux the host routes to the container's bridge IP directly, so we
# read the IP via `docker inspect` and probe the port from the host's own bash.
# Args: <container-name-filter> <timeout-seconds>
_wait_cc_ready() {
  local name_filter="$1" timeout="${2:-30}"
  local deadline=$((SECONDS + timeout)) cid ip
  until cid=$(docker ps -q --filter "name=${name_filter}") && [ -n "${cid}" ] \
      && ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "${cid}") \
      && [ -n "${ip}" ] \
      && timeout 1 bash -c "echo > /dev/tcp/${ip}/9999" 2>/dev/null; do
    [ $SECONDS -ge $deadline ] && return 1
    sleep 1
  done
  return 0
}

# ─── Build ────────────────────────────────────────────────────────────────────

buildChaincodeImages() {
  section "Building chaincode Docker images"
  local chaincodes=("policy-chaincode" "entitlement-chaincode" "subsidy-chaincode")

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
  #
  # SOURCE_DATE_EPOCH=0 + --mtime='@0' + --sort=name → reproducible tar/gzip output.
  # Without this, tar embeds each file's mtime in the archive header, so the same
  # connection.json produces a different .tar.gz (and a different package ID) on
  # every run, causing duplicate installed packages on the peers.
  local cc_name=$1 cc_version=$2 service_addr=$3

  info "  Packaging ${cc_name} → ${service_addr}..."
  local pkg_dir="${NETWORK_DIR}/channel-artifacts/packages"
  local stage="${pkg_dir}/${cc_name}-stage"
  rm -rf "${stage}"
  mkdir -p "${stage}" "${pkg_dir}"

  cat > "${stage}/connection.json" <<EOF
{"address":"${service_addr}","dial_timeout":"10s","tls_required":false}
EOF
  (cd "${stage}" && SOURCE_DATE_EPOCH=0 tar --sort=name --mtime='@0' -czf code.tar.gz connection.json)

  cat > "${stage}/metadata.json" <<EOF
{"type":"ccaas","label":"${cc_name}_${cc_version}"}
EOF
  (cd "${stage}" && SOURCE_DATE_EPOCH=0 tar --sort=name --mtime='@0' -czf "${pkg_dir}/${cc_name}.tar.gz" metadata.json code.tar.gz)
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
  # Variadic args after collections_config: PORT MSP_DIR_NAME ORG (triplets).
  # ORG must be passed explicitly — deriving it from MSP_DIR_NAME is fragile
  # (e.g. aaadeMSP → "aaade" ≠ actual org "aade").
  local cc_name=$1 cc_version=$2 cc_sequence=$3 cc_policy=$4
  local collections_config=${5:-""}
  shift 5

  local peer_args=""
  while [ $# -ge 3 ]; do
    local peer_port=$1 msp_dir_name=$2 org=$3
    local peer_tls="${NETWORK_DIR}/organizations/${msp_dir_name}/peers/peer0.${org}/tls"
    peer_args="${peer_args} --peerAddresses localhost:${peer_port} --tlsRootCertFiles ${peer_tls}/ca.crt"
    shift 3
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
  _packageChaincode "policy-chaincode"      "${CC_VERSION}" "policy-cc:9999"
  _packageChaincode "entitlement-chaincode" "${CC_VERSION}" "entitlement-cc:9999"
  _packageChaincode "subsidy-chaincode"     "${CC_VERSION}" "subsidy-cc:9999"

  local pol_id ent_id sub_id
  pol_id=$(_calculatePackageID "policy-chaincode")
  ent_id=$(_calculatePackageID "entitlement-chaincode")
  sub_id=$(_calculatePackageID "subsidy-chaincode")
  info "Package IDs:"
  info "  policy:      ${pol_id}"
  info "  entitlement: ${ent_id}"
  info "  subsidy:     ${sub_id}"

  section "Starting CCaaS containers (per-org projects)"
  # EU Observer has no chaincode containers — committer-only. Each org is its own
  # compose project, so we bring up that org's 3 CCaaS instances via dc_org.
  local cc_org
  for cc_org in opekepe aade regional ministry bank; do
    POLICY_CC_PACKAGE_ID="${pol_id}" \
    ENTITLEMENT_CC_PACKAGE_ID="${ent_id}" \
    SUBSIDY_CC_PACKAGE_ID="${sub_id}" \
    dc_org "${cc_org}" --profile chaincode up -d \
      "policy-cc-${cc_org}" "entitlement-cc-${cc_org}" "subsidy-cc-${cc_org}"
  done

  # Wait until all CCaaS containers have registered with the peer (connect on :9999).
  # A fixed 3s sleep is too short after a full restart; poll instead.
  info "  Waiting for CCaaS gRPC listeners..."
  for svc in policy-cc entitlement-cc subsidy-cc; do
    _wait_cc_ready "${svc}-opekepe" 30 \
      || { error "${svc} did not start within 30s"; exit 1; }
    info "    ${svc} ready."
  done

  # ── policy-chaincode ───────────────────────────────────────────────────────
  # Endorsement: AND(OPEKEPE,Ministry) for writes.
  # Install only on endorsing orgs; all channel members approve (Fabric MAJORITY rule).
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
    7051 opekepeMSP opekepe  8051 aaadeMSP aade  9051 regionalMSP regional  10051 ministryMSP ministry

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
    7051 opekepeMSP opekepe  8051 aaadeMSP aade  9051 regionalMSP regional  10051 ministryMSP ministry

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
    7051 opekepeMSP opekepe  8051 aaadeMSP aade  9051 regionalMSP regional  10051 ministryMSP ministry  11051 bankMSP bank

  section "All chaincodes deployed"
}

# ─── Single chaincode redeploy ────────────────────────────────────────────────
# Usage: deploySingleChaincode <chaincode-name> [--upgrade]
#
# Default (no flag): rebuild Go binary + Docker image → recreate CCaaS containers.
#   Sufficient for pure code changes in CCaaS — no lifecycle steps needed.
#
# --upgrade: also bump sequence + install/approve/commit on all orgs.
#   Required when chaincode policy, collections config, or CC_VERSION changes.

deploySingleChaincode() {
  local cc_name="${1:-}"
  shift || true
  local do_upgrade=false
  for arg in "$@"; do [ "${arg}" = "--upgrade" ] && do_upgrade=true; done

  case "${cc_name}" in
    policy-chaincode|entitlement-chaincode|subsidy-chaincode) ;;
    "")
      error "Usage: ./network.sh deployCC <chaincode-name> [--upgrade]"
      error "  Chaincodes : policy-chaincode | entitlement-chaincode | subsidy-chaincode"
      error "  --upgrade  : bump sequence + re-install/approve/commit (for definition changes)"
      exit 1
      ;;
    *)
      error "Unknown chaincode '${cc_name}'."
      error "  Available: policy-chaincode | entitlement-chaincode | subsidy-chaincode"
      exit 1
      ;;
  esac

  local cc_prefix="${cc_name%-chaincode}"
  local image="opekepe-hlf-${cc_prefix}-cc:1.0"
  local service_addr="${cc_prefix}-cc:9999"

  # ── 1. Build ──────────────────────────────────────────────────────────────
  section "Building ${cc_name}"
  info "  Go binary..."
  (
    cd "${CHAINCODE_DIR}/${cc_name}"
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "${cc_name}-binary" .
  ) || { error "go build failed for ${cc_name}"; exit 1; }

  info "  Docker image ${image}..."
  docker build -t "${image}" "${CHAINCODE_DIR}/${cc_name}" >/dev/null \
    || { error "docker build failed for ${image}"; exit 1; }

  # ── 2. CCaaS containers — stop then recreate with new image ───────────────
  section "Restarting CCaaS containers for ${cc_name}"
  _packageChaincode "${cc_name}" "${CC_VERSION}" "${service_addr}"
  local pkg_id
  pkg_id=$(_calculatePackageID "${cc_name}")
  info "  Package ID: ${pkg_id:0:32}..."

  local containers=()
  case "${cc_name}" in
    policy-chaincode)
      containers=(policy-cc-opekepe policy-cc-aade policy-cc-regional policy-cc-ministry policy-cc-bank)
      ;;
    entitlement-chaincode)
      containers=(entitlement-cc-opekepe entitlement-cc-aade entitlement-cc-regional entitlement-cc-ministry entitlement-cc-bank)
      ;;
    subsidy-chaincode)
      containers=(subsidy-cc-opekepe subsidy-cc-aade subsidy-cc-regional subsidy-cc-ministry subsidy-cc-bank)
      ;;
  esac

  # Each org is its own compose project, so stop/recreate this chaincode's CCaaS
  # container inside each org via dc_org.
  local cc_org
  for cc_org in opekepe aade regional ministry bank; do
    dc_org "${cc_org}" stop "${cc_prefix}-cc-${cc_org}" 2>/dev/null || true
  done

  # The per-org compose files read POLICY/ENTITLEMENT/SUBSIDY_CC_PACKAGE_ID; set
  # the one for our chaincode (defaults cover the containers we don't recreate).
  # NB: dc_org is a shell function, so we must export the (dynamically-named)
  # variable into the environment rather than prefixing the call with env(1)
  # — env(1) can only exec external programs, not shell functions.
  local env_key="${cc_prefix^^}_CC_PACKAGE_ID"
  export "${env_key}=${pkg_id}"
  for cc_org in opekepe aade regional ministry bank; do
    dc_org "${cc_org}" --profile chaincode up -d --force-recreate "${cc_prefix}-cc-${cc_org}"
  done

  # Poll until the first org's CCaaS container is listening on :9999.
  local first_container="${containers[0]}"
  info "  Waiting for ${first_container} to be ready..."
  _wait_cc_ready "${first_container}" 30 \
    || { error "${first_container} did not start within 30s"; exit 1; }
  info "  CCaaS containers running with new image."

  if ! ${do_upgrade}; then
    section "${cc_name} redeployed (CCaaS image update only)"
    info "  Tip: add --upgrade to also bump the Fabric lifecycle sequence."
    return 0
  fi

  # ── 3. Lifecycle upgrade (--upgrade only) ─────────────────────────────────
  section "Upgrading chaincode definition (sequence bump)"

  local opekepe_tls="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
  local opekepe_admin="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"
  local current_seq=0
  current_seq=$(
    CORE_PEER_TLS_ENABLED=true \
    CORE_PEER_LOCALMSPID="OpekepeMSP" \
    CORE_PEER_TLS_ROOTCERT_FILE="${opekepe_tls}/ca.crt" \
    CORE_PEER_MSPCONFIGPATH="${opekepe_admin}" \
    CORE_PEER_ADDRESS="localhost:7051" \
    peer lifecycle chaincode querycommitted \
      --channelID "${CHANNEL_NAME}" --name "${cc_name}" \
      --output json 2>/dev/null \
    | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['sequence'])" 2>/dev/null \
    || echo "0"
  )
  local new_seq=$(( current_seq + 1 ))
  info "  Sequence: ${current_seq} → ${new_seq}"

  case "${cc_name}" in
    policy-chaincode)
      info "  Installing (OPEKEPE + Ministry)..."
      _install "policy-chaincode" "opekepe"  "OpekepeMSP"  7051  opekepeMSP
      _install "policy-chaincode" "ministry" "MinistryMSP" 10051 ministryMSP

      info "  Approving (all orgs)..."
      for entry in \
        "opekepe:OpekepeMSP:7051:opekepeMSP" \
        "aade:AAADEMSP:8051:aaadeMSP" \
        "regional:RegionalMSP:9051:regionalMSP" \
        "ministry:MinistryMSP:10051:ministryMSP" \
        "bank:BankMSP:11051:bankMSP"
      do
        IFS=':' read -r org mspid port msp_dir <<< "${entry}"
        _approve "policy-chaincode" "${CC_VERSION}" "${new_seq}" "${POL_POLICY}" \
          "${org}" "${mspid}" "${port}" "${msp_dir}" ""
      done

      info "  Committing..."
      _commit "policy-chaincode" "${CC_VERSION}" "${new_seq}" "${POL_POLICY}" \
        "" \
        7051 opekepeMSP opekepe  8051 aaadeMSP aade  9051 regionalMSP regional  10051 ministryMSP ministry
      ;;

    entitlement-chaincode)
      local ent_col="${CHAINCODE_DIR}/entitlement-chaincode/collections_config.json"
      info "  Installing..."
      for entry in \
        "opekepe:OpekepeMSP:7051:opekepeMSP" \
        "aade:AAADEMSP:8051:aaadeMSP" \
        "regional:RegionalMSP:9051:regionalMSP" \
        "ministry:MinistryMSP:10051:ministryMSP"
      do
        IFS=':' read -r org mspid port msp_dir <<< "${entry}"
        _install "entitlement-chaincode" "${org}" "${mspid}" "${port}" "${msp_dir}"
      done

      info "  Approving..."
      for entry in \
        "opekepe:OpekepeMSP:7051:opekepeMSP" \
        "aade:AAADEMSP:8051:aaadeMSP" \
        "regional:RegionalMSP:9051:regionalMSP" \
        "ministry:MinistryMSP:10051:ministryMSP"
      do
        IFS=':' read -r org mspid port msp_dir <<< "${entry}"
        _approve "entitlement-chaincode" "${CC_VERSION}" "${new_seq}" "${ENT_POLICY}" \
          "${org}" "${mspid}" "${port}" "${msp_dir}" "${ent_col}"
      done

      info "  Committing..."
      _commit "entitlement-chaincode" "${CC_VERSION}" "${new_seq}" "${ENT_POLICY}" \
        "${ent_col}" \
        7051 opekepeMSP opekepe  8051 aaadeMSP aade  9051 regionalMSP regional  10051 ministryMSP ministry
      ;;

    subsidy-chaincode)
      local sub_col="${CHAINCODE_DIR}/subsidy-chaincode/collections_config.json"
      info "  Installing..."
      for entry in \
        "opekepe:OpekepeMSP:7051:opekepeMSP" \
        "aade:AAADEMSP:8051:aaadeMSP" \
        "regional:RegionalMSP:9051:regionalMSP" \
        "ministry:MinistryMSP:10051:ministryMSP" \
        "bank:BankMSP:11051:bankMSP"
      do
        IFS=':' read -r org mspid port msp_dir <<< "${entry}"
        _install "subsidy-chaincode" "${org}" "${mspid}" "${port}" "${msp_dir}"
      done

      info "  Approving..."
      for entry in \
        "opekepe:OpekepeMSP:7051:opekepeMSP" \
        "aade:AAADEMSP:8051:aaadeMSP" \
        "regional:RegionalMSP:9051:regionalMSP" \
        "ministry:MinistryMSP:10051:ministryMSP" \
        "bank:BankMSP:11051:bankMSP"
      do
        IFS=':' read -r org mspid port msp_dir <<< "${entry}"
        _approve "subsidy-chaincode" "${CC_VERSION}" "${new_seq}" "${SUB_POLICY}" \
          "${org}" "${mspid}" "${port}" "${msp_dir}" "${sub_col}"
      done

      info "  Committing..."
      _commit "subsidy-chaincode" "${CC_VERSION}" "${new_seq}" "${SUB_POLICY}" \
        "${sub_col}" \
        7051 opekepeMSP opekepe  8051 aaadeMSP aade  9051 regionalMSP regional  10051 ministryMSP ministry  11051 bankMSP bank
      ;;
  esac

  section "${cc_name} upgraded (sequence ${new_seq})"
}
