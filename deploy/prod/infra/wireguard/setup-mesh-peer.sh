#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# setup-mesh-peer.sh — WireGuard Full Mesh: Αρχικό setup ανά org machine
#
# Τρέχει ΣΕ ΚΑΘΕ org machine (όχι στο OPEKEPE).
# Φτιάχνει keys + WireGuard IP, ΔΕΝ κάνει connect ακόμα.
# Εκτυπώνει το public key + LAN IP → τα δίνεις στο OPEKEPE.
#
# Χρήση:
#   sudo ./setup-mesh-peer.sh opekepe
#   sudo ./setup-mesh-peer.sh aade
#   sudo ./setup-mesh-peer.sh regional
#   sudo ./setup-mesh-peer.sh ministry
#   sudo ./setup-mesh-peer.sh bank
#   sudo ./setup-mesh-peer.sh euobserver
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; NC='\033[0m'
step() { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
die()  { echo -e "\033[0;31m[ERROR]\033[0m $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "Τρέξε ως root: sudo $0 <org>"

ORG="${1:?Χρήση: sudo $0 <org>  (opekepe|aade|regional|ministry|bank|euobserver)}"

declare -A ORG_WG_IP=(
    [opekepe]=10.99.1.1
    [aade]=10.99.1.2
    [regional]=10.99.1.3
    [ministry]=10.99.1.4
    [bank]=10.99.1.5
    [euobserver]=10.99.1.6
)

MY_WG_IP="${ORG_WG_IP[$ORG]:?Άγνωστο org: $ORG}"
KEYS_DIR="/etc/wireguard/keys"
WG_CONF="/etc/wireguard/wg0.conf"
WG_PORT=51820

step "Εγκατάσταση WireGuard"
if command -v apt-get &>/dev/null; then
    apt-get update -qq && apt-get install -y wireguard wireguard-tools iproute2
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

step "Γράψιμο προσωρινού WireGuard config (χωρίς peers ακόμα)"
cat > "$WG_CONF" <<EOF
[Interface]
# ${ORG^^} — WireGuard Mesh IP: ${MY_WG_IP}
Address    = ${MY_WG_IP}/16
PrivateKey = ${MY_PRIVATE}
ListenPort = ${WG_PORT}

# Peers θα προστεθούν από το OPEKEPE machine μέσω distribute-mesh.sh
EOF
chmod 600 "$WG_CONF"

# Βρες LAN IP αυτόματα
LAN_IP=$(ip route get 8.8.8.8 2>/dev/null | grep -oP 'src \K[\d.]+' || \
         ip a | grep "inet 192\|inet 10\." | grep -v "10.99\|127\." | \
         head -1 | awk '{print $2}' | cut -d/ -f1)

step "Αποτελέσματα"
echo ""
echo -e "  ${BOLD}ORG:${NC}        ${ORG^^}"
echo -e "  ${BOLD}WireGuard IP:${NC} ${MY_WG_IP}"
echo -e "  ${BOLD}LAN IP:${NC}     ${LAN_IP}"
echo ""
echo -e "  ${BOLD}Public Key:${NC}"
echo ""
echo "  ${MY_PUBLIC}"
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
warn "Δώσε στο OPEKEPE machine:"
echo "  ORG=${ORG}  LAN_IP=${LAN_IP}  PUBKEY=${MY_PUBLIC}"
echo ""
warn "Το OPEKEPE θα σου στείλει το τελικό WireGuard config με όλους τους peers."
echo ""

# Αποθήκευσε για να διαβαστεί από το distribute script
cat > "$KEYS_DIR/${ORG}-info.txt" <<EOFINFO
ORG=${ORG}
WG_IP=${MY_WG_IP}
LAN_IP=${LAN_IP}
PUBLIC_KEY=${MY_PUBLIC}
EOFINFO
ok "Info αποθηκεύτηκε στο $KEYS_DIR/${ORG}-info.txt"
