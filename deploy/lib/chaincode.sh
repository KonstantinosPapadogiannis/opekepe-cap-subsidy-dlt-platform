#!/usr/bin/env bash
# deploy/lib/chaincode.sh — multi-host chaincode lifecycle.
# Sourced by deploy/org/org.sh. Requires utils.sh + .env loaded.
#
# Split of responsibility:
#   orchestrator  ccPackageAll   build images + package (reproducible) + publish
#                                package IDs and collection configs to exchange/
#   every org     ccInstallApprove  install (if it endorses) + approve for itself,
#                                    talking to its OWN peer
#   orchestrator  ccCommitAll    commit all 3 defs, gathering endorsements from the
#                                endorsing peers ACROSS VMs (FQDN + TLS roots from
#                                the public bundles)
#
# Cross-VM TLS roots come from exchange/<MSPID>/msp/tlscacerts (public bundles).

CC_VERSION="1.0"
CC_SEQUENCE="1"
CHAINCODE_SRC="${CHAINCODE_SRC:-${DEPLOY_DIR}/build/chaincode}"
EXCHANGE_DIR="${DEPLOY_DIR}/exchange"
CC_EXCHANGE="${EXCHANGE_DIR}/chaincode"
ORGANIZATIONS_DIR="${DEPLOY_DIR}/organizations"

ENT_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer')"
SUB_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer','BankMSP.peer')"
POL_POLICY="AND('OpekepeMSP.peer','MinistryMSP.peer')"

# org-sets per chaincode (space separated org keys)
POLICY_INSTALL="opekepe ministry"
POLICY_APPROVE="opekepe aade regional ministry bank"
ENT_ORGS="opekepe aade regional ministry"
SUB_ORGS="opekepe aade regional ministry bank"

# Orderer used to submit approve/commit txs (the orchestrator's).
_ordererEndpoint() { echo "orderer0.$(topo_orchestrator):7050"; }
_ordererCA() { ls "${EXCHANGE_DIR}/$(topo_msp_id "$(topo_orchestrator)")/msp/tlscacerts/"*.pem | head -1; }
_ordererHost() { echo "orderer0.$(topo_orchestrator)"; }

# TLS root cert for a remote org's peer, from its public bundle.
_peerTLSRoot() { ls "${EXCHANGE_DIR}/$1/msp/tlscacerts/"*.pem | head -1; }

# Own-peer CORE_PEER_* env (for install/approve against the local peer).
_ownPeerEnv() {
  local org=$1 mspid msp_dir
  mspid="$(topo_msp_id "${org}")"; msp_dir="$(topo_msp_dir "${org}")"
  export CORE_PEER_TLS_ENABLED=true
  export CORE_PEER_LOCALMSPID="${mspid}"
  export CORE_PEER_TLS_ROOTCERT_FILE="${ORGANIZATIONS_DIR}/${msp_dir}/peers/peer0.${org}/tls/ca.crt"
  export CORE_PEER_MSPCONFIGPATH="${ORGANIZATIONS_DIR}/${msp_dir}/users/Admin@${org}/msp"
  export CORE_PEER_ADDRESS="peer0.${org}:7051"
}

_pkgId() { peer lifecycle chaincode calculatepackageid "${CC_EXCHANGE}/packages/$1.tar.gz" 2>/dev/null; }

# ─── orchestrator: package + publish ─────────────────────────────────────────
_packageCCaaS() {
  local cc_name=$1 service_addr=$2
  local stage="${CC_EXCHANGE}/stage"; rm -rf "${stage}"; mkdir -p "${stage}" "${CC_EXCHANGE}/packages"
  echo "{\"address\":\"${service_addr}\",\"dial_timeout\":\"10s\",\"tls_required\":false}" > "${stage}/connection.json"
  ( cd "${stage}" && SOURCE_DATE_EPOCH=0 tar --sort=name --mtime='@0' -czf code.tar.gz connection.json )
  echo "{\"type\":\"ccaas\",\"label\":\"${cc_name}_${CC_VERSION}\"}" > "${stage}/metadata.json"
  ( cd "${stage}" && SOURCE_DATE_EPOCH=0 tar --sort=name --mtime='@0' -czf "${CC_EXCHANGE}/packages/${cc_name}.tar.gz" metadata.json code.tar.gz )
  rm -rf "${stage}"
}

ccBuildImages() {
  section "Building chaincode images (orchestrator)"
  local cc
  for cc in policy-chaincode entitlement-chaincode subsidy-chaincode; do
    local dir="${CHAINCODE_SRC}/${cc}" img="opekepe-hlf-${cc%-chaincode}-cc:1.0"
    [ -d "${dir}" ] || die "chaincode source missing: ${dir} (lab.sh push should provide it)"
    info "go build + docker build ${img}"
    ( cd "${dir}" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "${cc}-binary" . ) \
      || die "go build failed: ${cc}"
    docker build -t "${img}" "${dir}" >/dev/null || die "docker build failed: ${img}"
  done
}

