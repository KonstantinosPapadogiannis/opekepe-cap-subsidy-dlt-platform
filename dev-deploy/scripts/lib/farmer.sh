#!/bin/bash
# lib/farmer.sh — Farmer lifecycle management (OPEKEPE admin side).
# Sourced by network.sh; do not execute directly.
#
# Commands:
#   farmer register-ca   --afm <ΑΦΜ> --name <"Ονοματεπώνυμο"> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>
#       Καταχωρεί τον αγρότη στην OPEKEPE CA. Τυπώνει enrollment URL για τον αγρότη.
#
#   farmer register-chain --afm <ΑΦΜ> --name <"Ονοματεπώνυμο"> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>
#       Καλεί RegisterFarmer on-chain (αποθηκεύει profile στο World State).
#
#   farmer register      --afm <ΑΦΜ> --name <"Ονοματεπώνυμο"> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>
#       Και τα δύο παραπάνω μαζί.
#
#   farmer get           --afm <ΑΦΜ>
#       Query GetFarmer from World State.
#
#   farmer deactivate    --afm <ΑΦΜ>
#       Απενεργοποίηση αγρότη on-chain.

# ─── CA registration (OPEKEPE admin) ──────────────────────────────────────────

_farmer_register_ca() {
  local afm=$1 full_name=$2 category=$3 birth_year=$4

  local fabric_id="farmer_${afm}"
  local tmp_secret="tmp-$(openssl rand -hex 8)"

  local ca_cert="${NETWORK_DIR}/organizations/fabric-ca/opekepe/ca-cert.pem"
  local ca_admin_msp="${NETWORK_DIR}/organizations/opekepeMSP/ca-admin/msp"
  local ca_url="https://localhost:7054"
  local ca_name="ca.opekepe"

  info "  Registering farmer ${afm} in OPEKEPE CA..."
  local reg_out
  reg_out=$(fabric-ca-client register \
    --caname "${ca_name}" \
    --tls.certfiles "${ca_cert}" \
    --id.name  "${fabric_id}" \
    --id.secret "${tmp_secret}" \
    --id.type  client \
    --id.attrs "afm=${afm},category=${category},role=farmer,hf.Revoker=false" \
    --url "${ca_url}" \
    --mspdir "${ca_admin_msp}" 2>&1) || true

  if echo "${reg_out}" | grep -q "already registered"; then
    # Identity already exists from a previous run: the CA still holds the OLD
    # secret, so a freshly-generated one would fail enrollment (Auth error 20).
    # Reset the password to our new secret so the printed URL is always valid.
    info "  Farmer ${afm} already in CA → resetting enrollment secret..."
    fabric-ca-client identity modify "${fabric_id}" \
      --secret "${tmp_secret}" \
      --caname "${ca_name}" \
      --tls.certfiles "${ca_cert}" \
      --url "${ca_url}" \
      --mspdir "${ca_admin_msp}" >/dev/null 2>&1 \
      || { error "Failed to reset secret for ${fabric_id}"; echo "${reg_out}" >&2; exit 1; }
  elif echo "${reg_out}" | grep -qiE "error|failure"; then
    error "CA registration failed for ${fabric_id}:"
    echo "${reg_out}" >&2
    exit 1
  fi

  info ""
  info "  ✓ Farmer ${afm} registered in CA."
  info "  ─────────────────────────────────────────────────────"
  info "  Δώσε αυτά στον αγρότη για να κάνει enroll:"
  info "    FARMER_ID  : ${afm}"
  info "    FABRIC_ID  : ${fabric_id}"
  info "    CA_URL     : https://${fabric_id}:${tmp_secret}@localhost:7054"
  info "    CA_CERT    : ${ca_cert}"
  info "  ─────────────────────────────────────────────────────"
  info "  (ο αγρότης τρέχει: ./farmer-enroll.sh --fabric-id ${fabric_id} --ca-url <URL> --ca-cert <CERT>)"
}

# ─── On-chain registration ────────────────────────────────────────────────────

