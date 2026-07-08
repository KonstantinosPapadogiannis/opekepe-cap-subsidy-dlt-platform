#!/bin/bash
# lib/channel.sh — Fabric channel lifecycle: genesis block, orderer join, peer join.
# Sourced by network.sh; do not execute directly.

joinOrderersDistributed() {
  info "Joining orderers (distributed — Tailscale hostnames)..."
  local genesis="${NETWORK_DIR}/channel-artifacts/${CHANNEL_NAME}.block"

  local orderers=(
    "opekepe:7053:opekepeMSP"
    "aade:7053:aaadeMSP"
    "regional:7053:regionalMSP"
    "ministry:7053:ministryMSP"
  )

  for entry in "${orderers[@]}"; do
    IFS=':' read -r org admin_port msp_dir <<< "${entry}"
    local tls_dir="${NETWORK_DIR}/organizations/${msp_dir}/orderers/orderer0.${org}/tls"
    info "  orderer0.${org} (orderer0.${org}:${admin_port})..."
    osnadmin channel join \
      --channelID   "${CHANNEL_NAME}" \
      --config-block "${genesis}" \
      -o "orderer0.${org}:${admin_port}" \
      --ca-file      "${tls_dir}/ca.crt" \
      --client-cert  "${tls_dir}/server.crt" \
      --client-key   "${tls_dir}/server.key"
  done
  info "All orderers joined (distributed)."
}

_joinPeerDistributed() {
  local org=$1 mspid=$2 msp_dir_name=$3
  local peer_tls="${NETWORK_DIR}/organizations/${msp_dir_name}/peers/peer0.${org}/tls"
  local admin_msp="${NETWORK_DIR}/organizations/${msp_dir_name}/users/Admin@${org}/msp"

  info "  peer0.${org} (peer0.${org}:7051)..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${mspid}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${peer_tls}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${admin_msp}" \
  CORE_PEER_ADDRESS="peer0.${org}:7051" \
  peer channel join -b "${NETWORK_DIR}/channel-artifacts/${CHANNEL_NAME}.block"
}

joinAllPeersDistributed() {
  info "Joining peers (distributed — Tailscale hostnames, waiting 5s for orderer leader)..."
  sleep 5

  _joinPeerDistributed opekepe    OpekepeMSP    opekepeMSP
  _joinPeerDistributed aade       AAADEMSP      aaadeMSP
  _joinPeerDistributed regional   RegionalMSP   regionalMSP
  _joinPeerDistributed ministry   MinistryMSP   ministryMSP
  _joinPeerDistributed bank       BankMSP       bankMSP
  _joinPeerDistributed euobserver EUObserverMSP euobserverMSP

  info "All peers joined (distributed)."
}

generateGenesisBlock() {
  info "Generating genesis block for channel '${CHANNEL_NAME}'..."
  mkdir -p "${NETWORK_DIR}/channel-artifacts"
  configtxgen \
    -profile SubsidyChannel \
    -outputBlock "${NETWORK_DIR}/channel-artifacts/${CHANNEL_NAME}.block" \
    -channelID "${CHANNEL_NAME}"
}

joinOrderers() {
  # Join all 4 orderers to the channel via the Channel Participation API (osnadmin).
  # Fabric 3.0 uses ORDERER_CHANNELPARTICIPATION_ENABLED=true + BOOTSTRAPMETHOD=none.
  # Each orderer is contacted on its admin port (host:adminPort) from the host machine.
  info "Joining orderers to channel '${CHANNEL_NAME}'..."
  local genesis="${NETWORK_DIR}/channel-artifacts/${CHANNEL_NAME}.block"

  # ORG : ADMIN_PORT : MSP_DIR_NAME
  local orderers=(
    "opekepe:7053:opekepeMSP"
    "aade:8053:aaadeMSP"
    "regional:9053:regionalMSP"
    "ministry:10053:ministryMSP"
  )

  for entry in "${orderers[@]}"; do
    IFS=':' read -r org admin_port msp_dir <<< "${entry}"
    local tls_dir="${NETWORK_DIR}/organizations/${msp_dir}/orderers/orderer0.${org}/tls"
    info "  orderer0.${org} (admin :${admin_port})..."
    osnadmin channel join \
      --channelID  "${CHANNEL_NAME}" \
      --config-block "${genesis}" \
      -o "localhost:${admin_port}" \
      --ca-file      "${tls_dir}/ca.crt" \
      --client-cert  "${tls_dir}/server.crt" \
      --client-key   "${tls_dir}/server.key"
  done
  info "All orderers joined."
}

_joinPeer() {
  local org=$1 mspid=$2 peer_port=$3 msp_dir_name=$4
  local peer_tls="${NETWORK_DIR}/organizations/${msp_dir_name}/peers/peer0.${org}/tls"
  local admin_msp="${NETWORK_DIR}/organizations/${msp_dir_name}/users/Admin@${org}/msp"

  info "  peer0.${org}..."
  CORE_PEER_TLS_ENABLED=true \
  CORE_PEER_LOCALMSPID="${mspid}" \
  CORE_PEER_TLS_ROOTCERT_FILE="${peer_tls}/ca.crt" \
  CORE_PEER_MSPCONFIGPATH="${admin_msp}" \
  CORE_PEER_ADDRESS="localhost:${peer_port}" \
  peer channel join -b "${NETWORK_DIR}/channel-artifacts/${CHANNEL_NAME}.block"
}

joinAllPeers() {
  # Wait briefly for SmartBFT leader election before asking peers to fetch the block.
  info "Joining peers to channel '${CHANNEL_NAME}' (waiting 5s for orderer leader)..."
  sleep 5

  # ORG : MSPID : PEER_PORT : MSP_DIR_NAME
  _joinPeer opekepe    OpekepeMSP    7051  opekepeMSP
  _joinPeer aade       AAADEMSP      8051  aaadeMSP
  _joinPeer regional   RegionalMSP   9051  regionalMSP
  _joinPeer ministry   MinistryMSP   10051 ministryMSP
  _joinPeer bank       BankMSP       11051 bankMSP
  _joinPeer euobserver EUObserverMSP 12051 euobserverMSP

  info "All peers joined."
}
