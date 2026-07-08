#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# Org Machine — WireGuard Peer Setup
#
# Τρέχει ΣΤΟ MACHINE ΚΑΘΕ ΟΡΓΑΝΙΣΜΟΥ (ΟΧΙ στο Oracle).
# Συνδέεται προς τον Oracle hub — δεν χρειάζεται public IP / port forwarding.
#
# Χρήση:
#   sudo ./setup-org-peer.sh opekepe  <ORACLE_HUB_PUBLIC_KEY> <ORACLE_PUBLIC_IP>
#   sudo ./setup-org-peer.sh aade     <ORACLE_HUB_PUBLIC_KEY> <ORACLE_PUBLIC_IP>
#   ...
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; NC='\033[0m'
step() { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
die()  { echo -e "\033[0;31m[ERROR]\033[0m $*" >&2; exit 1; }
[[ $EUID -eq 0 ]] || die "Τρέξε ως root (sudo $0)"

ORG="${1:?Χρήση: sudo $0 <org> <oracle-hub-public-key> <oracle-public-ip>}"
ORACLE_PUBLIC_KEY="${2:?Χρήση: sudo $0 <org> <oracle-hub-public-key> <oracle-public-ip>}"
ORACLE_PUBLIC_IP="${3:?Χρήση: sudo $0 <org> <oracle-hub-public-key> <oracle-public-ip>}"

declare -A ORG_WG_IP=(
    [opekepe]=10.99.1.1
    [aade]=10.99.1.2
    [regional]=10.99.1.3
    [ministry]=10.99.1.4
    [bank]=10.99.1.5
    [euobserver]=10.99.1.6
)

MY_WG_IP="${ORG_WG_IP[$ORG]:?Άγνωστο org: $ORG}"
WG_PORT=51820
KEYS_DIR="/etc/wireguard/keys"
WG_CONF="/etc/wireguard/wg0.conf"

step "Εγκατάσταση WireGuard"
if command -v apt-get &>/dev/null; then
    apt-get update -qq && apt-get install -y wireguard wireguard-tools
elif command -v dnf &>/dev/null; then
    dnf install -y wireguard-tools
fi

step "Δημιουργία κλειδιών ${ORG^^}"
mkdir -p "$KEYS_DIR" && chmod 700 "$KEYS_DIR"
PRIVATE_KEY_FILE="$KEYS_DIR/${ORG}-private.key"
PUBLIC_KEY_FILE="$KEYS_DIR/${ORG}-public.key"

if [[ ! -f "$PRIVATE_KEY_FILE" ]]; then
    wg genkey | tee "$PRIVATE_KEY_FILE" | wg pubkey > "$PUBLIC_KEY_FILE"
    chmod 600 "$PRIVATE_KEY_FILE"
    ok "Νέα κλειδιά δημιουργήθηκαν"
else
    warn "Κλειδιά υπάρχουν ήδη — επαναχρησιμοποίηση"
fi

MY_PRIVATE=$(cat "$PRIVATE_KEY_FILE")
MY_PUBLIC=$(cat "$PUBLIC_KEY_FILE")

step "IP forwarding"
sysctl -w net.ipv4.ip_forward=1
grep -q "net.ipv4.ip_forward=1" /etc/sysctl.conf 2>/dev/null || \
    echo "net.ipv4.ip_forward=1" >> /etc/sysctl.conf

step "Γράψιμο WireGuard config"
cat > "$WG_CONF" <<EOF
[Interface]
# ${ORG^^} peer — WireGuard IP: ${MY_WG_IP}
Address    = ${MY_WG_IP}/16
PrivateKey = ${MY_PRIVATE}

[Peer]
# Oracle Cloud Hub (public endpoint)
PublicKey          = ${ORACLE_PUBLIC_KEY}
Endpoint           = ${ORACLE_PUBLIC_IP}:${WG_PORT}
# Όλο το VPN subnet routing μέσω hub
AllowedIPs         = 10.99.0.0/16
# Keepalive: κρατά tunnel ζωντανό πίσω από NAT/firewall
PersistentKeepalive = 25
EOF
chmod 600 "$WG_CONF"

step "Εκκίνηση wg0"
wg-quick down wg0 2>/dev/null || true
wg-quick up wg0
systemctl enable wg-quick@wg0

step "Ενημέρωση .env για docker-compose"
# Γράψε το WG IP στο .env του org (αν υπάρχει το deploy dir)
ENV_FILE="/opt/opekepe-hlf/deploy/docker/${ORG}/.env"
if [[ -f "$ENV_FILE" ]]; then
    sed -i "s|${ORG^^}_WG_IP=.*|${ORG^^}_WG_IP=${MY_WG_IP}|" "$ENV_FILE"
    ok "Ενημερώθηκε $ENV_FILE"
fi

echo ""
ok "WireGuard peer ${ORG^^} setup OK!"
echo ""
echo -e "  ${BOLD}${ORG^^} WireGuard IP:${NC}  ${MY_WG_IP}"
echo -e "  ${BOLD}${ORG^^} Public Key:${NC}"
echo ""
echo "  ${MY_PUBLIC}"
echo ""
warn "ΕΠΟΜΕΝΟ ΒΗΜΑ — στο Oracle VM:"
echo "  sudo ./add-peer.sh ${ORG} ${MY_PUBLIC}"
echo ""
warn "Μετά test ping:"
echo "  ping 10.99.0.1   (Oracle hub)"
echo "  ping 10.99.1.1   (OPEKEPE — αν έχει συνδεθεί ήδη)"