_farmer_register_chain() {
  local afm=$1 full_name=$2 category=$3 birth_year=$4

  local fabric_id="farmer_${afm}"

  local opekepe_tls="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
  local opekepe_admin="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"

  local farmer_json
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

  local invoke_args
  invoke_args=$(python3 -c "
import json
print(json.dumps({'function': 'FarmerContract:RegisterFarmer', 'Args': [${farmer_json@Q}]}))
")

  info "  Calling RegisterFarmer on-chain for ${afm}..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID=OpekepeMSP \
  CORE_PEER_TLS_ROOTCERT_FILE="${opekepe_tls}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${opekepe_admin}" \
  CORE_PEER_ADDRESS="localhost:7051" \
  peer chaincode invoke \
    -C "${CHANNEL_NAME}" \
    -n entitlement-chaincode \
    -c "${invoke_args}" \
    --peerAddresses localhost:7051 \
      --tlsRootCertFiles "${opekepe_tls}/ca.crt" \
    -o "${ORDERER_ADDR}" \
    --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
    --tls --cafile "${ORDERER_TLS}/ca.crt" \
    --waitForEvent 2>&1 | grep -E "Chaincode invoke|Error|ERRO|txid"
  info "  ✓ Farmer ${afm} registered on-chain."
}

# ─── Query ────────────────────────────────────────────────────────────────────

_farmer_get() {
  local afm=$1

  local opekepe_tls="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
  local opekepe_admin="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"

  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID=OpekepeMSP \
  CORE_PEER_TLS_ROOTCERT_FILE="${opekepe_tls}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${opekepe_admin}" \
  CORE_PEER_ADDRESS="localhost:7051" \
  peer chaincode query \
    -C "${CHANNEL_NAME}" \
    -n entitlement-chaincode \
    -c "{\"function\":\"FarmerContract:GetFarmer\",\"Args\":[\"${afm}\"]}" \
    2>/dev/null | python3 -m json.tool
}

# ─── Deactivate ───────────────────────────────────────────────────────────────

_farmer_deactivate() {
  local afm=$1

  local opekepe_tls="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
  local opekepe_admin="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"

  info "  Deactivating farmer ${afm}..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID=OpekepeMSP \
  CORE_PEER_TLS_ROOTCERT_FILE="${opekepe_tls}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${opekepe_admin}" \
  CORE_PEER_ADDRESS="localhost:7051" \
  peer chaincode invoke \
    -C "${CHANNEL_NAME}" \
    -n entitlement-chaincode \
    -c "{\"function\":\"FarmerContract:DeactivateFarmer\",\"Args\":[\"${afm}\"]}" \
    --peerAddresses localhost:7051 \
      --tlsRootCertFiles "${opekepe_tls}/ca.crt" \
    -o "${ORDERER_ADDR}" \
    --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
    --tls --cafile "${ORDERER_TLS}/ca.crt" \
    --waitForEvent 2>&1 | grep -E "Chaincode invoke|Error|ERRO|txid"
  info "  ✓ Farmer ${afm} deactivated."
}

# ─── Entry point (called from network.sh dispatch) ───────────────────────────

farmerCommand() {
  local subcmd="${1:-help}"
  shift || true

  local afm="" full_name="" category="" birth_year=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --afm)        afm="$2";       shift 2 ;;
      --name)       full_name="$2"; shift 2 ;;
      --category)   category="$2";  shift 2 ;;
      --birth-year) birth_year="$2";shift 2 ;;
      *) error "Unknown flag: $1"; exit 1 ;;
    esac
  done

  case "${subcmd}" in
    register-ca)
      [ -z "${afm}" ] || [ -z "${full_name}" ] || [ -z "${category}" ] || [ -z "${birth_year}" ] \
        && { error "Usage: farmer register-ca --afm <ΑΦΜ> --name <name> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>"; exit 1; }
      _farmer_register_ca "${afm}" "${full_name}" "${category}" "${birth_year}"
      ;;
    register-chain)
      [ -z "${afm}" ] || [ -z "${full_name}" ] || [ -z "${category}" ] || [ -z "${birth_year}" ] \
        && { error "Usage: farmer register-chain --afm <ΑΦΜ> --name <name> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>"; exit 1; }
      _farmer_register_chain "${afm}" "${full_name}" "${category}" "${birth_year}"
      ;;
    register)
      [ -z "${afm}" ] || [ -z "${full_name}" ] || [ -z "${category}" ] || [ -z "${birth_year}" ] \
        && { error "Usage: farmer register --afm <ΑΦΜ> --name <name> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>"; exit 1; }
      _farmer_register_ca    "${afm}" "${full_name}" "${category}" "${birth_year}"
      _farmer_register_chain "${afm}" "${full_name}" "${category}" "${birth_year}"
      ;;
    get)
      [ -z "${afm}" ] && { error "Usage: farmer get --afm <ΑΦΜ>"; exit 1; }
      _farmer_get "${afm}"
      ;;
    deactivate)
      [ -z "${afm}" ] && { error "Usage: farmer deactivate --afm <ΑΦΜ>"; exit 1; }
      _farmer_deactivate "${afm}"
      ;;
    help|*)
      echo ""
      echo "  Usage: network.sh farmer <subcmd> [flags]"
      echo ""
      echo "  Subcmds:"
      echo "    register      --afm <ΑΦΜ> --name <name> --category <PROFESSIONAL|YOUNG> --birth-year <YYYY>"
      echo "                  CA + on-chain registration (full flow)"
      echo "    register-ca   --afm ...   CA-only (τυπώνει enrollment URL για τον αγρότη)"
      echo "    register-chain --afm ...  On-chain only (αν η CA εγγραφή έγινε χωριστά)"
      echo "    get           --afm <ΑΦΜ>  Query farmer profile from World State"
      echo "    deactivate    --afm <ΑΦΜ>  Απενεργοποίηση αγρότη"
      echo ""
      ;;
  esac
}
