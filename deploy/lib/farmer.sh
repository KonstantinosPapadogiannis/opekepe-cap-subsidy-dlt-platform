#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/farmer.sh — farmer lifecycle from the ORCHESTRATOR's admin side.
# Sourced by scripts/network.sh (dev). Requires utils.sh + chaincode.sh (for the
# orderer helpers) sourced, and the orchestrator's crypto present.
#
# The orchestrator org is resolved from topology.conf (topo_orchestrator) rather
# than hardcoded, and all endpoints go through the mode-aware resolvers, so this
# also works unchanged if the orchestrator ever moves.
#
#   farmer register        --afm <ΑΦΜ> --name <"Ονομ/μο"> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>
#   farmer register-ca     …   CA-only (τυπώνει enrollment URL για τον αγρότη)
#   farmer register-chain  …   On-chain only
#   farmer get             --afm <ΑΦΜ>
#   farmer deactivate      --afm <ΑΦΜ>
# ═══════════════════════════════════════════════════════════════════════════════

# ─── orchestrator context (topology-driven) ───────────────────────────────────
_orchCtx() {
  ORCH="$(topo_orchestrator)"
  ORCH_MSP_DIR="$(topo_msp_dir "${ORCH}")"
  ORCH_MSPID="$(topo_msp_id "${ORCH}")"
  ORCH_TLS="${DEPLOY_DIR}/organizations/${ORCH_MSP_DIR}/peers/peer0.${ORCH}/tls"
  ORCH_ADMIN="${DEPLOY_DIR}/organizations/${ORCH_MSP_DIR}/users/Admin@${ORCH}/msp"
  ORCH_ORD_TLS="${DEPLOY_DIR}/organizations/${ORCH_MSP_DIR}/orderers/orderer0.${ORCH}/tls"
}

# ─── CA registration (staff pre-registration into the FarmersMSP citizen CA) ──
# A3.2: αγρότες παίρνουν X.509 certs κάτω από ΞΕΧΩΡΙΣΤΟ FarmersMSP (role=citizen
# στο topology.conf), ΟΧΙ κάτω από τον OpekepeMSP. Staff (OPEKEPE) καταχωρεί το
# ΑΦΜ στο farmers-CA με το ΑΦΜ ως embedded cert attribute (`:ecert`), ώστε το
# subsidy chaincode να δένει app.FarmerID == cert.attr.afm. Ο αγρότης μετά κάνει
# enroll ΜΟΝΟΣ του (CSR από το wallet-extension → backend enrollment proxy), οπότε
# το ιδιωτικό κλειδί δεν φεύγει ποτέ από τη συσκευή του.
_farmer_register_ca() {
  local afm=$1 full_name=$2 category=$3 birth_year=$4
  local fabric_id="farmer_${afm}"
  local tmp_secret="tmp-$(openssl rand -hex 8)"
  local farmers_msp_dir; farmers_msp_dir="$(topo_msp_dir farmers)"
  local ca_cert="${DEPLOY_DIR}/organizations/fabric-ca/farmers/ca-cert.pem"
  local ca_admin_msp="${DEPLOY_DIR}/organizations/${farmers_msp_dir}/ca-admin/msp"
  local ca_url="https://$(ca_endpoint farmers)"
  local caname; caname="$(ca_name farmers)"

  [ -d "${ca_admin_msp}" ] || die "FarmersMSP CA admin not enrolled (${ca_admin_msp}) — run './network.sh crypto' first"

  info "  Registering farmer ${afm} in FarmersMSP CA (${caname})..."
  local reg_out
  reg_out=$(fabric-ca-client register \
    --caname "${caname}" --tls.certfiles "${ca_cert}" \
    --id.name "${fabric_id}" --id.secret "${tmp_secret}" --id.type client \
    --id.attrs "afm=${afm}:ecert,category=${category}:ecert,role=farmer:ecert,hf.Revoker=false" \
    --url "${ca_url}" --mspdir "${ca_admin_msp}" 2>&1) || true

  if echo "${reg_out}" | grep -q "already registered"; then
    info "  Farmer ${afm} already in CA → resetting enrollment secret..."
    fabric-ca-client identity modify "${fabric_id}" --secret "${tmp_secret}" \
      --caname "${caname}" --tls.certfiles "${ca_cert}" \
      --url "${ca_url}" --mspdir "${ca_admin_msp}" >/dev/null 2>&1 \
      || { error "Failed to reset secret for ${fabric_id}"; echo "${reg_out}" >&2; exit 1; }
  elif echo "${reg_out}" | grep -qiE "error|failure"; then
    error "CA registration failed for ${fabric_id}:"; echo "${reg_out}" >&2; exit 1
  fi

  info ""
  info "  ✓ Farmer ${afm} registered in FarmersMSP CA."
  info "  ─────────────────────────────────────────────────────"
  info "  Δώσε αυτά στον αγρότη για να κάνει enroll (self-custody, CSR από το wallet):"
  info "    FARMER_ID  : ${afm}"
  info "    FABRIC_ID  : ${fabric_id}"
  info "    SECRET     : ${tmp_secret}"
  info "    MSP_ID     : FarmersMSP"
  info "    CA_URL     : https://${fabric_id}:${tmp_secret}@$(ca_endpoint farmers)"
  info "    CA_CERT    : ${ca_cert}"
  info "  ─────────────────────────────────────────────────────"
}

