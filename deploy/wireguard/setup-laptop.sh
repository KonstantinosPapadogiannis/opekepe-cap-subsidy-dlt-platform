#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Βήμα 2α: WireGuard setup στο LAPTOP (private peer, connects OUT → Oracle)
#
# Αυτό τρέχει στο HOST (laptop), ΟΧΙ μέσα σε container.
# Τρέξε ως: sudo ./setup-laptop.sh
#
# Αποτέλεσμα:
#   - Interface wg0: 10.99.0.2/24
#   - Tunnel προς Oracle: 10.99.0.1
#   - Routing: Oracle → laptop → lxcbr0 (10.0.0.0/8)
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/../lib/colors.sh"
source "$SCRIPT_DIR/../lib/config.sh"
require_root

WG_CONFIG="/etc/wireguard/wg0.conf"
KEYS_DIR="$SCRIPT_DIR/keys"
mkdir -p "$KEYS_DIR"
chmod 700 "$KEYS_DIR"

step "Εγκατάσταση WireGuard (αν λείπει)"
if ! command -v wg &>/dev/null; then
    apt-get update -qq
    apt-get install -y wireguard wireguard-tools
fi

step "Δημιουργία κλειδιών laptop"
LAPTOP_PRIVATE_KEY_FILE="$KEYS_DIR/laptop-private.key"
LAPTOP_PUBLIC_KEY_FILE="$KEYS_DIR/laptop-public.key"

if [[ -f "$LAPTOP_PRIVATE_KEY_FILE" ]]; then
    warn "Κλειδιά laptop υπάρχουν ήδη — παράλειψη"
else
    wg genkey | tee "$LAPTOP_PRIVATE_KEY_FILE" | wg pubkey > "$LAPTOP_PUBLIC_KEY_FILE"
    chmod 600 "$LAPTOP_PRIVATE_KEY_FILE"
    success "Νέα κλειδιά δημιουργήθηκαν"
fi

LAPTOP_PRIVATE=$(cat "$LAPTOP_PRIVATE_KEY_FILE")
LAPTOP_PUBLIC=$(cat "$LAPTOP_PUBLIC_KEY_FILE")

# Ελέγχω αν υπάρχει ήδη το Oracle public key (από setup-oracle.sh)
ORACLE_PUBLIC_KEY_FILE="$KEYS_DIR/oracle-public.key"
if [[ ! -f "$ORACLE_PUBLIC_KEY_FILE" ]]; then
    warn "Oracle public key δεν βρέθηκε στο $ORACLE_PUBLIC_KEY_FILE"
    warn "Θα δημιουργηθεί το config με placeholder — ενημέρωσε μετά το setup-oracle.sh"
    ORACLE_PUBLIC="REPLACE_WITH_ORACLE_PUBLIC_KEY"
else
    ORACLE_PUBLIC=$(cat "$ORACLE_PUBLIC_KEY_FILE")
fi

step "Γράψιμο WireGuard config: $WG_CONFIG"
cat > "$WG_CONFIG" <<EOF
[Interface]
Address = ${WG_LAPTOP_IP}/24
PrivateKey = ${LAPTOP_PRIVATE}
ListenPort = ${WG_PORT}

# NAT: Packets από Oracle → LXC containers (10.0.0.0/8)
PostUp   = iptables -t nat -A POSTROUTING -s ${WG_SUBNET} -o ${LXC_BRIDGE_NAME} -j MASQUERADE
PostUp   = iptables -A FORWARD -i wg0 -o ${LXC_BRIDGE_NAME} -j ACCEPT
PostUp   = iptables -A FORWARD -i ${LXC_BRIDGE_NAME} -o wg0 -j ACCEPT
PostDown = iptables -t nat -D POSTROUTING -s ${WG_SUBNET} -o ${LXC_BRIDGE_NAME} -j MASQUERADE
PostDown = iptables -D FORWARD -i wg0 -o ${LXC_BRIDGE_NAME} -j ACCEPT
PostDown = iptables -D FORWARD -i ${LXC_BRIDGE_NAME} -o wg0 -j ACCEPT

[Peer]
# Oracle Cloud VM
PublicKey = ${ORACLE_PUBLIC}
# AllowedIPs: μόνο το Oracle WireGuard subnet (ΟΧΙ 0.0.0.0/0 — δεν θέλουμε default route)
AllowedIPs = ${WG_ORACLE_IP}/32
# PersistentKeepalive: κρατάει το tunnel ζωντανό μέσα από NAT/firewall
PersistentKeepalive = 25
EOF
chmod 600 "$WG_CONFIG"

step "Ενεργοποίηση wg0"
wg-quick down wg0 2>/dev/null || true
wg-quick up wg0
systemctl enable wg-quick@wg0

step "IP forwarding"
sysctl -w net.ipv4.ip_forward=1
# Μόνιμο (αν δεν υπάρχει ήδη)
if ! grep -q "^net.ipv4.ip_forward = 1" /etc/sysctl.d/99-opekepe-lxc.conf 2>/dev/null; then
    echo "net.ipv4.ip_forward = 1" >> /etc/sysctl.d/99-opekepe-lxc.conf
fi

step "Προσθήκη route: Oracle → LXC containers"
# Όταν έρχεται traffic από 10.99.0.1 (Oracle) για το 10.0.0.0/8, forward στο lxcbr0
ip route add "${LXC_BRIDGE}" via "${LXC_BRIDGE_IP}" dev "${LXC_BRIDGE_NAME}" 2>/dev/null || \
    warn "Route ήδη υπάρχει ή lxcbr0 δεν είναι ενεργό"

step "Status WireGuard"
wg show wg0

echo ""
success "WireGuard laptop setup OK!"
echo ""
info "Laptop WireGuard IP: ${WG_LAPTOP_IP}"
info "Laptop Public Key:"
echo "  ${LAPTOP_PUBLIC}"
echo ""
warn "ΕΠΟΜΕΝΑ ΒΗΜΑΤΑ:"
echo "  1. Δώσε το laptop public key στο setup-oracle.sh (Oracle VM)"
echo "  2. Μετά το setup-oracle.sh, πάρε το Oracle public key"
echo "  3. Αποθήκευσε στο: $ORACLE_PUBLIC_KEY_FILE"
echo "  4. Τρέξε: wg-quick down wg0 && wg-quick up wg0 (για να ενημερωθεί)"
echo ""
echo "Για να αντιγράψεις το laptop public key:"
echo "  cat $LAPTOP_PUBLIC_KEY_FILE"