ccPackageAll() {
  require_cmd peer
  [ "${BUILD_CC_IMAGES:-yes}" = "yes" ] && ccBuildImages
  section "Packaging chaincodes"
  mkdir -p "${CC_EXCHANGE}/collections"
  _packageCCaaS policy-chaincode      policy-cc:9999
  _packageCCaaS entitlement-chaincode entitlement-cc:9999
  _packageCCaaS subsidy-chaincode     subsidy-cc:9999

  # publish collection configs so every org can pass them to approve/commit
  cp "${CHAINCODE_SRC}/entitlement-chaincode/collections_config.json" "${CC_EXCHANGE}/collections/entitlement.json"
  cp "${CHAINCODE_SRC}/subsidy-chaincode/collections_config.json"     "${CC_EXCHANGE}/collections/subsidy.json"

  cat > "${CC_EXCHANGE}/package-ids.env" <<EOF
POLICY_CC_PACKAGE_ID=$(_pkgId policy-chaincode)
ENTITLEMENT_CC_PACKAGE_ID=$(_pkgId entitlement-chaincode)
SUBSIDY_CC_PACKAGE_ID=$(_pkgId subsidy-chaincode)
EOF
  ok "packages + IDs published → exchange/chaincode/ (lab.sh distributes to all orgs)"
  cat "${CC_EXCHANGE}/package-ids.env"
}

# ─── per-org: install + approve for self ──────────────────────────────────────
_inList() { case " $1 " in *" $2 "*) return 0;; *) return 1;; esac; }

_install() {
  local cc_name=$1
  info "install ${cc_name} on peer0.${ORG}"
  peer lifecycle chaincode install "${CC_EXCHANGE}/packages/${cc_name}.tar.gz"
}

_approve() {
  local cc_name=$1 policy=$2 col=${3:-}
  local colflag=""; [ -n "${col}" ] && colflag="--collections-config ${col}"
  info "approve ${cc_name} for ${ORG}"
  peer lifecycle chaincode approveformyorg \
    -o "$(_ordererEndpoint)" --ordererTLSHostnameOverride "$(_ordererHost)" \
    --channelID "${CHANNEL_NAME}" --name "${cc_name}" --version "${CC_VERSION}" \
    --package-id "$(_pkgId "${cc_name}")" --sequence "${CC_SEQUENCE}" \
    --signature-policy "${policy}" --tls --cafile "$(_ordererCA)" ${colflag}
}

ccInstallApprove() {
  local org=$1
  require_cmd peer
  [ -f "${CC_EXCHANGE}/package-ids.env" ] || die "package-ids.env missing — orchestrator must run cc-package first"
  _ownPeerEnv "${org}"
  section "Chaincode install/approve for ${org}"

  # policy-chaincode
  _inList "${POLICY_INSTALL}" "${org}" && _install policy-chaincode
  _inList "${POLICY_APPROVE}" "${org}" && _approve policy-chaincode "${POL_POLICY}"

  # entitlement-chaincode
  if _inList "${ENT_ORGS}" "${org}"; then
    _install entitlement-chaincode
    _approve entitlement-chaincode "${ENT_POLICY}" "${CC_EXCHANGE}/collections/entitlement.json"
  fi

  # subsidy-chaincode
  if _inList "${SUB_ORGS}" "${org}"; then
    _install subsidy-chaincode
    _approve subsidy-chaincode "${SUB_POLICY}" "${CC_EXCHANGE}/collections/subsidy.json"
  fi
  ok "${org} install/approve done"
}

# ─── orchestrator: commit (cross-VM endorsement gathering) ────────────────────
_commit() {
  local cc_name=$1 policy=$2 col=$3; shift 3
  local peer_args="" org mspid
  for org in "$@"; do
    mspid="$(topo_msp_id "${org}")"
    peer_args+=" --peerAddresses peer0.${org}:7051 --tlsRootCertFiles $(_peerTLSRoot "${mspid}")"
  done
  local colflag=""; [ -n "${col}" ] && colflag="--collections-config ${col}"
  _ownPeerEnv "$(topo_orchestrator)"
  info "commit ${cc_name}"
  peer lifecycle chaincode commit \
    -o "$(_ordererEndpoint)" --ordererTLSHostnameOverride "$(_ordererHost)" \
    --channelID "${CHANNEL_NAME}" --name "${cc_name}" --version "${CC_VERSION}" \
    --sequence "${CC_SEQUENCE}" --signature-policy "${policy}" \
    --tls --cafile "$(_ordererCA)" ${peer_args} ${colflag}
}

ccCommitAll() {
  require_cmd peer
  section "Committing chaincode definitions"
  _commit policy-chaincode      "${POL_POLICY}" "" \
          opekepe aade regional ministry
  _commit entitlement-chaincode "${ENT_POLICY}" "${CC_EXCHANGE}/collections/entitlement.json" \
          opekepe aade regional ministry
  _commit subsidy-chaincode     "${SUB_POLICY}" "${CC_EXCHANGE}/collections/subsidy.json" \
          opekepe aade regional ministry bank
  ok "all chaincodes committed"
}
