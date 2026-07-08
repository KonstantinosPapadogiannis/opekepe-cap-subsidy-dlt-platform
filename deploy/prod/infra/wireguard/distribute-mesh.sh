#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# distribute-mesh.sh — WireGuard Full Mesh: Δημιουργία + διανομή configs
#
# Τρέχει ΜΟΝΟ ΑΠΟ ΤΟ OPEKEPE MACHINE αφού μαζευτούν όλα τα public keys.
#
# Χρήση:
#   sudo ./distribute-mesh.sh \
#     opekepe=<PUBKEY>@<LAN_IP> \
#     aade=<PUBKEY>@<LAN_IP> \
#     regional=<PUBKEY>@<LAN_IP> \
#     ministry=<PUBKEY>@<LAN_IP> \
#     bank=<PUBKEY>@<LAN_IP> \
#     euobserver=<PUBKEY>@<LAN_IP>
#
# Παράδειγμα:
#   sudo ./distribute-mesh.sh \
#     opekepe=abc123...@192.168.1.10 \
#     aade=def456...@192.168.1.11 \
#     regional=ghi789...@192.168.1.12 \
#     ministry=jkl012...@192.168.1.13 \
#     bank=mno345...@192.168.1.14 \
#     euobserver=pqr678...@192.168.1.15
#
# OPEKEPE επιπλέον: αν θέλεις σύνδεση με Oracle VM για farmer-portal:
#   export ORACLE_PUBKEY="<oracle_hub_public_key>"
#   export ORACLE_IP="89.168.23.220"
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; RED='\033[0;31m'; NC='\033[0m'
step() { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
die()  { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "Τρέξε ως root: sudo $0 ..."
[[ $# -ge 2 ]] || die "Χρήση: sudo $0 opekepe=PUBKEY@LAN_IP aade=PUBKEY@LAN_IP ..."

SSH_KEY="${DEPLOY_SSH_KEY:-$HOME/.ssh/opekepe_deploy}"
SSH_USER="${DEPLOY_SSH_USER:-$(logname 2>/dev/null || echo ubuntu)}"
WG_PORT=51820
KEYS_DIR="/etc/wireguard/keys"
TMP_DIR=$(mktemp -d)
trap "rm -rf $TMP_DIR" EXIT

# ── Parse arguments ───────────────────────────────────────────────────────────
declare -A ORG_PUBKEY
declare -A ORG_LAN_IP
declare -A ORG_WG_IP=(
    [opekepe]=10.99.1.1
    [aade]=10.99.1.2
    [regional]=10.99.1.3
    [ministry]=10.99.1.4
    [bank]=10.99.1.5
    [euobserver]=10.99.1.6
)

ORGS=(opekepe aade regional ministry bank euobserver)

for arg in "$@"; do
    ORG="${arg%%=*}"
    REST="${arg#*=}"
    PUBKEY="${REST%%@*}"
    LAN_IP="${REST#*@}"
    [[ -v "ORG_WG_IP[$ORG]" ]] || die "Άγνωστο org: $ORG"
    ORG_PUBKEY[$ORG]="$PUBKEY"
    ORG_LAN_IP[$ORG]="$LAN_IP"
done

# Επαλήθευση ότι έχουμε όλα
for org in "${ORGS[@]}"; do
    [[ -v "ORG_PUBKEY[$org]" ]] || die "Λείπει το org: $org — δώσε $org=PUBKEY@LAN_IP"
done

# ── Διάβασε τα δικά μας keys (OPEKEPE) ───────────────────────────────────────
MY_PRIVATE=$(cat "$KEYS_DIR/opekepe-private.key" 2>/dev/null) || \
    die "Δεν βρέθηκε το OPEKEPE private key. Τρέξε πρώτα: sudo ./setup-mesh-peer.sh opekepe"

step "Δημιουργία WireGuard configs για κάθε org"

generate_conf() {
    local target_org="$1"
    local my_wg_ip="${ORG_WG_IP[$target_org]}"
    local my_private

    if [[ "$target_org" == "opekepe" ]]; then
        my_private=$(cat "$KEYS_DIR/opekepe-private.key")
    else
        # Για άλλα orgs: χρησιμοποιούμε placeholder — θα αντικατασταθεί
        # με το πραγματικό private key που είναι ήδη στο κάθε machine
        my_private="PLACEHOLDER_REPLACED_ON_MACHINE"
    fi

    local conf_file="$TMP_DIR/wg0-${target_org}.conf"

    cat > "$conf_file" <<CONFEOF
[Interface]
# ${target_org^^} — WireGuard Mesh IP: ${my_wg_ip}
Address    = ${my_wg_ip}/16
PrivateKey = PRIVATE_KEY_PLACEHOLDER
ListenPort = ${WG_PORT}

CONFEOF

    # Πρόσθεσε όλους τους άλλους ως peers
    for peer_org in "${ORGS[@]}"; do
        [[ "$peer_org" == "$target_org" ]] && continue
        local peer_wg_ip="${ORG_WG_IP[$peer_org]}"
        local peer_pubkey="${ORG_PUBKEY[$peer_org]}"
        local peer_lan_ip="${ORG_LAN_IP[$peer_org]}"

        cat >> "$conf_file" <<PEEREOF
[Peer]
# ${peer_org^^}
PublicKey          = ${peer_pubkey}
AllowedIPs         = ${peer_wg_ip}/32
Endpoint           = ${peer_lan_ip}:${WG_PORT}
PersistentKeepalive = 25

PEEREOF
    done

    # Αν είναι OPEKEPE και υπάρχει Oracle VM → πρόσθεσε το
    if [[ "$target_org" == "opekepe" && -n "${ORACLE_PUBKEY:-}" && -n "${ORACLE_IP:-}" ]]; then
        cat >> "$conf_file" <<ORACLEEOF
[Peer]
# Oracle Cloud VM (farmer-portal hub)
PublicKey          = ${ORACLE_PUBKEY}
AllowedIPs         = 10.99.0.1/32
Endpoint           = ${ORACLE_IP}:${WG_PORT}
PersistentKeepalive = 25
ORACLEEOF
        ok "OPEKEPE: Oracle VM peer προστέθηκε"
    fi

    ok "Config για $target_org: $conf_file"
    echo "$conf_file"
}

# Δημιούργησε config για OPEKEPE πρώτα (τοπικά)
step "OPEKEPE — τοπικό config"
opekepe_conf=$(generate_conf opekepe)

# Αντικατάστησε placeholder με πραγματικό private key
OPEKEPE_PRIVATE=$(cat "$KEYS_DIR/opekepe-private.key")
sed -i "s|PRIVATE_KEY_PLACEHOLDER|${OPEKEPE_PRIVATE}|" "$opekepe_conf"

# Εφάρμοσε τοπικά
wg-quick down wg0 2>/dev/null || true
cp "$opekepe_conf" /etc/wireguard/wg0.conf
chmod 600 /etc/wireguard/wg0.conf
wg-quick up wg0
systemctl enable wg-quick@wg0
ok "OPEKEPE WireGuard mesh UP (${ORG_WG_IP[opekepe]})"

# ── /etc/hosts update τοπικά ──────────────────────────────────────────────────
step "Ενημέρωση /etc/hosts (τοπικά)"
update_hosts() {
    # Αφαίρεσε παλιές εγγραφές
    sed -i '/# OPEKEPE-HLF mesh/d' /etc/hosts
    for org in "${ORGS[@]}"; do
        sed -i "/${org}/d" /etc/hosts 2>/dev/null || true
    done

    echo "" >> /etc/hosts
    echo "# OPEKEPE-HLF mesh" >> /etc/hosts
    for org in "${ORGS[@]}"; do
        local wg_ip="${ORG_WG_IP[$org]}"
        echo "${wg_ip}  peer0.${org} orderer0.${org} backend.${org} ca.${org}" >> /etc/hosts
    done
}
update_hosts
ok "/etc/hosts ενημερώθηκε"

# ── Διανομή σε κάθε άλλο org machine ─────────────────────────────────────────
step "Διανομή configs στα υπόλοιπα machines"

for org in "${ORGS[@]}"; do
    [[ "$org" == "opekepe" ]] && continue

    lan_ip="${ORG_LAN_IP[$org]}"
    wg_conf=$(generate_conf "$org")

    # Το private key είναι ήδη στο κάθε machine — το διαβάζουμε από εκεί
    # και αντικαθιστούμε το placeholder
    echo "[$org] Αποστολή config στο ${lan_ip}..."

    # Test SSH
    if ! ssh -i "$SSH_KEY" -o StrictHostKeyChecking=no -o ConnectTimeout=5 \
        "${SSH_USER}@${lan_ip}" "echo ok" &>/dev/null; then
        warn "[$org] Δεν μπορώ να συνδεθώ στο ${lan_ip} — παράλειψη"
        warn "  Βεβαιώσου ότι: SSH server τρέχει + SSH key είναι σωστό"
        continue
    fi

    # Πάρε το private key από το remote machine
    REMOTE_PRIVATE=$(ssh -i "$SSH_KEY" -o StrictHostKeyChecking=no \
        "${SSH_USER}@${lan_ip}" "sudo cat /etc/wireguard/keys/${org}-private.key" 2>/dev/null) || \
        die "[$org] Δεν βρέθηκε private key στο ${lan_ip}. Τρέξε πρώτα: sudo ./setup-mesh-peer.sh ${org}"

    # Αντικατάστησε placeholder
    sed "s|PRIVATE_KEY_PLACEHOLDER|${REMOTE_PRIVATE}|" "$wg_conf" > "$TMP_DIR/wg0-${org}-final.conf"

    # Στείλε config
    scp -i "$SSH_KEY" -o StrictHostKeyChecking=no \
        "$TMP_DIR/wg0-${org}-final.conf" "${SSH_USER}@${lan_ip}:/tmp/wg0.conf"

    # Εφάρμοσε στο remote
    ssh -i "$SSH_KEY" -o StrictHostKeyChecking=no "${SSH_USER}@${lan_ip}" "
        sudo cp /tmp/wg0.conf /etc/wireguard/wg0.conf
        sudo chmod 600 /etc/wireguard/wg0.conf
        sudo wg-quick down wg0 2>/dev/null || true
        sudo wg-quick up wg0
        sudo systemctl enable wg-quick@wg0

        # /etc/hosts
        sudo sed -i '/# OPEKEPE-HLF mesh/d' /etc/hosts
        for h in peer0.opekepe orderer0.opekepe peer0.aade orderer0.aade \
                  peer0.regional orderer0.regional peer0.ministry orderer0.ministry \
                  peer0.bank peer0.euobserver; do
            sudo sed -i \"/\$h/d\" /etc/hosts 2>/dev/null || true
        done
        echo '' | sudo tee -a /etc/hosts
        echo '# OPEKEPE-HLF mesh' | sudo tee -a /etc/hosts
        echo '10.99.1.1  peer0.opekepe orderer0.opekepe backend.opekepe ca.opekepe' | sudo tee -a /etc/hosts
        echo '10.99.1.2  peer0.aade orderer0.aade backend.aade ca.aade' | sudo tee -a /etc/hosts
        echo '10.99.1.3  peer0.regional orderer0.regional backend.regional ca.regional' | sudo tee -a /etc/hosts
        echo '10.99.1.4  peer0.ministry orderer0.ministry backend.ministry ca.ministry' | sudo tee -a /etc/hosts
        echo '10.99.1.5  peer0.bank backend.bank ca.bank' | sudo tee -a /etc/hosts
        echo '10.99.1.6  peer0.euobserver ca.euobserver' | sudo tee -a /etc/hosts
    "
    ok "[$org] WireGuard mesh UP στο ${lan_ip} (${ORG_WG_IP[$org]})"
done

# ── Test connectivity ─────────────────────────────────────────────────────────
step "Test WireGuard mesh connectivity"
sleep 3
FAILED=()
for org in "${ORGS[@]}"; do
    [[ "$org" == "opekepe" ]] && continue
    wg_ip="${ORG_WG_IP[$org]}"
    if ping -c 1 -W 2 "$wg_ip" &>/dev/null; then
        ok "$org (${wg_ip}) — reachable ✓"
    else
        warn "$org (${wg_ip}) — δεν απαντά"
        FAILED+=("$org")
    fi
done

echo ""
if [[ ${#FAILED[@]} -eq 0 ]]; then
    ok "Full mesh WireGuard UP — όλοι οι peers επικοινωνούν!"
else
    warn "Δεν απαντούν: ${FAILED[*]}"
    warn "Ελέγξε WireGuard status: wg show wg0"
fi

echo ""
ok "Επόμενο βήμα: ./deploy/docker/build-and-ship.sh"
