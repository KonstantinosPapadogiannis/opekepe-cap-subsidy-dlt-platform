#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Βήμα 2β: WireGuard setup στο ORACLE CLOUD VM (public peer)
#
# ΤΡΕΞΕ ΑΥΤΟ ΣΤΟ ORACLE VM (ΟΧΙ στο laptop)
# ssh ubuntu@<oracle-public-ip>
# sudo ./setup-oracle.sh <LAPTOP_PUBLIC_KEY>
#
# Αποτέλεσμα:
#   - Interface wg0: 10.99.0.1/24
#   - Tunnel προς laptop: 10.99.0.2 → 10.0.0.0/8 (LXC containers)
#   - Nginx μπορεί να proxy → 10.99.0.2:8090 (OPEKEPE backend)
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail

# ─── Config (πρέπει να ταιριάζει με deploy/lib/config.sh) ────────────────────
WG_ORACLE_IP="10.99.0.1"
WG_LAPTOP_IP="10.99.0.2"
WG_PORT=51820
WG_SUBNET="10.99.0.0/24"
LXC_BRIDGE="10.0.0.0/8"
WG_CONFIG="/etc/wireguard/wg0.conf"

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
BLUE='\033[0;34m'; BOLD='\033[1m'; NC='\033[0m'
info()    { echo -e "${BLUE}[INFO]${NC}  $*"; }
success() { echo -e "${GREEN}[OK]${NC}    $*"; }
warn()    { echo -e "${YELLOW}[WARN]${NC}  $*"; }
die()     { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step()    { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }

[[ $EUID -eq 0 ]] || die "Τρέξε ως root (sudo $0)"

LAPTOP_PUBLIC_KEY="${1:-}"
if [[ -z "$LAPTOP_PUBLIC_KEY" ]]; then
    die "Χρήση: sudo $0 <LAPTOP_PUBLIC_KEY>\n  Πάρε το key από: cat ~/Desktop/OPEKEPE-HLF/deploy/wireguard/keys/laptop-public.key"
fi

step "Εγκατάσταση WireGuard"
apt-get update -qq
apt-get install -y wireguard wireguard-tools

step "Δημιουργία κλειδιών Oracle VM"
KEYS_DIR="/etc/wireguard/keys"
mkdir -p "$KEYS_DIR"
chmod 700 "$KEYS_DIR"

ORACLE_PRIVATE_KEY_FILE="$KEYS_DIR/oracle-private.key"
ORACLE_PUBLIC_KEY_FILE="$KEYS_DIR/oracle-public.key"

if [[ -f "$ORACLE_PRIVATE_KEY_FILE" ]]; then
    warn "Κλειδιά Oracle υπάρχουν ήδη"
else
    wg genkey | tee "$ORACLE_PRIVATE_KEY_FILE" | wg pubkey > "$ORACLE_PUBLIC_KEY_FILE"
    chmod 600 "$ORACLE_PRIVATE_KEY_FILE"
fi

ORACLE_PRIVATE=$(cat "$ORACLE_PRIVATE_KEY_FILE")
ORACLE_PUBLIC=$(cat "$ORACLE_PUBLIC_KEY_FILE")

step "WireGuard config: $WG_CONFIG"
cat > "$WG_CONFIG" <<EOF
[Interface]
Address = ${WG_ORACLE_IP}/24
PrivateKey = ${ORACLE_PRIVATE}
ListenPort = ${WG_PORT}

# Oracle Cloud: iptables για routing προς LXC subnet
PostUp   = iptables -t nat -A POSTROUTING -s ${WG_SUBNET} -j MASQUERADE
PostUp   = iptables -A FORWARD -i wg0 -j ACCEPT
PostDown = iptables -t nat -D POSTROUTING -s ${WG_SUBNET} -j MASQUERADE
PostDown = iptables -D FORWARD -i wg0 -j ACCEPT

[Peer]
# Laptop (private peer)
PublicKey = ${LAPTOP_PUBLIC_KEY}
# LXC containers: 10.0.0.0/8 — μέσω laptop WireGuard IP
AllowedIPs = ${WG_LAPTOP_IP}/32, ${LXC_BRIDGE}
# Keepalive — το laptop μπορεί να είναι πίσω από NAT
PersistentKeepalive = 25
EOF
chmod 600 "$WG_CONFIG"

step "IP forwarding"
sysctl -w net.ipv4.ip_forward=1
grep -q "net.ipv4.ip_forward" /etc/sysctl.conf || \
    echo "net.ipv4.ip_forward = 1" >> /etc/sysctl.conf

step "Ενεργοποίηση wg0"
wg-quick down wg0 2>/dev/null || true
wg-quick up wg0
systemctl enable wg-quick@wg0

step "Oracle Cloud Security List"
warn "ΣΗΜΑΝΤΙΚΟ: Άνοιξε το UDP port ${WG_PORT} στο Oracle Cloud Security List!"
echo "  Oracle Console → Networking → VCN → Security Lists → Inbound Rules"
echo "  Protocol: UDP | Port: ${WG_PORT} | Source: 0.0.0.0/0"

step "Firewall (iptables)"
# Κρατάμε μόνο :80, :443, :51820 open
iptables -A INPUT -p tcp --dport 22 -j ACCEPT     # SSH
iptables -A INPUT -p tcp --dport 80 -j ACCEPT     # HTTP (redirect to HTTPS)
iptables -A INPUT -p tcp --dport 443 -j ACCEPT    # HTTPS (farmer portal)
iptables -A INPUT -p udp --dport "${WG_PORT}" -j ACCEPT  # WireGuard
iptables -A INPUT -i wg0 -j ACCEPT                # WireGuard traffic
iptables -A INPUT -i lo -j ACCEPT                 # localhost
iptables -A INPUT -m state --state ESTABLISHED,RELATED -j ACCEPT
# Αποκλεισμός όλων των υπόλοιπων (ΠΡΟΣΟΧΗ: SSH πρέπει να επιτρέπεται πάνω)
# iptables -P INPUT DROP  # Uncomment μετά από testing

# Αποθήκευση rules
apt-get install -y iptables-persistent -y 2>/dev/null || true
netfilter-persistent save 2>/dev/null || true

step "WireGuard status"
wg show wg0

echo ""
success "Oracle VM WireGuard setup OK!"
echo ""
info "Oracle WireGuard IP: ${WG_ORACLE_IP}"
info "Oracle Public Key (αντίγραψε στο laptop):"
echo ""
echo "  ${ORACLE_PUBLIC}"
echo ""
warn "ΕΠΟΜΕΝΑ ΒΗΜΑΤΑ (στο LAPTOP):"
echo "  1. Αποθήκευσε το Oracle public key:"
echo "     echo '${ORACLE_PUBLIC}' > ~/Desktop/OPEKEPE-HLF/deploy/wireguard/keys/oracle-public.key"
echo "  2. Ενημέρωσε το laptop WireGuard:"
echo "     sudo wg-quick down wg0 && sudo wg-quick up wg0"
echo "  3. Test ping:"
echo "     ping 10.99.0.2  (από Oracle VM)"
echo "     ping 10.0.1.1   (OPEKEPE LXC, από Oracle VM)"
