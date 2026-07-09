#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# Oracle Cloud VM — WireGuard Hub Setup
#
# Το Oracle VM είναι ο κεντρικός hub.
# ΟΛΑ τα org machines συνδέονται εδώ.
# Το Oracle κάνει route μεταξύ τους (hub-and-spoke).
#
# Τρέξε ΣΤΟ ORACLE VM: sudo ./setup-oracle-hub.sh
#
# WireGuard IPs:
#   Oracle (hub):  10.99.0.1
#   OPEKEPE:       10.99.1.1
#   AADE:          10.99.1.2
#   Regional:      10.99.1.3
#   Ministry:      10.99.1.4
#   Bank:          10.99.1.5
#   EU Observer:   10.99.1.6
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; NC='\033[0m'
step() { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
[[ $EUID -eq 0 ]] || { echo "Τρέξε ως root"; exit 1; }

WG_HUB_IP="10.99.0.1"
WG_PORT=51820
KEYS_DIR="/etc/wireguard/keys"
WG_CONF="/etc/wireguard/wg0.conf"

step "Εγκατάσταση WireGuard"
if command -v apt-get &>/dev/null; then
    apt-get update -qq && apt-get install -y wireguard wireguard-tools
elif command -v dnf &>/dev/null; then
    dnf install -y epel-release 2>/dev/null || true
    dnf install -y wireguard-tools
fi

step "Δημιουργία κλειδιών Oracle hub"
mkdir -p "$KEYS_DIR" && chmod 700 "$KEYS_DIR"
if [[ ! -f "$KEYS_DIR/hub-private.key" ]]; then
    wg genkey | tee "$KEYS_DIR/hub-private.key" | wg pubkey > "$KEYS_DIR/hub-public.key"
    chmod 600 "$KEYS_DIR/hub-private.key"
fi
HUB_PRIVATE=$(cat "$KEYS_DIR/hub-private.key")
HUB_PUBLIC=$(cat "$KEYS_DIR/hub-public.key")

step "IP forwarding"
sysctl -w net.ipv4.ip_forward=1
grep -q "net.ipv4.ip_forward=1" /etc/sysctl.conf || echo "net.ipv4.ip_forward=1" >> /etc/sysctl.conf

step "Γράψιμο WireGuard config (hub — χωρίς peers ακόμα)"
cat > "$WG_CONF" <<EOF
[Interface]
Address    = ${WG_HUB_IP}/16
PrivateKey = ${HUB_PRIVATE}
ListenPort = ${WG_PORT}

# Hub routing: forward μεταξύ όλων των peer subnets
PostUp   = iptables -A FORWARD -i wg0 -j ACCEPT
PostUp   = iptables -A FORWARD -o wg0 -j ACCEPT
PostUp   = iptables -t nat -A POSTROUTING -o wg0 -j MASQUERADE
PostDown = iptables -D FORWARD -i wg0 -j ACCEPT
PostDown = iptables -D FORWARD -o wg0 -j ACCEPT
PostDown = iptables -t nat -D POSTROUTING -o wg0 -j MASQUERADE

# ── Peers προστίθενται παρακάτω, ένας ανά org ──
# Τρέξε: ./add-peer.sh <org> <org-public-key>
EOF

step "Εκκίνηση wg0"
wg-quick down wg0 2>/dev/null || true
wg-quick up wg0
systemctl enable wg-quick@wg0

echo ""
ok "Oracle hub WireGuard setup OK!"
echo ""
echo -e "  ${BOLD}Hub Public Key (δώσε το σε κάθε org για το setup τους):${NC}"
echo ""
echo "  ${HUB_PUBLIC}"
echo ""
warn "Επόμενο: Κάθε org τρέχει ./setup-org-peer.sh και σου δίνει το public key"
warn "Μετά τρέχεις: ./add-peer.sh <org> <org-public-key>"