# ─── On-chain registration ────────────────────────────────────────────────────
_farmer_register_chain() {
  local afm=$1 full_name=$2 category=$3 birth_year=$4
  _orchCtx
  local fabric_id="farmer_${afm}"
  local farmer_json invoke_args
  farmer_json=$(python3 -c "
import json
print(json.dumps({
    'farmerId':  '${afm}',
    'fabricId':  '${fabric_id}',
    'fullName':  '${full_name}',
    'category':  '${category}',
    'birthYear':  ${birth_year}
}))
")
  invoke_args=$(python3 -c "
import json
print(json.dumps({'function': 'FarmerContract:RegisterFarmer', 'Args': [${farmer_json@Q}]}))
")

  info "  Calling RegisterFarmer on-chain for ${afm}..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${ORCH_MSPID}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${ORCH_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${ORCH_ADMIN}" \
  CORE_PEER_ADDRESS="$(peer_address "${ORCH}")" \
  peer chaincode invoke \
    -C "${CHANNEL_NAME}" -n entitlement-chaincode -c "${invoke_args}" \
    --peerAddresses "$(peer_address "${ORCH}")" --tlsRootCertFiles "${ORCH_TLS}/ca.crt" \
    -o "$(orderer_endpoint "${ORCH}")" --ordererTLSHostnameOverride "orderer0.${ORCH}" \
    --tls --cafile "${ORCH_ORD_TLS}/ca.crt" \
    --waitForEvent 2>&1 | grep -E "Chaincode invoke|Error|ERRO|txid"
  info "  ✓ Farmer ${afm} registered on-chain."
}

# ─── Query / Deactivate ───────────────────────────────────────────────────────
_farmer_get() {
  local afm=$1; _orchCtx
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${ORCH_MSPID}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${ORCH_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${ORCH_ADMIN}" \
  CORE_PEER_ADDRESS="$(peer_address "${ORCH}")" \
  peer chaincode query -C "${CHANNEL_NAME}" -n entitlement-chaincode \
    -c "{\"function\":\"FarmerContract:GetFarmer\",\"Args\":[\"${afm}\"]}" \
    2>/dev/null | python3 -m json.tool
}

_farmer_deactivate() {
  local afm=$1; _orchCtx
  info "  Deactivating farmer ${afm}..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${ORCH_MSPID}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${ORCH_TLS}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${ORCH_ADMIN}" \
  CORE_PEER_ADDRESS="$(peer_address "${ORCH}")" \
  peer chaincode invoke -C "${CHANNEL_NAME}" -n entitlement-chaincode \
    -c "{\"function\":\"FarmerContract:DeactivateFarmer\",\"Args\":[\"${afm}\"]}" \
    --peerAddresses "$(peer_address "${ORCH}")" --tlsRootCertFiles "${ORCH_TLS}/ca.crt" \
    -o "$(orderer_endpoint "${ORCH}")" --ordererTLSHostnameOverride "orderer0.${ORCH}" \
    --tls --cafile "${ORCH_ORD_TLS}/ca.crt" \
    --waitForEvent 2>&1 | grep -E "Chaincode invoke|Error|ERRO|txid"
  info "  ✓ Farmer ${afm} deactivated."
}

# ─── entry point (called from network.sh dispatch) ────────────────────────────
farmerCommand() {
  local subcmd="${1:-help}"; shift || true
  local afm="" full_name="" category="" birth_year=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --afm)        afm="$2";        shift 2 ;;
      --name)       full_name="$2";  shift 2 ;;
      --category)   category="$2";   shift 2 ;;
      --birth-year) birth_year="$2"; shift 2 ;;
      *) error "Unknown flag: $1"; exit 1 ;;
    esac
  done

  local usage="--afm <ΑΦΜ> --name <name> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>"
  case "${subcmd}" in
    register-ca)
      { [ -z "${afm}" ] || [ -z "${full_name}" ] || [ -z "${category}" ] || [ -z "${birth_year}" ]; } \
        && { error "Usage: farmer register-ca ${usage}"; exit 1; }
      _farmer_register_ca "${afm}" "${full_name}" "${category}" "${birth_year}" ;;
    register-chain)
      { [ -z "${afm}" ] || [ -z "${full_name}" ] || [ -z "${category}" ] || [ -z "${birth_year}" ]; } \
        && { error "Usage: farmer register-chain ${usage}"; exit 1; }
      _farmer_register_chain "${afm}" "${full_name}" "${category}" "${birth_year}" ;;
    register)
      { [ -z "${afm}" ] || [ -z "${full_name}" ] || [ -z "${category}" ] || [ -z "${birth_year}" ]; } \
        && { error "Usage: farmer register ${usage}"; exit 1; }
      _farmer_register_ca    "${afm}" "${full_name}" "${category}" "${birth_year}"
      _farmer_register_chain "${afm}" "${full_name}" "${category}" "${birth_year}" ;;
    get)
      [ -z "${afm}" ] && { error "Usage: farmer get --afm <ΑΦΜ>"; exit 1; }
      _farmer_get "${afm}" ;;
    deactivate)
      [ -z "${afm}" ] && { error "Usage: farmer deactivate --afm <ΑΦΜ>"; exit 1; }
      _farmer_deactivate "${afm}" ;;
    help|*)
      cat <<EOF

  Usage: network.sh farmer <subcmd> [flags]

  register        ${usage}
                  CA + on-chain registration (full flow)
  register-ca     CA-only (τυπώνει enrollment URL για τον αγρότη)
  register-chain  On-chain only
  get             --afm <ΑΦΜ>   Query farmer profile from World State
  deactivate      --afm <ΑΦΜ>   Απενεργοποίηση αγρότη
EOF
      ;;
  esac
}
