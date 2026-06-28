#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Βήμα 3β: Channel creation + Chaincode deploy
# Εκτελείται ΜΕΣΑ στο lxc-opekepe, μετά τα start.sh όλων των containers
#
# Αυτό τρέχει ΜΙΑ ΦΟΡΑ (initial setup).
# Αν το channel υπάρχει ήδη, παράλειψε.
#
# Χρήση: sudo lxc-attach -n lxc-opekepe -- bash /opt/opekepe-hlf/deploy/opekepe/fabric-init.sh
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="/opt/opekepe-hlf"
DEPLOY_DIR="${SCRIPT_DIR}/deploy"
export PATH="${SCRIPT_DIR}/bin:$PATH"
export FABRIC_CFG_PATH="${SCRIPT_DIR}"

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
BLUE='\033[0;34m'; BOLD='\033[1m'; NC='\033[0m'
info()    { echo -e "${BLUE}[INFO]${NC}  $*"; }
success() { echo -e "${GREEN}[OK]${NC}    $*"; }
warn()    { echo -e "${YELLOW}[WARN]${NC}  $*"; }
die()     { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step()    { echo -e "\n${BOLD}${CYAN}>>> $*${NC}"; }

# ─── Org definitions ──────────────────────────────────────────────────────────
CHANNEL="subsidychannel"
OPEKEPE_MSP="${SCRIPT_DIR}/organizations/opekepeMSP"
OPEKEPE_PEER="10.0.1.1:7051"
OPEKEPE_ORDERER="10.0.1.1:7050"

export CORE_PEER_TLS_ENABLED=true
export CORE_PEER_LOCALMSPID=OpekepeMSP
export CORE_PEER_TLS_ROOTCERT_FILE="${OPEKEPE_MSP}/peers/peer0.opekepe/tls/ca.crt"
export CORE_PEER_MSPCONFIGPATH="${OPEKEPE_MSP}/users/Admin@opekepe/msp"
export CORE_PEER_ADDRESS="${OPEKEPE_PEER}"

ORDERER_CA="${OPEKEPE_MSP}/orderers/orderer0.opekepe/tls/ca.crt"
ORDERER_ADMIN_TLS_SIGN_CERT="${OPEKEPE_MSP}/orderers/orderer0.opekepe/tls/server.crt"
ORDERER_ADMIN_TLS_PRIVATE_KEY="${OPEKEPE_MSP}/orderers/orderer0.opekepe/tls/server.key"

# ─── Helper: join_channel ──────────────────────────────────────────────────────
join_peer() {
    local org="$1"
    local ip="$2"
    local msp_id="$3"
    local msp_path="${SCRIPT_DIR}/organizations/${org}MSP"

    export CORE_PEER_LOCALMSPID="${msp_id}"
    export CORE_PEER_TLS_ROOTCERT_FILE="${msp_path}/peers/peer0.${org}/tls/ca.crt"
    export CORE_PEER_MSPCONFIGPATH="${msp_path}/users/Admin@${org}/msp"
    export CORE_PEER_ADDRESS="${ip}:7051"

    peer channel join -b "${SCRIPT_DIR}/channel-artifacts/${CHANNEL}.block" \
        --tls --cafile "${ORDERER_CA}" 2>&1 | tail -5
}

# ─── 1. Genesis block + channel join ──────────────────────────────────────────
step "Δημιουργία channel: $CHANNEL"

CHANNEL_BLOCK="${SCRIPT_DIR}/channel-artifacts/${CHANNEL}.block"

if [[ -f "$CHANNEL_BLOCK" ]]; then
    info "Channel block υπάρχει ήδη — παράλειψη genesis"
else
    mkdir -p "${SCRIPT_DIR}/channel-artifacts"

    # osnadmin: join channel (Fabric 3.0 — χωρίς genesis block generation)
    # Χρειάζεται το configtx.yaml και το channel profile
    osnadmin channel join \
        --channelID "${CHANNEL}" \
        --config-block "${SCRIPT_DIR}/channel-artifacts/${CHANNEL}.block" \
        -o "${OPEKEPE_ORDERER}:7053" \
        --ca-file "${ORDERER_CA}" \
        --client-cert "${ORDERER_ADMIN_TLS_SIGN_CERT}" \
        --client-key "${ORDERER_ADMIN_TLS_PRIVATE_KEY}" \
        --config "${SCRIPT_DIR}/channel-artifacts/${CHANNEL}.tx" 2>&1 | tail -10 || \
        warn "osnadmin join: ίσως το channel υπάρχει ήδη"
fi

step "Peer OPEKEPE join channel"
CORE_PEER_LOCALMSPID=OpekepeMSP
CORE_PEER_TLS_ROOTCERT_FILE="${OPEKEPE_MSP}/peers/peer0.opekepe/tls/ca.crt"
CORE_PEER_MSPCONFIGPATH="${OPEKEPE_MSP}/users/Admin@opekepe/msp"
CORE_PEER_ADDRESS="${OPEKEPE_PEER}"
peer channel join -b "${CHANNEL_BLOCK}" --tls --cafile "${ORDERER_CA}" 2>&1 || \
    warn "Peer ίσως έχει ήδη κάνει join"

step "Λοιποί peers join channel"
join_peer "aade"       "10.0.2.1" "AAADEMSP"
join_peer "regional"   "10.0.3.1" "RegionalMSP"
join_peer "ministry"   "10.0.4.1" "MinistryMSP"
join_peer "bank"       "10.0.5.1" "BankMSP"
join_peer "euobserver" "10.0.6.1" "EUObserverMSP"

# ─── 2. Orderers join channel (για AADE, Regional, Ministry) ─────────────────
step "Orderers join channel"
for org_orderer in "aade:10.0.2.1:AAADEMSP" "regional:10.0.3.1:RegionalMSP" "ministry:10.0.4.1:MinistryMSP"; do
    IFS=: read -r org ip msp_id <<< "$org_orderer"
    msp_path="${SCRIPT_DIR}/organizations/${org}MSP"
    osnadmin channel join \
        --channelID "${CHANNEL}" \
        --config-block "${CHANNEL_BLOCK}" \
        -o "${ip}:7053" \
        --ca-file "${msp_path}/orderers/orderer0.${org}/tls/ca.crt" \
        --client-cert "${msp_path}/orderers/orderer0.${org}/tls/server.crt" \
        --client-key "${msp_path}/orderers/orderer0.${org}/tls/server.key" \
        2>&1 | tail -5 || warn "Orderer ${org} ίσως έχει ήδη κάνει join"
done

# Επαναφορά OPEKEPE env
export CORE_PEER_LOCALMSPID=OpekepeMSP
export CORE_PEER_TLS_ROOTCERT_FILE="${OPEKEPE_MSP}/peers/peer0.opekepe/tls/ca.crt"
export CORE_PEER_MSPCONFIGPATH="${OPEKEPE_MSP}/users/Admin@opekepe/msp"
export CORE_PEER_ADDRESS="${OPEKEPE_PEER}"

# ─── 3. Chaincode deploy ──────────────────────────────────────────────────────
deploy_chaincode() {
    local cc_name="$1"
    local cc_dir="${SCRIPT_DIR}/chaincode/${cc_name}"
    local cc_label="${cc_name}_1.0"
    local cc_pkg="${SCRIPT_DIR}/channel-artifacts/${cc_name}.tar.gz"
    local policy="$2"
    local collections_config="${3:-}"

    step "Chaincode: $cc_name"

    # Package (αν δεν υπάρχει)
    if [[ ! -f "$cc_pkg" ]]; then
        peer lifecycle chaincode package "$cc_pkg" \
            --path "$cc_dir" \
            --lang golang \
            --label "$cc_label"
        success "Packaged: $cc_pkg"
    fi

    # Install σε OPEKEPE peer
    peer lifecycle chaincode install "$cc_pkg"

    # Βρες το package ID
    CC_PKG_ID=$(peer lifecycle chaincode queryinstalled 2>&1 | grep "${cc_label}" | awk '{print $3}' | tr -d ',')
    info "Package ID: $CC_PKG_ID"

    # Approve για OPEKEPE
    peer lifecycle chaincode approveformyorg \
        -o "${OPEKEPE_ORDERER}:7050" \
        --ordererTLSHostnameOverride orderer0.opekepe \
        --tls --cafile "${ORDERER_CA}" \
        --channelID "${CHANNEL}" \
        --name "${cc_name}" \
        --version "1.0" \
        --package-id "${CC_PKG_ID}" \
        --sequence 1 \
        $([ -n "$collections_config" ] && echo "--collections-config $collections_config") \
        --signature-policy "$policy"

    # Install + approve για τους υπόλοιπους peers
    for org_info in "aade:10.0.2.1:AAADEMSP" "regional:10.0.3.1:RegionalMSP" "ministry:10.0.4.1:MinistryMSP" "bank:10.0.5.1:BankMSP" "euobserver:10.0.6.1:EUObserverMSP"; do
        IFS=: read -r org ip msp_id <<< "$org_info"
        msp_path="${SCRIPT_DIR}/organizations/${org}MSP"

        export CORE_PEER_LOCALMSPID="${msp_id}"
        export CORE_PEER_TLS_ROOTCERT_FILE="${msp_path}/peers/peer0.${org}/tls/ca.crt"
        export CORE_PEER_MSPCONFIGPATH="${msp_path}/users/Admin@${org}/msp"
        export CORE_PEER_ADDRESS="${ip}:7051"

        peer lifecycle chaincode install "$cc_pkg" 2>&1 | tail -3
        peer lifecycle chaincode approveformyorg \
            -o "${OPEKEPE_ORDERER}:7050" \
            --ordererTLSHostnameOverride orderer0.opekepe \
            --tls --cafile "${ORDERER_CA}" \
            --channelID "${CHANNEL}" \
            --name "${cc_name}" \
            --version "1.0" \
            --package-id "${CC_PKG_ID}" \
            --sequence 1 \
            $([ -n "$collections_config" ] && echo "--collections-config $collections_config") \
            --signature-policy "$policy" 2>&1 | tail -3
    done

    # Restore OPEKEPE
    export CORE_PEER_LOCALMSPID=OpekepeMSP
    export CORE_PEER_TLS_ROOTCERT_FILE="${OPEKEPE_MSP}/peers/peer0.opekepe/tls/ca.crt"
    export CORE_PEER_MSPCONFIGPATH="${OPEKEPE_MSP}/users/Admin@opekepe/msp"
    export CORE_PEER_ADDRESS="${OPEKEPE_PEER}"

    # Commit
    peer lifecycle chaincode commit \
        -o "${OPEKEPE_ORDERER}:7050" \
        --ordererTLSHostnameOverride orderer0.opekepe \
        --tls --cafile "${ORDERER_CA}" \
        --channelID "${CHANNEL}" \
        --name "${cc_name}" \
        --version "1.0" \
        --sequence 1 \
        $([ -n "$collections_config" ] && echo "--collections-config $collections_config") \
        --signature-policy "$policy" \
        --peerAddresses 10.0.1.1:7051 --tlsRootCertFiles "${OPEKEPE_MSP}/peers/peer0.opekepe/tls/ca.crt" \
        --peerAddresses 10.0.2.1:7051 --tlsRootCertFiles "${SCRIPT_DIR}/organizations/aadeMSP/peers/peer0.aade/tls/ca.crt" \
        --peerAddresses 10.0.3.1:7051 --tlsRootCertFiles "${SCRIPT_DIR}/organizations/regionalMSP/peers/peer0.regional/tls/ca.crt" \
        --peerAddresses 10.0.4.1:7051 --tlsRootCertFiles "${SCRIPT_DIR}/organizations/ministryMSP/peers/peer0.ministry/tls/ca.crt" \
        --peerAddresses 10.0.5.1:7051 --tlsRootCertFiles "${SCRIPT_DIR}/organizations/bankMSP/peers/peer0.bank/tls/ca.crt"

    success "Chaincode $cc_name committed!"
}

# Policy shortcuts
OPEKEPE_POLICY="OR('OpekepeMSP.peer','AAADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer','BankMSP.peer')"
ADMIN_POLICY="AND('OpekepeMSP.peer','MinistryMSP.peer')"

deploy_chaincode "policy-chaincode"    "$ADMIN_POLICY"
deploy_chaincode "entitlement-chaincode" "$OPEKEPE_POLICY" \
    "${SCRIPT_DIR}/chaincode/entitlement-chaincode/collections_config.json"
deploy_chaincode "subsidy-chaincode"   "$OPEKEPE_POLICY" \
    "${SCRIPT_DIR}/chaincode/subsidy-chaincode/collections_config.json"

# ─── 4. Seed policy ───────────────────────────────────────────────────────────
step "Seed: CAP 2026 policy"
POLICY_FILE="${SCRIPT_DIR}/network/policies/cap-2026-v1.json"
if [[ -f "$POLICY_FILE" ]]; then
    POLICY_JSON=$(cat "$POLICY_FILE")
    peer chaincode invoke \
        -o "${OPEKEPE_ORDERER}:7050" \
        --ordererTLSHostnameOverride orderer0.opekepe \
        --tls --cafile "${ORDERER_CA}" \
        --channelID "${CHANNEL}" \
        --name policy-chaincode \
        --peerAddresses 10.0.1.1:7051 --tlsRootCertFiles "${OPEKEPE_MSP}/peers/peer0.opekepe/tls/ca.crt" \
        --peerAddresses 10.0.4.1:7051 --tlsRootCertFiles "${SCRIPT_DIR}/organizations/ministryMSP/peers/peer0.ministry/tls/ca.crt" \
        -c "{\"function\":\"PolicyContract:CreatePolicy\",\"Args\":[\"CAP-2026-v1\",$(echo $POLICY_JSON | jq -c . | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read()))')]]}"
    success "CAP 2026 policy seeded!"
fi

success "Fabric network initialization ολοκληρώθηκε!"
echo ""
info "Channel: ${CHANNEL}"
info "Chaincodes: policy-chaincode, entitlement-chaincode, subsidy-chaincode"
peer channel list --tls --cafile "${ORDERER_CA}" 2>&1 || true
