#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# Oracle Hub — Προσθήκη org peer στο WireGuard
# Τρέξε ΣΤΟ ORACLE VM μετά από κάθε org setup:
#   sudo ./add-peer.sh opekepe  <OPEKEPE_PUBLIC_KEY>
#   sudo ./add-peer.sh aade     <AADE_PUBLIC_KEY>
#   ...
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
[[ $EUID -eq 0 ]] || { echo "Τρέξε ως root"; exit 1; }

ORG="${1:?Χρήση: $0 <org> <public-key>}"
ORG_PUBLIC_KEY="${2:?Χρήση: $0 <org> <public-key>}"

declare -A ORG_WG_IP=(
    [opekepe]=10.99.1.1
    [aade]=10.99.1.2
    [regional]=10.99.1.3
    [ministry]=10.99.1.4
    [bank]=10.99.1.5
    [euobserver]=10.99.1.6
)

WG_IP="${ORG_WG_IP[$ORG]:?Άγνωστο org: $ORG}"
WG_CONF="/etc/wireguard/wg0.conf"

# Έλεγξε αν υπάρχει ήδη
if grep -q "$ORG_PUBLIC_KEY" "$WG_CONF" 2>/dev/null; then
    warn "Peer $ORG υπάρχει ήδη — παράλειψη"
    exit 0
fi

# Πρόσθεσε peer block στο config
cat >> "$WG_CONF" <<EOF

[Peer]
# ${ORG^^}
PublicKey          = ${ORG_PUBLIC_KEY}
AllowedIPs         = ${WG_IP}/32
PersistentKeepalive = 25
EOF

# Hot-reload χωρίς restart (αν τρέχει ήδη)
if ip link show wg0 &>/dev/null; then
    wg addconf wg0 <(echo "[Peer]
PublicKey = ${ORG_PUBLIC_KEY}
AllowedIPs = ${WG_IP}/32
PersistentKeepalive = 25")
    ok "Peer $ORG προστέθηκε live (${WG_IP})"
else
    ok "Peer $ORG προστέθηκε στο config (θα εφαρμοστεί στο επόμενο wg-quick up)"
fi

echo ""
echo "Peers τώρα:"
wg show wg0 peers 2>/dev/null | head -20 || true
