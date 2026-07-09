#!/bin/bash
# lib/observability.sh — Network status, topology inspection, logs, channel info.
# Sourced by network.sh; do not execute directly.

# ─── Container & network status ───────────────────────────────────────────────

networkStatus() {
  section "Container Status (per-org projects)"
  local org
  for org in "${ORGS[@]}"; do
    echo -e "\n  ${C_YELLOW}${org}${C_NC}:"
    dc_org "${org}" ps
  done

  section "Docker Networks"
  local nets=(fabric-public opekepe-internal aade-internal regional-internal
              ministry-internal bank-internal euobserver-internal)
  for net in "${nets[@]}"; do
    if docker network inspect "${net}" &>/dev/null; then
      local count
      count=$(docker network inspect "${net}" --format '{{len .Containers}}')
      echo -e "  ${C_YELLOW}${net}${C_NC} — ${count} containers"
      docker network inspect "${net}" \
        --format '{{range .Containers}}    • {{.Name}}{{"\n"}}{{end}}'
    else
      echo -e "  ${C_RED}${net}${C_NC} — not found (network not up?)"
    fi
  done
}

# ─── Topology ─────────────────────────────────────────────────────────────────

networkInspect() {
  section "fabric-public — inter-org traffic (peers + orderers)"
  docker network inspect fabric-public \
    --format '{{range .Containers}}  {{printf "%-40s %s\n" .Name .IPv4Address}}{{end}}' \
    2>/dev/null | sort

  section "Per-org internal networks"
  local nets=(opekepe-internal aade-internal regional-internal
              ministry-internal bank-internal euobserver-internal)
  for net in "${nets[@]}"; do
    echo -e "\n  ${C_YELLOW}${net}${C_NC}:"
    docker network inspect "${net}" \
      --format '{{range .Containers}}    {{printf "%-45s %s\n" .Name .IPv4Address}}{{end}}' \
      2>/dev/null | sort
  done

  section "Isolation check — CA, CouchDB, Chaincode NOT in fabric-public"
  echo "  (These should show only org-internal networks, never fabric-public)"
  for pattern in ca. couchdb. entitlement-cc- subsidy-cc- policy-cc-; do
    docker ps --format '{{.Names}}' | grep "^${pattern}" | while read -r container; do
      local nets
      nets=$(docker inspect "${container}" \
        --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}} {{end}}' 2>/dev/null)
      printf "  %-40s [%s]\n" "${container}" "${nets}"
    done
  done
}

# ─── Logs ─────────────────────────────────────────────────────────────────────

networkLogs() {
  local service="${1:-}"
  if [ -z "${service}" ]; then
    echo ""
    echo "  Usage: network.sh logs <service>"
    echo ""
    echo "  Examples:"
    echo "    peer0.opekepe          orderer0.aade"
    echo "    ca.regional            couchdb.ministry"
    echo "    entitlement-cc-opekepe subsidy-cc-bank"
    echo ""
    exit 1
  fi
  # Every service name ends with its org key (peer0.opekepe, ca.aade,
  # entitlement-cc-bank …); map it back to the owning per-org compose project.
  local o org=""
  for o in "${ORGS[@]}"; do case "${service}" in *"${o}") org="${o}";; esac; done
  [ -n "${org}" ] || die "cannot map service '${service}' to an org (valid orgs: ${ORGS[*]})"
  dc_org "${org}" logs -f --tail=60 "${service}"
}

# ─── Channel info ─────────────────────────────────────────────────────────────

channelInfo() {
  local opekepe_tls="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
  local opekepe_admin="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"
  local base_env="CORE_PEER_TLS_ENABLED=true
    CORE_PEER_LOCALMSPID=OpekepeMSP
    CORE_PEER_TLS_ROOTCERT_FILE=${opekepe_tls}/ca.crt
    CORE_PEER_MSPCONFIGPATH=${opekepe_admin}
    CORE_PEER_ADDRESS=localhost:7051"

  section "Channel: ${CHANNEL_NAME}"
  env ${base_env} peer channel getinfo -c "${CHANNEL_NAME}"

  section "Committed Chaincodes"
  env ${base_env} peer lifecycle chaincode querycommitted -C "${CHANNEL_NAME}"

  section "Block Height per Peer"
  # ORG : MSPID : PEER_PORT : MSP_DIR_NAME
  local peers=(
    "opekepe:OpekepeMSP:7051:opekepeMSP"
    "aade:AAADEMSP:8051:aaadeMSP"
    "regional:RegionalMSP:9051:regionalMSP"
    "ministry:MinistryMSP:10051:ministryMSP"
    "bank:BankMSP:11051:bankMSP"
    "euobserver:EUObserverMSP:12051:euobserverMSP"
  )
  for entry in "${peers[@]}"; do
    IFS=':' read -r org mspid port msp_dir <<< "${entry}"
    local tls="${NETWORK_DIR}/organizations/${msp_dir}/peers/peer0.${org}/tls"
    local msp="${NETWORK_DIR}/organizations/${msp_dir}/users/Admin@${org}/msp"
    local raw
    raw=$(CORE_PEER_TLS_ENABLED=true \
      CORE_PEER_LOCALMSPID="${mspid}" \
      CORE_PEER_TLS_ROOTCERT_FILE="${tls}/ca.crt" \
      CORE_PEER_MSPCONFIGPATH="${msp}" \
      CORE_PEER_ADDRESS="localhost:${port}" \
      peer channel getinfo -c "${CHANNEL_NAME}" 2>/dev/null || echo "")
    local height
    height=$(echo "${raw}" | grep -oP '"height":\s*\K[0-9]+' || echo "?")
    printf "  peer0.%-12s height=%s\n" "${org}" "${height}"
  done
}